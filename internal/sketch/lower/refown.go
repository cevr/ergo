package lower

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	v1 "ergo.local/prototype/runtime/v1"
)

// A Ref owns its value (V6; owner q46, 2026-11-09; stdlib.md, Sync and
// STM 1). The value rule copies a parameter before any write to it, so a
// function given to Ref.Update or sync.Modify writes a copy of the held
// value: a Map of n entries costs O(n) per Update. A function literal
// written at the call is an owned site: its parameter takes the held value
// over, as a let mut local whose value nothing else reaches (freshIdent),
// so its body writes it in place and passes it, unshared, to an owned
// parameter (V5). The call lowers to v1.RefUpdateOwned or
// v1.RefModifyOwned, with two facts of the site:
//
//   - the copy function of T (cloneValue), which the cell calls under its
//     lock when the value it holds may be reached from outside (shared: a
//     value NewRef or Set stored, Get returned, or a plain Update or Modify
//     stored), so no value outside the cell ever sees an in-place write;
//   - fresh, the proof that every value the literal returns is unshared:
//     the stored T and Modify's R reach no Map or slice of each other or
//     of anything else live (valueWalk.fresh). Without it the cell marks
//     the stored value shared, and the next owned site copies it once.
//
// A site is owned only when T holds a Map or slice (holdsValue), the
// function is a literal written at the call, and owned parameters lower
// this build (valueOwned): valueLowering "copy" and "alias" keep the plain
// call, the reference TestValueRuleAgrees holds the owned one to. Every
// other call (a function value, a method value) is the plain Update or
// Modify: its function never writes its parameter in place, and the cell
// marks what it stores shared. T may mention type parameters
// (LWR-REF-GENERIC; std cache's table[K, V]): the proof reads only T's
// own Maps and slices, which a generic body writes as a concrete one does,
// and the copy function is the generic one of T, instantiated at the site
// (cloneValue), so an instance copies what its plain call would. Before,
// a generic site was plain, and each Modify of std cache copied its whole
// table.
//
// The owned form is a fact of the runtime body, not a std name (OPT6;
// internal/residue, TestLoweringKeysOnNoStdName). A call of a std extern
// bound to the runtime/v1 function B, or of an operation of a std runtime
// type bound to the method T.M, hands its callback the value over when
// runtime/v1 declares B's owned form, the function BOwned (TMOwned for a
// method): B's parameters, the receiver first, then the copy function of
// the handed value and the fresh flag (ownedForm). B takes exactly one
// function, the callback, of one parameter, whose type is the handed T.
// Today runtime/v1 declares two: RefUpdateOwned and RefModifyOwned, each
// with an in-place form beside it (RefUpdateInPlace, RefModifyInPlace;
// inPlaceLit below).
//
// Prior art: Swift's Array and Dictionary copy on write after a uniqueness
// test of their reference count (isKnownUniquelyReferenced), which the
// cell's shared flag stands in for, decided by a static proof where Swift
// counts at run time; Rust's Mutex<T> lends &mut T to the holder of the
// guard, and a panic poisons it; Clojure's transients and Haskell's ST
// write a value in place while one owner holds it. Gleam, Elixir and
// ReScript have no shared mutable cell in their std over mutable data:
// BEAM processes copy messages, and an Agent's state is a persistent map.
type refSite struct {
	lit   *syntax.FuncLit // nil for the mutant hand-nonliteral
	call  *syntax.CallExpr
	elem  check.Type // T
	fresh bool
	form  ownedForm
}

// ownedForm is the owned form of a call's runtime body (above): the Go
// name of the owned function, and the index of the callback among the
// call's operands (the receiver first).
type ownedForm struct {
	name string
	cb   int
}

