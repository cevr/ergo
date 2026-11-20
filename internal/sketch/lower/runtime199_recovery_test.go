package lower

import (
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestRuntime199DefectRecovery extends the defect owner's guard into rt
// (runtime.md, G2; runtime-199 stage 4b m4), resolving every name through
// go/types:
//
//   - rt's recovery APIs are derived from rt: each rt function or method
//     whose body, its literals included, calls recover, and each that
//     reaches one through rt's own calls. v1 enters them only at the edges
//     below, and each body it hands rt.Run or rt.Go is run by guarded, so v1
//     recovers a fresh panic before rt's fallback could;
//   - in v1, every recover's value flows into capture in the same function:
//     capture(t, recover()), or p := recover() and capture(…, p);
//   - v1 never uses rt's other defect paths: (*Cause).AddDefect outside
//     capture, (*Cause).Error (rt's own formatter, not the report), or
//     runtime.Stack outside defectOf, in a call or a method value.
func TestRuntime199DefectRecovery(t *testing.T) {
	rtSrc := typedPackage(t, filepath.Join("..", "..", "..", "runtime", "rt"))
	v1 := typedPackage(t, filepath.Join("..", "..", "..", "runtime", "v1"))

	// rt's recovery APIs: a fixpoint over rt's static calls.
	direct, calls := map[string]bool{}, map[string]map[string]bool{}
	rtSrc.owners(func(owner string, decl ast.Decl) {
		if _, ok := decl.(*ast.FuncDecl); !ok {
			return
		}
		calls[owner] = map[string]bool{}
		if owner == "methodText" {
			// rt.Text writes a panic of a value's Error or String method
			// into the value's text, as fmt's %v did before binsize BS2;
			// it ends no task and makes no defect, so it is no recovery
			// API.
			return
		}
		// A recover whose value is kept (assigned or passed on) records a
		// panic; one only compared with nil, as the trace's sink guard
		// does, drops it and makes no defect.
		isRecover := func(e ast.Expr) bool {
			c, ok := ast.Unparen(e).(*ast.CallExpr)
			if !ok {
				return false
			}
			id, ok := ast.Unparen(c.Fun).(*ast.Ident)
			b, isBuiltin := rtSrc.info.Uses[id].(*types.Builtin)
			return ok && isBuiltin && b.Name() == "recover"
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				direct[owner] = direct[owner] || slices.ContainsFunc(n.Rhs, isRecover)
			case *ast.CallExpr:
				direct[owner] = direct[owner] || slices.ContainsFunc(n.Args, isRecover)
			case *ast.Ident:
				if o, ok := rtSrc.info.Uses[n].(*types.Func); ok && o.Pkg() == rtSrc.pkg {
					calls[owner][funcKey(o)] = true
				}
			}
			return true
		})
	})
	recovering := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for owner, callees := range calls {
			if recovering[owner] {
				continue
			}
			if direct[owner] {
				recovering[owner] = true
				changed = true
				continue
			}
			for c := range callees {
				if recovering[c] {
					recovering[owner] = true
					changed = true
					break
				}
			}
		}
	}
	if !recovering["Run"] || !recovering["Scope.End"] || !recovering["Release"] {
		t.Fatalf("the rt scan no longer finds rt's recovery: %v", sortedKeys(recovering))
	}

	// The edges v1 may take into them, and what each must hand rt.
	allowed := map[string]string{
		"runOn -> Run":           "guarded",
		"Go -> Start":            "guarded", // PARK1: v1.Go starts its Task in place (rt.Start)
		"GoWith -> Start":        "guarded", // GP-SPAWN2: v1.GoWith starts its taskWith in place, as Go does
		"Scope.end -> Scope.End": "",
		"release -> Release":     "classify",
		// The static exit form (STATIC-EXIT, exits.go): the frame's end and
		// each action's frame end, as Scope.end ends a frame that holds no
		// entry; their recovery is Exits.End's and release's.
		"Exits.end -> Scope.End": "",
		"actionEnd -> Scope.End": "",
		// timeout.After's body child and its deadline child.
		"After -> AfterSpan":       "guarded",
		"deadlines.NewTimer -> Go": "guarded",
		// tasks.Transform's children, one per call of f.
		"TasksTransform -> MapSpan": "guarded",
		// tasks.Race's children, one per block.
		"TasksRace -> RaceSpan": "guarded",
		// tasks.Set's members, one per Go (runtime/v1 set.go).
		"tasksGo -> Go": "guarded",
		// HTTP's phase sleeps, members of the server's timers group run on
		// each connection's timer goroutine (GX4).
		"httpServer.timeouts -> RunIn": "guarded",
		// HTTP's function handler, a member of the server's request group
		// run on the connection's goroutine (GX4): answer, which both
		// net/http's ServeHTTP and the engine's answerOn call (HTTP-FAST-c1).
		"httpServer.answer -> RunIn": "guarded",
		// actor.StartMachine's runner task and an entry's timer child (MU3).
		"machineStart -> Go": "guarded",
		// A child actor's runner (MU5), shielded: its owner entry stops it.
		"machineStart -> GoShielded":      "guarded",
		"Actor[S, E, D].arm -> RestartOn": "guarded", // PARK: the actor's timer child on its carrier
		// An entry's work child (MU4).
		"Actor[S, E, D].startWork -> GoShielded": "guarded",
		// A source of Feed (MU10), a child of the runner.
		"Actor[S, E, D].startFeed -> Go": "guarded",
		// rpc.Answer's task per call (R1, Rm): a defect becomes the call's Die.
		"rpcRun.start -> Go": "guarded",
	}
	isRT := func(f *types.Func) bool {
		return f.Pkg() != nil && strings.HasSuffix(f.Pkg().Path(), "/runtime/rt")
	}
	// v1 and its leaves (binsize BS1, BS8): a leaf hands rt the body
	// through v1.Guarded, which runs it by guarded.
	pkgs := []*typedSource{v1}
	v1Dir := filepath.Join("..", "..", "..", "runtime", "v1")
	entries, err := os.ReadDir(v1Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() && e.Name() != "testdata" {
			pkgs = append(pkgs, typedPackage(t, filepath.Join(v1Dir, e.Name())))
		}
	}
	if len(pkgs) < 3 {
		t.Fatalf("the scan found %d packages of runtime/v1; want the core and its leaves", len(pkgs))
	}
	seen := map[string]bool{}
	for _, src := range pkgs {
		scanDefectOwners(t, src, allowed, seen, isRT, recovering)
	}
	for edge := range allowed {
		if !seen[edge] {
			t.Errorf("v1 no longer takes the edge %s; the scan no longer sees the owner", edge)
		}
	}
}

