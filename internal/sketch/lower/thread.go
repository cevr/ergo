package lower

import (
	"strings"

	v1 "ergo.local/prototype/runtime/v1"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// The pointer variant (wf10 OWN1 cache-inplace). A helper that takes a
// record over and hands it back,
//
//	func touch(k K, r ready[V], t table[K, V]) table[K, V] {
//		let mut u = t
//		…
//		u
//	}
//
// paid for its value semantics with copies of the record (std cache's
// table, nine words): into the owned body, into u, into the result, and
// back into the caller's let mut or the cell of a sync.Modify; about five
// per call, 1.29M of the cache's 10.20M instructions per op (counted A/B,
// cache-gap-rank.md row T).
//
// Such a helper gets one more variant, fPtr, which takes the threaded
// parameter as *T: u lowers to (*p), the let that binds it is not written,
// and an exit (x, u) returns x alone. An exit whose threaded part is not u
// stores it, *p = e, and returns x. A call takes the variant where the
// caller's record is unshared and nothing reads the old value after the
// call:
//
//   - `u = f(…, u)`, u a let mut: fPtr(…, &u);
//   - an exit of a pointer variant whose threaded part is that call on its
//     own u: return fPtr(…, p);
//   - a sync.Modify or Update literal whose one statement is f(…, t) on its
//     parameter: the cell's in-place body (RefModifyInPlace) with
//     func(p *T) R { return fPtr(…, p) }.
//
// One mechanism with RU9's read-only record by pointer: the variant's
// parameter mode is thread here; RU9 adds read on the same variant.
//
// Qualifies (threadOf): an Ergo body, not a method, extern or native, with
// no error row, no frame of its own, no function literal or trailing
// block; its first statement `let mut u = t` is the owned bind of an owned
// parameter t (values.go, ownedParams: the bind copies nothing), t is used
// there alone, u is no scalar local and no owned (released) local, and its
// result is T or (R, T).
//
// Prior art: Swift's inout parameters and its `modify` accessors pass the
// storage's address where a value is passed and returned (copy-in
// copy-out made in place); Rust's &mut T. Koka's Perceus and Lean 4 reuse
// a unique value in place through FBIP, as V5's owned bodies do here; the
// pointer form removes the copies of the record itself that Go's by-value
// pass and return still make. Gleam, ReScript and Elixir return the new
// record (the BEAM and JavaScript copy or share the tuple); Elixir's
// records are immutable maps with no in-place form.

// threadKey is the package-scope key of a function's pointer variant.
func threadKey(g *check.Func) pkgKey { return pkgKey{"thread", g} }

// threadFn is a function's pointer variant: the threaded parameter's
// index and variable, the let mut it binds, its type and the variant's
// result (nil when f returns T alone).
type threadFn struct {
	index  int
	param  *check.Var
	held   *check.Var
	elem   check.Type
	result check.Type
}

// threadFrame is the pointer variant being lowered: its function, the Go
// name of its pointer parameter and its frame.
type threadFrame struct {
	fn    *threadFn
	p     string
	frame *frame
}

// threadLowering "off" is the lowering before cache-inplace, kept as a
// reference: no call takes a pointer variant. A test sets it.
var threadLowering string

// threadOf is f's pointer variant, or nil (above).
func (l *lowerer) threadOf(f *check.Func) *threadFn {
	if threadLowering == "off" || f == nil {
		return nil
	}
	if tf, ok := l.threads[f]; ok {
		return tf
	}
	if l.threads == nil {
		l.threads = map[*check.Func]*threadFn{}
	}
	l.threads[f] = nil
	tf := l.threadFnOf(f)
	l.threads[f] = tf
	return tf
}

func (l *lowerer) threadFnOf(f *check.Func) *threadFn {
	d := f.Decl
	if d == nil || d.Body == nil || d.Extern != nil || f.Pkg == nil || f.Pkg.Info == nil || f.Sig == nil || len(f.Sig.Results) != 1 || nativeOf(f) != nil || check.GoBuiltin(f) != "" || userExtern(f) {
		return nil
	}
	if f.Sig.Fallible || len(rowElems(f.Sig.Errors)) > 0 {
		return nil
	}
	// A function lowered as a Go method on T threads its receiver alone:
	// its variant is a method on *T.
	td, ptrRecv := l.methodReceiver(f)
	if td != nil && ptrRecv {
		return nil
	}
	info := f.Pkg.Info
	list := d.Body.List
	if len(list) < 2 {
		return nil
	}
	ds, ok := list[0].(*syntax.DeclStmt)
	if !ok || !ds.Decl.Mut.IsValid() || len(ds.Decl.Specs) != 1 {
		return nil
	}
	spec := ds.Decl.Specs[0]
	if len(spec.Names) != 1 || spec.Pattern != nil || spec.Type != nil || len(spec.Values) != 1 {
		return nil
	}
	init, ok := unparen(spec.Values[0]).(*syntax.Ident)
	if !ok {
		return nil
	}
	param, _ := info.Uses[init].(*check.Var)
	held, _ := info.Defs[spec.Names[0]].(*check.Var)
	if param == nil || held == nil || info.OwnedVars[held] != nil {
		return nil
	}
	var bound *ownedParam
	for _, op := range l.ownedParams(f) {
		if op.v == param && !op.consumed && (op.bind == spec.Values[0] || op.bind == syntax.Expr(init)) {
			bound = &op
		}
	}
	if bound == nil || bound.index >= len(f.Sig.Params) || td != nil && bound.index != 0 {
		return nil
	}
	elem := f.Sig.Params[bound.index].Type
	if l.typeKey(elem) != l.typeKey(held.Type) {
		return nil
	}
	tf := &threadFn{index: bound.index, param: param, held: held, elem: elem}
	switch r := f.Sig.Results[0]; {
	case l.typeKey(r) == l.typeKey(elem):
	default:
		tup, ok := underlying(r).(*check.Tuple)
		if !ok || len(tup.Types) != 2 || l.typeKey(tup.Types[1]) != l.typeKey(elem) {
			return nil
		}
		tf.result = tup.Types[0]
	}
	uses, leaves := 0, false
	syntax.Inspect(d.Body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncLit:
			leaves = true
		case *syntax.CallExpr:
			leaves = leaves || n.Trailing != nil
		case *syntax.Ident:
			if info.Uses[n] == check.Object(param) {
				uses++
			}
		}
		return !leaves
	})
	if leaves || uses != 1 {
		return nil
	}
	saved := l.info
	l.info = info
	defer func() { l.info = saved }()
	var params []*check.Var
	for _, field := range d.Type.Params.List {
		for _, id := range field.Names {
			v, _ := info.Defs[id].(*check.Var)
			params = append(params, v)
		}
	}
	if l.bodyNeedsFrame(list) || l.ownsParams(params) || l.scalarVars(f)[held] {
		return nil
	}
	return tf
}

