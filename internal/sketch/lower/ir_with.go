package lower

// IR builder: with A, …, Z { block } (G6). The emitter's with (calls.go):
// each operand of a named context copies the environment, builds the
// context's providers into the copy by the context's builder, and runs
// what it holds against the copy, with no closure (rows.md, With 7 and 8).
// The block's tail is the with's value. See ir.go.

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// isWith reports a with expression: a call of kind CallWith.
func (b *irBuilder) isWith(x syntax.Expr) (*syntax.CallExpr, bool) {
	call, ok := unparen(x).(*syntax.CallExpr)
	if !ok {
		return nil, false
	}
	c := b.l.info.Calls[call]
	return call, c != nil && c.Kind == check.CallWith
}

// withStmt is the with x; ret says its block's tail is the function's
// result, to (when set) the local it yields into. A with whose block
// passes an untried failure on, one that owns a provider with a checked
// Close, a context value's and an inline or local context's stay the
// emitter's.
func (b *irBuilder) withStmt(x *syntax.CallExpr, ret bool, to *yieldTo) []*irStmt {
	w := b.l.info.Withs[x]
	if w == nil || len(x.Args) == 0 || x.Trailing == nil {
		irNo("with form")
	}
	if b.env < 0 {
		irNo("with in a pure function")
	}
	// A with whose block's tail fails passes the failure on: as the
	// function's result (ret: the tail returns it, ir_fail.go's ret), or
	// into the error local of a try or a catch around it (failWith).
	if b.fc.fallibleExpr(x) && !(ret && to == nil) && (to == nil || !to.fails) {
		irNo("with whose block fails")
	}
	return b.withOperand(x, 0, w, ret, to)
}

// failWith is the fallible with x under try or catch (bind, ir_fail.go):
// the emitter's withExpr with an error destination. Its value local (-1:
// none) and its error local are declared first; the block's tail puts
// the value in the one and its untried failure in the other (failYield).
// A try inside the block leaves the function, as the emitter's does: a
// with is no closure.
func (b *irBuilder) failWith(x *syntax.CallExpr) (pre []*irStmt, v, e int) {
	p := b.pos(x, x.Pos())
	e = b.temp("err", "error", p)
	pre = []*irStmt{{K: "var", Pos: p, Local: e}}
	v = -1
	t := b.l.info.Types[x]
	if t != nil && !isNoValue(t) && !b.fc.noValue(x) {
		v = b.temp("v", b.goType(t, x), p)
		pre = append(pre, &irStmt{K: "var", Pos: p, Local: v})
	}
	return append(pre, b.withStmt(x, false, &yieldTo{local: v, t: t, fails: true, err: e})...), v, e
}

// failYield is x, the tail of a fallible with's block under try or catch:
// a fallible call's value and error go into to's locals, any other value
// into its value local.
func (b *irBuilder) failYield(x syntax.Expr, to *yieldTo, p irPos) []*irStmt {
	if _, conv := b.l.info.Implicit[x]; conv {
		irNo("with whose failing tail converts")
	}
	if b.isFailure(x) {
		irNo("with whose block ends in a failure value")
	}
	call := b.fallibleCall(x)
	if call == nil {
		if to.local < 0 {
			return b.discard(x)
		}
		pre, val := b.value(x)
		return append(pre, &irStmt{K: "set", Pos: p, Local: to.local, X: b.assignedTo(x, val, to.t)})
	}
	pre, v, e := b.bind(call)
	if to.local >= 0 {
		if v < 0 {
			irNo("with value of a call without one")
		}
		val := b.assignedTo(x, &irExpr{K: "local", Pos: p, I: v}, to.t)
		pre = append(pre, &irStmt{K: "set", Pos: p, Local: to.local, X: val})
	}
	return append(pre, &irStmt{K: "set", Pos: p, Local: to.err, X: &irExpr{K: "local", Pos: p, I: e}})
}

