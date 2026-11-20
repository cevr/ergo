package lower

// IR forms: the record update with a dead base (IR-FORMS IRF-4, spec §3.4).
//
// The builder writes a record update T{..s, F: v} as one literal of the
// named fields and the fields it keeps, read from the base (ir_update.go).
// It marks that literal as an update of its base local (markUpdate): the
// `update` form, held in memory beside the node until IRF-0's form kinds
// land, and erased to the literal itself. Two rules read the form where
// its base is dead, so the kept fields need not be copied:
//
//   - Same place. `s = T{..s, F: v}`, s a local: the named fields are
//     stored into s (updateAssign). Every value is computed before the
//     first store, so a value that reads s reads the old record.
//   - Through a call. A function f whose every result is its record
//     parameter s itself or an update of s (a "same-place" function,
//     inPlaceParam) gets a worker fInPlace that takes s by pointer and
//     stores the named fields into the caller's record (updateWorker). A
//     rebinding x = f(…x…), x a local, hands x over and calls the worker
//     with &x (updateCall). Its worker is f's IR body after a pass
//     (inPlaceBody): each result of an update becomes its stores, a
//     result of s becomes nothing, and any other read of s reads *s. When
//     the pass refuses, or f keeps its source body, the worker calls f:
//     *s = f(*s, …), which is f's own cost and never wrong.
//
// Go keeps a struct of more than four words in memory and copies it on
// every rebinding, so a six-field record updated in a loop copied the
// whole record three times a step (37.5 instructions against hand Go's
// 15.5 on the IR-FORMS probe `update`); a pointer worker that Go inlines
// stores one or two fields.
//
// Prior art: Koka's Perceus reuse and Roc's Reset/Reuse turn a dead
// value's rebuild into writes in place, decided on the compiler's own IR
// and never left to the host; GHC's worker/wrapper splits a function into
// a worker of a cheaper convention and a wrapper of the old one, as
// fInPlace beside f.
//
// The reference is updateFormLowering "off": no update form, f's callers
// call f, and a same-place rebinding builds its literal.

