package lower

// IR builder: the presized fill (B-FILL; not loops.go's fill idiom, which
// writes one value over a range). A slice built by a count loop that
// appends one value per iteration to an empty slice,
//
//	let mut xs = []T{}
//	for i in a..b {
//		xs = xs.Append(e)
//	}
//
// is the slice made at its final length, then filled by index:
//
//	xs := v1.SliceOfLen[T](b - a)
//	for i := a; i < b; i++ { xs[i - a] = e }
//
// The loop makes the same values in the same order, and the slice holds
// them, as the appends would. What changes is the work: one allocation,
// not one per doubling, no capacity check per value, and a length Go
// knows. With constant bounds, Go's prove pass then drops the bounds checks
// that slice's later reads can decide (the IR-FORMS opt probe's
// keys[k & 63]).
//
// B-TRANSFORM: a for-in loop over a slice local, the shape of std
// slices.Transform,
//
//	let mut out = slices.WithCapacity[U](len(xs))
//	for x in xs {
//		out = out.Append(try f(x))
//	}
//
// is the same fill at len(xs), stored at the range's index. The let may
// be an empty literal, the prelude's MakeSlice, or a call of a function
// whose body is only MakeSlice of its parameter (WithCapacity), each of a
// capacity that cannot be negative (emptySlice); the value it spilled to
// a temporary becomes a zero value, so no slice is made twice. A failure
// in the element ends the function, so no partly filled slice is read.
//
// The form applies only where nothing can tell the difference:
//   - the let is the statement just before the loop, so no statement
//     reads the empty slice between them;
//   - the loop's body is that one assignment, so it neither breaks nor
//     continues nor reads the slice anywhere else;
//   - e does not name the slice, so no value depends on its growing
//     length;
//   - each bound, or the ranged slice, is a constant or a local, which
//     reads the same before the let and at the loop (the length is
//     computed before the Range);
//   - the Range's values are Go ints (the index) and the element is a
//     basic type, which owns nothing (in a copy at known type arguments,
//     a type parameter's bound type).
//
// presizeLowering "off" keeps the appends: the reference that the
// property (irspike TestIRFillsMatchSource) and the probe's receipt
// compare against. "count" presizes count loops only (B-FILL's form), the
// reference of the for-in form.
//
// Prior art: Gleam and Elixir build a list by recursion and prepend, then
// reverse; their compilers do not preallocate. Rust's
// `(a..b).map(f).collect::<Vec<_>>()` preallocates through the
// iterator's exact size_hint (TrustedLen), and LLVM then removes the
// bounds checks. This is the same fact taken from the loop's shape.

