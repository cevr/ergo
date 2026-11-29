package lint_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lint"
	"ergo.local/prototype/internal/sketchfront"
)

// reachRows are reach.json's rows: the rules whose reach is not the claim.
func reachRows(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("reach.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Rule, Reach, Why string }
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Rule] = r.Reach
	}
	return out
}

// TestPackageReachReadsItsPackage is the construction a package row of
// reach.json rests on: a rule narrowed from the program to its package
// reads, through its pass, only the pass's package, its facts and its
// file, never the run (Pass.run: the program, its shared facts, the
// change, the rule's memo). The check walks every function and variable
// of the package the rule's Check names, by name (a method by its name,
// whatever its receiver, so it over-reaches and never under-reaches),
// and the rule is narrow when none of them selects run or shared; the
// pass's own file index (Pass.fileIndex, a cache of the pass's file) is
// the one way in it does not walk. The package's facts are its own
// checked package, whose types read its imports, so the key of such a
// rule's piece is the package and every package it imports. The rows are
// exactly the program rules that are narrow: a narrow rule left out is
// listed too. Mutant lint-reach-unproven-package-row.
func TestPackageReachReadsItsPackage(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	decls := map[string][]ast.Node{}
	checks := map[string]ast.Expr{}
	for _, f := range pkgs["lint"].Files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				decls[d.Name.Name] = append(decls[d.Name.Name], d)
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if v, ok := s.(*ast.ValueSpec); ok {
						for _, n := range v.Names {
							decls[n.Name] = append(decls[n.Name], v)
						}
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			var name string
			var check ast.Expr
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				switch k, _ := kv.Key.(*ast.Ident); {
				case k == nil:
				case k.Name == "Name":
					if b, ok := kv.Value.(*ast.BasicLit); ok {
						name = strings.Trim(b.Value, `"`)
					}
				case k.Name == "Check":
					check = kv.Value
				}
			}
			if name != "" && check != nil {
				checks[name] = check
			}
			return true
		})
	}
	narrow := func(root ast.Node) (bool, string) {
		seen := map[ast.Node]bool{}
		work := []ast.Node{root}
		why := ""
		for len(work) > 0 && why == "" {
			n := work[0]
			work = work[1:]
			if seen[n] {
				continue
			}
			seen[n] = true
			ast.Inspect(n, func(x ast.Node) bool {
				var name string
				switch x := x.(type) {
				case *ast.SelectorExpr:
					if x.Sel.Name == "run" || x.Sel.Name == "shared" {
						why = fmt.Sprintf("%s selects %s", fset.Position(x.Pos()), x.Sel.Name)
						return false
					}
					name = x.Sel.Name
				case *ast.Ident:
					name = x.Name
				}
				if name != "" && name != "fileIndex" {
					work = append(work, decls[name]...)
				}
				return why == ""
			})
		}
		return why == "", why
	}
	rows := reachRows(t)
	var listed, narrowRules []string
	for _, rule := range lint.Builtin().Rules() {
		check, ok := checks[rule.Name]
		if !ok {
			t.Errorf("rule %s: no Check found in its declaration", rule.Name)
			continue
		}
		claim, ok := lint.ClaimedReach(rule.Name)
		if !ok {
			claim = lint.ProgramReach
		}
		ok, why := narrow(check)
		if rows[rule.Name] == "package" {
			listed = append(listed, rule.Name)
			if !ok {
				t.Errorf("rule %s is a package row of reach.json, but it reads the run: %s", rule.Name, why)
			}
			if claim != lint.ProgramReach {
				t.Errorf("rule %s is a package row of reach.json, but its claim is %s, not program", rule.Name, claim)
			}
		}
		if ok && claim == lint.ProgramReach {
			if _, row := rows[rule.Name]; !row {
				t.Errorf("rule %s reads only its package: add it to reach.json as a package row", rule.Name)
			}
			narrowRules = append(narrowRules, rule.Name)
		}
	}
	t.Logf("package rows: %v; narrow program rules: %v", listed, narrowRules)
}

// reachModules are the examples the reach law edits: modules of a few
// packages, at least one of which imports another.
var reachModules = []string{"bookmarks", "chat", "counter-list", "cron", "downloads", "lru", "metrics", "pairing", "router", "search", "snake", "stack-builder", "timetable", "triage"}

