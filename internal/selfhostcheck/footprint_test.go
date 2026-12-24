package selfhostcheck

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/testwait"
)

// goFootprints is the Go checker's footprint of each function declaration
// with a body, "F NAME caps=[A,B] opaque=BOOL poll=BOOL" as footdump writes
// them (caps are the package's own; a task start counts as opaque: the Ergo
// facts do not read tasks apart yet), of each function literal and trailing
// block, "L OFFSET opaque=BOOL poll=BOOL", sorted, then its dropped-result
// S110s, "D OFFSET MESSAGE". poll is Footprint.EntryPoll.
func goFootprints(pkg *check.Package, ds []check.Diagnostic) []string {
	var out []string
	for _, f := range pkg.Funcs {
		if f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil {
			continue
		}
		fp := pkg.Info.Footprints[f.Decl]
		var caps []string
		for _, c := range fp.Caps {
			if n, ok := c.(*check.Named); ok && n.Obj != nil && n.Obj.Pkg == pkg {
				caps = append(caps, n.Obj.Name)
			}
		}
		sort.Strings(caps)
		out = append(out, fmt.Sprintf("F %s caps=[%s] opaque=%t poll=%t", f.Name, strings.Join(caps, ","), fp.Opaque || fp.Tasks, fp.EntryPoll))
	}
	var lits []string
	for n := range pkg.Info.Literals {
		fp := pkg.Info.Footprints[n]
		lits = append(lits, fmt.Sprintf("L %d opaque=%t poll=%t", n.Pos(), fp.Opaque || fp.Tasks, fp.EntryPoll))
	}
	sort.Strings(lits)
	out = append(out, lits...)
	for _, d := range ds {
		if d.Code == check.CodeUnused && strings.HasPrefix(d.Message, "the result of ") {
			out = append(out, fmt.Sprintf("D %d %s", d.Offset, d.Message))
		}
	}
	return out
}

// fpGen draws a package of functions over two capabilities: each body
// charges a capability, calls another function (itself and its callers
// included, so components of one or several members are drawn), calls a
// value of a function type (unknown code), calls or passes a function
// literal whose body is drawn too, calls a function of another package or a
// method, or computes; some statements drop the value of a call (fpProgram).
type fpGen struct {
	r *rand.Rand
	n int
	// out is whether the bodies call out of the package, call a method or
	// pass a function.
	out bool
	b   strings.Builder
}

func (g *fpGen) line(depth int, s string) {
	g.b.WriteString(strings.Repeat("\t", depth) + s + "\n")
}

func (g *fpGen) stmts(depth, k int) {
	for range k {
		switch g.r.IntN(16) {
		case 0:
			g.line(depth, `Log.Put("x")`)
		case 1:
			g.line(depth, "let _ = Clock.Now()")
		case 2, 3:
			g.line(depth, fmt.Sprintf("let _ = f%d(n)", g.r.IntN(g.n)))
		case 4, 5:
			g.line(depth, fmt.Sprintf("f%d(n)", g.r.IntN(g.n)))
		case 6:
			g.line(depth, "same(n)")
		case 7:
			g.line(depth, "let g = func() int { n }")
			g.line(depth, "let _ = g()")
		case 8:
			if depth < 3 {
				g.line(depth, "if n > 0 {")
				g.stmts(depth+1, 1+g.r.IntN(2))
				g.line(depth, "}")
			}
		case 9:
			if depth < 3 {
				g.line(depth, "for _ in 0..n {")
				g.stmts(depth+1, 1+g.r.IntN(2))
				g.line(depth, "}")
			}
		case 10:
			if depth < 3 {
				g.line(depth, "let _ = func() int needs Log | Clock | dep.Bell {")
				g.stmts(depth+1, 1+g.r.IntN(2))
				g.line(depth+1, "n")
				g.line(depth, "}()")
			}
		case 11:
			if g.out && depth < 3 {
				g.line(depth, "let _ = "+[]string{"keep", "hold"}[g.r.IntN(2)]+"(func() int needs Log | Clock | dep.Bell {")
				g.stmts(depth+1, 1+g.r.IntN(2))
				g.line(depth+1, "n")
				g.line(depth, "})")
			}
		case 12:
			if !g.out {
				continue
			}
			g.line(depth, []string{"let _ = dep.Add(n)", "let _ = strings.Contains(\"ab\", \"b\")", "let _ = dep.Has(n)", "let _ = Box{V: n}.Plus(n)"}[g.r.IntN(4)])
		case 13:
			if !g.out {
				continue
			}
			g.line(depth, "let _ = "+[]string{"dep.Unknown(n)", "dep.Rings(n)", "Box{V: n}.Asks(n)"}[g.r.IntN(3)])
		case 14:
			if !g.out {
				continue
			}
			g.line(depth, fmt.Sprintf("let _ = keep(p%d)", g.r.IntN(g.n)))
		default:
			g.line(depth, "let _ = id(n) + 1")
		}
	}
}

