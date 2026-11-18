package lower

// IR builder: a call into an owning literal (refown.go, V6; FLIP F7
// FORK-OWNLIT). sync.Modify, or a Ref's Update, given a function literal
// written at the call, hands the literal the held value: the call is the
// owned form of its runtime body (RefModifyOwned, RefUpdateOwned), as the
// emitter's ownedRefCall writes it (on the IR, IR-OWN's ownedRefCall,
// ir_refown.go, which FORK-OWNLIT's form merged into at milestone 9),
//
//	rt.RefModifyOwned[T, R](r, <adapted literal>, func(v T) T { return <copy of v> }, fresh)
//
// its operands in order (the receiver first for an operation), the
// literal adapted as any std callback is (ir_adapt.go), then the copy
// function of T, which the cell calls under its lock when the value it
// holds is shared, and the value walk's proof that the literal's result is
// unshared. The literal's parameter is a fresh local of the value walk
// (handParams), so its body's copies are the facts the IR reads already
// (valueCopy). The in-place form (inPlaceOf; FORK-INPLACE) calls
// RefUpdateInPlace or RefModifyInPlace with the literal built in the
// callback's shape, func(p *T) R, whose held local is *p (inPlaceLit).
//
// Prior art: Swift's Array and Dictionary copy on write after a uniqueness
// test of their storage (isKnownUniquelyReferenced), the cell's shared flag
// here; Clojure's transients and Haskell's ST write a value in place while
// one owner holds it. Gleam, Elixir and ReScript have no shared mutable cell
// over mutable data in their std: an Agent's state is a persistent map.

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// ownedSiteCall is the call x, the owned site s, of a std function (c's
// Func) or of an operation of a std runtime type (c.Recv's, recv): list is
// its operands, the receiver first for an operation. It takes the fused
// form (fusedSite) in a program that starts no task, else the in-place
// form (inPlaceLit), else the owned form, which IR-OWN's ownedRefCall
// writes (ir_refown.go).
func (b *irBuilder) ownedSiteCall(x *syntax.CallExpr, c *check.Call, s *refSite, list []syntax.Expr, recv *check.Named, p irPos) ([]*irStmt, *irExpr, bool) {
	if s.lit == nil {
		irNo("owning site of a function value") // the mutant hand-nonliteral
	}
	name := s.form.name
	owned, err := runtimeBody(name)
	if err != nil {
		irNo("owning site without its owned body")
	}
	ip, ipName, ipBody := b.fc.inPlaceOf(s)
	if ip != nil {
		name, owned = ipName, ipBody // the in-place form (inPlaceLit)
	}
	if len(b.fc.captureOwners(x)) > 0 {
		irNo("call that captures owners")
	}
	var targs string
	var subst map[string]string
	if c.Kind == check.CallOp {
		// The owned function takes the receiver type's type arguments
		// (opCallExpr), each the Go type parameter of its position.
		n, ok := b.l.info.Types[c.Recv].(*check.Named)
		if !ok || len(n.TArgs) != len(owned.TypeParams) {
			irNo("owning site on a receiver of another shape")
		}
		var ts []string
		subst = map[string]string{}
		for i, a := range n.TArgs {
			ts = append(ts, b.goType(a, x))
			subst[owned.TypeParams[i].Name] = b.fc.goType(a)
		}
		targs = strings.Join(ts, ", ")
	} else {
		targs, subst = b.stdTypeArgs(owned, c, x)
	}
	cb := s.form.cb
	if x.Trailing != nil || len(owned.Params) != len(list)+2 || cb >= len(list) || owned.Params[cb].Func == nil {
		irNo("owning site of another shape")
	}
	for i, q := range owned.Params[:len(list)] {
		if i != cb && !b.operandFits(list[i], q.Type, subst) { // ir_operand.go
			irNo("std call with a converted operand")
		}
	}
	if failsHere(c) {
		irNo("fallible call with an empty row at its site")
	}
	if goValue(owned) && !b.sameGo(b.l.info.Types[x], owned.Results[0]) && !b.sameRT(b.l.info.Types[x], owned.Results[0], subst) {
		irNo("std call with a converted result")
	}
	if b.taskLocalOK(s, ip, list) {
		return b.fusedSite(s, ip, list, x, p, false)
	}
	if b.refSharedOK(s, ip, list) {
		return b.fusedSite(s, ip, list, x, p, true) // ir_refshared.go
	}
	if ip == nil {
		return b.ownedRefCall(x, c, s, list, recv, p) // ir_refown.go (IR-OWN)
	}
	// The literal is built in the callback's own shape, func(p *T) R: it
	// has no statements of its own, so the other operands keep their order
	// around it.
	rest := append(append([]syntax.Expr{}, list[:cb]...), list[cb+1:]...)
	pre, args := b.operands(rest)
	args = append(args[:cb:cb], append([]*irExpr{b.inPlaceLit(s, ip, p)}, args[cb:]...)...)
	args = append(args, b.cellCopy(s, p), &irExpr{K: "const", Pos: p, T: "bool", V: strconv.FormatBool(s.fresh)})
	if targs != "" {
		b.keepImport("var _ " + b.l.rt() + ".Site") // the instance's types may name the body's type parameters
	} else {
		b.keepImport("var _ = " + b.l.rtRef(name))
	}
	return pre, &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: name, V: targs, Args: args}, !owned.Pure
}

