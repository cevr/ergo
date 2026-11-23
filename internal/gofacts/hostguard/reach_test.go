package hostguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v1 "ergo.local/prototype/runtime/v1"
)

// TestPureImportsExceptDerived derives v1.PureImportsExcept from the
// pinned toolchain's source, so the hand-kept list is a cache the call
// graph checks (PURE-TIER-WIDEN). It type-checks every package
// v1.PureImports reaches (go list -deps, this platform) and follows each
// static call, method value and function variable (with the functions
// assigned to it) from every exported function and method of the
// packages. A call through a Go interface or a function parameter is the
// caller's value and is not followed: the checker charges for it at the
// call (interop.md, Purity and authority). A member reaches the host when
// the walk meets one of these roots:
//   - host: any object of a package that reads or writes the host (os,
//     os/user, os/exec, syscall, net, crypto/rand, internal/syscall/…);
//   - entropy: a package-level function of math/rand or math/rand/v2;
//   - clock: time.Now, Sleep, a timer or a zone load;
//   - wait: a channel operation, a select or a go statement;
//   - global: a write of a package-level variable outside init and
//     outside a sync.Once's function (a registry; a lazy table is not).
//
// The walk stops at runtime, sync and the process's fixed settings
// (internal/godebug): their reads are the process's own, the same in every
// call. A use of time.Local (time.Unix's zone) is counted apart, as
// TIME-UNIX-LOCAL-ZONE: the instant is the bytes', only its zone is the
// host's.
//
// Every package-level member the walk finds must be in PureImportsExcept
// (a body may not name it), and every member there must be found (no stale
// row). An exported method that reaches a root cannot be named apart, so
// it fails unless reachedMethodsAllowed says why no pure caller has one.
//
// Mutants it alone catches: pure-except-entropy-dropped,
// pure-except-files-dropped, pure-except-registry-dropped,
// pure-except-userdb-dropped, pure-except-wait-dropped (each drops the
// row of one class from v1.PureImportsExcept; TestMembersCurrent fails on
// them too, since the members change, but only this test says why).
func TestPureImportsExceptDerived(t *testing.T) {
	g, err := loadReach(v1.PureImports)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string][]string{}
	for _, p := range v1.PureImports {
		pkg := g.pkgs[p]
		if pkg == nil {
			t.Fatalf("%s: not loaded", p)
		}
		scope := pkg.Scope()
		for _, name := range scope.Names() {
			obj := scope.Lookup(name)
			if !obj.Exported() {
				continue
			}
			switch o := obj.(type) {
			case *types.Func:
				if why := g.reach(o); why != "" {
					found[p] = append(found[p], name)
					if !slices.Contains(v1.PureImportsExcept()[p], name) {
						t.Errorf("%s.%s reaches the host (%s) and is not in v1.PureImportsExcept", p, name, why)
					}
				}
			case *types.TypeName:
				if o.IsAlias() {
					continue
				}
				for _, recv := range []types.Type{o.Type(), types.NewPointer(o.Type())} {
					ms := types.NewMethodSet(recv)
					for i := range ms.Len() {
						m, ok := ms.At(i).Obj().(*types.Func)
						if !ok || !m.Exported() || len(ms.At(i).Index()) > 1 {
							continue
						}
						if _, isIface := o.Type().Underlying().(*types.Interface); isIface {
							continue
						}
						key := p + "." + name + "." + m.Name()
						if why := g.reach(m); why != "" && reachedMethodsAllowed[key] == "" {
							t.Errorf("the method %s reaches the host (%s); no binding can name it apart", key, why)
						}
					}
				}
			}
		}
	}
	for p, names := range v1.PureImportsExcept() {
		for _, n := range names {
			if !slices.Contains(found[p], n) {
				t.Errorf("%s.%s is in v1.PureImportsExcept, but the toolchain's call graph reaches no host from it: a stale row", p, n)
			}
		}
	}
	for _, key := range slicesSorted(g.zoned) {
		t.Logf("reads time.Local (TIME-UNIX-LOCAL-ZONE): %s", key)
	}
}

