package lower

// IR builder: an if chain on one value as one switch (IR-FORMS IRF-1c). A
// row's view reads its kind and then tests it once per variant:
//
//	let k = t.kind[dense.Index(id)]
//	if k == KIdent { return NameOf(t, id) }
//	if k == KBasicLit { return BasicLitOf(t, id) }
//	…
//
// As ifs, the kind is compared once per test until one holds: half the
// chain on average, 30 compares for compiler/syntax's 60-kind ViewOf. As
// one Go switch on the kind, the Go compiler dispatches with a jump table
// or a binary search.
//
// A run of statements is a chain when each is an `if x == C { … }` (or
// `C == x`) with no else, x is one immutable local of an integer or string
// type, each C is a constant, and no two C are equal. x cannot change
// between the tests, so at most one test holds, and the switch runs the
// same body the ifs do, whatever the bodies do: a body that ends normally
// goes on after the switch, as after the ifs. A break in a body names its
// loop (b.switches, ir_stmt.go). The chain stops before a test whose
// constant an earlier one has (Go refuses a duplicate case), at a statement
// of another form, and before the list's last statement (its tail). A
// chain of fewer than ifChainMin tests stays ifs.
//
// The chain is a view's shape for match fusion (ir_forms_match.go,
// fuseBudgetOf) when every body is one `return R` of a variant put into
// the union and the list's tail is one: the fused site is one switch, each
// test's result a jump to the arm its variant reaches, so a match on
// syntax.ViewOf builds no View.
//
// The reference is ifChainLowering "off": the ifs.
//
// Prior art: Go's own compiler builds a switch of integer constants as a
// binary search or a jump table (cmd/compile/internal/walk/switch.go) but
// leaves an if chain as ifs; LLVM's SimplifyCFG turns a chain of
// equality compares on one value into a switch (FoldValueComparisonIntoPredecessors);
// OCaml's and ReScript's pattern compilers build a match on constants as a
// jump table or a binary tree; Erlang's (Elixir's) compiler builds a case
// on atoms or integers as one select_val. Gleam writes ifs and a case as
// the host's switch and leaves the rest to the host.

import (
	"go/constant"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// ifChainLowering is "off" for the reference: an if chain stays ifs.
var ifChainLowering string

// ifChainMin is the fewest tests a chain needs to be a switch: below it,
// the compares cost no more than the switch's dispatch.
const ifChainMin = 4

// chainTest is s as a test of a chain: the local x it compares, the
// constant operand and its value; ok is false for any other statement.
func (b *irBuilder) chainTest(s syntax.Stmt) (x *check.Var, c syntax.Expr, v constant.Value, ok bool) {
	is, isIf := s.(*syntax.IfStmt)
	if !isIf || is.Else != nil || is.Body == nil || len(b.l.info.Releases[s]) > 0 || len(b.l.info.Releases[is.Cond]) > 0 {
		return nil, nil, nil, false
	}
	e, isBin := unparen(is.Cond).(*syntax.BinaryExpr)
	if !isBin || e.Op != syntax.EQL {
		return nil, nil, nil, false
	}
	for _, side := range [2][2]syntax.Expr{{e.X, e.Y}, {e.Y, e.X}} {
		id, isID := unparen(side[0]).(*syntax.Ident)
		if !isID {
			continue
		}
		if _, conv := b.l.info.Implicit[side[0]]; conv {
			continue
		}
		w, isVar := b.l.info.Uses[id].(*check.Var)
		if !isVar || w.Mut() || !chainable(w.Type) {
			continue
		}
		if _, local := b.locals[w]; !local {
			continue
		}
		cv := b.l.info.Values[side[1]]
		if cv == nil || cv.Kind() == constant.Unknown {
			continue
		}
		return w, side[1], cv, true
	}
	return nil, nil, nil, false
}

// chainable reports a type whose == a Go switch case tests: an integer or
// a string, or a named one of those (no float: -0 and NaN).
func chainable(t check.Type) bool {
	if n, ok := t.(*check.Named); ok {
		t = n.Underlying()
	}
	bt, ok := t.(*check.Basic)
	return ok && (isInteger(bt) || bt.Kind == check.String)
}

// ifChain is the number of statements of list, from its first, that are a
// chain on one local (0 when fewer than ifChainMin); the list's last
// statement is never in it.
func (b *irBuilder) ifChain(list []syntax.Stmt) int {
	if ifChainLowering == "off" || len(list) <= ifChainMin {
		return 0
	}
	x, _, v, ok := b.chainTest(list[0])
	if !ok {
		return 0
	}
	seen := map[string]bool{caseKey(x.Type, v): true}
	n := 1
	for n < len(list)-1 {
		y, _, w, ok := b.chainTest(list[n])
		if !ok || y != x || seen[caseKey(x.Type, w)] {
			break
		}
		seen[caseKey(x.Type, w)] = true
		n++
	}
	if n < ifChainMin {
		return 0
	}
	return n
}

// chainStmt is the chain list (ifChain's) as one switch on its local.
func (b *irBuilder) chainStmt(list []syntax.Stmt) *irStmt {
	first, last := list[0].(*syntax.IfStmt), list[len(list)-1].(*syntax.IfStmt)
	x, _, _, _ := b.chainTest(first)
	p := b.pos(first, first.Pos())
	sw := &irStmt{K: "switch", Pos: p, End: b.pos(last.Body, last.Body.Rbrace), X: &irExpr{K: "local", Pos: p, I: b.locals[x]}}
	b.switches++
	defer func() { b.switches-- }()
	for _, s := range list {
		is := s.(*syntax.IfStmt)
		_, c, v, _ := b.chainTest(is)
		cp := b.pos(is, is.Pos())
		cs := &irCase{Pos: cp, Vals: []*irExpr{b.constant(x.Type, v, c, cp)}}
		cs.Body = b.scoped(is.Body, b.tailTo(is.Body.List, false, nil), b.pos(is.Body, is.Body.Rbrace)) // ir_own.go
		sw.Cases = append(sw.Cases, cs)
	}
	sw.ElsePos = sw.End
	return sw
}

// chainView reports list (a callee's body after its lets) as a view's
// shape for fusion: a chain whose every test's body is one `return R`, then
// a tail R, each R a variant put into the result's union.
func (b *irBuilder) chainView(info *check.Info, list []syntax.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	saved := b.l.info
	b.l.info = info
	defer func() { b.l.info = saved }()
	n := b.chainTestsOf(list)
	if n == 0 || n != len(list)-1 {
		return false
	}
	result := func(x syntax.Expr) bool {
		conv, ok := info.Implicit[x]
		return ok && conv.Kind == check.ConvVariant
	}
	for _, s := range list[:n] {
		body := s.(*syntax.IfStmt).Body.List
		if len(body) != 1 {
			return false
		}
		r, ok := body[0].(*syntax.ReturnStmt)
		if !ok || len(r.Results) != 1 || !result(r.Results[0]) {
			return false
		}
	}
	e, ok := list[n].(*syntax.ExprStmt)
	return ok && result(e.X)
}

// chainTestsOf is ifChain for a callee's body, whose locals are not bound
// yet: the tests compare one let or parameter.
func (b *irBuilder) chainTestsOf(list []syntax.Stmt) int {
	saved := b.locals
	b.locals = map[*check.Var]int{}
	defer func() { b.locals = saved }()
	syntax.Inspect(list[0], func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok {
			if w, ok := b.l.info.Uses[id].(*check.Var); ok {
				b.locals[w] = -1
			}
		}
		return true
	})
	return b.ifChain(list)
}