// scanDefectOwners checks one package of runtime/v1 (the core or a leaf)
// against the defect owner's edges, recording each edge it takes in seen.
func scanDefectOwners(t *testing.T, v1 *typedSource, allowed map[string]string, seen map[string]bool, isRT func(*types.Func) bool, recovering map[string]bool) {
	t.Helper()
	v1Func := func(e ast.Expr) string {
		var name string
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				f, ok := v1.info.Uses[id].(*types.Func)
				if !ok || f.Pkg() == nil || !strings.HasSuffix(f.Pkg().Path(), "/runtime/v1") && f.Pkg() != v1.pkg {
					return true
				}
				switch f.Name() {
				case "guarded", "classify":
					name = f.Name()
				case "Guarded": // the leaves' name of guarded (runtime/v1 leaves.go)
					name = "guarded"
				}
			}
			return true
		})
		return name
	}
	v1.owners(func(owner string, decl ast.Decl) {
		ast.Inspect(decl, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				f := calledFunc(v1, n.Fun)
				if f == nil || !isRT(f) || !recovering[funcKey(f)] {
					return true
				}
				edge := owner + " -> " + funcKey(f)
				seen[edge] = true
				want, ok := allowed[edge]
				if !ok {
					t.Errorf("v1 %s enters rt's recovery API %s outside the defect owner's edges", owner, funcKey(f))
					return true
				}
				if want == "" {
					return true
				}
				handed := false
				for _, a := range n.Args {
					handed = handed || v1Func(a) == want || want == "guarded" && bodyRunsGuarded(v1, a, v1Func)
				}
				if !handed {
					t.Errorf("v1 %s hands rt %s no body run by %s", owner, funcKey(f), want)
				}
			case *ast.SelectorExpr:
				f, ok := v1.info.Uses[n.Sel].(*types.Func)
				if !ok {
					return true
				}
				key := funcKey(f)
				switch {
				case isRT(f) && key == "Cause.Error":
					t.Errorf("v1 %s uses rt's (*Cause).Error, a defect formatter outside report", owner)
				case isRT(f) && key == "Cause.AddDefect" && owner != "capture":
					t.Errorf("v1 %s uses rt's (*Cause).AddDefect outside capture", owner)
				case f.Pkg() != nil && f.Pkg().Path() == "runtime" && f.Name() == "Stack" && owner != "defectOf" && !goPanicLogs[owner]:
					t.Errorf("v1 %s takes runtime.Stack outside defectOf", owner)
				case isRT(f) && recovering[key] && !isCallee(decl, n):
					t.Errorf("v1 %s takes rt's recovery API %s as a value", owner, key)
				}
			}
			return true
		})
		recoverFlows(t, v1, owner, decl)
	})
}

