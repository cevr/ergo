package lower

// IR builder: a for over a view's Seq is the plain loop the view wraps
// (SEQ-COST). See ir_stmt.go's RangeStmt case.
//
// A view is a function of one parameter p whose whole body is a Seq of one
// plain loop over p that yields one of the loop's bindings and stops when
// yield says so:
//
//	func F(p P) Seq[T] {
//		Seq[T](func(yield func(v T) bool) {
//			for x in p { if !yield(x) { return } }       // or: for k, _ in p
//		})
//	}
//
// std's slices.Values, maps.Values and maps.Keys are views, and so is any
// function of that body in any module: the rule reads the callee's
// checked body, never its name (NORTH_STAR.md, std gets no special
// treatment). So `for v in F(e) { body }` is the view's loop over e with
// the yield inlined: `for v in e { body }`, binding the slot the view's
// loop yields (the element or value, or the index or key). A break is the
// yield's false, and a return leaves the caller as Go's range-over-func
// returns. e is evaluated once, before the loop, as the call evaluated
// it; the Seq captured that value, and the plain loop ranges over the same
// value (a Map or a slice the body writes is the plain loop's case, which
// its own lowering keeps). The view's polls become the loop's back-edge
// poll, so interruption is still seen once per element.
//
// Without the rule, a Seq loop has no IR form and its whole function keeps
// its source body: the Seq is a closure, called once per element through
// Go's range-over-func with a second closure for the yield (measured:
// 16.04 instructions per element against the plain loop's 7.01).
//
// The reference is seqViewLowering "seq" (a test, or a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.seqViewLowering=seq):
// a for over a view's Seq has no IR form, as before.
//
// Prior art: Go inlines a range-over-func's iterator and its yield when
// both are small (cmd/compile's rangefunc rewrite plus inlining), so
// `for v := range slices.Values(xs)` costs about a plain range there.
// Rust's `iter()` adapters and Kotlin's inline `forEach` compile to the
// plain loop. Gleam's and Elixir's iterators (Stream) keep a closure call
// per element at run time.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

var seqViewLowering string

// seqView is the plain loop a for over x, a view's Seq, wraps: the
// argument it ranges over, and whether the view yields its loop's
// position slot (a slice's index, a map's key) rather than the element or
// value. ok is false when x is no call of a view.
func (b *irBuilder) seqView(x syntax.Expr) (arg syntax.Expr, pos, ok bool) {
	if seqViewLowering == "seq" {
		return nil, false, false
	}
	call, isCall := unparen(x).(*syntax.CallExpr)
	if !isCall || len(call.Args) != 1 {
		return nil, false, false
	}
	c := b.l.info.Calls[call]
	if c == nil || c.Func == nil {
		return nil, false, false
	}
	pos, ok = viewBody(c.Func)
	return call.Args[0], pos, ok
}

// viewBody reports whether f is a view (the comment above), and whether
// its loop yields the position slot.
func viewBody(f *check.Func) (pos, ok bool) {
	d := f.Decl
	if d == nil || d.Body == nil || f.Pkg == nil || f.Pkg.Info == nil || f.Sig == nil || len(f.Sig.Params) != 1 {
		return false, false
	}
	ps := d.Type.Params
	if ps == nil || len(ps.List) != 1 || len(ps.List[0].Names) != 1 || ps.List[0].Own != nil {
		return false, false // an own parameter moves its argument into the Seq
	}
	info := f.Pkg.Info
	param := info.Defs[ps.List[0].Names[0]] // the declaration's, which an instance's Sig does not share
	tail, isExpr := only(d.Body).(*syntax.ExprStmt)
	if !isExpr {
		return false, false
	}
	conv, isCall := unparen(tail.X).(*syntax.CallExpr)
	if !isCall || len(conv.Args) != 1 {
		return false, false
	}
	if k := info.Calls[conv]; k == nil || k.Kind != check.CallConversion {
		return false, false
	}
	lit, isLit := unparen(conv.Args[0]).(*syntax.FuncLit)
	if !isLit || lit.Type.Params == nil || len(lit.Type.Params.List) != 1 || len(lit.Type.Params.List[0].Names) != 1 {
		return false, false
	}
	yield := info.Defs[lit.Type.Params.List[0].Names[0]]
	r, isRange := only(lit.Body).(*syntax.RangeStmt)
	if !isRange || yield == nil {
		return false, false
	}
	if lp := info.Loops[r]; lp == nil || !goRange(lp.Domain) {
		return false, false
	}
	if p, isName := unparen(r.X).(*syntax.Ident); !isName || param == nil || info.Uses[p] != param {
		return false, false
	}
	// One binding, a name: the slot the loop yields.
	var v *syntax.Ident
	switch {
	case bound(r.Key) && !bound(r.Value):
		v, _ = r.Key.(*syntax.Ident)
		pos = true
	case !bound(r.Key) && bound(r.Value):
		v, _ = r.Value.(*syntax.Ident)
	}
	if v == nil || info.Defs[v] == nil {
		return false, false
	}
	// The loop's body: if !yield(v) { return }.
	stop, isIf := only(r.Body).(*syntax.IfStmt)
	if !isIf || stop.Else != nil {
		return false, false
	}
	if ret, isRet := only(stop.Body).(*syntax.ReturnStmt); !isRet || len(ret.Results) != 0 {
		return false, false
	}
	not, isNot := unparen(stop.Cond).(*syntax.UnaryExpr) // on a bool, only `!`
	if !isNot {
		return false, false
	}
	y, isCall := unparen(not.X).(*syntax.CallExpr)
	if !isCall || len(y.Args) != 1 {
		return false, false
	}
	fn, isName := unparen(y.Fun).(*syntax.Ident)
	a, isArg := unparen(y.Args[0]).(*syntax.Ident)
	if !isName || !isArg || info.Uses[fn] != yield || info.Uses[a] != info.Defs[v] {
		return false, false
	}
	return pos, true
}

// only is the one statement of the block b, or nil.
func only(b *syntax.BlockStmt) syntax.Stmt {
	if b == nil || len(b.List) != 1 {
		return nil
	}
	return b.List[0]
}
