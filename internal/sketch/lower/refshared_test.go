package lower

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/std/gostd"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestRefSharedInlinesDefectFree is the agreement test of
// ref-shared-inline (FORK REF-SHARED), in process on the IR lowering: in
// a program that starts a task, a Ref site whose literal cannot raise a
// defect runs inline under RefEnter and RefLeave, and one that may (a
// division by a variable, an index, a call of a function that indexes)
// keeps the locked call, whose defer poisons the Ref on a defect. The
// reference, refLowering=locked, takes none; a program that starts no
// task takes ref-task-local's RefHold instead.
//
// Mutants: f7s-defect-free-division (a division by a variable taken to
// raise no defect) fails "divides"; f7s-shared-refused (the admission always
// false) fails every case that enters; f7s-call-unread (a callee's body
// not read) fails "calls an indexer".
func TestRefSharedInlinesDefectFree(t *testing.T) {
	const prog = `import sync
%s
type P { N int, M int }

func step(v P, k int) P { P{N: v.N * 3 + k, M: v.M ^ (v.N >> 2)} }

func pick(xs []int, k int) int { xs[k] }

func roll(q sync.Ref[P], k int, xs []int) int {
	sync.Modify(q) func(v P) (int, P) { %s }
}

func main() needs Console {
	let q = sync.NewRef(P{N: 1, M: 2})
	let xs = []int{4, 5, 6}
%s	Console.Println("\(roll(q, 2, xs))")
}
`
	const starts = "\tlet t = task.Go() { _ = roll(q, 1, xs) }\n\tt.Wait()\n"
	for _, c := range []struct {
		name, body, main string
		locked           bool
		enter, hold      int
	}{
		{"arithmetic", "(v.N + k, P{N: v.N * 3 + k, M: v.M ^ v.N})", starts, false, 1, 0},
		{"constant division", "(v.N / 3 + v.M % 7, P{N: v.N << 1, M: v.M})", starts, false, 1, 0},
		{"divides", "(v.N / k, P{N: v.N, M: v.M})", starts, false, 0, 0},
		{"indexes", "(xs[k], P{N: v.N, M: v.M})", starts, false, 0, 0},
		{"calls a defect-free function", "(v.N, step(v, k))", starts, false, 1, 0},
		{"calls an indexer", "(pick(xs, k), P{N: v.N, M: v.M})", starts, false, 0, 0},
		{"reference", "(v.N + k, P{N: v.N * 3 + k, M: v.M ^ v.N})", starts, true, 0, 0},
		{"one task", "(v.N + k, P{N: v.N * 3 + k, M: v.M ^ v.N})", "", false, 0, 1},
	} {
		imports := ""
		if c.main != "" {
			imports = "import task\n"
		}
		src := fmt.Sprintf(prog, imports, c.body, c.main)
		file, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		pkg, diags := check.Check("main", []*syntax.File{file}, nil)
		if len(diags) > 0 {
			t.Fatalf("%s: the program does not check: %v\n%s", c.name, diags, src)
		}
		restore := func() {}
		if c.locked {
			restore = SetRefLowering("locked")
		}
		files, _, err := LowerIR(Unit{Package: pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: src}}})
		restore()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		enter, hold := 0, 0
		for _, f := range files {
			enter += bytes.Count(f.Data, []byte(`"RefEnter"`))
			hold += bytes.Count(f.Data, []byte(`"RefHold"`))
		}
		if enter != c.enter || hold != c.hold {
			t.Errorf("%s: %d sites enter and %d hold, want %d and %d\n%s", c.name, enter, hold, c.enter, c.hold, src)
		}
	}
}

// TestRefSharedInlinesTotalGo is GO-NOPANIC's consumer: a Ref literal
// that calls a Go function whose binding carries `// ergo:total` (gobind
// proves it raises no panic) runs inline under RefEnter, as one that calls
// a defect-free Ergo function does. The binding is a hand-written fixture:
// math/bits's binding with the line planted above Mul64 and Add64, since
// the shipped bindings get the line from gobind's analysis (GB's
// GOBIND-TOTAL). Without the line, or with an operand that may raise
// (an index), the site keeps the locked call.
//
// Mutants: nopanic-total-unread (GoTotal's call taken as any Go call)
// fails "unproven"; nopanic-total-refused (a total call refused) fails
// "total"; nopanic-total-operands (a total call's operands not read) fails
// "total on an index".
func TestRefSharedInlinesTotalGo(t *testing.T) {
	const prog = `import go math/bits
import sync
import task

type S { Hi uint64, Lo uint64 }

func draw(r sync.Ref[S], xs []uint64, k int) uint64 {
	sync.Modify(r) func(s S) (uint64, S) {
		let (h, l) = bits.Mul64(%s, 4865540595714422341)
		let (lo, c) = bits.Add64(l, 1442695040888963407, 0)
		let (hi, _) = bits.Add64(h + s.Hi, 6364136223846793005, c)
		(hi ^ lo, S{Hi: hi, Lo: lo})
	}
}

func main() needs Console {
	let r = sync.NewRef(S{Hi: 7, Lo: 9})
	let xs = []uint64{1, 2}
	let t = task.Go() { _ = draw(r, xs, 1) }
	t.Wait()
	Console.Println("\(draw(r, xs, 0))")
}
`
	plant := func(total bool) func(string) (string, bool) {
		return func(path string) (string, bool) {
			b, ok := gostd.Binding(path)
			if !ok || path != "math/bits" || !total {
				return b, ok
			}
			for _, fn := range []string{"Mul64", "Add64"} {
				next := strings.Replace(b, "extern go math/bits."+fn+" ", "// ergo:total\nextern go math/bits."+fn+" ", 1)
				if next == b {
					t.Fatalf("no extern of math/bits.%s in its binding", fn)
				}
				b = next
			}
			return b, true
		}
	}
	for _, c := range []struct {
		name, operand string
		total         bool
		enter         int
	}{
		{"total", "s.Lo", true, 1},
		{"unproven", "s.Lo", false, 0},
		{"total on an index", "xs[k]", true, 0},
	} {
		src := fmt.Sprintf(prog, c.operand)
		file, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		pkg, diags := check.Check("main", []*syntax.File{file}, hresImporter{check.NewGoBindings(plant(c.total))})
		if len(diags) > 0 {
			t.Fatalf("%s: the program does not check: %v\n%s", c.name, diags, src)
		}
		files, _, err := LowerIR(Unit{Package: pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: src}}})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		enter := 0
		for _, f := range files {
			enter += bytes.Count(f.Data, []byte(`"RefEnter"`))
		}
		if enter != c.enter {
			t.Errorf("%s: %d sites enter, want %d\n%s", c.name, enter, c.enter, src)
		}
	}
}
