package lower

// The read worker: a read-only record parameter passed by pointer (REUSE
// RU9, the read mode of the pointer variant).
//
// Go copies a by-value struct of more than four words through memory at
// every call: dense.FindText(*s, text) copied the whole Strings table per
// interned name (C0b), and ViewOf(t, id) the whole Tree per row (B2's
// VW2). An Ergo parameter is never assigned (only a let mut is), so a
// callee that does not take the parameter's address or capture it only
// reads it. Such a function f gets a worker fRead that takes the record
// by pointer: its body is f's IR body after a pass (readBody) in which
// each read of the parameter reads *p, a field read reads through p, and
// an address the body passes on to another read worker is p itself. When
// the pass refuses, or f keeps its source body, the worker calls f with
// *p, which is f's own cost and never wrong.
//
// A call f(…, x, …) passes &x, and f(…, *b, …) passes b, when nothing can
// write the record during the call (readCall): f is pure (no environment,
// so no operation reaches a closure that holds x), and every other
// operand is a name or a constant whose type holds no pointer and no
// function (so no operand runs code before the call, and the callee holds
// no other way to the record). Then the callee reads the same words
// through the pointer that it would have read from its copy.
//
// The rule reads only types and the callee's body, never a function's
// name: a std function takes the worker as a user's does.
//
// Prior art: OCaml and Koka pass every boxed value by reference and copy
// nothing; Rust's ABI passes a large by-value aggregate by hidden
// reference when the callee cannot observe the difference; Swift's
// borrowed parameter convention is the default for non-consumed
// arguments. GHC's worker/wrapper splits f into a worker of a cheaper
// convention beside the wrapper, as fRead beside f.
//
// The reference is readFormLowering "off": no worker, every call copies.

import (
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// readFormLowering "off" is the reference (no read worker). Set by a test
// (SetReadFormForTest) or by a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.readFormLowering=off.
var readFormLowering string

func readFormOn() bool { return readFormLowering != "off" }

// SetReadFormForTest turns the read worker on or off and returns the
// function that restores the setting.
func SetReadFormForTest(on bool) func() {
	saved := readFormLowering
	readFormLowering = "off"
	if on {
		readFormLowering = ""
	}
	return func() { readFormLowering = saved }
}

// readWords is the size, in Go words, above which a record goes by
// pointer: Go passes a struct of up to four words in registers.
const readWords = 4

// readKey names f's read worker.
func readKey(f *check.Func) pkgKey { return pkgKey{"read", f} }

// reserveRead gives, in the naming pass, the name of the read worker of
// each function of pkgs with a read parameter that some call in pkgs
// passes a local or a borrow's target: a function no such call reaches
// gets no worker (readOf).
func (l *lowerer) reserveRead(pkgs []*check.Package) {
	if l.ir == nil || !readFormOn() {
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
				call, ok := n.(*syntax.CallExpr)
				if !ok {
					return true
				}
				c := info.Calls[call]
				if c == nil || c.Kind != check.CallFunc || c.Func == nil {
					return true
				}
				f := c.Func
				j, seen := param[f]
				if !seen {
					j = readParam(f)
					param[f] = j
				}
				if j >= 0 && readPlace(info, argOf(call, c, j)) != nil {
					l.pkgName(readKey(f), f.Name+"Read")
				}
				return true
			})
		}
	}
}

// readPlace is the variable a read operand names, x or *x, or nil.
func readPlace(info *check.Info, x syntax.Expr) *check.Var {
	x = unparen(x)
	if star, ok := x.(*syntax.StarExpr); ok {
		x = unparen(star.X)
	}
	id, ok := x.(*syntax.Ident)
	if !ok {
		return nil
	}
	v, _ := info.Uses[id].(*check.Var)
	return v
}

