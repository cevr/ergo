package lower

// Law-proved unchecked indexes (LAW-UNSAFE slice 1; owner, LAW-PROVEN
// UNSAFE: "if we can make our laws prove unsafe then it should be
// available userspace as well"). An index xs[j] loads with no bounds
// check, through runtime/v1's reviewed AddrAt, when the run build knows
// 0 <= j < len(xs) from two facts that are proved, never assumed:
//
//   - xs is of a refined slice type whose where bounds its length from
//     below, `type Table []int where len(it) == 64`: every value of the
//     type has such a length (types.md, Refinements 6 to 8);
//   - j is of a refined integer type within [0, L) for that bound L, or
//     j is a let, never reassigned, of a call f(a…) of a pure function
//     whose range law, `law N(p…) { lo <= f(p…) && f(p…) < hi }` with
//     0 <= lo and hi <= L, the ledger holds proved and current (a listed
//     run over every value of its parameters; types.md, Refinements 9).
//
// The law is recognised by its shape (one call of one pure function on
// the law's parameters, in order, of the function's own parameter types,
// compared with two constants), never by a name or a package: a user's
// law reaches the unchecked load exactly as std's would (STD-NOPRIV), and
// its evidence comes from its module's ledger, the one evidenceFor
// chooses. A tested law, a missing or stale entry, and a test build keep
// Go's checked index. The admission is bounds-unchecked's (shortcuts.go,
// uncheckedOK), so factLowering "checked" is the reference.
//
// Prior art: SPARK removes a run-time check only where GNATprove proves
// it; Rust's get_unchecked is justified by a comment, here by a law that
// ran over every value. Go's prove pass removes the check of t[x&63] on a
// [64]T and of a dominated compare, but sees neither a type's length nor
// a function's range. Gleam and Elixir have no unchecked read on the BEAM;
// ReScript's Array.getUnsafe and OCaml's -unsafe trust the programmer.