// reserveThreads gives, in the naming pass, the name of the pointer
// variant of each package-scope function of pkgs that has one.
func (l *lowerer) reserveThreads(pkgs []*check.Package) {
	if !valueOwned() {
		return
	}
	for _, p := range pkgs {
		for _, f := range l.canon.funcs(p) {
			if td, _ := l.methodReceiver(f); td == nil && l.threadOf(f) != nil {
				l.pkgName(threadKey(f), f.Name+"Ptr")
			}
		}
	}
}

// threadName is the Go name of g's pointer variant, queued for emission
// once.
func (l *lowerer) threadName(g *check.Func, gd *funcDecl) string {
	if gd.thread != "" {
		return gd.thread
	}
	if gd.method != nil {
		// A method of the same receiver, under a name no field or other
		// method of the receiver has (as droppedName).
		taken := map[string]bool{}
		for _, n := range gd.method.fieldName {
			taken[n] = true
		}
		for _, f := range l.methodsOf(gd.method.tn) {
			fd := l.funcDecl(f)
			taken[fd.name], taken[fd.known], taken[fd.dropped] = true, true, true
		}
		name := gd.name + "Ptr"
		for taken[name] {
			name += "_"
		}
		gd.thread = name
	} else {
		gd.thread = l.pkgName(threadKey(g), g.Name+"Ptr")
	}
	l.pending = append(l.pending, func() {
		gd.emitThread = true
		defer func() { gd.emitThread = false }()
		l.emitBody(gd, false, nil, false)
	})
	return gd.thread
}