// reachedMethodsAllowed are the exported methods that reach a root, each
// with why no call of the pure tier meets one that does.
var reachedMethodsAllowed = map[string]string{
	"archive/zip.ReadCloser.Close": "only zip.OpenReader (excepted) makes a ReadCloser with a file; a zero one's nil file is os.ErrInvalid",
	"io.PipeReader.Read":           "only io.Pipe (excepted) makes a PipeReader with a pipe",
	"io.PipeReader.Close":          "only io.Pipe (excepted) makes a PipeReader with a pipe",
	"io.PipeReader.CloseWithError": "only io.Pipe (excepted) makes a PipeReader with a pipe",
	"io.PipeWriter.Write":          "only io.Pipe (excepted) makes a PipeWriter with a pipe",
	"io.PipeWriter.Close":          "only io.Pipe (excepted) makes a PipeWriter with a pipe",
	"io.PipeWriter.CloseWithError": "only io.Pipe (excepted) makes a PipeWriter with a pipe",
}

func slicesSorted(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// hostPkgs are the packages whose every object reads or writes the host.
var hostPkgs = []string{"os", "os/user", "os/exec", "os/signal", "syscall", "net", "crypto/rand", "crypto/internal/sysrand", "internal/poll", "internal/syscall/unix", "internal/syscall/execenv", "internal/testlog", "plugin"}

// stopPkgs are not walked: the runtime's, sync's and unique's memory (a
// unique.Handle compares equal exactly when its values do, whatever the
// intern table held before), and the process's fixed settings.
var stopPkgs = []string{"runtime", "unsafe", "sync", "sync/atomic", "internal/sync", "unique", "internal/godebug", "crypto/internal/fips140deps/godebug", "internal/race", "internal/abi", "internal/bytealg", "internal/cpu", "internal/goarch", "internal/runtime/atomic", "internal/reflectlite", "reflect", "iter"}

// clockFuncs are time's members that read the clock, arm a timer or load
// a zone.
var clockFuncs = []string{"Now", "Since", "Until", "Sleep", "After", "AfterFunc", "Tick", "NewTicker", "NewTimer", "LoadLocation", "LoadLocationFromTZData"}

// reachGraph is the type-checked packages and the bodies of their
// functions.
type reachGraph struct {
	pkgs   map[string]*types.Package
	bodies map[*types.Func]*funcBody
	// assigned holds the functions assigned to a package-level function
	// variable anywhere (tar's sysStat, set in init).
	assigned map[*types.Var][]*types.Func
	// lazy holds the functions a package-level variable gets from
	// sync.OnceFunc, OnceValue or OnceValues: they run once per process.
	lazy map[*types.Var][]*types.Func
	// edges holds, per function walked, its direct root ("" for none)
	// and the functions it calls.
	edges map[walkKey]*funcEdges
	zoned map[string]bool
}

// walkKey is a function and whether it runs once per process (inside a
// sync.Once's function), where a package-level write fills a lazy table.
type walkKey struct {
	fn   *types.Func
	once bool
}

type funcEdges struct {
	root    string
	callees []walkKey
}

type funcBody struct {
	body *ast.BlockStmt
	info *types.Info
	init bool
}

type listedPkg struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	ImportMap  map[string]string
	Standard   bool
}

