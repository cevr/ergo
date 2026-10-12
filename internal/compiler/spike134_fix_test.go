package compiler

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// Spike #134 option H, review 2 M1: the ef fix prototype. Inline cases show
// each outcome; TestSpike134FixPreservesBehaviourOnTheInventory runs the fix
// over every source the forced owned-fork rule refuses in the compiler suite
// (EFFRA_SPIKE134_DUMP, note §8.3) and proves it changes no behaviour.

const fixPrelude = `error Bad
effect fn quick() -> string { "quick" }
effect fn bad() -> string raises { Bad } { fail Bad }
effect fn wait() -> string uses { Clock } {
    run Clock.sleep(10ms)
    "waited"
}
`

func compileMode(source string, owned bool) *Result {
	previous, had := os.LookupEnv("EFFRA_SPIKE134_OWNED")
	if owned {
		os.Setenv("EFFRA_SPIKE134_OWNED", "all")
	} else {
		os.Unsetenv("EFFRA_SPIKE134_OWNED")
	}
	defer func() {
		if had {
			os.Setenv("EFFRA_SPIKE134_OWNED", previous)
		} else {
			os.Unsetenv("EFFRA_SPIKE134_OWNED")
		}
	}()
	return CompileFor(source, "go")
}

func TestSpike134FixWrapsOnlyInertRegions(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
		reason           string
	}{
		{"join", `effect fn f() -> string { let h = fork quick(); run h.join() }`,
			`effect fn f() -> string { scope { let h = fork quick(); run h.join() } }`, ""},
		{"let join", `effect fn f() -> string uses { Console } {
    let h = fork quick()
    run Console.log("started")
    let v = run h.join()
    v + "!"
}`, `effect fn f() -> string uses { Console } {
    let v = scope {
        let h = fork quick()
        run Console.log("started")
        run h.join()
    }
    v + "!"
}`, ""},
		{"interrupt", `effect fn f() -> void uses { Clock } { let h = fork wait(); run h.interrupt() }`,
			`effect fn f() -> void uses { Clock } { scope { let h = fork wait(); run h.interrupt() } }`, ""},
		{"fire and forget", `effect fn f() -> string { let h = fork quick(); "x" }`, "", fixFireAndForget},
		{"bare fork", `effect fn f() -> string { fork quick(); "x" }`, "", fixFireAndForget},
		{"returned handle", `effect fn f() -> Fiber<string> { let h = fork quick(); h }`, "", fixHandleEscapes},
		{"acting region", `effect fn f() -> string raises { Bad } { let h = fork quick(); let b = run bad(); run h.join() }`, "", fixRegionActs},
		{"early failure", `effect fn f() -> string raises { Bad } {
    let a = fork bad()
    let b = fork quick()
    let x = run a.join()
    run b.join()
}`, "", fixEarlyFailure},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Spike134Fix(fixPrelude + c.body)
			if c.reason != "" {
				if len(got.Reports) == 0 || got.Reports[0].Reason != c.reason || got.Source != fixPrelude+c.body {
					t.Fatalf("want an unchanged source and report %q, got %+v\n%s", c.reason, got.Reports, got.Source)
				}
				return
			}
			if len(got.Reports) != 0 || got.Source != fixPrelude+c.want {
				t.Fatalf("fix:\n%s\nwant:\n%s\nreports %+v", got.Source, fixPrelude+c.want, got.Reports)
			}
			if r := compileMode(got.Source, true); !r.Checked {
				t.Fatalf("fixed source refused under the owned rule: %+v", r.Diagnostics)
			}
		})
	}
}

func diagnosticKey(r *Result) string {
	keys := []string{}
	for _, d := range r.Diagnostics {
		keys = append(keys, d.Code+" "+d.Message)
	}
	sort.Strings(keys)
	return strings.Join(keys, "\n")
}

type fixRun struct {
	file              string
	legacyGo, fixedGo string
	legacyJS, fixedJS string
}

