package check

import (
	"fmt"
	"slices"

	"ergo.local/prototype/internal/sketch/syntax"
)

// Resource types and mode crossing (#197 L8 A1; resources.md R1, R22,
// R34, R40; plan 1.2). Ownership is a mode, not a type mark: the
// ownership rules apply only to a value whose type holds a resource, and
// every other type crosses (OxCaml's mode crossing). One property decides
// it, in one place:
//
//  1. Does not cross: a type with a checked Close() (one parameter, the
//     receiver; no result; no written failure row; no type parameter of its
//     own), and an operation type with a Close() operation of that shape
//     (R1). An operation type whose operation takes a parameter (a written
//     `takes`) does not cross when that parameter's type does not cross at
//     the instance: queue.Queue[Res] holds the values pushed into it.
//  2. A record, union, tuple, slice or Map crosses exactly when every
//     field, variant, element (and key) crosses; a generic record's type
//     arguments count as its elements (a phantom parameter is
//     conservative): Stack[int] crosses, Stack[Res] does not.
//  3. Recursion: a back edge counts as no resource yet; a cycle holds one
//     only when a member holds one directly (the least fixpoint).
//  4. A function value crosses (R33), a borrow *T crosses (it owns
//     nothing; types.md, Borrows), and so does an operation type with no
//     Close and no taking operation: a shared handle (queue.Queue[int],
//     actor.Actor).
//  5. A type parameter: holdsResource treats it as crossing (the concrete
//     question), and mayHoldResource as a resource exactly when it is
//     marked own, [T own] (types.md, Generics 9; EXM2): the body of such a
//     declaration is checked as if T were one, and an unmarked T is plain
//     data. mayHoldAny counts every type parameter, for the facts that read
//     a written own on a parameter of T (a `takes` of a T has effect).
//  6. A host (Go) type does not cross when its method set has Close()
//     or Close() error (IG9, hostres.go), nor does go.Ref[T] of one (its
//     type argument); any other host type crosses.
//
// The walk is the holdsTask walk (taskescape.go): Tarjan's components over
// interned type identity, memoized per finished component, one memo per
// mode, linear in the type graph (resSteps counts its visits).
//
// Rules that read it in A1: a resource map key is S112 (R40); a resource
// converted to an operation type with no release (releasable) is S108
// (R22, typeops.go);
// a type whose zero value would be a resource is not defaultable
// (typeops.go, letZero); a written `takes` on a crossing parameter is
// S110.
//
// Prior art: OxCaml's mode crossing and with-bounds (a type crosses when
// its parts do); Rust's auto traits are the same coinductive walk; Swift's
// ~Copyable is a written mark the owner declined (q56).

// holdsResource reports whether a value of type t holds a resource, a type
// parameter counting as plain data.
func (c *checker) holdsResource(t Type) bool {
	w := resWalk{c: c}
	h, _ := w.visit(t)
	return h
}

// mayHoldResource is holdsResource with each type parameter marked own
// counted as a resource: the question inside a generic declaration.
func (c *checker) mayHoldResource(t Type) bool {
	w := resWalk{c: c, mode: resOwn}
	h, _ := w.visit(t)
	return h
}

// mayHoldAny is holdsResource with every type parameter counted as a
// resource, marked or not: whether a written own on a parameter of T
// can have effect at some instance.
func (c *checker) mayHoldAny(t Type) bool {
	w := resWalk{c: c, mode: resAny}
	h, _ := w.visit(t)
	return h
}

// The resource walk's modes: how a type parameter counts.
const (
	resConcrete = iota // as plain data
	resOwn             // as a resource when it is marked own
	resAny             // as a resource
)

// releasable reports whether t has a release (resources R1, R13): it
// holds a resource and dropOf derives its release. The one definition of
// "has a release": an operation type that only keeps the values it takes
// holds a resource but has none. R22 reads it at a conversion and at an
// instantiation; the ownership pass reports its absence on an owned value.
func (c *checker) releasable(t Type) bool {
	if !c.holdsResource(t) {
		return false
	}
	d, _ := c.dropOf(t)
	return d != nil
}

// crosses reports whether ownership means nothing for a value of type t.
func (c *checker) crosses(t Type) bool { return !c.holdsResource(t) }

type resWalk struct {
	c     *checker
	mode  int
	nodes map[int32]*taskNode
	stack []int32
	next  int
}