// readParam is the index of f's read parameter: the first record
// parameter of more than readWords words that f's body neither takes the
// address of nor names inside a function literal or a trailing block, of
// an infallible function with no type parameters and no witnesses. It is
// -1 when f has none.
func readParam(f *check.Func) int {
	if f == nil || f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || f.Pkg == nil || f.Pkg.Info == nil {
		return -1
	}
	sig := f.Sig
	if f.Ptr || len(sig.TParams) > 0 || sig.Fallible || len(sig.Results) > 1 || len(witnessParams(sig)) > 0 {
		return -1
	}
	info := f.Pkg.Info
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
		n, ok := sig.Params[j].Type.(*check.Named)
		if v == nil || !ok {
			continue
		}
		if _, record := underlying(n).(*check.Struct); !record || goWords(n, 0) <= readWords {
			continue
		}
		if readOnly(info, f.Decl.Body, v) {
			return j
		}
	}
	return -1
}

// readOnly reports a body that neither takes v's address nor names v
// inside a function literal or a trailing block.
func readOnly(info *check.Info, body syntax.Node, v *check.Var) bool {
	ok := true
	syntax.Inspect(body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncLit:
			ok = !namesVar(info, n, v)
			return false
		case *syntax.CallExpr:
			if n.Trailing != nil && namesVar(info, n.Trailing, v) {
				ok = false
			}
		case *syntax.UnaryExpr:
			if n.Op.String() == "&" && namesVar(info, n.X, v) {
				ok = false
			}
		}
		return ok
	})
	return ok
}

// namesVar reports whether n names v.
func namesVar(info *check.Info, n syntax.Node, v *check.Var) bool {
	found := false
	syntax.Inspect(n, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok && info.Uses[id] == check.Object(v) {
			found = true
		}
		return !found
	})
	return found
}

// goWords is the size of t's Go form in words, an estimate where the
// form is not fixed (a union, a type parameter: two).
func goWords(t check.Type, depth int) int {
	if depth > 8 {
		return 2
	}
	switch u := underlying(t).(type) {
	case *check.Basic:
		if u.Name == "string" {
			return 2
		}
		return 1
	case *check.Slice:
		return 3
	case *check.Map, *check.Pointer, *check.Signature:
		return 1
	case *check.Array:
		return int(u.Len) * goWords(u.Elem, depth+1)
	case *check.Struct:
		n := 0
		for _, f := range u.Fields {
			n += goWords(f.Type, depth+1)
		}
		return n
	}
	return 2
}

// holdsRef reports a type whose values can hold a pointer or a function:
// an operand of such a type could reach the record a read worker reads.
func holdsRef(t check.Type, depth int) bool {
	if depth > 8 {
		return true
	}
	switch u := underlying(t).(type) {
	case *check.Basic:
		return false
	case *check.Pointer, *check.Signature:
		return true
	case *check.Slice:
		return holdsRef(u.Elem, depth+1)
	case *check.Array:
		return holdsRef(u.Elem, depth+1)
	case *check.Map:
		return holdsRef(u.Key, depth+1) || holdsRef(u.Elem, depth+1)
	case *check.Struct:
		for _, f := range u.Fields {
			if holdsRef(f.Type, depth+1) {
				return true
			}
		}
		return false
	}
	return true
}

// readOf is the parameter index of fd's read worker and its Go name, or
// -1: a function with a read parameter (at its receiver for a Go method)
// whose worker a call reaches (reserveRead).
func (l *lowerer) readOf(fd *funcDecl) (int, string) {
	if l.ir == nil || !readFormOn() || fd == nil || fd.extern != "" || fd.fallible || fd.ptr {
		return -1, ""
	}
	f := fd.fn
	j := readParam(f)
	if j < 0 || len(l.ownedParams(f)) > 0 || (fd.method != nil && j != 0) {
		return -1, ""
	}
	if k, _ := l.inPlaceOf(fd); k >= 0 {
		// A same-place function's rebinding takes its update worker
		// (ir_forms_update.go), which expects the record itself.
		return -1, ""
	}
	name, called := l.pkgNames[readKey(f)]
	if !called {
		return -1, ""
	}
	return j, name
}

