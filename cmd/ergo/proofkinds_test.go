package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/report"
)

// kindEdit is one change of the fmt and check laws' corpus: a change of
// the files, of the request's configuration, or of the tool. all marks
// a change every answer may depend on: no proof may answer after it.
type kindEdit struct {
	name string
	all  bool
	// transient marks a change undone after its step: a tree that does
	// not check is checked package by package, with no proof.
	transient bool
	// broken is the file whose diagnostic the default run must report
	// after the change, whose own package did not change.
	broken string
	apply  func(f map[string]string, c *kindConfig)
}

// kindConfig is the configuration and tool a run is made with.
type kindConfig struct {
	strict bool
	tool   string
}

// newTool is a tool identity no run of this process used before: the
// in-process store outlives a test's ERGO_CACHE.
func newTool() string {
	toolCount++
	return "v" + strconv.Itoa(toolCount)
}

var toolCount int

// kindSeeds replay with ERGO_PROOF_SEED=N, as TestDefaultRunIsFreshRun's.
func kindSeeds(t *testing.T) []uint64 {
	seeds := []uint64{1, 2}
	if v := os.Getenv("ERGO_PROOF_SEED"); v != "" {
		s, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = []uint64{s}
	}
	return seeds
}

// withTool runs the test with proofTool answering c.tool, when set, for
// every kind.
func withTool(t *testing.T, c *kindConfig) {
	saved := proofTool
	t.Cleanup(func() { proofTool = saved })
	proofTool = func(kind string) string {
		if c.tool != "" {
			return kind + " " + c.tool
		}
		return saved(kind)
	}
}

// checkFixture is proofFixture with uses, a package with no obligation
// that calls lib.Half, and shape, whose law only wire's named context
// feeds: shape's answer reads a package that does not import it.
func checkFixture() map[string]string {
	f := map[string]string{
		"uses/uses.ergo":      "import m/lib\n\nfunc Four() int {\n\tlib.Half(8)\n}\n",
		"shape/shape.ergo":    "type Shape {\n\tArea() int,\n\tlaw Positive() { Area() > 0 },\n}\n\ntype Fn { F func(int) int } implements Shape\n\nfunc Area(s Fn) int { s.F(1) }\n",
		"wire/wire_test.ergo": "import m/shape\n\nlet Wired = context { shape.Shape: shape.Fn{F: func(n int) int { n }} }\n",
	}
	for name, src := range proofFixture {
		f[name] = src
	}
	f["lib/lib.ergo"] += "\n// Half is n halved.\nfunc Half(n int) int {\n\tn / 2\n}\n"
	return f
}

// checkEdits are proofEdits and the changes only a check sees: an
// interface edit that breaks its importers, a comment, a type error (each
// of the two undone after its step), --strict and a new tool.
var checkEdits = func() []kindEdit {
	var out []kindEdit
	for _, e := range proofEdits {
		out = append(out, kindEdit{name: e.name, apply: func(f map[string]string, _ *kindConfig) { e.apply(f) }})
	}
	return append(out,
		kindEdit{name: "signature breaks importer", transient: true, broken: "uses/uses.ergo", apply: func(f map[string]string, _ *kindConfig) {
			replaceIn(f, "lib/lib.ergo", "func Half(n int) int {\n\tn / 2\n}", "func Half(n int, d int) int {\n\tn / d\n}")
		}},
		kindEdit{name: "unfeed a law", transient: true, broken: "shape/shape.ergo", apply: func(f map[string]string, _ *kindConfig) {
			f["wire/wire_test.ergo"] = "import m/shape\n\nfunc one() int {\n\tshape.Area(shape.Fn{F: func(n int) int { n }})\n}\n"
		}},
		kindEdit{name: "comment", apply: func(f map[string]string, _ *kindConfig) {
			replaceIn(f, "other/other.ergo", "// Base is zero.", "// Base is the zero.")
		}},
		kindEdit{name: "type error", transient: true, apply: func(f map[string]string, _ *kindConfig) {
			f["other/other.ergo"] += "\nfunc Bad() int {\n\t\"x\"\n}\n"
		}},
		kindEdit{name: "strict", all: true, apply: func(_ map[string]string, c *kindConfig) { c.strict = !c.strict }},
		kindEdit{name: "tool version", all: true, apply: func(_ map[string]string, c *kindConfig) { c.tool = newTool() }},
	)
}()