func (w *resWalk) memo() map[int32]bool {
	if w.c.resMemo[w.mode] == nil {
		w.c.resMemo[w.mode] = map[int32]bool{}
	}
	return w.c.resMemo[w.mode]
}

// visit returns whether t holds a resource as far as the walk knows, and
// t's low link (taskWalk.visit's protocol).
func (w *resWalk) visit(t Type) (bool, int) {
	c := w.c
	c.resSteps++
	switch t := t.(type) {
	case *TypeParam:
		return w.mode == resAny || w.mode == resOwn && t.Own, noLow
	case *Named:
		if t.foreign {
			return false, noLow
		}
		if t.Obj != nil && t.Obj.Pkg != nil && t.Obj.Pkg.Host() {
			// A Go type is a resource when its method set has Close() or
			// Close() error (IG9, hostres.go); its fields are Go's.
			if c.hostClose(t) != nil {
				return true, noLow
			}
			if it := asInterface(t); it != nil && c.hostCloseOp(t, it) != nil {
				return true, noLow
			}
			return false, noLow
		}
	case *Slice, *Array, *Map, *Tuple, *Struct, *Union, *Interface:
	default:
		// A basic type, a borrow, a row and a function type cross.
		return false, noLow
	}
	id, infer := c.types.intern(t)
	memo := w.memo()
	if h, ok := memo[id]; ok {
		return h, noLow
	}
	if n := w.nodes[id]; n != nil {
		if n.onStack {
			return n.holds, n.index
		}
		return n.holds, noLow
	}
	if w.nodes == nil {
		w.nodes = map[int32]*taskNode{}
	}
	n := &taskNode{index: w.next, low: w.next, onStack: true, final: !infer}
	w.next++
	w.nodes[id] = n
	w.stack = append(w.stack, id)
	edge := func(u Type) {
		if n.holds {
			return
		}
		h, low := w.visit(u)
		n.holds = n.holds || h
		n.low = min(n.low, low)
	}
	// operations reads an operation type's body; sub maps a generic
	// declaration's type parameters to the instance's arguments.
	operations := func(it *Interface, sub map[*TypeParam]Type) {
		for _, m := range it.Methods {
			if m.Sig == nil {
				continue
			}
			for _, i := range m.Sig.Takes {
				if i >= 0 && i < len(m.Sig.Params) {
					pt := m.Sig.Params[i].Type
					if len(sub) > 0 {
						pt = c.subst(pt, sub)
					}
					edge(pt)
				}
			}
		}
	}
	switch t := t.(type) {
	case *Named:
		o := t.origin()
		switch {
		case o.state != 2:
			n.final = false
		case c.implementsCloser(t):
			n.holds = true
		default:
			switch ou := o.underlying().(type) {
			case *Interface:
				// The declared operations, a taking operation's parameter
				// read at this instance.
				var sub map[*TypeParam]Type
				for i, tp := range o.TParams {
					if i < len(t.TArgs) && t.TArgs[i] != tp {
						if sub == nil {
							sub = map[*TypeParam]Type{}
						}
						sub[tp] = t.TArgs[i]
					}
				}
				operations(ou, sub)
			case *Signature:
			default:
				for _, a := range t.TArgs {
					edge(a)
				}
				// The declared body, as holdsTask reads it: a growing
				// generic stays a finite graph. Its type parameters stand
				// for the arguments above, so the generic walk reads the
				// body as the concrete one does.
				if w.mode != resConcrete {
					n.holds = n.holds || c.holdsResource(o.underlying())
				} else {
					edge(o.underlying())
				}
			}
		}
	case *Slice:
		edge(t.Elem)
	case *Array:
		edge(t.Elem)
	case *Map:
		edge(t.Key)
		edge(t.Elem)
	case *Tuple:
		for _, e := range t.Types {
			edge(e)
		}
	case *Struct:
		for _, f := range t.Fields {
			edge(f.Type)
		}
	case *Union:
		for _, v := range t.Variants {
			edge(v)
		}
	case *Interface:
		operations(t, nil)
	}
	if n.low < n.index {
		return n.holds, n.low
	}
	i := len(w.stack) - 1
	for w.stack[i] != id {
		i--
	}
	members := w.stack[i:]
	holds, final := false, true
	for _, m := range members {
		holds = holds || w.nodes[m].holds
		final = final && w.nodes[m].final
	}
	for _, m := range members {
		mn := w.nodes[m]
		mn.holds, mn.onStack = holds, false
		if final {
			memo[m] = holds
		}
	}
	w.stack = w.stack[:i]
	return holds, noLow
}

