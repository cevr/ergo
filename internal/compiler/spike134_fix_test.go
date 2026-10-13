package compiler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// Spike #134 option H, review 2 M1 and review 3 Majors 1-2: the ef fix
// prototype. Inline cases show each outcome; the counterexamples of review 3
// are a refusal (f1) and a documented, asserted owner-tree difference (f2);
// TestSpike134FixPreservesBehaviourUnderCancellation runs wrapped regions
// under a deadline and an interrupt; TestSpike134FixPreservesBehaviourOnTheInventory
// runs the fix over every source the forced owned-fork rule refuses in the
// compiler suite (EFFRA_SPIKE134_DUMP, note §8.3) and counts each target
// separately.

const fixPrelude = `error Bad
effect fn quick() -> string { "quick" }
effect fn bad() -> string raises { Bad } { fail Bad }
effect fn wait() -> string uses { Clock } {
    run Clock.sleep(10ms)
    "waited"
}
effect fn echo(text: string) -> string { text }
`

func compileMode(source string, owned bool) *Result {
	return compileModeFor(source, owned, "go")
}

func compileModeFor(source string, owned bool, target string) *Result {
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
	return CompileFor(source, target)
}

func TestSpike134FixWrapsOnlyInertRegions(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
		reason           string
	}{
		{"join", `effect fn f() -> string { let h = fork quick(); run h.join() }`,
			`effect fn f() -> string { scope { let h = fork quick(); run h.join() } }`, ""},
		{"let join with a pure local", `effect fn f() -> string {
    let h = fork quick()
    let ready = 1 == 1
    let v = run h.join()
    v + "!"
}`, `effect fn f() -> string {
    let v = scope {
        let h = fork quick()
        let ready = 1 == 1
        run h.join()
    }
    v + "!"
}`, ""},
		{"two children", `effect fn f() -> string {
    let a = fork quick()
    let b = fork echo("b")
    let x = run a.join()
    run b.join()
}`, `effect fn f() -> string {
    scope {
        let a = fork quick()
        let b = fork echo("b")
        let x = run a.join()
        run b.join()
    }
}`, ""},
		{"interrupt", `effect fn f() -> void uses { Clock } { let h = fork wait(); run h.interrupt() }`,
			`effect fn f() -> void uses { Clock } { scope { let h = fork wait(); run h.interrupt() } }`, ""},
		{"pure operand", `effect fn f() -> string { let h = fork echo("plain"); run h.join() }`,
			`effect fn f() -> string { scope { let h = fork echo("plain"); run h.join() } }`, ""},
		{"fire and forget", `effect fn f() -> string { let h = fork quick(); "x" }`, "", fixFireAndForget},
		{"bare fork", `effect fn f() -> string { fork quick(); "x" }`, "", fixFireAndForget},
		{"returned handle", `effect fn f() -> Fiber<string> { let h = fork quick(); h }`, "", fixHandleEscapes},
		{"acting region", `effect fn f() -> string raises { Bad } { let h = fork quick(); let b = run bad(); run h.join() }`, "", fixRegionActs},
		{"acting operand", `effect fn f() -> string { let h = fork echo(run quick()); run h.join() }`, "", fixOperandActs},
		{"computed operand", `effect fn f() -> string { let h = fork echo("a" + "b"); run h.join() }`, "", fixOperandActs},
		{"acting fallback", `effect fn f() -> string { let h = fork bad(); run h.join().catch<Bad>(run quick()) }`, "", fixRegionHandler},
		{"pure fallback", `effect fn f() -> string { let h = fork bad(); run h.join().catch<Bad>("caught") }`, "", fixRegionHandler},
		{"handler on the fork operand", `effect fn f() -> string { let h = fork bad().catch<Bad>("caught"); run h.join() }`, "", fixRegionHandler},
		{"builtin service call in the region", `effect fn f() -> string uses { Console } { let h = fork quick(); run Console.log("started"); run h.join() }`, "", fixRegionActs},
		{"sleep in the region", `effect fn f() -> string uses { Clock } { let h = fork quick(); run Clock.sleep(1ms); run h.join() }`, "", fixRegionActs},
		{"arithmetic in the region", `effect fn f() -> string { let h = fork quick(); let n = 1 + 2; run h.join() }`, "", fixRegionActs},
		{"observation nested in a call", `effect fn f() -> void uses { Console } { let h = fork quick(); run Console.log(run h.join()) }`, "", fixRegionActs},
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

// Review 3, f1: an acquisition inside a fork operand runs under the caller's
// owner before the fork. Wrapping would move it into the new scope and
// release it early, so the fix refuses and reports the fork.
func TestSpike134FixRefusesAnActingForkOperand(t *testing.T) {
	source := `effect fn readOnly() -> string raises { IoError } uses { Files } {
    let file = run Files.openRead("../../examples/fixture.txt")
    run Files.readText(file)
}
effect fn echo(text: string) -> string { text }
effect fn sample() -> void uses { Files, Runtime, Console } {
    let h = fork echo(run readOnly().catch<IoError>("missing"))
    run h.join()
    let state = run Runtime.inspect()
    run Console.log(state)
}
effect fn main() -> void {
    run sample().provide<Files>(LiveFiles).provide<Runtime>(RuntimeLive).provide<Console>(Stdout)
}
`
	got := Spike134Fix(source)
	if got.Wrapped != 0 || got.Source != source || len(got.Reports) != 1 || got.Reports[0].Reason != fixOperandActs {
		t.Fatalf("want the f1 fork refused with %q, got wrapped=%d reports=%+v", fixOperandActs, got.Wrapped, got.Reports)
	}
}

// Review 4, Major 1: the fix must never trust a call by its name or by the
// purity of its operands. r1 (a recover handler that acquires a file), r2 (a
// recover handler that forks a child, partly wrapped in review 4's run) and
// r8 (a Clock provided by an impl that acquires) each changed resources or
// output when wrapped. Each is refused with its reason and left unchanged.
func TestSpike134FixRefusesReviewFourCounterexamples(t *testing.T) {
	for _, c := range []struct{ name, source, reason string }{
		{"r1 acquiring recover handler", `error Bad
effect fn bad() -> string raises { Bad } { fail Bad }
effect fn reopen(e: Bad) -> string raises { IoError } uses { Files } {
    let file = run Files.openRead("../../examples/fixture.txt")
    run Files.readText(file)
}
effect fn sample() -> void raises { IoError } uses { Files, Runtime, Console } {
    let h = fork bad()
    let v = run h.join().recover<Bad>(reopen)
    run Console.log(v)
    let state = run Runtime.inspect()
    run Console.log(state)
}
effect fn main() -> void raises { IoError } {
    run sample().provide<Files>(LiveFiles).provide<Runtime>(RuntimeLive).provide<Console>(Stdout)
}
`, fixRegionHandler},
		{"r2 forking recover handler", `error Bad
effect fn bad() -> string raises { Bad } { fail Bad }
effect fn late() -> void uses { Clock, Console } {
    run Clock.sleep(30ms)
    run Console.log("late child")
}
effect fn spawnLate(e: Bad) -> string uses { Clock, Console } {
    let c = fork late()
    "recovered"
}
effect fn sample() -> void uses { Clock, Console } {
    let h = fork bad()
    let v = run h.join().recover<Bad>(spawnLate)
    run Console.log(v)
    run Clock.sleep(80ms)
    run Console.log("end")
}
effect fn main() -> void {
    run sample().provide<Clock>(LiveClock).provide<Console>(Stdout)
}
`, fixRegionHandler},
		{"r8 acquiring Clock", `effect fn quick() -> string { "quick" }
effect fn touch() -> void raises { IoError } uses { Files } {
    let file = run Files.openRead("../../examples/fixture.txt")
    void
}
impl Recording for Clock uses { Files } {
    effect fn sleep(milliseconds: i64) -> void { run touch().catch<IoError>(void) }
}
layer Rec provides { Clock } { Clock = Recording }
effect fn sample() -> void uses { Console, Runtime, Files, Clock } {
    let h = fork quick()
    run Clock.sleep(1)
    run h.join()
    let state = run Runtime.inspect()
    run Console.log(state)
}
effect fn main() -> void {
    run sample().provide(Rec).provide<Files>(LiveFiles).provide<Runtime>(RuntimeLive).provide<Console>(Stdout)
}
`, fixRegionActs},
	} {
		t.Run(c.name, func(t *testing.T) {
			if r := compileMode(c.source, false); !r.Checked {
				t.Fatalf("the counterexample must check under today's rules: %+v", r.Diagnostics)
			}
			got := Spike134Fix(c.source)
			if got.Wrapped != 0 || got.Source != c.source || len(got.Reports) == 0 {
				t.Fatalf("want the region refused and the source unchanged, got wrapped=%d reports=%+v", got.Wrapped, got.Reports)
			}
			for _, report := range got.Reports {
				if report.Function == "sample" && report.Reason != c.reason {
					t.Fatalf("want %q for sample's fork, got %+v", c.reason, got.Reports)
				}
			}
		})
	}
}

// Review 3, f2: with a pure operand the fix wraps, and everything the fix
// claims to preserve is preserved (output before the inspection, exit,
// resources), but the owner tree that Runtime.inspect reports after the
// region differs: the joined child is listed under the enclosing owner
// today and under the closed scope after the fix. The note documents this
// as the one observable difference; this test asserts exactly it (Go only:
// Runtime is a native service).
func TestSpike134FixOwnerTreeDifferenceIsDocumented(t *testing.T) {
	source := `effect fn echo(text: string) -> string { text }
effect fn sample() -> void uses { Runtime, Console } {
    let h = fork echo("plain")
    let v = run h.join()
    run Console.log(v)
    let state = run Runtime.inspect()
    run Console.log(state)
}
effect fn main() -> void {
    run sample().provide<Runtime>(RuntimeLive).provide<Console>(Stdout)
}
`
	got := Spike134Fix(source)
	if got.Wrapped != 1 || len(got.Reports) != 0 {
		t.Fatalf("want the f2 region wrapped, got wrapped=%d reports=%+v\n%s", got.Wrapped, got.Reports, got.Source)
	}
	legacy := strings.Split(strings.TrimSpace(runLegacy(t, func() string { return spike134RunGo(t, source) })), "\n")
	fixed := strings.Split(strings.TrimSpace(runOwned(t, func() string { return spike134RunGo(t, got.Source) })), "\n")
	if len(legacy) != 2 || len(fixed) != 2 || legacy[0] != "plain" || fixed[0] != "plain" {
		t.Fatalf("outputs before the inspection differ: legacy %q, fixed %q", legacy, fixed)
	}
	for _, same := range []string{`"resourceCount":0`} {
		if !strings.Contains(legacy[1], same) || !strings.Contains(fixed[1], same) {
			t.Fatalf("want %s on both sides: legacy %s, fixed %s", same, legacy[1], fixed[1])
		}
	}
	if !strings.Contains(legacy[1], `"children":1`) || !strings.Contains(fixed[1], `"children":0`) {
		t.Fatalf("the documented owner-tree difference changed: legacy %s, fixed %s", legacy[1], fixed[1])
	}
}

// runOwned runs f with the owned rule forced, so a fixed source is checked
// under the rule it was fixed for; runLegacy runs f under today's rules, so
// the legacy side stays legacy even in a forced run of the suite.
func runOwned(t *testing.T, f func() string) string {
	t.Helper()
	return runWithOwned(t, "all", f)
}

func runLegacy(t *testing.T, f func() string) string {
	t.Helper()
	return runWithOwned(t, "", f)
}

func runWithOwned(t *testing.T, value string, f func() string) string {
	t.Helper()
	previous, had := os.LookupEnv("EFFRA_SPIKE134_OWNED")
	t.Setenv("EFFRA_SPIKE134_OWNED", value)
	out := f()
	if had {
		os.Setenv("EFFRA_SPIKE134_OWNED", previous)
	} else {
		os.Unsetenv("EFFRA_SPIKE134_OWNED")
	}
	return out
}

// Review 3, Major 2: wrapped regions under cancellation. Each program has a
// fork-to-join region that a deadline or an interrupt cancels while the
// region is running. The legacy program (legacy rules) and the fixed program
// (owned rule) print the same and exit the same on both targets.
func TestSpike134FixPreservesBehaviourUnderCancellation(t *testing.T) {
	const helpers = `error Bad
effect fn slowLog(label: string) -> string uses { Clock, Console } {
    run Clock.sleep(60ms)
    run Console.log(label + " finished")
    label
}
effect fn failLate() -> string raises { Bad } uses { Clock } {
    run Clock.sleep(60ms)
    fail Bad
}
`
	for _, c := range []struct{ name, body, want string }{
		{"deadline during the region", `effect fn region() -> string uses { Clock, Console } {
    let h = fork slowLog("child")
    run h.join()
}
effect fn program() -> void uses { Clock, Console, Scheduler } {
    let v = run region().timeout(10).catch<Timeout>("timed out")
    run Console.log(v)
    run Clock.sleep(100ms)
    run Console.log("after")
}`, "timed out\nafter\n"},
		{"deadline over two children", `effect fn region() -> string raises { Bad } uses { Clock, Console } {
    let a = fork slowLog("a")
    let b = fork failLate()
    let x = run a.join()
    run b.join()
}
effect fn program() -> void raises { Bad } uses { Clock, Console, Scheduler } {
    let v = run region().timeout(10).catch<Timeout>("timed out")
    run Console.log(v)
    run Clock.sleep(100ms)
    run Console.log("after")
}`, ""},
		{"interrupt during the region", `effect fn worker() -> string uses { Clock, Console } {
    let h = fork slowLog("child")
    run h.join()
}
effect fn program() -> void uses { Clock, Console } {
    scope {
        let w = fork worker()
        run Clock.sleep(10ms)
        run w.interrupt()
    }
    run Clock.sleep(100ms)
    run Console.log("after")
}`, "after\n"},
		{"deadline after the region", `effect fn region() -> string uses { Clock, Console } {
    let h = fork slowLog("child")
    let v = run h.join()
    run Clock.sleep(600s)
    v
}
effect fn program() -> void uses { Clock, Console, Scheduler } {
    let v = run region().timeout(100).catch<Timeout>("timed out")
    run Console.log(v)
}`, "child finished\ntimed out\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := helpers + c.body + `
effect fn main() -> void raises { Bad } {
    run program().provide<Clock>(LiveClock).provide<Console>(Stdout).provide<Scheduler>(LiveScheduler)
}
`
			if r := compileMode(source, false); !r.Checked {
				t.Fatalf("legacy source does not check: %+v", r.Diagnostics)
			}
			fixed := Spike134Fix(source)
			if fixed.Wrapped == 0 || len(fixed.Reports) != 0 {
				t.Fatalf("want every region wrapped, got wrapped=%d reports=%+v\n%s", fixed.Wrapped, fixed.Reports, fixed.Source)
			}
			legacyGo := runLegacy(t, func() string { return spike134RunGo(t, source) })
			legacyJS := runLegacy(t, func() string { return spike134RunJS(t, source) })
			fixedGo := runOwned(t, func() string { return spike134RunGo(t, fixed.Source) })
			fixedJS := runOwned(t, func() string { return spike134RunJS(t, fixed.Source) })
			if legacyGo != fixedGo || legacyJS != fixedJS || legacyGo != legacyJS {
				t.Fatalf("behaviour changed:\ngo legacy %q\ngo fixed  %q\njs legacy %q\njs fixed  %q\n%s", legacyGo, fixedGo, legacyJS, fixedJS, fixed.Source)
			}
			if c.want != "" && legacyGo != c.want {
				t.Fatalf("legacy output %q, want %q", legacyGo, c.want)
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

// fixRun is one program executed original against fixed. kind is "wrapped"
// (the fixed source runs under the owned rule) or "partly" (the fixed source
// still has reported forks, so both run under legacy rules). clock says how
// time is observed (review 5, Minor 1): "no time" programs read no clock and
// run live; "virtual time" programs are run as one ef test case under the
// harness's TestScheduler (virtualHarness), so every deadline fires in one
// prescribed order on both sides; "tie" programs race (spike134TieTimed), so
// their output depends on scheduling whatever the clock. A tie program that
// reads a clock is sampled under virtual time and live (live holds those
// builds); a clock-free one is sampled live only, and its run carries no
// virtual builds. Tie programs are compared by their realized outcome sets
// and reported apart from the plain count (review 6, Minor 1).
type fixRun struct {
	file, kind, clock string
	legacyGo, fixedGo string
	legacyJS, fixedJS string
	live              *fixRun
}

// tieProgram is an inventory program whose output depends on a scheduling
// race, with the outputs its race admits (each printed by a successful exit).
type tieProgram struct {
	race     string
	outcomes []string
}

// spike134TieTimed are the inventory programs whose output depends on a
// scheduling race (review 5, Minor 1; review 6, Minor 1). A program belongs
// here because it can race, not because it reads a clock: two deadlines at
// one instant, a child's failure racing its owner, or an interrupt racing a
// child's first step. They are sampled, never compared by one sample. The
// list is kept by hand and fails safe: a race missing from it shows up as a
// plain comparison that differs, which fails the test (note §8.3).
var spike134TieTimed = map[string]tieProgram{
	"0f52323ae0ca6f8b.ef": {
		race:     "a child's Scheduler.sleep(40) then fail Boom races the parent's .timeout(40): equal deadlines",
		outcomes: []string{"Boom\n", "Timeout\n"},
	},
	"e5ad7dc6aea1e0d1.ef": {
		race:     "a child that fails at once races its parent's Scheduler.sleep(1): the child's failure or the parent's result reaches the owner first",
		outcomes: []string{"a\n", "inner\n"},
	},
	"bd7c80cc9b3b11d3.ef": {
		race:     "an interrupt races the child's fail A: before the child's first step it interrupts, after it Interrupt returns the retained A",
		outcomes: []string{"done\n", "handled\n"},
	},
}

// tieSamples is the number of runs per side, target and clock that a tie
// program starts with. When the realized outcome sets differ, the side that
// lacks an outcome draws tieSamples more at a time, up to its budget
// (review 6, Optional 1): a Go run is a native process start, a JS run a
// Node start, so the Go budget is larger.
const (
	tieSamples  = 20
	tieBudgetGo = 2000
	tieBudgetJS = 400
)

// virtualHarnessCase runs the program's main as one ef test case: the case's
// TestScheduler replaces LiveScheduler, and one strong adjustment far past
// every deadline the program sets fires them all in deadline order, each
// after the managed work it released has settled (docs/testing.md).
const virtualHarnessCase = `
effect fn test_inventory() -> void uses { Scheduler } {
    scope {
        let work = fork inventoryMain()
        run Scheduler.advance(1000000)
        run work.join()
    }
}
`

// virtualHarness rewrites a program whose only time source is
// `.provide<Scheduler>(LiveScheduler)` inside its `effect fn main() -> void`,
// written last, into an ef test file: main becomes inventoryMain, which uses
// Scheduler instead of providing LiveScheduler, and virtualHarnessCase runs
// it. The rewrite is the same text edit on the legacy and the fixed source,
// and the fix never edits main's provisions. ok is false when the program
// does not have that shape.
func virtualHarness(source string) (string, bool) {
	const live = ".provide<Scheduler>(LiveScheduler)"
	headers := mainHeader.FindAllStringSubmatchIndex(source, -1)
	if len(headers) != 1 || strings.Contains(source, "LiveClock") {
		return "", false
	}
	at, end := headers[0][0], headers[0][1]
	raises := ""
	if headers[0][2] >= 0 {
		raises = source[headers[0][2]:headers[0][3]]
	}
	if strings.Contains(source[:at], "LiveScheduler") {
		return "", false
	}
	header := "effect fn inventoryMain() -> void" + raises + " uses { Scheduler } {"
	body := source[end:]
	for _, line := range strings.Split(body, "\n")[1:] {
		if line != "" && line != "}" && line[0] != ' ' && line[0] != '\t' {
			return "", false
		}
	}
	body = strings.ReplaceAll(body, live, "")
	if strings.Contains(body, "LiveScheduler") {
		return "", false
	}
	return source[:at] + header + body + virtualHarnessCase, true
}

// mainHeader matches `effect fn main() -> void {`, optionally with an empty
// raises row.
var mainHeader = regexp.MustCompile(`effect fn main\(\) -> void( raises \{\s*\})? \{`)

// usesLiveTime reports a program that reads wall-clock time.
func usesLiveTime(source string) bool {
	return strings.Contains(source, "LiveScheduler") || strings.Contains(source, "LiveClock")
}

// TestSpike134FixPreservesBehaviourOnTheInventory is the migration proof
// (review 2 M1, review 3 Major 2). For each refused source: the fix either
// wraps every refused fork, after which the owned rule admits it with
// exactly the legacy diagnostics, or it reports the forks it leaves. Every
// fixed program that checks and has a main, fully or partly wrapped, is run
// original against fixed. Each target is counted on its own: a Go run must
// emit and build, a JS run must check, emit and run, and a source whose
// legacy JS check refuses native services is counted apart, never as equal.
// Evidence is deterministic, or sampled where the program races (review 5,
// Minor 1; review 6, Minor 1): a program that reads no clock runs live once
// per side; a program that reads wall-clock time runs once per side under
// the harness's virtual time (virtualHarness); the programs whose output
// depends on a scheduling race (spike134TieTimed), with or without a clock,
// are sampled per side, and their realized outcome sets must be equal. They
// are counted apart from the plain comparisons.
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
		runnable := legacy.Checked && strings.Contains(source, "effect fn main(") && fixed.Wrapped > 0
		switch {
		case diagnosticKey(legacyFixed) != diagnosticKey(legacy):
			counts["bug: the fix changed legacy diagnostics"]++
			t.Errorf("%s: legacy diagnostics changed:\n%s\n---\n%s", file, diagnosticKey(legacy), diagnosticKey(legacyFixed))
		case len(fixed.Reports) > 0:
			if fixed.Wrapped == 0 {
				counts["manual"]++
				continue
			}
			counts["manual, partly wrapped"]++
			if runnable {
				// The fixed source is legal under today's rules only, so both
				// sides run under them.
				if run, ok := prepareInventoryRun(t, counts, file, "partly", source, legacy, fixed.Source, false, legacyFixed); ok {
					runs = append(runs, run)
				}
			}
		case ownerRefusal:
			counts["bug: unreported refusal"]++
			t.Errorf("%s: owned rule still refuses the fixed source without a report:\n%s", file, fixed.Source)
		case diagnosticKey(owned) != diagnosticKey(legacy):
			counts["bug: wrapped, diagnostics differ"]++
			t.Errorf("%s: owned diagnostics differ from legacy:\n%s\n---\n%s", file, diagnosticKey(legacy), diagnosticKey(owned))
		default:
			counts["wrapped, same diagnostics"]++
			if runnable {
				if run, ok := prepareInventoryRun(t, counts, file, "wrapped", source, legacy, fixed.Source, true, owned); ok {
					runs = append(runs, run)
				}
			}
		}
	}
	var mu sync.Mutex
	tally := map[string]int{}
	jobs := make(chan fixRun)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for run := range jobs {
				if run.clock == "tie" {
					// Tie programs are compared by distribution and reported
					// apart from the plain count.
					sampleTie(t, &mu, tally, run)
					continue
				}
				label := run.kind + " (" + run.clock + ")"
				runGo, runJS := runGoSource, func(entry string) (string, error) { return runJSSource(t, entry) }
				if run.clock != "no time" {
					runGo = func(dir string) (string, error) { return harnessOutcome(runGoSource(dir)) }
					runJS = func(module string) (string, error) { return harnessOutcome(runJSTests(t, module)) }
				}
				goLegacy, errLegacy := runGo(run.legacyGo)
				goFixed, errFixed := runGo(run.fixedGo)
				mu.Lock()
				switch {
				case errLegacy != nil || errFixed != nil:
					tally[label+" go: build or run error"]++
					t.Errorf("%s: go build or run error: legacy %v, fixed %v", run.file, errLegacy, errFixed)
				case goLegacy != goFixed && ownerTreeNormalized(goLegacy) == ownerTreeNormalized(goFixed):
					// The one documented difference (review 3, f2): only the
					// owner tree that Runtime.inspect reports differs.
					tally[label+" go: same except the documented owner tree"]++
				case goLegacy != goFixed:
					tally[label+" go: differ"]++
					t.Errorf("%s: go behaviour changed\nlegacy %q\nfixed  %q", run.file, goLegacy, goFixed)
				default:
					tally[label+" go: same"]++
				}
				mu.Unlock()
				if run.legacyJS != "" {
					jsLegacy, errLegacy := runJS(run.legacyJS)
					jsFixed, errFixed := runJS(run.fixedJS)
					mu.Lock()
					switch {
					case errLegacy != nil || errFixed != nil:
						tally[label+" js: run error"]++
						t.Errorf("%s: js run error: legacy %v, fixed %v", run.file, errLegacy, errFixed)
					case jsLegacy != jsFixed:
						tally[label+" js: differ"]++
						t.Errorf("%s: js behaviour changed\nlegacy %q\nfixed  %q", run.file, jsLegacy, jsFixed)
					default:
						tally[label+" js: same"]++
					}
					mu.Unlock()
				}
			}
		}()
	}
	for _, run := range runs {
		jobs <- run
	}
	close(jobs)
	wg.Wait()
	for file := range spike134TieTimed {
		seen := false
		for _, run := range runs {
			if filepath.Base(run.file) == file && run.clock == "tie" {
				seen = true
			}
		}
		if !seen {
			t.Errorf("tie program %s was not run; the tie table is stale", file)
		}
	}
	logCounts(t, "sources", counts)
	logCounts(t, "reported fork", reasons)
	logCounts(t, "runs", tally)
	t.Logf("corpus %d sources; %d programs run original against fixed", len(files), len(runs))
}

// prepareInventoryRun emits one program for its run. A program that reads
// no clock runs live (prepareFixRun); a clock-free tie program keeps those
// builds for live sampling only. A program that reads wall-clock time runs
// under virtual time as one ef test case on both sides; a tie program also
// keeps its live builds for sampling. A program that reads wall-clock
// time but cannot run under virtual time is an error: its single live sample
// would not be evidence.
func prepareInventoryRun(t *testing.T, counts map[string]int, file, kind, legacySource string, legacy *Result, fixedSource string, fixedOwned bool, fixed *Result) (fixRun, bool) {
	t.Helper()
	_, isTie := spike134TieTimed[filepath.Base(file)]
	if !usesLiveTime(legacySource) {
		run, ok := prepareFixRun(t, counts, file, kind, legacySource, false, legacy, fixedSource, fixedOwned, fixed)
		run.clock = "no time"
		if isTie && ok {
			// A clock-free race (review 6, Minor 1): no virtual builds,
			// the live builds are sampled.
			live := run
			return fixRun{file: file, kind: kind, clock: "tie", live: &live}, true
		}
		return run, ok
	}
	legacyVirtual, okLegacy := virtualHarness(legacySource)
	fixedVirtual, okFixed := virtualHarness(fixedSource)
	if !okLegacy || !okFixed {
		counts[kind+": reads wall-clock time but cannot run under virtual time"]++
		t.Errorf("%s: reads wall-clock time but has no virtual-time harness shape", file)
		return fixRun{}, false
	}
	run := fixRun{file: file, kind: kind, clock: "virtual time"}
	legacyCase := compileModeFor(legacyVirtual, false, "go")
	fixedCase := compileModeFor(fixedVirtual, fixedOwned, "go")
	if !legacyCase.Checked || !fixedCase.Checked {
		counts[kind+": virtual-time harness does not check"]++
		t.Errorf("%s: virtual-time harness does not check: legacy %+v, fixed %+v", file, legacyCase.Diagnostics, fixedCase.Diagnostics)
		return run, false
	}
	var err error
	if run.legacyGo, err = emitGoForRunMode(legacyCase, GoGenerationTest); err != nil {
		t.Errorf("%s: legacy virtual-time Go emission failed: %v", file, err)
		return run, false
	}
	if run.fixedGo, err = emitGoForRunMode(fixedCase, GoGenerationTest); err != nil {
		os.RemoveAll(run.legacyGo)
		t.Errorf("%s: fixed virtual-time Go emission failed: %v", file, err)
		return run, false
	}
	legacyJS := compileModeFor(legacyVirtual, false, "js")
	fixedJS := compileModeFor(fixedVirtual, fixedOwned, "js")
	switch {
	case !legacyJS.Checked && onlyNativeRefusals(legacyJS):
		counts[kind+": go only (native services refused on JS, EF110)"]++
	case !legacyJS.Checked || !fixedJS.Checked:
		counts[kind+": virtual-time JS check failed"]++
		t.Errorf("%s: virtual-time JS check failed: legacy %+v, fixed %+v", file, legacyJS.Diagnostics, fixedJS.Diagnostics)
	default:
		if run.legacyJS, _, err = legacyJS.EmitJSTests(); err == nil {
			run.fixedJS, _, err = fixedJS.EmitJSTests()
		}
		if err != nil {
			run.legacyJS = ""
			t.Errorf("%s: virtual-time JS emission failed: %v", file, err)
		}
	}
	if isTie {
		run.clock = "tie"
		live, ok := prepareFixRun(t, counts, file, kind, legacySource, false, legacy, fixedSource, fixedOwned, fixed)
		if !ok {
			return run, true
		}
		run.live = &live
	}
	return run, true
}

func onlyNativeRefusals(r *Result) bool {
	if len(r.Diagnostics) == 0 {
		return false
	}
	for _, d := range r.Diagnostics {
		if d.Code != "EF110" {
			return false
		}
	}
	return true
}

// sampleTie samples a tie program per side, target and clock: under the
// harness's virtual time when it reads a clock, and live. Every outcome must
// be one the program's race admits, and the realized outcome sets of the
// two sides must be equal (review 6, Optional 1). Sampling starts at
// tieSamples per side; while the sets differ, the side lacking an outcome
// draws more, up to the target's budget. The structural argument of note
// §8.3 is the proof; the samples corroborate it.
func sampleTie(t *testing.T, mu *sync.Mutex, tally map[string]int, run fixRun) {
	tie := spike134TieTimed[filepath.Base(run.file)]
	check := func(clock, target string, legacy, fixed map[string]int, err error) {
		mu.Lock()
		defer mu.Unlock()
		label := "tie, " + run.kind + " (" + clock + ", sampled) " + target
		if err != nil {
			tally[label+": run error"]++
			t.Errorf("%s: %s %s sampling error: %v", run.file, clock, target, err)
			return
		}
		admitted := true
		for _, side := range []map[string]int{legacy, fixed} {
			for outcome := range side {
				if !slices.Contains(tie.outcomes, outcome) {
					admitted = false
				}
			}
		}
		t.Logf("tie %s %s %s (%s): legacy %d runs: %s; fixed %d runs: %s", filepath.Base(run.file), clock, target, tie.race, total(legacy), distribution(legacy), total(fixed), distribution(fixed))
		switch {
		case !admitted:
			tally[label+": outcome outside the race"]++
			t.Errorf("%s: %s %s outcome outside the race's outcomes %q: legacy %v, fixed %v", run.file, clock, target, tie.outcomes, legacy, fixed)
		case !sameOutcomes(legacy, fixed):
			tally[label+": outcome sets differ"]++
			t.Errorf("%s: %s %s realized outcome sets differ within the budget: legacy %v, fixed %v", run.file, clock, target, legacy, fixed)
		default:
			tally[label+": equal outcome sets, each admitted by the race"]++
		}
	}
	sample := func(clock string, builds *fixRun, outcome func(string, error) (string, error)) {
		legacyGo, cleanLegacy, errLegacy := goRunner(builds.legacyGo, outcome)
		fixedGo, cleanFixed, errFixed := goRunner(builds.fixedGo, outcome)
		defer cleanLegacy()
		defer cleanFixed()
		if err := errors.Join(errLegacy, errFixed); err != nil {
			check(clock, "go", nil, nil, err)
		} else {
			legacy, fixed, err := sampleOutcomeSets(legacyGo, fixedGo, tieBudgetGo)
			check(clock, "go", legacy, fixed, err)
		}
		if builds.legacyJS == "" {
			return
		}
		runJS := func(module string) (string, error) { return runJSSource(t, module) }
		if clock == "virtual time" {
			runJS = func(module string) (string, error) { return runJSTests(t, module) }
		}
		legacyJS := func() (string, error) { return outcome(runJS(builds.legacyJS)) }
		fixedJS := func() (string, error) { return outcome(runJS(builds.fixedJS)) }
		legacy, fixed, err := sampleOutcomeSets(legacyJS, fixedJS, tieBudgetJS)
		check(clock, "js", legacy, fixed, err)
	}
	if run.legacyGo != "" {
		sample("virtual time", &run, harnessOutput)
	}
	if run.live != nil {
		sample("live", run.live, liveOutput)
	}
}

// sampleOutcomeSets runs each side tieSamples times, then, while the
// realized outcome sets differ, runs the side lacking an outcome tieSamples
// more times, until that side has run budget times.
func sampleOutcomeSets(legacyRun, fixedRun func() (string, error), budget int) (map[string]int, map[string]int, error) {
	legacy, fixed := map[string]int{}, map[string]int{}
	draw := func(side map[string]int, run func() (string, error)) error {
		for range tieSamples {
			output, err := run()
			if err != nil {
				return err
			}
			side[output]++
		}
		return nil
	}
	if err := errors.Join(draw(legacy, legacyRun), draw(fixed, fixedRun)); err != nil {
		return nil, nil, err
	}
	for !sameOutcomes(legacy, fixed) {
		progressed := false
		for _, side := range []struct {
			mine, other map[string]int
			run         func() (string, error)
		}{{legacy, fixed, legacyRun}, {fixed, legacy, fixedRun}} {
			if lacks(side.mine, side.other) && total(side.mine) < budget {
				if err := draw(side.mine, side.run); err != nil {
					return nil, nil, err
				}
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return legacy, fixed, nil
}

// sameOutcomes reports whether two samples realized the same outcomes.
func sameOutcomes(a, b map[string]int) bool {
	return !lacks(a, b) && !lacks(b, a)
}

// lacks reports whether mine lacks an outcome that other realized.
func lacks(mine, other map[string]int) bool {
	for outcome := range other {
		if mine[outcome] == 0 {
			return true
		}
	}
	return false
}

func total(outcomes map[string]int) int {
	n := 0
	for _, count := range outcomes {
		n += count
	}
	return n
}

// distribution renders outcome counts in a stable order, one line each.
func distribution(outcomes map[string]int) string {
	keys := slices.Sorted(maps.Keys(outcomes))
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = fmt.Sprintf("%q %d", key, outcomes[key])
	}
	return strings.Join(parts, ", ")
}

// liveOutput is a live run's output when it exited 0, else the whole run.
func liveOutput(raw string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if output, ok := strings.CutSuffix(raw, "|exit=0"); ok {
		return output, nil
	}
	return raw, nil
}

// harnessOutput is the program's output in a passing ef test run, else the
// whole normalized run.
func harnessOutput(raw string, err error) (string, error) {
	normalized, err := harnessOutcome(raw, err)
	if err != nil {
		return "", err
	}
	const passing = `{"passed":true,"schemaVersion":1,"tests":[{"name":"test_inventory","passed":true}]}|exit=0`
	if output, ok := strings.CutSuffix(normalized, passing); ok {
		return output, nil
	}
	return normalized, nil
}

// harnessOutcome reduces an ef test run to what the program observably did:
// its output and the case's verdict and reason kinds and tags. The rendered
// cause and an interrupt's fiber id are host detail and dropped.
func harnessOutcome(raw string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	body, exit, _ := strings.Cut(raw, "|exit=")
	body = strings.TrimSuffix(body, "\n")
	last := strings.LastIndex(body, "\n")
	report := map[string]any{}
	if jsonErr := json.Unmarshal([]byte(body[last+1:]), &report); jsonErr != nil {
		return "", fmt.Errorf("no test report: %v\n%s", jsonErr, raw)
	}
	if tests, ok := report["tests"].([]any); ok {
		for _, test := range tests {
			if test, ok := test.(map[string]any); ok {
				delete(test, "cause")
				reasons, _ := test["reasons"].([]any)
				for _, reason := range reasons {
					if reason, ok := reason.(map[string]any); ok && reason["kind"] == "interrupt" {
						delete(reason, "message")
					}
				}
			}
		}
	}
	normalized, _ := json.Marshal(report)
	output := ""
	if last >= 0 {
		output = body[:last+1]
	}
	return output + string(normalized) + "|exit=" + exit, nil
}

// runJSTests runs an emitted ef test module with Bun, else Node, as ef test
// does.
func runJSTests(t *testing.T, module string) (string, error) {
	path := writeGeneratedJS(t, "spike134-fix-tests-", module)
	runtime, err := exec.LookPath("bun")
	if err != nil {
		if runtime, err = exec.LookPath("node"); err != nil {
			return "", errors.New("bun or node is required")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, runtime, path).Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("run hit the deadline: %v", ctx.Err())
	}
	return fmt.Sprintf("%s|exit=%v", output, exitStatus(err)), nil
}

// goRunner builds the module in dir once and returns a function that runs
// it and reduces the run to its outcome, plus a cleanup that removes dir.
func goRunner(dir string, outcome func(string, error) (string, error)) (func() (string, error), func(), error) {
	cleanup := func() { os.RemoveAll(dir) }
	binary := filepath.Join(dir, "native")
	if output, err := runGoCommand(dir, "build", "-o", binary, "."); err != nil {
		return nil, cleanup, fmt.Errorf("build failed: %v\n%s", err, output)
	}
	return func() (string, error) { return outcome(runBinary(binary)) }, cleanup, nil
}

func runBinary(binary string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary).CombinedOutput()
	if ctx.Err() != nil {
		return "", fmt.Errorf("run hit the deadline: %v", ctx.Err())
	}
	return fmt.Sprintf("%s|exit=%v", output, exitStatus(err)), nil
}

var (
	inspectChildren    = regexp.MustCompile(`"children":\d+`)
	inspectChildStates = regexp.MustCompile(`"childStates":\[[^\]]*\]`)
)

// ownerTreeNormalized erases the owner-tree fields of Runtime.inspect output
// (the child count and child states), the one observation the fix does not
// preserve. Resources, acquisitions and everything else stay compared.
func ownerTreeNormalized(output string) string {
	output = inspectChildren.ReplaceAllString(output, `"children":_`)
	return inspectChildStates.ReplaceAllString(output, `"childStates":_`)
}

func logCounts(t *testing.T, label string, counts map[string]int) {
	keys := []string{}
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%s: %s: %d", label, k, counts[k])
	}
}

// prepareFixRun emits both sides of one run. A Go emission failure on either
// side is an error. On JS, a legacy source refused only for native services
// (EF110) is counted apart and runs on Go alone; any other JS check or
// emission failure is an error.
func prepareFixRun(t *testing.T, counts map[string]int, file, kind, legacySource string, legacyOwned bool, legacy *Result, fixedSource string, fixedOwned bool, fixed *Result) (fixRun, bool) {
	t.Helper()
	run := fixRun{file: file, kind: kind}
	var err error
	if run.legacyGo, err = emitGoForRun(legacy); err != nil {
		// Not a runnable program (for example a main that still uses
		// services). The fix must refuse emission the same way.
		fixedDir, fixedErr := emitGoForRun(fixed)
		if fixedErr == nil {
			os.RemoveAll(fixedDir)
		}
		if fixedErr == nil || fixedErr.Error() != err.Error() {
			counts[kind+": emission differs"]++
			t.Errorf("%s: legacy Go emission failed (%v) but fixed gave %v", file, err, fixedErr)
			return run, false
		}
		counts[kind+": not runnable (legacy and fixed refuse Go emission alike)"]++
		return run, false
	}
	if run.fixedGo, err = emitGoForRun(fixed); err != nil {
		os.RemoveAll(run.legacyGo)
		counts[kind+": fixed does not emit Go"]++
		t.Errorf("%s: fixed Go emission failed: %v", file, err)
		return run, false
	}
	legacyJS := compileModeFor(legacySource, legacyOwned, "js")
	if !legacyJS.Checked {
		native := len(legacyJS.Diagnostics) > 0
		for _, d := range legacyJS.Diagnostics {
			if d.Code != "EF110" {
				native = false
			}
		}
		if native {
			counts[kind+": go only (native services refused on JS, EF110)"]++
			return run, true
		}
		counts[kind+": legacy JS check failed"]++
		t.Errorf("%s: legacy JS check failed: %+v", file, legacyJS.Diagnostics)
		return run, true
	}
	fixedJS := compileModeFor(fixedSource, fixedOwned, "js")
	if !fixedJS.Checked {
		counts[kind+": fixed JS check failed"]++
		t.Errorf("%s: fixed JS check failed: %+v", file, fixedJS.Diagnostics)
		return run, true
	}
	if run.legacyJS, _, err = legacyJS.Emit(true); err != nil {
		counts[kind+": legacy JS emission failed"]++
		t.Errorf("%s: legacy JS emission failed: %v", file, err)
		run.legacyJS = ""
		return run, true
	}
	if run.fixedJS, _, err = fixedJS.Emit(true); err != nil {
		counts[kind+": fixed JS emission failed"]++
		t.Errorf("%s: fixed JS emission failed: %v", file, err)
		run.legacyJS = ""
		return run, true
	}
	return run, true
}

func emitGoForRun(r *Result) (string, error) {
	return emitGoForRunMode(r, GoGenerationBuild)
}

func emitGoForRunMode(r *Result, mode GoGenerationMode) (string, error) {
	generated, application, err := emitGoApplication(r, mode)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "spike134-fix-go-")
	if err != nil {
		return "", err
	}
	if err := application.WriteRuntime(dir); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	for name, content := range map[string]string{"go.mod": "module effra.generated\n\ngo 1.27\n", "main.go": generated} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			os.RemoveAll(dir)
			return "", err
		}
	}
	return dir, nil
}

// runGoSource builds and runs the module in dir and returns its output and
// exit status; the directory is removed afterwards. A build failure or a
// run that hits the deadline is an error, never an output to compare.
func runGoSource(dir string) (string, error) {
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "native")
	if output, err := runGoCommand(dir, "build", "-o", binary, "."); err != nil {
		return "", fmt.Errorf("build failed: %v\n%s", err, output)
	}
	return runBinary(binary)
}

func runJSSource(t *testing.T, entry string) (string, error) {
	dir := writeJSModule(t, map[string]string{"entry.mjs": entry})
	node, err := exec.LookPath("node")
	if err != nil {
		return "", errors.New("node is required")
	}
	main, _ := filepath.Abs(filepath.Join(dir, "entry.mjs"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, node, "--preserve-symlinks", "--preserve-symlinks-main", main).CombinedOutput()
	if ctx.Err() != nil {
		return "", fmt.Errorf("run hit the deadline: %v", ctx.Err())
	}
	return fmt.Sprintf("%s|exit=%v", output, exitStatus(err)), nil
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