import (
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// updateFormLowering "off" is the reference (no update form). Set by a
// test (SetUpdateFormForTest) or by a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.updateFormLowering=off.
var updateFormLowering string

func updateFormOn() bool { return updateFormLowering != "off" }

// SetUpdateFormForTest turns the update form on or off and returns the
// function that restores the setting.
func SetUpdateFormForTest(on bool) func() {
	saved := updateFormLowering
	updateFormLowering = "off"
	if on {
		updateFormLowering = ""
	}
	return func() { updateFormLowering = saved }
}

// updateFact is the update form of a literal: its base local, and its
// first named elements (the fields the update writes) with their Go types.
type updateFact struct {
	base  int
	named int
	types []string
}

// markUpdate records lit, the IR of the update x of the record td, as an
// update form of its base, when the base is a local.
func (b *irBuilder) markUpdate(lit, base *irExpr, x *syntax.CompositeLit, td *typeDecl) {
	if base.K != "local" || !updateFormOn() {
		return
	}
	f := updateFact{base: base.I, named: len(x.Elts)}
	for _, key := range lit.Keys[:f.named] {
		for _, fl := range td.fields {
			if td.fieldName[fl.Name] == key {
				f.types = append(f.types, b.goType(fl.Type, x))
			}
		}
	}
	if len(f.types) != f.named {
		return
	}
	if b.updates == nil {
		b.updates = map[*irExpr]updateFact{}
	}
	b.updates[lit] = f
}

// stores is the update form u of base, written as stores into the place
// at: every named value into a temporary first (when there are several),
// then each store, in source order.
func (b *irBuilder) stores(lit *irExpr, u updateFact, at func() *irExpr, p irPos) []*irStmt {
	vals := lit.Elems[:u.named]
	var out []*irStmt
	if u.named > 1 {
		tmp := make([]*irExpr, u.named)
		for i, v := range vals {
			t := b.temp("u", u.types[i], p)
			out = append(out, &irStmt{K: "def", Pos: p, Local: t, X: v})
			tmp[i] = &irExpr{K: "local", Pos: p, I: t}
		}
		vals = tmp
	}
	for i, v := range vals {
		out = append(out, &irStmt{K: "store", Pos: p, X: &irExpr{K: "field", Pos: p, Name: lit.Keys[i], X: at()}, Y: v})
	}
	return out
}

// updateForm is the IR of the assignment s to the local i of v when it
// is a same-place update or a same-place call; done is false otherwise.
func (b *irBuilder) updateForm(s *syntax.AssignStmt, v *check.Var, i int, op string) ([]*irStmt, bool) {
	if op != "" {
		return nil, false
	}
	if out, done := b.updateAssign(s, v, i); done {
		return out, true
	}
	return b.updateCall(s, v, i)
}

// updateAssign is the IR of s = rhs, s the local i of v, when rhs is an
// update form of s itself: its stores into s. ok is false otherwise.
func (b *irBuilder) updateAssign(s *syntax.AssignStmt, v *check.Var, i int) ([]*irStmt, bool) {
	lit, isLit := unparen(s.Rhs[0]).(*syntax.CompositeLit)
	if !updateFormOn() || !isLit || lit.Base == nil {
		return nil, false
	}
	if id, ok := unparen(lit.Base).(*syntax.Ident); !ok || b.l.info.Uses[id] != v {
		return nil, false
	}
	pre, x := b.value(lit)
	p := b.pos(s, s.Pos())
	u, ok := b.updates[x]
	if !ok || u.base != i {
		return append(pre, &irStmt{K: "set", Pos: p, Local: i, X: x}), true // the assignment as it is
	}
	return append(pre, b.stores(x, u, func() *irExpr { return &irExpr{K: "local", Pos: p, I: i} }, p)...), true
}

// inPlaceKey names f's worker.
func inPlaceKey(f *check.Func) pkgKey { return pkgKey{"in place", f} }

// reserveInPlace gives, in the naming pass, the name of the worker of
// each same-place function of pkgs that a rebinding x = f(…x…) in pkgs
// calls: a function no rebinding calls gets no worker (inPlaceOf).
func (l *lowerer) reserveInPlace(pkgs []*check.Package) {
	if l.ir == nil || !updateFormOn() {
		return
	}
	param := map[*check.Func]int{}
	for _, p := range pkgs {
		for _, g := range l.canon.funcs(p) {
			if g.Decl == nil || g.Decl.Body == nil || g.Pkg == nil || g.Pkg.Info == nil {
				continue
			}
			info := g.Pkg.Info
			syntax.Inspect(g.Decl.Body, func(n syntax.Node) bool {
				s, ok := n.(*syntax.AssignStmt)
				if !ok || s.Tok != syntax.ASSIGN || len(s.Lhs) != 1 || len(s.Rhs) != 1 {
					return true
				}
				lhs, isID := s.Lhs[0].(*syntax.Ident)
				call, isCall := unparen(s.Rhs[0]).(*syntax.CallExpr)
				if !isID || !isCall {
					return true
				}
				c := info.Calls[call]
				if c == nil || c.Kind != check.CallFunc || c.Func == nil {
					return true
				}
				f := c.Func
				j, seen := param[f]
				if !seen {
					j = inPlaceParam(f)
					param[f] = j
				}
				if j < 0 {
					return true
				}
				if id, ok := unparen(argOf(call, c, j)).(*syntax.Ident); ok && info.Uses[id] != nil && info.Uses[id] == info.Uses[lhs] {
					l.pkgName(inPlaceKey(f), f.Name+"InPlace")
				}
				return true
			})
		}
	}
}

// inPlaceParam is the index of f's same-place parameter: a record
// parameter of f's result type whose every result of f (a tail, a
// return) is that parameter or an update of it, in a body with no
// function literal, of a function with no type parameters, no error row
// and no owned parameters. It is -1 when f has none.
func inPlaceParam(f *check.Func) int {
	if f == nil || f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || f.Pkg == nil || f.Pkg.Info == nil {
		return -1
	}
	sig := f.Sig
	if f.Ptr || len(sig.TParams) > 0 || sig.Fallible || len(sig.Results) != 1 || len(witnessParams(sig)) > 0 {
		return -1
	}
	if _, ok := sig.Results[0].(*check.Named); !ok {
		return -1
	}
	info := f.Pkg.Info
	lits := false
	syntax.Inspect(f.Decl.Body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncLit:
			lits = true
		case *syntax.CallExpr:
			if n.Trailing != nil {
				lits = true
			}
		}
		return !lits
	})
	if lits {
		return -1
	}
	// The body names the declaration's parameters (Defs), as emitBody
	// binds them, not the signature's.
	var decl []*check.Var
	if f.Decl.Type != nil && f.Decl.Type.Params != nil {
		for _, field := range f.Decl.Type.Params.List {
			if len(field.Names) == 0 {
				decl = append(decl, nil)
			}
			for _, id := range field.Names {
				v, _ := info.Defs[id].(*check.Var)
				decl = append(decl, v)
			}
		}
	}
	if len(decl) != len(sig.Params) {
		return -1
	}
	for j, v := range decl {
		if v == nil || sig.Params[j].Type != sig.Results[0] {
			continue
		}
		of := func(x syntax.Expr) bool {
			x = unparen(x)
			if lit, ok := x.(*syntax.CompositeLit); ok && lit.Base != nil && lit.Type != nil {
				x = unparen(lit.Base)
			}
			id, ok := x.(*syntax.Ident)
			return ok && info.Uses[id] == v
		}
		if samePlaceTails(f.Decl.Body.List, of) && samePlaceReturns(f.Decl.Body, of) {
			return j
		}
	}
	return -1
}

