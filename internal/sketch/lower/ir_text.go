package lower

// IR builder: interpolated strings. See ir.go.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// text is the interpolated string x: its literal segments and the text of
// each value, joined by +, as the emitter's interpolated writes it; a
// composite value's text is its literal (literalOf, DTF1). A
// value's text is the emitter's rule (funcCtx.text): a string itself, a
// duration its String, a bool strconv.FormatBool, an integer FormatInt or
// FormatUint, a float FormatFloat(v, 'g', -1, bits). The emitter appends a
// number into a stack buffer when the string holds a literal segment;
// FormatInt writes the same text (one allocation more).
func (b *irBuilder) text(x *syntax.InterpolatedString, p irPos) *irExpr {
	if len(x.Texts) != len(x.Exprs)+1 {
		irNo("interpolated string form")
	}
	for _, e := range x.Exprs {
		if !literalInterpolated(b.l.info.Types[e]) {
			b.textType(e)
		}
	}
	vals := b.inOrder(x.Exprs) // ir_order.go: the values in order, as interp.go spills them
	var parts []*irExpr
	for i, seg := range x.Texts {
		if s := b.fc.segment(seg, i == 0, i == len(x.Texts)-1); s != "" {
			parts = append(parts, &irExpr{K: "const", Pos: b.pos(seg, seg.Pos()), T: "string", V: irString(s)})
		}
		if i < len(x.Exprs) {
			if t := b.l.info.Types[x.Exprs[i]]; literalInterpolated(t) {
				// A composite is its literal (ir_literal.go, DTF1).
				parts = append(parts, b.literalOf(t, vals[i], x.Exprs[i], vals[i].Pos))
				continue
			}
			parts = append(parts, b.textOf(x.Exprs[i], vals[i]))
		}
	}
	if len(parts) == 0 {
		return &irExpr{K: "const", Pos: p, T: "string", V: ""}
	}
	out := parts[0]
	for _, e := range parts[1:] {
		out = &irExpr{K: "bin", Pos: p, Op: "+", X: out, Y: e}
	}
	return out
}

// textType is the basic type of the interpolated value x, which its text
// takes.
func (b *irBuilder) textType(x syntax.Expr) *check.Basic {
	t := b.l.info.Types[x]
	b.goType(t, x)
	// A named scalar's text is its basic type's, through a Go conversion
	// (ir_union.go's scalarBasic; the emitter's text, as).
	bt := b.scalarBasic(t)
	if bt == nil {
		irNo("interpolated value of type %s", t)
	}
	if basicOf(t) == nil && bt.Kind == check.Duration {
		irNo("interpolated named duration")
	}
	return bt
}

// textOf is the text of the interpolated value x, whose IR is v.
func (b *irBuilder) textOf(x syntax.Expr, v *irExpr) *irExpr {
	bt := b.textType(x)
	named := basicOf(b.l.info.Types[x]) == nil
	p := v.Pos
	as := func(goType string) *irExpr {
		if !named && bt.Name == goType {
			return v
		}
		return &irExpr{K: "conv", Pos: p, T: goType, X: v}
	}
	strconvCall := func(name string, args ...*irExpr) *irExpr {
		sc := b.l.strconvPkg()
		b.keepImport("var _ = " + sc + ".Itoa")
		return &irExpr{K: "pcall", Pos: p, T: "strconv", Name: name, Args: args}
	}
	ten := &irExpr{K: "const", Pos: p, T: "int", V: "10"}
	switch {
	case bt.Kind == check.String:
		return as("string")
	case bt.Kind == check.Duration:
		// Duration's String is its %v text (1h0m0s).
		return &irExpr{K: "mcall", Pos: p, Name: "String", X: v}
	case bt.Kind == check.Bool:
		return strconvCall("FormatBool", as("bool"))
	case bt.Kind >= check.Int && bt.Kind <= check.Int64:
		return strconvCall("FormatInt", as("int64"), ten)
	case bt.Kind >= check.Uint && bt.Kind <= check.Uint64:
		return strconvCall("FormatUint", as("uint64"), ten)
	case bt.Kind == check.Float32, bt.Kind == check.Float64:
		bits := "64"
		if bt.Kind == check.Float32 {
			bits = "32"
		}
		g := &irExpr{K: "const", Pos: p, T: "uint8", V: "103"} // 'g'
		prec := &irExpr{K: "const", Pos: p, T: "int", V: "-1"}
		return strconvCall("FormatFloat", as("float64"), g, prec, &irExpr{K: "const", Pos: p, T: "int", V: bits})
	}
	irNo("interpolated value of type %s", b.l.info.Types[x])
	return nil
}