import (
	"go/constant"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// presizeLowering selects the presized fill: "" builds it, "off" keeps
// the appends (the reference), "count" builds count loops' only. Set with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.presizeLowering=off.
var presizeLowering string

// fillState is a builder's fill facts.
type fillState struct {
	// prev is the statement before at, in their list: a statement built
	// outside tailTo's loop (bodyStmts' last) finds at is not itself.
	prev, at syntax.Stmt
	// lets are the defs of the lets of an empty slice, by variable.
	lets map[*check.Var]*irStmt
	// spills are the statements before each such let that compute its
	// value (a call's spill), which a fill makes a zero value.
	spills map[*check.Var][]*irStmt
	// site is the assignment the loop being built fills by index.
	site *fillSite
}

// fillSite is a filled loop's one assignment and its index.
type fillSite struct {
	assign *syntax.AssignStmt
	elem   syntax.Expr
	slice  int
	index  *irExpr
}

// fillPrev records the statement before list[i] (tailTo).
func (b *irBuilder) fillPrev(list []syntax.Stmt, i int) {
	b.fills.prev, b.fills.at = nil, list[i]
	if i > 0 {
		b.fills.prev = list[i-1]
	}
}

// fillLet records def, the let of v, when its value is an empty slice
// (emptySlice); pre are the statements that compute its value.
func (b *irBuilder) fillLet(v *check.Var, value syntax.Expr, pre []*irStmt, def *irStmt) {
	if !b.emptySlice(b.l.info, value) {
		return
	}
	if _, ok := b.l.info.Types[value].(*check.Slice); !ok {
		return
	}
	if b.fills.lets == nil {
		b.fills.lets = map[*check.Var]*irStmt{}
		b.fills.spills = map[*check.Var][]*irStmt{}
	}
	b.fills.lets[v] = def
	b.fills.spills[v] = pre
}

// fillLoop makes s, the count loop of lp whose Range's Start is start and
// whose binding is the local loop, a filled loop when it is one (the file
// comment): the let's value becomes the slice at its length, and
// fillStore builds the assignment. Its result ends the fill once the
// loop's body is built.
func (b *irBuilder) fillLoop(s *syntax.RangeStmt, lp *check.Loop, start *irExpr, loop int, p irPos) func() {
	done := func() {}
	if presizeLowering == "off" {
		return done
	}
	f, ok := b.fillHead(s)
	if !ok {
		return done
	}
	bx, ok := unparen(s.X).(*syntax.BinaryExpr)
	if !ok || bx.Op.String() != ".." || !b.stable(bx.X, f.v) || !b.stable(bx.Y, f.v) || b.goType(lp.Elem, s) != "int" {
		return done
	}
	n := &irExpr{K: "bin", Pos: p, Op: "-", X: b.expr(bx.Y), Y: b.expr(bx.X)}
	return b.fillAt(f, n, &irExpr{K: "bin", Pos: p, Op: "-", X: &irExpr{K: "local", Pos: p, I: loop}, Y: start})
}

// fillRange makes st, the for-in loop s over a slice, a filled loop when
// it is one (B-TRANSFORM): as fillLoop's, with the slice's length as the
// count and the range's index (a temporary when s binds none) as the
// index. The slice is a stable local, so its length at the let is its
// length at the loop. Its result ends the fill once the loop's body is
// built. presizeLowering "count" keeps the appends here (the reference).
func (b *irBuilder) fillRange(s *syntax.RangeStmt, st *irStmt, p irPos) func() {
	done := func() {}
	if presizeLowering == "off" || presizeLowering == "count" {
		return done
	}
	f, ok := b.fillHead(s)
	if !ok || !b.stable(s.X, f.v) {
		return done
	}
	if _, ok := b.l.info.Types[s.X].(*check.Slice); !ok {
		return done
	}
	if st.Key == nil {
		k := b.temp("i", "int", p)
		st.Key = &k
	}
	n := &irExpr{K: "len", Pos: p, X: b.expr(s.X)}
	return b.fillAt(f, n, &irExpr{K: "local", Pos: p, I: *st.Key})
}

// fillFacts are a filled loop's let and its one assignment.
type fillFacts struct {
	v      *check.Var
	def    *irStmt
	assign *syntax.AssignStmt
	elem   syntax.Expr
	et     string
}

// fillHead is the fill form's facts for the loop s, whatever it ranges
// over (the file comment): the let of an empty slice just before it, a
// body of one Append of a value that does not name the slice, and an
// element of a basic type (a copy's type parameter by its bound type).
func (b *irBuilder) fillHead(s *syntax.RangeStmt) (fillFacts, bool) {
	decl, ok := b.fills.prev.(*syntax.DeclStmt)
	if !ok || b.fills.at != syntax.Stmt(s) || !decl.Decl.Mut.IsValid() || len(decl.Decl.Specs) != 1 || len(decl.Decl.Specs[0].Names) != 1 {
		return fillFacts{}, false
	}
	v, ok := b.l.info.Defs[decl.Decl.Specs[0].Names[0]].(*check.Var)
	def := b.fills.lets[v]
	if !ok || def == nil || len(s.Body.List) != 1 {
		return fillFacts{}, false
	}
	assign, ok := s.Body.List[0].(*syntax.AssignStmt)
	if !ok || assign.Tok != syntax.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 || !b.isNameOf(assign.Lhs[0], v) {
		return fillFacts{}, false
	}
	elem, ok := b.appendOne(assign.Rhs[0], v)
	if !ok || b.mentions(elem, v) {
		return fillFacts{}, false
	}
	sl, _ := b.l.info.Types[decl.Decl.Specs[0].Values[0]].(*check.Slice)
	if sl == nil || b.scalarBasic(b.fc.boundType(sl.Elem)) == nil {
		return fillFacts{}, false
	}
	et := b.goType(sl.Elem, s)
	if b.goType(b.operandType(elem), elem) != et {
		return fillFacts{}, false
	}
	return fillFacts{v: v, def: def, assign: assign, elem: elem, et: et}, true
}

// fillAt makes f's let the slice at the length n and has fillStore store
// each value at index.
func (b *irBuilder) fillAt(f fillFacts, n, index *irExpr) func() {
	// The let's value spilled to a temporary (an impure call's, std
	// WithCapacity's) is no longer read: the temporary takes a zero value,
	// so the empty slice is never made.
	if pre := b.fills.spills[f.v]; len(pre) == 1 && pre[0].K == "def" && f.def.X != nil && f.def.X.K == "local" && f.def.X.I == pre[0].Local {
		pre[0].X = &irExpr{K: "zero", Pos: pre[0].Pos, T: "[]" + f.et}
	}
	b.keepImport("var _ = " + b.l.rt() + ".SliceOfLen[" + f.et + "]")
	f.def.X = &irExpr{K: "pcall", Pos: f.def.Pos, T: runtimeImport, Name: "SliceOfLen", V: f.et, Args: []*irExpr{n}}
	b.fills.site = &fillSite{assign: f.assign, elem: f.elem, slice: b.locals[f.v], index: index}
	return func() { b.fills.site = nil }
}

// emptySlice reports x, read with info, as an empty slice that nothing
// else holds: an empty slice literal, the prelude's MakeSlice (by its
// collection operation, check.CollMakeSlice) of a capacity that cannot be
// negative, or a call of a function whose body is only such a call of
// its own parameter, at an argument that cannot be negative (std
// slices.WithCapacity, by its body). A negative capacity is a defect
// that the presized slice would not raise, so it is never taken.
func (b *irBuilder) emptySlice(info *check.Info, x syntax.Expr) bool {
	switch x := unparen(x).(type) {
	case *syntax.CompositeLit:
		return len(x.Elts) == 0 && x.Base == nil
	case *syntax.CallExpr:
		c := info.Calls[x]
		if c == nil || c.Kind != check.CallFunc || c.Func == nil || c.Recv != nil || x.Trailing != nil || len(x.Args) != 1 {
			return false
		}
		if check.CollOpOf(c.Func) == check.CollMakeSlice {
			return nonNegative(info, x.Args[0])
		}
		g := c.Func
		if g.Decl == nil || g.Decl.Body == nil || g.Decl.Extern != nil || g.Pkg == nil || g.Pkg.Info == nil || len(g.Decl.Body.List) != 1 || len(g.Sig.Params) != 1 || !nonNegative(info, x.Args[0]) {
			return false
		}
		es, ok := g.Decl.Body.List[0].(*syntax.ExprStmt)
		if !ok {
			return false
		}
		inner, ok := unparen(es.X).(*syntax.CallExpr)
		ps := g.Decl.Type.Params
		if !ok || len(inner.Args) != 1 || ps == nil || len(ps.List) != 1 || len(ps.List[0].Names) != 1 {
			return false
		}
		// The parameter as its declaration defines it (an instance's
		// signature has variables of its own).
		id, ok := unparen(inner.Args[0]).(*syntax.Ident)
		if !ok || g.Pkg.Info.Uses[id] == nil || g.Pkg.Info.Uses[id] != g.Pkg.Info.Defs[ps.List[0].Names[0]] {
			return false
		}
		ic := g.Pkg.Info.Calls[inner]
		return ic != nil && ic.Kind == check.CallFunc && ic.Func != nil && check.CollOpOf(ic.Func) == check.CollMakeSlice
	}
	return false
}

// nonNegative reports x as an int that cannot be negative: a constant at
// least 0, or a len.
func nonNegative(info *check.Info, x syntax.Expr) bool {
	if v, ok := info.Values[x]; ok {
		return v.Kind() == constant.Int && constant.Sign(v) >= 0
	}
	call, ok := unparen(x).(*syntax.CallExpr)
	if !ok {
		return false
	}
	c := info.Calls[call]
	return c != nil && c.Kind == check.CallLen
}

// fillStore is the filled loop's assignment s: its value stored at the
// iteration's index.
func (b *irBuilder) fillStore(s *syntax.AssignStmt) ([]*irStmt, bool) {
	site := b.fills.site
	if site == nil || site.assign != s {
		return nil, false
	}
	p := b.pos(s, s.Pos())
	pre, vals := b.operands([]syntax.Expr{site.elem})
	at := &irExpr{K: "index", Pos: p, X: &irExpr{K: "local", Pos: p, I: site.slice}, Y: site.index}
	return append(pre, &irStmt{K: "store", Pos: p, X: at, Y: vals[0]}), true
}

// appendOne is the one value x appends to v, when x is the prelude's
// Append of v and one value, Go's builtin append.
func (b *irBuilder) appendOne(x syntax.Expr, v *check.Var) (syntax.Expr, bool) {
	call, ok := unparen(x).(*syntax.CallExpr)
	if !ok || call.Trailing != nil {
		return nil, false
	}
	c := b.l.info.Calls[call]
	if c == nil || c.Kind != check.CallFunc || c.Func == nil || b.l.intrinsic(c.Func) == nil || !b.builtinAppend(c.Func) {
		return nil, false
	}
	args := call.Args
	if c.Recv != nil {
		args = append([]syntax.Expr{c.Recv}, args...)
	}
	if len(args) != 2 || !b.isNameOf(args[0], v) {
		return nil, false
	}
	return args[1], true
}

// isNameOf reports x as the name of v.
func (b *irBuilder) isNameOf(x syntax.Expr, v *check.Var) bool {
	id, ok := unparen(x).(*syntax.Ident)
	return ok && b.l.info.Uses[id] == v
}

// mentions reports a name of v in x.
func (b *irBuilder) mentions(x syntax.Expr, v *check.Var) bool {
	found := false
	syntax.Inspect(x, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok && b.l.info.Uses[id] == v {
			found = true
		}
		return !found
	})
	return found
}

// stable reports a bound x that reads the same before the let of v and
// at the loop: a constant, or a local other than v.
func (b *irBuilder) stable(x syntax.Expr, v *check.Var) bool {
	if _, ok := b.l.info.Values[x]; ok {
		return true
	}
	id, ok := unparen(x).(*syntax.Ident)
	if !ok {
		return false
	}
	u, ok := b.l.info.Uses[id].(*check.Var)
	_, local := b.locals[u]
	return ok && u != v && local
}
