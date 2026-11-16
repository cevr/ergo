package lower

// IR builder: an array literal and a conversion to a type defined over a
// function type (FLIP F7 lane B). See ir.go.
//
//   - [N]T{…} and a literal of a type defined over an array (Point{…}) is
//     the IR's "lit" of every element in order, or of none for the zero
//     value, as the emitter's composite writes it (types.md, Arrays 2). An
//     array whose default is not Go's zero (it holds a Map) keeps the
//     source body.
//   - Seq[T](f), a function value converted to a type defined over its
//     function type, is the IR's "conv": Go's conversion between identical
//     underlying types, as the emitter writes target(arg).

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// arrayLit is the elements of x, a literal of the array type a.
func (b *irBuilder) arrayLit(x *syntax.CompositeLit, a *check.Array) []*irExpr {
	if len(x.Elts) == 0 {
		if b.l.holdsMap(a) {
			irNo("array literal with a default of its own")
		}
		return nil
	}
	elems := make([]*irExpr, 0, len(x.Elts))
	for _, e := range x.Elts {
		if _, kv := e.(*syntax.KeyValueExpr); kv {
			irNo("keyed array literal")
		}
		elems = append(elems, b.expr(e))
	}
	return elems
}

// funcConversion is x, T(v), when T and v's type are function types, or
// types defined over one, of the one Go shape; ok is false for any other
// conversion.
func (b *irBuilder) funcConversion(x *syntax.CallExpr, c *check.Call, p irPos) ([]*irStmt, *irExpr, bool) {
	fs, ts := definedSig(b.l.info.Types[x.Args[0]]), definedSig(c.Type) // ir_closure.go
	if fs == nil || ts == nil {
		return nil, nil, false
	}
	if b.goType(fs, x) != b.goType(ts, x) {
		irNo("conversion between function types of other shapes")
	}
	to := b.goType(c.Type, x)
	pre, v := b.value(x.Args[0])
	return pre, &irExpr{K: "conv", Pos: p, T: to, X: v}, true
}
