package lower

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Record updates (V7 for `..`; OWN1 UPDATE, fk-domains' check). A record
// literal with a base, T{..p, f: v}, holds every field of p's value but
// the ones it sets. Two facts follow, both under the value rule's
// reference (valueLowering=copy, TestValueRuleAgrees holds the owned rule
// to it):
//
//   - apart (baseDisjoint): the base holds no part of a field the literal
//     sets, so a read of p.f, with f set, shares nothing with what the base
//     gives the literal when no two fields of p's value share storage. An
//     unshared value (a let mut, a handed or owned parameter) has no such
//     sharing: each part entered it fresh (freshen: a second use of one
//     value is copied), as V3's in-place write on p.f already assumes.
//     Another value may hold one slice in two fields (Sim{A: xs, B: xs}
//     of a let), so there f's type must share no Map or slice with a field
//     the base keeps (mayShare, as disjointRead). So in
//     Sim{..m, Broken: m.Broken.Append(n)} the base and the Append are
//     apart, and the literal is fresh when m is (freshFrom: broke's result
//     shares no storage but m's, so at = broke(at, n) hands at over).
//   - handed over (handedBase): a rebinding p = T{..p, …} of a let mut p
//     ends p's old value at the statement, as V7's p = f(…, p, …) does
//     (handedArg): later uses read the new value, which holds the old
//     value's storage alone, so the base is not copied (u := p; u.f = v;
//     p = u, as hand Go writes p.f = v). Every other use of p in the
//     statement must be apart from the base, and every use of p sits in
//     the statement's frame.
//
// Prior art: Rust's struct update syntax `T { f: v, ..p }` moves p's
// remaining fields (p is consumed unless they are Copy); OCaml's
// `{ p with f = v }` and Elm's `{ p | f = v }` share the unchanged fields
// with p, which immutability makes safe; Koka and Lean reuse p's cell in
// place when its reference count is one (Perceus, functional but in
// place), which handedBase decides statically.

// handedBase reports the base of lit when lit is the whole value of a
// rebinding p = T{..p, …} of a let mut p (above), else nil.
func (w *valueWalk) handedBase(lit *syntax.CompositeLit) syntax.Expr {
	if !valueOwned() || valueMutant == "update-base-off" || lit.Base == nil {
		return nil
	}
	base, ok := unparen(lit.Base).(*syntax.Ident)
	if !ok {
		return nil
	}
	parent, child := w.unparenParent(lit)
	s, ok := parent.(*syntax.AssignStmt)
	if !ok || s.Tok != syntax.ASSIGN || len(s.Lhs) != 1 || len(s.Rhs) != 1 || s.Rhs[0] != child {
		return nil
	}
	lhs, ok := unparen(s.Lhs[0]).(*syntax.Ident)
	if !ok {
		return nil
	}
	v, ok := w.info.Uses[lhs].(*check.Var)
	if !ok || w.info.Uses[base] != check.Object(v) {
		return nil
	}
	vv := w.varOf(v)
	if !vv.mut || vv.ptr {
		return nil
	}
	var frame *vframe
	for _, o := range vv.occs {
		if o.id == lhs {
			frame = o.frame
		}
	}
	for _, o := range vv.occs {
		if o.frame != frame {
			return nil
		}
		if o.id != lhs && o.id != base && o.pre > w.pre[s] && o.pre < w.post[s] && !w.baseDisjoint(base, o.id, true) {
			return nil
		}
	}
	return lit.Base
}

// handBases marks each base handedBase hands over (vf.handed, as V7's
// arguments): fresh and freshen take it as it is, and the escapes do not
// copy it.
func (w *valueWalk) handBases() {
	if w.root == nil || w.root.node == nil {
		return
	}
	syntax.Inspect(w.root.node, func(n syntax.Node) bool {
		if lit, ok := n.(*syntax.CompositeLit); ok {
			if b := w.handedBase(lit); b != nil {
				w.vf.handed[b] = true
				w.vf.handed[unparen(b)] = true
			}
		}
		return true
	})
}

// baseDisjoint reports whether base, a use of a variable as the base of a
// record literal, and read, a use of the same variable that heads a field
// path p.f…, are apart: the literal sets f, and the variable's value is
// unshared or f's type can share no Map or slice with a field the literal
// takes from the base (above).
func (w *valueWalk) baseDisjoint(base, read *syntax.Ident, unshared bool) bool {
	if !valueOwned() || valueMutant == "update-base-blind" || base == read {
		return false
	}
	parent, child := w.unparenParent(base)
	lit, ok := parent.(*syntax.CompositeLit)
	if !ok || lit.Base != child {
		return false
	}
	sel, ok := w.parent[read].(*syntax.SelectorExpr)
	if !ok || syntax.Node(sel.X) != syntax.Node(read) || w.dotCall(read) != nil {
		return false
	}
	n, ok := w.typeOf(base).(*check.Named)
	if !ok || n.Obj == nil || n.Obj.Pkg == nil || n.Obj.Pkg.Host() {
		return false
	}
	st, ok := n.Underlying().(*check.Struct)
	if !ok {
		return false
	}
	set := map[string]bool{}
	for _, el := range lit.Elts {
		kv, ok := el.(*syntax.KeyValueExpr)
		if !ok {
			return false
		}
		key, ok := kv.Key.(*syntax.Ident)
		if !ok {
			return false
		}
		set[key.Name] = true
	}
	if !set[sel.Sel.Name] {
		return false
	}
	if unshared {
		return true
	}
	ft := w.typeOf(sel)
	for _, f := range st.Fields {
		if !set[f.Name] && w.l.mayShare(ft, f.Type) {
			return false
		}
	}
	return true
}
