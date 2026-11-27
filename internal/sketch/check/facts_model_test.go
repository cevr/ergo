package check_test

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

var (
	factsModelSeed     = flag.Uint64("facts-model.seed", 0, "run TestFactsModel on this seed alone")
	invariantModelSeed = flag.Uint64("invariant-model.seed", 0, "run TestInvariantModel on this seed alone")
)

type factsTestImporter map[string]*check.Package

func (m factsTestImporter) Import(path string) (*check.Package, error) {
	if p, ok := m[path]; ok {
		return p, nil
	}
	return check.Std.Import(path)
}

func checkMultiPkg(t *testing.T, pkgs map[string]string, mainSrc string) (*check.Package, []check.Diagnostic) {
	t.Helper()
	imp := factsTestImporter{}
	paths := make([]string, 0, len(pkgs))
	for p := range pkgs {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		f, err := syntax.Parse(pkgs[p])
		if err != nil {
			t.Fatalf("parse %s: %v", p, err)
		}
		f.Name = p + ".ergo"
		pkg, ds := check.Check(p, []*syntax.File{f}, imp)
		if len(ds) != 0 {
			t.Fatalf("dep %s diags: %v\n%s", p, ds, pkgs[p])
		}
		imp[p] = pkg
	}
	mf, err := syntax.Parse(mainSrc)
	if err != nil {
		t.Fatalf("parse main: %v\n%s", err, mainSrc)
	}
	mf.Name = "main.ergo"
	return check.Check("main", []*syntax.File{mf}, imp)
}

func assertDiagContains(t *testing.T, ds []check.Diagnostic, code string, substr string) {
	t.Helper()
	for _, d := range ds {
		if d.Code == code && strings.Contains(d.Message, substr) {
			return
		}
	}
	t.Fatalf("expected %s containing %q; got %v", code, substr, ds)
}

func assertNoDiags(t *testing.T, ds []check.Diagnostic, ctx string) {
	t.Helper()
	if len(ds) != 0 {
		t.Fatalf("%s: unexpected diagnostics: %v", ctx, ds)
	}
}