// loadReach type-checks roots and every package they reach, dependencies
// first, from the toolchain's source for linux/amd64.
func loadReach(roots []string) (*reachGraph, error) {
	cmd := exec.Command("go", append([]string{"list", "-deps", "-json"}, roots...)...)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOEXPERIMENT=simd")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	g := &reachGraph{pkgs: map[string]*types.Package{"unsafe": types.Unsafe}, bodies: map[*types.Func]*funcBody{}, assigned: map[*types.Var][]*types.Func{}, lazy: map[*types.Var][]*types.Func{}, edges: map[walkKey]*funcEdges{}, zoned: map[string]bool{}}
	fset := token.NewFileSet()
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var lp listedPkg
		if err := dec.Decode(&lp); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if lp.ImportPath == "unsafe" {
			continue
		}
		var files []*ast.File
		for _, f := range lp.GoFiles {
			af, err := parser.ParseFile(fset, filepath.Join(lp.Dir, f), nil, parser.SkipObjectResolution)
			if err != nil {
				return nil, err
			}
			files = append(files, af)
		}
		info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
		conf := types.Config{
			Importer: importerFunc(func(path string) (*types.Package, error) {
				if m, ok := lp.ImportMap[path]; ok {
					path = m
				}
				if p := g.pkgs[path]; p != nil {
					return p, nil
				}
				return importer.Default().Import(path)
			}),
			Error:            func(error) {},
			FakeImportC:      true,
			GoVersion:        "",
			IgnoreFuncBodies: false,
		}
		pkg, _ := conf.Check(lp.ImportPath, fset, files, info)
		g.pkgs[lp.ImportPath] = pkg
		for _, af := range files {
			for _, d := range af.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					if fn, ok := info.Defs[d.Name].(*types.Func); ok && d.Body != nil {
						g.bodies[fn] = &funcBody{body: d.Body, info: info, init: d.Recv == nil && d.Name.Name == "init"}
					}
					if d.Body != nil {
						g.noteAssigns(d.Body, info)
					}
				case *ast.GenDecl:
					g.noteAssigns(d, info)
				}
			}
		}
	}
	return g, nil
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// noteAssigns records the functions n assigns to package-level function
// variables (v = f, var v = f).
func (g *reachGraph) noteAssigns(n ast.Node, info *types.Info) {
	add := func(lhs, rhs ast.Expr) {
		id, ok := ast.Unparen(lhs).(*ast.Ident)
		if !ok {
			return
		}
		v, ok := objOf(info, id).(*types.Var)
		if !ok || v.Parent() != v.Pkg().Scope() {
			return
		}
		into := g.assigned
		if call, ok := ast.Unparen(rhs).(*ast.CallExpr); ok {
			if f, ok := calleeOf(info, call).(*types.Func); ok && f.Pkg() != nil && f.Pkg().Path() == "sync" && strings.HasPrefix(f.Name(), "Once") {
				into = g.lazy
			}
		}
		ast.Inspect(rhs, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if f, ok := info.Uses[id].(*types.Func); ok {
					into[v] = append(into[v], f)
				}
			}
			return true
		})
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			for i := range s.Lhs {
				if i < len(s.Rhs) {
					add(s.Lhs[i], s.Rhs[i])
				}
			}
		case *ast.ValueSpec:
			for i := range s.Names {
				if i < len(s.Values) {
					add(s.Names[i], s.Values[i])
				}
			}
		}
		return true
	})
}

// calleeOf is the object a call names (f, pkg.F, x.M), or nil.
func calleeOf(info *types.Info, call *ast.CallExpr) types.Object {
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		return info.Uses[f]
	case *ast.SelectorExpr:
		return info.Uses[f.Sel]
	case *ast.IndexExpr:
		if id, ok := f.X.(*ast.SelectorExpr); ok {
			return info.Uses[id.Sel]
		}
		if id, ok := f.X.(*ast.Ident); ok {
			return info.Uses[id]
		}
	}
	return nil
}

func objOf(info *types.Info, id *ast.Ident) types.Object {
	if o := info.Defs[id]; o != nil {
		return o
	}
	return info.Uses[id]
}

// reach is the first root fn reaches, breadth first, as "class: where
// via caller", or "".
func (g *reachGraph) reach(fn *types.Func) string {
	type step struct {
		k   walkKey
		via string
	}
	start := walkKey{fn.Origin(), false}
	seen := map[walkKey]bool{start: true}
	queue := []step{{start, ""}}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		e := g.edgesOf(s.k)
		via := s.k.fn.FullName()
		if s.via != "" {
			via += " via " + s.via
		}
		if e.root != "" {
			return e.root + " (" + via + ")"
		}
		for _, c := range e.callees {
			c.fn = c.fn.Origin()
			if !seen[c] {
				seen[c] = true
				queue = append(queue, step{c, via})
			}
		}
	}
	return ""
}

// edgesOf is fn's direct root and callees, computed once.
func (g *reachGraph) edgesOf(k walkKey) *funcEdges {
	if e := g.edges[k]; e != nil {
		return e
	}
	fn := k.fn
	e := &funcEdges{}
	g.edges[k] = e
	if fn.Pkg() == nil {
		return e
	}
	if e.root = rootOf(fn); e.root != "" || slices.Contains(stopPkgs, fn.Pkg().Path()) {
		return e
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if _, iface := sig.Recv().Type().Underlying().(*types.Interface); iface {
			return e // a dynamic call: the caller's value
		}
	}
	if b := g.bodies[fn]; b != nil {
		g.bodyEdges(fn, b, k.once, e)
	}
	return e
}