// TestDeclaredReachHolds is the law each rule's reach (lint.ReachOf: its
// Ergo declaration, or its reach.json row) makes of the Go rule itself,
// over a seeded draw of example modules and every registered rule, all on:
// a file rule's findings in a file do not change when another file of the
// program is added, edited or removed; a package rule's findings in a
// package do not change when a file outside it and its imports changes;
// no rule's findings change when a package outside the program changes;
// and a file or package rule's findings in an imported package are the
// ones it has when that package is linted alone (its proof is shared by
// every program that loads it). A rule that fails is named with the law;
// widen it in reach.json. Mutant lint-reach-claims-file.
func TestDeclaredReachHolds(t *testing.T) {
	reachConf = allRules(t)
	reach := map[string]lint.Reach{}
	for _, r := range lint.Builtin().Rules() {
		reach[r.Name] = lint.ReachOf(r.Name)
	}
	fails := map[string]map[string]string{}
	cases := map[string]int{}
	fail := func(rule, law, detail string) {
		if fails[rule] == nil {
			fails[rule] = map[string]string{}
		}
		if _, had := fails[rule][law]; !had {
			fails[rule][law] = detail
		}
	}
	for _, seed := range propertySeeds(3) {
		r := rand.New(rand.NewPCG(seed, 0x4eac))
		for _, mod := range []string{"planted", reachModules[r.IntN(len(reachModules))]} {
			root := plantedModule(t)
			if mod != "planted" {
				root = copyModule(t, filepath.Join("..", "..", "..", "examples", mod))
			}
			pkgs, err := sketchfront.DiscoverPackages(root)
			if err != nil {
				t.Fatal(err)
			}
			r.Shuffle(len(pkgs), func(i, j int) { pkgs[i], pkgs[j] = pkgs[j], pkgs[i] })
			for _, p := range pkgs {
				base, ok := loadReach(p.Dir)
				if !ok {
					continue
				}
				label := fmt.Sprintf("seed %d, %s/%s", seed, mod, rel(root, p.Dir))
				own := base.filesOf(base.root())
				others := base.outside(base.root())
				// An added file of the root package.
				added := filepath.Join(p.Dir, "zz_reach.ergo")
				edited := func(path, text string, check func(after reachRun)) {
					old, readErr := os.ReadFile(path)
					write(t, path, text)
					if after, ok := loadReach(p.Dir); ok {
						check(after)
					}
					if readErr == nil {
						write(t, path, string(old))
					} else if err := os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
				addedRel := rel(root, added)
				edited(added, reachFunc(r, 1), func(after reachRun) {
					cases["add a file"]++
					compareReach(base, after, reach, lint.FileReach, func(f string) bool { return f != addedRel }, label+", add a file", fail)
					compareReach(base, after, reach, lint.PackageReach, func(f string) bool { return others[f] }, label+", add a file", fail)
				})
				// An added file that copies a function of the package under a
				// new name: what compares declarations across files sees it.
				if name, text, ok := copiedFunc(r, root, own); ok {
					copied := filepath.Join(p.Dir, "zz_copy.ergo")
					copiedRel := rel(root, copied)
					edited(copied, text, func(after reachRun) {
						cases["add a copy of a function"]++
						label := label + ", copy " + name
						compareReach(base, after, reach, lint.FileReach, func(f string) bool { return f != copiedRel }, label, fail)
						compareReach(base, after, reach, lint.PackageReach, func(f string) bool { return others[f] }, label, fail)
					})
				}
				if len(own) > 1 {
					f := own[r.IntN(len(own))]
					edited(filepath.Join(root, f), readFile(t, filepath.Join(root, f))+reachFunc(r, 2), func(after reachRun) {
						cases["edit a file of the package"]++
						compareReach(base, after, reach, lint.FileReach, func(g string) bool { return g != f }, label+", edit "+f, fail)
						compareReach(base, after, reach, lint.PackageReach, func(g string) bool { return others[g] }, label+", edit "+f, fail)
					})
					// A removed file: the first, in a seeded order, whose package
					// still checks without it (a file of tests, often).
					for _, k := range r.Perm(len(own)) {
						g := own[k]
						old := readFile(t, filepath.Join(root, g))
						if err := os.Remove(filepath.Join(root, g)); err != nil {
							t.Fatal(err)
						}
						after, ok := loadReach(p.Dir)
						if ok {
							cases["remove a file"]++
							compareReach(base, after, reach, lint.FileReach, func(h string) bool { return h != g }, label+", remove "+g, fail)
							compareReach(base, after, reach, lint.PackageReach, func(h string) bool { return others[h] }, label+", remove "+g, fail)
						}
						write(t, filepath.Join(root, g), old)
						if ok {
							break
						}
					}
				}
				for _, u := range base.imported() {
					files := base.filesOf(u)
					if len(files) == 0 {
						continue
					}
					f := files[r.IntN(len(files))]
					out := base.outside(u)
					edited(filepath.Join(root, f), readFile(t, filepath.Join(root, f))+reachFunc(r, 3), func(after reachRun) {
						cases["edit an import"]++
						compareReach(base, after, reach, lint.FileReach, func(g string) bool { return g != f }, label+", edit import "+f, fail)
						compareReach(base, after, reach, lint.PackageReach, func(g string) bool { return out[g] }, label+", edit import "+f, fail)
					})
					if alone, ok := loadReach(filepath.Join(root, filepath.Dir(f))); ok {
						cases["lint an import alone"]++
						mine := map[string]bool{}
						for _, g := range alone.allFiles() {
							mine[g] = true
						}
						for _, rr := range []lint.Reach{lint.FileReach, lint.PackageReach} {
							compareReach(base, alone, reach, rr, func(g string) bool { return mine[g] }, label+", lint "+rel(root, filepath.Join(root, filepath.Dir(f)))+" alone", fail)
						}
					}
					break
				}
				for _, q := range pkgs {
					if base.loads(q.Dir, root) {
						continue
					}
					names, _ := filepath.Glob(filepath.Join(q.Dir, "*.ergo"))
					if len(names) == 0 {
						continue
					}
					f := names[r.IntN(len(names))]
					edited(f, readFile(t, f)+reachFunc(r, 4), func(after reachRun) {
						cases["edit outside the program"]++
						for _, rr := range []lint.Reach{lint.FileReach, lint.PackageReach, lint.ProgramReach} {
							compareReach(base, after, reach, rr, func(string) bool { return true }, label+", edit "+rel(root, f)+" outside", fail)
						}
					})
					break
				}
				if mod != "planted" {
					break
				}
			}
		}
	}
	t.Logf("cases: %v; findings compared by reach: %v", cases, reachCompared)
	for _, c := range []string{"add a file", "add a copy of a function", "edit a file of the package", "remove a file", "edit an import", "lint an import alone", "edit outside the program"} {
		if cases[c] == 0 && *seedFlag == 0 {
			t.Errorf("no case of %q ran", c)
		}
	}
	var names []string
	for n := range fails {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for law, detail := range fails[n] {
			t.Errorf("rule %s (reach %s) fails %s: widen it in reach.json\n%s", n, reach[n], law, detail)
		}
	}
}

// reachRun is one load and lint of a package folder.
type reachRun struct {
	in  lint.Input
	res lint.Result
}

func loadReach(dir string) (reachRun, bool) {
	a, err := sketchfront.CheckDir(dir)
	if err != nil {
		return reachRun{}, false
	}
	in := lint.InputOf(a)
	if !in.Checked {
		return reachRun{}, false
	}
	return reachRun{in: in, res: reachConf.Run(in)}, true
}

var reachConf *lint.Configuration

func (r reachRun) root() int { return len(r.in.Units) - 1 }

func (r reachRun) filesOf(u int) []string {
	var out []string
	for _, f := range r.in.Units[u].Files {
		out = append(out, f.Rel)
	}
	return out
}

func (r reachRun) allFiles() []string {
	var out []string
	for u := range r.in.Units {
		if !r.in.Units[u].Dependency {
			out = append(out, r.filesOf(u)...)
		}
	}
	return out
}

// imported are the linted units other than the root.
func (r reachRun) imported() []int {
	var out []int
	for u := range r.in.Units[:r.root()] {
		if !r.in.Units[u].Dependency && r.in.Units[u].Package != nil {
			out = append(out, u)
		}
	}
	return out
}

// outside are the files of the units whose imports, transitively, do not
// reach unit u.
func (r reachRun) outside(u int) map[string]bool {
	byPath := map[string]int{}
	for i, unit := range r.in.Units {
		if unit.Package != nil {
			byPath[unit.Package.Path] = i
		}
	}
	reaches := func(from int) bool {
		seen := map[int]bool{from: true}
		work := []int{from}
		for len(work) > 0 {
			i := work[0]
			work = work[1:]
			if i == u {
				return true
			}
			unit := r.in.Units[i]
			for _, f := range unit.Files {
				if f.Syntax == nil || unit.Package == nil {
					continue
				}
				for _, imp := range unit.Package.ImportsOf(f.Syntax) {
					if imp.Pkg == nil {
						continue
					}
					if j, ok := byPath[imp.Pkg.Path]; ok && !seen[j] {
						seen[j] = true
						work = append(work, j)
					}
				}
			}
		}
		return false
	}
	out := map[string]bool{}
	for i := range r.in.Units {
		if !reaches(i) {
			for _, f := range r.filesOf(i) {
				out[f] = true
			}
		}
	}
	return out
}

// loads reports whether the run loads the package folder dir of root.
func (r reachRun) loads(dir, root string) bool {
	d := rel(root, dir)
	for _, f := range r.allFiles() {
		if filepath.Dir(f) == d || (d == "." && !strings.Contains(f, "/")) {
			return true
		}
	}
	return false
}

// reachCompared counts the findings the law compared, by reach.
var reachCompared = map[lint.Reach]int{}

// compareReach checks that the findings of every rule of reach want in
// the files keep holds are the same in both runs.
func compareReach(before, after reachRun, reach map[string]lint.Reach, want lint.Reach, keep func(file string) bool, label string, fail func(rule, law, detail string)) {
	sets := func(res lint.Result) map[string][]string {
		out := map[string][]string{}
		for _, f := range res.Findings {
			if f.Rule == "" || reach[f.Rule] != want || !keep(f.File) {
				continue
			}
			reachCompared[want]++
			out[f.Rule] = append(out[f.Rule], fmt.Sprintf("%s:%d:%d+%d %s", f.File, f.Line, f.Column, f.Length, f.Message))
		}
		for _, v := range out {
			slices.Sort(v)
		}
		return out
	}
	both := map[string]int{}
	for _, f := range before.allFiles() {
		both[f]++
	}
	for _, f := range after.allFiles() {
		both[f]++
	}
	inner := keep
	keep = func(f string) bool { return both[f] == 2 && inner(f) }
	b, a := sets(before.res), sets(after.res)
	for rule := range reach {
		if reach[rule] == want && !slices.Equal(b[rule], a[rule]) {
			fail(rule, want.String()+" reach", fmt.Sprintf("%s:\nbefore %q\nafter  %q\nreplay: go test ./internal/sketch/lint -run TestDeclaredReachHolds -lint.seed=N", label, b[rule], a[rule]))
		}
	}
}

// reachFunc is a generated function the edits add: branches and a
// comment, so complexity, comment and declaration rules all read it.
func reachFunc(r *rand.Rand, k int) string {
	n := r.IntN(1000)
	return fmt.Sprintf("\n// reachProbe%d_%d picks a branch.\nfunc reachProbe%d_%d(n int) int {\n\tif n > %d {\n\t\tn\n\t} else {\n\t\t0\n\t}\n}\n", k, n, k, n, n%7)
}

var funcHead = regexp.MustCompile(`(?m)^func ([A-Za-z][A-Za-z0-9_]*)[\[(]`)

// copiedFunc is a top-level function of one of files (module-relative)
// copied under a new name, with its file's imports: the text of a new
// file of the same package.
func copiedFunc(r *rand.Rand, root string, files []string) (name, text string, ok bool) {
	for _, i := range r.Perm(len(files)) {
		if strings.HasSuffix(files[i], "_test.ergo") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, files[i]))
		if err != nil {
			continue
		}
		src := string(data)
		heads := funcHead.FindAllStringSubmatchIndex(src, -1)
		if len(heads) == 0 {
			continue
		}
		h := heads[r.IntN(len(heads))]
		line := strings.Index(src[h[0]:], "\n")
		end := strings.Index(src[h[0]:], "\n}\n") + 3
		if line > 0 && strings.HasSuffix(src[h[0]:h[0]+line], "}") {
			end = line + 1
		}
		if end < 3 {
			continue
		}
		name = src[h[2]:h[3]]
		body := "func " + name + "Copy" + src[h[3]:h[0]+end]
		var imports strings.Builder
		for _, line := range strings.Split(src, "\n") {
			path, ok := strings.CutPrefix(line, "import ")
			if ok && strings.Contains(body, path[strings.LastIndex(path, "/")+1:]+".") {
				imports.WriteString(line + "\n")
			}
		}
		return name, imports.String() + "\n" + body, true
	}
	return "", "", false
}

