package lower

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Known calls, part (b) (IR-FORMS IRF-3, spec §3.3): a known function
// argument placed in its callee. The uniform ABI passes a literal to a
// function that takes a function as a closure value, func(*Env, T) (U,
// error), and the callee calls it indirectly: Go inlines neither the
// callee (a loop and an indirect call cost more than its budget) nor the
// literal (it does not know which closure the parameter holds). Where the
// empty-row variant (part (a), ir_forms_known.go) does not apply, because
// the literal can fail or needs a capability, the call keeps that shape.
//
// At a call of an Ergo function g whose every callback operand is a
// function literal, the call goes instead to a copy of g made for this
// site, g's body at the call's type arguments, in which
//   - each callback parameter is no parameter but a local, bound at the
//     copy's entry to the literal itself (the closure the caller would
//     have made, built from the caller's syntax and facts);
//   - each local of the caller that a literal reads is a parameter of the
//     copy, passed by the call.
//
// So the literal is written where g calls it, and Go sees a closure that
// is called directly and never escapes: it inlines it, with its (value,
// error) test, into g's loop. The copy's failures, polls and defects are
// g's and the literal's own, as in the uniform call; only where the
// closure is built moves, and building a closure has no effect.
//
// What a site must hold (placeCall):
//   - g passes placeRule: an Ergo body of at most placeBudget nodes, a
//     plain function (no method, witness, owned parameter, Go row, frame
//     scope or Task start), its type parameters types, and not recursive:
//     a copy of a recursive g would place the literals of its own body in
//     a copy of itself, without end;
//   - the caller is no generic body and no copy (its types are Go's own),
//     and has an environment, which the closures take;
//   - each literal reads no `let mut` of the caller: the copy takes a
//     captured local by value, which a write in the literal would not
//     reach, and a read after a write elsewhere would not see. It copies
//     or moves nothing it captures (the closure rule, closureLit).
//
// The copy is built at the site, nested in the caller's body; a copy the
// IR cannot build leaves the uniform call.
//
// The reference is placeLowering "off": no copy, every such call takes the
// uniform ABI, as before this unit.
//
// Prior art: GHC's SpecConstr and the simplifier's call-pattern
// specialisation make a copy of a function for a known lambda argument;
// MLton defunctionalizes, so a known lambda's call is direct; OCaml's
// flambda specialises a function on a closure argument it knows and
// inlines the closure in the copy; Rust monomorphises a generic `impl Fn`
// per closure type, which is this copy per literal. Gleam, Elixir and
// ReScript pass a closure through the host's indirect call.
var placeLowering string

// PlacedCallsOn reports that the placed copies are on.
func PlacedCallsOn() bool { return placeLowering != "off" }

// placeBudget is the most syntax nodes g's body has to be copied at a
// site: the inliner's (inline.go), since a copy per site grows the program
// as an inlined body does.
const placeBudget = inlineBudget

// irPlace is a lowering's state of the placed copies.
type irPlace struct {
	ok     map[*check.Func]bool       // placeRule's decisions
	byLit  map[*syntax.FuncLit]string // the copy made for a literal's site
	count  map[*check.Func]int        // the copies of each function
	copies map[*funcCtx]*placedCopy   // the copy each funcCtx builds
}

// placedCopy is the copy being built: its callbacks' literals, by g's
// parameter, the caller's locals they read, and where they were written.
type placedCopy struct {
	lits       map[*check.Var]*syntax.FuncLit
	inline     map[*check.Var]bool // written in place of their call (placedTry)
	caps       []*check.Var
	info       *check.Info
	owner      string
	directives bool
}

func (st *irState) places() *irPlace {
	if st.place == nil {
		st.place = &irPlace{ok: map[*check.Func]bool{}, byLit: map[*syntax.FuncLit]string{}, count: map[*check.Func]int{}, copies: map[*funcCtx]*placedCopy{}}
	}
	return st.place
}

// placing is the copy fc builds, or nil.
func (st *irState) placing(fc *funcCtx) *placedCopy {
	if st.place == nil {
		return nil
	}
	return st.place.copies[fc]
}