// inPlaceLit is the in-place literal of the owned site s (refown.go,
// inPlaceLit), as the emitter's funcLitClosure with fc.l.inPlace set and
// adaptInPlace write it, in the callback's shape func(p *T) R directly:
// the held local s is *p (b.held), the `let mut s = v` that binds it is
// not built, and the last value (s, or (x, s)) returns x alone, or
// nothing. The literal runs on the caller's environment, as the emitter's
// captured-environment adapter does.
func (b *irBuilder) inPlaceLit(s *refSite, ip *inPlaceLit, p irPos) *irExpr {
	if b.env < 0 {
		irNo("owning literal in place in a pure function")
	}
	l, lit := b.l, s.lit
	list := lit.Body.List
	gt := b.goType(ip.elem, lit)
	inner := b.fc.innerFuncCtx()
	inner.env = "env"
	inner.frame = newFrame(ip.result, true, framePolls(l.info, lit))
	inner.frame.unit = ip.result == nil
	fc, res, loops, tries, switches, label, law := b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law
	defer func() {
		b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law = fc, res, loops, tries, switches, label, law
	}()
	ptr := b.temp("p", "*"+gt, p)
	if b.held == nil {
		b.held = map[*check.Var]int{}
	}
	b.held[ip.held] = ptr
	defer delete(b.held, ip.held)
	b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law = inner, nil, 0, 0, 0, "", nil
	out := &irExpr{K: "func", Pos: p, T: "func(*" + gt + ")", Params: []int{ptr}}
	if frameFootprint(l.info, lit).EntryPoll && inner.frame.polls {
		out.Body = append(out.Body, b.poll(lit))
	}
	out.Body = append(out.Body, b.tail(list[1:len(list)-1], false)...) // ir_stmt.go
	e := b.pos(lit.Body, lit.Body.Rbrace)
	out.End = &e
	if ip.result != nil {
		x := unparen(ip.tail).(*syntax.TupleExpr).Elts[0]
		pre, v := b.value(x)
		out.Body = append(append(out.Body, pre...), &irStmt{K: "ret", Pos: b.pos(x, x.Pos()), X: v})
		out.T += " " + b.goType(ip.result, lit)
	}
	return out
}

// refLowering "locked" selects the reference lowering of ref-task-local:
// every owned site calls its locked runtime body (RefUpdateOwned, …), as
// the source path does. Set by a test, or by
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.refLowering=locked.
var refLowering string