// rootOf is fn's class when fn is a root itself.
func rootOf(fn *types.Func) string {
	p := fn.Pkg().Path()
	switch {
	case slices.Contains(hostPkgs, p) || strings.HasPrefix(p, "internal/syscall/"):
		return "host: " + p + "." + fn.Name()
	case (p == "math/rand" || p == "math/rand/v2") && fn.Type().(*types.Signature).Recv() == nil:
		return "entropy: " + p + "." + fn.Name()
	case p == "time" && slices.Contains(clockFuncs, fn.Name()):
		return "clock: time." + fn.Name()
	}
	return ""
}

// bodyEdges reads fn's body b into e: its first direct root and its
// callees.
func (g *reachGraph) bodyEdges(fn *types.Func, b *funcBody, lazy bool, e *funcEdges) {
	name := fn.FullName()
	set := func(why string) {
		if e.root == "" {
			e.root = why
		}
	}
	var visit func(n ast.Node, once bool) bool
	visit = func(n ast.Node, once bool) bool {
		if n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.SendStmt, *ast.SelectStmt, *ast.GoStmt:
			set("wait: a channel or goroutine in " + name)
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				set("wait: a channel receive in " + name)
			}
		case *ast.ChanType:
			set("wait: a channel in " + name)
		case *ast.CallExpr:
			// A sync.Once's function, OnceFunc's and OnceValue's run once
			// per process: their writes are a lazy table.
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Do" || sel.Sel.Name == "OnceFunc" || sel.Sel.Name == "OnceValue" || sel.Sel.Name == "OnceValues") {
				ast.Inspect(x.Fun, func(n ast.Node) bool { return visit(n, once) })
				for _, a := range x.Args {
					ast.Inspect(a, func(n ast.Node) bool { return visit(n, true) })
				}
				return false
			}
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && !once && !b.init && slices.Contains([]string{"Store", "LoadOrStore", "LoadAndDelete", "Delete", "Swap", "CompareAndSwap", "CompareAndDelete"}, sel.Sel.Name) {
				if v := pkgVarRoot(b.info, sel.X); v != nil {
					set("global: " + name + " writes " + v.Pkg().Path() + "." + v.Name())
				}
			}
		case *ast.AssignStmt:
			if !once && !b.init && x.Tok != token.DEFINE {
				for _, l := range x.Lhs {
					if v := pkgVarRoot(b.info, l); v != nil {
						set("global: " + name + " writes " + v.Pkg().Path() + "." + v.Name())
					}
				}
			}
		case *ast.IncDecStmt:
			if v := pkgVarRoot(b.info, x.X); v != nil && !once && !b.init {
				set("global: " + name + " writes " + v.Pkg().Path() + "." + v.Name())
			}
		case *ast.Ident:
			switch o := b.info.Uses[x].(type) {
			case *types.Func:
				e.callees = append(e.callees, walkKey{o, once})
			case *types.Var:
				if o.Pkg() != nil && o.Parent() == o.Pkg().Scope() {
					if slices.Contains(hostPkgs, o.Pkg().Path()) {
						set("host: " + o.Pkg().Path() + "." + o.Name() + " in " + name)
					}
					if o.Pkg().Path() == "time" && (o.Name() == "Local" || o.Name() == "localLoc") {
						g.zoned[name] = true
					}
					for _, f := range g.assigned[o] {
						e.callees = append(e.callees, walkKey{f, once})
					}
					for _, f := range g.lazy[o] {
						e.callees = append(e.callees, walkKey{f, true})
					}
				}
			}
		}
		return true
	}
	ast.Inspect(b.body, func(n ast.Node) bool { return visit(n, lazy) })
}

// pkgVarRoot is the package-level variable e writes through (v, v.f, v[i],
// *v), or nil.
func pkgVarRoot(info *types.Info, e ast.Expr) *types.Var {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			v, ok := info.Uses[x].(*types.Var)
			if ok && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
				return v
			}
			return nil
		case *ast.SelectorExpr:
			if s := info.Selections[x]; s == nil {
				// A qualified identifier: pkg.V.
				return pkgVarRoot(info, x.Sel)
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}