// plantedModule is a module whose findings read across files: a helper
// only another file of its package uses, two records of one shape in two
// files and two functions of one parameter run, in package a, which app
// imports; other is outside both.
func plantedModule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"ergo.mod":         "module planted\n",
		"a/a.ergo":         "// Package a holds points.\n\n// Point is a place.\ntype Point { X int, Y int }\n\nfunc helper(n int) int {\n\tn + 1\n}\n\n// Shift moves a point.\nfunc Shift(p Point, dx int, dy int) Point {\n\tPoint{X: p.X + dx, Y: p.Y + dy}\n}\n",
		"a/b.ergo":         "// Spot is a place too.\ntype Spot { X int, Y int }\n\n// Use is helper.\nfunc Use(n int) int {\n\thelper(n)\n}\n\n// Move moves a spot.\nfunc Move(s Spot, dx int, dy int) Spot {\n\tSpot{X: s.X + dx, Y: s.Y + dy}\n}\n",
		"app/app.ergo":     "import planted/a\n\n// Run shifts.\nfunc Run() int {\n\tlet p = a.Shift(a.Point{X: 1, Y: 2}, 1, 1)\n\tp.X + a.Use(1)\n}\n",
		"other/other.ergo": "// Package other is a base.\n\n// Base is zero.\nfunc Base() int {\n\t0\n}\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, path, text)
	}
	return root
}

func copyModule(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(from, path)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, r), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, r), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return to
}

func rel(root, path string) string {
	r, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(r)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