// placeKey is the package-scope key of the base name of g's copies.
func placeKey(g *check.Func) pkgKey { return pkgKey{"placed", g} }

// reservePlaced reserves, in the naming pass of an IR lowering, the base
// name of the placed copies of each function placeRule admits; a copy is
// named base_iN, a name the namer gives nothing else (isMonoName).
func (l *lowerer) reservePlaced(pkgs []*check.Package) {
	if l.ir == nil || placeLowering == "off" {
		return
	}
	for _, p := range pkgs {
		for _, f := range l.canon.funcs(p) {
			if !l.placeRule(f) {
				continue
			}
			name := l.pkgName(placeKey(f), f.Name+"At")
			if l.names.monoBases == nil {
				l.names.monoBases = map[string]bool{}
			}
			l.names.monoBases[name] = true
		}
	}
}

// placeRule reports whether g may be copied at a site with its literals
// placed (above).
func (l *lowerer) placeRule(g *check.Func) bool {
	pl := l.ir.places()
	if ok, done := pl.ok[g]; done {
		return ok
	}
	ok := l.placeable(g)
	pl.ok[g] = ok
	return ok
}

func (l *lowerer) placeable(g *check.Func) bool {
	d := g.Decl
	if d == nil || d.Body == nil || d.Extern != nil || g.Pkg == nil || g.Pkg.Info == nil || g.Name == "main" || isClose(g) || nativeOf(g) != nil {
		return false
	}
	s := g.Sig
	if len(witnessParams(s)) > 0 || l.hasGoRow(s) || len(l.ownedParams(g)) > 0 || len(s.Results) > 1 {
		return false
	}
	if td, _ := l.methodReceiver(g); td != nil {
		return false
	}
	for _, tp := range s.TParams {
		if l.goParam(tp) && tp.Kind != check.KindType {
			return false
		}
	}
	cbs := callbackParams(g)
	if len(cbs) == 0 || len(paramVars(g)) != len(s.Params) {
		return false
	}
	for _, i := range cbs {
		cb := s.Params[i].Type.(*check.Signature)
		if len(cb.TParams) > 0 || len(cb.Results) > 1 || paramVars(g)[i] == nil {
			return false
		}
	}
	fp, ok := g.Pkg.Info.Footprints[d]
	if !ok || fp.Tasks || inlineSize(d.Body) > placeBudget {
		return false
	}
	saved := l.info
	l.info = g.Pkg.Info
	frame := l.bodyNeedsFrame(d.Body.List)
	l.info = saved
	return !frame && !l.inlineRecursive(g)
}