// TestSpike134FixPreservesBehaviourOnTheInventory is the M1 proof. For each
// refused source: the fix either wraps every refused fork, after which the
// owned rule admits it with exactly the legacy diagnostics, or it reports
// the forks it leaves; and every wrapped program that checks and has a main
// prints the same output and exits the same way on both targets as the
// legacy program.
func TestSpike134FixPreservesBehaviourOnTheInventory(t *testing.T) {
	corpus := os.Getenv("EFFRA_SPIKE134_FIX_CORPUS")
	if corpus == "" {
		t.Skip("set EFFRA_SPIKE134_FIX_CORPUS to the EFFRA_SPIKE134_DUMP directory")
	}
	files, err := filepath.Glob(filepath.Join(corpus, "*.ef"))
	if err != nil || len(files) == 0 {
		t.Fatalf("empty corpus %s: %v", corpus, err)
	}
	sort.Strings(files)
	counts := map[string]int{}
	reasons := map[string]int{}
	var runs []fixRun
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		source := string(raw)
		legacy := compileMode(source, false)
		fixed := Spike134Fix(source)
		if out := os.Getenv("EFFRA_SPIKE134_FIX_OUT"); out != "" && fixed.Wrapped > 0 {
			_ = os.WriteFile(filepath.Join(out, filepath.Base(file)), []byte(fixed.Source), 0o644)
		}
		owned := compileMode(fixed.Source, true)
		legacyFixed := compileMode(fixed.Source, false)
		for _, report := range fixed.Reports {
			reasons[report.Reason]++
		}
		ownerRefusal := false
		for _, d := range owned.Diagnostics {
			if d.Code == "EF002" && strings.HasPrefix(d.Message, "fork needs an owner") {
				ownerRefusal = true
			}
		}
		switch {
		case diagnosticKey(legacyFixed) != diagnosticKey(legacy):
			counts["bug: the fix changed legacy diagnostics"]++
			t.Errorf("%s: legacy diagnostics changed:\n%s\n---\n%s", file, diagnosticKey(legacy), diagnosticKey(legacyFixed))
		case len(fixed.Reports) > 0:
			if fixed.Wrapped > 0 {
				counts["manual, partly wrapped"]++
			} else {
				counts["manual"]++
			}
		case ownerRefusal:
			counts["bug: unreported refusal"]++
			t.Errorf("%s: owned rule still refuses the fixed source without a report:\n%s", file, fixed.Source)
		case diagnosticKey(owned) != diagnosticKey(legacy):
			// The H reading of handles can differ from today's only where a
			// handle is used other than as a fiber operation's receiver, which
			// the fix never wraps; record it rather than fail.
			counts["wrapped, diagnostics differ"]++
			t.Errorf("%s: owned diagnostics differ from legacy:\n%s\n---\n%s", file, diagnosticKey(legacy), diagnosticKey(owned))
		default:
			counts["wrapped, same diagnostics"]++
			if legacy.Checked && owned.Checked && strings.Contains(source, "effect fn main(") && fixed.Wrapped > 0 {
				run := fixRun{file: file}
				if run.legacyGo, err = emitGoForRun(legacy); err != nil {
					counts["wrapped, not emitted"]++
					continue
				}
				if run.fixedGo, err = emitGoForRun(owned); err != nil {
					t.Errorf("%s: fixed source does not emit Go but legacy does: %v", file, err)
					continue
				}
				run.legacyJS, _ = emitJSForRun(source, false)
				run.fixedJS, _ = emitJSForRun(fixed.Source, true)
				runs = append(runs, run)
			}
		}
	}
	var mu sync.Mutex
	same, differ := 0, 0
	jobs := make(chan fixRun)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for run := range jobs {
				goLegacy := runGoSource(t, run.legacyGo)
				goFixed := runGoSource(t, run.fixedGo)
				jsLegacy, jsFixed := "", ""
				if run.legacyJS != "" && run.fixedJS != "" {
					jsLegacy = runJSSource(t, run.legacyJS)
					jsFixed = runJSSource(t, run.fixedJS)
				}
				mu.Lock()
				if goLegacy != goFixed || jsLegacy != jsFixed {
					differ++
					t.Errorf("%s: behaviour changed\ngo legacy %q\ngo fixed  %q\njs legacy %q\njs fixed  %q", run.file, goLegacy, goFixed, jsLegacy, jsFixed)
				} else {
					same++
				}
				mu.Unlock()
			}
		}()
	}
	for _, run := range runs {
		jobs <- run
	}
	close(jobs)
	wg.Wait()
	keys := []string{}
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("sources %-40s %d", k, counts[k])
	}
	keys = keys[:0]
	for k := range reasons {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("reported fork: %s: %d", k, reasons[k])
	}
	t.Logf("corpus %d sources; ran %d wrapped programs on both targets: %d same, %d differ", len(files), len(runs), same, differ)
}

func emitGoForRun(r *Result) (string, error) {
	generated, application, err := emitGoApplication(r, GoGenerationBuild)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "spike134-fix-go-")
	if err != nil {
		return "", err
	}
	if err := application.WriteRuntime(dir); err != nil {
		return "", err
	}
	for name, content := range map[string]string{"go.mod": "module effra.generated\n\ngo 1.27\n", "main.go": generated} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func emitJSForRun(source string, owned bool) (string, error) {
	previous, had := os.LookupEnv("EFFRA_SPIKE134_OWNED")
	if owned {
		os.Setenv("EFFRA_SPIKE134_OWNED", "all")
	} else {
		os.Unsetenv("EFFRA_SPIKE134_OWNED")
	}
	r := CompileFor(source, "js")
	if had {
		os.Setenv("EFFRA_SPIKE134_OWNED", previous)
	} else {
		os.Unsetenv("EFFRA_SPIKE134_OWNED")
	}
	if !r.Checked {
		return "", fmt.Errorf("js check failed")
	}
	entry, _, err := r.Emit(true)
	return entry, err
}

// runGoSource builds and runs the module in dir and returns its output and
// exit status; the directory is removed afterwards.
func runGoSource(t *testing.T, dir string) string {
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "native")
	if output, err := runGoCommand(dir, "build", "-o", binary, "."); err != nil {
		return "build failed: " + string(output)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary).CombinedOutput()
	return fmt.Sprintf("%s|exit=%v", output, exitStatus(err))
}

func runJSSource(t *testing.T, entry string) string {
	dir := writeJSModule(t, map[string]string{"entry.mjs": entry})
	node, err := exec.LookPath("node")
	if err != nil {
		return "no node"
	}
	main, _ := filepath.Abs(filepath.Join(dir, "entry.mjs"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, node, "--preserve-symlinks", "--preserve-symlinks-main", main).CombinedOutput()
	return fmt.Sprintf("%s|exit=%v", output, exitStatus(err))
}

func exitStatus(err error) string {
	if err == nil {
		return "0"
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return fmt.Sprint(exit.ExitCode())
	}
	return err.Error()
}