// threadReady reports whether the call x of the current body may take its
// callee's pointer variant with held, an unshared let mut of this body
// (or the parameter of a Modify literal), as the threaded operand: its
// variant and call, or nil. The site's statement shape is the caller's
// (above).
func (fc *funcCtx) threadReady(x *syntax.CallExpr, held *check.Var) (*threadFn, *check.Call) {
	if x == nil || held == nil || x.Trailing != nil || fc.l.vals == nil || !fc.l.vals.ownCall[x] {
		return nil, nil
	}
	c := fc.l.info.Calls[x]
	if c == nil || c.Kind != check.CallFunc || c.Func == nil || c.StartsTask || c.Site != nil {
		return nil, nil
	}
	tf := fc.l.threadOf(c.Func)
	list := callOperands(x, c)
	if tf == nil || tf.index >= len(list) {
		return nil, nil
	}
	fd := fc.l.funcDecl(c.Func)
	if fd.method != nil && (tf.index != 0 || fd.ptr) || fd.extern != "" || fd.fallible {
		return nil, nil
	}
	// A copied operand keeps the by-value call. The value walk copies a
	// shared let mut at the other binding's bind instead (tshare in
	// TestHandoverAgrees), so no program it lowers today copies here; the
	// check keeps the variant from writing a value someone else holds if
	// that ever changes.
	arg := list[tf.index]
	id, ok := unparen(arg).(*syntax.Ident)
	if !ok || fc.l.info.Uses[id] != check.Object(held) || fc.l.vals.clone[arg] || fc.l.vals.clone[id] || fc.scalarOf(held) != nil || fc.l.info.OwnedVars[held] != nil {
		return nil, nil
	}
	if !threadPlace(fc.locals[held]) {
		return nil, nil
	}
	for j, a := range list {
		// The held operand is its place's address, never a spill: no
		// operand after it writes statements or hands a value off (which
		// would spill it, callArgsOf), and no operand is a part handed to
		// a value being built.
		if j > tf.index && (fc.emits(a) || fc.handsOff(a)) || fc.l.info.PartHands[a] {
			return nil, nil
		}
	}
	if !fc.l.takes("own-thread") {
		return nil, nil
	}
	return tf, c
}