// samePlaceTails reports whether every tail of list is of.
func samePlaceTails(list []syntax.Stmt, of func(syntax.Expr) bool) bool {
	if len(list) == 0 {
		return false
	}
	switch s := list[len(list)-1].(type) {
	case *syntax.ExprStmt:
		return of(s.X)
	case *syntax.ReturnStmt:
		return len(s.Results) == 1 && of(s.Results[0])
	case *syntax.BlockStmt:
		return samePlaceTails(s.List, of)
	case *syntax.IfStmt:
		return s.Else != nil && samePlaceTails(s.Body.List, of) && samePlaceTails([]syntax.Stmt{s.Else}, of)
	case *syntax.SwitchStmt:
		return samePlaceClauses(s.Clauses, of)
	case *syntax.TypeSwitchStmt:
		return samePlaceClauses(s.Clauses, of)
	}
	return false
}

func samePlaceClauses(cs []*syntax.CaseClause, of func(syntax.Expr) bool) bool {
	for _, c := range cs {
		if !samePlaceTails(c.Body, of) {
			return false
		}
	}
	return len(cs) > 0
}

// samePlaceReturns reports whether every return statement in body
// returns of.
func samePlaceReturns(body *syntax.BlockStmt, of func(syntax.Expr) bool) bool {
	ok := true
	syntax.Inspect(body, func(n syntax.Node) bool {
		if r, is := n.(*syntax.ReturnStmt); is && (len(r.Results) != 1 || !of(r.Results[0])) {
			ok = false
		}
		return ok
	})
	return ok
}

// inPlaceOf is the parameter index of fd's worker and its Go name, or -1:
// a same-place function whose Go form takes
// the parameter where a pointer can stand (a function's parameter, or a
// method's value receiver).
func (l *lowerer) inPlaceOf(fd *funcDecl) (int, string) {
	if l.ir == nil || !updateFormOn() || fd == nil || fd.extern != "" || fd.fallible || fd.ptr {
		return -1, ""
	}
	f := fd.fn
	j := inPlaceParam(f)
	if j < 0 || len(l.ownedParams(f)) > 0 || (fd.method != nil && j != 0) {
		return -1, ""
	}
	name, called := l.pkgNames[inPlaceKey(f)] // reserveInPlace: a rebinding calls it
	if !called {
		return -1, ""
	}
	return j, name
}