// fpDep is the package m/dep the drawn programs import: a pure function, one
// that calls Go's strings, an opaque one and one that exercises a capability
// of its own.
const fpDep = `import go strings

type Bell { Ring() }

func Add(n int) int { n + 1 }

func Has(n int) bool { strings.Contains("ab", "b") && n > 0 }

func Unknown(n int) int {
	let g = func() int { n }
	g()
}

func Rings(n int) int needs Bell {
	Bell.Ring()
	n
}
`

// fpImporter is std with m/dep.
type fpImporter struct {
	check.Importer
	dep *check.Package
}

func (i fpImporter) Import(path string) (*check.Package, error) {
	if path == "m/dep" {
		return i.dep, nil
	}
	return i.Importer.Import(path)
}

// fpOut is whether seed's program calls out of its package, calls a method
// or passes a function: what footprint.Of reads less of than the Go checker.
func fpOut(seed uint32) bool { return seed%2 == 1 }

// fpProgram is the program of seed: two to six functions, each over the
// same signature, so any may call any, and a function to pass for each. An
// even seed's functions call nothing out of the package, call no method and
// pass no function (fpOut).
func fpProgram(seed uint32) string {
	g := &fpGen{r: rand.New(rand.NewPCG(uint64(seed), 0x6670)), n: 2 + int(seed%5), out: fpOut(seed)}
	g.b.WriteString("import m/dep\n")
	if g.out {
		g.b.WriteString("import strings\n")
	}
	g.b.WriteString("\ntype Log { Put(s string) }\n\ntype Clock { Now() int }\n\nfunc id(x int) int { x }\n\nfunc same[T](x T) T { x }\n\n")
	g.b.WriteString("func keep(_ func() int needs Log | Clock | dep.Bell) int { 1 }\n\nfunc hold(_ own func() int needs Log | Clock | dep.Bell) int { 1 }\n\ntype Box { V int }\n\nfunc Plus(b Box, n int) int { b.V + n }\n\nfunc Asks(b Box, n int) int needs Clock {\n\tlet _ = Clock.Now()\n\tb.V + n\n}\n\n")
	if g.out {
		g.b.WriteString("func uses() bool { strings.Contains(\"a\", \"b\") }\n\n")
	}
	for i := range g.n {
		g.line(0, fmt.Sprintf("func f%d(n int) int needs Log | Clock | dep.Bell {", i))
		g.stmts(1, g.r.IntN(4))
		g.line(1, "n")
		g.line(0, "}")
		g.b.WriteString("\n")
		g.b.WriteString(fmt.Sprintf("func p%d() int needs Log | Clock | dep.Bell { f%d(1) }\n\n", i, i))
	}
	g.b.WriteString("func main() {}\n")
	return g.b.String()
}