// placeCall is the call x of c as a call of a copy of its callee with its
// literals placed (above), or ok false.
func (b *irBuilder) placeCall(x *syntax.CallExpr, c *check.Call, p irPos) (pre []*irStmt, e *irExpr, ok bool) {
	g := c.Func
	if placeLowering == "off" || b.st.census != nil || g == nil || c.StartsTask || c.Site != nil || c.Recv != nil || x.Trailing != nil {
		return nil, nil, false
	}
	if b.env < 0 || b.fc.mono || len(b.fc.params) > 0 || len(b.fc.captureOwners(x)) > 0 {
		return nil, nil, false
	}
	if _, reserved := b.l.pkgNames[placeKey(g)]; !reserved || !b.l.placeRule(g) {
		return nil, nil, false
	}
	fd0 := b.l.funcDecl(g)
	if fd0.pure || fd0.method != nil || fd0.extern != "" {
		return nil, nil, false
	}
	args := callOperands(x, c)
	if len(args) != len(g.Sig.Params) || len(c.TypeArgs) != len(g.Sig.TParams) {
		return nil, nil, false
	}
	for _, a := range c.TypeArgs {
		if mentionsTypeParam(a) {
			return nil, nil, false
		}
	}
	lits := map[int]*syntax.FuncLit{}
	for _, i := range callbackParams(g) {
		lit, isLit := unparen(args[i]).(*syntax.FuncLit)
		if !isLit {
			return nil, nil, false
		}
		lits[i] = lit
	}
	var caps []*check.Var
	seen := map[*check.Var]bool{}
	for _, i := range callbackParams(g) {
		cs, capsOK := b.litCaptures(lits[i])
		if !capsOK {
			return nil, nil, false
		}
		for _, v := range cs {
			if !seen[v] {
				seen[v] = true
				caps = append(caps, v)
			}
		}
	}
	first := lits[callbackParams(g)[0]]
	name, built := b.st.places().byLit[first]
	if !built {
		name = b.buildPlaced(g, c, lits, caps)
		b.st.places().byLit[first] = name
	}
	if name == "" {
		return nil, nil, false
	}
	var ops []syntax.Expr
	for i, a := range args {
		if lits[i] == nil {
			ops = append(ops, a)
		}
	}
	pre, irArgs := b.operands(ops)
	for _, v := range caps {
		irArgs = append(irArgs, &irExpr{K: "local", Pos: p, I: b.locals[v]})
	}
	irArgs = append([]*irExpr{{K: "local", Pos: p, I: b.env}}, irArgs...)
	e = &irExpr{K: "call", Pos: p, Name: name, Args: irArgs}
	if fd0.fallible && !failsHere(c) {
		e = b.dropErr(e)
	}
	return pre, e, true
}

// litCaptures are the caller's locals the literal lit reads, in the order
// it first reads them; ok is false when it reads a `let mut` or a local
// the copy cannot take as a parameter (a scalar-form local).
func (b *irBuilder) litCaptures(lit *syntax.FuncLit) (caps []*check.Var, ok bool) {
	info := b.l.info
	if info.Literals[lit] == nil || len(info.ValueCaptures[lit]) > 0 || info.TaskCaptures[lit] != nil {
		return nil, false
	}
	own := map[*check.Var]bool{}
	syntax.Inspect(lit, func(n syntax.Node) bool {
		if id, isID := n.(*syntax.Ident); isID {
			if v, isVar := info.Defs[id].(*check.Var); isVar {
				own[v] = true
			}
		}
		return true
	})
	seen := map[*check.Var]bool{}
	ok = true
	syntax.Inspect(lit.Body, func(n syntax.Node) bool {
		id, isID := n.(*syntax.Ident)
		if !ok || !isID {
			return ok
		}
		v, isVar := info.Uses[id].(*check.Var)
		if !isVar || own[v] || seen[v] {
			return true
		}
		seen[v] = true
		if _, local := b.locals[v]; local {
			if v.Mut() {
				ok = false // the copy would take it by value
				return false
			}
			caps = append(caps, v)
			return true
		}
		if _, pkg := b.l.vars[v]; pkg {
			return true
		}
		if _, cst := b.l.constVals[v]; cst && b.l.consts[v] {
			return true
		}
		ok = false
		return false
	})
	return caps, ok
}

// buildPlaced builds the copy of g for the call c with its literals lits
// (by g's parameter) placed and the caller's locals caps as its last
// parameters, nested in the body being built: its Go head, as emitBody
// writes a copy's, and its IR body. It is "" when the IR cannot build it.
func (b *irBuilder) buildPlaced(g *check.Func, c *check.Call, lits map[int]*syntax.FuncLit, caps []*check.Var) string {
	l, caller := b.l, b.fc
	base := l.pkgNames[placeKey(g)]
	typeArgs := map[*check.TypeParam]string{}
	bound := map[*check.TypeParam]check.Type{}
	for i, tp := range g.Sig.TParams {
		if tp.Kind != check.KindType {
			continue
		}
		typeArgs[tp] = caller.goType(c.TypeArgs[i])
		if t := caller.boundType(c.TypeArgs[i]); !mentionsTypeParam(t) {
			bound[tp] = t
		}
	}
	capTypes := make([]string, len(caps))
	for i, v := range caps {
		capTypes[i] = caller.goType(v.Type)
	}
	params := paramVars(g)
	pc := &placedCopy{lits: map[*check.Var]*syntax.FuncLit{}, caps: caps, info: l.info, owner: caller.owner, directives: caller.directives}
	for i, lit := range lits {
		pc.lits[params[i]] = lit
	}
	pl := l.ir.places()
	pl.count[g]++
	name := base + "_i" + strconv.Itoa(pl.count[g])
	if l.names.used[name] {
		return ""
	}
	l.names.used[name] = true
	l.readsOf(g)
	if inline := l.inlinePlaces(g, lits, pc.info); inline != nil {
		pc.inline = inline
		if b.buildPlacedAs(g, name, typeArgs, bound, capTypes, lits, pc) {
			return name
		}
		pc.inline = nil // the literals as closures of the copy
	}
	if b.buildPlacedAs(g, name, typeArgs, bound, capTypes, lits, pc) {
		return name
	}
	return ""
}