func (b *irBuilder) withOperand(x *syntax.CallExpr, i int, w *check.With, ret bool, to *yieldTo) []*irStmt {
	arg := x.Args[i]
	if (w.Next == nil) != (i == len(x.Args)-1) {
		irNo("with operands without their With facts")
	}
	switch {
	case w.Value != nil:
		irNo("with of a context owner")
	case w.Installs != nil:
		// A Context value (rows.md, Context values): installed into the
		// copy below, nothing built (the emitter's installWith).
	case len(w.Contexts) == 0:
		irNo("with form")
	case ownsResources(w):
		irNo("with that owns resources")
	case w.Contexts[0].Lit == nil && !b.l.declaredContext(w.Contexts[0]):
		irNo("with of an undeclared context")
	}
	p := b.pos(arg, arg.Pos())
	env := b.l.env()
	// env2 := *env; envP := &env2: the copy the block runs against (the
	// emitter's `env2 := *env` and `(&env2)`); a named context's builder
	// builds its providers into it, an inline or a local context's are
	// built in place (publish).
	cp := b.temp("env", env, p)
	ptr := b.temp("envp", "*"+env, p)
	out := []*irStmt{
		{K: "def", Pos: p, Local: cp, X: &irExpr{K: "deref", Pos: p, X: &irExpr{K: "local", Pos: p, I: b.env}}},
		{K: "def", Pos: p, Local: ptr, X: &irExpr{K: "addr", Pos: p, X: &irExpr{K: "local", Pos: p, I: cp}}},
	}
	switch {
	case w.Installs != nil:
		// v(&env2): the value's providers into the copy, the value read
		// before the copy is taken, as the emitter's installWith does.
		pre, v := b.value(arg)
		out = append(pre, out...)
		// A Context[R] is func(*Env) (struct{}, error) and never fails
		// (contextvalues.go); the IR decoder takes no dropped error, so
		// both results are bound and discarded.
		u := b.temp("unit", "struct{}", p)
		e := b.temp("err", "error", p)
		call := &irExpr{K: "vcall", Pos: p, X: v, Args: []*irExpr{{K: "local", Pos: p, I: ptr}}}
		out = append(out, &irStmt{K: "def2", Pos: p, Local: u, Val: &e, X: call},
			&irStmt{K: "discard", Pos: p, X: &irExpr{K: "local", Pos: p, I: u}},
			&irStmt{K: "discard", Pos: p, X: &irExpr{K: "local", Pos: p, I: e}})
	case w.Contexts[0].Lit != nil: // an inline or a local context
		out = append(out, b.testAmbientOf(w, ptr, p, arg)...)
		b.l.localContext(w.Contexts[0], arg)
		out = append(out, b.publish(w, ptr, b.env, arg)...)
	default:
		out = append(out, b.testAmbientOf(w, ptr, p, arg)...)
		build := b.l.contextBuilder(w, arg)
		out = append(out, &irStmt{K: "expr", Pos: p, X: &irExpr{K: "call", Pos: p, Name: build, Args: []*irExpr{{K: "local", Pos: p, I: ptr}}}})
	}
	saved := b.env
	b.env = ptr
	defer func() { b.env = saved }()
	if w.Next != nil {
		return append(out, b.withOperand(x, i+1, w.Next, ret, to)...)
	}
	// The block's scope releases what it owns at its end (the emitter's
	// scoped; PORT-CALLS-2: a Listener and a Task let in main's with).
	return append(out, b.scoped(x.Trailing, b.tailTo(x.Trailing.List, ret && to == nil, to), b.pos(x.Trailing, x.Trailing.Rbrace))...) // ir_own.go
}

