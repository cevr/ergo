package check_test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// seedBareRows names the seed TestBareRowOnlyIsEmptyRow starts from.
const seedBareRows = "ERGO_BARE_ROWS_SEED"

// TestBareRowOnlyIsEmptyRow is the seeded property of types.md, Generics
// 7, on the Go checker (compiler/check/types' law BareRowOnlyIsEmptyRow is
// the same rule on the Ergo checker): for a generated generic record T
// whose parameters are all rows, of either kind, the bare name T in a
// type position and the instance a call infers with every row empty are
// one type (one *Named, the instantiation cache's one fingerprint) and
// assign both ways; a bare literal T{…} where an instance is expected
// takes the expected rows, and with none expected the empty ones; a bare
// variant pattern takes its subject's rows. Mutants it alone catches
// (testdata/mutants.json): bare-row-only-refused (typExpr refuses a bare
// row-only name as before), bare-literal-empty (literalType reads a bare
// literal's name as a type position).
func TestBareRowOnlyIsEmptyRow(t *testing.T) {
	base := uint64(1)
	if v := os.Getenv(seedBareRows); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			t.Fatalf("%s=%q: %v", seedBareRows, v, err)
		}
		base = n
	}
	kinds := map[string]int{}
	for seed := base; seed < base+40; seed++ {
		src, n := bareRowsProgram(seed, kinds)
		pkg, ds := check.CheckSource(src)
		replay := fmt.Sprintf("replay: %s=%d go test -count=1 -run '^TestBareRowOnlyIsEmptyRow$' ./internal/stage0/check", seedBareRows, seed)
		if pkg == nil || len(ds) > 0 {
			t.Fatalf("seed %d (%d rows): want no diagnostic, got %s\n--- source\n%s\n%s", seed, n, describe(ds), src, replay)
		}
		var bare check.Type
		for _, f := range pkg.Funcs {
			if f.Name == "bare" {
				bare = f.Sig.Params[0].Type
			}
		}
		var inferred, literal []check.Type
		for x, ty := range pkg.Info.Types {
			switch e := x.(type) {
			case *syntax.CallExpr:
				if id, ok := e.Fun.(*syntax.Ident); ok && id.Name == "mk" {
					inferred = append(inferred, ty)
				}
			case *syntax.CompositeLit:
				if id, ok := e.Type.(*syntax.Ident); ok && id.Name == "T" && litIn(pkg, e, "free") {
					literal = append(literal, ty)
				}
			}
		}
		if bare == nil || len(inferred) == 0 || len(literal) == 0 {
			t.Fatalf("seed %d: the generator lost a form (bare %v, %d inferred, %d literals)\n%s", seed, bare, len(inferred), len(literal), replay)
		}
		for _, ty := range append(inferred, literal...) {
			if ty != bare {
				t.Fatalf("seed %d: the bare T is %v, and the empty-row instance is %v: two types\n--- source\n%s\n%s", seed, bare, ty, src, replay)
			}
		}
	}
	if kinds["fails"] == 0 || kinds["needs"] == 0 {
		t.Fatalf("the generator reached no row of a kind: %v", kinds)
	}
}

// litIn reports whether the literal x lies in the body of the package's
// function named fn.
func litIn(pkg *check.Package, x syntax.Node, fn string) bool {
	for _, f := range pkg.Funcs {
		if f.Name == fn && f.Decl != nil && f.Decl.Pos() <= x.Pos() && x.Pos() < f.Decl.End() {
			return true
		}
	}
	return false
}