// threadPlace reports whether the Go text of a local is a place whose
// address the pointer variant can take: a Go name or (*p).
func threadPlace(s string) bool {
	if strings.HasPrefix(s, "(*") && strings.HasSuffix(s, ")") {
		s = s[2 : len(s)-1]
	}
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// threadText is the Go call of x's pointer variant, threadReady's tf and
// c, with held's address as the threaded operand.
func (fc *funcCtx) threadText(x *syntax.CallExpr, c *check.Call, tf *threadFn, held *check.Var) string {
	fd := fc.l.useFunc(c.Func, x)
	vals := fc.callArgs(callOperands(x, c), x)
	vals = fc.valueSource(x, c, vals)
	vals[tf.index] = "&" + fc.locals[held]
	if fd.method != nil {
		// A method on *T: the held value's address is the receiver, and
		// the receiver binds the type arguments.
		fc.l.took("own-thread")
		return "(" + vals[0] + ")." + fc.l.threadName(c.Func, fd) + "(" + strings.Join(append(fc.threadLead(x, c, fd), vals[1:]...), ", ") + ")"
	}
	head := fc.l.threadName(c.Func, fd) + fc.typeArgs(c.Func.Sig, c.TypeArgs, x)
	fc.l.took("own-thread")
	return head + "(" + strings.Join(append(fc.threadLead(x, c, fd), vals...), ", ") + ")"
}

// threadLead is the operands a call of fd passes before its own: the
// environment unless fd is pure, then the witnesses, as callText passes
// them.
func (fc *funcCtx) threadLead(x *syntax.CallExpr, c *check.Call, fd *funcDecl) []string {
	lead := fc.witnessArgs(c.Func, fc.l.info.Instances[x], x)
	if !fd.pure {
		lead = append(fc.taskDestArgs(x, c, c.Func.Sig), lead...)
	}
	return lead
}

// threadLet lowers `let (x, w) = f(…, u)` to f's pointer variant when it
// qualifies and nothing reads or writes u after the call, and reports
// whether it did: x takes the variant's result, and w names u's storage,
// which holds what the call returned (std cache's `let (l, w) =
// startLoad(k, u)`). The record is not copied into w.
func (fc *funcCtx) threadLet(spec *syntax.VarSpec) bool {
	if len(spec.Values) != 1 || spec.Type != nil {
		return false
	}
	call, ok := unparen(spec.Values[0]).(*syntax.CallExpr)
	if !ok {
		return false
	}
	var vars [2]*check.Var
	switch {
	case spec.Pattern != nil:
		p := fc.l.info.Patterns[spec.Pattern]
		if p == nil || p.Kind != check.PatTuple || len(p.Elems) != 2 {
			return false
		}
		for i, e := range p.Elems {
			switch e.Kind {
			case check.PatBind:
				vars[i] = e.Var
			case check.PatWildcard:
			default:
				return false
			}
		}
	case len(spec.Names) == 2:
		for i, id := range spec.Names {
			vars[i], _ = fc.l.info.Defs[id].(*check.Var)
		}
	default:
		return false
	}
	c := fc.l.info.Calls[call]
	if c == nil || c.Func == nil {
		return false
	}
	tf := fc.l.threadOf(c.Func)
	list := callOperands(call, c)
	if tf == nil || tf.result == nil || tf.index >= len(list) {
		return false
	}
	id, ok := unparen(list[tf.index]).(*syntax.Ident)
	if !ok {
		return false
	}
	held, _ := fc.l.info.Uses[id].(*check.Var)
	if held == nil || !fc.threadDeadAfter(held, id) {
		return false
	}
	for _, v := range vars {
		if v != nil && (fc.l.info.OwnedVars[v] != nil || fc.scalarOf(v) != nil) {
			return false
		}
	}
	tf, c = fc.threadReady(call, held)
	if tf == nil {
		return false
	}
	text := fc.threadText(call, c, tf, held)
	fc.identify(call, c)
	if x := vars[0]; x != nil {
		name := fc.declare(x)
		fc.line("var " + name + " " + fc.goType(x.Type) + " = " + text)
		if !fc.l.reads[x] {
			fc.line("_ = " + name)
		}
	} else {
		fc.line("_ = " + text)
	}
	if w := vars[1]; w != nil {
		fc.locals[w] = fc.locals[held]
	}
	fc.releaseAt(spec)
	return true
}

// threadDeadAfter reports whether held has no use after its operand id:
// every use and write of held in the body comes before id or lies in
// another arm of a match or if around it, and no loop
// around id lies outside held's declaration (a later pass would read it).
// The value walk copies an owned operand that has any later use (tsplit in
// TestHandoverAgrees: threadReady refuses it), so no program it lowers
// today reaches here with a later use; the check keeps w from naming a
// storage someone writes if that ever changes.
func (fc *funcCtx) threadDeadAfter(held *check.Var, id *syntax.Ident) bool {
	w := fc.vwalk
	if w == nil || w.vars == nil || w.vars[held] == nil {
		return false
	}
	vv := w.vars[held]
	var at *vocc
	for _, o := range vv.occs {
		if o.id == id {
			at = o
		}
	}
	if at == nil {
		return false
	}
	for _, l := range at.loops {
		if !containsNode(vv.loops, l) {
			return false
		}
	}
	for _, o := range append(append([]*vocc{}, vv.occs...), vv.writes...) {
		// A use in another arm of one match or if never runs after it.
		if o != at && o.pre > at.pre && !w.exclusive(at.id, o.id) {
			return false
		}
	}
	return true
}

// threadAssign lowers `u = f(…, u)` to f's pointer variant when it
// qualifies, and reports whether it did. u then holds what the variant
// wrote, the value the call returns.
func (fc *funcCtx) threadAssign(s *syntax.AssignStmt) bool {
	if s.Tok != syntax.ASSIGN || len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return false
	}
	id, ok := unparen(s.Lhs[0]).(*syntax.Ident)
	call, ok2 := unparen(s.Rhs[0]).(*syntax.CallExpr)
	if !ok || !ok2 {
		return false
	}
	v, _ := fc.l.info.Uses[id].(*check.Var)
	tf, c := fc.threadReady(call, v)
	if tf == nil || tf.result != nil {
		return false
	}
	text := fc.threadText(call, c, tf, v)
	fc.identify(call, c)
	fc.line(text)
	return true
}

// threadExit lowers the exit x (a return's value or the body's last) of a
// pointer variant: the threaded part stays in *p, or is stored there, and
// the rest is returned.
func (fc *funcCtx) threadExit(x syntax.Expr) {
	t := fc.thread
	held := t.fn.held
	ux := unparen(x)
	isHeld := func(e syntax.Expr) bool {
		id, ok := unparen(e).(*syntax.Ident)
		if !ok || fc.l.vals.clone[e] || fc.l.vals.clone[id] {
			return false
		}
		// u, or a name threadLet bound to u's storage.
		v, _ := fc.l.info.Uses[id].(*check.Var)
		return v == held || v != nil && fc.locals[v] != "" && fc.locals[v] == fc.locals[held]
	}
	store := func(e syntax.Expr) {
		fc.line("*" + t.p + " = " + fc.value(e))
	}
	if call, ok := ux.(*syntax.CallExpr); ok {
		if tf, c := fc.threadReady(call, held); tf != nil && (tf.result == nil) == (t.fn.result == nil) {
			// A tail call on the same record: its variant writes *p.
			text := fc.threadText(call, c, tf, held)
			fc.identify(call, c)
			if t.fn.result == nil {
				fc.line(text)
				fc.line("return")
				return
			}
			fc.line("return " + text)
			return
		}
	}
	if t.fn.result == nil {
		if !isHeld(ux) {
			store(ux)
		}
		fc.line("return")
		return
	}
	if tup, ok := ux.(*syntax.TupleExpr); ok && len(tup.Elts) == 2 {
		x0, x1 := tup.Elts[0], tup.Elts[1]
		if isHeld(x1) {
			fc.line("return " + fc.assignedTo(x0, fc.value(x0), t.fn.result))
			return
		}
		r := fc.temp("r")
		fc.line("var " + r + " " + fc.goType(t.fn.result) + " = " + fc.assignedTo(x0, fc.value(x0), t.fn.result))
		store(x1)
		fc.line("return " + r)
		return
	}
	r := fc.temp("r")
	fc.line(r + " := " + fc.value(ux))
	fc.line("*" + t.p + " = " + r + "." + tupleField(1))
	fc.line("return " + r + "." + tupleField(0))
}

