package lower

// IR builder: a slice expression (FLIP F7 GP, "expression
// *syntax.SliceExpr"). See ir.go.
//
// x[lo:hi] and x[lo:hi:max] of a slice are Go's own slice expression, as
// the emitter writes it (expr.go, sliceExpr): the IR's "slice" kind, X
// the operand and Args the indices, a missing low index nil
// (ergoir_slice.go). A two-index cut of a slice with a written high bound
// is a call of runtime/rt.SliceCut (expr.go, sliceExpr), so Go checks
// hi <= len(x), never against spare capacity (types.md, Bindings: Slice
// bounds), and a valid cut keeps Go's capacity. The operand and the
// indices run in source order (ir_order.go), and Go checks the bounds at
// the expression's position. The value rule's copy of the result is
// expr's, as for any value.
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
	vals := b.inOrder(list) // ir_order.go
	if b.fc.sliceCutLen(x) {
		low := &irExpr{K: "const", Pos: p, T: "int", V: "0"}
		if x.Low != nil {
			low = vals[1]
		}
		t := b.l.info.Types[x.X]
		sl := underEqual(t).(*check.Slice)
		v := b.goType(t, x.X) + ", " + b.goType(sl.Elem, x.X)
		b.keepImport("var _ = " + b.l.taskPkg() + ".SliceCut[[]any, any]")
		// SliceCut takes int bounds, and Go's own cut takes a bound of any
		// integer type (types.md, Bindings: Slice bounds): a bound that is
		// not int converts.
		high := vals[len(vals)-1]
		if x.Low != nil && !isInt(b.l.info.Types[x.Low]) {
			low = &irExpr{K: "conv", Pos: low.Pos, T: "int", X: low}
		}
		if !isInt(b.l.info.Types[x.High]) {
			high = &irExpr{K: "conv", Pos: high.Pos, T: "int", X: high}
		}
		return &irExpr{K: "pcall", Pos: p, T: taskImport, Name: "SliceCut", V: v, Args: []*irExpr{vals[0], low, high}}
	}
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