import (
	"go/constant"
	"math/big"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// rangeLaw is a law that bounds a function's result: lo <= f(p…) < hi
// for every value of f's parameters.
type rangeLaw struct {
	law    *check.Law
	fn     *check.Func
	lo, hi *big.Int // hi is exclusive
}

// rangeLawOf is law's range form, when law is a top-level law whose body
// is one condition `lo <= f(p…) && f(p…) < hi` (either side may be
// written mirrored, and `<= c` stands for `< c+1`), f is a function of an
// Ergo body, and the two calls pass the law's parameters, in order, which
// have f's parameter types: so the law ranges over every argument f can
// take.
func rangeLawOf(law *check.Law) (rangeLaw, bool) {
	if law.Owner != nil || law.Machine != nil || law.Rewrite != nil || law.Unrun != "" ||
		law.Decl == nil || law.Decl.Body == nil || law.Decl.Derived != nil || law.Decl.Pair != nil ||
		law.Pkg == nil || law.Pkg.Info == nil || len(law.Decl.Body.List) != 1 {
		return rangeLaw{}, false
	}
	es, ok := law.Decl.Body.List[0].(*syntax.ExprStmt)
	if !ok {
		return rangeLaw{}, false
	}
	and, ok := unparen(es.X).(*syntax.BinaryExpr)
	if !ok || and.Op != syntax.LAND {
		return rangeLaw{}, false
	}
	info := law.Pkg.Info
	fl, lo, okl := rangeSide(info, and.X, true)
	fh, hi, okh := rangeSide(info, and.Y, false)
	if !okl || !okh || fl == nil || fl.Func != fh.Func || !lawArgs(info, law, fl.call) || !lawArgs(info, law, fh.call) {
		return rangeLaw{}, false
	}
	f := fl.Func
	if f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || f.Sig == nil || len(f.Sig.Params) != len(law.Params) {
		return rangeLaw{}, false
	}
	for i, p := range f.Sig.Params {
		if !sameScalarType(p.Type, law.Params[i].Type) {
			return rangeLaw{}, false
		}
	}
	return rangeLaw{law: law, fn: f, lo: lo, hi: hi}, true
}

// rangeCall is one call of a range law's condition.
type rangeCall struct {
	*check.Func
	call *syntax.CallExpr
}

// rangeSide reads one side of a range law: `c <= f(…)` or `f(…) >= c` for
// the low bound (low), `f(…) < c`, `f(…) <= c`, `c > f(…)` or `c >= f(…)`
// for the high one, giving the exclusive high bound.
func rangeSide(info *check.Info, e syntax.Expr, low bool) (*rangeCall, *big.Int, bool) {
	cmp, ok := unparen(e).(*syntax.BinaryExpr)
	if !ok {
		return nil, nil, false
	}
	op, call, c := cmp.Op, cmp.Y, cmp.X // c op call
	if _, isCall := unparen(cmp.X).(*syntax.CallExpr); isCall {
		call, c = cmp.X, cmp.Y
		// call op c is c op' call.
		switch op {
		case syntax.LSS:
			op = syntax.GTR
		case syntax.LEQ:
			op = syntax.GEQ
		case syntax.GTR:
			op = syntax.LSS
		case syntax.GEQ:
			op = syntax.LEQ
		default:
			return nil, nil, false
		}
	}
	x, ok := unparen(call).(*syntax.CallExpr)
	if !ok {
		return nil, nil, false
	}
	k, ok := constBig(info, c)
	if !ok {
		return nil, nil, false
	}
	cl := info.Calls[x]
	if cl == nil || cl.Kind != check.CallFunc || cl.Func == nil || cl.Recv != nil || x.Trailing != nil {
		return nil, nil, false
	}
	rc := &rangeCall{Func: cl.Func, call: x}
	switch {
	case low && op == syntax.LEQ: // k <= f
		return rc, k, true
	case low && op == syntax.LSS: // k < f
		return rc, new(big.Int).Add(k, big.NewInt(1)), true
	case !low && op == syntax.GTR: // k > f
		return rc, k, true
	case !low && op == syntax.GEQ: // k >= f
		return rc, new(big.Int).Add(k, big.NewInt(1)), true
	}
	return nil, nil, false
}

// lawArgs reports whether call passes law's parameters, each once, in
// order.
func lawArgs(info *check.Info, law *check.Law, call *syntax.CallExpr) bool {
	if len(call.Args) != len(law.Params) {
		return false
	}
	for i, a := range call.Args {
		id, ok := unparen(a).(*syntax.Ident)
		if !ok || info.Uses[id] != law.Params[i] {
			return false
		}
	}
	return true
}

// constBig is e's value when the checker decided it, an integer.
func constBig(info *check.Info, e syntax.Expr) (*big.Int, bool) {
	v, ok := info.Values[e]
	if !ok || v == nil {
		return nil, false
	}
	v = constant.ToInt(v)
	if v.Kind() != constant.Int {
		return nil, false
	}
	switch x := constant.Val(v).(type) {
	case int64:
		return big.NewInt(x), true
	case *big.Int:
		return new(big.Int).Set(x), true
	}
	return nil, false
}

// sameScalarType reports two types that are one basic type, or one
// non-generic named type.
func sameScalarType(a, b check.Type) bool {
	switch a := a.(type) {
	case *check.Basic:
		bb, ok := b.(*check.Basic)
		return ok && a.Kind == bb.Kind
	case *check.Named:
		bn, ok := b.(*check.Named)
		return ok && a.Obj == bn.Obj && len(a.TArgs) == 0 && len(bn.TArgs) == 0
	}
	return false
}

// rangeLaws are the range laws of pkg, in source order.
func rangeLaws(pkg *check.Package) []rangeLaw {
	if pkg == nil {
		return nil
	}
	var out []rangeLaw
	for _, law := range pkg.Laws {
		if r, ok := rangeLawOf(law); ok {
			out = append(out, r)
		}
	}
	return out
}

// unitRangeLaws are the range laws of u's package and of its imports'.
func unitRangeLaws(u Unit) []rangeLaw {
	out := rangeLaws(u.Package)
	for _, imp := range u.Imports {
		out = append(out, rangeLaws(imp.Package)...)
	}
	return out
}

// sliceLenFloor is the least length of every value of t, a refined slice
// type whose where bounds its length, and whether it is one.
func sliceLenFloor(t check.Type) (*big.Int, bool) {
	r := check.RefinementOf(t)
	if r == nil || !r.Len || len(r.Spans) == 0 {
		return nil, false
	}
	n, ok := t.(*check.Named)
	if !ok {
		return nil, false
	}
	if _, ok := n.Underlying().(*check.Slice); !ok {
		return nil, false
	}
	return r.Spans[0].Lo, true
}

// intSpan is the least and greatest value of t, a refined integer type.
func intSpan(t check.Type) (lo, hi *big.Int, ok bool) {
	r := check.RefinementOf(t)
	if r == nil || r.Len || r.Pattern != nil || len(r.Spans) == 0 {
		return nil, nil, false
	}
	return r.Spans[0].Lo, r.Spans[len(r.Spans)-1].Hi, true
}

// refinedFlows marks or gates each value of a refined slice type that
// goes where a place of another type takes it. Go assigns a Table to a
// []int, but the IR decoder takes only identical types and converts only
// basic ones. A place of the value's base slice type ([]int, as Go spells
// it) takes it through runtime/v1's SliceBase (LU-CONV: toBase, sliceBase),
// so the derived where law's `let it []int = v` and a call of a function
// over []int keep their IR body; any other place (a generic parameter,
// another defined type) gates the body, which keeps its source form. The
// places that take the value as it is:
// an index's or a range's operand, len's argument, a parameter, a let, an
// assignment, a return or a body's last expression of the same Go type;
// a catch, a try or parentheses pass their place on to their operand.
// A function literal or trailing block that holds one is gated whole.
func (b *irBuilder) refinedFlows(body *syntax.BlockStmt, result check.Type) {
	info := b.l.info
	refined := func(x syntax.Expr) bool {
		t, ok := info.Types[x].(*check.Named)
		if !ok || check.RefinementOf(t) == nil {
			return false
		}
		if _, ok := t.Underlying().(*check.Slice); !ok {
			return false
		}
		if id, ok := x.(*syntax.Ident); ok {
			if _, tn := info.Uses[id].(*check.TypeName); tn || info.Defs[id] != nil {
				return false
			}
		}
		return true
	}
	holds := func(n syntax.Node) (found bool) {
		syntax.Inspect(n, func(n syntax.Node) bool {
			if x, ok := n.(syntax.Expr); ok && refined(x) {
				found = true
			}
			return !found
		})
		return found
	}
	same := map[syntax.Expr]bool{}
	takes := func(x syntax.Expr, to check.Type) {
		if to == nil || !refined(x) {
			return
		}
		want := b.goType(to, x)
		switch {
		case b.goType(info.Types[x], x) == want:
			same[x] = true
		case want == "[]"+b.goType(refinedElem(info.Types[x]), x):
			if b.toBase == nil {
				b.toBase = map[syntax.Expr]bool{}
			}
			b.toBase[x], same[x] = true, true
		}
	}
	var flows []syntax.Expr
	if n := len(body.List); n > 0 {
		if s, ok := body.List[n-1].(*syntax.ExprStmt); ok {
			takes(s.X, result)
		}
	}
	syntax.Inspect(body, func(n syntax.Node) bool {
		if x, ok := n.(syntax.Expr); ok && refined(x) {
			flows = append(flows, x)
		}
		switch n := n.(type) {
		case *syntax.FuncLit:
			if holds(n.Body) {
				b.gate("value of a refined slice type in a function literal")
			}
			return false
		case *syntax.CatchExpr:
			same[n.X] = same[n] // the caught call's value is the catch's
		case *syntax.TryExpr:
			same[n.X] = same[n]
		case *syntax.ParenExpr:
			same[n.X] = same[n]
		case *syntax.IndexExpr:
			same[n.X] = true
		case *syntax.RangeStmt:
			same[n.X] = true
		case *syntax.VarSpec:
			for i, id := range n.Names {
				if v, ok := info.Defs[id].(*check.Var); ok && i < len(n.Values) && len(n.Names) == len(n.Values) {
					takes(n.Values[i], v.Type)
				}
			}
		case *syntax.AssignStmt:
			for i, x := range n.Lhs {
				if n.Tok == syntax.ASSIGN && len(n.Lhs) == len(n.Rhs) {
					takes(n.Rhs[i], info.Types[x])
				}
			}
		case *syntax.ReturnStmt:
			if len(n.Results) == 1 {
				takes(n.Results[0], result)
			}
		case *syntax.CallExpr:
			if n.Trailing != nil && holds(n.Trailing) {
				b.gate("value of a refined slice type in a trailing block")
			}
			switch c := info.Calls[n]; {
			case c == nil:
			case c.Kind == check.CallLen:
				for _, a := range n.Args {
					same[a] = true
				}
			case c.Kind == check.CallFunc && c.Func != nil && c.Recv == nil && len(c.Func.Sig.TParams) == 0:
				for i, a := range n.Args {
					if i < len(c.Func.Sig.Params) {
						takes(a, c.Func.Sig.Params[i].Type)
					}
				}
			}
		}
		return true
	})
	for _, x := range flows {
		if !same[x] {
			b.gate("value of a refined slice type where another type is wanted")
			return
		}
	}
}

// refinedElem is the element type of t, a refined slice type.
func refinedElem(t check.Type) check.Type {
	return t.(*check.Named).Underlying().(*check.Slice).Elem
}

// sliceBase is e, the value x of a refined slice type, as its base slice
// type: runtime/v1's SliceBase, instantiated at x's own type, which
// returns its argument as Go's []T (a conversion Go inlines to nothing).
func (b *irBuilder) sliceBase(x syntax.Expr, e *irExpr) *irExpr {
	elem := b.goType(refinedElem(b.l.info.Types[x]), x)
	return &irExpr{K: "pcall", Pos: e.Pos, T: runtimeImport, Name: "SliceBase", V: b.goType(b.l.info.Types[x], x) + ", " + elem, Args: []*irExpr{e}}
}

// noteLet records v, a let, bound to x: an index by v, when v is never
// reassigned, may take the range law of x's call (indexProof).
func (b *irBuilder) noteLet(v *check.Var, x syntax.Expr) {
	if b.lets == nil {
		b.lets = map[*check.Var]syntax.Expr{}
	}
	b.lets[v] = x
}

// lawIndex is the unchecked read of x, xs[j], when the index is proved in
// range (see the top of the file), else nil; a site with a range law that
// its evidence does not admit records why in the forms report.
func (b *irBuilder) lawIndex(x *syntax.IndexExpr, p irPos) *irExpr {
	floor, ok := sliceLenFloor(b.l.info.Types[x.X])
	if !ok || floor.Sign() <= 0 || !b.fc.uncheckedOK() {
		return nil
	}
	reason := b.indexProof(unparen(x.Indices[0]), floor)
	if reason == nil {
		return nil
	}
	b.formSite(x, reason)
	if !reason.Fired {
		return nil
	}
	b.l.took("bounds-unchecked")
	xs := b.inOrder([]syntax.Expr{x.X, x.Indices[0]}) // ir_order.go
	elem := b.goType(b.l.info.Types[x], x)
	addr := &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "AddrAt", V: b.goType(b.l.info.Types[x.X], x) + ", " + elem, Args: []*irExpr{xs[0], b.intIndex(x.Indices[0], xs[1])}}
	return &irExpr{K: "deref", Pos: p, X: addr}
}