// inlinePlaces is the callback parameters of g whose literal the copy
// writes in place of the call (placedTry), or nil: each is used once in
// g's body, as the callee of a call under try that no literal of g's body
// holds, and its literal has one result. A literal is then statements of
// the copy: its returns set the call's value and jump past it, and its
// failures are the copy's, as the try would make them. Any other use keeps
// the literal a closure of the copy (placedLits).
func (l *lowerer) inlinePlaces(g *check.Func, lits map[int]*syntax.FuncLit, callerInfo *check.Info) map[*check.Var]bool {
	if placeLowering == "closure" {
		return nil
	}
	info := g.Pkg.Info
	params := paramVars(g)
	want := map[*check.Var]bool{}
	for i, lit := range lits {
		sig := callerInfo.Literals[lit]
		if sig == nil || len(sig.Results) != 1 || lit.Body == nil {
			return nil
		}
		want[params[i]] = true
	}
	uses := map[*check.Var]int{}
	tried := map[*syntax.Ident]bool{}
	ok := true
	var walk func(n syntax.Node, inLit bool)
	walk = func(n syntax.Node, inLit bool) {
		syntax.Inspect(n, func(m syntax.Node) bool {
			if !ok {
				return false
			}
			switch m := m.(type) {
			case *syntax.FuncLit:
				if m != n {
					walk(m.Body, true)
					return false
				}
			case *syntax.TryExpr:
				if x, isCall := unparen(m.X).(*syntax.CallExpr); isCall && !inLit {
					if id, isID := unparen(x.Fun).(*syntax.Ident); isID {
						tried[id] = true
					}
				}
			case *syntax.Ident:
				if v, isVar := info.Uses[m].(*check.Var); isVar && want[v] {
					uses[v]++
					if !tried[m] {
						ok = false
					}
				}
			}
			return ok
		})
	}
	walk(g.Decl.Body, false)
	if !ok {
		return nil
	}
	for v := range want {
		if uses[v] != 1 {
			return nil
		}
	}
	return want
}