// readCall is the name of fd's read worker when the call x of c, whose
// IR operands are args (the environment first when fd takes one, after a
// method's receiver), can pass its read operand by pointer; it then puts
// the pointer into args. It is "" otherwise, and args are unchanged.
func (b *irBuilder) readCall(x *syntax.CallExpr, c *check.Call, fd *funcDecl, args []*irExpr) string {
	if !readFormOn() || x.Trailing != nil || c.Site != nil || len(c.TypeArgs) > 0 || b.copyCall(x, c) != "" || b.ownedCallName(x, c.Func, fd.name) != fd.name {
		return ""
	}
	j, name := b.l.readOf(fd)
	if j < 0 || j >= len(args) {
		return ""
	}
	v := readPlace(b.l.info, argOf(x, c, j))
	if v == nil {
		return ""
	}
	i, local := b.locals[v]
	if !local || !b.readSafe(x, c, fd, j, v) {
		return ""
	}
	at := args[j]
	_, borrow := v.Type.(*check.Pointer)
	switch {
	case !borrow && at.K == "local" && at.I == i:
		ptr := &irExpr{K: "addr", Pos: at.Pos, X: at}
		args[j] = ptr
		if b.readAddrs == nil {
			b.readAddrs = map[*irExpr]bool{}
		}
		b.readAddrs[ptr] = true
	case borrow && at.K == "deref" && at.X != nil && at.X.K == "local" && at.X.I == i:
		args[j] = at.X
	default:
		return ""
	}
	return name
}

// readSafe reports a call x of fd during which nothing can write v, its
// read operand j: fd is pure, so no operation runs a closure that holds
// v, and every other operand is a name other than v, or a constant, whose
// type holds no pointer and no function.
func (b *irBuilder) readSafe(x *syntax.CallExpr, c *check.Call, fd *funcDecl, j int, v *check.Var) bool {
	if !fd.pure {
		return false
	}
	info := b.l.info
	n := len(x.Args)
	if c.Recv != nil {
		n++
	}
	for k := 0; k < n; k++ {
		if k == j {
			continue
		}
		a := unparen(argOf(x, c, k))
		if _, constant := info.Values[a]; constant {
			continue
		}
		id, isName := a.(*syntax.Ident)
		if !isName || info.Uses[id] == check.Object(v) || holdsRef(info.Types[a], 0) {
			return false
		}
	}
	return true
}

// readWorker writes the read worker of fd, whose body build ended with
// ok, deferred from irState.body after its finish: the head into the
// generated part and the IR body (readBody's, or one that calls f).
func (st *irState) readWorker(b *irBuilder, fd *funcDecl, params []*check.Var, gates []string, drop bool, ok *bool) {
	if st.census != nil || drop || b.copyName(fd.fn) != "" || b.fc.frame.static != nil {
		return
	}
	for _, g := range gates {
		if g == "known-callback variant" {
			return
		}
	}
	j, name := b.l.readOf(fd)
	if j < 0 || len(params) != len(fd.fn.Sig.Params) {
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
	for i, v := range params {
		typ := b.goType(f.Sig.Params[i].Type, site)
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
			if !fd.pure {
				env = local
				heads = append(heads, b.names.alloc("env")+" *"+b.l.env())
				local++
			}
			continue
		}
		if i == 0 && !fd.pure {
			env = local
			heads = append(heads, b.names.alloc("env")+" *"+b.l.env())
			local++
		}
		heads = append(heads, pn+" "+typ)
		locals[i] = local
		local++
	}
	var fn *irFunc
	if *ok && params[j] != nil {
		fn = b.readBody(slot)
	}
	if fn == nil {
		fn = b.callingRead(fd, len(params), locals, env, slot, p)
	}
	fn.Name = name
	if fd.method != nil {
		fn.Name = fd.method.name + "." + name
	}
	fn.Body = irScopesIncrease(irUseLocals(fn.Body)) // ir_end.go
	st.out.Funcs = append(st.out.Funcs, *fn)
	st.report.IR = append(st.report.IR, fn.Name)
	b.l.gen.WriteString("// " + name + " is " + fd.name + " reading its record parameter through a pointer (REUSE read worker); its body is IR.\nfunc " + recv + name + "(" + strings.Join(heads, ", ") + ")" + b.fc.resultList(b.fc.frame.result, false) + "\n\n")
}