// ownedFormOf is the owned form of the call c, or false. recv is the type
// of an operation call's receiver.
func (l *lowerer) ownedFormOf(c *check.Call, recv check.Type, site syntax.Node) (ownedForm, bool) {
	var body, owned string
	shift := 0
	switch c.Kind {
	case check.CallFunc:
		f := c.Func
		if f == nil || f.Decl == nil || f.Decl.Extern == nil || c.Recv != nil {
			return ownedForm{}, false
		}
		path, name := f.Decl.Extern.Split()
		if path != runtimeImport {
			return ownedForm{}, false
		}
		body, owned = name, name+"Owned"
	case check.CallOp:
		n, ok := recv.(*check.Named)
		if !ok || c.Op == nil || l.runtimeType(n, site) == "" {
			return ownedForm{}, false
		}
		body, owned, shift = n.Obj.Name+"."+c.Op.Name, n.Obj.Name+c.Op.Name+"Owned", 1
	default:
		return ownedForm{}, false
	}
	b, err := v1.BodyOf(body)
	if err != nil {
		return ownedForm{}, false
	}
	o, err := v1.BodyOf(owned)
	if err != nil || len(o.Params) != len(b.Params)+shift+2 {
		return ownedForm{}, false
	}
	cb := -1
	for i, p := range b.Params {
		if p.Func != nil {
			if cb >= 0 {
				return ownedForm{}, false
			}
			cb = i
		}
	}
	if cb < 0 {
		return ownedForm{}, false
	}
	return ownedForm{name: owned, cb: cb + shift}, true
}

// refCall records call as an owned site when it is one (above): its
// literal's parameter is handed over (handParams).
func (w *valueWalk) refCall(call *syntax.CallExpr) {
	if !valueOwned() {
		return
	}
	c := w.info.Calls[call]
	if c == nil {
		return
	}
	var recv check.Type
	if c.Recv != nil {
		recv = w.typeOf(c.Recv)
	}
	form, ok := w.l.ownedFormOf(c, recv, call)
	if !ok {
		return
	}
	list := callOperands(call, c)
	if form.cb >= len(list) {
		return
	}
	fn := list[form.cb]
	sig, ok := w.typeOf(fn).(*check.Signature)
	if !ok || len(sig.Params) != 1 {
		return
	}
	w.ownedSite(call, fn, sig.Params[0].Type, form)
}

// ownedSite records the site call, whose callback is fn over the handed
// type elem, when elem holds a value and fn is a literal written at it.
func (w *valueWalk) ownedSite(call *syntax.CallExpr, fn syntax.Expr, elem check.Type, form ownedForm) {
	if elem == nil || !w.l.holdsValue(elem) || sharingLowering == "params" && len(freeTypeParams(elem)) > 0 {
		return
	}
	lit, ok := unparen(fn).(*syntax.FuncLit)
	if !ok {
		if valueMutant == "hand-nonliteral" {
			w.sites = append(w.sites, &refSite{call: call, elem: elem, form: form})
		}
		return
	}
	s := &refSite{lit: lit, call: call, elem: elem, form: form}
	w.sites = append(w.sites, s)
	if w.handOver == nil {
		w.handOver = map[*syntax.FuncLit]bool{}
	}
	w.handOver[lit] = true
}

// handParams makes the parameters of the owned literal lit, whose frame is
// f, locals of f that hold an unshared value (freshIdent).
func (w *valueWalk) handParams(lit *syntax.FuncLit, f *vframe) {
	if !w.handOver[lit] || lit.Type == nil || lit.Type.Params == nil {
		return
	}
	for _, field := range lit.Type.Params.List {
		for _, id := range field.Names {
			if v, ok := w.info.Defs[id].(*check.Var); ok {
				vv := w.varOf(v)
				vv.local, vv.handed, vv.frame, vv.loops = true, true, f, nil
			}
		}
	}
}

