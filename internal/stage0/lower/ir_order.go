package lower

// IR builder: operands that run statements inside an expression, in a
// condition and in a range (FLIP F7 GP, the G2 operation-call families).
// See ir.go.
//
// The emitter writes each call of an expression as a statement before
// the expression, in source order, and spills an earlier operand to a
// temporary when a later one writes statements (expr.go operands,
// elements, binary; interp.go). The IR builder does the same. A value
// (value) collects the statements its operands run first (pending); each
// operand list goes through inOrder, which spills as operands does; and a
// && or || whose right operand runs statements becomes the emitter's
// temporary and if (shortCircuit).

import (
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// collect runs f with a fresh pending list: the statements the
// expression's operands run first come before f's own (a call's operands,
// then the call).
func (b *irBuilder) collect(f func() ([]*irStmt, *irExpr)) ([]*irStmt, *irExpr) {
	var pend []*irStmt
	saved := b.pending
	b.pending = &pend
	defer func() { b.pending = saved }()
	pre, e := f()
	return append(pend, pre...), e
}

// runFirst queues pre to run before the expression being built. Where no
// value collects statements, the body keeps its source body.
func (b *irBuilder) runFirst(pre []*irStmt) {
	if len(pre) == 0 {
		return
	}
	if b.pending == nil {
		irNo("operation call inside an expression")
	}
	*b.pending = append(*b.pending, pre...)
}

// inOrder is the operands of list, left to right, each after its implicit
// conversion (expr): their statements run first, in order, with an earlier
// operand spilled when a later one runs statements (ordered).
func (b *irBuilder) inOrder(list []syntax.Expr) []*irExpr {
	pres := make([][]*irStmt, len(list))
	vals := make([]*irExpr, len(list))
	for i, a := range list {
		pres[i], vals[i] = b.collect(func() ([]*irStmt, *irExpr) { return nil, b.expr(a) })
	}
	b.runFirst(b.ordered(list, pres, vals))
	return vals
}

// ordered (operands' too, ir_fail.go) joins the statements of operands built apart (pres, their
// values vals) in source order: an operand before one that runs
// statements is spilled to a temporary, so it is evaluated first (the
// emitter's operands). A constant needs no spill, nor a local unless a
// later operand is an if or a match, whose arm may assign it (isBranch).
//
// Go calls the functions of an expression in order, but leaves open
// whether a variable is read before or after a call beside it (Go
// specification, Order of evaluation). Ergo reads it at its place
// (docs/spec/grammar.md, Expressions 12). So an operand that reads a place
// other code can write (opReads) is spilled too when a later operand runs
// statements or makes a call that can write (opWrites); and a spilled
// operand's value runs as a statement, so each earlier operand that makes
// a call or may stop the program is spilled before it (opRuns).
func (b *irBuilder) ordered(list []syntax.Expr, pres [][]*irStmt, vals []*irExpr) []*irStmt {
	spill := make([]bool, len(list))
	later, branch, writes, spilled := false, false, false, false
	for i := len(list) - 1; i >= 0; i-- {
		v := vals[i]
		spill[i] = v.K != "const" && (later && (v.K != "local" || branch) ||
			writes && b.opReads(list[i], v) ||
			spilled && opRuns(v))
		later = later || len(pres[i]) > 0
		branch = branch || isBranch(list[i])
		writes = writes || len(pres[i]) > 0 || b.opWrites(v)
		spilled = spilled || spill[i]
	}
	var pre []*irStmt
	for i, a := range list {
		pre = append(pre, pres[i]...)
		if !spill[i] {
			continue
		}
		p := vals[i].Pos
		// The temporary has the operand's type after its implicit
		// conversion, which operand applied.
		typ := b.operandType(a)
		if a == b.raw {
			typ = b.l.info.Types[a] // no conversion was applied (ir_union.go)
		}
		t := b.temp("arg", b.goType(typ, a), p)
		pre = append(pre, &irStmt{K: "def", Pos: p, Local: t, X: vals[i]})
		vals[i] = &irExpr{K: "local", Pos: p, I: t}
	}
	return pre
}

// opWrites reports that evaluating e may write a place an earlier operand
// reads: it makes a call that is not known to write nothing. A pure call
// (markPure) of parameters of basic types reaches no place. A function
// literal only made does not run.
func (b *irBuilder) opWrites(e *irExpr) bool {
	return opAny(e, func(e *irExpr) bool {
		switch e.K {
		case "call", "pcall":
			if e.C == nil {
				return true
			}
			for _, prm := range e.C.fn.Sig.Params {
				if !irMemoBasic(prm.Type) { // ir_memo.go
					return true
				}
			}
			return false
		case "vcall", "mcall":
			return !e.Narrow
		case "builtin":
			return e.Name == "clear" || e.Name == "copy" || e.Name == "delete"
		}
		return false
	})
}

// opRuns reports that evaluating e shows when it happens: it makes a call,
// or may stop the program (a division, a type assertion).
func opRuns(e *irExpr) bool {
	return opAny(e, func(e *irExpr) bool {
		switch e.K {
		case "call", "pcall", "vcall":
			return true
		case "mcall":
			return !e.Narrow
		case "bin":
			return e.Op == "/" || e.Op == "%"
		case "builtin", "assert":
			return true
		}
		return false
	})
}

// opAny reports that f holds of e or of an expression inside it, outside
// a function literal's body.
func opAny(e *irExpr, f func(*irExpr) bool) bool {
	if e == nil || e.K == "func" {
		return false
	}
	if f(e) || opAny(e.X, f) || opAny(e.Y, f) {
		return true
	}
	is := func(e *irExpr) bool { return opAny(e, f) }
	return slices.ContainsFunc(e.Args, is) || slices.ContainsFunc(e.Elems, is)
}

// opReads reports that e, the value of the operand x, reads a place that a
// call after it can write: an element, a pointer's target, a part of
// anything but a local record, a Map's entries, or a local other code can
// write (opShared). A call in e is not such a read: Go runs the calls of
// an expression in order, and a call's operands before it. Nor is a
// function literal, or the address of a local or of its field.
func (b *irBuilder) opReads(x syntax.Expr, e *irExpr) bool {
	// The variable of each local x names; one it reads by another road (a
	// law's operand, ir_rewrite.go) is taken as shared.
	vars, unknown := map[int]*check.Var{}, false
	syntax.Inspect(x, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok {
			if v, ok := b.l.info.Uses[id].(*check.Var); ok {
				if i, ok := b.locals[v]; ok {
					vars[i] = v
				} else if _, bound := b.lawArgs[v]; bound {
					unknown = true
				}
			}
		}
		return true
	})
	shared := func(i int) bool { return unknown || vars[i] != nil && b.opShared(vars[i]) }
	// plain reports a local that holds a record, or a slice's or a
	// string's header, itself: neither a pointer nor a Map.
	plain := func(e *irExpr) bool {
		if e == nil || e.K != "local" || vars[e.I] == nil {
			return false
		}
		switch underEqual(vars[e.I].Type).(type) {
		case *check.Pointer, *check.Map:
			return false
		}
		at := e.I - (b.next - len(b.fn.Locals)) // after the parameters' slots
		return at < 0 || !strings.HasPrefix(b.fn.Locals[at].Type, "*")
	}
	var reads func(e *irExpr) bool
	reads = func(e *irExpr) bool {
		if e == nil {
			return false
		}
		switch e.K {
		case "local":
			return shared(e.I)
		case "call", "pcall", "vcall", "func", "const", "nil", "zero":
			return false
		case "mcall":
			return e.Narrow && reads(e.X)
		case "index", "deref", "global", "append", "builtin":
			return true
		case "field", "len":
			return !plain(e.X) || reads(e.X)
		case "conv":
			// string(xs) reads the elements of xs.
			if plain(e.X) {
				if _, ok := underEqual(vars[e.X.I].Type).(*check.Slice); ok {
					return true
				}
			}
		case "addr":
			at := e.X
			if at != nil && at.K == "field" {
				at = at.X
			}
			if at != nil && at.K == "local" {
				return false
			}
		}
		return reads(e.X) || reads(e.Y) || slices.ContainsFunc(e.Args, reads) || slices.ContainsFunc(e.Elems, reads)
	}
	return reads(e)
}

