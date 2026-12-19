package lower

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
	"testing"

	v1 "github.com/cevr/ergo/runtime/v1"
)

// A noWait catalog entry runs without a waiting task, so its runtime body
// may not park: it takes no hidden task unless it is a release route or a
// context read (takesCaller, which runtimeCall checks against the body), and
// neither its runtime/v1 function nor any runtime/v1 function it calls holds
// a select, a channel receive or a channel send. A body that starts to park
// fails here until the catalog states its waiting policy. Waits inside rt
// (a drain's join) are the drain owner's (drainWait), outside this scan.
func TestRuntime199NoWaitBindings(t *testing.T) {
	// The bodies are in runtime/v1 and in its leaves (v1.Leaves): each
	// body's package (v1.Body.Package) is scanned, within that package.
	srcs := map[string]*typedSource{runtimeImport: typedPackage(t, "../../../runtime/v1")}
	for _, leaf := range v1.Leaves {
		srcs[runtimeImport+"/"+leaf] = typedPackage(t, "../../../runtime/v1/"+leaf)
	}
	decls := map[types.Object]*ast.FuncDecl{}
	for _, src := range srcs {
		src.owners(func(_ string, decl ast.Decl) {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				decls[src.info.Defs[fn.Name]] = fn
			}
		})
	}
	lookup := func(src *typedSource, name string) types.Object {
		if recv, method, ok := strings.Cut(name, "."); ok {
			return src.method(t, recv, method)
		}
		obj := src.pkg.Scope().Lookup(name)
		if obj == nil {
			t.Fatalf("%s has no function %s", src.pkg.Path(), name)
		}
		return obj
	}
	waits := map[string][]string{}
	checked := 0
	for _, name := range sortedKeys(func() map[string]bool {
		m := map[string]bool{}
		for name, b := range runtimeBindings() {
			if b.wait == noWait {
				m[name] = true
			}
		}
		return m
	}()) {
		b := runtimeBindings()[name]
		if b.release == callerRelease && taskReleaseLaws[name] != "" {
			// A release that stops running code waits for it, masked
			// (resources R9): a Task's in rt, a Running's for its program.
			// The tests that taskReleaseLaws names are its laws.
			continue
		}
		body, err := v1.BodyOf(name)
		if err != nil {
			t.Fatal(err)
		}
		src := srcs[body.Package]
		if hasHidden(body.Hidden, v1.CallerTask) && b.release != callerRelease && !b.reads && !b.task {
			t.Errorf("%s takes a hidden task and declares no wait", name)
		}
		seen := map[types.Object]bool{}
		var visit func(obj types.Object, path string)
		visit = func(obj types.Object, path string) {
			obj = originOf(obj)
			fn := decls[obj]
			if fn == nil || seen[obj] {
				return
			}
			seen[obj] = true
			var inspect func(n ast.Node) bool
			inspect = func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.SelectStmt:
					attempt := false
					for _, c := range n.Body.List {
						attempt = attempt || c.(*ast.CommClause).Comm == nil
					}
					if !attempt {
						waits[name] = append(waits[name], path+" selects")
						break
					}
					// A select with a default clause never waits, nor do the
					// sends and receives it tries; its clauses' bodies may.
					for _, c := range n.Body.List {
						for _, s := range c.(*ast.CommClause).Body {
							ast.Inspect(s, inspect)
						}
					}
					return false
				case *ast.SendStmt:
					waits[name] = append(waits[name], path+" sends on a channel")
				case *ast.UnaryExpr:
					if n.Op == token.ARROW {
						waits[name] = append(waits[name], path+" receives from a channel")
					}
				case *ast.RangeStmt:
					if tv, ok := src.info.Types[n.X]; ok {
						if _, ok := tv.Type.Underlying().(*types.Chan); ok {
							waits[name] = append(waits[name], path+" ranges over a channel")
						}
					}
				case *ast.GoStmt:
					return false // the goroutine it starts waits, not the caller
				case *ast.Ident:
					if f, ok := src.info.Uses[n].(*types.Func); ok && f.Pkg() == src.pkg {
						visit(f, path+" -> "+f.Name())
					}
				}
				return true
			}
			ast.Inspect(fn.Body, inspect)
		}
		visit(lookup(src, name), name)
		checked++
	}
	if checked == 0 {
		t.Fatal("the catalog has no noWait bindings")
	}
	for _, name := range sortedKeys(func() map[string]bool {
		m := map[string]bool{}
		for n := range waits {
			m[n] = true
		}
		for n := range goRouteHostWaits {
			m[n] = true
		}
		return m
	}()) {
		switch {
		case goRouteHostWaits[name] == "":
			t.Errorf("%s waits: %s", name, strings.Join(waits[name], "; "))
		case len(waits[name]) == 0:
			t.Errorf("%s is listed in goRouteHostWaits but no longer waits: drop it", name)
		}
	}
}

// goRouteHostWaits are the noWait bindings whose runtime/v1 body waits on a
// host channel or timer with no task (q26): on the Go route a stop of the
// caller does not end the wait, and a manual clock does not see the task
// parked. No wait kind says that (callerWait would park the task and
// change the lowering), and the runtime is deleted at NB-7, so the set is
// the record: the native route ends such waits on a stop (nativert
// io_test.c test_I1StopCancelsBlockedSocketRead, test_long_waits_stop). A
// further one fails here, as one that stops waiting does.
var goRouteHostWaits = map[string]string{
	"FSLockFile":               "runtime/v1/host.go:980 -> takeTurn host.go:895: a wall-clock timer up to wait",
	"ChildProc.ReadLineWithin": "runtime/v1/process/process.go:390: a line or a wall-clock timer up to d",
	"ChildProc.Close":          "runtime/v1/process/process.go:462 -> stopAndReap process.go:468: the child's reap and its streams' drain",
	"Running.Detach":           "runtime/v1/exec/exec_pty.go:582 -> detachRunning: the session's hand-over",
	// An ended command's exit record, closed by its reap goroutine at
	// the kernel reap (exec_pty_unix.go:495), with no task to stop.
	"ExecPollDetached":      "runtime/v1/exec/exec_pty.go:870 -> execPollDetachedOS exec_pty_unix.go:495: receives the exit record of a child that already ended",
	"ExecHostPollDetached":  "runtime/v1/exec/exec_pty.go:888 -> execPollDetachedOS exec_pty_unix.go:495: receives the exit record of a child that already ended",
	"ExecHostRunningDetach": "runtime/v1/exec/exec_pty.go:1240 -> Detach -> detachRunning: the session's hand-over, as Running.Detach",
}

// originOf is the generic declaration of an instantiated function or method.
func originOf(obj types.Object) types.Object {
	if f, ok := obj.(*types.Func); ok {
		return f.Origin()
	}
	return obj
}
