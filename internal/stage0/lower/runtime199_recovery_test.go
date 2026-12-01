package lower

import (
	"go/ast"
	"go/types"
	"strings"
	"testing"
)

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
				case f.Pkg() != nil && f.Pkg().Path() == "runtime" && f.Name() == "Stack" && owner != "defectOf":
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