// opShared reports a local that code outside its own frame can write: a
// let mut that is borrowed or written in part (writtenInPlace), or that a
// function literal assigns. A body whose value walk is not at hand (a
// law's, a test's) takes each let mut as one.
func (b *irBuilder) opShared(v *check.Var) bool {
	if !v.Mut() {
		return false
	}
	if b.decl == nil || b.l.writtenInPlace(v) { // inplace.go
		return true
	}
	w := b.l.valueFacts().roots[b.decl]
	if w == nil || w.vars[v] == nil {
		return true
	}
	return slices.ContainsFunc(w.vars[v].occs, func(o *vocc) bool {
		return o.kind == occWrite && o.frame != w.vars[v].frame
	})
}

// binaryOf is the binary expression x: its operands in order, or for a
// && or || whose right operand runs statements, the emitter's temporary
// (binary): r := X; if r (or !r) { Y's statements; r = Y }.
func (b *irBuilder) binaryOf(x *syntax.BinaryExpr, op string) *irExpr {
	p := b.pos(x, x.OpPos)
	if op != "&&" && op != "||" {
		xs := b.inOrder([]syntax.Expr{x.X, x.Y})
		return b.rounded(x, x, b.l.info.Types[x], &irExpr{K: "bin", Pos: p, Op: op, X: xs[0], Y: xs[1]}) // ir_float.go
	}
	l := b.expr(x.X)
	pre, r := b.collect(func() ([]*irStmt, *irExpr) { return nil, b.expr(x.Y) })
	if len(pre) == 0 {
		return &irExpr{K: "bin", Pos: p, Op: op, X: l, Y: r}
	}
	t := b.temp("b", b.goType(b.l.info.Types[x], x), p)
	test := &irExpr{K: "local", Pos: p, I: t}
	if op == "||" {
		test = &irExpr{K: "un", Pos: p, Op: "!", X: test}
	}
	then := append(pre, &irStmt{K: "set", Pos: p, Local: t, X: r})
	b.runFirst([]*irStmt{
		{K: "def", Pos: p, Local: t, X: l},
		{K: "if", Pos: p, End: past(p, pre), X: test, Then: then},
	})
	return &irExpr{K: "local", Pos: p, I: t}
}