// SetRefLowering sets refLowering for a test of another package (IR-OWN's
// properties hold the locked owned form, which ref-task-local bypasses in
// their programs) and returns the function that restores it.
func SetRefLowering(v string) (restore func()) {
	old := refLowering
	refLowering = v
	return func() { refLowering = old }
}

// taskLocalOK is the admission of the shortcut ref-task-local
// (FORK-REFFUSE): the owned site s, whose operands are list (the Ref, then
// the literal), runs fused, with no lock, when the program starts no task
// (programStarts) and its literal can run inline at the call: one named
// parameter, no effect (an empty footprint, so no poll and no capability),
// no error row, no return, function literal, trailing block, try or catch,
// no frame of its own, nothing it captures by copy or hands a task, and a
// last value an Update stores or a Modify's tuple (x, v) written out.
func (b *irBuilder) taskLocalOK(s *refSite, ip *inPlaceLit, list []syntax.Expr) bool {
	l := b.l
	if !l.takes("ref-task-local") || l.lib != "" || !b.inlineSite(s, ip, list) {
		return false
	}
	if b.programStarts() {
		return false
	}
	l.took("ref-task-local")
	return true
}

// inlineSite reports whether the site s's literal can run inline at the
// call (taskLocalOK, refSharedOK): one named parameter, no effect (an
// empty footprint, so no poll and no capability), no error row, no
// return, function literal, trailing block, try or catch, no frame of its
// own, nothing it captures by copy or hands a task, and a last value an
// Update stores or a Modify's tuple (x, v) written out.
func (b *irBuilder) inlineSite(s *refSite, ip *inPlaceLit, list []syntax.Expr) bool {
	l, lit := b.l, s.lit
	if lit == nil || len(list) != 2 || s.form.cb != 1 {
		return false
	}
	if !frameFootprint(l.info, lit).Empty() || l.info.TaskCaptures[lit] != nil || len(l.info.ValueCaptures[lit]) > 0 {
		return false
	}
	if sig := l.info.Literals[lit]; sig == nil || len(rowElems(sig.Errors)) > 0 {
		return false
	}
	leaves := false
	syntax.Inspect(lit.Body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.ReturnStmt, *syntax.FuncLit, *syntax.TryExpr, *syntax.CatchExpr:
			leaves = true
		case *syntax.CallExpr:
			leaves = leaves || n.Trailing != nil
		}
		return !leaves
	})
	if leaves || len(lit.Body.List) == 0 || l.bodyNeedsFrame(lit.Body.List) {
		return false
	}
	if ip == nil {
		v, _ := b.litParam(lit)
		if v == nil || l.ownsParams([]*check.Var{v}) {
			return false
		}
		last, ok := lit.Body.List[len(lit.Body.List)-1].(*syntax.ExprStmt)
		if !ok {
			return false
		}
		if strings.HasPrefix(s.form.name, "RefModify") {
			if t, ok := unparen(last.X).(*syntax.TupleExpr); !ok || len(t.Elts) != 2 {
				return false
			}
		}
	}
	return true
}

// plainSite is the call x as a site of the fused form when it is no owned
// site because its held value holds no Map or slice (holdsValue: a number,
// a record of numbers, GB's PCG state): an Update or a Modify whose
// callback is a literal written at the call. Nothing in such a value is
// shared, so its result is fresh and the copy RefHold takes copies the
// value. A held type with a type parameter is no plain site: an instance
// may hold a Map. The value analysis records no such site (refSites), so
// the locked call stays the text path's and the IR's ordinary one.
func (b *irBuilder) plainSite(x *syntax.CallExpr, c *check.Call) *refSite {
	l := b.l
	var recv check.Type
	if c.Recv != nil {
		recv = l.info.Types[c.Recv]
	}
	form, ok := l.ownedFormOf(c, recv, x)
	list := callOperands(x, c)
	if !ok || form.cb >= len(list) {
		return nil
	}
	lit, ok := unparen(list[form.cb]).(*syntax.FuncLit)
	if !ok {
		return nil
	}
	sig, ok := l.info.Types[lit].(*check.Signature)
	if !ok || len(sig.Params) != 1 {
		return nil
	}
	elem := sig.Params[0].Type
	if elem == nil || l.holdsValue(elem) || len(freeTypeParams(elem)) > 0 {
		return nil
	}
	return &refSite{lit: lit, call: x, elem: elem, form: form, fresh: true}
}

