package compiler

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The ownership matrix (lane E2 R5) decides every generated program and
// every hand probe with the checker and compares the verdict with runtime
// truth recorded by executing the same program with ownership refusals
// erased. Programs the checker still decides wrongly are listed in
// testdata/ownership_matrix/allowlist.json. The allowlist only shrinks: a new
// wrong verdict fails, and an allowlisted entry that is now decided
// correctly fails until it is removed (EFFRA_SHRINK_OWNERSHIP_ALLOWLIST=1
// removes such entries and never adds one).

const ownershipFixturePlaceholder = "{{fixture}}"

type ownershipTruth struct {
	Name string `json:"name"`
	Go   string `json:"go"`
	JS   string `json:"js,omitempty"`
}

type ownershipProbe struct {
	Name string `json:"name"`
	Go   string `json:"go"`
	JS   string `json:"js,omitempty"`
}

type ownershipAllowance struct {
	Set    string `json:"set"`
	Name   string `json:"name"`
	Target string `json:"target"`
	Class  string `json:"class"`
}

type ownershipDecision struct {
	ownershipAllowance
	diagnostics []Diagnostic
	reports     []ownershipReport
}

func readOwnershipJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(path, err)
	}
}

// ownershipClass classifies one check-only verdict against its truth: safe,
// unsafe (use after close) or row-unsafe (a failure escaped every declared
// row). A refusal is EF123 or EF107; any other diagnostic is malformed. An
// unsafe program refused without EF123 is refused for the wrong reason.
func ownershipClass(diagnostics []Diagnostic, truth string) string {
	refused, ownership := false, false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != "EF123" && diagnostic.Code != "EF107" {
			return "malformed"
		}
		refused = true
		ownership = ownership || diagnostic.Code == "EF123"
	}
	switch {
	case truth == "safe" && refused:
		return "over-refused"
	case truth == "safe":
		return "ok-admitted"
	case truth == "unsafe" && refused && !ownership:
		return "ok-refused-wrong-reason"
	case refused:
		return "ok-refused"
	default:
		return "red-admitted"
	}
}

func ownershipCorrect(class string) bool { return class == "ok-admitted" || class == "ok-refused" }

// decideOwnership checks every (program, target) pair in parallel.
func decideOwnership(jobs []ownershipDecision, sources map[string]string, truths map[string]string) []ownershipDecision {
	var wait sync.WaitGroup
	next := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := range next {
				job := &jobs[i]
				r := CompileFor(sources[job.Set+"/"+job.Name], job.Target)
				job.diagnostics = r.Diagnostics
				if r.projector != nil {
					job.reports = r.projector.ownershipReports
				}
				job.Class = ownershipClass(job.diagnostics, truths[job.Set+"/"+job.Name+"/"+job.Target])
			}
		}()
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	wait.Wait()
	return jobs
}

func ownershipProbeSources(t *testing.T, fixture string) map[string]string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "ownership_probes", "*.ef"))
	if err != nil || len(paths) == 0 {
		t.Fatal("ownership probes missing", err)
	}
	sources := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources[strings.TrimSuffix(filepath.Base(path), ".ef")] = strings.ReplaceAll(string(data), ownershipFixturePlaceholder, fixture)
	}
	return sources
}

