package v1

import (
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	runtimefiles "ergo.local/prototype/runtime"
)

// TestTaskStartersAreListed: taskStarters is the set of exported functions
// and methods of runtime/rt (named "rt.F"), runtime/v1 and its leaves
// whose code may start a goroutine:
// a go statement of their own, or a call that reaches one, through
// runtime/rt (rt.Go, the task spawn) or another body. The checker reads it
// (StartsTasks; check.StartsTasks), and a program none of whose packages binds such a
// body runs on one task, so the lowering may update a sync.Ref there with
// no lock (FORK-REFFUSE). A missing name would let a program that starts a
// task update a Ref unlocked from two goroutines.
//
// The call graph is typed (go/types), as exportedReaching's: an edge is a
// use of a function or a concrete method, called or passed as a value; a
// use of an interface's method is an edge to every method of the package
// with that name. A go statement anywhere in a function, in a literal of
// it too, makes the function a starter, whether or not the goroutine runs
// program code, so the list errs toward a longer one, never a shorter one.
// The host's default build is scanned (the explored build is the
// explorer's own binary).
// Mutant: ref-starter-missing (TasksGo is left out of the list).
func TestTaskStartersAreListed(t *testing.T) {
	rtStarts := goStarters(t, "rt", rtPath, nil)
	if !rtStarts["Go"] {
		t.Fatalf("the scan does not see rt.Go start a task: %v", rtStarts)
	}
	starts := goStarters(t, "v1", Path, func(f *types.Func) bool {
		return f.Pkg() != nil && f.Pkg().Path() == rtPath && rtStarts[funcKey(f)]
	})
	for _, q := range quietGoroutines["v1"] {
		if starts[q] {
			t.Errorf("the quiet goroutine %s reaches a task start", q)
		}
	}
	var want []string
	for name := range starts {
		want = append(want, name)
	}
	for name := range rtStarts {
		want = append(want, "rt."+name)
	}
	for _, leaf := range Leaves {
		for name := range goStarters(t, "v1/"+leaf, Path+"/"+leaf, func(f *types.Func) bool {
			if f.Pkg() == nil {
				return false
			}
			switch f.Pkg().Path() {
			case rtPath:
				return rtStarts[funcKey(f)]
			case Path:
				return starts[funcKey(f)]
			}
			return false
		}) {
			want = append(want, name)
		}
	}
	slices.Sort(want)
	var exported []string
	for _, name := range want {
		if exportedName(name) {
			exported = append(exported, name)
		}
	}
	var listed []string
	for name := range taskStarters {
		listed = append(listed, name)
	}
	slices.Sort(listed)
	if !slices.Equal(exported, listed) {
		t.Errorf("the exported bodies that may start a goroutine are\n%q\ntaskStarters lists\n%q", exported, listed)
	}
	for _, c := range []struct {
		path, name    string
		starts, known bool
	}{
		{Path, "TasksGo", true, true},
		{rtPath, "Go", true, true},
		{Path, "RefUpdateOwned", false, true},
		{Path, "Ref.Get", false, true},
		{rtPath, "Sleep", false, true},
		{"example.com/m", "Go", true, false},
		{"math/bits", "Mul64", false, true},
	} {
		if starts, known := StartsTasks(c.path, c.name); starts != c.starts || known != c.known {
			t.Errorf("StartsTasks(%q, %q) = %v, %v; want %v, %v", c.path, c.name, starts, known, c.starts, c.known)
		}
	}
}

// exportedName reports a "F" or "T.M" name whose every part is exported.
func exportedName(name string) bool {
	for _, part := range strings.Split(strings.TrimPrefix(name, "rt."), ".") {
		if !token.IsExported(part) {
			return false
		}
	}
	return true
}

// funcKey is f's name as BodyOf names it: "F", or "T.M" for a method of T.
func funcKey(f *types.Func) string {
	recv := f.Signature().Recv()
	if recv == nil {
		return f.Name()
	}
	t := recv.Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj().Name() + "." + f.Name()
	}
	return f.Name()
}

// quietGoroutines are, by runtime package directory, the functions whose
// goroutine the review found runs no program code and touches no program
// value: a go statement that runs one of them directly starts no task.
//   - lineReader.read: one Read of the host's stdin into the reader's
//     buffer, under its lock; the task that asked waits for it (io's
//     Lines, Read and ReadAll, term's ReadKey).
var quietGoroutines = map[string][]string{
	"v1": {"lineReader.read"},
}

// quietGoroutine reports a go statement whose call runs a function of
// quietGoroutines directly.
func quietGoroutine(dir string, g *ast.GoStmt, info *types.Info) bool {
	var id *ast.Ident
	switch fun := g.Call.Fun.(type) {
	case *ast.Ident:
		id = fun
	case *ast.SelectorExpr:
		id = fun.Sel
	default:
		return false
	}
	f, ok := info.Uses[id].(*types.Func)
	return ok && slices.Contains(quietGoroutines[dir], funcKey(f.Origin()))
}

// goStarters returns, by funcKey, the functions and methods of the runtime
// package in dir (import path pkgPath) that may start a goroutine: a go
// statement in their body, or a call of one that does, or of a function
// of another package that extern reports.
func goStarters(t *testing.T, dir, pkgPath string, extern func(*types.Func) bool) map[string]bool {
	t.Helper()
	src := runtimefiles.Package(dir)
	ctxt := build.Default
	ctxt.JoinPath = path.Join
	ctxt.OpenFile = func(p string) (io.ReadCloser, error) { return src.Open(p) }
	names, err := fs.Glob(src, "*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, name := range names {
		if ok, err := ctxt.MatchFile(".", name); err != nil || !ok {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		data, err := fs.ReadFile(src, name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, data, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	if _, err := conf.Check(pkgPath, fset, files, info); err != nil {
		t.Fatal(err)
	}
	methods := map[string][]*types.Func{}
	var decls []*ast.FuncDecl
	for _, f := range files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Body != nil {
				decls = append(decls, fn)
				if fn.Recv != nil {
					obj := info.Defs[fn.Name].(*types.Func)
					methods[obj.Name()] = append(methods[obj.Name()], obj)
				}
			}
		}
	}
	calls := map[*types.Func][]*types.Func{}
	seed := map[*types.Func]bool{}
	for _, fn := range decls {
		from := info.Defs[fn.Name].(*types.Func)
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if g, ok := n.(*ast.GoStmt); ok && !quietGoroutine(dir, g, info) {
				seed[from] = true
			}
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			to, ok := info.Uses[id].(*types.Func)
			if !ok {
				return true
			}
			to = to.Origin()
			if recv := to.Signature().Recv(); recv != nil && types.IsInterface(recv.Type()) {
				calls[from] = append(calls[from], methods[to.Name()]...)
				return true
			}
			calls[from] = append(calls[from], to)
			return true
		})
	}
	memo := map[*types.Func]bool{}
	var reach func(f *types.Func, seen map[*types.Func]bool) bool
	reach = func(f *types.Func, seen map[*types.Func]bool) bool {
		if done, ok := memo[f]; ok {
			return done
		}
		if seed[f] || extern != nil && extern(f) {
			memo[f] = true
			return true
		}
		if seen[f] {
			return false
		}
		seen[f] = true
		for _, callee := range calls[f] {
			if reach(callee, seen) {
				memo[f] = true
				return true
			}
		}
		return false
	}
	out := map[string]bool{}
	for _, fn := range decls {
		f := info.Defs[fn.Name].(*types.Func)
		if reach(f, map[*types.Func]bool{}) {
			out[funcKey(f)] = true
		}
	}
	return out
}
