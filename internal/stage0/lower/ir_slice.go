package lower

// IR builder: a slice expression (FLIP F7 GP, "expression
// *syntax.SliceExpr"). See ir.go.
//
// x[lo:hi] and x[lo:hi:max] of a slice are Go's own slice expression, as
// the emitter writes it (expr.go, sliceExpr): the IR's "slice" kind, X
// the operand and Args the indices, a missing low index nil
// (ergoir_slice.go). A two-index cut of a slice carries len(x) as its
// full-slice max (and high, when missing), so Go checks hi <= len(x),
// never against spare capacity (types.md, Bindings: Slice bounds), and a
// subject that is no local is bound to a temporary so it is evaluated
// once. The operand and the indices run in source order (ir_order.go),
// and Go checks the bounds at the expression's position. The value rule's
// copy of the result is expr's, as for any value.
//
// x[lo:hi] of a string (or a named type over one) is the same kind, Go's
// substring, which the decoder takes (ergoir_slice.go; PORT-SLICE). The
// emitter's proved-bounds forms (rt.StringAt, rt.StringN) read the
// bounds facts its own walk gathers, which the IR has not: its substring
// is the checked one, as its string index is.
//
// x[lo:hi] and x[lo:hi:max] of an array are the same kind too, a slice of
// the array's element type. Go slices an addressable array only (types.md,
// Arrays 4), so an operand that is no place (a call's result, a literal)
// goes to a temporary first, after the operands run, as the emitter's
// spill does.

import (
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// sliceOperands lowers the operands of a slice cut in source order
// (ir_order.go inOrder), binding the subject to a temporary unless it is a
// local and no later bound runs statements: the full slice reads the
// subject again for len(s), so the subject is evaluated once and len(s)
// reads the same slice header as the cut.
func (b *irBuilder) sliceOperands(list []syntax.Expr) []*irExpr {
	pres := make([][]*irStmt, len(list))
	vals := make([]*irExpr, len(list))
	for i, a := range list {
		pres[i], vals[i] = b.collect(func() ([]*irStmt, *irExpr) { return nil, b.expr(a) })
	}
	var pre []*irStmt
	for i, a := range list {
		pre = append(pre, pres[i]...)
		later, branch := false, false
		for k := i + 1; k < len(list); k++ {
			later = later || len(pres[k]) > 0
			branch = branch || isBranch(list[k])
		}
		spill := i == 0 && (vals[i].K != "local" || later) ||
			i > 0 && later && vals[i].K != "const" && (vals[i].K != "local" || branch)
		if spill {
			p := vals[i].Pos
			t := b.temp("arg", b.goType(b.operandType(a), a), p)
			pre = append(pre, &irStmt{K: "def", Pos: p, Local: t, X: vals[i]})
			vals[i] = &irExpr{K: "local", Pos: p, I: t}
		}
	}
	b.runFirst(pre)
	return vals
}

// sliceOf is the slice expression x of a slice or a string.
func (b *irBuilder) sliceOf(x *syntax.SliceExpr, p irPos) *irExpr {
	if e, ok := b.uncheckedCut(x, p); ok { // ir_bounds.go
		return e
	}
	array := false
	switch t := underEqual(b.l.info.Types[x.X]).(type) {
	case *check.Slice:
	case *check.Array:
		array = true
	case *check.Basic:
		if t.Kind != check.String || x.Slice3 {
			irNo("expression %T", x)
		}
	default:
		irNo("expression %T", x)
	}
	idx := []syntax.Expr{x.Low, x.High}
	if x.Slice3 {
		idx = append(idx, x.Max)
	}
	list := []syntax.Expr{x.X}
	for _, e := range idx {
		if e != nil {
			list = append(list, e)
		}
	}
	if b.fc.sliceCutLen(x) {
		vals := b.sliceOperands(list)
		lenOf := func() *irExpr {
			sc := *vals[0]
			return &irExpr{K: "len", Pos: p, X: &sc}
		}
		s := &irExpr{K: "slice", Pos: p, X: vals[0], Args: make([]*irExpr, 3)}
		k := 1
		if x.Low != nil {
			s.Args[0] = vals[k]
			k++
		}
		if x.High != nil {
			s.Args[1] = vals[k]
			k++
		} else {
			s.Args[1] = lenOf()
		}
		s.Args[2] = lenOf()
		return s
	}
	vals := b.inOrder(list) // ir_order.go
	if array && vals[0].K != "local" && !b.fc.isPlace(unparen(x.X)) {
		v := b.temp("arr", b.goType(b.l.info.Types[x.X], x.X), p)
		b.runFirst([]*irStmt{{K: "def", Pos: p, Local: v, X: vals[0]}})
		vals[0] = &irExpr{K: "local", Pos: p, I: v}
	}
	s := &irExpr{K: "slice", Pos: p, X: vals[0], Args: make([]*irExpr, len(idx))}
	k := 1
	for i, e := range idx {
		if e != nil {
			s.Args[i] = vals[k]
			k++
		}
	}
	return s
}