// closeMethod returns n's checked Close (R1): a function Close whose one
// parameter is the receiver, with no result, no written failure row and no
// type parameter of its own; nil when n has none. A Close with a failure
// row is closeFacts' R2 error and makes no resource. Only a type that
// implements Closer has one: a function named Close on any other type is
// an ordinary function (R1).
func (c *checker) closeMethod(n *Named) *Func {
	if !c.implementsCloser(n) {
		return nil
	}
	return c.closeFunc(n)
}

// closeFunc is n's function Close of the release shape, declared or not:
// the release a Closer clause names (checkImplementsClauses).
func (c *checker) closeFunc(n *Named) *Func {
	f := n.method(c.closeName())
	if f == nil || f.owner == nil {
		return nil
	}
	sig := f.Sig
	if sig == nil {
		sig = c.funcSig(f)
	}
	if sig == nil || len(sig.Params) != 1 || len(sig.Results) != 0 || sig.Fallible {
		return nil
	}
	recv := sig.Params[0].Type
	if p, ok := recv.(*Pointer); ok {
		recv = p.Elem
	}
	rn, ok := recv.(*Named)
	if !ok || ownTypeParam(rn, f) != nil {
		return nil
	}
	return f
}

// zeroHoldsResource reports whether the zero value of t would be a resource:
// a type with a checked Close, or a tuple holding one. An empty slice or Map
// holds nothing.
func (c *checker) zeroHoldsResource(t Type) bool {
	switch u := t.(type) {
	case *Named:
		if c.closeMethod(u) != nil {
			return true
		}
		if tup, ok := u.underlying().(*Tuple); ok {
			return c.zeroHoldsResource(tup)
		}
	case *Tuple:
		for _, e := range u.Types {
			if c.zeroHoldsResource(e) {
				return true
			}
		}
	}
	return false
}

// resourceSite is a place A1's late pass decides once every Close is known:
// a written map key type or a parameter a written takes clause names.
type resourceSite struct {
	file *fileInfo
	at   syntax.Node
	t    Type
	name string // the taken parameter; "" for a map key
}

// takesClause resolves a written takes clause against sig's parameters.
// method is true in an operation type, where a bare takes names the value
// the operation is called on.
func (c *checker) takesClause(u *syntax.TakesClause, sig *Signature, method bool, hostRecv string) {
	if c.takesSeen == nil {
		c.takesSeen = map[*syntax.TakesClause]bool{}
	}
	first := !c.takesSeen[u]
	c.takesSeen[u] = true
	if first {
		// The clause is retired (q168): its facts still hold so that one
		// diagnostic says it, and ergo fix rewrites it.
		c.errorf(u, CodeType, "takes is gone: write own before the type of each parameter the callee keeps, as in r own Res, and before an operation that keeps its receiver, as in own Close(); ergo fix rewrites it")
	}
	sites := first
	first = false // the clause's own errors are the one above
	if len(u.Names) == 0 {
		if method {
			sig.TakesSelf = true
		}
		return
	}
	seen := map[string]bool{}
	for _, id := range u.Names {
		if hostRecv != "" && id.Name == hostRecv {
			if seen[id.Name] && first {
				c.errorf(made(c, id, syntax.Node(u)), CodeType, "takes names %s twice", id.Name)
			}
			seen[id.Name] = true
			sig.TakesSelf = true
			continue
		}
		at := -1
		for i, p := range sig.Params {
			if p.Name == id.Name && id.Name != "_" {
				at = i
				break
			}
		}
		switch {
		case at < 0:
			if first {
				c.errorf(made(c, id, syntax.Node(u)), CodeType, "takes %s names no parameter", id.Name)
			}
			continue
		case seen[id.Name]:
			if first {
				c.errorf(made(c, id, syntax.Node(u)), CodeType, "takes names %s twice", id.Name)
			}
			continue
		}
		seen[id.Name] = true
		sig.Takes = append(sig.Takes, at)
		if sites {
			c.resourceSites = append(c.resourceSites, resourceSite{file: c.cur, at: made(c, id, syntax.Node(u)), t: sig.Params[at].Type, name: id.Name})
		}
	}
}