// buildPlacedAs builds the copy name of g, its literals as pc says.
func (b *irBuilder) buildPlacedAs(g *check.Func, name string, typeArgs map[*check.TypeParam]string, bound map[*check.TypeParam]check.Type, capTypes []string, lits map[int]*syntax.FuncLit, pc *placedCopy) bool {
	l := b.l
	fd0 := l.funcDecl(g)
	params := paramVars(g)
	pl := l.ir.places()
	caps := pc.caps
	directives := l.isSourced(g.Pkg)
	defer l.leave(l.enter(g.Decl.Name, g.Pkg))
	if !directives && g.Pkg.Info != l.info {
		saved := l.info
		l.info = g.Pkg.Info
		defer func() { l.info = saved }()
	}
	scope := newNamer(l.names)
	fc := newFuncCtx(l, scope, directives)
	fc.hot = l.hotFunc(g)
	fc.owner = g.Name
	fc.params, fc.mono, fc.bound = typeArgs, true, bound
	fc.env = scope.alloc("env")
	parts := []string{fc.env + " *" + l.env()}
	for i, p := range g.Sig.Params {
		if lits[i] != nil {
			continue
		}
		n := scope.alloc("_p")
		if params[i] != nil {
			n = scope.alloc(params[i].Name)
			fc.locals[params[i]] = n
		}
		parts = append(parts, n+" "+fc.goType(p.Type))
	}
	for i, v := range caps {
		parts = append(parts, scope.alloc(v.Name)+" "+capTypes[i])
	}
	var result check.Type
	if len(g.Sig.Results) == 1 {
		result = g.Sig.Results[0]
	}
	fc.frame = newFrame(result, fd0.fallible, framePolls(g.Pkg.Info, g.Decl) && !l.closedPlace(g, lits, pc.info))
	fc.depth = 1
	l.analyzeValues(g.Decl, g.Pkg.Info)
	fc.scalarSet = l.scalarVars(g)
	fd := *fd0
	fd.name = name
	pl.copies[fc] = pc
	defer delete(pl.copies, fc)
	if !l.ir.body(fc, &fd, params, nil, false) {
		return false
	}
	head := "func " + name + "(" + strings.Join(parts, ", ") + ")" + fc.resultList(result, fd0.fallible)
	out := &l.gen
	if directives {
		out = &l.user
		head = l.directive(g.Decl) + head
	}
	out.WriteString(head + "\n\n")
	l.ir.report.Placed++
	return true
}

// closedPlace reports a copy that runs no unknown code and exercises no
// capability: g's only unknown code is its callbacks (its footprint has no
// capability and no task, and each call of its body is a call of a
// callback parameter, a pure function or a closed std extern), and
// each literal placed for them has an empty footprint. The copy's
// footprint is then empty, a pure function's, which has no interruption
// point (pure.go): nothing can re-enter it, and each loop of it is a loop
// of pure code, as the empty-row variant's (ir_forms_known.go). Read at
// the site, in the caller's facts (callerInfo).
func (l *lowerer) closedPlace(g *check.Func, lits map[int]*syntax.FuncLit, callerInfo *check.Info) bool {
	fp, ok := g.Pkg.Info.Footprints[g.Decl]
	if !ok || len(fp.Caps) > 0 || fp.Tasks {
		return false
	}
	// OpaqueRest counts a std extern (WithCapacity) as unknown code; the
	// body's calls are read instead, as a pure literal's are (pureLit).
	info := g.Pkg.Info
	cbs := map[*check.Var]bool{}
	for _, i := range callbackParams(g) {
		cbs[paramVars(g)[i]] = true
	}
	ok = true
	syntax.Inspect(g.Decl.Body, func(n syntax.Node) bool {
		x, isCall := n.(*syntax.CallExpr)
		if !ok || !isCall {
			return ok
		}
		c := info.Calls[x]
		switch {
		case c == nil || x.Trailing != nil || c.StartsTask:
			ok = false
		case c.Kind == check.CallLen || c.Kind == check.CallConversion:
		case c.Kind == check.CallFuncValue:
			id, isID := unparen(x.Fun).(*syntax.Ident)
			v, isVar := info.Uses[id].(*check.Var)
			ok = isID && isVar && cbs[v]
		case c.Kind == check.CallFunc && c.Func != nil && (pureStdBody(c.Func) || l.isPure(c.Func) || closedExtern(c.Func)):
		default:
			ok = false
		}
		return ok
	})
	if !ok {
		return false
	}
	for _, lit := range lits {
		lf, ok := callerInfo.Footprints[lit]
		if !ok || !lf.Empty() || lf.EntryPoll {
			return false
		}
	}
	return true
}

