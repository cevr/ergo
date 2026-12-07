package lower

import (
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/eval"
)

// loopExitSrc registers exit actions (scope.OnExit) and makes escaping
// function literals inside loops of every domain the fold reaches: a
// counted Range, a slice by position and element, and nested loops. A
// loop over a Map never folds: its order is unspecified, so the
// evaluator skips the run (Exit.Skipped) and the call stays as written. A loop binding is immutable (grammar.md, Statements 2), so each
// action reads its own iteration's binding, and the actions run when
// the enclosing function returns, last registered first (runtime.md,
// Scopes 2). Each function's arguments are constants and its row is
// empty, so the IR path folds each call in main at build time
// (ir_constfold.go): the evaluator computes the answer the Go route
// prints.
const loopExitSrc = `import scope

func counted(n int) string {
	let mut s = ""
	let f = func() {
		for i in 0..n {
			scope.OnExit() { s = s + "\(i)" }
		}
	}
	f()
	s
}

func pairs(xs []int) string {
	let mut s = ""
	let f = func() {
		for k, x in xs {
			scope.OnExit() { s = s + "\(k)\(x)," }
		}
	}
	f()
	s
}

func nested(n int) string {
	let mut s = ""
	let f = func() {
		for i in 0..n {
			for j in 0..n {
				scope.OnExit() { s = s + "\(i)\(j)," }
			}
		}
	}
	f()
	s
}

func literals(n int) string {
	let mut fs = []func() int{}
	for i in 0..n {
		fs = fs.Append(func() int { i })
	}
	let mut s = ""
	for g in fs {
		s = s + "\(g())"
	}
	s
}

func main() needs Console {
	Console.Println(counted(4))
	Console.Println(pairs([]int{7, 8, 9}))
	Console.Println(nested(2))
	Console.Println(literals(3))
}
`

// loopExitWant is what loopExitSrc prints: each action its own
// iteration's binding, last registered first.
var loopExitWant = []string{"3210", "29,18,07,", "11,10,01,00,", "012"}

// TestLoopOnExitKeepsEachIterationBinding is the smallest repro of a
// fixed bug (known-reds 2026-12-04T18:50:50Z, found by
// U-DS-STDCORPUS-S-NESTED): an exit action registered in a loop read the
// loop's binding when it ran, so every action saw the last iteration and
// the Go route printed 3333 for counted(4), where the nb2 interpreter
// and the counted native print 3210. The lowerings were right (each
// gives an iteration its own Go variable); the build-time fold was not:
// the evaluator made a call's trailing block over the frame's live
// variable table, where a function literal snapshots it
// (eval/expr.go). The test runs main on the evaluator the fold calls
// and reads the constants the IR path folds into main, both in process.
// Mutant only it kills (testdata/mutants.json):
// stage0-loop-onexit-shares-binding.
func TestLoopOnExitKeepsEachIterationBinding(t *testing.T) {
	o := lowerSource("loopexit", loopExitSrc, true)
	if o.err != nil || len(o.diags) > 0 || o.refused != nil || o.panicked != nil {
		t.Fatalf("lowering failed: %v %v %v %v", o.err, o.diags, o.refused, o.panicked)
	}
	want := strings.Join(loopExitWant, "\n") + "\n"
	out, err := eval.RunMain(o.pkg, eval.DefaultBudget(), eval.Process{})
	if err != nil || out.Skipped != "" || out.Status != 0 || out.Stdout != want {
		t.Fatalf("the evaluator runs main as %+v (%v), want stdout %q", out, err, want)
	}
	funcs, _, _ := optionShapeIR(t, "loopexit", loopExitSrc)
	body := funcs["main_1"]
	if body == "" {
		t.Fatalf("no IR body main_1 among %d functions", len(funcs))
	}
	if !strings.Contains(body, `"k":"const"`) {
		return // the fold is off for this build's Go (ir_constfold.go): nothing folded to read
	}
	for _, w := range loopExitWant {
		if !strings.Contains(body, `"v":`+strconv.Quote(w)) {
			t.Errorf("main's IR holds no folded constant %q:\n%s", w, body)
		}
	}
}