// callingRead is the worker body return f(…, *p, …): f's own cost.
func (b *irBuilder) callingRead(fd *funcDecl, n int, locals map[int]int, env, slot int, p irPos) *irFunc {
	l := func(i int) *irExpr { return &irExpr{K: "local", Pos: p, I: i} }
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
		recv := l(locals[0])
		if locals[0] == slot {
			recv = &irExpr{K: "deref", Pos: p, X: recv}
		}
		call = &irExpr{K: "mcall", Pos: p, Name: fd.name, X: recv, Args: args}
	} else {
		call = &irExpr{K: "call", Pos: p, Name: fd.name, Args: args}
	}
	if b.fc.frame.result == nil {
		return &irFunc{Pos: p, End: p, Body: []*irStmt{{K: "expr", Pos: p, X: call}, {K: "ret", Pos: p}}}
	}
	return &irFunc{Pos: p, End: p, Body: []*irStmt{{K: "ret", Pos: p, X: call}}}
}

// readBody is the worker's body from b's built body, its read parameter
// the local slot, now a pointer: nil when the pass refuses.
func (b *irBuilder) readBody(slot int) (fn *irFunc) {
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
	reads := map[*irExpr]bool{}
	body := cloneStmts(src.Body, func(old, new *irExpr) {
		if b.readAddrs[old] {
			reads[new] = true
		}
	})
	fn.Body = readStmts(body, slot, reads)
	return fn
}

// readStmts rewrites list for a worker whose read parameter is the
// pointer local slot; a statement that writes the slot refuses.
func readStmts(list []*irStmt, slot int, reads map[*irExpr]bool) []*irStmt {
	for _, s := range list {
		switch s.K {
		case "set", "def":
			if s.Local == slot {
				irNo("read worker that writes its parameter")
			}
		case "tdef":
			for _, l := range s.Ls {
				if l == slot {
					irNo("read worker that writes its parameter")
				}
			}
		case "store":
			for x := s.X; x != nil; x = x.X {
				if x.K == "local" && x.I == slot {
					irNo("read worker that writes its parameter")
				}
			}
		}
		if s.Key != nil && *s.Key == slot || s.Val != nil && *s.Val == slot {
			irNo("read worker that writes its parameter")
		}
		s.X = readExpr(s.X, slot, reads)
		s.Y = readExpr(s.Y, slot, reads)
		s.Then = readStmts(s.Then, slot, reads)
		s.Else = readStmts(s.Else, slot, reads)
		s.Body = readStmts(s.Body, slot, reads)
		for _, c := range s.Cases {
			c.Body = readStmts(c.Body, slot, reads)
			for i := range c.Vals {
				c.Vals[i] = readExpr(c.Vals[i], slot, reads)
			}
		}
	}
	return list
}

// readExpr is e with each read of the read parameter's value a read of
// *slot: a field read stays on the pointer, which Go reads through, and
// an address passed on to a read worker is the pointer itself. Any other
// address of the parameter refuses.
func readExpr(e *irExpr, slot int, reads map[*irExpr]bool) *irExpr {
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
		if !reads[e] {
			irNo("read worker that takes its parameter's address")
		}
		return e.X
	case e.K == "func":
		irNo("read worker with a function literal")
	}
	e.X = readExpr(e.X, slot, reads)
	e.Y = readExpr(e.Y, slot, reads)
	for i := range e.Args {
		e.Args[i] = readExpr(e.Args[i], slot, reads)
	}
	for i := range e.Elems {
		e.Elems[i] = readExpr(e.Elems[i], slot, reads)
	}
	return e
}
