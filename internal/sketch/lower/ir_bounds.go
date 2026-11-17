package lower

// IR builder: the bounds facts (FLIP F5; bounds.go, BCE1). The IR proves an
// index or a cut in range by the emitter's own facts, kept on the same
// funcCtx at the same points of the walk, so a body proves on IR exactly
// the sites it proves as text:
//
//   - an if's condition gives its then branch its facts (the emitter's
//     ifYield), dropped at the branch's end; the else branch gets none;
//   - a loop kills, at its head, the facts over every local its body
//     writes; a while's condition then gives the body its facts (forStmt,
//     rangeStmt);
//   - an assignment kills the facts over the local it writes, after its
//     value (stmt); a let of an int local adds what the facts say of its
//     value (assumeLet);
//   - a function literal starts with none (innerFuncCtx).
//
// A proved site is the emitter's unchecked form, a call of a reviewed body
// of runtime/v1 (unchecked.go): rt.ByteAt for a string's byte, *rt.AddrAt
// for a slice's element, rt.StringN or rt.StringAt for a cut of a string.
// Its fact is exported as the emitter's (indexFact, cutFact). A test build
// and factLowering "checked" keep Go's check (uncheckedOK).
//
// The locals a fact names are the builder's (funcCtx.irVars, set by
// irState.body): a local or parameter the builder declared, which no call
// can write (stable).

import (
	"strconv"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// assuming builds f with the facts cond gives, dropped after it.
func (b *irBuilder) assuming(cond syntax.Expr, f func()) {
	fc := b.fc
	mark := fc.factMark()
	defer fc.factReset(mark)
	fc.assume(cond)
	f()
}

// provedIndexIR is x, an index of a string or a slice local, read
// unchecked when the facts prove it in range, or nil.
func (b *irBuilder) provedIndexIR(x *syntax.IndexExpr, p irPos) *irExpr {
	if !b.fc.provedIndex(x) {
		return nil
	}
	b.fc.indexFact(x) // facts.go
	if !b.fc.uncheckedOK() {
		return nil
	}
	b.l.took("bounds-unchecked")
	args := []*irExpr{b.expr(x.X), b.expr(x.Indices[0])}
	if s, isSlice := b.l.info.Types[x.X].(*check.Slice); isSlice {
		b.keepImport("var _ " + b.l.rt() + ".Site")
		addr := &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "AddrAt", V: b.goType(s.Elem, x), Args: args}
		return &irExpr{K: "deref", Pos: p, X: addr}
	}
	b.keepImport("var _ = " + b.l.rt() + ".ByteAt")
	return &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "ByteAt", Args: args}
}

// provedCutIR is x, a cut s[a:b] of a string local, taken unchecked when
// the facts prove it in range, or nil: rt.StringN when its length is a
// constant (gc knows the result's length), rt.StringAt otherwise.
func (b *irBuilder) provedCutIR(x *syntax.SliceExpr, p irPos) *irExpr {
	if !b.fc.provedSlice(x) {
		return nil
	}
	b.fc.cutFact(x) // facts.go
	if !b.fc.uncheckedOK() {
		return nil
	}
	b.l.took("bounds-unchecked")
	num := func(n int64) *irExpr { return &irExpr{K: "const", Pos: p, T: "int", V: strconv.FormatInt(n, 10)} }
	s := b.expr(x.X)
	if n := b.fc.sliceLen(x); n > 0 {
		b.keepImport("var _ = " + b.l.rt() + ".StringN")
		return &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "StringN", Args: []*irExpr{s, b.expr(x.Low), num(n)}}
	}
	low, high := num(0), &irExpr{K: "len", Pos: p, X: b.expr(x.X)}
	if x.Low != nil {
		low = b.expr(x.Low)
	}
	if x.High != nil {
		high = b.expr(x.High)
	}
	b.keepImport("var _ = " + b.l.rt() + ".StringAt")
	return &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "StringAt", Args: []*irExpr{s, low, high}}
}
