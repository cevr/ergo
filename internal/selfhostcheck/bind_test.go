package selfhostcheck

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"ergo.local/prototype/internal/proclimit"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
	"ergo.local/prototype/internal/testwait"
)

// TestCompilerBindLawsRun runs the laws of compiler/check/bind (capstone
// S3b) through `ergo test`: the parent column inverts the children, a use
// names a row of its own text, the prints ignore layout and the interface
// print cuts the bodies an importer cannot see. Mutants of
// compiler/check/bind/testdata/mutants.json it alone catches:
// release-keeps-shadow, resolve-*, parent-*, rowof-first-file, print-*,
// ifp-* and pattern-let-unprinted.
//
// It builds Go because `ergo test` lowers the laws into a test program and
// runs it: the check-time evaluator runs an operation type's laws, not a
// package's top-level laws, so no in-process check runs these.
func TestCompilerBindLawsRun(t *testing.T) {
	needsBuild(t)
	runCompilerLaws(t, "./check/bind")
}

// TestCompilerBindAgreesWithChecker is C0/plan.md §7.2's BindAgreesWithGo:
// over every package folder of examples/ and std that the Go checker
// checks alone, compiler/check/bind's declarations, uses and local
// declarations (cmd/binddump) are the Go checker's Info.Defs and
// Info.Uses, each identifier by its file and offset. A folder the Go
// checker refuses alone (an import it cannot resolve from the folder) is
// skipped; the test fails when it skips every folder. It kills the bind
// mutants the laws do not: the scope rules each name a rule the Go checker
// holds (with heads, operation laws, case alternatives, prelude types,
// predeclared formers, derive clauses, parameters).
//
// Each folder is a subtest named by its path under its root, the root a
// subtest of its own (cases, examples, std; corpusGroup), so a gate runs
// the corpus in parts by folder name, one process each: for example
// -run '^TestCompilerBindAgreesWithChecker$/^examples$/^[a-f]' (S3d8). A
// root whose run checks no folder fails. A hand-back runs std/core and
// examples/particles: -run
// '^TestCompilerBindAgreesWithChecker$/^(std|examples)$/^(core|particles)'.
//
// It builds Go because binddump is the Ergo program under test: bind is
// Ergo source, and only its lowered, built form runs over a corpus.
func TestCompilerBindAgreesWithChecker(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	ergo := ergoCLI(t, ctx)
	dump := filepath.Join(t.TempDir(), "binddump")
	if out, err := runCompiler(t, ctx, ergo, "build", "-o", dump, "./cmd/binddump"); err != nil {
		t.Fatalf("ergo build ./cmd/binddump: %v\n%s", err, out)
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	groups := map[string][]string{}
	for _, dir := range corpusDirs(t) {
		g, _ := corpusGroup(dir)
		groups[g] = append(groups[g], dir)
	}
	for _, g := range []string{"cases", "examples", "std"} {
		t.Run(g, func(t *testing.T) {
			checked, ran := 0, 0
			for _, dir := range groups[g] {
				_, name := corpusGroup(dir)
				t.Run(name, func(t *testing.T) {
					// The folders share the run's deadline: one the
					// deadline cut is named, never passed over silently.
					if ctx.Err() != nil {
						t.Fatalf("%s/%s did not run: the run's deadline passed; run the root in parts (-run '^TestCompilerBindAgreesWithChecker$/^%s$/^[a-f]')", g, name, g)
					}
					ran++
					if bindAgrees(t, ctx, dump, limit, dir) {
						checked++
					}
				})
			}
			if ran > 0 && checked == 0 {
				t.Fatalf("the Go checker checked no %s folder alone", g)
			}
		})
	}
}

// corpusGroup is the root a corpus folder belongs to (cases: the
// testdata/bind cases; examples; std) and its subtest's name: its path
// under the root, with dots for slashes ("." for the root itself).
func corpusGroup(dir string) (string, string) {
	r := rel(dir)
	for _, root := range []struct{ group, path string }{{"cases", "internal/selfhostcheck/testdata/bind"}, {"examples", "examples"}, {"std", "internal/sketch/std"}} {
		if r == root.path {
			return root.group, "."
		}
		if rest, ok := strings.CutPrefix(r, root.path+"/"); ok {
			return root.group, strings.ReplaceAll(rest, "/", ".")
		}
	}
	return "other", strings.ReplaceAll(r, "/", ".")
}

// bindAgrees checks one corpus folder: false when the Go checker refuses
// it alone (it is skipped).
func bindAgrees(t *testing.T, ctx context.Context, dump string, limit uint64, dir string) bool {
	got, ok := goBind(t, dir)
	if !ok {
		return false
	}
	{
		files := ergoFiles(t, dir)
		for _, mode := range []string{"collect", "uses", "locals"} {
			args := append([]string{"-std", filepath.Join(repoRoot(), "internal", "sketch", "std")}, files...)
			if mode != "collect" {
				args = append([]string{"-std", filepath.Join(repoRoot(), "internal", "sketch", "std"), "-" + mode}, files...)
			}
			cmd := exec.CommandContext(ctx, dump, args...)
			cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			var out, errOut strings.Builder
			cmd.Stdout, cmd.Stderr = &out, &errOut
			if err := proclimit.Run(cmd, limit); err != nil {
				t.Fatalf("binddump -%s %s: %v\n%s", mode, dir, err, errOut.String())
			}
			want, wn := outsideUnread(t, dir, writtenOnly(t, dir, got[mode]))
			have, hn := outsideUnread(t, dir, writtenOnly(t, dir, lines(out.String())))
			if mode == "uses" {
				kept := heldOnly(got["held"], got["rewritten"], have)
				if n := len(have) - len(kept); n > 0 {
					t.Logf("%s, uses: %d bind lines left out, where the Go checker rewrote the source or left it unread", rel(dir), n)
				}
				have = kept
			}
			if wn+hn > 0 {
				t.Logf("%s, %s: %d Go and %d bind lines left out, inside ergo:builtin and ergo:alias functions", rel(dir), mode, wn, hn)
			}
			if d := setDiff(want, have); d != "" {
				t.Errorf("%s, %s: bind and the Go checker differ (go -, bind +):\n%s", rel(dir), mode, d)
			}
		}
	}
	return true
}

// corpusDirs is every folder of examples/ and std that holds .ergo files,
// testdata left out, and testdata/bind: the package-level cases the corpus
// does not reach (a member group of one name, a type that takes a
// function's name, package pattern lets).
func corpusDirs(t *testing.T) []string {
	dirs := []string{filepath.Join(repoRoot(), "internal", "selfhostcheck", "testdata", "bind")}
	seen := map[string]bool{dirs[0]: true}
	for _, root := range []string{"examples", "internal/sketch/std"} {
		err := filepath.WalkDir(filepath.Join(repoRoot(), root), func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			if !d.IsDir() && strings.HasSuffix(p, ".ergo") {
				if dir := filepath.Dir(p); !seen[dir] {
					seen[dir] = true
					dirs = append(dirs, dir)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return dirs
}

func ergoFiles(t *testing.T, dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".ergo") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files
}

func rel(dir string) string {
	r, err := filepath.Rel(repoRoot(), dir)
	if err != nil {
		return dir
	}
	return r
}

// goBind is the Go checker's answer for dir in binddump's three forms, or
// false when the folder does not check alone:
//   - collect: "FILE OFF KIND NAME" for each package-level Def (func, type,
//     var, context; an import is no Def);
//   - uses: "FILE OFF -> FILE OFF" or "FILE OFF -> outside NAME" for each
//     use that is no selector's name and names no field;
//   - locals: collect's lines and "FILE OFF local NAME" / "FILE OFF law
//     NAME" for the body's Defs, fields left out.
//
// Identifiers inside a declaration a refinement derives reuse the source's
// positions, so only written declarations count.
func goBind(t *testing.T, dir string) (map[string][]string, bool) {
	a, err := sketchfront.CheckDir(dir)
	if err != nil {
		t.Fatalf("load %s: %v", dir, err)
	}
	root := a.Root()
	if root.Package == nil {
		return nil, false
	}
	info := root.Package.Info
	fileOf := map[*syntax.Ident]string{}
	written := map[*syntax.Ident]string{}
	sel := map[*syntax.Ident]syntax.Expr{}
	unspelled := map[*syntax.Ident]bool{}
	for _, f := range root.Files {
		if f.Syntax == nil {
			continue
		}
		name := filepath.Base(f.Rel)
		src, _ := os.ReadFile(filepath.Join(dir, name))
		syntax.Inspect(f.Syntax, func(n syntax.Node) bool {
			if n == nil {
				return true
			}
			// A refinement's derived declarations (parseLevel at the
			// type's name), which the parser reads from the source's
			// `where`, are bind's too; those the checker derives (a
			// Hashing provider's NormalForm beside its Hash) are not.
			if d, ok := n.(syntax.Decl); ok && syntax.IsDerived(d) {
				fromWhere := true
				if fd, ok := d.(*syntax.FuncDecl); ok && fd.Derived != nil && fd.Derived.Where == nil {
					fromWhere = false
				}
				syntax.Inspect(d, func(m syntax.Node) bool {
					if x, ok := m.(*syntax.Ident); ok {
						fileOf[x] = name
						if !fromWhere {
							unspelled[x] = true
						}
					}
					if x, ok := m.(*syntax.SelectorExpr); ok {
						sel[x.Sel] = x.X
					}
					return true
				})
				return false
			}
			switch x := n.(type) {
			case *syntax.Ident:
				fileOf[x] = name
				if !spells(src, x) {
					unspelled[x] = true
				}
			case *syntax.SelectorExpr:
				sel[x.Sel] = x.X
			}
			return true
		})
		// A test's rewrite (assert, property harness) adds identifiers
		// at a source position whose text is another (ergo·failed,
		// gen.Draws at the test's name): only an identifier the source
		// spells where it stands is written.
		syntax.Inspect(f.Syntax, func(n syntax.Node) bool {
			if d, ok := n.(syntax.Decl); ok && syntax.IsDerived(d) {
				return false
			}
			if id, ok := n.(*syntax.Ident); ok && spells(src, id) {
				written[id] = name
			}
			return true
		})
	}
	var collect, locals []string
	for id, o := range info.Defs {
		if reExport(o, root.Package) {
			// A re-export binds the prelude's object, which bind
			// declares in no package of the corpus.
			continue
		}
		kind := ""
		switch v := o.(type) {
		case *check.Func:
			kind = "func"
		case *check.TypeName:
			kind = "type"
		case *check.Context:
			// Only the package's own contexts: a local `let w = context`
			// is a body's.
			if root.Package.Contexts[v.Name] == v {
				kind = "context"
			}
		case *check.Var:
			if unexported(v, "pkg").Bool() {
				kind = "var"
			}
		case *check.PkgName:
			continue
		}
		if kind != "" && !unspelled[id] {
			collect = append(collect, fmt.Sprintf("%s %d %s %s", fileOf[id], id.Pos(), kind, id.Name))
			continue
		}
		if o == nil || written[id] == "" {
			continue
		}
		switch o.(type) {
		case *check.Field:
			continue
		case *check.Law:
			kind = "law"
		default:
			kind = "local"
		}
		locals = append(locals, fmt.Sprintf("%s %d %s %s", fileOf[id], id.Pos(), kind, id.Name))
	}
	defOf := map[check.Object]*syntax.Ident{}
	for id, o := range info.Defs {
		if reExport(o, root.Package) {
			continue
		}
		if prev, ok := defOf[o]; !ok || id.Pos() < prev.Pos() {
			defOf[o] = id
		}
	}
	var uses []string
	for id, o := range info.Uses {
		// A local's declaring identifier is also recorded as its use.
		if written[id] == "" || info.Defs[id] == o {
			continue
		}
		if _, ok := sel[id]; ok {
			continue
		}
		if _, ok := o.(*check.Field); ok {
			continue
		}
		o = canonical(o)
		to := "outside " + id.Name
		if d, ok := defOf[o]; ok && fileOf[d] != "" {
			to = fmt.Sprintf("%s %d", fileOf[d], d.Pos())
		} else if tp, ok := o.(*check.TypeParam); ok && tp.Pos > 0 {
			// A variant's own type parameter has no Def; it is the
			// union's, declared in the use's file.
			to = fmt.Sprintf("%s %d", fileOf[id], tp.Pos)
		}
		uses = append(uses, fmt.Sprintf("%s %d -> %s", fileOf[id], id.Pos(), to))
	}
	// A selector's name is a use of another package's declaration when the
	// selector reads an Ergo import (S3c's XRef). The Go checker resolves
	// it (expr.go qualified) with no Info.Uses entry, so this reads the
	// import's scope as qualified does.
	for id, x := range sel {
		if written[id] == "" {
			continue
		}
		if line, ok := importedUse(info, x, id.Name); ok {
			uses = append(uses, fmt.Sprintf("%s %d -> %s", fileOf[id], id.Pos(), line))
		}
	}
	// held is where the checked tree holds the identifier the source spells:
	// a place with none is one the Go checker rewrote (a Map provider's
	// len(m) became m.Len(); mapprovider.go rewriteMapSites) or left unread.
	// The checker does not read an inline derive it expanded: the type is
	// the generated file's (decl.go, ReplacedDecls), so its clause holds
	// nothing the Go side can say (binddump reads it as the shell
	// contentmap.ExpandUnit leaves).
	unread := map[*syntax.Ident]bool{}
	for _, f := range root.Files {
		if f.Syntax == nil {
			continue
		}
		for _, d := range f.Syntax.Decls {
			if td, ok := d.(*syntax.TypeDecl); ok && td.Derive != nil && info.Defs[td.Name] == nil {
				syntax.Inspect(td, func(n syntax.Node) bool {
					if x, ok := n.(*syntax.Ident); ok {
						unread[x] = true
					}
					return true
				})
			}
		}
	}
	var held, rewritten []string
	for id, f := range fileOf {
		if f == "" {
			continue
		}
		at := fmt.Sprintf("%s %d", f, id.Pos())
		if unread[id] || unspelled[id] {
			rewritten = append(rewritten, at)
		} else {
			held = append(held, at)
		}
	}
	return map[string][]string{
		"held":      held,
		"rewritten": rewritten,
		"collect":   collect,
		"uses":      uses,
		"locals":    append(append([]string{}, collect...), locals...),
	}, true
}

// spells is whether the source src spells id's name where id stands: an
// identifier a rewrite adds (a test's assert or property harness, a
// provider's derived functions) stands at a position whose text is
// another, and bind reads the source.
func spells(src []byte, id *syntax.Ident) bool {
	at := int(id.Pos())
	return at >= 0 && at+len(id.Name) <= len(src) && string(src[at:at+len(id.Name)]) == id.Name
}

// importedUse is "import PATH NAME" when the selector's X names an Ergo
// import (no Go import) whose scope holds the exported name, as the
// checker's qualified resolves it; else false.
func importedUse(info *check.Info, x syntax.Expr, name string) (string, bool) {
	xi, ok := x.(*syntax.Ident)
	if !ok {
		return "", false
	}
	pn, ok := info.Uses[xi].(*check.PkgName)
	// go is the predeclared package of go.Is and go.As, no import.
	if !ok || pn.Pkg == nil || pn.Pkg.Host() || pn.Pkg.Path == "go" || pn.Pkg.Scope == nil || name == "" || name[0] < 'A' || name[0] > 'Z' {
		return "", false
	}
	o := unexported(pn.Pkg.Scope, "names").MapIndex(reflect.ValueOf(name))
	if !o.IsValid() || o.IsNil() || reExport(o.Interface().(check.Object), pn.Pkg) {
		return "", false
	}
	return fmt.Sprintf("import %s %s", pn.Pkg.Path, name), true
}

func reExport(o check.Object, pkg *check.Package) bool {
	// A type re-export (`// ergo:alias`) names the prelude's object, and
	// an XRef names only a declaration of the import (C0/plan.md §4): bind
	// declares it nowhere (collect.ergo), so a use in pkg is outside and an
	// importer's selector of it is no XRef. A function re-export has a
	// body, which bind declares as pkg's.
	tn, ok := o.(*check.TypeName)
	return ok && tn.Pkg != nil && tn.Pkg != pkg
}

// canonical is the object a use names as bind sees it: a capability-row
// binding names its type, and a type parameter's type name its parameter.
func canonical(o check.Object) check.Object {
	v := reflect.ValueOf(o)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return o
	}
	if v.Elem().Type().Name() == "capBinding" {
		return unexported(o, "tn").Interface().(check.Object)
	}
	if tn, ok := o.(*check.TypeName); ok {
		if tp, ok := tn.Type.(*check.TypeParam); ok {
			return tp
		}
	}
	return o
}

// unexported reads the unexported field name of the struct o points to:
// the checker's package-var bit and a capability binding's type name have
// no exported reader, and this test does not widen the checker's API.
func unexported(o any, name string) reflect.Value {
	f := reflect.ValueOf(o).Elem().FieldByName(name)
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
}

// lines is the non-empty lines of s.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// heldOnly is bind's use lines ls less those at a place the Go checker
// rewrote: its tree holds there no identifier the source spells (held)
// but one it rewrote or left unread (rewritten; "FILE OFF" each), which
// the source decides (a provider Map's len, an expanded inline derive).
// A place where the Go tree holds nothing at all is kept: a bind line
// there is a disagreement.
func heldOnly(held, rewritten, ls []string) []string {
	at, re := map[string]bool{}, map[string]bool{}
	for _, h := range held {
		at[h] = true
	}
	for _, r := range rewritten {
		re[r] = true
	}
	var out []string
	for _, l := range ls {
		if f := strings.Fields(l); len(f) >= 2 && !at[f[0]+" "+f[1]] && re[f[0]+" "+f[1]] {
			continue
		}
		out = append(out, l)
	}
	return out
}

// writtenOnly is ls as the package's written files see it: a line at a
// place in a file a derive generated (the Go checker names none, binddump
// its generated name) is left out, and a use of a declaration there reads
// "-> outside NAME", as the Go side writes a use whose declaration no
// written file holds. The generated files are the expander's, which
// TestDeriveExpandAgreesWithGo compares.
func writtenOnly(t *testing.T, dir string, ls []string) []string {
	t.Helper()
	src := map[string][]byte{}
	for _, f := range ergoFiles(t, dir) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src[filepath.Base(f)] = b
	}
	var out []string
	for _, l := range ls {
		file, rest, _ := strings.Cut(l, " ")
		b, ok := src[file]
		if !ok {
			continue
		}
		at, to, isUse := strings.Cut(rest, " -> ")
		if isUse {
			g := strings.Fields(to)
			if _, written := src[g[0]]; len(g) == 2 && g[0] != "outside" && !written {
				off, err := strconv.Atoi(at)
				if err != nil {
					t.Fatalf("use line %q", l)
				}
				end := off
				for end < len(b) && (b[end] == '_' || b[end] >= '0' && b[end] <= '9' || b[end] >= 'a' && b[end] <= 'z' || b[end] >= 'A' && b[end] <= 'Z') {
					end++
				}
				l = file + " " + at + " -> outside " + string(b[off:end])
			}
		}
		out = append(out, l)
	}
	return out
}

// outsideUnread is ls less the lines at a place inside a function the Go
// checker does not read as the package's: a `// ergo:builtin` function,
// whose object is a builtin, and a `// ergo:alias` re-export, whose object
// is the prelude's (check/builtin.go). Bind reads both as written
// functions; the fields a line starts with ("FILE OFF") place it. Bind's
// reading is the fuller one: the exclusion goes when the Go checker goes
// (NB-7). It returns the lines kept and how many it left out.
func outsideUnread(t *testing.T, dir string, ls []string) ([]string, int) {
	t.Helper()
	spans := map[string][][2]int{}
	for _, f := range ergoFiles(t, dir) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := syntax.Parse(string(src))
		if err != nil || file == nil {
			continue
		}
		for _, d := range file.Decls {
			fd, ok := d.(*syntax.FuncDecl)
			if !ok || fd.Doc == nil {
				continue
			}
			for _, cm := range fd.Doc.List {
				text := strings.TrimSpace(cm.Text)
				if strings.HasPrefix(text, "// ergo:builtin ") || strings.HasPrefix(text, "// ergo:alias ") {
					spans[filepath.Base(f)] = append(spans[filepath.Base(f)], [2]int{int(fd.Pos()), int(fd.End())})
					break
				}
			}
		}
	}
	var out []string
	for _, l := range ls {
		g := strings.Fields(l)
		inside := false
		if len(g) >= 2 {
			if off, err := strconv.Atoi(g[1]); err == nil {
				for _, s := range spans[g[0]] {
					inside = inside || off >= s[0] && off < s[1]
				}
			}
		}
		if !inside {
			out = append(out, l)
		}
	}
	return out, len(ls) - len(out)
}

// setDiff is the lines of want not in got ("- ") and of got not in want
// ("+ "), as sets, sorted; "" when they are one set.
func setDiff(want, got []string) string {
	w, g := map[string]bool{}, map[string]bool{}
	for _, l := range want {
		w[l] = true
	}
	for _, l := range got {
		g[l] = true
	}
	var out []string
	for l := range w {
		if !g[l] {
			out = append(out, "- "+l)
		}
	}
	for l := range g {
		if !w[l] {
			out = append(out, "+ "+l)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