// bareRowsProgram is seed's program: a record T of 1 to 3 row
// parameters, each an error row or a capability row, a function bare
// over the bare name, a generic constructor mk that infers the rows, and
// uses that assign each way, a bare literal with and without an expected
// instance, and a bare variant pattern over a row-only union.
func bareRowsProgram(seed uint64, kinds map[string]int) (string, int) {
	r := seed*0x9E3779B97F4A7C15 + 1
	next := func(n int) int {
		r ^= r << 13
		r ^= r >> 7
		r ^= r << 17
		return int(r % uint64(n))
	}
	n := 1 + next(3)
	var params, fields, args, mkParams, empties []string
	for i := range n {
		kind := []string{"fails", "needs"}[next(2)]
		kinds[kind]++
		params = append(params, fmt.Sprintf("R%d", i))
		fields = append(fields, fmt.Sprintf("f%d func() %s R%d", i, kind, i))
		mkParams = append(mkParams, fmt.Sprintf("f%d own func() %s R%d", i, kind, i))
		args = append(args, fmt.Sprintf("f%d: f%d", i, i))
		empties = append(empties, fmt.Sprintf("f%d: func() {}", i))
	}
	nones := strings.Repeat("func() {}, ", n)
	nones = strings.TrimSuffix(nones, ", ")
	ps := strings.Join(params, ", ")
	var b strings.Builder
	fmt.Fprintf(&b, "type T[%s] { %s }\n", ps, strings.Join(fields, ", "))
	fmt.Fprintf(&b, "type U[%s] =\n\t| A[%s]{t T[%s]}\n\t| B{}\n", ps, ps, ps)
	fmt.Fprintf(&b, "func mk[%s](%s) T[%s] {\n\tT{%s}\n}\n", ps, strings.Join(mkParams, ", "), ps, strings.Join(args, ", "))
	b.WriteString("func bare(t T) T { t }\n")
	fmt.Fprintf(&b, "func expected[%s](t T[%s]) T[%s] {\n\tT{..t, f0: t.f0}\n}\n", ps, ps, ps)
	fmt.Fprintf(&b, "func pattern[%s](u U[%s]) int {\n\tmatch u {\n\tcase A as a:\n\t\tlet _ = a.t\n\t\t1\n\tcase B:\n\t\t0\n\t}\n}\n", ps, ps)
	fmt.Fprintf(&b, "func free() T {\n\tT{%s}\n}\n", strings.Join(empties, ", "))
	fmt.Fprintf(&b, "func main() {\n\tlet mut v = mk(%s)\n\tv = bare(v)\n\tlet w T = mk(%s)\n\tlet _ = bare(w)\n\tlet _ = expected(v)\n\tlet _ = free()\n\tlet _ = pattern(A{t: w})\n}\n", nones, nones)
	return b.String(), n
}

// TestBareGenericRefusals: a bare generic name whose type has a type
// parameter is S108 with the form to write, its parameters up to the
// last type parameter (types.md, Generics 7). Rows for the text only;
// TestBareRowOnlyIsEmptyRow holds the rule. Mutant
// (testdata/mutants.json): bare-written-form-first, retired-std-plain, was-any-name.
func TestBareGenericRefusals(t *testing.T) {
	rows := []struct{ name, src, want string }{
		{"type then row", "type M[A, E] { a A, f func() fails E }\nfunc f(m M) {}\n", "S108:2 generic type M needs type arguments: write M[A] (types.md, Generics 7)"},
		{"row before a type", "type Mid[A, E, B] { a A, f func() fails E, b B }\nfunc f(m Mid) {}\n", "S108:2 generic type Mid needs type arguments: write Mid[A, E, B] (types.md, Generics 7)"},
		{"type only", "type Box[A] { a A }\nfunc f(b Box) {}\n", "S108:2 generic type Box needs type arguments: write Box[A] (types.md, Generics 7)"},
		// A retired Scoped twin is one S104 naming its replacement
		// (a declaration of its package says // ergo:was Old; was.go).
		{"retired type", "import actor\nfunc f(s actor.ScopedChildSpec) {}\n", "S104:2 actor.ScopedChildSpec is retired: write actor.ChildSpec, the declaration that replaces it (its doc says ergo:was ScopedChildSpec)"},
		{"retired function", "import actor\nfunc f() {\n\tlet _ = actor.ShutdownScoped\n}\n", "S104:3 actor.ShutdownScoped is retired: write actor.Shutdown, the declaration that replaces it (its doc says ergo:was ShutdownScoped)"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			_, d := check.CheckSource(r.src)
			head, msg, _ := strings.Cut(r.want, " ")
			for _, x := range d {
				if x.Code+":"+strconv.Itoa(x.Line) == head && x.Message == msg {
					return
				}
			}
			t.Fatalf("want %s: %s", r.want, describe(d))
		})
	}
}
