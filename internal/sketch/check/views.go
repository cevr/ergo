package check

// Views (SEQ-COST, FOOTPRINT-VIEW): a for over a view's Seq is the plain
// loop the view wraps.
//
// A view is a function of one parameter p, not own, whose whole body is a
// Seq of one plain loop over p that yields one of the loop's bindings and
// stops when yield says so:
//
//	func F(p P) Seq[T] {
//		Seq[T](func(yield func(v T) bool) {
//			for x in p { if !yield(x) { return } }       // or: for k, _ in p
//		})
//	}
//
// std's slices.Values, maps.Values and maps.Keys are views, and so is any
// function of that body in any module: the rule reads the callee's checked
// body, never its name (NORTH_STAR.md, std gets no special treatment).
//
// So `for v in F(e) { body }` runs as the view's loop over e with the
// yield inlined, `for v in e { body }`, binding the slot the view's loop
// yields: e is evaluated once, before the loop, as the call evaluated it,
// a break is the yield's false, and a return leaves the caller. Such a
// loop calls no unknown code: its footprint is the call's (the view's, a
// pure frame that makes a literal) and its body's, not opaque as a for
// over another Seq is (footprint.go). A view loop whose body is pure is
// pure, as the plain loop is, and has no interruption point; one whose
// body waits or calls unknown code polls at its back edge as before
// (runtime.md, Interruption).
//
// The reference is viewLowering "seq" (a test, or a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/check.viewLowering=seq):
// no loop is a view; every Seq loop calls its Seq.

import "ergo.local/prototype/internal/sketch/syntax"

var viewLowering string

// View is the plain loop a for over a view's call runs: the call's
// argument, the domain of the view's loop, and whether the view yields
// that loop's position (a slice's index, a Map's key) rather than its
// element or value.
type View struct {
	Arg    syntax.Expr
	Domain LoopDomain
	Pos    bool
}

// recordViews sets Loop.View on each for over a view's call, once every
// body is checked (the callee's facts are final).
func (c *checker) recordViews() {
	if viewLowering == "seq" {
		return
	}
	info := c.pkg.Info
	for s, l := range info.Loops {
		if l.Domain != LoopSeq {
			continue
		}
		call, ok := unparen(s.X).(*syntax.CallExpr)
		if !ok || len(call.Args) != 1 {
			continue
		}
		k := info.Calls[call]
		if k == nil || k.Kind != CallFunc || k.Func == nil {
			continue
		}
		if d, pos, ok := viewBody(k.Func); ok {
			l.View = &View{Arg: call.Args[0], Domain: d, Pos: pos}
		}
	}
}

// viewBody reports whether f is a view, the domain of its loop, and
// whether the loop yields its position slot.
func viewBody(f *Func) (LoopDomain, bool, bool) {
	d := f.Decl
	if d == nil || d.Body == nil || f.Pkg == nil || f.Pkg.Info == nil {
		return 0, false, false
	}
	ps := d.Type.Params
	if ps == nil || len(ps.List) != 1 || len(ps.List[0].Names) != 1 || ps.List[0].Own != nil {
		return 0, false, false // an own parameter moves its argument into the Seq
	}
	info := f.Pkg.Info
	param := info.Defs[ps.List[0].Names[0]]
	tail, isExpr := onlyStmt(d.Body).(*syntax.ExprStmt)
	if !isExpr {
		return 0, false, false
	}
	conv, isCall := unparen(tail.X).(*syntax.CallExpr)
	if !isCall || len(conv.Args) != 1 {
		return 0, false, false
	}
	if k := info.Calls[conv]; k == nil || k.Kind != CallConversion {
		return 0, false, false
	}
	lit, isLit := unparen(conv.Args[0]).(*syntax.FuncLit)
	if !isLit || lit.Type.Params == nil || len(lit.Type.Params.List) != 1 || len(lit.Type.Params.List[0].Names) != 1 {
		return 0, false, false
	}
	yield := info.Defs[lit.Type.Params.List[0].Names[0]]
	r, isRange := onlyStmt(lit.Body).(*syntax.RangeStmt)
	if !isRange || yield == nil {
		return 0, false, false
	}
	lp := info.Loops[r]
	if lp == nil || lp.Domain != LoopSlice && lp.Domain != LoopMap && lp.Domain != LoopString {
		return 0, false, false
	}
	if p, isName := unparen(r.X).(*syntax.Ident); !isName || param == nil || info.Uses[p] != param {
		return 0, false, false
	}
	// One binding, a name: the slot the loop yields.
	var v *syntax.Ident
	pos := false
	switch {
	case r.Key != nil && !isBlank(r.Key) && (r.Value == nil || isBlank(r.Value)):
		v, _ = r.Key.(*syntax.Ident)
		pos = true
	case (r.Key == nil || isBlank(r.Key)) && r.Value != nil && !isBlank(r.Value):
		v, _ = r.Value.(*syntax.Ident)
	}
	if v == nil || info.Defs[v] == nil {
		return 0, false, false
	}
	// The loop's body: if !yield(v) { return }.
	stop, isIf := onlyStmt(r.Body).(*syntax.IfStmt)
	if !isIf || stop.Else != nil {
		return 0, false, false
	}
	if ret, isRet := onlyStmt(stop.Body).(*syntax.ReturnStmt); !isRet || len(ret.Results) != 0 {
		return 0, false, false
	}
	not, isNot := unparen(stop.Cond).(*syntax.UnaryExpr) // on a bool, only `!`
	if !isNot {
		return 0, false, false
	}
	y, isCall := unparen(not.X).(*syntax.CallExpr)
	if !isCall || len(y.Args) != 1 {
		return 0, false, false
	}
	fn, isName := unparen(y.Fun).(*syntax.Ident)
	a, isArg := unparen(y.Args[0]).(*syntax.Ident)
	if !isName || !isArg || info.Uses[fn] != yield || info.Uses[a] != info.Defs[v] {
		return 0, false, false
	}
	return lp.Domain, pos, true
}

// onlyStmt is the one statement of the block b, or nil.
func onlyStmt(b *syntax.BlockStmt) syntax.Stmt {
	if b == nil || len(b.List) != 1 {
		return nil
	}
	return b.List[0]
}