// intIndex is e, the value of the index j, as a Go int: an index of a
// named integer type (a refined one) is converted, since the IR's index
// and AddrAt take an int.
func (b *irBuilder) intIndex(j syntax.Expr, e *irExpr) *irExpr {
	if _, named := b.l.info.Types[j].(*check.Named); !named {
		return e
	}
	if bt := b.scalarBasic(b.l.info.Types[j]); bt == nil || bt.Kind != check.Int {
		irNo("index of a named non-int type")
	}
	return &irExpr{K: "conv", Pos: e.Pos, T: "int", X: e}
}

// indexProof is the forms report's reason for an index j into a slice
// whose length is at least floor: fired by a refined type or a range law,
// a range law the evidence does not admit, or nil when no proof applies.
func (b *irBuilder) indexProof(j syntax.Expr, floor *big.Int) *FormReason {
	if lo, hi, ok := intSpan(b.l.info.Types[j]); ok {
		if lo.Sign() >= 0 && hi.Cmp(floor) < 0 {
			return boundsFired
		}
		return nil
	}
	id, ok := j.(*syntax.Ident)
	if !ok {
		return nil
	}
	v, ok := b.l.info.Uses[id].(*check.Var)
	if !ok || v.Mut() {
		return nil
	}
	call, ok := unparen(b.lets[v]).(*syntax.CallExpr)
	if !ok {
		return nil
	}
	c := b.l.info.Calls[call]
	if c == nil || c.Kind != check.CallFunc || c.Func == nil || c.Recv != nil || call.Trailing != nil || !b.pureCallee(c.Func) {
		return nil
	}
	var why *FormReason
	for _, r := range rangeLaws(c.Func.Pkg) {
		if r.fn != c.Func || r.lo.Sign() < 0 || r.hi.Cmp(floor) > 0 {
			continue
		}
		ev := b.l.evidenceFor(r.law.Pkg)
		if ev == nil {
			why = boundsLawUnproved
			continue
		}
		if le, ok := ev.(*LedgerEvidence); ok {
			le.file, le.line, le.col = b.l.locate(call, call.Pos())
		}
		if ok, _ := ev.Admit(r.law, nil, RewriteInstance{Law: r.law}); ok {
			return boundsFired
		}
		why = boundsLawUnproved
	}
	return why
}