// updateCall is the IR of x = call, x the local i of v, when call is a
// same-place function's call that passes x as its same-place argument:
// the worker's call with &x. ok is false otherwise.
func (b *irBuilder) updateCall(s *syntax.AssignStmt, v *check.Var, i int) ([]*irStmt, bool) {
	call, isCall := unparen(s.Rhs[0]).(*syntax.CallExpr)
	if !updateFormOn() || !isCall || call.Trailing != nil {
		return nil, false
	}
	c := b.l.info.Calls[call]
	if c == nil || c.Kind != check.CallFunc || c.Func == nil || c.Site != nil || len(c.TypeArgs) > 0 {
		return nil, false
	}
	fd := b.l.useFunc(c.Func, call)
	j, name := b.l.inPlaceOf(fd)
	if j < 0 {
		return nil, false
	}
	arg := argOf(call, c, j)
	if id, ok := unparen(arg).(*syntax.Ident); arg == nil || !ok || b.l.info.Uses[id] != v {
		return nil, false
	}
	pre, e := b.value(call)
	p := b.pos(s, s.Pos())
	addr := &irExpr{K: "addr", Pos: p, X: &irExpr{K: "local", Pos: p, I: i}}
	isLocal := func(e *irExpr) bool { return e != nil && e.K == "local" && e.I == i }
	switch {
	case e.K == "mcall" && fd.method != nil && isLocal(e.X):
		e.X = addr
	case e.K == "call" && fd.method == nil:
		at := j
		if !fd.envFree {
			at++
		}
		if at >= len(e.Args) || !isLocal(e.Args[at]) {
			irNo("same-place call of another form")
		}
		e.Args[at] = addr
	default:
		irNo("same-place call of another form")
	}
	e.Name = name
	return append(pre, &irStmt{K: "expr", Pos: p, X: e}), true
}

// updateWorker writes the worker of fd, whose body build ended with ok,
// deferred from irState.body after its finish: the head into the
// generated part and the IR body (inPlaceBody's, or one that calls f).
func (st *irState) updateWorker(b *irBuilder, fd *funcDecl, params []*check.Var, gates []string, drop bool, ok *bool) {
	if st.census != nil || drop || len(gates) > 0 || b.copyName(fd.fn) != "" {
		return
	}
	j, name := b.l.inPlaceOf(fd)
	if j < 0 || len(params) != len(fd.fn.Sig.Params) || params[j] == nil {
		return
	}
	f := fd.fn
	site := syntax.Node(f.Decl)
	p := b.pos(site, f.Decl.Pos())
	// Go parameter order and locals, as irState.body numbers them:
	// receiver, environment, parameters.
	var heads []string
	recv := ""
	local, env, slot := 0, -1, -1
	locals := map[int]int{}
	w := &irBuilder{fc: b.fc, l: b.l, st: st, locals: map[*check.Var]int{}, env: -1, names: b.names, given: b.given}
	for i, v := range params {
		// The header is Go text: Go's spelling (ergohttp.T), not the IR's
		// import path; goType still refuses a type the IR does not admit.
		b.goType(f.Sig.Params[i].Type, site)
		typ := b.fc.goType(f.Sig.Params[i].Type)
		if i == j {
			typ = "*" + typ
			slot = local
		}
		base := "p"
		if v != nil {
			base = v.Name
		}
		pn := b.names.alloc(base)
		if i == 0 && fd.method != nil {
			recv = "(" + pn + " " + typ + ") "
			locals[i] = local
			local++
			if !fd.envFree {
				env = local
				heads = append(heads, b.names.alloc("env")+" *"+b.l.env())
				local++
			}
			continue
		}
		if i == 0 && !fd.envFree {
			env = local
			heads = append(heads, b.names.alloc("env")+" *"+b.l.env())
			local++
		}
		heads = append(heads, pn+" "+typ)
		locals[i] = local
		local++
	}
	if len(params) == 0 {
		return
	}
	var fn *irFunc
	if *ok {
		fn = b.inPlaceBody(slot)
	}
	if fn == nil {
		fn = w.callingWorker(fd, len(params), locals, env, slot, p)
	}
	fn.Name = name
	if fd.method != nil {
		fn.Name = fd.method.name + "." + name
	}
	fn.Body = irScopesIncrease(irUseLocals(fn.Body), fn.Pos) // ir_end.go
	st.out.Funcs = append(st.out.Funcs, *fn)
	st.report.IR = append(st.report.IR, fn.Name)
	b.l.gen.WriteString("// " + name + " is " + fd.name + " storing its result into its same-place argument (IR-FORMS update); its body is IR.\nfunc " + recv + name + "(" + strings.Join(heads, ", ") + ")\n\n")
}