// checkAnswer is one package's verdict and diagnostics as a check
// envelope prints them, without the marks of where a verdict came from.
func checkAnswer(t *testing.T, line string) string {
	t.Helper()
	var env struct {
		Checked     bool              `json:"checked"`
		Diagnostics []json.RawMessage `json:"diagnostics"`
		Evaluation  *struct {
			Status      string `json:"status"`
			Obligations []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"obligations"`
		} `json:"evaluation"`
	}
	if err := json.Unmarshal([]byte(line), &env); err != nil {
		t.Fatalf("not a check envelope: %v\n%s", err, line)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "checked %v; diagnostics %s", env.Checked, bytes.Join(func() [][]byte {
		var out [][]byte
		for _, d := range env.Diagnostics {
			out = append(out, d)
		}
		return out
	}(), []byte(",")))
	if env.Evaluation != nil {
		var obs []string
		for _, o := range env.Evaluation.Obligations {
			obs = append(obs, o.Name+" "+o.Status)
		}
		sort.Strings(obs)
		fmt.Fprintf(&b, "; %s %q", env.Evaluation.Status, obs)
	}
	return b.String()
}

// checkKindRun is one `ergo check DIR/...` in process: each printed
// package's answer, in order, the packages a proof answered (nil for the
// reference, which reads none), and the exit.
func checkKindRun(t *testing.T, dir string, c kindConfig, fresh, reference bool) (answers []string, paths []string, hits map[string]bool, exit string, whole bool) {
	t.Helper()
	if reference {
		os.Setenv("ERGO_BUILD", "full")
		defer os.Unsetenv("ERGO_BUILD")
	}
	hits = map[string]bool{}
	treeAccounted = func(path string, hit bool) {
		paths = append(paths, path)
		hits[path] = hit
	}
	defer func() { treeAccounted = nil }()
	opts := fileOptions{command: "check", target: report.Target, file: filepath.Join(dir, "..."), strict: c.strict, fresh: fresh}
	var out, errb bytes.Buffer
	err := recursiveCheckCommandIO(opts, &out, &errb)
	exit = fmt.Sprint(err)
	whole = strings.Contains(errb.String(), "0 checked (--fresh checks every one)")
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line != "" {
			answers = append(answers, checkAnswer(t, line))
		}
	}
	return answers, paths, hits, exit, whole
}

// TestCheckDefaultIsFresh is the law of `ergo check`'s proofs
// (AFFECTED-BY-DEFAULT items 9-10): over a seeded order of changes (the
// test law's corpus; a signature edit of lib that breaks uses, an
// edit of wire that unfeeds shape's law, and a type error, each undone
// after its step, the first two with the diagnostic of the unchanged
// package the default run must report; a comment, --strict and a new tool),
// each applied on the last, (a) the default run's answer of each
// package, verdict and diagnostics, and its exit equal --fresh's and the
// reference path's (no proof, no warm answer), on the tree's first run
// and its second, and (b) no proof answers a package after a change of
// the configuration or the tool, nor any in a --fresh run. (A proof may
// answer a package whose answer changed since the last run: a revert to
// a proved tree; (a) holds it to the truth.) No import's interface
// is in the key: a package with a diagnostic takes no proof
// (TestCheckProofNeverAnswersADiagnostic). Mutants
// check-key-drops-source, check-key-drops-tool, check-fresh-reads-proofs.
func TestCheckDefaultIsFresh(t *testing.T) {
	for _, seed := range kindSeeds(t) {
		t.Setenv("ERGO_CACHE", t.TempDir())
		var c kindConfig
		withTool(t, &c)
		dir := t.TempDir()
		files := checkFixture()
		writeFiles(t, dir, files)
		prev := map[string]string{}
		seedRun := func() {
			answers, paths, _, _, _ := checkKindRun(t, dir, c, false, false)
			for i, p := range paths {
				if i < len(answers) {
					prev[p] = answers[i]
				}
			}
		}
		seedRun()
		seedRun() // the second run keeps what the first stored law verdicts for
		order := rand.New(rand.NewPCG(seed, 0)).Perm(len(checkEdits))
		var applied []string
		for _, i := range order {
			edit := checkEdits[i]
			before := maps.Clone(files)
			edit.apply(files, &c)
			applied = append(applied, edit.name)
			removeExtra(t, dir, files)
			writeFiles(t, dir, files)
			got, paths, hits, gotExit, whole := checkKindRun(t, dir, c, false, false)
			full, _, freshHits, fullExit, _ := checkKindRun(t, dir, c, true, false)
			ref, _, _, refExit, _ := checkKindRun(t, dir, c, false, true)
			fail := func(format string, args ...any) {
				t.Helper()
				t.Fatalf("seed %d, changes %q: %s\ndefault %q (%s)\n--fresh %q (%s)\nreference %q (%s)\npackages %q, proved %v\nreplay: ERGO_PROOF_SEED=%d go test -count=1 -run '^TestCheckDefaultIsFresh$' ./cmd/ergo", seed, applied, fmt.Sprintf(format, args...), got, gotExit, full, fullExit, ref, refExit, paths, hits, seed)
			}
			for p, hit := range freshHits {
				if hit {
					fail("--fresh read the proof of %s", p)
				}
			}
			if !slices.Equal(got, ref) || !slices.Equal(full, ref) || gotExit != refExit || fullExit != refExit {
				fail("the answers differ")
			}
			if edit.broken != "" && !slices.ContainsFunc(got, func(a string) bool { return strings.Contains(a, `"file":"`+edit.broken+`"`) }) {
				fail("the default run reports no diagnostic of %s", edit.broken)
			}
			if whole && edit.all {
				// The request's kept answer, after a change of its
				// configuration or tool (a file the check does not read,
				// lib/data.txt, may change under it; (a) holds it).
				fail("a configuration or tool change was answered whole by the request's kept answer")
			}
			for i, p := range paths {
				if i >= len(ref) {
					break
				}
				if hits[p] && edit.all {
					fail("a proof answered %s after its configuration or its tool changed", p)
				}
				prev[p] = ref[i]
			}
			// Again on the same tree: what this tree's runs kept now
			// answers, and must answer the same.
			warm, _, _, warmExit, _ := checkKindRun(t, dir, c, false, false)
			if !slices.Equal(warm, ref) || warmExit != refExit {
				fail("the second default run on the tree answers %q (%s)", warm, warmExit)
			}
			if edit.transient {
				files = before
				removeExtra(t, dir, files)
				writeFiles(t, dir, files)
			}
		}
	}
}

// TestCheckProofNeverAnswersADiagnostic holds the static half of a check
// proof's reach (checkcut.go, replayWhy): every package is checked again
// on every request, and one whose check now has a diagnostic is never
// answered from its proof, whatever its key holds. The CLI reaches the
// rule through no edit today (a tree with a diagnostic takes no shared
// load, and an answer whose law runs elsewhere names its folder and is
// never kept), so it is held here directly: a proved package, given a
// diagnostic, misses. Mutant check-replays-a-diagnostic.
func TestCheckProofNeverAnswersADiagnostic(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	dir := t.TempDir()
	writeFiles(t, dir, checkFixture())
	opts := fileOptions{command: "check", target: report.Target, file: filepath.Join(dir, "...")}
	for range 2 {
		var out, errb bytes.Buffer
		if err := recursiveCheckCommandIO(opts, &out, &errb); err != nil {
			t.Fatalf("the fixture does not check: %v\n%s", err, errb.String())
		}
	}
	tree := startTree(opts)
	_, loads, ok := loadSharedFS(opts, opts.platform, nil)
	if tree == nil || !ok {
		t.Fatal("no proof store or no shared load")
	}
	for _, l := range loads {
		if l.analysis.Root().Path != "m/uses" {
			continue
		}
		if _, hit := tree.replay(l.analysis); !hit {
			t.Fatalf("m/uses is not proved: %q", tree.misses)
		}
		a := l.analysis
		a.Diagnostics = append(slices.Clone(a.Diagnostics), report.Diagnostic{Code: "S104", File: "uses/uses.ergo", Message: "unknown name Half"})
		if out, hit := tree.replay(a); hit {
			t.Fatalf("a proof answered a package whose check has a diagnostic:\n%s", out)
		}
		return
	}
	t.Fatal("no load of m/uses")
}

// fmtCorpus are the fmt law's files: a formatted file, one that is not,
// and one that does not parse until an edit fixes it.
var fmtCorpus = map[string]string{
	"a.ergo": "// Package a.\n\n// A is one.\nfunc A() int {\n\t1\n}\n",
	"b.ergo": "func B( ) int {   2 }\n",
	"c.ergo": "func C() int {\n",
}

var fmtEdits = []kindEdit{
	{name: "unformat a", apply: func(f map[string]string, _ *kindConfig) { replaceIn(f, "a.ergo", "func A() int {", "func A( ) int {") }},
	{name: "format a", apply: func(f map[string]string, _ *kindConfig) { replaceIn(f, "a.ergo", "func A( ) int {", "func A() int {") }},
	{name: "format b", apply: func(f map[string]string, _ *kindConfig) { f["b.ergo"] = "func B() int {\n\t2\n}\n" }},
	{name: "comment", apply: func(f map[string]string, _ *kindConfig) { replaceIn(f, "a.ergo", "// A is one.", "// A is the one.") }},
	{name: "fix c", apply: func(f map[string]string, _ *kindConfig) { f["c.ergo"] = "func C() int {\n\t3\n}\n" }},
	{name: "break c", apply: func(f map[string]string, _ *kindConfig) { f["c.ergo"] = "func C( ) int { 3\n" }},
	{name: "tool version", all: true, apply: func(_ map[string]string, c *kindConfig) { c.tool = newTool() }},
}

// fmtKindRun is one `ergo fmt --check` of dir's files: each file's
// answer (changed, digests, failure), the files a proof answered, and
// the failures.
func fmtKindRun(t *testing.T, dir string, names []string, proofs bool) (answers map[string]string, proved map[string]bool) {
	t.Helper()
	opts := fmtOptions{check: true}
	for _, n := range names {
		opts.files = append(opts.files, filepath.Join(dir, n))
	}
	if proofs {
		opts.proofs = startFmtProofs(false)
		if opts.proofs == nil {
			t.Fatal("no proof store")
		}
	}
	answers, proved = map[string]string{}, map[string]bool{}
	// One request per file: a file that does not parse ends a request.
	for _, file := range opts.files {
		one := opts
		one.files = []string{file}
		rep, err := formatFiles(one)
		name := filepath.Base(file)
		answers[name] = fmt.Sprintf("error %v", err != nil)
		for _, f := range rep.Files {
			answers[name] += fmt.Sprintf("; changed %v in %s out %s completed %v", f.Changed, f.InputDigest, f.OutputDigest, f.Completed)
			proved[name] = proved[name] || f.Proof != ""
		}
		for _, f := range rep.Failures {
			answers[name] += "; " + f.Code
		}
	}
	return answers, proved
}

// TestFormatDefaultIsFresh is the law of `ergo fmt`'s proofs
// (AFFECTED-BY-DEFAULT items 9-10): over a seeded order of edits (a file
// unformatted and formatted again, a comment, a file that stops and
// starts parsing, a new formatter), each applied on the last, each file's
// answer with proofs equals its answer without, and no proof answers a
// file after the tool changed; (a) holds a proof of a reverted file to
// the truth.
// Mutants fmt-proof-keeps-changed, fmt-key-drops-tool.
func TestFormatDefaultIsFresh(t *testing.T) {
	for _, seed := range kindSeeds(t) {
		t.Setenv("ERGO_CACHE", t.TempDir())
		var c kindConfig
		withTool(t, &c)
		dir := t.TempDir()
		files := map[string]string{}
		var names []string
		for name, src := range fmtCorpus {
			files[name] = src
			names = append(names, name)
		}
		sort.Strings(names)
		writeFiles(t, dir, files)
		prev, _ := fmtKindRun(t, dir, names, true)
		order := rand.New(rand.NewPCG(seed, 0)).Perm(len(fmtEdits))
		var applied []string
		for _, i := range order {
			edit := fmtEdits[i]
			edit.apply(files, &c)
			applied = append(applied, edit.name)
			writeFiles(t, dir, files)
			got, proved := fmtKindRun(t, dir, names, true)
			ref, _ := fmtKindRun(t, dir, names, false)
			for _, name := range names {
				fail := func(format string, args ...any) {
					t.Helper()
					t.Fatalf("seed %d, changes %q, file %s: %s\ndefault   %s\nreference %s\nbefore    %s\nreplay: ERGO_PROOF_SEED=%d go test -count=1 -run '^TestFormatDefaultIsFresh$' ./cmd/ergo", seed, applied, name, fmt.Sprintf(format, args...), got[name], ref[name], prev[name], seed)
				}
				if got[name] != ref[name] {
					fail("the answers differ")
				}
				if proved[name] && edit.all {
					fail("a proof answered it after the formatter changed")
				}
			}
			prev = ref
		}
	}
}
