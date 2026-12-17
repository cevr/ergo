package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

// TestLeanClosureIsAllowed is the lean command's guard: its build closure
// holds only the std packages and compiler "import go" sites lean.allow
// lists, none of the packages a "deny" line names, and every allow line is
// still held (a cut edge leaves the list). It reads the repository's
// sources in process.
func TestLeanClosureIsAllowed(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Of(repo, "compiler/cmd/ergo-nb2")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("lean.allow")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range leanDrift(c, string(text)) {
		t.Error(d)
	}
}

// leanDrift is every way closure c breaks the policy allow (lean.allow's
// text): a std package or compiler "import go" site no "std"/"go" line
// lists, a package a "deny" line names (the path itself or a package below
// it; "deny modules" is every module package), and an allow line c no
// longer holds.
func leanDrift(c Closure, allow string) []string {
	allowed := map[string]bool{}
	var denied []string
	for _, line := range strings.Split(allow, "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if p, ok := strings.CutPrefix(line, "deny "); ok {
			denied = append(denied, p)
			continue
		}
		allowed[line] = true
	}
	var drift []string
	for _, p := range c.Pkgs {
		for _, d := range denied {
			if p.Path == d || strings.HasPrefix(p.Path, d+"/") || (d == "modules" && p.Kind == "module") {
				drift = append(drift, fmt.Sprintf("lean closure reaches denied %s (%s): cut the edge", p.Path, strings.Join(p.Chain, " -> ")))
			}
		}
	}
	var held []string
	for _, p := range c.OfKind("std") {
		held = append(held, "std "+p)
	}
	for _, g := range c.GoImports("compiler") {
		held = append(held, "go "+g)
	}
	for _, h := range held {
		if !allowed[h] {
			p := h[strings.Index(h, " ")+1:]
			if i := strings.Index(p, "/"); strings.HasPrefix(h, "go ") && i >= 0 {
				p = p[:strings.LastIndex(p[:strings.Index(p, ":")], "/")]
			}
			chain := ""
			if pkg, ok := c.Pkg(p); ok {
				chain = strings.Join(pkg.Chain, " -> ")
			}
			drift = append(drift, fmt.Sprintf("lean closure gained %q (%s): cut the edge, or list it in scripts/nb2closure/lean.allow", h, chain))
		}
	}
	for a := range allowed {
		if !slices.Contains(held, a) {
			drift = append(drift, fmt.Sprintf("lean.allow lists %q, which the closure no longer holds: remove the line", a))
		}
	}
	return drift
}

