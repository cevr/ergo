package lower

import (
	"sort"
	"strconv"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Option results (IR2-FLIP B-OPTRES). A function that gives an Option[T]
// returns the flat Option struct, {tag; v0 Some[T]}, and a match on its
// call switches on the tag: where Go inlines the function, its SSA keeps
// the struct's tag as a value the branch tests again, as it does not for
// Go's comma-ok pair (a hand Go probe, B-OPTRES state.md: the struct 16.0
// instructions a call, (T, bool) 12.4, as the hand-written control).
//
// So such a function has a worker that returns (T, bool), Go's comma-ok:
// the value and whether it is there. The function keeps its Go signature
// and becomes the worker's wrapper, for every caller that is not a match
// on its direct call in an IR body (a value, a function value, a text
// body). A match on a direct call, with one arm for Some and one for None
// or _, binds the worker's pair and is an if on its flag, the Some arm's
// binding the Some built from the value. This is flatRes's worker/wrapper
// (ir_forms_flat.go), for an Option instead of a failure, with the pair
// as Go results: the out pointer of the flat convention costs a store and
// a load where Go does not inline (35.1 against the pair's 33.0).
//
// The worker is the callee's own IR body with each return rewritten
// (optReturn): Some(e) returns e and true, None the zero and false, and
// any other Option value is read once and split. Where the callee has no
// IR body of its own, the worker calls the wrapper and splits its result
// (trivialOptWorker), so every call site that chose the worker has one.
// The reference is optLowering "off": no worker, every match switches on
// the tag, as before this unit.

// optLowering selects the option-result convention: "" (on) or "off"
// (the reference), set by
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.optLowering=off.
var optLowering = ""

// optRes is the option-result convention of one function.
type optRes struct {
	f      *check.Func
	name   string // the wrapper's Go name: the function's own
	worker string // the worker's Go name
	gt     string // Option[T], as the IR spells it
	someT  string // Some[T], as the IR spells it
	noneT  string // None, as the IR spells it
	val    string // T, as the IR spells it
	text   string // T, as Go text spells it (the worker's head)
	some   int    // Some's tag
	none   int    // None's tag
	slot   string // Some's slot in the struct
	field  string // Some's Value, its Go field
	params int    // the wrapper's Go parameter slots: the environment, then the parameters
	used   bool   // a call site calls the worker
	built  bool   // the worker is the function's own body (optSplit)
}

// optResOf is f's option-result convention, or nil: f is a declared
// function of the program or std with a body, not a method, not generic,
// every parameter named and none a function or taken, no failure row, and
// one result, a flat Option[T] whose T has a value.
func (b *irBuilder) optResOf(f *check.Func) (or *optRes) {
	st := b.st
	if optLowering == "off" || st == nil || st.census != nil || f == nil {
		return nil
	}
	if got, ok := st.opt[f]; ok {
		return got
	}
	if st.opt == nil {
		st.opt = map[*check.Func]*optRes{}
	}
	defer func() {
		if r := recover(); r != nil {
			if _, no := r.(irUnsupported); !no {
				panic(r)
			}
			or = nil // a type the IR does not spell: no worker
		}
		st.opt[f] = or
	}()
	if f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || f.Decl.Recv != nil || f.Sig == nil || f == b.l.mainFunc() {
		return nil
	}
	if len(f.Sig.TParams) > 0 || len(f.Sig.Results) != 1 || len(f.Sig.Takes) > 0 || f.Sig.TakesSelf || len(rowElems(f.Sig.Errors)) > 0 {
		return nil
	}
	for _, p := range f.Sig.Params {
		if p == nil || len(p.Name) == 0 || p.Name == "_" {
			return nil
		}
		if _, fn := p.Type.(*check.Signature); fn {
			return nil
		}
	}
	ot := f.Sig.Results[0]
	if !isOptionType(ot) {
		return nil
	}
	fu := b.flatOf(ot)
	if fu == nil || fu.niche || fu.shared {
		return nil
	}
	t := optionElem(ot)
	if isNoValue(t) || isTuple(t) {
		return nil
	}
	fd := b.l.funcDecl(f)
	if fd.method != nil || fd.extern != "" || fd.fallible {
		return nil
	}
	some, none := optionVariants(ot, f.Decl)
	or = &optRes{f: f, name: fd.name, some: fu.tagOf(some), none: fu.tagOf(none), params: len(f.Sig.Params)}
	if or.some < 0 || or.none < 0 || !fu.slot[or.some] {
		return nil
	}
	if !fd.pure {
		or.params++
	}
	field, ok := b.l.typeDecl(some.(*check.Named).Obj, f.Decl).fieldName["Value"]
	if !ok {
		return nil
	}
	or.slot, or.field = slotName(or.some), field
	or.gt, or.val, or.text = b.goType(ot, f.Decl), b.goType(t, f.Decl), b.fc.goType(t)
	or.someT, or.noneT = b.goType(some, f.Decl), b.goType(none, f.Decl)
	or.worker = b.l.names.alloc(fd.name + "Opt")
	return or
}

// optCall is the option-result convention of the callee of call, nil
// unless call calls a declared function directly with no type arguments.
func (b *irBuilder) optCall(call *syntax.CallExpr) *optRes {
	c := b.l.info.Calls[call]
	if c == nil || c.Kind != check.CallFunc || c.Func == nil || len(c.TypeArgs) > 0 || call.Trailing != nil {
		return nil
	}
	return b.optResOf(c.Func)
}

// optValue is the Some's value of the Option in the local o: its slot's
// Value.
func (or *optRes) optValue(o int, p irPos) *irExpr {
	return &irExpr{K: "field", Pos: p, Name: or.field, X: &irExpr{K: "field", Pos: p, Name: or.slot, X: &irExpr{K: "local", Pos: p, I: o}}}
}

// optIsSome is the test that the Option in the local o is a Some.
func (or *optRes) optIsSome(o int, p irPos) *irExpr {
	tag := &irExpr{K: "field", Pos: p, Name: "tag", X: &irExpr{K: "local", Pos: p, I: o}}
	return &irExpr{K: "bin", Pos: p, Op: "==", X: tag, Y: &irExpr{K: "const", Pos: p, T: "uint8", V: strconv.Itoa(or.some)}}
}

// optMatch is the match s on a direct call of a function with the option
// result convention, when it has two clauses, one of `case Some[T]` or
// `case Some[T] as x`, the other of `case None` or `case _`: the worker's
// pair bound, then an if on its flag with the clauses in source order. ok
// is false for any other match, before anything is built.
func (b *irBuilder) optMatch(s *syntax.TypeSwitchStmt, ret bool, to *yieldTo) ([]*irStmt, bool) {
	call, isCall := unparen(s.Subjects[0].X).(*syntax.CallExpr)
	if !isCall || len(s.Clauses) != 2 {
		return nil, false
	}
	or := b.optCall(call)
	if or == nil {
		return nil, false
	}
	ot := b.l.info.Types[s.Subjects[0].X]
	if ot == nil || b.goType(ot, call) != or.gt {
		return nil, false
	}
	some, _ := optionVariants(ot, call)
	// Each clause: whether it is Some's, and its binding.
	isSome := make([]bool, 2)
	as := make([]*check.Var, 2)
	for i, cl := range s.Clauses {
		if len(cl.List) > 1 {
			return nil, false
		}
		if len(cl.List) == 0 {
			continue // default: the other clause's complement
		}
		pt := b.l.info.Patterns[cl.List[0]]
		if pt == nil {
			return nil, false
		}
		var t check.Type
		switch pt.Kind {
		case check.PatWildcard:
			continue
		case check.PatTypeTest:
			t = pt.Type
		case check.PatAs:
			t, as[i] = pt.Elems[0].Type, pt.Var
		default:
			return nil, false
		}
		n, named := t.(*check.Named)
		if !named {
			return nil, false
		}
		isSome[i] = n.Obj == some.(*check.Named).Obj
		if !isSome[i] && as[i] != nil {
			return nil, false // None as x: the binding is None's zero record; the switch keeps it
		}
	}
	if isSome[0] == isSome[1] {
		return nil, false // no clause, or both, take Some
	}
	p := b.pos(s, s.Pos())
	pre, x := b.rawCall(call)
	p = past(p, pre)
	v := b.temp("v", or.val, p)
	flag := b.temp("ok", "bool", p)
	val := &irExpr{K: "local", Pos: p, I: v}
	var cond *irExpr
	if x.K == "call" && x.Name == or.name {
		or.used = true
		w := *x
		w.Name = or.worker
		pre = append(pre, &irStmt{K: "tdef", Pos: p, Ls: []int{v, flag}, X: &w})
		cond = &irExpr{K: "local", Pos: p, I: flag}
	} else {
		// The call's Go form is not a plain call of the function: read its
		// Option once and split it here.
		o := b.temp("o", or.gt, p)
		pre = append(pre, &irStmt{K: "def", Pos: p, Local: o, X: x},
			&irStmt{K: "def", Pos: p, Local: v, X: or.optValue(o, p)},
			&irStmt{K: "def", Pos: p, Local: flag, X: or.optIsSome(o, p)})
		cond = &irExpr{K: "local", Pos: p, I: flag}
	}
	if !isSome[0] {
		cond = &irExpr{K: "un", Pos: p, Op: "!", X: cond}
	}
	bodies := make([][]*irStmt, 2)
	for i, cl := range s.Clauses {
		cp := b.pos(cl, cl.Case)
		var body []*irStmt
		if as[i] != nil {
			name := b.named(as[i].Name, b.goType(some, cl), cp)
			if _, dup := b.locals[as[i]]; dup {
				irNo("local declared twice")
			}
			b.locals[as[i]] = name
			lit := b.recordFieldLit(some, &irExpr{K: "lit", Pos: cp, T: b.goType(some, cl)}, "Value", val, cl)
			body = append(body, &irStmt{K: "def", Pos: cp, Local: name, X: lit})
		}
		bodies[i] = append(body, b.scoped(cl, b.arm(cl.Body, ret, to), cp)...) // ir_own.go
	}
	second := b.pos(s.Clauses[1], s.Clauses[1].Case)
	end := b.pos(s, s.Rbrace)
	ifs := &irStmt{K: "if", Pos: p, End: second, X: cond, Then: bodies[0], ElsePos: second, ElseEnd: end, Else: bodies[1]}
	return append(pre, ifs), true
}

// optSplit makes f's built body, when f has the option-result convention,
// its worker's, and f's body the wrapper: the worker's pair, then the
// Some of its value where it has one, None else. slots are the Go
// parameters' local slots.
func (b *irBuilder) optSplit(f *check.Func, name string, slots int) {
	if b.law != nil || b.own != nil || len(b.fc.witness) > 0 {
		return
	}
	or := b.optResOf(f)
	if or == nil || or.name != name || or.built || slots != or.params {
		return
	}
	var walk func(list []*irStmt) []*irStmt
	walk = func(list []*irStmt) []*irStmt {
		var res []*irStmt
		for _, s := range list {
			if s.K == "ret" {
				res = append(res, b.optReturn(or, s)...)
				continue
			}
			s.Then, s.Else, s.Body = walk(s.Then), walk(s.Else), walk(s.Body)
			for _, c := range s.Cases {
				c.Body = walk(c.Body)
			}
			res = append(res, s)
		}
		return res
	}
	body := walk(b.fn.Body)
	worker := *b.fn
	worker.Name, worker.Body = or.worker, body
	b.st.out.Funcs = append(b.st.out.Funcs, worker)
	or.built = true
	p, end := b.fn.Pos, b.fn.End
	b.fn.Locals = nil
	b.next = or.params
	b.fn.Body = or.wrapper(b.temp("v", or.val, p), b.temp("ok", "bool", p), p, end)
}

// wrapper is the function's body over its worker: v and ok are its
// locals after the parameters.
func (or *optRes) wrapper(v, ok int, p, end irPos) []*irStmt {
	args := make([]*irExpr, or.params)
	for i := range args {
		args[i] = &irExpr{K: "local", Pos: p, I: i}
	}
	return []*irStmt{
		{K: "tdef", Pos: p, Ls: []int{v, ok}, X: &irExpr{K: "call", Pos: p, Name: or.worker, Args: args}},
		{K: "if", Pos: p, End: p, X: &irExpr{K: "local", Pos: p, I: ok}, Then: []*irStmt{{K: "ret", Pos: p, X: or.option(or.some, &irExpr{K: "local", Pos: p, I: v}, p)}}},
		{K: "ret", Pos: end, X: or.option(or.none, nil, end)},
	}
}

// option is the Option of tag k, Some with the value x or None, as the
// erased variant form spells it (eraseVariant): the struct's of method on
// its zero.
func (or *optRes) option(k int, x *irExpr, p irPos) *irExpr {
	var arg *irExpr
	if x != nil {
		arg = &irExpr{K: "lit", Pos: p, T: or.someT, Keys: []string{or.field}, Elems: []*irExpr{x}}
	} else {
		arg = &irExpr{K: "zero", Pos: p, T: or.noneT}
	}
	return &irExpr{K: "mcall", Pos: p, Name: ofName(k), X: &irExpr{K: "zero", Pos: p, T: or.gt}, Args: []*irExpr{arg}}
}

// optEnd ends the option-result convention of a lowering: the trivial
// worker of each function a call site chose that has no worker of its own
// body (optSplit), and each worker's Go head beside its wrapper's,
// appended to main.go's code.
func (st *irState) optEnd(l *lowerer, code []byte) []byte {
	var ors []*optRes
	for _, or := range st.opt {
		if or != nil && (or.used || or.built) {
			ors = append(ors, or)
		}
	}
	sort.Slice(ors, func(i, j int) bool { return ors[i].worker < ors[j].worker })
	src := string(code)
	for _, or := range ors {
		lead, params, names, ok := wrapperHead(src, or.name)
		if !ok {
			ice(or.f.Decl, "the option-result function %s has no Go head %s in main.go", or.f.Name, or.name)
		}
		if !or.built {
			st.trivialOptWorker(l, or, names)
		}
		code = append(code, []byte("\n"+lead+"func "+or.worker+"("+params+") ("+or.text+", bool)\n")...)
	}
	return code
}

// trivialOptWorker writes or's worker as a call of its wrapper whose
// Option it splits.
func (st *irState) trivialOptWorker(l *lowerer, or *optRes, params map[string]bool) {
	b := &irBuilder{l: l, st: st, env: -1}
	d := or.f.Decl
	p, end := b.pos(d, d.Pos()), b.pos(d, d.Body.Rbrace)
	fn := &irFunc{Name: or.worker, Pos: p, End: end}
	args := make([]*irExpr, or.params)
	for i := range args {
		args[i] = &irExpr{K: "local", Pos: p, I: i}
	}
	o := or.params
	fn.Locals = []irLocal{{Name: freeName("o", params), Type: or.gt, Pos: p}}
	fn.Body = []*irStmt{
		{K: "def", Pos: p, Local: o, X: &irExpr{K: "call", Pos: p, Name: or.name, Args: args}},
		{K: "ret", Pos: end, X: or.optValue(o, end), Y: or.optIsSome(o, end)},
	}
	st.out.Funcs = append(st.out.Funcs, *fn)
}

// optReturn is s, a return of the function's body, in the worker: the
// value and the flag.
func (b *irBuilder) optReturn(or *optRes, s *irStmt) []*irStmt {
	p := s.Pos
	pair := func(v, ok *irExpr) *irStmt { return &irStmt{K: "ret", Pos: p, X: v, Y: ok} }
	flag := func(ok bool) *irExpr { return &irExpr{K: "const", Pos: p, T: "bool", V: strconv.FormatBool(ok)} }
	x := s.X
	if x == nil {
		irNo("return without its Option")
	}
	if x.K == "mcall" && x.X != nil && x.X.K == "zero" && x.X.T == or.gt && len(x.Args) == 1 {
		switch x.Name {
		case ofName(or.some):
			return []*irStmt{pair(&irExpr{K: "field", Pos: p, Name: or.field, X: x.Args[0]}, flag(true))}
		case ofName(or.none):
			if k := x.Args[0].K; k == "zero" || k == "local" {
				// None's record has no fields: reading it has no effect.
				return []*irStmt{pair(&irExpr{K: "zero", Pos: p, T: or.val}, flag(false))}
			}
		}
	}
	// Any other Option: read it once and split it.
	o := b.temp("o", or.gt, p)
	return []*irStmt{{K: "def", Pos: p, Local: o, X: x}, pair(or.optValue(o, p), or.optIsSome(o, p))}
}