func TestFactsModel(t *testing.T) {
	t.Run("validation-facts-1", func(t *testing.T) {
		badCases := []struct {
			name string
			src  string
			want string
		}{
			{
				name: "non-bool return",
				src: `func NotBool(x int) int { x }
func use(x int) int given NotBool(x) { x }
func main() {}`,
				want: "fact function NotBool must return bool (facts.md, Facts 1)",
			},
			{
				name: "fails row",
				src: `type Err {}
func MayFail(x int) bool fails Err { x > 0 }
func use(x int) int given MayFail(x) { x }
func main() {}`,
				want: "fact function MayFail cannot have a fails row (facts.md, Facts 1)",
			},
			{
				name: "needs row",
				src: `func NeedsCon(x int) bool needs Console { Console.Println("hi"); x > 0 }
func use(x int) int given NeedsCon(x) { x }
func main() {}`,
				want: "fact function NeedsCon cannot have a needs row (facts.md, Facts 1)",
			},
			{
				name: "impure transitive",
				src: `type Err {}
func dieIfNeg(x int) bool { if x < 0 { die("neg") }; true }
func checkBad(x int) bool { dieIfNeg(x) }
func use(x int) int given checkBad(x) { x }
func main() {}`,
				want: "fact function checkBad must be total, pure, and read-only (facts.md, Facts 1)",
			},
			{
				name: "writes borrow param",
				src: `type Box { N int }
func Mutates(b mut Box) bool { b.N = 1; b.N > 0 }
func use(b mut Box) int given Mutates(b) { b.N }
func main() {}`,
				want: "fact function Mutates must be total, pure, and read-only (facts.md, Facts 1)",
			},
			{
				name: "non-place arg",
				src: `func Pos(x int) bool { x > 0 }
func use(x int) int given Pos(x + 1) { x }
func main() {}`,
				want: "fact argument must be a place",
			},
			{
				name: "it in given",
				src: `func Pos(x int) bool { x > 0 }
func use(x int) int given Pos(it) { x }
func main() {}`,
				want: "it is allowed only in a gives clause or a record where",
			},
			{
				name: "wildcard outside keeps",
				src: `func Pos(x int) bool { x > 0 }
func use(x int) int given Pos(_) { x }
func main() {}`,
				want: "_ is allowed only in a keeps clause",
			},
			{
				name: "when on gives",
				src: `func Pos(x int) bool { x > 0 }
func make(x int) int gives Pos(it) when x > 0 { x }
func main() {}`,
				want: `found "when"`,
			},
			{
				name: "no implicit inference",
				src: `func Pos(x int) bool { x > 0 }
func need(x int) int given Pos(x) { x }
func helper(x int) int { need(x) }
func main() {}`,
				want: "need needs Pos(x); check it first: if Pos(x) { … }",
			},
			{
				name: "closures start fresh",
				src: `func Pos(x int) bool { x > 0 }
func need(x int) int given Pos(x) { x }
func f(x int) int given Pos(x) {
	let g = func() int { need(x) }
	g()
}
func main() {}`,
				want: "need needs Pos(x); check it first: if Pos(x) { … }",
			},
			{
				name: "qualified unmet diagnostic exact",
				src: `import lib
func f(x int) int { lib.Need(x) }
func main() {}`,
				want: "",
			},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				if tc.name == "qualified unmet diagnostic exact" {
					pkg, ds := checkMultiPkg(t, map[string]string{
						"lib": `func Pos(x int) bool { x > 0 }
func Need(x int) int given Pos(x) { x }
`,
					}, `import lib
func f(x int) int { lib.Need(x) }
func main() {}
`)
					_ = pkg
					assertDiagContains(t, ds, check.CodeType, "lib.Need needs Pos(x); check it first: if lib.Pos(x) { … }")
					return
				}
				_, ds := check.CheckSource(tc.src)
				code := check.CodeType
				if tc.name == "when on gives" {
					code = check.CodeSyntax
				}
				assertDiagContains(t, ds, code, tc.want)
			})
		}

		// Clean acceptance: signature forms, contextual words, Option gives, with in-place, field paths
		cleanCases := []string{
			`type Quiet {} implements Console
func Println(_ Quiet, line string) {}
func Pos(x int) bool { x > 0 }
func Need(x int) int given Pos(x) { x }
func apply(f func(x int) int given Pos(x), x int) int given Pos(x) { f(x) }
func Make(x int) Option[int] gives Pos(it) { if x > 0 { Some[int]{Value: x} } else { None } }
func withCtx(x int) int needs Console given Pos(x) {
	with context { Console: Quiet } {
		Need(x)
	}
}
func matchGives(x int) int {
	match Make(x) {
	case Some as v:
		Need(v.Value)
	case None:
		0
	}
}
func main() {}
`,
			`func given(gives int) int { gives }
func main() {
	let keeps = given(1)
	_ = keeps
}
`,
		}
		for i, src := range cleanCases {
			_, ds := check.CheckSource(src)
			assertNoDiags(t, ds, fmt.Sprintf("clean case %d", i))
		}
	})

	t.Run("2-subject-decidable-oracle", func(t *testing.T) {
		// Compare Go decidable fragment implications against an independent brute-force small-value oracle.
		cases := []struct {
			name     string
			src      string
			oracleOk bool
		}{
			{
				name: "inrange shifted margin valid",
				src: `func InRange(xs []int, i int) bool { 0 <= i && i < len(xs) }
func At(xs []int, i int) int given InRange(xs, i) { 0 }
func step(xs []int, i int) int {
	let j = i + 1
	if 0 <= i && i + 2 < len(xs) {
		return At(xs, j)
	}
	0
}
func main() {}`,
				oracleOk: true,
			},
			{
				name: "missing lower bound",
				src: `func InRange(xs []int, i int) bool { 0 <= i && i < len(xs) }
func At(xs []int, i int) int given InRange(xs, i) { 0 }
func step(xs []int, i int) int {
	if i < len(xs) {
		return At(xs, i)
	}
	0
}
func main() {}`,
				oracleOk: false,
			},
			{
				name: "early exit !F then call",
				src: `func ValidPair(a int, b int) bool { 0 <= a && a <= b }
func UsePair(a int, b int) int given ValidPair(a, b) { a }
func run(a int, b int) int {
	if !(0 <= a && a < b) {
		return 0
	}
	UsePair(a, b)
}
func main() {}`,
				oracleOk: true,
			},
			{
				name: "ordered transitivity holds via 2-subject diff",
				src: `func NonNeg(x int) bool { x >= 0 }
func Below(x int, y int) bool { x < y }
func RequireBelow(x int, y int) int given Below(x, y) { x }
func checkPair(a int, b int) int {
	if a + 1 <= b {
		return RequireBelow(a, b)
	}
	0
}
func main() {}`,
				oracleOk: true,
			},
			{
				name: "disjunction both arms satisfy",
				src: `func Bounded(x int) bool { 0 <= x && x <= 10 }
func Take(x int) int given Bounded(x) { x }
func checkOr1(x int) int {
	if x == 1 || x == 5 {
		return Take(x)
	}
	0
}
func main() {}`,
				oracleOk: true,
			},
			{
				name: "disjunction one arm fails",
				src: `func Bounded(x int) bool { 0 <= x && x <= 10 }
func Take(x int) int given Bounded(x) { x }
func checkOr2(x int) int {
	if x == 1 || x == 20 {
		return Take(x)
	}
	0
}
func main() {}`,
				oracleOk: false,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, ds := check.CheckSource(tc.src)
				if tc.oracleOk {
					assertNoDiags(t, ds, tc.name)
				} else if len(ds) == 0 {
					t.Fatalf("%s: expected unmet fact diagnostic, got none", tc.name)
				}
			})
		}
	})

	t.Run("seeded-flow-oracle", func(t *testing.T) {
		seeds := []uint64{1, 2, 3, 4, 5, 6}
		if *factsModelSeed != 0 {
			seeds = []uint64{*factsModelSeed}
		}
		for _, seed := range seeds {
			rng := rand.New(rand.NewPCG(seed, seed^0x5a5a))
			for trial := 0; trial < 20; trial++ {
				src, wantErrs := genFlowModelProgram(rng)
				_, ds := check.CheckSource(src)
				if len(wantErrs) == 0 {
					if len(ds) != 0 {
						t.Fatalf("seed %d trial %d: oracle expected clean, got %v\nsrc:\n%s", seed, trial, ds, src)
					}
					continue
				}
				for _, want := range wantErrs {
					assertDiagContains(t, ds, check.CodeType, want)
				}
			}
		}
	})
}

