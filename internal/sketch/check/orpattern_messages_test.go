package check_test

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
)

// TestOrPatternMessages pins the text and line of the diagnostics of
// nested alternatives (FK7a; syntax/orpattern.go), which the property
// TestNestedAlternativesMatchTheirExpansion compares by code and line only.
// Mutants (syntax ledger): | is admitted in a package let pattern
// (orp-let-admitted), in a let mut (rsi-let-bar-mut), in a typed let
// (rsi-let-bar-typed), in a for's key (rsi-for-bar-key); a let past 64
// patterns is admitted (rsi-let-bar-cap);
// a case past 64 patterns is admitted (orp-cap-missing); an alternative
// covered by its sibling is said to be covered by an earlier case
// (orp-covered-sibling-text); check ledger: a let's alternatives with no
// join are said to be a case's patterns (rsi-let-join-text).
func TestOrPatternMessages(t *testing.T) {
	const decls = "type A {}\ntype B {}\ntype U = A | B\n"
	cases := []struct {
		name, src string
		line      int
		code, has string
	}{
		{"| in a package let", "let (a | b, c) = (1, 2)\n", 1, "S001",
			"a package let's pattern matches one shape"},
		{"| in a let mut", decls + "func f(u U) int {\n\tlet mut A | B = u\n\t1\n}\n", 5, "S001",
			"a let mut binds no alternatives: bind them with let, then copy into a let mut"},
		{"| in a typed let", decls + "func f(u U) int {\n\tlet A | B U = u\n\t1\n}\n", 5, "S001",
			"a let with alternatives matches its value's own type: convert the value, not the pattern"},
		{"| in a for's key", "func f(xs []int) int {\n\tfor 0 | 1, x in xs {\n\t\tlet _ = x\n\t}\n\t1\n}\n", 2, "S001",
			"a for's index or key binds one shape; match on it in the body"},
		{"a let past 64 patterns", "func f(x (int, int, int, int)) int {\n\tlet (1 | 2 | 3 | 4 | _, 1 | 2 | 3 | 4 | _, 1 | 2 | 3 | 4 | _, a) = x\n\ta\n}\n", 2, "S001",
			"this let pattern expands to 125 patterns, more than 64"},
		{"past 64 patterns", "func f(x (int, int, int, int)) int {\n\tmatch x {\n\tcase (1 | 2 | 3, 1 | 2 | 3, 1 | 2 | 3, 1 | 2 | 3):\n\t\t1\n\tcase _:\n\t\t2\n\t}\n}\n", 3, "S001",
			"this case expands to 81 patterns, more than 64: split it into several cases"},
		{"a sibling covers an alternative", decls + "func f(u U) int {\n\tmatch (u, 1) {\n\tcase (A | A, _):\n\t\t1\n\tcase _:\n\t\t2\n\t}\n}\n", 6, "S108",
			"an alternative of `(A | A, _)` is already covered by an earlier alternative of it"},
		{"a let's alternatives with no join", "type V = I{N int} | S{N string}\nfunc f(v V) int {\n\tlet I{n} | S{n} = v\n\t1\n}\n", 3, "S108",
			"n is bound as int by the first alternative and as string here, and the two have no join: a name the alternatives of a let pattern bind"},
	}
	for _, c := range cases {
		_, diags := check.CheckSource(c.src + "func main() {}\n")
		ok := false
		for _, d := range diags {
			if d.Code == c.code && d.Line == c.line && strings.Contains(d.Message, c.has) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s: want %s at line %d with %q, got %s\n%s", c.name, c.code, c.line, c.has, describe(diags), c.src)
		}
	}
}