// fusedPlain is the plain site x (plainSite) fused at the call, when the
// program starts no task (taskLocalOK), or false: the call then lowers as
// any other.
func (b *irBuilder) fusedPlain(x *syntax.CallExpr, c *check.Call, p irPos) ([]*irStmt, *irExpr, bool, bool) {
	s := b.plainSite(x, c)
	if s == nil || failsHere(c) {
		return nil, nil, false, false
	}
	list := callOperands(x, c)
	shared := false
	if !b.taskLocalOK(s, nil, list) {
		if !b.refSharedOK(s, nil, list) {
			return nil, nil, false, false
		}
		shared = true
	}
	pre, e, eff := b.fusedSite(s, nil, list, x, p, shared)
	return pre, e, eff, true
}

// programStarts reports whether a package the program reaches may start a
// task (check.StartsTasks): the root, each library it reaches, or a Go
// package (import go) that is not pure.
func (b *irBuilder) programStarts() bool {
	l := b.l
	libs := l.libraries() // fills l.goPkgs too
	if check.StartsTasks(l.pkg) {
		return true
	}
	for _, p := range append(libs, l.goPkgs...) {
		if check.StartsTasks(p) {
			return true
		}
	}
	return false
}

// litParam is the one named parameter of the literal lit, or nil.
func (b *irBuilder) litParam(lit *syntax.FuncLit) (*check.Var, *syntax.Ident) {
	if lit.Type == nil || lit.Type.Params == nil {
		return nil, nil
	}
	var v *check.Var
	var at *syntax.Ident
	for _, field := range lit.Type.Params.List {
		for _, id := range field.Names {
			if v != nil || id.Name == "_" {
				return nil, nil
			}
			v, _ = b.l.info.Defs[id].(*check.Var)
			at = id
		}
	}
	return v, at
}

