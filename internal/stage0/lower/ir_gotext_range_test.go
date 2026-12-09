package lower

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// rangeKeyOnlySource is the smallest Ergo source with key-only ranges
// over a map, a slice, a string, an integer (0..n), and a func (Seq).
const rangeKeyOnlySource = `func overMap(m Map[string, int]) int {
	let mut n = 0
	for k, _ in m {
		n = n + len(k)
	}
	n
}

func overSlice(xs []int) int {
	let mut n = 0
	for i, _ in xs {
		n = n + i
	}
	n
}

func overString(s string) int {
	let mut n = 0
	for i, _ in s {
		n = n + i
	}
	n
}

func overInt(n int) int {
	let mut s = 0
	for i in 0..n {
		s = s + i
	}
	s
}

func upTo(n int) Seq[int] {
	Seq[int](func(yield func(v int) bool) {
		for i in 0..n {
			if !yield(i) {
				return
			}
		}
	})
}

func overFunc(n int) int {
	let mut s = 0
	for v in upTo(n) {
		s = s + v
	}
	s
}

func main() needs Console {
	let m = Map[string, int]{"a": 1}
	let total = overMap(m) + overSlice([]int{1, 2}) + overString("ab") + overInt(3) + overFunc(3)
	if total > 0 {
		Console.Println("ok")
	}
}
`

// TestGoTextRangeKeyOnly checks in process that IRGoText prints a key-only
// range over a map, a slice or a string as "k, _ :=" (since the decoder
// binds the value to _) and over an integer or a func as "k :="
// (mutants tf-range-blank-unspelled, gotext-range-func-two-vars).
func TestGoTextRangeKeyOnly(t *testing.T) {
	u := factsUnit(t, rangeKeyOnlySource)
	u.NoFallback = true
	files, report, err := LowerIR(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fallback) != 0 {
		t.Fatalf("want every body on the IR, fallback %v", report.Fallback)
	}
	imp, err := goExportImporter(t, token.NewFileSet(), []string{runtimeImport, taskImport})
	if err != nil {
		t.Fatal(err)
	}
	printed, err := IRGoText(files, imp)
	if err != nil {
		t.Fatal(err)
	}
	typecheckGo(t, []*lowered{{name: "rangekeyonly", src: rangeKeyOnlySource, files: printed}})

	wantBlankValue := map[string]bool{
		"overMap":    true,
		"overSlice":  true,
		"overString": true,
	}
	wantOneVar := map[string]bool{
		"overInt":  true,
		"overFunc": true,
	}
	seen := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range printed {
		if len(f.Data) == 0 || len(f.Path) < 3 || f.Path[len(f.Path)-3:] != ".go" {
			continue
		}
		af, err := parser.ParseFile(fset, f.Path, f.Data, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f.Path, err)
		}
		for _, d := range af.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil || (!wantBlankValue[fn.Name.Name] && !wantOneVar[fn.Name.Name]) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				rs, ok := n.(*ast.RangeStmt)
				if !ok {
					return true
				}
				seen[fn.Name.Name] = true
				key, _ := rs.Key.(*ast.Ident)
				val, _ := rs.Value.(*ast.Ident)
				if rs.Tok != token.DEFINE || key == nil || key.Name == "_" {
					t.Errorf("%s: want defined non-blank range key, got tok=%v key=%T", fn.Name.Name, rs.Tok, rs.Key)
					return true
				}
				if wantBlankValue[fn.Name.Name] {
					if val == nil || val.Name != "_" {
						t.Errorf("%s: want %s, _ := range, got val=%v", fn.Name.Name, key.Name, rs.Value)
					}
				} else if rs.Value != nil {
					t.Errorf("%s: want one range variable %s := range, got val=%v", fn.Name.Name, key.Name, rs.Value)
				}
				return true
			})
		}
	}
	for name := range wantBlankValue {
		if !seen[name] {
			t.Errorf("%s: no RangeStmt in printed Go text", name)
		}
	}
	for name := range wantOneVar {
		if !seen[name] {
			t.Errorf("%s: no RangeStmt in printed Go text", name)
		}
	}
}
