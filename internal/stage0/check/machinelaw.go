package check

import (
	"math/big"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Invariant laws (X2; types.md, Laws 13). `law Name always p` holds when
// every state a run of the machine reaches, its start included, satisfies
// p; `law Name sometimes p` holds when some reachable state does. p names
// a package function of type func(S) bool, S the machine's state, with no
// error and no capability row, and it is pure: its footprint is empty
// (rows.md, Footprints 2), so the explorer may call it at any state, any
// number of times, and a counterexample replays. The rule is the durable
// step's (durable.go), applied to a law's predicate. A liveness law
// (X-LIVE), `leadsto p q` or `never leadsto p q`, names two such
// predicates.

// checkLawPred checks the predicates of the invariant or liveness law law
// over the machine's state (nil when the machine was refused) and records
// the law for the purity check of checkLawPreds.
func (c *checker) checkLawPred(law *Law, state Type) {
	p := c.lawPredicate(law, law.Decl.Reach.Pred, state)
	if to := law.Decl.Reach.To; to != nil {
		q := c.lawPredicate(law, to, state)
		if p == nil || q == nil {
			return
		}
		law.To = q
	}
	if p == nil {
		return
	}
	law.Pred = p
	c.lawPreds = append(c.lawPreds, law)
}

// lawPredicate is the function id names, when it is a predicate of the
// machine's state; else it reports why and is nil.
func (c *checker) lawPredicate(law *Law, id *syntax.Ident, state Type) *Func {
	o := c.pkg.Scope.names[id.Name]
	if o == nil {
		c.errorf(id, CodeUnknown, "unknown function %s", id.Name)
		return nil
	}
	f, ok := o.(*Func)
	if !ok {
		c.errorf(id, CodeType, "%s is not a function; law %s %s names a pure function of the machine's state to bool (types.md, Laws 13)", id.Name, law.Name, law.Decl.Reach.Invariant)
		return nil
	}
	f.called = true
	c.pkg.Info.Uses[id] = f
	if isExtern(f) || f.Decl == nil || f.Decl.Body == nil {
		c.errorf(id, CodeType, "the predicate %s of law %s is a host function; a predicate is an Ergo function, so the checker sees that it is pure (types.md, Laws 13)", id.Name, law.Name)
		return nil
	}
	if state == nil || isInvalid(state) || f.Sig == nil {
		return nil
	}
	sig := f.Sig
	bad := len(sig.TParams) > 0 || len(sig.Params) != 1 || len(sig.Results) != 1
	if !bad {
		bad = !c.identical(sig.Params[0].Type, state) || !c.identical(sig.Results[0], Typ[Bool])
	}
	if !bad {
		bad = sig.Fallible || !c.types.resolve(sig.Errors).known(c.types).Empty() || !c.types.resolve(sig.Uses).known(c.types).Empty()
	}
	if bad {
		c.errorf(id, CodeType, "the predicate %s of law %s must have the type func(%s) bool, with no error or capability row: the explorer calls it at every state (types.md, Laws 13)", id.Name, law.Name, state)
		return nil
	}
	return f
}

// fairOf is the fairness machine tn declares for the variants of its
// signal (`fair weak V`, `fair strong V`; X-LIVE). Each entry is checked
// once: V names a variant of the signal, declared fair once.
func (c *checker) fairOf(tn *TypeName) map[*TypeName]string {
	if f, ok := c.fairs[tn]; ok {
		return f
	}
	out := map[*TypeName]string{}
	if c.fairs == nil {
		c.fairs = map[*TypeName]map[*TypeName]string{}
	}
	c.fairs[tn] = out
	spec, ok := tn.Decl.Spec.(*syntax.MachineType)
	n, _ := tn.Type.(*Named)
	if !ok || n == nil {
		return out
	}
	m, ok := n.Underlying().(*MachineType)
	if !ok {
		return out
	}
	saved := c.cur
	c.cur = tn.file
	defer func() { c.cur = saved }()
	u := asUnion(m.Signal)
	for _, e := range spec.Fair {
		id, _ := e.Value.(*syntax.Ident)
		if id == nil || e.Fair != "weak" && e.Fair != "strong" {
			continue // the parser refused it
		}
		v, ok := c.pkg.Scope.names[id.Name].(*TypeName)
		if !ok {
			c.errorf(id, CodeUnknown, "unknown type %s", id.Name)
			continue
		}
		c.pkg.Info.Uses[id] = v
		if u == nil {
			continue // the machine's signal was refused where it is written
		}
		found := false
		for _, x := range u.Variants {
			if vn, ok := x.(*Named); ok && vn.Obj == v {
				found = true
			}
		}
		switch _, dup := out[v]; {
		case !found:
			c.errorf(id, CodeType, "%s is not a variant of %s, the signal of machine %s", id.Name, m.Signal, tn.Name)
		case dup:
			c.errorf(id, CodeType, "fair %s is declared twice in machine %s", id.Name, tn.Name)
		default:
			out[v] = e.Fair
		}
	}
	return out
}

// graphWhy is why the explorer cannot see the whole graph of a machine
// with state state, signal signal and start inputs inputs: the state has
// no key, or the signal or an input cannot be listed; "" when it can. A
// liveness law is decided only there (X-LIVE). The rule is testplan's
// (KeyWhy, Domain), which the checker cannot import.
func (c *checker) graphWhy(state, signal Type, inputs []*Var) string {
	if why := keylessWhy(state, map[*Named]bool{}); why != "" {
		return "its state " + state.String() + " has no key: " + why
	}
	if listedCount(signal, map[*Named]bool{}) <= 0 {
		return "its signal " + signal.String() + " cannot be listed"
	}
	for _, p := range inputs {
		if listedCount(p.Type, map[*Named]bool{}) <= 0 {
			return "its start's input " + p.Name + " cannot be listed"
		}
	}
	return ""
}

// keylessWhy is why values of t have no key (testplan.KeyWhy), or "".
func keylessWhy(t Type, seen map[*Named]bool) string {
	all := func(ts []Type) string {
		for _, e := range ts {
			if why := keylessWhy(e, seen); why != "" {
				return why
			}
		}
		return ""
	}
	switch u := t.(type) {
	case *Basic:
		return ""
	case *Slice:
		return keylessWhy(u.Elem, seen)
	case *Map:
		return all([]Type{u.Key, u.Elem})
	case *Tuple:
		return all(u.Types)
	case *Union:
		if u.Row == nil {
			return all(u.Variants)
		}
	case *Named:
		if seen[u] {
			return ""
		}
		seen[u] = true
		if _, ok := GoRefElem(u); ok || u.Obj.Decl == nil || u.Obj.Pkg == nil || u.Obj.Pkg.Host() || IsGoError(u) {
			return u.String() + " is a Go type"
		}
		switch under := u.Underlying().(type) {
		case *Interface:
			return u.String() + " is an operation type"
		case *Struct:
			fs := make([]Type, len(under.Fields))
			for i, f := range under.Fields {
				fs[i] = f.Type
			}
			return all(fs)
		case *Union:
			return all(under.Variants)
		case *Basic, *Slice, *Map, *Tuple:
			return keylessWhy(under, seen)
		}
	}
	return t.String() + " holds a value with no key"
}

// listedCount is the number of values of t when they can be listed
// (testplan.Domain, at most testplan.TypeCap), else 0.
func listedCount(t Type, seen map[*Named]bool) int {
	const typeCap = 256
	product := func(ts []Type) int {
		n := 1
		for _, e := range ts {
			k := listedCount(e, seen)
			if k == 0 || n > typeCap/k {
				return 0
			}
			n *= k
		}
		return n
	}
	switch u := t.(type) {
	case *Basic:
		if u.Kind == Bool {
			return 2
		}
	case *Tuple:
		return product(u.Types)
	case *Named:
		if u.Orig == nil && u.Obj != nil && u.Obj.Constructor() != nil {
			return 0
		}
		if ref := RefinementOf(u); ref != nil {
			if ref.Len || ref.Count().Cmp(big.NewInt(typeCap)) > 0 {
				return 0
			}
			return int(ref.Count().Int64())
		}
		if seen[u] {
			return 0
		}
		seen[u] = true
		defer delete(seen, u)
		switch under := u.Underlying().(type) {
		case *Struct:
			ts := make([]Type, len(under.Fields))
			for i, f := range under.Fields {
				ts[i] = f.Type
			}
			return product(ts)
		case *Union:
			n := 0
			for _, v := range under.Variants {
				k := listedCount(v, seen)
				if k == 0 || n+k > typeCap {
					return 0
				}
				n += k
			}
			return n
		case *Basic:
			return listedCount(under, seen)
		}
	}
	return 0
}

// checkLawPreds reports each invariant or liveness law whose predicate is
// not pure: a capability it exercises, a task it starts or an opaque call,
// named at its first call (impureCall). It runs once the footprints are
// known.
func (c *checker) checkLawPreds() {
	for _, law := range c.lawPreds {
		preds := []struct {
			f  *Func
			id *syntax.Ident
		}{{law.Pred, law.Decl.Reach.Pred}}
		if law.To != nil {
			preds = append(preds, struct {
				f  *Func
				id *syntax.Ident
			}{law.To, law.Decl.Reach.To})
		}
		for _, p := range preds {
			f := p.f
			if f.Pkg == nil || f.Pkg.Info == nil {
				continue
			}
			fp, ok := f.Pkg.Info.Footprints[f.Decl]
			if !ok || fp.Empty() {
				continue
			}
			c.cur = law.file
			c.errorf(p.id, CodeType, "the predicate of law %s must be pure, since the explorer calls it at every state: %s (types.md, Laws 13)", law.Name, impureCall("predicate", f, fp))
		}
	}
}