// closedExtern reports a std extern that runs no Ergo code and needs and
// fails nothing (std's WithCapacity): no function parameter, empty rows,
// no Task result. The checker counts a host body as unknown code; this one
// cannot call back, so it cannot re-enter a frame.
func closedExtern(f *check.Func) bool {
	if f.Pkg == nil || !f.Pkg.Std() || f.Decl == nil || f.Decl.Extern == nil || f.Sig == nil {
		return false
	}
	s := f.Sig
	if len(rowElems(s.Errors)) > 0 || len(rowElems(s.Uses)) > 0 || len(witnessParams(s)) > 0 {
		return false
	}
	for _, p := range s.Params {
		if !plainData(p.Type) {
			return false
		}
	}
	for _, r := range s.Results {
		if !plainData(r) {
			return false
		}
	}
	return true
}

// plainData reports a type that holds no function, Task or other named
// value: a basic type, a type parameter, or a slice of one.
func plainData(t check.Type) bool {
	for {
		switch u := t.(type) {
		case *check.Basic, *check.TypeParam:
			return true
		case *check.Slice:
			t = u.Elem
		default:
			return false
		}
	}
}

// placedLits are the copy's first statements: each placed callback's
// local bound to its literal, built as the caller would build it, from
// the caller's facts and in its frame's name.
func (b *irBuilder) placedLits(f *check.Func, params []*check.Var, pc *placedCopy) []*irStmt {
	var out []*irStmt
	for _, v := range params {
		lit := pc.lits[v]
		if v == nil || lit == nil || pc.inline[v] {
			continue
		}
		e := b.placedLit(lit, pc)
		id := paramIdent(f, v)
		if id == nil {
			irNo("placed callback without its name")
		}
		slot := b.local(v, id)
		out = append(out, &irStmt{K: "def", Pos: b.pos(id, id.Pos()), Local: slot, X: e})
	}
	return out
}

// placedTry is `try f(args)` in a placed copy, f a callback the copy
// writes in place (inlinePlaces), or ok false: the operands bound to the
// literal's parameters, then its body, built in the caller's facts, whose
// returns set the call's value and jump past it. Its failures fail the
// copy's frame, where the try would have sent the closure's error; its
// defects keep their lines. No closure and no (value, error) pair is made.
func (b *irBuilder) placedTry(call *syntax.CallExpr) (_ []*irStmt, _ *irExpr, ok bool) {
	pc := b.st.placing(b.fc)
	if pc == nil || len(pc.inline) == 0 {
		return nil, nil, false
	}
	id, isID := unparen(call.Fun).(*syntax.Ident)
	if !isID {
		return nil, nil, false
	}
	v, _ := b.l.info.Uses[id].(*check.Var)
	if v == nil || !pc.inline[v] {
		return nil, nil, false
	}
	lit := pc.lits[v]
	l := b.l
	p := b.pos(call, call.Pos())
	pre, vals := b.operands(call.Args)
	s := l.enter(lit, nil)
	defer l.leave(s)
	l.info = pc.info
	owner, directives := b.fc.owner, b.fc.directives
	b.fc.owner, b.fc.directives = pc.owner, pc.directives
	defer func() { b.fc.owner, b.fc.directives = owner, directives }()
	sig := l.info.Literals[lit]
	var params []*check.Var
	var ids []*syntax.Ident
	if lit.Type != nil && lit.Type.Params != nil {
		for _, field := range lit.Type.Params.List {
			for _, pid := range field.Names {
				pv, _ := l.info.Defs[pid].(*check.Var)
				if pv == nil || pid.Name == "_" {
					irNo("function literal with an unnamed parameter")
				}
				params, ids = append(params, pv), append(ids, pid)
			}
		}
	}
	if sig == nil || len(sig.Results) != 1 || len(params) != len(vals) || l.bodyNeedsFrame(lit.Body.List) || l.ownsParams(params) {
		irNo("placed literal form")
	}
	result := sig.Results[0]
	r := b.temp("r", b.goType(result, lit), p)
	var body []*irStmt
	for i, pv := range params {
		slot := b.local(pv, ids[i])
		body = append(body, &irStmt{K: "def", Pos: b.pos(ids[i], ids[i].Pos()), Local: slot, X: vals[i]})
	}
	if frameFootprint(l.info, lit).EntryPoll && b.env >= 0 {
		body = append(body, b.poll(lit))
	}
	inner := b.fc.innerFuncCtx()
	inner.env = b.fc.env
	inner.frame = newFrame(result, b.fc.frame.fallible, framePolls(l.info, lit))
	fc, res, loops, tries, switches, label, law := b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law
	b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law = inner, result, 0, 0, 0, "", nil
	stmts := b.bodyStmts(lit.Body.List) // ir_fail.go
	e := b.pos(lit.Body, lit.Body.Rbrace)
	stmts = append(stmts, b.bodyEnd(stmts, e)...)
	b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law = fc, res, loops, tries, switches, label, law
	b.labels++
	end := "placed" + strconv.Itoa(b.labels)
	jumps := 0
	stmts = placeReturns(stmts, r, end, &jumps)
	body = append(body, stmts...)
	// Go's DWARF scopes must increase in the copy, whose positions are
	// g's file: each scope the literal opens takes the site's position.
	// Its expressions keep theirs, so a defect names the literal's line.
	placeScopes(body, p)
	out := append(pre, &irStmt{K: "var", Pos: p, Local: r}, &irStmt{K: "block", Pos: p, End: p, Body: body})
	if jumps > 0 {
		out = append(out, &irStmt{K: "block", Pos: p, End: p, Label: end})
	}
	return out, &irExpr{K: "local", Pos: p, I: r}, true
}

