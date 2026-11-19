package lower

import (
	"encoding/json"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// catchSource is the REUSE plan's rows f2 and f3: a = InsertCapped(a, …)
// catch { … }, whose arm yields a fresh value (f2) or a itself (f3).
const catchSource = `type Full { Cap int }

type Set { xs []int }

func InsertCapped(s Set, x int, cap int) Set fails Full {
	if len(s.xs) >= cap {
		return Full{Cap: cap}
	}
	let mut t = s
	t.xs = t.xs.Append(x)
	t
}

func f2(n int) int {
	let mut a = Set{xs: []int{}}
	for i in 0..n {
		a = InsertCapped(a, i, 2) catch {
		case Full:
			Set{xs: []int{}}
		}
	}
	len(a.xs)
}

func f3(n int) int {
	let mut a = Set{xs: []int{}}
	for i in 0..n {
		a = InsertCapped(a, i, 2) catch {
		case Full:
			a
		}
	}
	len(a.xs)
}

func main() needs Console {
	Console.Println("\(f2(3)) \(f3(3))")
}
`

// TestCatchHandsOverOnIR is the promised form of own-catch (REUSE RU2,
// values.go: consumable, catchJoin, catchSelf) on the IR build path: f2
// and f3 have IR bodies, and neither copies a: no call of the record's
// copy function at the owned call, in the arm or at the join. The values
// are TestHandoverAgrees's (cases 31 to 34, against the value model and
// the copy reference); the IR agreement properties of irspike hold the IR
// to the source build. In process: the IR file is read, nothing built.
//
// Mutant it alone catches: reuse-catch-off (f2 and f3 copy a at the call
// and at the join).
func TestCatchHandsOverOnIR(t *testing.T) {
	file, err := syntax.Parse(catchSource)
	if err != nil {
		t.Fatal(err)
	}
	pkg, diags := check.Check("main", []*syntax.File{file}, nil)
	if len(diags) > 0 {
		t.Fatalf("checker diagnostics: %v", diags)
	}
	files, rep, err := LowerIR(Unit{Package: pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: catchSource}}})
	if err != nil {
		t.Fatal(err)
	}
	var ir irFile
	for _, f := range files {
		if f.Path == IRFileName {
			if err := json.Unmarshal(f.Data, &ir); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, name := range []string{"f2", "f3"} {
		var body []byte
		for _, fn := range ir.Funcs {
			if fn.Name == name {
				body, _ = json.Marshal(fn.Body)
			}
		}
		if body == nil {
			t.Errorf("%s has no IR body (IR bodies %v, fallbacks %v)", name, rep.IR, rep.Fallback)
			continue
		}
		if strings.Contains(string(body), "ergoClone") || strings.Contains(string(body), "Clone") {
			t.Errorf("%s's IR body copies a:\n%s", name, body)
		}
	}
}