// ownParams reads the mode word own on a parameter field whose n
// parameters are the last n of sig (audit CSX §4.3, q168): own on a
// function value lets the callee keep it (escaping; writtenParamType
// reads the word), and on any other value the callee takes it, as
// `takes p` says. The facts are the clause's: Signature.Takes, and the
// late S110 of a taken parameter whose type crosses.
func (c *checker) ownParams(field *syntax.Field, sig *Signature, n int) {
	first := !c.ownSeen[field]
	if c.ownSeen == nil {
		c.ownSeen = map[*syntax.Field]bool{}
	}
	c.ownSeen[field] = true
	for k := len(sig.Params) - n; k < len(sig.Params); k++ {
		p := sig.Params[k]
		if _, fn := under(p.Type).(*Signature); fn || isInvalid(p.Type) {
			continue
		}
		if slices.Contains(sig.Takes, k) {
			continue
		}
		sig.Takes = append(sig.Takes, k)
		if first {
			c.resourceSites = append(c.resourceSites, resourceSite{file: c.cur, at: field, t: p.Type, name: p.Name})
		}
	}
}

// mapKeySite records a written map key type for the late R40 check.
func (c *checker) mapKeySite(x syntax.Expr, k Type) {
	if c.mapKeysSeen == nil {
		c.mapKeysSeen = map[syntax.Expr]bool{}
	}
	if c.mapKeysSeen[x] {
		return
	}
	c.mapKeysSeen[x] = true
	c.resourceSites = append(c.resourceSites, resourceSite{file: c.cur, at: x, t: k})
}

// checkResourceTypes decides the recorded sites once every signature and
// body is checked: a resource map key is S112 (R40), and so is a key of
// an own type parameter (types.md, Generics 9); a taken parameter whose
// type crosses is S110.
func (c *checker) checkResourceTypes() {
	saved := c.cur
	defer func() { c.cur = saved }()
	for _, s := range c.resourceSites {
		if s.t == nil || isInvalid(s.t) {
			continue
		}
		c.cur = s.file
		if s.name == "" {
			if c.mayHoldResource(s.t) {
				c.errorf(s.at, "S112", "map key type %s holds a resource, and a map key has no owner to release it (resources R40); key the map by a plain value, such as an id", s.t)
			}
			continue
		}
		if !c.mayHoldAny(s.t) && !c.pkg.Host() {
			c.errorf(s.at, CodeUnused, "takes %s has no effect: %s is not a resource", s.name, s.t)
		}
	}
	c.checkOwnershipSites()
	c.checkKeepBodies() // SPIKE (keepspike.go)
}

// providerAssignability is assignability for a provider that implements a
// capability (a context entry, a builder, a law's provider): the with that
// builds the provider owns and releases it through its own Close (resources
// R24, R25), so R22 does not apply; the capability's value lends it.
func (c *checker) providerAssignability(v, t Type) (assignment, string) {
	saved := c.providing
	c.providing = true
	defer func() { c.providing = saved }()
	return c.assignability(v, t)
}

// resourceIntoCrossingText is R22's refusal: a resource converted to an
// operation type that crosses would never be released. Only an operation
// type that includes Closer releases (R1), whatever operations it lists,
// so the repair it names is `..Closer` in that type: at its declaration
// when this package declares it, in its package otherwise, and a type
// that includes it when the target has no declaration of its own.
func (c *checker) resourceIntoCrossingText(v, t Type) string {
	repair, ok := c.closerRepair(t)
	if !ok {
		repair = fmt.Sprintf("convert it to an operation type that includes Closer instead of %s", t)
	}
	return fmt.Sprintf("%s is a resource and %s does not include Closer, so the value would never be released (resources R22); %s", v, t, repair)
}

// closerRepair is the repair of an operation type t that releases nothing
// because it does not include Closer (R1; R13, R22): `..Closer` in t, at
// its declaration when this package declares it, in its package otherwise.
// ok is false when t has no declaration of its own.
func (c *checker) closerRepair(t Type) (string, bool) {
	n, ok := t.(*Named)
	if !ok || n.origin().Obj == nil {
		return "", false
	}
	tn := n.origin().Obj
	switch {
	case tn.Pkg == c.pkg && tn.Decl != nil && tn.file != nil:
		line, col := tn.file.syntax.Position(tn.Decl.Name.Pos())
		at := fmt.Sprintf("%d:%d", line, col)
		if name := tn.file.syntax.Name; name != "" {
			at = name + ":" + at
		}
		return fmt.Sprintf("add ..Closer to %s (%s)", tn.Name, at), true
	case tn.Pkg != nil:
		return fmt.Sprintf("add ..Closer to %s in package %s", tn.Name, tn.Pkg.Path), true
	}
	return "", false
}

