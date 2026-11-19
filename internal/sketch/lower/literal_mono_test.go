package lower

import (
	"encoding/json"
	"path"
	"strings"
	"testing"
)

// TestPrintableCopyCallsDirectly is DTF2's promised form (spec, DTF2
// Scope: "Monomorphised copies call the concrete function directly"): a
// call of Show[T printable] at a known type goes to a copy whose body
// prints the value by that type's text function, a direct call, with no
// call through the witness's Text; and a copy that passes T on calls the
// other function's copy. The texts are TestLiteralIRAgreesWithEval's; a
// copy that calls through the witness prints the same text, so only the
// form shows it. The Go declarations type-check (typecheckGo): a generic
// text function whose parameter keys a Map takes comparable, and a
// generic one has the placeholder body types2 needs.
//
// A copy of All calls Show at []T, an open composite of its own T, which
// no package asks for: Show's copy still takes an IR body (prop-1's
// "Show keeps its source body because copy for an instance").
//
// Mutants it kills (testdata/mutants.json): dtf-mono-route,
// dtf-mono-direct, dtf-generic-comparable, dtf-literal-placeholder,
// dtf-copy-open-arg-gated.
func TestPrintableCopyCallsDirectly(t *testing.T) {
	src := `type Point { X int, Y int }

func Show[T printable](v T) string { literal(v) }

func Twice[T printable](v T) string { Show(v) }

func Keyed[K printable comparable](a K) string { literal(Map[K, int]{a: 1}) }

func All[T printable](v T) string { Show([]T{v}) }

func main() needs Console {
	Console.Println(All(Point{X: 1, Y: 2}))
	Console.Println(Show(Point{X: 1, Y: 2}))
	Console.Println(Twice(Point{X: 1, Y: 2}))
	Console.Println(Keyed(3))
}
`
	files, rep, err := LowerIR(factsUnit(t, src))
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Fallback) > 0 {
		t.Fatalf("fallback: %v", rep.Fallback)
	}
	typecheckGo(t, []*lowered{{name: "copies", src: src, files: files}})
	type node = map[string]any
	var ir struct {
		Funcs []node `json:"funcs"`
	}
	for _, f := range files {
		if path.Base(f.Path) == IRFileName {
			if err := json.Unmarshal(f.Data, &ir); err != nil {
				t.Fatal(err)
			}
		}
	}
	funcs := map[string]node{}
	for _, f := range ir.Funcs {
		funcs[f["name"].(string)] = f
	}
	// calls are the names a body calls, and its count of calls through a
	// function value.
	calls := func(f node) (names []string, through int) {
		var walk func(any)
		walk = func(x any) {
			switch v := x.(type) {
			case map[string]any:
				if v["k"] == "call" {
					names = append(names, v["name"].(string))
				}
				if v["k"] == "vcall" {
					through++
				}
				for _, e := range v {
					walk(e)
				}
			case []any:
				for _, e := range v {
					walk(e)
				}
			}
		}
		walk(f["body"])
		return names, through
	}
	callee := func(from, prefix string) node {
		names, _ := calls(funcs[from])
		for _, n := range names {
			if strings.HasPrefix(n, prefix) {
				if n == prefix {
					t.Fatalf("%s calls the generic %s, not a copy", from, n)
				}
				return funcs[n]
			}
		}
		t.Fatalf("%s calls no %s: %v", from, prefix, names)
		return nil
	}
	show := callee("main_1", "Show")
	if names, through := calls(show); through > 0 || !strings.Contains(strings.Join(names, " "), "ergoLiteralPoint") {
		t.Errorf("Show's copy calls %v and %d through a value, not ergoLiteralPoint directly", names, through)
	}
	twice := callee("main_1", "Twice")
	if got := callee(twice["name"].(string), "Show")["name"]; got != show["name"] {
		t.Errorf("Twice's copy calls %v, not Show's copy %v", got, show["name"])
	}
}