// opsConv is e, the value of x, through the operations conversion conv:
// the emitter's adapter (operations, sealedOperations), &A{v: e, env: env}
// for a value of the program whose type's functions provide the
// operations, &A{v: e} for a sealed std value, as the operation type.
// The emitter declares the adapter; the IR builds its literal. A value
// whose type is already an interface is itself; a Script's is &A{v: e}.
// A type parameter's, a generic adapter's and one with witnesses stay the
// emitter's.
func (b *irBuilder) opsConv(conv check.Conversion, e *irExpr, x syntax.Expr) *irExpr {
	l := b.l
	if to, ok := conv.To.(*check.Named); ok && to.Obj.Pkg.Host() && !goAdapterConv(conv) {
		// A Go value into a Go interface (a go.Ref[strings.Reader] as an
		// io.Reader): Go's own implicit conversion, as the emitter's
		// convert leaves it, spelled for the decoder, which inserts none
		// (IR-GOCALLS-4). A Go interface value into another is Go's
		// assignment the decoder does not spell.
		if _, iface := underEqual(conv.From).(*check.Interface); iface {
			irNo("Go interface value into another Go interface")
		}
		b.hostImported(to) // ir_govar.go
		t := b.goType(conv.To, x)
		b.keepImport("var _ " + b.fc.goType(conv.To)) // main.go imports its package
		return &irExpr{K: "toiface", Pos: e.Pos, T: t, X: e}
	}
	if check.ScriptOf(conv.From) != nil {
		// A Script's adapter holds the Script alone (the emitter's
		// scriptOperations): &A{v: e}, as the operation type.
		b.fc.operations(conv, "_", x)
		key, _, ok := l.adapterName(conv)
		name := l.adapters[key]
		if !ok || name == "" {
			irNo("operations conversion of a script")
		}
		lit := &irExpr{K: "lit", Pos: e.Pos, T: name, Keys: []string{"v"}, Elems: []*irExpr{e}}
		return &irExpr{K: "toiface", Pos: e.Pos, T: b.goType(conv.To, x), X: &irExpr{K: "addr", Pos: e.Pos, X: lit}}
	}
	from, _ := conv.From.(*check.Named)
	sealed := from != nil && l.runtimeNamed(from, x)
	if !sealed && from != nil && from.Underlying() != nil {
		if _, ops := from.Underlying().(*check.Interface); ops {
			return e
		}
	}
	if tp, _ := paramSource(conv.From); tp != nil {
		irNo("operations conversion of a type parameter")
	}
	if len(convParams(conv)) > 0 {
		irNo("generic operations conversion")
	}
	for _, f := range conv.Table {
		if f != nil && len(witnessParams(f.Sig)) > 0 {
			irNo("operations conversion with witnesses")
		}
	}
	// The emitter declares the adapter (its text is the emitter's form
	// of this same value, unused here).
	b.fc.operations(conv, "_", x)
	key, _, ok := l.adapterName(conv)
	name := l.adapters[key]
	if !ok || name == "" {
		irNo("operations conversion without an adapter")
	}
	p := e.Pos
	if goAdapterConv(conv) {
		// goInterface's v1.GoHanded: Go may call the value's methods from
		// a goroutine of its own (rt.Alone).
		b.keepImport("var _ = " + l.rt() + ".GoHanded")
		b.runFirst([]*irStmt{{K: "expr", Pos: p, X: &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "GoHanded"}}})
	}
	lit := &irExpr{K: "lit", Pos: p, T: name, Keys: []string{"v"}, Elems: []*irExpr{e}}
	if !sealed {
		env := &irExpr{K: "zero", Pos: p, T: "*" + l.env()}
		if b.env >= 0 {
			env = &irExpr{K: "local", Pos: p, I: b.env}
		}
		lit.Keys, lit.Elems = append(lit.Keys, "env"), append(lit.Elems, env)
	}
	return &irExpr{K: "toiface", Pos: p, T: b.goType(conv.To, x), X: &irExpr{K: "addr", Pos: p, X: lit}}
}