// R22 at an instantiation (16a fix r4). A type parameter whose
// constraint is an operation type is the conversion R22 decides, made
// once for the whole generic body: the body uses its values through that
// operation type only. So a type argument that holds a resource is
// admitted only for a constraint that has a release (releasable, R1/R13:
// a Close() operation; an operation that only takes the value keeps it
// and releases nothing, 16a fix r5): any other constraint would let the
// body use the value, and the values it yields, as plain data that is
// never released. One rule at every instantiation: a call (written or
// inferred type arguments), a generic type, a generic function value and
// a method of a generic type all record the site where they check the
// constraint (recordOwnership). A type argument that is a resource only
// through the enclosing function's own type parameter, and a conversion
// of such a value to an operation type in a generic body, are decided
// the same way: the mark makes the parameter a resource there (types.md,
// Generics 9).

// ownershipSite is a type, from, that meets an operation type without a
// Close, to: a type argument (tp is its type parameter of the generic
// declaration name) or a conversion in a generic body (tp nil).
type ownershipSite struct {
	file     *fileInfo
	at       syntax.Node
	name     string
	tp       *TypeParam
	from, to Type
}

type ownershipKey struct {
	at syntax.Node
	tp *TypeParam
}

// recordOwnership records the type arguments of an instantiation of name
// at at whose constraint is an operation type; the late pass decides them
// once every Close is known.
func (c *checker) recordOwnership(name string, tparams []*TypeParam, targs []Type, at syntax.Node) {
	if c.silent > 0 || at == nil {
		return
	}
	m := paramMap(tparams, targs)
	for i, tp := range tparams {
		if i >= len(targs) || tp.Kind != KindType || tp.Constraint == nil || targs[i] == nil {
			continue
		}
		cons := c.subst(tp.Constraint, m)
		if it := asInterface(cons); it == nil || it.Set != SetAll || len(it.Methods) == 0 {
			continue
		}
		c.addOwnershipSite(ownershipSite{file: c.cur, at: at, name: name, tp: tp, from: targs[i], to: cons})
	}
}

// recordConversion records a value of type v that assignability put into
// the operation type t, when v is a resource only through a type
// parameter: the conversion is a copy site of that parameter.
func (c *checker) recordConversion(x syntax.Expr, v, t Type) {
	if c.silent > 0 || x == nil || c.providing || c.hostLendArg(t) || !namesTypeParam(v) {
		return
	}
	if it := asInterface(t); it == nil || it.Set != SetAll || len(it.Methods) == 0 {
		return
	}
	c.addOwnershipSite(ownershipSite{file: c.cur, at: x, from: v, to: t})
}

// namesTypeParam reports whether t is built from a type parameter.
func namesTypeParam(t Type) bool {
	found := false
	eachTypeParam(t, func(*TypeParam) { found = true })
	return found
}

func (c *checker) addOwnershipSite(s ownershipSite) {
	k := ownershipKey{s.at, s.tp}
	if c.ownershipSeen[k] {
		return
	}
	if c.ownershipSeen == nil {
		c.ownershipSeen = map[ownershipKey]bool{}
	}
	c.ownershipSeen[k] = true
	c.ownershipSites = append(c.ownershipSites, s)
}

// checkOwnershipSites refuses a type argument that is a resource, or an
// own type parameter, for a constraint that has no release (S108, R22),
// and a value of an own type parameter converted to such an operation
// type in a generic body.
func (c *checker) checkOwnershipSites() {
	for _, s := range c.ownershipSites {
		if containsInvalid(s.from) || containsInvalid(s.to) {
			continue
		}
		if s.tp == nil && c.holdsResource(s.from) {
			continue // a concrete conversion: assignability decided it (R22)
		}
		if s.tp != nil && c.keepTP[s.tp] {
			continue // SPIKE: a keep parameter lends (keepspike.go)
		}
		if c.mayHoldResource(s.from) && !c.releasable(s.to) {
			c.cur = s.file
			if s.tp == nil {
				c.errorf(s.at, CodeType, "%s; its type parameter is marked own (types.md, Generics 9)", c.resourceIntoCrossingText(s.from, s.to))
				continue
			}
			c.errorf(s.at, CodeType, "%s does not satisfy the constraint %s of %s: %s (types.md, Generics 2)", s.from, s.to, s.tp.Name, c.resourceIntoCrossingText(s.from, s.to))
		}
	}
	c.checkOwnMarks()
}

