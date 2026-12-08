package eval

import (
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

func checked(t *testing.T, src string) *check.Package {
	t.Helper()
	return checkedNamed(t, "", src)
}

// checkedNamed is checked with the file named name: a verdict's report
// names the file as ergo test names it (main.ergo).
func checkedNamed(t *testing.T, name, src string) *check.Package {
	t.Helper()
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	f.Name = name
	pkg, diags := check.Check("main", []*syntax.File{f}, nil)
	if len(diags) > 0 {
		t.Fatalf("check: %v", diags)
	}
	return pkg
}

// TestRunStopsTheRun is the smallest repro of the run's stop rules: a
// defect in a test's body fails only that obligation, with its reason and
// the faulting expression's site, and the later tests and laws run
// (runtime.md, Tests 3; decisions.md, Owner direction 2026-12-06); a
// defect while the package initializes stops the run and every obligation
// after it is reported not run; a loop that never ends exhausts the
// package's step pool and is incomplete, never passed, and each later
// obligation gets the pool's one remaining step and is incomplete too
// (the package pool of an evaluation with no later tier). Mutants:
// eval-defect-runs-later (a body defect stops the run again), fuel-ignored
// (the loop never ends: the test's deadline kills it), budget-shared.
func TestRunStopsTheRun(t *testing.T) {
	pkg := checkedNamed(t, "main.ergo", `func half(x int) int { x / x }

test Defects {
	assert half(0) == 1
}

test After {
	assert true
}

law Sampled(n int) { Same(n) == n }

func Same(n int) int { n }
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	want := []Status{Defect, Passed, Passed}
	for i, res := range rep.Results {
		if i >= len(want) || res.Status != want[i] {
			t.Fatalf("results %+v, want statuses %v", rep.Results, want)
		}
	}
	const defect = "defect: runtime error: integer divide by zero at main.ergo:1:24"
	if r := rep.Results[0]; r.Reason != "runtime error: integer divide by zero" || r.Message != defect || r.Site != (Site{File: "main.ergo", Line: 1, Column: 24}) {
		t.Fatalf("the defect's report is %q at %+v (reason %q); want %q at main.ergo:1:24", r.Message, r.Site, r.Reason, defect)
	}
	lines, stderr, exit, ok := Summary(rep.Results, "main.ergo")
	if !ok || exit != 2 || stderr != "error: 1 of 3 tests failed" ||
		lines[0] != "FAIL Defects: "+defect || lines[len(lines)-1] != "FAIL (1 of 3 tests)" {
		t.Fatalf("the evaluated run: ok %v, exit %d, stderr %q, lines %q", ok, exit, stderr, lines)
	}

	pkg = checked(t, `let bad = half(0)

test First {
	assert bad == 0
}

test After {
	assert true
}

func half(x int) int { x / x }
`)
	rep, err = Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	want = []Status{Defect, NotRun}
	for i, res := range rep.Results {
		if i >= len(want) || res.Status != want[i] {
			t.Fatalf("package-init results %+v, want statuses %v", rep.Results, want)
		}
	}
	if r := rep.Results[0]; r.Message != "" {
		t.Fatalf("a package-init defect was decided by the evaluator: %q", r.Message)
	}
	if _, _, _, ok := Summary(rep.Results, "main.ergo"); ok {
		t.Fatal("the evaluator decided a run a package-init defect stopped: the native runner's tier answers it")
	}

	pkg = checked(t, `test Forever {
	let mut i = 0
	for i >= 0 {
		i = i + 1
	}
}

test After {
	assert true
}

law Sampled(n int) { Same(n) == n }

func Same(n int) int { n }
`)
	rep, err = Run(pkg, Budget{Steps: 10_000, Depth: 8})
	if err != nil {
		t.Fatal(err)
	}
	want = []Status{Incomplete, Incomplete, Incomplete}
	for i, res := range rep.Results {
		if i >= len(want) || res.Status != want[i] {
			t.Fatalf("results %+v, want statuses %v", rep.Results, want)
		}
		if res.Steps > rep.Limit*int64(max(1, res.TotalCases)) {
			t.Fatalf("%s used %d steps of %d for each of %d cases", res.Name, res.Steps, rep.Limit, res.TotalCases)
		}
	}
	// The pool is spent by Forever: each later obligation gets the one
	// step it has left, not the whole budget again (begin resets the
	// obligation's start; mutant budget-shared).
	if got := rep.Results[1].Steps; got != 1 {
		t.Fatalf("After used %d steps, want the pool's one remaining step", got)
	}

}

// TestRunReportsTheSkipsReason: skip "reason" ends a test, a property at
// the case that reaches it, and a law run, each skipped with the test's
// own reason and the statement's line (runtime.md, Tests 4), and the
// other obligations run (the tests in source order, then the laws).
// Mutant: tskip-eval-reason (the skip's reason is not the test's).
func TestRunReportsTheSkipsReason(t *testing.T) {
	pkg := checked(t, `

test Host {
	skip "git is not on this host"
}

test Drawn(n int) {
	if n > 3 {
		skip "past three"
	}
	assert n + n == 2 * n
}

law Sum(n int) {
	if n < 0 {
		skip "not for negatives"
	}
	n + n == 2 * n
}

test After {
	assert true
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		status Status
		reason string
		line   int
	}{{Skipped, "git is not on this host", 4}, {Skipped, "past three", 9}, {Passed, "", 0}, {Skipped, "not for negatives", 16}}
	if len(rep.Results) != len(want) {
		t.Fatalf("results %+v, want %d", rep.Results, len(want))
	}
	for i, w := range want {
		r := rep.Results[i]
		if r.Status != w.status || r.Reason != w.reason || (w.line != 0 && r.Site.Line != w.line) {
			t.Errorf("%s: %s %q at line %d, want %s %q at line %d", r.Name, r.Status, r.Reason, r.Site.Line, w.status, w.reason, w.line)
		}
	}
}

// TestPreflightAdmitsWhatRuns is the smallest repro of a fixed bug: the
// preflight skipped an obligation that reaches encode or decode, or a
// program's extern of a Go function the evaluator calls, though the run
// itself evaluates both (O18, O20), so 42 example obligations were
// skipped. GoStd: a pure function of Go's standard library through
// `import go` runs as the same Go function; compiler/syntax's scanner
// calls these, and its tests were skipped (wf10 TP-DIAG). Mutants:
// oracle-o23-preflight-codec, oracle-o23-preflight-go-extern,
// tpdiag-isletter-is-isdigit.
func TestPreflightAdmitsWhatRuns(t *testing.T) {
	pkg := checked(t, `import json
import go strconv
import go unicode

extern go math.Log func log(x float64) float64

test GoStd {
	assert unicode.IsLetter('é') && !unicode.IsLetter('1') && unicode.IsDigit('7') && !unicode.IsDigit('a')
	assert strconv.QuoteRune('\u00a0') == "'\\u00a0'" && strconv.Quote("a\"") == "\"a\\\"\""
	assert strconv.Itoa(-3) == "-3" && strconv.FormatInt(255, 16) == "ff"
}

type P { X int, Name string }

test Codec {
	let c = json.Codec[P]{MaxBytes: 0, MaxDepth: 0}
	let p = P{X: 3, Name: "a"}
	let text = json.Encode(c, p)
	assert text != ""
	let back = json.Decode(c, text) catch {
	case _:
		return
	}
	assert back == p
}

test GoLog {
	assert log(1.0) == 0.0
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	for _, res := range rep.Results {
		if res.Status != Passed {
			t.Errorf("%s is %s (%s)", res.Name, res.Status, res.Reason)
		}
	}
}

// TestRunRefusesAnAbsentFootprint: a frame with no footprint is an
// internal error, never a pure frame (rows.md, Footprints 2; the plan's
// mutant absent-fact-pure).
func TestRunRefusesAnAbsentFootprint(t *testing.T) {
	pkg := checked(t, "test T {\n\tassert true\n}\n")
	delete(pkg.Info.Footprints, pkg.Tests[0].Decl)
	if _, err := Run(pkg, DefaultBudget()); err == nil {
		t.Fatal("ran a test whose footprint is absent")
	}
}

// TestRunInitializesUnderItsOwnBound is the smallest repro of LITERAL-LET's
// check-time stop: a package let whose initializer takes more steps than
// one obligation's budget (as a port's let that decodes a large text does)
// is built once, under the initializers' own bound, and the law that reads
// it passes within its own budget. Mutant: init-steps-obligation (the
// initializers run under one obligation's budget, and every obligation is
// incomplete).
func TestRunInitializesUnderItsOwnBound(t *testing.T) {
	pkg := checked(t, `func build() []int {
	let mut xs = []int{}
	for i in 0..20000 {
		xs = xs.Append(i)
	}
	xs
}

let world = build()

law WorldIsBuilt(n int) {
	let i = (n%20000 + 20000) % 20000
	world[i] == i
}
`)
	rep, err := Run(pkg, Budget{Steps: 10_000, Depth: 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Status != Passed {
		t.Fatalf("results %+v, want the law passed", rep.Results)
	}
	// Past the initializer bound, the law is incomplete, and the reason
	// names the package, the bound and that it is the initializers'.
	defer func(n int64) { initSteps = n }(initSteps)
	initSteps = 15_000
	rep, err = Run(pkg, Budget{Steps: 10_000, Depth: 8})
	if err != nil {
		t.Fatal(err)
	}
	want := "the package initializers of " + pkg.Path + " used the initializer bound of 15000 steps (the bound of the initializers, not a law's budget)"
	if len(rep.Results) != 1 || rep.Results[0].Status != Incomplete || rep.Results[0].Reason != want {
		t.Fatalf("results %+v, want the law incomplete: %s", rep.Results, want)
	}
}