// publish builds the inline or local context's providers of w into the
// environment the local ptr points at (the emitter's buildProviders and
// publishProvider): each acquisition's provider, in the checker's order,
// against the environment outside the with (outer) for an entry of the
// literal, the one being built for an embedded named context's, then its
// value, converted, into each capability's field.
func (b *irBuilder) publish(w *check.With, ptr, outer int, site syntax.Node) []*irStmt {
	local := map[*check.ContextEntry]bool{}
	var lexical func(*check.Context)
	lexical = func(c *check.Context) {
		if c.Lit == nil {
			return
		}
		for _, e := range c.Entries {
			if e.Embedded != nil {
				lexical(e.Embedded)
			} else {
				local[e] = true
			}
		}
	}
	lexical(w.Contexts[0])
	var out []*irStmt
	for _, a := range w.Acquired {
		e := a.Entry
		if !local[e] {
			irNo("with of a context that embeds a named one")
		}
		p := b.pos(e.Provider, e.Provider.Pos())
		saved := b.env
		b.env = outer
		pre, val := b.value(e.Provider)
		b.env = saved
		out = append(out, pre...)
		// The checker may record the entry's conversion at the provider
		// too (Info.Implicit), which value applied: the value is the
		// capability's already.
		_, converted := b.l.info.Implicit[e.Provider]
		if converted && len(a.Caps) > 1 {
			irNo("context entry of several capabilities with a conversion")
		}
		if len(a.Caps) > 1 {
			t := b.l.info.Types[e.Provider]
			if t == nil {
				irNo("context entry without a type")
			}
			v := b.temp("prov", b.goType(t, e.Provider), p)
			out = append(out, &irStmt{K: "def", Pos: p, Local: v, X: val})
			val = &irExpr{K: "local", Pos: p, I: v}
		}
		for _, i := range a.Caps {
			capT, ok := e.Caps[i].(*check.Named)
			if !ok {
				irNo("context entry key that is not a named capability")
			}
			conv := check.Conversion{}
			if i < len(e.Conversions) {
				conv = e.Conversions[i]
			}
			v := val
			switch {
			case converted:
			case conv.Kind == 0:
				// A value of a type that implements the capability's Go
				// interface goes into the field as Go assigns it.
				if pt := b.l.info.Types[e.Provider]; pt != nil && b.goType(pt, e.Provider) != b.goType(capT, e.Provider) {
					v = &irExpr{K: "toiface", Pos: p, T: b.goType(capT, e.Provider), X: val}
				}
			case conv.Kind == check.ConvOperations:
				b.env = outer
				v = b.opsConv(conv, val, e.Provider)
				b.env = saved
			default:
				irNo("context entry conversion %d", conv.Kind)
			}
			field := &irExpr{K: "field", Pos: p, Name: b.l.envField(capT), X: &irExpr{K: "local", Pos: p, I: ptr}}
			out = append(out, &irStmt{K: "store", Pos: p, X: field, Y: v})
		}
	}
	return out
}

// testAmbient is the emitter's testAmbientOpen (calls.go) on the IR: the
// runner's provider of the test's ambient ta, over a fresh folder of the
// case, goes into the environment ptr, and its end, deferred, removes the
// folder when the test's function returns (G10; rows.md, Test's ambient).
// The end is a method of the harness's provider (tests.go): the IR decoder
// defers a call of the package or a method, not a runtime function.
// testAmbientOf is testAmbient for a with's context that needs
// TestAmbient, nothing for one that does not.
func (b *irBuilder) testAmbientOf(w *check.With, ptr int, p irPos, site syntax.Node) []*irStmt {
	if ta := w.Contexts[0].TestAmbient; ta != nil {
		return b.testAmbient(ptr, ta, p, site)
	}
	return nil
}