// ownMarkSite is a type argument, arg, bound to the type parameter tp of
// the generic declaration name at at. typ marks a generic type's own tp,
// which an unmarked type parameter may not fill.
type ownMarkSite struct {
	file *fileInfo
	at   syntax.Node
	name string
	tp   *TypeParam
	arg  Type
	typ  bool
}

// recordOwnMark records each type argument of an instantiation for the
// late own-mark check.
func (c *checker) recordOwnMark(name string, tparams []*TypeParam, targs []Type, at syntax.Node) {
	if c.silent > 0 || at == nil {
		return
	}
	for i, tp := range tparams {
		if i >= len(targs) || tp.Kind != KindType || tp.Own || targs[i] == nil || languageParam(tp) {
			continue
		}
		c.ownMarkSites = append(c.ownMarkSites, ownMarkSite{file: c.cur, at: at, name: name, tp: tp, arg: targs[i]})
	}
}

// recordTypeMark records each own parameter of a generic type's instance
// written in the type's own package, for the late check that the type's
// mark is required of its functions (types.md, Generics 9): Box[T] with
// Box's T own needs T own there. Another package's use is decided at its
// calls, as any unmarked T is.
func (c *checker) recordTypeMark(n *Named, targs []Type, at syntax.Node) {
	if c.silent > 0 || at == nil || n.Obj == nil || n.Obj.Pkg != c.pkg {
		return
	}
	name, tparams := n.Obj.Name, n.TParams
	for i, tp := range tparams {
		if i >= len(targs) || tp.Kind != KindType || !tp.Own || targs[i] == nil {
			continue
		}
		c.ownMarkSites = append(c.ownMarkSites, ownMarkSite{file: c.cur, at: at, name: name, tp: tp, arg: targs[i], typ: true})
	}
}

// checkOwnMarks refuses an instantiation that binds a resource, or a
// value of the caller's own type parameter, to a type parameter that is
// not marked own (S108; types.md, Generics 9): the call reads the
// callee's signature, never its body.
func (c *checker) checkOwnMarks() {
	seen := map[ownershipKey]bool{}
	for _, s := range c.ownMarkSites {
		if s.typ {
			c.checkTypeMark(s, seen)
			continue
		}
		if containsInvalid(s.arg) || !c.mayHoldResource(s.arg) || seen[ownershipKey{s.at, s.tp}] {
			continue
		}
		if c.keepTP[s.tp] {
			continue // SPIKE: a keep parameter lends; its body cannot keep it past the result (keepspike.go)
		}
		seen[ownershipKey{s.at, s.tp}] = true
		if c.recordOwnLegacy(s.tp) {
			continue // ergo fix: the old inference admitted it, and the fix writes the mark
		}
		c.cur = s.file
		c.errorf(s.at, CodeType, "%s cannot take %s as its %s: %s is not marked own, so it binds plain data only; write [%s own] where %s declares it, which holds its body to a resource's rules (types.md, Generics 9)", s.name, s.arg, s.tp.Name, s.tp.Name, s.tp.Name, s.name)
	}
}

// checkTypeMark refuses a generic type's own parameter filled by an
// unmarked type parameter of the declaration that writes the instance: the
// type's mark is required of its functions, so a value of Box[T] that may
// hold a resource is read under a resource's rules (S108; Generics 9).
func (c *checker) checkTypeMark(s ownMarkSite, seen map[ownershipKey]bool) {
	q, ok := s.arg.(*TypeParam)
	if !ok || q.Kind != KindType || q.Own || languageParam(q) || seen[ownershipKey{s.at, s.tp}] {
		return
	}
	seen[ownershipKey{s.at, s.tp}] = true
	if c.recordOwnLegacy(q) {
		return // ergo fix writes the mark on q
	}
	c.cur = s.file
	c.errorf(s.at, CodeType, "%s marks its %s own, so %s[%s] may hold a resource, and %s is not marked own; write [%s own] where %s is declared, which holds its uses to a resource's rules (types.md, Generics 9)", s.name, s.tp.Name, s.name, q.Name, q.Name, q.Name, q.Name)
}

// languageParam reports a type parameter of a language type, the
// prelude's Option[T] and Some[T] and go.Ref[T]: it admits a resource with
// no mark, as []T and Map[K, V] do (types.md, Generics 9).
func languageParam(tp *TypeParam) bool { return tp.lang }