func ownershipFixture(t *testing.T) string {
	t.Helper()
	fixture := filepath.Join(t.TempDir(), "fixture.txt")
	if err := os.WriteFile(fixture, []byte("fixture-ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return fixture
}

type ownershipMatrix struct {
	sources   map[string]string
	truths    map[string]string
	decisions []ownershipDecision
	allowed   []ownershipAllowance
}

// loadOwnershipMatrix reads the generated programs, the hand probes, their
// truth and the allowlist, and decides every pair when decide is set.
func loadOwnershipMatrix(t *testing.T, fixture string, decide bool) ownershipMatrix {
	t.Helper()
	var truthRows []ownershipTruth
	var probes []ownershipProbe
	m := ownershipMatrix{sources: map[string]string{}, truths: map[string]string{}}
	readOwnershipJSON(t, filepath.Join("testdata", "ownership_matrix", "truth.json"), &truthRows)
	readOwnershipJSON(t, filepath.Join("testdata", "ownership_probes", "probes.json"), &probes)
	readOwnershipJSON(t, filepath.Join("testdata", "ownership_matrix", "allowlist.json"), &m.allowed)
	programs := ownershipMatrixPrograms(fixture)
	if len(programs) != len(truthRows) {
		t.Fatalf("generator yields %d programs, truth records %d", len(programs), len(truthRows))
	}
	var jobs []ownershipDecision
	for i, program := range programs {
		truth := truthRows[i]
		if truth.Name != program.Name || truth.Go != program.Oracle || (truth.JS != "") != program.JSRunnable {
			t.Fatalf("generator and truth disagree at %d: %+v vs %s %s %v", i, truth, program.Name, program.Oracle, program.JSRunnable)
		}
		m.sources["matrix/"+program.Name] = program.Source
		m.truths["matrix/"+program.Name+"/go"] = truth.Go
		jobs = append(jobs, ownershipDecision{ownershipAllowance: ownershipAllowance{Set: "matrix", Name: program.Name, Target: "go"}})
		if program.JSRunnable {
			m.truths["matrix/"+program.Name+"/js"] = truth.JS
			jobs = append(jobs, ownershipDecision{ownershipAllowance: ownershipAllowance{Set: "matrix", Name: program.Name, Target: "js"}})
		}
	}
	probeSources := ownershipProbeSources(t, fixture)
	if len(probeSources) != len(probes) {
		t.Fatalf("%d probe sources, %d probe expectations", len(probeSources), len(probes))
	}
	for _, probe := range probes {
		source, ok := probeSources[probe.Name]
		if !ok {
			t.Fatal("missing probe source", probe.Name)
		}
		m.sources["probe/"+probe.Name] = source
		for target, truth := range map[string]string{"go": probe.Go, "js": probe.JS} {
			if truth == "" {
				continue
			}
			m.truths["probe/"+probe.Name+"/"+target] = truth
			jobs = append(jobs, ownershipDecision{ownershipAllowance: ownershipAllowance{Set: "probe", Name: probe.Name, Target: target}})
		}
	}
	if decide {
		m.decisions = decideOwnership(jobs, m.sources, m.truths)
	}
	return m
}

func TestOwnershipMatrixRatchet(t *testing.T) {
	m := loadOwnershipMatrix(t, ownershipFixture(t), true)
	allowed := map[ownershipAllowance]bool{}
	for _, entry := range m.allowed {
		if allowed[entry] {
			t.Errorf("duplicate allowlist entry %+v", entry)
		}
		allowed[entry] = true
	}
	counts := map[string]int{}
	decided := map[ownershipAllowance]bool{}
	for _, decision := range m.decisions {
		counts[decision.Set+"/"+decision.Target+"/"+decision.Class]++
		if ownershipCorrect(decision.Class) {
			continue
		}
		decided[decision.ownershipAllowance] = true
		if !allowed[decision.ownershipAllowance] {
			t.Errorf("new wrong verdict %s %s/%s: %s %v", decision.Class, decision.Set, decision.Name, decision.Target, decision.diagnostics)
		}
	}
	var kept []ownershipAllowance
	for _, entry := range m.allowed {
		if decided[entry] {
			kept = append(kept, entry)
		} else if os.Getenv("EFFRA_SHRINK_OWNERSHIP_ALLOWLIST") == "" {
			t.Errorf("allowlisted %s %s/%s %s is now decided correctly or differently; remove it", entry.Class, entry.Set, entry.Name, entry.Target)
		}
	}
	if os.Getenv("EFFRA_SHRINK_OWNERSHIP_ALLOWLIST") != "" && len(kept) < len(m.allowed) && !t.Failed() {
		data, err := json.MarshalIndent(kept, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("testdata", "ownership_matrix", "allowlist.json"), append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keys := slices.Sorted(func(yield func(string) bool) {
		for key := range counts {
			if !yield(key) {
				return
			}
		}
	})
	for _, key := range keys {
		t.Logf("%s %d", key, counts[key])
	}
}

// TestOwnershipMatrixRaisingTwins keeps the truth of every row whose use
// after close needs a failure its fixture never raises equal to the executed
// truth of its raising twin, and requires a twin for every such row.
func TestOwnershipMatrixRaisingTwins(t *testing.T) {
	m := loadOwnershipMatrix(t, ownershipFixture(t), false)
	fixture := ownershipFixture(t)
	twins := 0
	for _, p := range ownershipMatrixCases(fixture) {
		if !p.handlerAcquiresAtBoundary() || slices.Contains(p.acq, p.b) || !slices.Contains(ownershipMatrixClosing, p.boundary) {
			continue
		}
		row := "matrix/" + p.name()
		p.raising = true
		twin := "matrix/" + p.name()
		if m.truths[twin+"/go"] == "" {
			t.Errorf("%s has no raising twin", row)
			continue
		}
		twins++
		if m.truths[row+"/go"] != m.truths[twin+"/go"] {
			t.Errorf("%s records %s, its raising twin executed %s", row, m.truths[row+"/go"], m.truths[twin+"/go"])
		}
	}
	for key := range m.truths {
		if name, ok := strings.CutSuffix(key, "_raising/go"); ok && m.truths[name+"/go"] == "" {
			t.Errorf("raising twin %s has no row", key)
		}
	}
	if twins == 0 {
		t.Fatal("no raising twins")
	}
}

// TestOwnershipMatrixReportsDistinctRoots: a program refused with more than
// one EF123 reports a distinct (origin, closing owner) root at each, so no
// diagnostic repeats a fault an earlier one named (design §7.1).
func TestOwnershipMatrixReportsDistinctRoots(t *testing.T) {
	m := loadOwnershipMatrix(t, ownershipFixture(t), true)
	multiple := 0
	for _, decision := range m.decisions {
		count := 0
		for _, diagnostic := range decision.diagnostics {
			if diagnostic.Code == "EF123" {
				count++
			}
		}
		if count < 2 {
			continue
		}
		multiple++
		if len(decision.reports) != count {
			t.Errorf("%s/%s %s: %d EF123 but %d recorded reports", decision.Set, decision.Name, decision.Target, count, len(decision.reports))
			continue
		}
		seen := map[reportedOwnershipRoot]bool{}
		for _, report := range decision.reports {
			if len(report.roots) == 0 {
				t.Errorf("%s/%s %s: EF123 at %d:%d names no root", decision.Set, decision.Name, decision.Target, report.span.Line, report.span.Column)
			}
			for _, root := range report.roots {
				if seen[root] {
					t.Errorf("%s/%s %s: root %v reported twice", decision.Set, decision.Name, decision.Target, root.root)
				}
				seen[root] = true
			}
		}
	}
	t.Logf("programs with more than one EF123: %d", multiple)
}

// TestOwnershipMatrixNativeTruth executes a sample natively with the real Go
// backend: an admitted safe program, an admitted program the allowlist still
// records as unsafe (its native run must observe the closed handle), and the
// admitted safe hand probes. The native verdict must equal recorded truth.
func TestOwnershipMatrixNativeTruth(t *testing.T) {
	fixture := ownershipFixture(t)
	m := loadOwnershipMatrix(t, fixture, false)
	sample := []string{"matrix/s1_run@1_plain", "probe/h2-final-run-control", "probe/rv2-rows-nested-scope-join"}
	for _, entry := range m.allowed {
		if entry.Class == "red-admitted" && entry.Target == "go" && m.truths[entry.Set+"/"+entry.Name+"/go"] == "unsafe" {
			sample = append(sample, entry.Set+"/"+entry.Name)
			break
		}
	}
	for _, key := range sample {
		truth := m.truths[key+"/go"]
		r := CompileFor(m.sources[key], "go")
		if !r.Checked {
			t.Fatalf("%s: native sample must be admitted: %v", key, r.Diagnostics)
		}
		if got := ownershipNativeTruth(t, r); got != truth {
			t.Errorf("%s: native truth %s, recorded %s", key, got, truth)
		}
	}
}

func ownershipNativeTruth(t *testing.T, r *Result) string {
	t.Helper()
	generated, err := r.EmitGo()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := WriteRuntime(dir); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"go.mod": "module effra.generated\n\ngo 1.27\n", "main.go": generated} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	binary := filepath.Join(dir, "native")
	if output, err := runGoCommand(dir, "build", "-o", binary, "."); err != nil {
		t.Fatalf("native compilation: %v\n%s", err, output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary).CombinedOutput()
	var lines []string
	for _, line := range strings.Split(string(output), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	switch {
	case err == nil && slices.Contains(lines, "closed"):
		return "unsafe"
	case err == nil && len(lines) > 0:
		return "safe"
	default:
		return fmt.Sprintf("unknown: %v %s", err, output)
	}
}