// callingWorker is the worker body *s = f(…, *s, …): f's own cost.
func (b *irBuilder) callingWorker(fd *funcDecl, n int, locals map[int]int, env, slot int, p irPos) *irFunc {
	l := func(i int) *irExpr { return &irExpr{K: "local", Pos: p, I: i} }
	deref := &irExpr{K: "deref", Pos: p, X: l(slot)}
	var args []*irExpr
	if env >= 0 {
		args = append(args, l(env))
	}
	var call *irExpr
	for i := 0; i < n; i++ {
		a := l(locals[i])
		if locals[i] == slot {
			a = &irExpr{K: "deref", Pos: p, X: l(slot)}
		}
		if i == 0 && fd.method != nil {
			continue
		}
		args = append(args, a)
	}
	if fd.method != nil {
		call = &irExpr{K: "mcall", Pos: p, Name: fd.name, X: &irExpr{K: "deref", Pos: p, X: l(slot)}, Args: args}
	} else {
		call = &irExpr{K: "call", Pos: p, Name: fd.name, Args: args}
	}
	return &irFunc{Pos: p, End: p, Body: []*irStmt{{K: "store", Pos: p, X: deref, Y: call}, {K: "ret", Pos: p}}}
}

// inPlaceBody is the worker's body from b's built body, its same-place
// parameter the local slot, now a pointer: nil when the pass refuses.
func (b *irBuilder) inPlaceBody(slot int) (fn *irFunc) {
	defer func() {
		if r := recover(); r != nil {
			if _, no := r.(irUnsupported); !no {
				panic(r)
			}
			fn = nil
		}
	}()
	src := b.fn
	fn = &irFunc{Pos: src.Pos, End: src.End, Locals: append([]irLocal(nil), src.Locals...)}
	b.fn = fn // temporaries of the pass are the worker's locals
	defer func() { b.fn = src }()
	marks := map[*irExpr]updateFact{}
	body := cloneStmts(src.Body, func(old, new *irExpr) {
		if u, ok := b.updates[old]; ok {
			marks[new] = u
		}
	})
	fn.Body = b.placeStmts(body, slot, marks)
	return fn
}

// placeStmts rewrites list for a worker whose same-place parameter is
// the pointer local slot.
func (b *irBuilder) placeStmts(list []*irStmt, slot int, marks map[*irExpr]updateFact) []*irStmt {
	var out []*irStmt
	for _, s := range list {
		switch s.K {
		case "set", "def":
			if s.Local == slot {
				irNo("worker that writes its same-place parameter")
			}
		case "tdef":
			for _, l := range s.Ls {
				if l == slot {
					irNo("worker that writes its same-place parameter")
				}
			}
		case "store":
			for x := s.X; x != nil; x = x.X {
				if x.K == "local" && x.I == slot {
					irNo("worker that writes its same-place parameter")
				}
			}
		case "ret":
			switch {
			case s.X == nil:
			case s.X.K == "local" && s.X.I == slot:
				s.X = nil
			default:
				u, ok := marks[s.X]
				if !ok || u.base != slot {
					irNo("worker result that is not its same-place parameter")
				}
				lit := s.X
				for k := u.named; k < len(lit.Elems); k++ {
					e := lit.Elems[k]
					if e.K != "field" || e.Name != lit.Keys[k] || e.X == nil || e.X.K != "local" || e.X.I != slot {
						irNo("worker update that does not keep its base's field")
					}
				}
				for k := range lit.Elems[:u.named] {
					lit.Elems[k] = b.placeExpr(lit.Elems[k], slot)
				}
				p := s.Pos
				out = append(out, b.stores(lit, u, func() *irExpr { return &irExpr{K: "local", Pos: p, I: slot} }, p)...)
				out = append(out, &irStmt{K: "ret", Pos: p})
				continue
			}
		}
		s.X = b.placeExpr(s.X, slot)
		s.Y = b.placeExpr(s.Y, slot)
		s.Then = b.placeStmts(s.Then, slot, marks)
		s.Else = b.placeStmts(s.Else, slot, marks)
		s.Body = b.placeStmts(s.Body, slot, marks)
		for _, c := range s.Cases {
			c.Body = b.placeStmts(c.Body, slot, marks)
		}
		out = append(out, s)
	}
	return out
}