// condOf is a condition and the statements it runs first.
func (b *irBuilder) condOf(x syntax.Expr) (pre []*irStmt, cond *irExpr) {
	b.part(func() { pre, cond = b.value(x) })
	return pre, cond
}

// ifStmts is the if s after the statements its condition runs first; an
// else-if's run inside the else block (ifStmt).
func (b *irBuilder) ifStmts(s *syntax.IfStmt, ret bool, to *yieldTo) []*irStmt {
	pre, cond := b.condOf(s.Cond)
	st := b.ifWith(s, cond, ret, to)
	st.Pos = past(st.Pos, pre) // ir_match.go: DWARF scope positions must not decrease
	return append(pre, st)
}

// whileStmt is the loop s. A condition that runs statements runs them at
// the top of each iteration, as the emitter's loop does:
//
//	for { pre; if !cond { break }; body }
//
// A continue reaches the top, so it runs them again.
func (b *irBuilder) whileStmt(s *syntax.ForStmt) []*irStmt {
	var pre []*irStmt
	var cond *irExpr
	if s.Cond != nil {
		pre, cond = b.condOf(s.Cond)
	}
	loop := &irStmt{K: "while", Pos: b.pos(s, s.Pos()), X: cond, End: b.pos(s.Body, s.Body.Rbrace)}
	// The condition's facts hold in the body (bounds.go; ir_bounds.go);
	// the loop's head killed what the body writes (stmt).
	mark := b.fc.factMark()
	if s.Cond != nil {
		b.fc.assume(s.Cond)
	}
	ctr := b.loopBody(loop, s, s.Body) // ir_stmt.go
	b.fc.factReset(mark)
	if len(pre) > 0 {
		p := past(b.pos(s.Cond, s.Cond.Pos()), pre)
		loop.X = nil
		exit := &irStmt{K: "if", Pos: p, End: p, X: &irExpr{K: "un", Pos: p, Op: "!", X: cond}, Then: []*irStmt{{K: "break", Pos: p}}}
		loop.Body = append(append(pre, exit), loop.Body...)
	}
	return append(ctr, loop)
}

// rangeValue is a range's domain and the statements it runs first, before
// the loop: Go evaluates the domain once.
func (b *irBuilder) rangeValue(x syntax.Expr) (pre []*irStmt, e *irExpr) {
	b.part(func() { pre, e = b.value(x) })
	return pre, e
}