// fusedSite is the owned site s fused at the call (ref-task-local): with no
// lock, the literal's body runs inline on the held value,
//
//	r := <the Ref>
//	p := rt.RefHold[T](r, <copy of T>)      // poisoned until the release
//	<the literal's statements>             // the held local is *p (in place),
//	*p = <its stored value>                // or the parameter is a copy of *p
//	rt.RefRelease[T](r, fresh)
//
// and a Modify's value is the first element of the literal's tuple, put in
// a local before the store. A defect in the body leaves the Ref poisoned,
// as the locked forms do; a Get of the same Ref inside the body raises the
// poisoned defect where the locked forms would wait on their own lock.
func (b *irBuilder) fusedSite(s *refSite, ip *inPlaceLit, list []syntax.Expr, x *syntax.CallExpr, p irPos, shared bool) ([]*irStmt, *irExpr, bool) {
	hold, release := "RefHold", "RefRelease"
	if shared {
		hold, release = "RefEnter", "RefLeave" // ir_refshared.go
	}
	lit := s.lit
	gt := b.goType(s.elem, lit)
	pre, args := b.operands(list[:1])
	ref := b.temp("r", b.goType(b.l.info.Types[list[0]], x), p)
	pre = append(pre, &irStmt{K: "def", Pos: p, Local: ref, X: args[0]})
	refx := func() *irExpr { return &irExpr{K: "local", Pos: p, I: ref} }
	ptr := b.temp("p", "*"+gt, p)
	b.keepImport("var _ " + b.l.rt() + ".Site")
	fresh := &irExpr{K: "const", Pos: p, T: "bool", V: strconv.FormatBool(s.fresh)}
	if shared {
		// The shared form (ir_refshared.go): RefEnter is the lock, inlined;
		// RefDirty's test sends a poisoned or shared value to RefRepair.
		pre = append(pre,
			&irStmt{K: "def", Pos: p, Local: ptr, X: &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: hold, V: gt, Args: []*irExpr{refx()}}},
			&irStmt{K: "if", Pos: p, End: p, X: &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "RefDirty", V: gt, Args: []*irExpr{refx(), fresh}},
				Then: []*irStmt{{K: "expr", Pos: p, X: &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "RefRepair", V: gt, Args: []*irExpr{refx(), b.cellCopy(s, p)}}}}})
	} else {
		pre = append(pre, &irStmt{K: "def", Pos: p, Local: ptr, X: &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: hold, V: gt, Args: []*irExpr{refx(), b.cellCopy(s, p)}}})
	}
	held := func() *irExpr { return &irExpr{K: "deref", Pos: p, X: &irExpr{K: "local", Pos: p, I: ptr}} }
	stmts := lit.Body.List
	var body []syntax.Stmt
	var tail syntax.Expr
	if ip != nil {
		if b.held == nil {
			b.held = map[*check.Var]int{}
		}
		b.held[ip.held] = ptr
		defer delete(b.held, ip.held)
		body, tail = stmts[1:len(stmts)-1], ip.tail
	} else {
		v, id := b.litParam(lit)
		pre = append(pre, &irStmt{K: "def", Pos: b.pos(id, id.Pos()), Local: b.local(v, id), X: held()})
		body, tail = stmts[:len(stmts)-1], stmts[len(stmts)-1].(*syntax.ExprStmt).X
	}
	law := b.law
	b.law = nil
	defer func() { b.law = law }()
	pre = append(pre, b.tail(body, false)...) // ir_stmt.go
	var out *irExpr
	stored := tail
	if t, ok := unparen(tail).(*syntax.TupleExpr); ok && strings.HasPrefix(s.form.name, "RefModify") {
		x0 := t.Elts[0]
		xp, xv := b.value(x0)
		rt := b.l.info.Types[x]       // the Modify's R: x0 joins it (a variant its union)
		xv = b.assignedTo(x0, xv, rt) // ir_union.go
		r := b.temp("x", b.goType(rt, x), p)
		pre = append(append(pre, xp...), &irStmt{K: "def", Pos: p, Local: r, X: xv})
		out, stored = &irExpr{K: "local", Pos: p, I: r}, t.Elts[1]
	}
	if ip == nil {
		sp, sv := b.value(stored)
		sv = b.assignedTo(stored, sv, s.elem) // ir_union.go
		pre = append(append(pre, sp...), &irStmt{K: "store", Pos: p, X: held(), Y: sv})
	}
	end := &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: release, V: gt, Args: []*irExpr{refx(), fresh}}
	if shared {
		end.Args = end.Args[:1] // RefLeave: RefDirty took fresh
	}
	if out == nil {
		return pre, end, true
	}
	return append(pre, &irStmt{K: "expr", Pos: p, X: end}), out, true
}

// cellCopy is the copy function the owned body calls on a shared held
// value: func(v T) T { return <v copied as cloneValue copies it> }. Its
// site is the literal's body, no expression, so the copy is never a deep
// one by vals.deep: cloneValue's never is.
func (b *irBuilder) cellCopy(s *refSite, p irPos) *irExpr {
	site := syntax.Node(s.lit.Body)
	gt := b.goType(s.elem, site)
	v := b.temp("v", gt, p)
	body := b.copyOf(s.elem, site, &irExpr{K: "local", Pos: p, I: v}) // ir_copy.go
	return &irExpr{K: "func", Pos: p, End: &p, T: "func(" + gt + ") " + gt, Params: []int{v}, Body: []*irStmt{{K: "ret", Pos: p, X: body}}}
}