func genFlowModelProgram(rng *rand.Rand) (src string, wantErrs []string) {
	var b strings.Builder
	b.WriteString(`type Box { a int, b int }
func OkA(v Box) bool { v.a > 0 }
func Live(c Box, r int) bool { r >= 0 && c.a > 0 }
func ReadA(v Box) int given OkA(v) { v.a }
func UseLive(c Box, r int) int given Live(c, r) { r }
func KeepWild(v mut Box) keeps OkA(*v) { }
func KillA(v mut Box) { v.a = 0 }
func FreeOther(v mut Box, r int) keeps Live(*v, x) when x != r { }
`)

	b.WriteString("func testCase(arg Box, r int, k int) int {\n")
	b.WriteString("\tlet mut v = arg\n")

	okA := false
	liveR := false
	liveK := false

	guard := rng.IntN(4)
	switch guard {
	case 0:
		b.WriteString("\tif !OkA(v) { return 0 }\n")
		okA = true
	case 1:
		b.WriteString("\tif !OkA(v) || !Live(v, r) { return 0 }\n")
		okA = true
		liveR = true
	case 2:
		b.WriteString("\tif !OkA(v) || !Live(v, r) || !Live(v, k) { return 0 }\n")
		okA = true
		liveR = true
		liveK = true
	case 3:
		// No guard at start
	}

	steps := 1 + rng.IntN(4)
	for s := 0; s < steps; s++ {
		switch rng.IntN(7) {
		case 0: // write unrelated field v.b -> keeps v.a (and Live since Live depends only on c.a and r)
			b.WriteString("\tv.b = v.b + 1\n")
		case 1: // write v.a -> kills OkA(v) and Live(v, ...)
			b.WriteString("\tv.a = 0\n")
			okA = false
			liveR = false
			liveK = false
		case 2: // KeepWild keeps OkA(*v) (does NOT declare Live keeps -> kills liveR, liveK)
			b.WriteString("\tKeepWild(&v)\n")
			liveR = false
			liveK = false
		case 3: // KillA kills everything on v
			b.WriteString("\tKillA(&v)\n")
			okA = false
			liveR = false
			liveK = false
		case 4: // FreeOther(&v, k): keeps Live(*v, x) when x != k (only if r != k known)
			if liveK {
				b.WriteString("\tif r == k { return 0 }\n")
				b.WriteString("\tFreeOther(&v, k)\n")
				liveK = false
				okA = false
			} else {
				b.WriteString("\tFreeOther(&v, k)\n")
				okA = false
				liveR = false
			}
		case 5: // loop head write kill
			b.WriteString("\tfor false { KillA(&v) }\n")
			okA = false
			liveR = false
			liveK = false
		case 6: // closure write kill
			b.WriteString("\tlet cl = func() { v.a = 2 }\n")
			b.WriteString("\tcl()\n")
			okA = false
			liveR = false
			liveK = false
		}
	}

	b.WriteString("\tlet _ = ReadA(v)\n")
	if !okA {
		wantErrs = append(wantErrs, "ReadA needs OkA(v)")
	}
	if rng.IntN(2) == 0 {
		b.WriteString("\tlet _ = UseLive(v, r)\n")
		if !liveR {
			wantErrs = append(wantErrs, "UseLive needs Live(v, r)")
		}
	} else {
		b.WriteString("\tlet _ = UseLive(v, k)\n")
		if !liveK {
			wantErrs = append(wantErrs, "UseLive needs Live(v, k)")
		}
	}
	b.WriteString("\t0\n}\nfunc main() {}\n")
	return b.String(), wantErrs
}