// bodyRunsGuarded reports an operand a that is an rt.Body (PARK1: rt.Start
// and rt.RestartOn take a value with a Run method, not a function) whose
// Run method, declared in v1, calls guarded: the body still runs under
// the defect owner. (I-FLIP: PARK x the defect-owner scan.)
func bodyRunsGuarded(v1 *typedSource, a ast.Expr, v1Func func(ast.Expr) string) bool {
	t := v1.info.TypeOf(a)
	if t == nil {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(t, true, v1.pkg, "Run")
	run, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	run = run.Origin()
	for _, f := range v1.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || fd.Body == nil {
				continue
			}
			if def, _ := v1.info.Defs[fd.Name].(*types.Func); def == nil || def.Origin() != run {
				continue
			}
			found := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok && v1Func(c.Fun) == "guarded" {
					found = true
				}
				return !found
			})
			return found
		}
	}
	return false
}

// goPanicLogs are the v1 functions that recover a panic of Go code that
// runs after the request task ended, and log it with its stack as
// net/http's conn.serve does: no Ergo body runs under them (the body's
// defect reached capture through guarded inside the task), so their
// recover is the host server's, not the defect owner's. The HTTP engine's
// answerOn ends a panic of the answer's writing (an invalid status) as
// net/http ends it: logged, and the connection closed (HTTP-FAST-c1).
var goPanicLogs = map[string]bool{"httpServer.answerOn": true}

// recoverFlows checks that each recover in decl hands its value to capture
// in the same function: directly, or through the variable it is assigned.
func recoverFlows(t *testing.T, src *typedSource, owner string, decl ast.Decl) {
	t.Helper()
	if owner == "FuseOr" {
		// FuseOr drops a fresh defect of the fused loop and runs the left
		// side, whose own defect reaches capture; it re-raises a carried
		// exit as it came (runtime/v1 fuse.go, TestFuseOrPassesACarriedExit).
		return
	}
	if goPanicLogs[owner] {
		return
	}
	isCall := func(e ast.Expr, name string) bool {
		c, ok := ast.Unparen(e).(*ast.CallExpr)
		if !ok {
			return false
		}
		id, ok := ast.Unparen(c.Fun).(*ast.Ident)
		if !ok {
			return false
		}
		switch o := src.info.Uses[id].(type) {
		case *types.Builtin:
			return o.Name() == name
		case *types.Func:
			return o.Pkg() == src.pkg && o.Name() == name
		}
		return false
	}
	// fn visits one function body; a literal in it is a function of its own.
	var fn func(body ast.Node)
	fn = func(body ast.Node) {
		var vars []types.Object // variables assigned a recover's value
		direct, recovers := 0, 0
		captured := map[types.Object]bool{}
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				if n != body {
					fn(n.Body)
					return false
				}
			case *ast.AssignStmt:
				for i, r := range n.Rhs {
					if isCall(r, "recover") && i < len(n.Lhs) {
						if id, ok := n.Lhs[i].(*ast.Ident); ok {
							o := src.info.Defs[id]
							if o == nil {
								o = src.info.Uses[id]
							}
							vars = append(vars, o)
						}
					}
				}
			case *ast.CallExpr:
				if isCall(n, "recover") {
					recovers++
				}
				if isCall(n, "capture") {
					for _, a := range n.Args {
						if isCall(a, "recover") {
							direct++
						}
						if id, ok := ast.Unparen(a).(*ast.Ident); ok {
							captured[src.info.Uses[id]] = true
						}
					}
				}
			}
			return true
		})
		flows := direct
		for _, v := range vars {
			if v != nil && captured[v] {
				flows++
			}
		}
		if recovers != flows {
			t.Errorf("v1 %s: %d recovers, %d of them handed to capture", owner, recovers, flows)
		}
	}
	if d, ok := decl.(*ast.FuncDecl); ok && d.Body != nil {
		fn(d.Body)
	}
}

// funcKey names f as declOwner names its declaration: "Recv.Method" or the
// function's name.
func funcKey(f *types.Func) string {
	f = f.Origin()
	sig, _ := f.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return f.Name()
	}
	rt := sig.Recv().Type()
	if p, ok := rt.(*types.Pointer); ok {
		rt = p.Elem()
	}
	if n, ok := rt.(*types.Named); ok {
		return n.Obj().Name() + "." + f.Name()
	}
	return f.Name()
}

// calledFunc is the function a call's Fun names, through an instantiation
// or a selector, or nil.
func calledFunc(src *typedSource, fun ast.Expr) *types.Func {
	fun = ast.Unparen(fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	var id *ast.Ident
	switch x := fun.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return nil
	}
	f, _ := src.info.Uses[id].(*types.Func)
	return f
}

// isCallee reports whether sel is the Fun of a call in decl.
func isCallee(decl ast.Decl, sel *ast.SelectorExpr) bool {
	found := false
	ast.Inspect(decl, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			fun := ast.Unparen(c.Fun)
			if ix, ok := fun.(*ast.IndexExpr); ok {
				fun = ix.X
			}
			if fun == ast.Expr(sel) {
				found = true
			}
		}
		return !found
	})
	return found
}