// TestLeanDriftRefusesDenied checks leanDrift's deny rule on a synthetic
// tree whose root reaches compiler/eval below a std-free chain: the
// repository's own closure reaches no denied package once the cut is made,
// so only a fixture shows the rule refusing one. A Go test because the
// guard and its closure reader are Go (scripts/nb2closure); no Ergo
// package reads this tool.
func TestLeanDriftRefusesDenied(t *testing.T) {
	dir := t.TempDir()
	for rel, src := range map[string]string{
		"compiler/app/main.ergo":  "import compiler/mid\nfunc main() int { mid.Pub() }\n",
		"compiler/mid/mid.ergo":   "import compiler/eval\nfunc Pub() int { eval.Run() }\n",
		"compiler/eval/eval.ergo": "func Run() int { 1 }\n",
	} {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Of(dir, "compiler/app")
	if err != nil {
		t.Fatal(err)
	}
	got := leanDrift(c, "deny compiler/eval\ndeny compiler/ev\n")
	want := []string{"lean closure reaches denied compiler/eval (compiler/app -> compiler/mid -> compiler/eval): cut the edge"}
	if !slices.Equal(got, want) {
		t.Fatalf("leanDrift:\ngot  %q\nwant %q", got, want)
	}
}

// TestFuncsTableFixture checks the declaration-reach rule (exported/main
// seeds, unexported-type methods, test/law exclusion, test-only import
// exclusion) on a small synthetic fixture matching backend.BuildClosureOf.
func TestFuncsTableFixture(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, src string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("compiler/app/main.ergo", strings.Join([]string{
		"import compiler/used",
		"import compiler/testonly",
		"type box { n int }",
		"func val(b box) int { b.n }",
		"func helper() int { val(box{n: used.Pub()}) }",
		"func testHelper() int { testonly.Only() }",
		"func main() int { helper() }",
		"test T { assert testHelper() == 1 }",
		"law L(x int) { testHelper() == 1 }",
	}, "\n")+"\n")
	write("compiler/used/used.ergo", "func Pub() int { priv() }\nfunc priv() int { 1 }\nfunc dead() int { 2 }\n")
	write("compiler/testonly/testonly.ergo", "func Only() int { 1 }\n")

	c, err := Of(dir, "compiler/app")
	if err != nil {
		t.Fatal(err)
	}
	got := FuncsTable(c)
	want := strings.Join([]string{
		"# Build closure of compiler/app",
		"# Packages: 2, Functions: 5",
		"pkg\tcompiler/app\tcompiler\t3",
		"fn\tcompiler/app\tval",
		"fn\tcompiler/app\thelper",
		"fn\tcompiler/app\tmain",
		"pkg\tcompiler/used\tcompiler\t2",
		"fn\tcompiler/used\tPub",
		"fn\tcompiler/used\tpriv",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("FuncsTable mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// closureGenDecl is one generated declaration. plain and dotted are the
// declaration names its body mentions (dotted as x.name); typ is a typed
// func's first-parameter type; uses are the import paths its body names as
// alias. Mentions are name tokens: nb2closure reads Ergo text, so a token
// is exactly the edge the generated graph declares.
type closureGenDecl struct {
	name   string
	kind   string // func, type, test or law
	typ    string
	plain  []string
	dotted []string
	uses   []string
}

type closureGenImport struct {
	path     string
	goImport bool
}

func closureGenAlias(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

type closureGenPkg struct {
	path    string
	dir     string
	kind    string
	file    string
	imports []closureGenImport
	decls   []closureGenDecl
}

// closureGenTree builds one seeded multi-package tree: a chain of
// compiler/std/module packages reachable from compiler/app through
// reached declarations, a leaf package only test, law and dead
// declarations name, and per package a reached and a dead unexported
// type with methods (the dead one's only dotted-mentioned), an
// exported-type typed func, test/law-only helpers, and import go sites
// used by reached, test and dead declarations respectively. See
// closureGenSource for how the graph is written as Ergo text.
func closureGenTree(rng *rand.Rand, seed int) []*closureGenPkg {
	n := 3 + rng.Intn(4)
	leafPath := fmt.Sprintf("compiler/only%d", seed)
	paths := make([]string, n)
	dirs := make([]string, n)
	kinds := make([]string, n)
	paths[0], dirs[0], kinds[0] = "compiler/app", "compiler/app", "compiler"
	for i := 1; i < n; i++ {
		switch i % 3 {
		case 1:
			paths[i] = fmt.Sprintf("compiler/c%d", i)
			dirs[i], kinds[i] = paths[i], "compiler"
		case 2:
			paths[i] = fmt.Sprintf("s%d", i)
			dirs[i], kinds[i] = "std/"+paths[i], "std"
		case 0:
			paths[i] = fmt.Sprintf("m%d", i)
			dirs[i], kinds[i] = "modules/"+paths[i], "module"
		}
	}
	counter := 0
	nextID := func() int { counter++; return counter }
	var pkgs []*closureGenPkg
	for i := 0; i < n; i++ {
		p := &closureGenPkg{path: paths[i], dir: dirs[i], kind: kinds[i], file: closureGenAlias(paths[i]) + ".ergo"}
		var potential []string
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			if j == i+1 || rng.Intn(100) < 40 {
				p.imports = append(p.imports, closureGenImport{path: paths[j]})
				potential = append(potential, paths[j])
			}
		}
		p.imports = append(p.imports, closureGenImport{path: leafPath})
		golib := fmt.Sprintf("example.com/golib%d", i)
		gtest := fmt.Sprintf("example.com/gtest%d", i)
		gdead := fmt.Sprintf("example.com/gdead%d", i)
		p.imports = append(p.imports,
			closureGenImport{path: golib, goImport: true},
			closureGenImport{path: gtest, goImport: true},
			closureGenImport{path: gdead, goImport: true})

		boxT := fmt.Sprintf("box%d", nextID())
		crateT := fmt.Sprintf("crate%d", nextID())
		boxBigT := fmt.Sprintf("Box%d", nextID())
		meth := fmt.Sprintf("Meth%d", nextID())
		methLo := fmt.Sprintf("meth%d", nextID())
		cmeth := fmt.Sprintf("Cmeth%d", nextID())
		hd := fmt.Sprintf("hd%d", nextID())
		emeth := fmt.Sprintf("Emeth%d", nextID())
		emethLo := fmt.Sprintf("emeth%d", nextID())
		hm := fmt.Sprintf("h%d", nextID())
		hmLo := fmt.Sprintf("h%d", nextID())
		pub := fmt.Sprintf("Pub%d", nextID())
		dead := fmt.Sprintf("dead%d", nextID())
		tonly := fmt.Sprintf("tonly%d", nextID())
		lonly := fmt.Sprintf("lonly%d", nextID())
		th := fmt.Sprintf("th%d", nextID())
		lh := fmt.Sprintf("lh%d", nextID())
		testName := fmt.Sprintf("Test%d", nextID())
		lawName := fmt.Sprintf("Law%d", nextID())

		add := func(d closureGenDecl) { p.decls = append(p.decls, d) }
		add(closureGenDecl{name: boxBigT, kind: "type"})
		add(closureGenDecl{name: boxT, kind: "type"})
		add(closureGenDecl{name: crateT, kind: "type"})
		add(closureGenDecl{name: meth, kind: "func", typ: boxT, plain: []string{hm}})
		add(closureGenDecl{name: methLo, kind: "func", typ: boxT, plain: []string{hmLo}})
		add(closureGenDecl{name: cmeth, kind: "func", typ: crateT, plain: []string{hd}})
		add(closureGenDecl{name: hd, kind: "func"})
		add(closureGenDecl{name: emeth, kind: "func", typ: boxBigT})
		add(closureGenDecl{name: emethLo, kind: "func", typ: boxBigT})
		add(closureGenDecl{name: hm, kind: "func"})
		add(closureGenDecl{name: hmLo, kind: "func"})

		pubPlain := []string{boxT, testName, lawName}
		if seed%2 == 0 {
			pubPlain = append(pubPlain, emethLo)
		}
		var pubUses []string
		for _, u := range append([]string{golib}, potential...) {
			if u == golib || rng.Intn(100) < 25 {
				if !slices.Contains(pubUses, u) {
					pubUses = append(pubUses, u)
				}
			}
		}
		add(closureGenDecl{name: pub, kind: "func", plain: pubPlain, dotted: []string{cmeth}, uses: pubUses})
		if i == 0 {
			add(closureGenDecl{name: "main", kind: "func", plain: []string{pub}})
		}

		var deadUses []string
		if i+1 < n {
			deadUses = append(deadUses, paths[i+1])
		}
		deadUses = append(deadUses, gdead, leafPath)
		add(closureGenDecl{name: dead, kind: "func", plain: []string{hd}, uses: deadUses})
		add(closureGenDecl{name: tonly, kind: "func", plain: []string{th}})
		add(closureGenDecl{name: lonly, kind: "func", plain: []string{lh}})
		add(closureGenDecl{name: th, kind: "func"})
		add(closureGenDecl{name: lh, kind: "func"})
		add(closureGenDecl{name: testName, kind: "test", plain: []string{tonly}, uses: []string{gtest, leafPath}})
		add(closureGenDecl{name: lawName, kind: "law", plain: []string{lonly}, uses: []string{leafPath}})

		var extraNames []string
		for k := 0; k < 2+rng.Intn(3); k++ {
			name := fmt.Sprintf("f%d", nextID())
			if rng.Intn(2) == 0 {
				name = fmt.Sprintf("F%d", counter)
			}
			var plain, dotted, uses []string
			for _, cand := range append([]string{pub, emeth}, extraNames...) {
				if rng.Intn(100) < 40 {
					plain = append(plain, cand)
				}
			}
			if rng.Intn(100) < 30 {
				dotted = append(dotted, []string{meth, methLo, cmeth}[rng.Intn(3)])
			}
			for _, u := range potential {
				if rng.Intn(100) < 20 {
					uses = append(uses, u)
				}
			}
			if rng.Intn(100) < 30 {
				uses = append(uses, golib)
			}
			add(closureGenDecl{name: name, kind: "func", plain: plain, dotted: dotted, uses: uses})
			extraNames = append(extraNames, name)
		}
		pkgs = append(pkgs, p)
	}
	leaf := &closureGenPkg{
		path: leafPath, dir: leafPath, kind: "compiler", file: "only.ergo",
		decls: []closureGenDecl{
			{name: fmt.Sprintf("Leaf%d", seed), kind: "func"},
			{name: fmt.Sprintf("leafdead%d", seed), kind: "func"},
		},
	}
	return append(pkgs, leaf)
}

func closureGenBodyTokens(p *closureGenPkg, byKind map[string]string, d closureGenDecl) string {
	var toks []string
	for _, name := range d.plain {
		if byKind[name] == "func" {
			toks = append(toks, name+"()")
		} else {
			toks = append(toks, name)
		}
	}
	for _, name := range d.dotted {
		toks = append(toks, "v."+name+"()")
	}
	for i, u := range d.uses {
		toks = append(toks, fmt.Sprintf("%s.Use%d", closureGenAlias(u), i))
	}
	if len(toks) == 0 {
		return "1"
	}
	return strings.Join(toks, " + ")
}

// closureGenSource writes a generated package as the one Ergo file
// nb2closure reads: import lines first, then one line per declaration.
func closureGenSource(p *closureGenPkg) string {
	byKind := map[string]string{}
	for _, d := range p.decls {
		byKind[d.name] = d.kind
	}
	var b strings.Builder
	for _, im := range p.imports {
		if im.goImport {
			fmt.Fprintf(&b, "import go %s\n", im.path)
		} else {
			fmt.Fprintf(&b, "import %s\n", im.path)
		}
	}
	for _, d := range p.decls {
		body := closureGenBodyTokens(p, byKind, d)
		switch d.kind {
		case "type":
			fmt.Fprintf(&b, "type %s { n int }\n", d.name)
		case "test":
			fmt.Fprintf(&b, "test %s { assert %s }\n", d.name, body)
		case "law":
			fmt.Fprintf(&b, "law %s(x int) { %s }\n", d.name, body)
		default:
			params := "()"
			if d.typ != "" {
				params = "(v " + d.typ + ")"
			}
			fmt.Fprintf(&b, "func %s%s int { %s }\n", d.name, params, body)
		}
	}
	return b.String()
}

// closureOraclePkg is the plain reference for one generated package: the
// seeds (exported and main, never test/law, never a method on an
// unexported type), reach by plain and dotted name tokens and by a
// reached type to its methods, then the imports a reached declaration
// names (deps and import go sites).
func closureOraclePkg(p *closureGenPkg) (funcs, deps, goImp []string) {
	byName := map[string]int{}
	types := map[string]bool{}
	for i, d := range p.decls {
		byName[d.name] = i
		if d.kind == "type" {
			types[d.name] = true
		}
	}
	isMethod := make([]bool, len(p.decls))
	methods := map[string][]int{}
	for i, d := range p.decls {
		if d.kind == "func" && d.typ != "" && types[d.typ] && !exported(d.typ) {
			isMethod[i] = true
			methods[d.typ] = append(methods[d.typ], i)
		}
	}
	reached := make([]bool, len(p.decls))
	var queue []int
	reach := func(i int) {
		if !reached[i] {
			reached[i] = true
			queue = append(queue, i)
		}
	}
	isTestGen := func(d closureGenDecl) bool { return d.kind == "law" || d.kind == "test" }
	for i, d := range p.decls {
		if isTestGen(d) || isMethod[i] {
			continue
		}
		if exported(d.name) || d.name == "main" || d.name == "" {
			reach(i)
		}
	}
	for len(queue) > 0 {
		i := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		d := p.decls[i]
		if d.kind == "type" {
			for _, j := range methods[d.name] {
				reach(j)
			}
		}
		visit := func(name string, dotted bool) {
			j, ok := byName[name]
			if !ok || isTestGen(p.decls[j]) || (dotted && isMethod[j]) {
				return
			}
			reach(j)
		}
		for _, name := range d.plain {
			visit(name, false)
		}
		if d.typ != "" {
			visit(d.typ, false)
		}
		for _, name := range d.dotted {
			visit(name, true)
		}
	}
	for i, d := range p.decls {
		if d.kind == "func" && reached[i] {
			funcs = append(funcs, d.name)
		}
	}
	for _, im := range p.imports {
		for i, d := range p.decls {
			if !reached[i] || !slices.Contains(d.uses, im.path) {
				continue
			}
			if im.goImport {
				goImp = append(goImp, p.file+": import go "+im.path)
			} else {
				deps = append(deps, im.path)
			}
			break
		}
	}
	return funcs, deps, goImp
}

type closureWant struct {
	order []string
	funcs map[string][]string
	kinds map[string]string
	sites map[string][]string // goImp sites per package, in BFS order
}

func closureOracle(pkgs []*closureGenPkg, root string) closureWant {
	byPath := map[string]*closureGenPkg{}
	for _, p := range pkgs {
		byPath[p.path] = p
	}
	w := closureWant{funcs: map[string][]string{}, kinds: map[string]string{}, sites: map[string][]string{}}
	seen := map[string]bool{root: true}
	queue := []string{root}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		p := byPath[path]
		funcs, deps, goImp := closureOraclePkg(p)
		w.order = append(w.order, path)
		w.funcs[path] = funcs
		w.sites[path] = goImp
		w.kinds[path] = p.kind
		slices.Sort(deps)
		for _, dep := range deps {
			if !seen[dep] {
				seen[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	return w
}

func (w closureWant) goImports(kind string) []string {
	var out []string
	for _, path := range w.order {
		if kind != "" && w.kinds[path] != kind {
			continue
		}
		for _, g := range w.sites[path] {
			out = append(out, path+"/"+g)
		}
	}
	return out
}

func (w closureWant) ofKind(kind string) []string {
	var out []string
	for _, path := range w.order {
		if w.kinds[path] == kind {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

// TestClosureReachMatchesGraphOracle generates seeded synthetic Ergo
// trees and compares Of against a plain BFS reference over the generated
// graph: reachable packages in BFS order, reached function names per
// package, and import go sites per kind. It kills the mutants the
// fixture cannot: a method reached only through its unexported type, a
// dotted mention of a method on a dead type, and a method on an exported
// type that is no method at all. A failure prints the seed and sources.
func TestClosureReachMatchesGraphOracle(t *testing.T) {
	for seed := 0; seed < 24; seed++ {
		rng := rand.New(rand.NewSource(int64(seed + 1)))
		pkgs := closureGenTree(rng, seed)
		dir := t.TempDir()
		var dump strings.Builder
		for _, p := range pkgs {
			src := closureGenSource(p)
			fmt.Fprintf(&dump, "--- %s/%s\n%s", p.dir, p.file, src)
			full := filepath.Join(dir, p.dir, p.file)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		fail := func(format string, args ...any) {
			t.Fatalf("seed %d: %s\nsources:\n%s\nreplay: go test -count=1 -run '^TestClosureReachMatchesGraphOracle$' ./scripts/nb2closure (every seed is drawn from its number)", seed, fmt.Sprintf(format, args...), dump.String())
		}
		want := closureOracle(pkgs, "compiler/app")
		c, err := Of(dir, "compiler/app")
		if err != nil {
			fail("Of: %v", err)
		}
		var gotPaths []string
		for _, p := range c.Pkgs {
			gotPaths = append(gotPaths, p.Path)
		}
		if !slices.Equal(gotPaths, want.order) {
			fail("packages:\ngot  %v\nwant %v", gotPaths, want.order)
		}
		for _, p := range c.Pkgs {
			if !slices.Equal(p.FuncNames, want.funcs[p.Path]) {
				fail("package %s funcs:\ngot  %v\nwant %v", p.Path, p.FuncNames, want.funcs[p.Path])
			}
		}
		for _, kind := range []string{"", "compiler", "std", "module"} {
			if got := c.GoImports(kind); !slices.Equal(got, want.goImports(kind)) {
				fail("GoImports(%q):\ngot  %v\nwant %v", kind, got, want.goImports(kind))
			}
		}
		for _, kind := range []string{"compiler", "std", "module"} {
			if got := c.OfKind(kind); !slices.Equal(got, want.ofKind(kind)) {
				fail("OfKind(%q):\ngot  %v\nwant %v", kind, got, want.ofKind(kind))
			}
		}
	}
}
