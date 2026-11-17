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
// s[lo:hi] of a string, or of a named type over one (std fs.Text), is
// the same kind (FLIP F4): Go's sub-string, by byte offset, checked at the
// expression's position, which is the emitter's form for a cut it does not
// prove in range. A cut the bounds facts prove is the emitter's unchecked
// rt.StringAt or rt.StringN, on IR too (FLIP F5, ir_bounds.go). An array,
// which Go slices only as a place, keeps its reason.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// sliceOf is the slice expression x of a slice or a string.
func (b *irBuilder) sliceOf(x *syntax.SliceExpr, p irPos) *irExpr {
	t := b.l.info.Types[x.X]
	if _, ok := underEqual(t).(*check.Slice); !ok {
		if bt := b.scalarBasic(t); bt == nil || bt.Kind != check.String || x.Slice3 {
			irNo("expression %T", x)
		}
		if e := b.provedCutIR(x, p); e != nil {
			return e // ir_bounds.go
		}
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
