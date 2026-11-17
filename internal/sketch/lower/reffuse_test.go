package lower

import (
	"bytes"
	"fmt"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestRefFusesOnlyWithoutTasks is the agreement test of ref-task-local
// (FORK-REFFUSE), in process on the IR lowering: the owned Ref site of a
// program that starts no task runs fused (RefHold), and the same program
// with one task.Go keeps the locked call (check.StartsTasks over the
// packages it reaches). Mutant f7r-starts-ignored (the program's starts
// fact taken false) fails the second; f7r-fused-refused fails the first;
// f7r-pure-import-starts (every Go package taken to start a task) fails
// the pure Go case, and f7r-go-import-quiet (no Go package taken to)
// the other; f7r-plain-refused (a plain value's site never fused) fails
// every case that fuses, and f7r-plain-starts (plainSite's fusion past
// taskLocalOK) the ones that start a task.
// The fused form's run-time agreement with the locked call is
// irspike's seeded TestIROwnedSitesMatchSource (copy, fresh, poison).
func TestRefFusesOnlyWithoutTasks(t *testing.T) {
	const site = `import sync
%s
func put(r sync.Ref[Map[string, int]], k string, v int) {
	r.Update() func(m Map[string, int]) Map[string, int] { m.Put(k, v) }
}

type P { N int, M int }

func roll(q sync.Ref[P], k int) int {
	sync.Modify(q) func(v P) (int, P) { (v.N + k, P{N: v.N * 3 + k, M: v.M ^ v.N}) }
}

func main() needs Console%s {
	let r = sync.NewRef[Map[string, int]](Map[string, int]{})
	let q = sync.NewRef(P{N: 1, M: 2})
	put(r, "a", 1)
	Console.Println("\(roll(q, 2))")
%s	Console.Println("\(len(r.Get()))")
}
`
	for _, c := range []struct {
		name, imports, row, body string
		fused                    bool
	}{
		{"one task", "", "", "", true},
		{"task.Go", "import task\n", "", "\tlet t = task.Go() { put(r, \"b\", 2) }\n\tt.Wait()\n", false},
		// A pure Go package (v1.PureImports) starts no task; any other Go
		// package may.
		{"pure Go", "import go math/bits\n", "", "\tput(r, \"b\", bits.OnesCount64(3))\n", true},
		{"other Go", "import go net/url\n", " | go.Foreign", "\tput(r, url.PathEscape(\"b\"), 2)\n", false},
	} {
		src := fmt.Sprintf(site, c.imports, c.row, c.body)
		file, err := syntax.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		pkg, diags := check.Check("main", []*syntax.File{file}, nil)
		if len(diags) > 0 {
			t.Fatalf("%s: the program does not check: %v\n%s", c.name, diags, src)
		}
		files, _, err := LowerIR(Unit{Package: pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: src}}})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		// Both sites fuse or neither: put's (an owned site) and roll's (a
		// plain value's, plainSite).
		held, want := 0, 0
		for _, f := range files {
			held += bytes.Count(f.Data, []byte(`"RefHold"`))
		}
		if c.fused {
			want = 2
		}
		if held != want {
			t.Errorf("%s: %d sites fused, want %d\n%s", c.name, held, want, src)
		}
	}
}