// A lent read (V6; EX5a's outbox, split.md): a Get marks the value it
// hands out shared for good, so the next owned Update or Modify copies the
// whole value first, though the reader is long done with it (outbox's Due
// read the book with Get, and each Settle after it copied the documents
// and the entries). A call of an operation N.Op whose runtime/v1 body has
// a lent form (the function N+Op+"Lent", which returns the value and a
// v1.Lend) lowers to that form when every use of its result keeps nothing:
// the chain of field reads from the call ends in plain data (plainData:
// no Map, slice, pointer or function, in a union's variants too), in len,
// in a call of a pure runtime body whose result is plain data, or in the
// range of a for whose element and key are plain data. The function defers the Lend's End, so the read ends before any
// later call can see the value. The cell copies on an owned call only
// while a read is out (Ref.held); the reader of another task is still
// covered. A call in a loop keeps the plain read, so no defer piles up.

// lentForm is the Go name of the lent form of the operation op of the
// runtime type n.
func lentForm(n *check.Named, op *check.Method) string {
	return n.Obj.Name + op.Name + "Lent"
}

// lentCandidate records call, at loops, when it is a call of an
// operation whose body has a lent form.
func (w *valueWalk) lentCandidate(call *syntax.CallExpr, loops []syntax.Node) {
	if !valueOwned() || len(loops) > 0 {
		return
	}
	c := w.info.Calls[call]
	if c == nil || c.Kind != check.CallOp || c.Op == nil || c.Recv == nil || len(call.Args) > 0 {
		return
	}
	n, ok := w.typeOf(c.Recv).(*check.Named)
	if !ok || w.l.runtimeType(n, call) == "" || !w.l.holdsValue(w.typeOf(call)) {
		return
	}
	b, err := v1.BodyOf(lentForm(n, c.Op))
	if err != nil || len(b.Params) != 1 || len(b.Results) != 2 || b.Results[1] != "Lend" {
		return
	}
	w.lents = append(w.lents, call)
}

// lentGets decides the candidates: a read whose every use keeps nothing.
func (w *valueWalk) lentGets() {
	for _, call := range w.lents {
		if w.keepsNothing(call) {
			w.vf.lent[call] = true
		}
	}
}