// TestCompilerFootprintsAgree is CHECK-FOOTPRINTS' agreement: the
// footprint compiler/check/footprint solves for each function declaration
// (footdump's F lines) is the Go checker's (Info.Footprints; footprint.go),
// and the dropped results compiler/check/diag reports (D lines) are the Go
// checker's (discard.go), over
//   - seeded packages of functions that charge two capabilities, call each
//     other in components of one or more members, call a value of a
//     function type, call and pass function literals, call methods and the
//     functions of m/dep and std strings, and drop the values of calls
//     (fpProgram): both answers equal, each frame's entry poll and each
//     literal's among them. The dropped results that the facts without the
//     imports' footprints (footprint.Of, W lines) give are the same for the
//     even seeds (fpOut);
//   - the ownership-flow programs (flowProgram), whose generic bodies drop
//     the value of keep: the dropped results equal, and no function the
//     Ergo facts call pure is impure to the Go checker (they may be
//     opaque where the Go checker knows more);
//   - a defects function whose result a statement drops (kills mutant
//     footprint-dies-ignored).
//
// A failing seed prints the source, both answers and the replay command.
//
// It builds Go because footdump is the Ergo program under test: only its
// lowered, built form runs.
func TestCompilerFootprintsAgree(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	base := uint32(1)
	if v := os.Getenv(seedVariable); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			t.Fatalf("%s=%q: %v", seedVariable, v, err)
		}
		base = uint32(n)
	}
	type fpCase struct {
		name, src, replay  string
		want, ext, foreign []string
		// exact is whether the F and L lines are compared too, wide whether
		// the program is one of fpOut.
		exact, wide bool
	}
	var cases []fpCase
	parse := func(name, src string) *syntax.File {
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("%s: does not parse: %v\n%s", name, err, src)
		}
		return f
	}
	dep, ds := check.Check("m/dep", []*syntax.File{parse("m/dep", fpDep)}, check.Std)
	if len(ds) > 0 {
		t.Fatalf("m/dep: %v", ds)
	}
	std, err := check.Std.Import("strings")
	if err != nil {
		t.Fatal(err)
	}
	add := func(name, src, replay string, exact, wide bool) {
		pkg, ds := check.Check("main", []*syntax.File{parse(name, src)}, fpImporter{check.Std, dep})
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		cases = append(cases, fpCase{name: name, src: src, replay: replay, want: goFootprints(pkg, ds), ext: ext, foreign: foreign, exact: exact, wide: wide})
	}
	for seed := base; seed < base+200; seed++ {
		add(fmt.Sprintf("footprint seed %d", seed), fpProgram(seed), fmt.Sprintf("%s=%d", seedVariable, seed), true, fpOut(seed))
	}
	for seed := base; seed < base+300; seed++ {
		add(fmt.Sprintf("flow seed %d", seed), flowProgram(seed), fmt.Sprintf("%s=%d", seedVariable, seed), false, false)
	}
	add("defects call", "type Bad { msg string }\n\nfunc must(x int) int defects {\n\tif x < 0 {\n\t\tdie Bad{msg: \"neg\"}\n\t}\n\tx\n}\n\nfunc useMust(x int) defects {\n\tmust(x)\n}\n\nfunc main() {}\n", fmt.Sprintf("%s=%d", seedVariable, base), true, false)
	tmp := t.TempDir()
	// The imports stand before the cases, whose calls read their footprints.
	var manifest []string
	list := func(path, name string, pkg *check.Package, files []string) {
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		e, fo := filepath.Join(tmp, name+".ext"), filepath.Join(tmp, name+".foreign")
		writeLines(t, e, ext)
		writeLines(t, fo, foreign)
		manifest = append(manifest, strings.Join(append([]string{path, e, fo}, files...), " "))
	}
	depFile := filepath.Join(tmp, "dep.ergo")
	writeLines(t, depFile, []string{strings.TrimSuffix(fpDep, "\n")})
	list("m/dep", "dep", dep, []string{depFile})
	var stdFiles []string
	for _, f := range ergoFiles(t, filepath.Join(stdDir(), "strings")) {
		if !strings.HasSuffix(f, "_test.ergo") {
			stdFiles = append(stdFiles, f)
		}
	}
	list("strings", "strings", std, stdFiles)
	deps := len(manifest)
	for i, c := range cases {
		dir := filepath.Join(tmp, strconv.Itoa(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		f, e, fo := filepath.Join(dir, "p.ergo"), filepath.Join(tmp, fmt.Sprintf("ext%d", i)), filepath.Join(tmp, fmt.Sprintf("foreign%d", i))
		writeLines(t, f, []string{strings.TrimSuffix(c.src, "\n")})
		writeLines(t, e, c.ext)
		writeLines(t, fo, c.foreign)
		manifest = append(manifest, strings.Join([]string{"main", e, fo, f}, " "))
	}
	m := filepath.Join(tmp, "manifest")
	writeLines(t, m, manifest)
	bin := filepath.Join(t.TempDir(), "footdump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", bin, "./cmd/footdump"); err != nil {
		t.Fatalf("ergo build ./cmd/footdump: %v\n%s", err, o)
	}
	got := make([][]string, len(cases))
	at := -1 - deps
	for _, l := range runDump(t, ctx, bin, "-std", stdDir(), "-corpus", m) {
		switch {
		case strings.HasPrefix(l, "@pkg "):
			at++
		case at >= 0 && at < len(cases):
			got[at] = append(got[at], l)
		}
	}
	if at != len(cases)-1 {
		t.Fatalf("footdump -corpus wrote %d packages, want %d", at+1+deps, len(cases)+deps)
	}
	failed, pure, dropped, polls := 0, 0, 0, 0
	for i, c := range cases {
		var wides []string
		got[i] = slices.DeleteFunc(got[i], func(l string) bool {
			d, ok := strings.CutPrefix(l, "W ")
			if ok {
				wides = append(wides, "D "+d)
			}
			return ok
		})
		want, have := c.want, got[i]
		if !c.exact {
			want, have = drops(want), drops(have)
			if bad := impure(c.want, got[i]); bad != "" {
				want, have = append(want, bad), append(have, "pure: "+bad)
			}
		}
		for _, l := range c.want {
			if strings.HasPrefix(l, "D ") {
				dropped++
			} else if strings.Contains(l, "caps=[] opaque=false poll=") {
				pure++
			}
			if c.exact && strings.HasSuffix(l, "poll=true") {
				polls++
			}
		}
		if !c.wide {
			want, have = append(slices.Clone(want), "footprint.Of:"), append(slices.Clone(have), "footprint.Of:")
			want, have = append(want, drops(c.want)...), append(have, wides...)
		}
		if slices.Equal(want, have) {
			continue
		}
		failed++
		if failed > 5 {
			continue
		}
		t.Errorf("%s: footprints differ\n--- go\n%s\n--- ergo\n%s\n--- source\n%s\nreplay: %s go test -count=1 -run '^TestCompilerFootprintsAgree$' ./internal/selfhostcheck (the first seed is the failing one)", c.name, strings.Join(want, "\n"), strings.Join(have, "\n"), c.src, c.replay)
	}
	if failed > 0 {
		t.Errorf("%d of %d cases differ", failed, len(cases))
	}
	if pure == 0 || dropped == 0 || polls == 0 {
		t.Fatalf("the draw reaches %d pure functions, %d dropped results and %d entry polls: a side is not reached", pure, dropped, polls)
	}
	t.Logf("%d cases compared: %d pure functions, %d dropped results, %d entry polls", len(cases), pure, dropped, polls)
}

// drops is the D lines of a footprint answer.
func drops(ls []string) []string {
	var out []string
	for _, l := range ls {
		if strings.HasPrefix(l, "D ") {
			out = append(out, l)
		}
	}
	return out
}

// impure is the first function the Ergo answer have calls pure that the
// Go answer want does not, or "".
func impure(want, have []string) string {
	goes := map[string]string{}
	for _, l := range want {
		if f := strings.Fields(l); len(f) == 5 && f[0] == "F" {
			goes[f[1]] = l
		}
	}
	for _, l := range have {
		if f := strings.Fields(l); len(f) == 5 && f[0] == "F" && strings.Contains(l, "caps=[] opaque=false poll=") && goes[f[1]] != l {
			return l
		}
	}
	return ""
}
