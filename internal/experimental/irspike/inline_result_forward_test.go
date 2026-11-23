package irspike

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketch/lower"
)

func resultForwardUnit(t *testing.T, seed uint64, dir string) (lower.Unit, string) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 0))
	text := fmt.Sprintf(`type Cell { Left int, Right int }

func advance[T](old Cell, n int, token T) Cell {
	if n %% 2 == 0 {
		let mut next = Cell{Left: old.Left + n, Right: 0}
		next.Right = n + 1
		return next
	}
	let mut next = Cell{Left: old.Left - n, Right: 0}
	next.Right = old.Left
	return next
}

func main() needs Console {
	let mut cell = Cell{Left: %d, Right: %d}
	for i in 0..%d {
		cell = advance(cell, i + 1, true)
		Console.Println("\(cell.Left) \(cell.Right)")
	}
}
`, r.IntN(101), r.IntN(101), r.IntN(8)+2)
	file := filepath.Join(dir, "p.ergo")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	u, err := Load(file)
	if err != nil {
		t.Fatalf("seed %d: %v\n%s", seed, err, text)
	}
	return u, text
}

// TestIRInlineResultForwardCount sees the optimization a runtime result cannot:
// the branch that reads the old destination only in its initializer forwards
// the result (inline-result-forward-refused), and the old lowering does not.
func TestIRInlineResultForwardCount(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 8)
	for seed := first; seed < first+count; seed++ {
		u, text := resultForwardUnit(t, seed, t.TempDir())
		_, rep, err := lower.LowerIR(u)
		if err != nil || len(rep.Fallback) != 0 || rep.ResultForwards == 0 {
			t.Fatalf("seed %d: inlined %d, forwarded %d, fallback %v, error %v; want one forward and no fallback\nreplay: ERGO_IRSPIKE_SEED=%d ERGO_IRSPIKE_SEEDS=1 go test -run '^TestIRInlineResultForwardCount$' ./internal/experimental/irspike\n%s", seed, rep.Inlined, rep.ResultForwards, rep.Fallback, err, seed, text)
		}
	}
}

// TestIRInlineResultForwardMatchesSource checks that an initializer reads the
// old value and a later use of the old value keeps the copy
// (inline-result-forward-overwrites-old-read).
// It builds Go because rewriting a slot can change the actual value a branch
// reads even when the generated program typechecks.
func TestIRInlineResultForwardMatchesSource(t *testing.T) {
	src, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		dir := t.TempDir()
		u, text := resultForwardUnit(t, seed, dir)
		t.Logf("seed %d (replay: ERGO_IRSPIKE_SEED=%d ERGO_IRSPIKE_SEEDS=1 go test -run '^TestIRInlineResultForwardMatchesSource$' ./internal/experimental/irspike)", seed, seed)
		sb, ib, on := both(t, u, src, ir, dir, BuildOptions{})
		off := filepath.Join(dir, "reference")
		prev := lower.SetResultForwardLoweringForTest("off")
		rep, err := Emit(u, IR, off)
		lower.SetResultForwardLoweringForTest(prev)
		if err != nil || on.ResultForwards == 0 || rep.ResultForwards != 0 {
			t.Fatalf("seed %d: optimized forwarded %d, reference forwarded %d, error %v\n%s", seed, on.ResultForwards, rep.ResultForwards, err, text)
		}
		rb := filepath.Join(dir, "reference.bin")
		if _, err := Build(ir, IR, off, rb, BuildOptions{}); err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, text)
		}
		a, b, c := run(t, sb), run(t, ib), run(t, rb)
		e, err := eval.RunMain(u.Package, eval.DefaultBudget(), eval.Process{})
		if a != b || a != c || a.exit != 0 || err != nil || e.Skipped != "" || e.Incomplete != "" || e.Stdout != a.stdout || e.Status != a.exit {
			t.Fatalf("seed %d: source %+v, IR %+v, former IR %+v, evaluator %+v (%v)\nreplay: ERGO_IRSPIKE_SEED=%d ERGO_IRSPIKE_SEEDS=1 go test -run '^TestIRInlineResultForwardMatchesSource$' ./internal/experimental/irspike\n%s", seed, a, b, c, e, err, seed, text)
		}
	}
}