// keepsNothing reports whether the value of x, a read of a cell, reaches
// no binding: through field reads, to a copy of a part that is plain data
// (plainData), a len, a pure runtime body whose result is plain data, or
// a for's range whose key and element are.
func (w *valueWalk) keepsNothing(x syntax.Expr) bool {
	cur := syntax.Node(x)
	for {
		if e, ok := cur.(syntax.Expr); ok && plainData(w.typeOf(e)) {
			return true
		}
		if call := w.dotCall(cur); call != nil {
			c := w.info.Calls[call]
			return c != nil && c.Kind == check.CallFunc && pureRead(c.Func) && plainData(w.typeOf(call))
		}
		parent, child := w.unparenParent(cur)
		switch p := parent.(type) {
		case *syntax.SelectorExpr:
			if _, method := w.typeOf(p).(*check.Signature); syntax.Node(p.X) != child || method {
				return false
			}
			cur = p
		case *syntax.CallExpr:
			c := w.info.Calls[p]
			return c != nil && c.Kind == check.CallLen
		case *syntax.RangeStmt:
			if syntax.Node(p.X) != child {
				return false
			}
			// The key and element types of the ranged value: a binding
			// declared by the range has no type of its own in Uses.
			t := w.typeOf(cur.(syntax.Expr))
			if n, ok := t.(*check.Named); ok {
				t = n.Underlying()
			}
			parts := []check.Type{elemOf(t)}
			if m, ok := t.(*check.Map); ok {
				parts = append(parts, m.Key)
			}
			for _, pt := range parts {
				if !plainData(pt) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
}

// plainData reports a type whose values reach no storage another value
// may share: a basic type, or a record, tuple, array, union or machine
// made of such. Stricter than holdsValue, which does not look into a
// union's variants (Option[[]int] holds a slice) and passes a function or
// a pointer: a lent read keeps no part of any of these.
func plainData(t check.Type) bool {
	return plainDataSeen(t, map[check.Type]bool{})
}

func plainDataSeen(t check.Type, seen map[check.Type]bool) bool {
	if t == nil {
		return false
	}
	if seen[t] {
		return true
	}
	seen[t] = true
	if n, ok := t.(*check.Named); ok {
		t = n.Underlying()
	}
	all := func(ts ...check.Type) bool {
		for _, e := range ts {
			if !plainDataSeen(e, seen) {
				return false
			}
		}
		return true
	}
	switch u := t.(type) {
	case *check.Basic:
		return true
	case *check.Array:
		return all(u.Elem)
	case *check.Tuple:
		return all(u.Types...)
	case *check.Union:
		return u.Row == nil && all(u.Variants...)
	case *check.MachineType:
		return all(u.State)
	case *check.Struct:
		for _, f := range u.Fields {
			if !plainDataSeen(f.Type, seen) {
				return false
			}
		}
		return true
	}
	return false
}

// pureRead reports a function whose Go body is a runtime/v1 body marked
// pure (Body.Pure: it runs no capability and calls no unknown code), such
// as the Map's Get: its plain body writes no operand in place, so, with a
// result that holds no Map or slice, it keeps nothing of them.
func pureRead(f *check.Func) bool {
	if f == nil || f.Decl == nil || f.Decl.Extern == nil {
		return false
	}
	path, name := f.Decl.Extern.Split()
	if path != runtimeImport {
		return false
	}
	b, err := v1.BodyOf(name)
	return err == nil && b.Pure
}

// decideSites proves, for each owned site, whether its literal returns
// only unshared values, once every copy of the body is decided.
func (w *valueWalk) decideSites() {
	for _, s := range w.sites {
		switch {
		case s.lit == nil || valueMutant == "store-unfresh":
			s.fresh = true
		default:
			s.fresh = w.frameResultsFresh(w.frameOf[s.lit], s.elem)
		}
		w.vf.refSites[s.call] = s
	}
}

// frameResultsFresh reports whether every value the frame f of an owned
// literal over the cell type elem returns, by its tails and its return
// statements, is fresh (resultFresh).
func (w *valueWalk) frameResultsFresh(f *vframe, elem check.Type) bool {
	if f == nil {
		return false
	}
	ok := true
	for x := range f.tails {
		if !w.resultFresh(x, elem) {
			ok = false
		}
	}
	syntax.Inspect(f.node, func(n syntax.Node) bool {
		if g := w.frameOf[n]; g != nil && g != f {
			return false
		}
		if r, isRet := n.(*syntax.ReturnStmt); isRet {
			for _, x := range r.Results {
				if !w.resultFresh(x, elem) {
					ok = false
				}
			}
		}
		return true
	})
	return ok
}

// resultFresh reports whether x, a value an owned literal returns, keeps
// the cell's value unshared: x is fresh, or x is Modify's tuple (R, T)
// whose T is fresh and whose R is fresh or of a type that reaches no Map
// or slice type of T (elem). R leaves to the caller, which treats the
// result of Modify as shared, so only a part of the stored T in R matters.
func (w *valueWalk) resultFresh(x syntax.Expr, elem check.Type) bool {
	if w.fresh(x) {
		return true
	}
	t, ok := unparen(x).(*syntax.TupleExpr)
	if !ok || len(t.Elts) != 2 {
		return false
	}
	r := t.Elts[0]
	return w.fresh(t.Elts[1]) && (w.fresh(r) || !w.l.mayShare(w.typeOf(r), elem))
}

// returnNode is the return statement or the tail of o's frame whose value
// the expression start, o's identifier or path, is a part of (through
// parentheses, tuples, record, slice and Map literals), or nil.
func (w *valueWalk) returnNode(o *vocc, start syntax.Node) syntax.Node {
	cur := start
	for {
		parent, child := w.unparenParent(cur)
		switch p := parent.(type) {
		case *syntax.TupleExpr, *syntax.CompositeLit, *syntax.KeyValueExpr:
			if kv, ok := p.(*syntax.KeyValueExpr); ok && kv.Value != child {
				return nil // a Map key keeps nothing past the literal
			}
			cur = p
			continue
		case *syntax.ReturnStmt:
			if w.frameOfReturn(p) == o.frame {
				return p
			}
		case *syntax.ExprStmt:
			if x, ok := child.(syntax.Expr); ok && w.frameOfTail(x) == o.frame {
				return x
			}
		}
		return nil
	}
}

// mayShare reports whether a value of type a can reach a Map or slice that
// a value of type b reaches: a Map or slice type, by its underlying type,
// that both reach, or a part of either that hides its parts (a function,
// an operation type, a type parameter, a borrow).
func (l *lowerer) mayShare(a, b check.Type) bool {
	sa, sb := map[string]bool{}, map[string]bool{}
	if l.reaches(a, sa, map[check.Type]bool{}) || l.reaches(b, sb, map[check.Type]bool{}) {
		return true
	}
	for k := range sa {
		if sb[k] {
			return true
		}
	}
	return false
}

// reaches adds to set the key of each Map and slice type a value of type t
// reaches, and reports whether t has a part that hides its parts.
func (l *lowerer) reaches(t check.Type, set map[string]bool, seen map[check.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	switch u := underEqual(t).(type) {
	case *check.Basic:
		return false
	case *check.Slice:
		set[l.typeKey(u)] = true
		return l.reaches(u.Elem, set, seen)
	case *check.Map:
		set[l.typeKey(u)] = true
		return l.reaches(u.Key, set, seen) || l.reaches(u.Elem, set, seen)
	case *check.Tuple:
		for _, e := range u.Types {
			if l.reaches(e, set, seen) {
				return true
			}
		}
		return false
	case *check.Struct:
		for _, f := range u.Fields {
			if l.reaches(f.Type, set, seen) {
				return true
			}
		}
		return false
	case *check.Union:
		for _, v := range u.Variants {
			if l.reaches(v, set, seen) {
				return true
			}
		}
		return false
	}
	return true
}

// sharingLowering "params" is the value rule before LWR-REF-GENERIC, kept
// as a reference: a Ref site whose T mentions a type parameter is plain
// (ownedSite), a rebinding whose statement reads the root elsewhere hands
// nothing over (plainReadIn, values.go), and a name of a let pattern is
// never unshared (whole, values.go). TestValueRuleAgrees holds the owned
// rule to the copying one; this switch only undoes the three. A test
// sets it, or a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.sharingLowering=params.
var sharingLowering string

// ownedRefCall is the Go call of the owned site s (above): its owned
// form's function, with the call's operands list (the receiver first),
// the copy function and the fresh flag; typeArgs are the Go type
// arguments.
func (fc *funcCtx) ownedRefCall(x *syntax.CallExpr, c *check.Call, s *refSite, list []syntax.Expr, typeArgs string, result bool) (string, bool, bool) {
	name, cb := s.form.name, s.form.cb
	body, err := v1.BodyOf(name)
	if err != nil || len(body.Params) != len(list)+2 || cb >= len(list) || body.Params[cb].Func == nil {
		ice(x, "the owned body %s is not readable: %v", name, err)
	}
	var vals []string
	if inName, inBody, lam, ok := fc.threadLit(s, x); ok {
		// The literal is one call of a pointer variant (thread.go): its
		// callback is that variant on the held value's address.
		vals = fc.callArgs(append(append([]syntax.Expr{}, list[:s.form.cb]...), list[s.form.cb+1:]...), x)
		vals = append(vals[:s.form.cb], append([]string{lam()}, vals[s.form.cb:]...)...)
		name, body = inName, inBody
	} else if ip, inName, inBody := fc.inPlaceOf(s); ip != nil {
		if fc.l.inPlace == nil {
			fc.l.inPlace = map[syntax.Node]*inPlaceLit{}
		}
		fc.l.inPlace[s.lit] = ip
		vals = fc.callArgs(list, x)
		delete(fc.l.inPlace, s.lit)
		vals[cb] = fc.adaptInPlace(vals[cb], ip, x)
		name, body = inName, inBody
	} else {
		vals = fc.callArgs(list, x)
		vals[cb] = fc.adaptFunc(vals[cb], body.Params[cb].Func, fc.argSig(list[cb], x), x)
	}
	goT := fc.goType(s.elem)
	v := fc.scope.alloc("v")
	clone := "func(" + v + " " + goT + ") " + goT + " { return " + fc.cloneValue(s.elem, v, x) + " }"
	vals = append(vals, clone, strconv.FormatBool(s.fresh))
	return fc.runtimeCall(name, body, typeArgs, "", vals, fc.envExpr(x), x, c, x), result, false
}

// inPlaceLit is the in-place form of an owned site's literal (G1; wf10
// ST's json.Stream: each Reader operation is one sync.Modify of a ~170
// byte state). A literal that binds its parameter v to one let mut s
// first, `let mut s = v`, with no copy, and returns s (Update) or (x, s)
// (Modify) as its last value, holds the cell's value in s from its first
// statement to its last: the owned form's Go body copies T into the
// literal, into s, into the result and back into the cell, about five
// copies of T per call. The in-place form's literal takes the address of
// the held value, p, and s lowers to (*p): no copy of T is made, and the
// literal returns x alone. The cell keeps what s holds when the literal
// ends, as it would store s; a defect poisons the cell, which then holds
// a value s wrote in part, as the owned form's in-place writes do.
//
// The form needs, beside the owned site's facts: s's binding takes v with
// no copy (the value walk proved v unshared there, so v has no other use
// that could see a write through s), no return statement and no function
// literal or trailing block in the literal (a capture or another exit
// would see s's storage, or skip the store), no frame of its own (an
// owned parameter or capture), and a runtime body named B's name with
// InPlace for Owned whose callback takes *T and returns R, or nothing.
// Rust's Mutex lends &mut T to the guard's holder in the same way; Swift's
// `modify` accessors yield the stored value in place (inout) rather than
// copying it out and back.
type inPlaceLit struct {
	held   *check.Var  // s
	elem   check.Type  // T
	result check.Type  // R; nil for an Update
	tail   syntax.Expr // the literal's last value: s or (x, s)
}

// inPlaceOf is the in-place form of the owned site s, with its runtime
// body's name and body, or nil (inPlaceLit).
func (fc *funcCtx) inPlaceOf(s *refSite) (*inPlaceLit, string, v1.Body) {
	lit := s.lit
	if lit == nil || lit.Type == nil || lit.Type.Params == nil || lit.Body == nil || len(lit.Body.List) < 2 {
		return nil, "", v1.Body{}
	}
	var v *check.Var
	for _, field := range lit.Type.Params.List {
		for _, id := range field.Names {
			if v != nil {
				return nil, "", v1.Body{}
			}
			v, _ = fc.l.info.Defs[id].(*check.Var)
		}
	}
	list := lit.Body.List
	d, ok := list[0].(*syntax.DeclStmt)
	if v == nil || !ok || !d.Decl.Mut.IsValid() || len(d.Decl.Specs) != 1 {
		return nil, "", v1.Body{}
	}
	spec := d.Decl.Specs[0]
	if len(spec.Names) != 1 || spec.Pattern != nil || spec.Type != nil || len(spec.Values) != 1 {
		return nil, "", v1.Body{}
	}
	init, ok := unparen(spec.Values[0]).(*syntax.Ident)
	if !ok || fc.l.info.Uses[init] != check.Object(v) || fc.l.vals.clone[spec.Values[0]] || fc.l.vals.clone[init] {
		return nil, "", v1.Body{}
	}
	held, ok := fc.l.info.Defs[spec.Names[0]].(*check.Var)
	if !ok || fc.scalarOf(held) != nil {
		return nil, "", v1.Body{}
	}
	leaves := false
	syntax.Inspect(lit.Body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.ReturnStmt, *syntax.FuncLit:
			leaves = true
		case *syntax.CallExpr:
			leaves = leaves || n.Trailing != nil
		}
		return !leaves
	})
	cap := fc.l.info.TaskCaptures[lit]
	if leaves || fc.l.bodyNeedsFrame(list) || fc.l.ownsParams([]*check.Var{v}) || cap != nil && !cap.Repeated {
		return nil, "", v1.Body{}
	}
	if sig := fc.l.info.Literals[lit]; sig == nil || len(rowElems(sig.Errors)) > 0 {
		return nil, "", v1.Body{}
	}
	name := strings.TrimSuffix(s.form.name, "Owned") + "InPlace"
	body, err := v1.BodyOf(name)
	if err != nil || s.form.cb >= len(body.Params) || body.Params[s.form.cb].Func == nil {
		return nil, "", v1.Body{}
	}
	last, ok := list[len(list)-1].(*syntax.ExprStmt)
	if !ok {
		return nil, "", v1.Body{}
	}
	isHeld := func(x syntax.Expr) bool {
		id, ok := unparen(x).(*syntax.Ident)
		return ok && fc.l.info.Uses[id] == check.Object(held)
	}
	ip := &inPlaceLit{held: held, elem: s.elem, tail: last.X}
	switch len(body.Params[s.form.cb].Func.Results) {
	case 0:
		if !isHeld(last.X) {
			return nil, "", v1.Body{}
		}
	case 1:
		t, ok := unparen(last.X).(*syntax.TupleExpr)
		if !ok || len(t.Elts) != 2 || !isHeld(t.Elts[1]) {
			return nil, "", v1.Body{}
		}
		ip.result = fc.typeOf(t.Elts[0])
		p := fc.l.bodyPkg()
		if fc.l.isErrorValue(ip.result, p, p.OwnerOf(t.Elts[0])) {
			return nil, "", v1.Body{}
		}
	default:
		return nil, "", v1.Body{}
	}
	if !fc.l.takes("own-ref-in-place") {
		return nil, "", v1.Body{}
	}
	fc.l.took("own-ref-in-place")
	return ip, name, body
}

// adaptInPlace adapts fv, the in-place literal of the uniform shape
// (funcLitClosure, with the parameter p *T), to the in-place body's
// callback func(p *T) R, or func(p *T): it drops fv's error, which a
// literal with no error row never returns, as adaptPlainFunc does.
func (fc *funcCtx) adaptInPlace(fv string, ip *inPlaceLit, site syntax.Node) string {
	fv = fc.bindFunc(fv)
	return fc.envClosure(capturedEnv, "e", site, func(env string) (params []string, results, body string) {
		p := fc.scope.alloc("p")
		params = []string{p + " *" + fc.goType(ip.elem)}
		ind := strings.Repeat("\t", fc.depth+1)
		call := fv + "(" + env + ", " + p + ")"
		if ip.result == nil {
			return params, "", ind + "_, _ = " + call + "\n"
		}
		r := fc.scope.alloc("r")
		return params, " " + fc.goType(ip.result), ind + r + ", _ := " + call + "\n" + ind + "return " + r + "\n"
	})
}

// refSiteOf is the owned site of the call x, or nil.
func (fc *funcCtx) refSiteOf(x *syntax.CallExpr) *refSite {
	if fc.l.vals == nil || x == nil {
		return nil
	}
	return fc.l.vals.refSites[x]
}