// placeScopes sets the scope positions of list's statements (those
// irScopesIncrease reads), not inside a function literal, to p.
func placeScopes(list []*irStmt, p irPos) {
	for _, s := range list {
		switch s.K {
		case "if", "switch", "tswitch", "match", "while", "count", "range", "block":
			s.Pos, s.End = p, p
			if s.ElsePos != (irPos{}) || len(s.Else) > 0 {
				s.ElsePos, s.ElseEnd = p, p
			}
			for _, c := range s.Cases {
				c.Pos = p
			}
		}
		placeScopes(s.Then, p)
		placeScopes(s.Else, p)
		placeScopes(s.Body, p)
		for _, c := range s.Cases {
			placeScopes(c.Body, p)
		}
	}
}

// placeReturns is list with each return of a placed literal's body (not
// of a function literal inside it) a write of its value to r and a jump
// to end; jumps counts them.
func placeReturns(list []*irStmt, r int, end string, jumps *int) []*irStmt {
	var out []*irStmt
	for _, s := range list {
		if s.K == "ret" {
			if s.X == nil {
				irNo("placed literal return without a value")
			}
			*jumps++
			out = append(out, &irStmt{K: "set", Pos: s.Pos, Local: r, X: s.X}, &irStmt{K: "goto", Pos: s.Pos, Label: end})
			continue
		}
		s.Then = placeReturns(s.Then, r, end, jumps)
		s.Else = placeReturns(s.Else, r, end, jumps)
		s.Body = placeReturns(s.Body, r, end, jumps)
		for _, c := range s.Cases {
			c.Body = placeReturns(c.Body, r, end, jumps)
		}
		out = append(out, s)
	}
	return out
}

// paramIdent is the identifier that declares f's parameter v, or nil.
func paramIdent(f *check.Func, v *check.Var) *syntax.Ident {
	if f.Decl.Type == nil || f.Decl.Type.Params == nil {
		return nil
	}
	for _, field := range f.Decl.Type.Params.List {
		for _, id := range field.Names {
			if f.Pkg.Info.Defs[id] == check.Object(v) {
				return id
			}
		}
	}
	return nil
}

// placedLit is the closure of the literal lit, built in the caller's facts.
func (b *irBuilder) placedLit(lit *syntax.FuncLit, pc *placedCopy) *irExpr {
	l := b.l
	s := l.enter(lit, nil)
	defer l.leave(s)
	l.info = pc.info
	owner, directives := b.fc.owner, b.fc.directives
	b.fc.owner, b.fc.directives = pc.owner, pc.directives
	defer func() { b.fc.owner, b.fc.directives = owner, directives }()
	return b.closureLit(lit, nil)
}