// threadLit is the in-place form of an owned Modify or Update site s whose
// literal is one call of a pointer variant on its parameter: the runtime
// body's name and body and the callback's Go text, or ok false.
func (fc *funcCtx) threadLit(s *refSite, x *syntax.CallExpr) (string, v1.Body, func() string, bool) {
	lit := s.lit
	if lit == nil || lit.Type == nil || lit.Type.Params == nil || lit.Body == nil || len(lit.Body.List) != 1 {
		return "", v1.Body{}, nil, false
	}
	var t *check.Var
	for _, field := range lit.Type.Params.List {
		for _, id := range field.Names {
			if t != nil {
				return "", v1.Body{}, nil, false
			}
			t, _ = fc.l.info.Defs[id].(*check.Var)
		}
	}
	es, ok := lit.Body.List[0].(*syntax.ExprStmt)
	if t == nil || !ok {
		return "", v1.Body{}, nil, false
	}
	call, ok := unparen(es.X).(*syntax.CallExpr)
	if !ok {
		return "", v1.Body{}, nil, false
	}
	uses := 0
	syntax.Inspect(lit.Body, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok && fc.l.info.Uses[id] == check.Object(t) {
			uses++
		}
		return true
	})
	if uses != 1 {
		return "", v1.Body{}, nil, false
	}
	if cap := fc.l.info.TaskCaptures[lit]; cap != nil && !cap.Repeated {
		return "", v1.Body{}, nil, false
	}
	if sig := fc.l.info.Literals[lit]; sig == nil || len(rowElems(sig.Errors)) > 0 {
		return "", v1.Body{}, nil, false
	}
	// t is (*p) while the call's readiness and text are decided.
	saved, had := fc.locals[t]
	fc.locals[t] = "(*p)"
	tf, c := fc.threadReady(call, t)
	restore := func() {
		if had {
			fc.locals[t] = saved
		} else {
			delete(fc.locals, t)
		}
	}
	restore()
	if tf == nil {
		return "", v1.Body{}, nil, false
	}
	name := strings.TrimSuffix(s.form.name, "Owned") + "InPlace"
	body, err := v1.BodyOf(name)
	if err != nil || s.form.cb >= len(body.Params) || body.Params[s.form.cb].Func == nil {
		return "", v1.Body{}, nil, false
	}
	if n := len(body.Params[s.form.cb].Func.Results); n != 0 && n != 1 || (n == 1) != (tf.result != nil) {
		return "", v1.Body{}, nil, false
	}
	// The callback's result is R as the call instantiates it.
	var result check.Type
	if tf.result != nil {
		tup, ok := underlying(fc.typeOf(call)).(*check.Tuple)
		if !ok || len(tup.Types) != 2 {
			return "", v1.Body{}, nil, false
		}
		result = tup.Types[0]
	}
	text := func() string {
		return fc.envClosure(capturedEnv, "e", x, func(env string) (params []string, results, out string) {
			p := fc.scope.alloc("p")
			params = []string{p + " *" + fc.goType(s.elem)}
			saved, had := fc.locals[t]
			fc.locals[t] = "(*" + p + ")"
			call := fc.threadText(call, c, tf, t)
			if had {
				fc.locals[t] = saved
			} else {
				delete(fc.locals, t)
			}
			ind := strings.Repeat("\t", fc.depth+1)
			if tf.result == nil {
				return params, "", ind + call + "\n"
			}
			return params, " " + fc.goType(result), ind + "return " + call + "\n"
		})
	}
	return name, body, text, true
}