func (b *irBuilder) testAmbient(ptr int, ta *check.Named, p irPos, site syntax.Node) []*irStmt {
	at := b.l.helper("TestAmbient")
	amb := b.temp("ambient", at, p)
	if b.loops > 0 {
		// A with in a loop: Go's defer there runs once per iteration at
		// the function's return, which the IR decoder does not take
		// (ergoir deferStmt). The function's entry declares the folders and
		// defers their removal once; each pass opens one more.
		all := b.testAmbientsOf(p)
		openIn := &irExpr{K: "call", Pos: p, Name: b.l.helper("TestAmbientOpen"), Args: []*irExpr{{K: "addr", Pos: p, X: &irExpr{K: "local", Pos: p, I: all}}}}
		return []*irStmt{
			{K: "def", Pos: p, Local: amb, X: openIn},
			{K: "store", Pos: p, X: &irExpr{K: "field", Pos: p, Name: b.l.envField(ta), X: &irExpr{K: "local", Pos: p, I: ptr}}, Y: &irExpr{K: "toiface", Pos: p, T: b.goType(ta, site), X: &irExpr{K: "local", Pos: p, I: amb}}},
		}
	}
	open := &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "TestFolderOpen"}
	return []*irStmt{
		{K: "def", Pos: p, Local: amb, X: &irExpr{K: "lit", Pos: p, T: at, Keys: []string{"dir"}, Elems: []*irExpr{open}}},
		{K: "defer", Pos: p, X: &irExpr{K: "mcall", Pos: p, Name: "end", X: &irExpr{K: "local", Pos: p, I: amb}}},
		{K: "store", Pos: p, X: &irExpr{K: "field", Pos: p, Name: b.l.envField(ta), X: &irExpr{K: "local", Pos: p, I: ptr}}, Y: &irExpr{K: "toiface", Pos: p, T: b.goType(ta, site), X: &irExpr{K: "local", Pos: p, I: amb}}},
	}
}

// withValue is the with x in a value position: a local of its type,
// declared first, and the with yielding into it (ifValue).
func (b *irBuilder) withValue(x *syntax.CallExpr) ([]*irStmt, *irExpr) {
	t, ok := b.l.info.Types[x]
	if !ok || b.fc.noValue(x) {
		irNo("with without a value")
	}
	p := b.pos(x, x.Pos())
	i := b.temp(fmt.Sprintf("with%d", b.next), b.goType(t, x), p)
	pre := append([]*irStmt{{K: "var", Pos: p, Local: i}}, b.withStmt(x, true, &yieldTo{local: i, t: t})...)
	return pre, &irExpr{K: "local", Pos: p, I: i}
}

// testAmbientsOf is the local of the function's TestAmbients, the folders
// its withs in loops open (the harness's TestAmbients): declared at the
// function's entry with the deferred removal of every folder it holds,
// once a body. The emitter defers each folder's removal where it opens it,
// Go running those defers at the return in the reverse order;
// TestAmbientsEnd removes them in that order.
func (b *irBuilder) testAmbientsOf(p irPos) int {
	entry := &b.entry
	if b.fc != b.top {
		entry = &b.litEntry // a function literal's own Go function (enterLit)
	}
	for _, s := range *entry {
		if s.K == "def" && s.Local == b.ambients && b.ambientsSet {
			return b.ambients
		}
	}
	at := b.l.helper("TestAmbients")
	all := b.temp("ambients", at, p)
	end := &irExpr{K: "call", Pos: p, Name: b.l.helper("TestAmbientsEnd"), Args: []*irExpr{{K: "addr", Pos: p, X: &irExpr{K: "local", Pos: p, I: all}}}}
	*entry = append(*entry, &irStmt{K: "def", Pos: p, Local: all, X: &irExpr{K: "zero", Pos: p, T: at}}, &irStmt{K: "defer", Pos: p, X: end})
	b.ambients, b.ambientsSet = all, true
	return all
}

// enterLit starts a function literal's body, a Go function of its own: its
// entry (litEntry) and its TestAmbients start empty, and the returned
// function restores the maker's. litBody puts the literal's entry into its
// body at n, before its statements.
func (b *irBuilder) enterLit() func() {
	entry, amb, set := b.litEntry, b.ambients, b.ambientsSet
	b.litEntry, b.ambients, b.ambientsSet = nil, 0, false
	return func() { b.litEntry, b.ambients, b.ambientsSet = entry, amb, set }
}

func (b *irBuilder) litBody(body []*irStmt, n int) []*irStmt {
	if len(b.litEntry) == 0 {
		return body
	}
	out := append([]*irStmt{}, body[:n]...)
	out = append(out, b.litEntry...)
	return append(out, body[n:]...)
}
