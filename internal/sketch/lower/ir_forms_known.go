package lower

import (
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Known calls, part (a) (IR-FORMS IRF-3, spec §3.3): the empty-row
// variant. A function whose error and capability rows are its own row
// parameters, and whose callback parameters' rows are too, lowers once
// with the uniform ABI: `Transform[T, U, E, R]` is
// func(env *Env, xs []T, f func(*Env, T) (U, error)) ([]U, error), also
// where E and R are empty at the call. At such a call, when every callback
// operand is a known pure literal (pureLit), the instance can neither fail
// nor need anything: the call goes to the function's empty-row variant,
//
//	func TransformPure[T, U any](xs []T, f func(T) U) []U
//
// the same body built once more with no environment (as a pure function's,
// pure.go), no error result, each callback parameter of the plain Go type
// (plainFuncType) and its calls direct, with no error test. The literals
// are plain Go closures (plainClosure) that capture the caller's
// environment as a host callback does. Go's inliner then sees a small
// generic function and a closure it can inline, as in hand Go.
//
// Why no poll is lost: a pure literal's footprint is empty, and the
// variant's body is built with no environment, so any call in it that
// would need one (an impure function, an operation, a function value that
// is not a plain callback) stops the variant (irNo) and the site keeps the
// uniform call. The instance's footprint is then empty, which is a pure
// function's (pure.go: no interruption point), and the variant drops
// exactly the points the uniform body has only for its opaque callbacks.
//
// The variant is decided at its first site and built there, nested in the
// caller's body (buildPureVariant): only a body that builds is ever called,
// so a variant the IR cannot build costs nothing but the uniform call. The
// choice reads the callee's signature, the call's rows after substitution
// and the operands' syntax: no name, no package (STD HAS NO PRIVILEGES).
//
// The reference is knownCallLowering "off": no variant, every call takes
// the uniform ABI, as before this unit.
//
// Prior art: GHC's worker/wrapper and SpecConstr specialize a function on
// a known argument; Koka specializes a function over its effect row and
// compiles a total instance with no evidence vector (Xie and Leijen,
// "Generalized evidence passing for effect handlers", ICFP 2021); OCaml's
// flambda specializes a closure argument; Gleam, Elixir and ReScript pass
// a closure through the host's indirect call.

// knownCallLowering selects the empty-row variants: "" (on) or "off" (the
// reference), set by
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.knownCallLowering=off.
var knownCallLowering string

// KnownCallsOn reports that the empty-row variants are on, for the
// properties that check their reach.
func KnownCallsOn() bool { return knownCallLowering != "off" }

// irKnown is a body's state of the known calls.
type irKnown struct {
	lits  map[*syntax.FuncLit]bool // the literals an operand list builds plain
	vcall map[*irExpr]bool         // the plain callbacks' calls: one result
}

// pureVariant is the Go name of g's empty-row variant, built at its first
// request, or "" when g has none (a cycle of requests is refused).
func (b *irBuilder) pureVariant(g *check.Func) string {
	st := b.st
	if st.census != nil || knownCallLowering == "off" {
		return ""
	}
	if st.pureVars == nil {
		st.pureVars = map[*check.Func]string{}
	}
	if name, ok := st.pureVars[g]; ok {
		return name
	}
	st.pureVars[g] = "" // building: a call of g inside its own variant is uniform
	if !b.l.pureRowsOf(g) {
		return ""
	}
	if name, ok := b.l.buildPureVariant(g); ok {
		st.pureVars[g] = name
	}
	return st.pureVars[g]
}

// pureRowsOf reports whether g may have an empty-row variant: an Ergo
// function of a package with facts (not main, not a checked Close, not a
// Go method, no witness, owned parameter or Go row), whose rows and whose
// callback parameters' rows hold only g's own row parameters, with at
// least one callback parameter, each non-escaping with at most one result.
// Its body makes no literal, reads a callback parameter only to call it,
// loops over no Seq, reads no context value, and its footprint holds no
// capability and starts no task.
func (l *lowerer) pureRowsOf(g *check.Func) bool {
	d := g.Decl
	if d == nil || d.Body == nil || d.Extern != nil || g.Pkg == nil || g.Pkg.Info == nil || g.Name == "main" || isClose(g) {
		return false
	}
	s := g.Sig
	if len(witnessParams(s)) > 0 || l.hasGoRow(s) || len(l.ownedParams(g)) > 0 {
		return false
	}
	if td, _ := l.methodReceiver(g); td != nil {
		return false
	}
	own := map[*check.TypeParam]bool{}
	for _, tp := range s.TParams {
		if tp.Kind != check.KindType {
			own[tp] = true
		}
	}
	ownRow := func(r *check.Row) bool {
		for _, e := range rowElems(r) {
			if tp, ok := e.(*check.TypeParam); !ok || !own[tp] {
				return false
			}
		}
		return true
	}
	if !ownRow(s.Errors) || !ownRow(s.Uses) || len(s.Results) > 1 {
		return false
	}
	vars := paramVars(g)
	if len(vars) != len(s.Params) {
		return false
	}
	plain := map[*check.Var]bool{}
	for _, i := range callbackParams(g) {
		cb := s.Params[i].Type.(*check.Signature)
		if len(cb.TParams) > 0 || len(cb.Results) > 1 || !cb.NonEscaping || !ownRow(cb.Errors) || !ownRow(cb.Uses) {
			return false
		}
		if vars[i] != nil {
			plain[vars[i]] = true
		}
	}
	if len(plain) == 0 {
		return false
	}
	info := g.Pkg.Info
	if fp, ok := info.Footprints[d]; !ok || len(fp.Caps) > 0 || fp.Tasks {
		return false
	}
	if l.bodyNeedsFrame(d.Body.List) {
		return false
	}
	callee := map[*syntax.Ident]bool{}
	ok := true
	syntax.Inspect(d.Body, func(n syntax.Node) bool {
		if !ok {
			return false
		}
		switch n := n.(type) {
		case *syntax.FuncLit:
			ok = false
		case *syntax.RangeStmt:
			if lp := info.Loops[n]; lp == nil || lp.Domain == check.LoopSeq {
				ok = false
			}
		case *syntax.CallExpr:
			if id, isID := unparen(n.Fun).(*syntax.Ident); isID {
				callee[id] = true
			}
		case *syntax.Ident:
			// A callback parameter read as anything but a callee would
			// pass the plain Go type where the uniform one is expected.
			if v, isVar := info.Uses[n].(*check.Var); isVar && plain[v] && !callee[n] {
				ok = false
			}
		}
		if x, isExpr := n.(syntax.Expr); isExpr && ok && info.ContextValues[x] != nil {
			ok = false
		}
		return ok
	})
	return ok
}

// pureKey is the package-scope key of a function's empty-row variant.
func pureKey(g *check.Func) pkgKey { return pkgKey{"pure", g} }

// reservePure gives, in the naming pass of an IR lowering, the name of
// the empty-row variant each function of pkgs may have (pureRowsOf).
func (l *lowerer) reservePure(pkgs []*check.Package) {
	if l.ir == nil || knownCallLowering == "off" {
		return
	}
	for _, p := range pkgs {
		for _, f := range l.canon.funcs(p) {
			if l.pureRowsOf(f) {
				l.pkgName(pureKey(f), f.Name+"Pure")
			}
		}
	}
}

// buildPureVariant builds g's empty-row variant, nested in the body being
// built: its Go head, as emitBody writes a function's, and its IR body,
// built as a pure function's (irState.body). It reports false, and writes
// nothing, when the IR cannot build the body.
func (l *lowerer) buildPureVariant(g *check.Func) (string, bool) {
	fd0 := l.funcDecl(g)
	if fd0.method != nil || fd0.extern != "" {
		return "", false
	}
	l.readsOf(g)
	directives := l.isSourced(g.Pkg)
	defer l.leave(l.enter(g.Decl.Name, g.Pkg))
	if !directives && g.Pkg.Info != l.info {
		saved := l.info
		l.info = g.Pkg.Info
		defer func() { l.info = saved }()
	}
	scope := newNamer(l.names)
	site := syntax.Node(g.Decl.Name)
	fc := newFuncCtx(l, scope, directives)
	fc.hot = l.hotFunc(g)
	fc.owner = g.Name
	var own []*check.TypeParam
	for _, tp := range g.Sig.TParams {
		if l.goParam(tp) {
			own = append(own, tp)
		}
	}
	params := paramVars(g)
	list, tps := l.typeParams(own, scope, site)
	fc.params = tps
	fc.plain = map[*check.Var]bool{}
	cbs := map[int]bool{}
	for _, i := range callbackParams(g) {
		cbs[i] = true
		if params[i] != nil {
			fc.plain[params[i]] = true
		}
	}
	var parts []string
	for i, p := range g.Sig.Params {
		n := scope.alloc("_p")
		if params[i] != nil {
			n = scope.alloc(params[i].Name)
			fc.locals[params[i]] = n
		}
		if cbs[i] {
			parts = append(parts, n+" "+fc.plainFuncType(p.Type.(*check.Signature)))
		} else {
			parts = append(parts, n+" "+fc.goType(p.Type))
		}
	}
	var result check.Type
	res := ""
	if len(g.Sig.Results) == 1 {
		result = g.Sig.Results[0]
		res = " " + fc.goType(result)
	}
	fc.frame = newFrame(result, false, false)
	fc.depth = 1
	l.analyzeValues(g.Decl, g.Pkg.Info)
	fc.goGeneric = len(own) > 0
	fc.scalarSet = l.scalarVars(g)
	name, named := l.pkgNames[pureKey(g)]
	if !named {
		return "", false // not reserved (reservePure): no variant
	}
	fd := &funcDecl{fn: g, name: name, pure: true, library: fd0.library}
	if !l.ir.body(fc, fd, params, nil, false) {
		return "", false
	}
	head := "func " + name + list + "(" + strings.Join(parts, ", ") + ")" + res
	out := &l.gen
	if directives {
		out = &l.user
		head = l.directive(g.Decl) + head
	}
	out.WriteString(head + "\n\n")
	l.ir.report.Known++
	return name, true
}

// pureCall is the call x of c as a call of its callee's empty-row
// variant (above), or ok false: the call's rows are empty after
// substitution, and each callback operand is a known pure literal. Its
// literals are built plain (plainClosure).
func (b *irBuilder) pureCall(x *syntax.CallExpr, c *check.Call, p irPos) (pre []*irStmt, e *irExpr, ok bool) {
	g := c.Func
	if knownCallLowering == "off" || g == nil || c.StartsTask || c.Site != nil || x.Trailing != nil || failsHere(c) || len(rowElems(c.Needs)) > 0 {
		return nil, nil, false
	}
	if len(witnessParams(g.Sig)) > 0 || len(b.fc.captureOwners(x)) > 0 {
		return nil, nil, false
	}
	args := callOperands(x, c)
	cbs := callbackParams(g)
	if len(cbs) == 0 || len(args) != len(g.Sig.Params) {
		return nil, nil, false
	}
	var lits []*syntax.FuncLit
	for _, i := range cbs {
		lit, isLit := unparen(args[i]).(*syntax.FuncLit)
		if !isLit || !b.l.pureLit(b.l.info, lit, b.env >= 0) {
			return nil, nil, false
		}
		lits = append(lits, lit)
	}
	name := b.pureVariant(g)
	if name == "" {
		return nil, nil, false
	}
	if b.known == nil {
		b.known = &irKnown{lits: map[*syntax.FuncLit]bool{}, vcall: map[*irExpr]bool{}}
	}
	for _, lit := range lits {
		b.known.lits[lit] = true
	}
	pre, irArgs := b.operands(args)
	b.valueSource(x, c, args, irArgs) // ir_pkg.go
	return pre, &irExpr{K: "call", Pos: p, Name: name, T: b.typeArgs(c, x), Args: irArgs}, true
}

// plainLit reports a literal that pureCall builds plain.
func (b *irBuilder) plainLit(x *syntax.FuncLit) bool {
	return x != nil && b.known != nil && b.known.lits[x]
}

// plainVcall reports e, a plain callback's call: one result, no error.
func (b *irBuilder) plainVcall(e *irExpr) bool {
	return b.known != nil && b.known.vcall[e]
}

// plainCallback is the call x of a plain callback parameter of the
// empty-row variant being built, or nil: the Go call of the parameter
// with the operands, no environment, one result or none.
func (b *irBuilder) plainCallback(x *syntax.CallExpr, c *check.Call, p irPos) ([]*irStmt, *irExpr) {
	id, ok := unparen(x.Fun).(*syntax.Ident)
	if !ok {
		return nil, nil
	}
	if v, isVar := b.l.info.Uses[id].(*check.Var); !isVar || !b.fc.plain[v] {
		return nil, nil
	}
	if c.Recv != nil {
		irNo("call of a known callback with a receiver")
	}
	pre, vals := b.operands(append([]syntax.Expr{x.Fun}, x.Args...))
	e := &irExpr{K: "vcall", Pos: p, X: vals[0], Args: vals[1:]}
	if b.known == nil {
		b.known = &irKnown{lits: map[*syntax.FuncLit]bool{}, vcall: map[*irExpr]bool{}}
	}
	b.known.vcall[e] = true
	return pre, e
}

// plainCallbackCall reports the call x of a plain callback parameter: in
// the empty-row variant its row is empty, so it cannot fail (fallibleCall).
func (b *irBuilder) plainCallbackCall(x *syntax.CallExpr) bool {
	if b.fc == nil || len(b.fc.plain) == 0 {
		return false
	}
	id, ok := unparen(x.Fun).(*syntax.Ident)
	if !ok {
		return false
	}
	v, isVar := b.l.info.Uses[id].(*check.Var)
	return isVar && b.fc.plain[v]
}

// plainClosure is the known pure literal x as a plain Go closure: its
// parameters, its result, no environment of its own and no error. Its
// body is a frame of its own with no point (its footprint is empty); a
// call in it that takes an environment takes the caller's, which the
// closure captures (pureLit with env).
func (b *irBuilder) plainClosure(x *syntax.FuncLit) *irExpr {
	l := b.l
	sig := l.info.Literals[x]
	if sig == nil || len(sig.Results) > 1 {
		irNo("function literal without its signature")
	}
	if captureLowering != "reference" && len(l.info.ValueCaptures[x]) > 0 {
		irNo("function literal that copies what it captures")
	}
	if l.info.TaskCaptures[x] != nil {
		irNo("function literal that a task captures")
	}
	var params []*check.Var
	var ids []*syntax.Ident
	if x.Type != nil && x.Type.Params != nil {
		for _, field := range x.Type.Params.List {
			for _, id := range field.Names {
				v, _ := l.info.Defs[id].(*check.Var)
				if v == nil || id.Name == "_" {
					irNo("function literal with an unnamed parameter")
				}
				params, ids = append(params, v), append(ids, id)
			}
		}
	}
	if len(params) != len(sig.Params) || l.ownsParams(params) {
		irNo("function literal with an unnamed parameter")
	}
	p := b.pos(x, x.Pos())
	types := make([]string, len(sig.Params))
	for i, q := range sig.Params {
		types[i] = b.goType(q.Type, x)
	}
	typ := "func(" + strings.Join(types, ", ") + ")"
	var result check.Type
	if len(sig.Results) == 1 {
		result = sig.Results[0]
		typ += " " + b.goType(result, x)
	}
	inner := b.fc.innerFuncCtx()
	inner.env = b.fc.env
	inner.frame = newFrame(result, false, false)
	inner.frame.unit = result == nil
	fc, res, loops, tries, switches, label, law := b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law
	defer func() {
		b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law = fc, res, loops, tries, switches, label, law
	}()
	lit := &irExpr{K: "func", Pos: p, T: typ}
	for i, v := range params {
		lit.Params = append(lit.Params, b.local(v, ids[i]))
	}
	b.fc, b.result, b.loops, b.tries, b.switches, b.label, b.law = inner, result, 0, 0, 0, "", nil
	lit.Body = b.bodyStmts(x.Body.List) // ir_fail.go
	e := b.pos(x.Body, x.Body.Rbrace)
	lit.End = &e
	lit.Body = append(lit.Body, b.bodyEnd(lit.Body, e)...)
	return lit
}
