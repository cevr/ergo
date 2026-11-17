package lower

// IR builder: a slice expression (FLIP F7 GP, "expression
// *syntax.SliceExpr"). See ir.go.
//
// x[lo:hi] and x[lo:hi:max] of a slice are Go's own slice expression, as
// the emitter writes it (expr.go, sliceExpr): the IR's "slice" kind, X
// the operand and Args the indices, a missing low or high index nil
// (ergoir_slice.go). The operand and the indices run in source order
// (ir_order.go), and Go checks the bounds at the expression's position.
// The value rule's copy of the result is expr's, as for any value.
//
// A string keeps its reason until its proved-bounds forms (rt.StringAt,
// rt.StringN) are built on the same kind (IR2's F4); an array, which Go
// slices only as a place, keeps it too.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// sliceOf is the slice expression x of a slice.
func (b *irBuilder) sliceOf(x *syntax.SliceExpr, p irPos) *irExpr {
	if _, ok := underEqual(b.l.info.Types[x.X]).(*check.Slice); !ok {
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
	vals := b.inOrder(list) // ir_order.go
	if (x.High != nil || x.Max != nil) && vals[0].K != "local" {
		// The bound checks read the operand's length (sliceBound): it is
		// read once, into a temporary, before the indices, as Go reads it.
		t := b.temp("xs", b.goType(b.l.info.Types[x.X], x.X), p)
		b.runFirst([]*irStmt{{K: "def", Pos: p, Local: t, X: vals[0]}})
		vals[0] = &irExpr{K: "local", Pos: p, I: t}
	}
	s := &irExpr{K: "slice", Pos: p, X: vals[0], Args: make([]*irExpr, len(idx))}
	k := 1
	for i, e := range idx {
		if e != nil {
			s.Args[i] = vals[k]
			if i > 0 {
				s.Args[i] = b.sliceBound(x, e, vals[0], vals[k], p)
			}
			k++
		}
	}
	return s
}

// sliceBound is v, the high or max bound e of the slice expression x,
// checked against the length of xs, x's operand (a local): Ergo bounds a
// slice by its length, where Go bounds it by its capacity (SLICE-LEN,
// runtime/v1 slicelen.go). A bound that is len of the operand itself, or
// one the bounds facts prove (the emitter's boundInLen), is left as is.
func (b *irBuilder) sliceBound(x *syntax.SliceExpr, e syntax.Expr, xs, v *irExpr, p irPos) *irExpr {
	if b.fc.boundInLen(x, e) {
		return v
	}
	b.keepImport("var _ = " + b.l.rt() + ".SliceBound")
	n := &irExpr{K: "len", Pos: p, X: xs}
	return &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "SliceBound", Args: []*irExpr{v, n}}
}