// placeExpr is e with each read of the same-place parameter's value a
// read of *slot: a field read stays on the pointer, which Go reads
// through, and an address of it is the pointer itself.
func (b *irBuilder) placeExpr(e *irExpr, slot int) *irExpr {
	if e == nil {
		return nil
	}
	isSlot := func(x *irExpr) bool { return x != nil && x.K == "local" && x.I == slot }
	switch {
	case isSlot(e):
		return &irExpr{K: "deref", Pos: e.Pos, X: e}
	case e.K == "field" && isSlot(e.X):
		return e
	case e.K == "addr" && isSlot(e.X):
		return e.X
	case e.K == "func":
		irNo("worker with a function literal")
	}
	e.X = b.placeExpr(e.X, slot)
	e.Y = b.placeExpr(e.Y, slot)
	for i := range e.Args {
		e.Args[i] = b.placeExpr(e.Args[i], slot)
	}
	for i := range e.Elems {
		e.Elems[i] = b.placeExpr(e.Elems[i], slot)
	}
	return e
}

// cloneStmts is a deep copy of list; on is told of each expression and
// its copy.
func cloneStmts(list []*irStmt, on func(old, new *irExpr)) []*irStmt {
	if list == nil {
		return nil
	}
	out := make([]*irStmt, len(list))
	for i, s := range list {
		c := *s
		c.X, c.Y = cloneExpr(s.X, on), cloneExpr(s.Y, on)
		c.Then, c.Else, c.Body = cloneStmts(s.Then, on), cloneStmts(s.Else, on), cloneStmts(s.Body, on)
		if s.Key != nil {
			k := *s.Key
			c.Key = &k
		}
		if s.Val != nil {
			v := *s.Val
			c.Val = &v
		}
		c.Ls = append([]int(nil), s.Ls...)
		if s.Cases != nil {
			c.Cases = make([]*irCase, len(s.Cases))
			for j, k := range s.Cases {
				kc := *k
				kc.Types = append([]string(nil), k.Types...)
				kc.Body = cloneStmts(k.Body, on)
				kc.Vals = cloneExprs(k.Vals, on)
				c.Cases[j] = &kc
			}
		}
		out[i] = &c
	}
	return out
}

func cloneExprs(list []*irExpr, on func(old, new *irExpr)) []*irExpr {
	if list == nil {
		return nil
	}
	out := make([]*irExpr, len(list))
	for i, e := range list {
		out[i] = cloneExpr(e, on)
	}
	return out
}

func cloneExpr(e *irExpr, on func(old, new *irExpr)) *irExpr {
	if e == nil {
		return nil
	}
	c := *e
	c.X, c.Y = cloneExpr(e.X, on), cloneExpr(e.Y, on)
	c.Args, c.Elems = cloneExprs(e.Args, on), cloneExprs(e.Elems, on)
	c.Keys = append([]string(nil), e.Keys...)
	c.Params = append([]int(nil), e.Params...)
	c.Body = cloneStmts(e.Body, on)
	if e.End != nil {
		end := *e.End
		c.End = &end
	}
	if on != nil {
		on(e, &c)
	}
	return &c
}