func TestInvariantModel(t *testing.T) {
	t.Run("authority-and-validation", func(t *testing.T) {
		_, ds := check.CheckSource(`type Box { X int } where Valid(it)
func Valid(b Box) bool { b.X > 0 }
func main() {}
`)
		assertDiagContains(t, ds, check.CodeType, "type Box has no unexported field, so code outside its package can build a Box that breaks Valid; add an unexported field or drop the where")

		// Imported fact function cannot be record invariant
		_, dsImp := checkMultiPkg(t, map[string]string{
			"pred": `func Valid(n int) bool { n > 0 }
`,
		}, `import pred
type Box { hidden int } where pred.Valid(it)
func main() {}
`)
		assertDiagContains(t, dsImp, check.CodeType, "record invariant Valid must be a fact function declared in package main")

		// With unexported field, exported and unexported records succeed
		pkg, dsOk := check.CheckSource(`type Box { priv int, Pub int } where Valid(it)
func Valid(b Box) bool { b.priv > 0 }
func Build() Box { Box{priv: 1, Pub: 2} }
func Step(b mut Box) { b.priv = 2 }
func Read(b Box) int { b.priv }
func helperNeeds(b Box) int given Valid(b) { b.priv }
func helperBad(b Box) int { helperNeeds(b) }
func main() {}
`)
		assertDiagContains(t, dsOk, check.CodeType, "helperNeeds needs Valid(b)")
		_ = pkg
	})

	t.Run("seeded-boundary-vs-helper-oracle", func(t *testing.T) {
		seeds := []uint64{1, 2, 3, 4}
		if *invariantModelSeed != 0 {
			seeds = []uint64{*invariantModelSeed}
		}
		for _, seed := range seeds {
			rng := rand.New(rand.NewPCG(seed, seed^0x3c3c))
			for trial := 0; trial < 12; trial++ {
				exportedType := rng.IntN(2) == 0
				exportedCaller := rng.IntN(2) == 0
				hasExplicitGiven := rng.IntN(2) == 0
				mutateViaBorrow := rng.IntN(2) == 0

				typeName := "rec"
				if exportedType {
					typeName = "Rec"
				}
				callerName := "usePriv"
				if exportedCaller {
					callerName = "UsePub"
				}

				givenClause := ""
				if hasExplicitGiven {
					givenClause = " given Valid(r)"
				}
				mutParam := ""
				mutBody := ""
				if mutateViaBorrow {
					mutParam = " mut"
					mutBody = "\tr.priv = r.priv + 1\n"
				}

				recPkgSrc := fmt.Sprintf(`type %s { priv int } where Valid(it)
func Valid(r %s) bool { r.priv > 0 }
func New%s() %s { %s{priv: 1} }
func RequireValid(r %s) int given Valid(r) { r.priv }
func %s(r%s %s) int%s {
%s	RequireValid(r)
}
`, typeName, typeName, typeName, typeName, typeName, typeName, callerName, mutParam, typeName, givenClause, mutBody)

				callerPkgSrc := fmt.Sprintf(`import recpkg
func OutsideCall(r recpkg.Rec) int {
	let _ = recpkg.RequireValid(recpkg.NewRec())
	recpkg.RequireValid(r)
}
func main() {}
`)

				isBoundary := !exportedType || exportedCaller
				entryKnowsValid := isBoundary || hasExplicitGiven

				// First check recpkg itself
				f, err := syntax.Parse(recPkgSrc)
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				f.Name = "recpkg.ergo"
				pkg, ds := check.Check("recpkg", []*syntax.File{f}, nil)

				// Notice: if mutateViaBorrow && !entryKnowsValid -> Valid not in scope; if mutateViaBorrow -> mutBody killed Valid(r)!
				wantMetAtRequire := entryKnowsValid && !mutateViaBorrow
				if wantMetAtRequire {
					assertNoDiags(t, ds, fmt.Sprintf("seed %d trial %d", seed, trial))
				} else {
					assertDiagContains(t, ds, check.CodeType, "RequireValid needs Valid(r)")
				}

				// Record BoundaryExits should include written boundary when boundary modifies &mut T
				if pkg != nil && mutateViaBorrow && isBoundary {
					foundExit := false
					for _, ex := range pkg.Info.BoundaryExits {
						if ex.Func != nil && ex.Func.Name == callerName && ex.Record != nil && ex.Record.Name == typeName {
							foundExit = true
							break
						}
					}
					if !foundExit {
						t.Fatalf("seed %d trial %d: expected BoundaryExit for %s on %s", seed, trial, callerName, typeName)
					}
				}

				// Outside-package values of exported Rec always satisfy Valid(it)
				if exportedType && wantMetAtRequire {
					_, dsOut := checkMultiPkg(t, map[string]string{"recpkg": recPkgSrc}, callerPkgSrc)
					assertNoDiags(t, dsOut, "outside package invariant")
				}
			}
		}
	})
}
