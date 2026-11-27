package check

import (
	"fmt"
	"maps"
	"slices"
	"sort"

	"ergo.local/prototype/internal/sketch/syntax"
)

// Footprints (rows.md, Footprints; stage 1). A frame's footprint is
// what its body exercises when it runs: each capability operation it calls,
// under its own with too, each task it starts, and each call whose callee's
// footprint is unknown. It is not the capability row: a with discharges a
// row entry and leaves the footprint as it was, and an empty row is no
// evidence of an empty footprint (Footprints 2). The lowering reads the fact
// to place interruption points (runtime.md, I1) and never derives it again.
//
// The frames are the package's functions with a body, its function literals
// and the trailing blocks of calls other than with (a with block runs in
// its enclosing frame), its named contexts (the builder a with of the context runs)
// and its package-level lets (the initializer the root task runs). Making a
// function literal runs nothing, so a literal's body counts for the frames
// that call it, never for the frame that defines it. A call joins the
// callee's footprint when the callee is known: a function of the package
// with a body, a literal called where it is written, or a function of an
// imported package whose Info holds its footprint. Every other call is
// opaque: a function value, an operation of an operation-type value (a
// queue's Push, a Task's Wait, a program's own operation type), and a host
// function, whose body is Go. A std extern whose Go body is marked pure is
// the exception: its call runs nothing a footprint counts. A for-in over a Seq calls the Seq, a function
// value, so it is opaque too. Recursive frames join to the least fixpoint,
// one strongly connected component at a time, so the work is linear in the
// bodies and the call edges.
// EntryPoll is local to each recursive or opaque impure frame; joining a
// callee's effects does not join its entry placement. Only a walked body
// publishes a Footprints entry, so lowering can reject a missing fact.

// Footprint is one frame's footprint.
type Footprint struct {
	// Caps are the capabilities the frame exercises, by package path and
	// name: each capability operation its body calls, those an enclosing
	// with of its own discharges included, and the capabilities of every
	// known frame it runs.
	Caps []Type
	// Tasks reports that the frame starts a task (task.Go, a host function
	// whose result holds a Task), or runs a known frame that does.
	Tasks bool
	// Opaque reports that the frame runs code whose footprint is unknown: a
	// call of a function value, of an operation of an operation-type value
	// or of a host function, here or in a known frame it runs.
	Opaque bool
	// EntryPoll is frame-local placement metadata, not a callee effect.
	// An impure frame polls at entry if it is recursive or its footprint
	// is opaque (unknown code may re-enter it). Pure recursion never polls.
	EntryPoll bool
	// Params are the positions of the function's non-escaping function
	// parameters whose arguments it runs: a call of the parameter in its
	// body or in a frame it runs, or the parameter passed on to a known
	// callee that runs it (H2-fp; rows.md, Footprints 3). Opaque counts
	// them, so the frame read alone runs unknown code; a call of the
	// function with known arguments joins each argument's footprint in
	// their place instead.
	Params []int
	// OpaqueRest reports unknown code other than the arguments at Params
	// and the operations at TypeParams: Opaque is OpaqueRest or a nonempty
	// Params or TypeParams, or, for a function literal, a call of a
	// parameter of the function it is written in or of an operation of
	// one of its type parameters.
	OpaqueRest bool
	// TypeParams are the positions of the function's type parameters
	// whose operations it runs, each a rowless operation called on a
	// value of the parameter: in its body, or in a known frame it runs
	// with the parameter as that frame's type argument (C5d). Opaque
	// counts them, so the generic frame read alone runs unknown code; a
	// copy for an instance whose every such operation is a known function
	// with an empty footprint is pure (rows.md, Footprints 3: "a call is
	// pure only when the compiler specialises it to a known function with
	// an empty footprint").
	TypeParams []int
}

// Empty reports a pure frame: no capability, no task start and no opaque
// call. Only an empty footprint is purity (rows.md, Footprints 2 and 3).
func (f Footprint) Empty() bool { return len(f.Caps) == 0 && !f.Tasks && !f.Opaque }

// fpNode is one frame, or one context entry's provider, in the footprint graph.
type fpNode struct {
	key    syntax.Node // the frame's Footprints key; nil for a context entry
	caps   map[*TypeName]Type
	tasks  bool
	opaque bool
	edges  []*fpNode
	walked bool // only bodies actually visited may publish a footprint

	// holes are the non-escaping function parameters this frame calls
	// (H2-fp): its function's own, or, in a literal or block, those of the
	// function it is written in. calls are its calls of known functions
	// with non-escaping parameters, whose arguments fill the callee's
	// holes. params are a function's parameters, by position.
	holes  map[*Var]bool
	calls  []fpCall
	params []*Var
	// tholes are the type parameters whose operations this frame calls
	// (TypeParams): its function's own, or, in a literal or block, those
	// of the function it is written in. tparams are a function's type
	// parameters, by position.
	tholes  map[*TypeParam]bool
	tparams []*TypeParam

	index, low int // Tarjan's numbering; index 0 is unvisited
	onStack    bool
	comp       *fpNode // the component's root, once its component is final
	final      Footprint
	cur        map[*Var]bool // the holes while its component is solved, then final
	tcur       map[*TypeParam]bool
}

// fpCall is a call of a known function (to) whose arguments at its
// non-escaping parameters are known: args holds one per parameter
// position, nil where the argument is unknown or the parameter is not a
// non-escaping function.
type fpCall struct {
	to   *fpNode
	args []*fpArg
	// targs are the call's type arguments at the callee's type
	// parameters, by position, where the callee may run their operations:
	// nil where unknown.
	targs []*fpTArg
}

// fpTArg is a type argument whose operations a call may run: a frame that
// runs the functions that implement them (node), or a type parameter of
// the caller (hole), which then becomes a type hole of the caller.
type fpTArg struct {
	node *fpNode
	hole *TypeParam
}

// fpArg is a known argument: the frame of a literal, a trailing block or
// a named function (node), or a non-escaping parameter of the caller's
// function (hole), which then becomes a hole of the caller.
type fpArg struct {
	node *fpNode
	hole *Var
}

func (n *fpNode) addCap(t *Named) {
	if n.caps == nil {
		n.caps = map[*TypeName]Type{}
	}
	n.caps[t.Obj] = t
}

func (n *fpNode) join(f Footprint) {
	for _, t := range f.Caps {
		if nt, ok := t.(*Named); ok {
			n.addCap(nt)
		}
	}
	n.tasks = n.tasks || f.Tasks
	n.opaque = n.opaque || f.Opaque
}

type footprinter struct {
	pkg   *Package
	info  *Info
	nodes map[any]*fpNode // by frame key, and by *ContextEntry
	list  []*fpNode       // every node, in creation order
	// owners is the checker's one entry-to-declaring-context index
	// (contextOwners), shared with the ownership pass.
	owners *contextOwners
	// trimmed are the nodes of contexts without some of their entries,
	// by context (without).
	trimmed map[*Context][]trimmedNode
	// foreign marks a footprinter that walks one provider expression of an
	// imported context with its own package's facts (foreignEntry): it
	// makes no edge, since no node of that package is walked here.
	foreign bool
	// holeVars are the non-escaping function parameters of the package's
	// functions: a call of one is a hole of its frame, not opaque (H2-fp).
	holeVars map[*Var]bool
}

// footprints records Info.Footprints once every body is final (finishInfo).
func (c *checker) footprints() {
	info := c.pkg.Info
	fp := &footprinter{pkg: c.pkg, info: info, nodes: map[any]*fpNode{},
		owners: &c.contextOwners}
	type body struct {
		n    *fpNode
		root syntax.Node
	}
	var bodies []body
	fp.holeVars = map[*Var]bool{}
	for _, f := range c.funcs {
		if f.Decl != nil && f.Decl.Extern == nil && f.Decl.Body != nil {
			n := fp.node(f.Decl)
			n.params = declParams(info, f.Decl)
			if f.Sig != nil {
				n.tparams = f.Sig.TParams
			}
			for _, v := range n.params {
				if v != nil && fpParam(v.Type) {
					fp.holeVars[v] = true
				}
			}
			bodies = append(bodies, body{n, f.Decl.Body})
		}
	}
	// A test body is a frame keyed by its declaration, as a function's is.
	for _, t := range c.tests.all {
		bodies = append(bodies, body{fp.node(t.Decl), t.Decl.Body})
	}
	// So is a law body; its footprint is OwnerLaw's, which no build reads.
	for _, l := range c.pkg.Laws {
		if l.Decl == nil || l.Decl.Body == nil {
			continue // a machine's reachability law or derived fact law has no body
		}
		bodies = append(bodies, body{fp.node(l.Decl), l.Decl.Body})
		for _, adm := range l.Admit {
			if adm != nil {
				// A where over earlier parameters, a law of its own
				// (lawwhere.go).
				bodies = append(bodies, body{fp.node(adm.Decl), adm.Decl.Body})
			}
		}
	}
	for key := range info.Literals {
		switch k := key.(type) {
		case *syntax.FuncLit:
			bodies = append(bodies, body{fp.node(k), k.Body})
		case *syntax.BlockStmt:
			bodies = append(bodies, body{fp.node(k), k})
		}
	}
	for _, fi := range c.files {
		for _, d := range fi.syntax.Decls {
			if vd, ok := d.(*syntax.VarDecl); ok {
				for _, spec := range vd.Specs {
					n := fp.node(spec)
					for _, v := range spec.Values {
						bodies = append(bodies, body{n, v})
					}
				}
			}
		}
	}
	for _, b := range bodies {
		fp.walk(b.n, b.root)
	}
	// A named context's node joins the providers its builder runs: the entry
	// that binds each capability once replace and embedding are resolved,
	// each entry once (Context.EachProvider; lower's contextBuilder).
	names := make([]string, 0, len(c.pkg.Contexts))
	for name := range c.pkg.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w := c.pkg.Contexts[name]
		if w.Decl == nil {
			continue
		}
		fp.context(w)
	}
	fp.solve()
	for _, n := range fp.list {
		if n.key != nil && n.walked {
			info.Footprints[n.key] = n.final
		}
	}
}

// node is the graph node of a frame key or a context entry, made on first use.
func (fp *footprinter) node(key any) *fpNode {
	if n := fp.nodes[key]; n != nil {
		return n
	}
	n := &fpNode{}
	if k, ok := key.(syntax.Node); ok {
		n.key = k
	}
	fp.nodes[key] = n
	fp.list = append(fp.list, n)
	return n
}

// context is the node of a with of w: what its builder runs, each provider
// entry that binds a capability of w once replace and embedding are
// resolved (Context.EachProvider). The node is built from w's own entries
// and one edge per embedded context, as the context summary shares its
// embedded sets (rows.md, Context 5; contextsum.go), so a chain of n
// contexts costs O(n) edges, not the O(n²) of an edge per binding of each
// context (C38). A context whose bindings are unknown is opaque.
func (fp *footprinter) context(w *Context) *fpNode {
	n := fp.node(w.Decl)
	if n.walked {
		return n
	}
	n.walked = true
	if w.unknown || w.binds == nil {
		n.opaque = true
		return n
	}
	fp.provides(n, w, nil)
	return n
}

// provides adds to n an edge for each entry w's builder runs, except the
// entries of hidden: w's own provider entries, and for each embedded
// context its node, or, when an entry it runs is hidden here (a replace of
// w, or of a context that embeds w, overrides it), a node of the embedded
// context without those entries (fp.without).
func (fp *footprinter) provides(n *fpNode, w *Context, hidden []*ContextEntry) {
	hidden = append(hidden[:len(hidden):len(hidden)], fp.overridden(w)...)
	for _, e := range w.Entries {
		switch {
		case e == nil:
		case e.Embedded != nil:
			inner := e.Embedded
			switch {
			case inner.unknown || inner.binds == nil:
				n.opaque = true
			case inner.Decl == nil:
				// A context literal embeds only a named context of its
				// package (embeddedContext) or a local one, which the with
				// that builds it walks (build).
				n.opaque = true
			case inner.pkg != fp.pkg:
				// An imported named context (196b U4): what its own
				// package recorded, less the entries hidden here.
				fp.imported(n, inner, runsIn(inner, hidden))
			default:
				n.edges = append(n.edges, fp.without(inner, runsIn(inner, hidden)))
			}
		case e.Provider != nil && !slices.Contains(hidden, e):
			n.edges = append(n.edges, fp.entry(e))
		}
	}
}

// imported adds to n what the builder of w, a named context of another
// package, runs except the entries of hidden, each of which w runs (batch-9
// C4). With none hidden it joins the footprint w's package recorded for
// w's builder, which is the node fp.context makes for a context of this
// package. With some hidden it joins each entry w runs that is not hidden,
// in the same way that provides joins them: an embedded context by this
// rule again, and a provider entry by its provider expression, walked with
// its own package's facts (foreignEntry). A fact that is missing makes n
// opaque, which only adds polls.
func (fp *footprinter) imported(n *fpNode, w *Context, hidden []*ContextEntry) {
	p := w.pkg
	if p == nil || p.Info == nil {
		n.opaque = true
		return
	}
	if len(hidden) == 0 {
		if g, ok := p.Info.Footprints[w.Decl]; ok {
			n.join(g)
		} else {
			n.opaque = true
		}
		return
	}
	hidden = append(hidden[:len(hidden):len(hidden)], fp.overridden(w)...)
	for _, e := range w.Entries {
		switch {
		case e == nil:
		case e.Embedded != nil:
			inner := e.Embedded
			switch {
			case inner.unknown || inner.binds == nil || inner.Decl == nil:
				n.opaque = true
			case inner.pkg == fp.pkg:
				n.edges = append(n.edges, fp.without(inner, runsIn(inner, hidden)))
			default:
				fp.imported(n, inner, runsIn(inner, hidden))
			}
		case e.Provider != nil && !slices.Contains(hidden, e):
			fp.foreignEntry(n, e, p)
		}
	}
}

// foreignEntry adds to n what the provider expression of e, an entry of a
// context of package p, runs, read with p's facts: p's Info keys its
// nodes. Its package recorded no node for one entry, so the expression is
// walked here by a footprinter of p that makes no edge: a call of a
// function, of p or not, and of a literal joins the footprint its package
// recorded, and a with inside the expression is opaque.
func (fp *footprinter) foreignEntry(n *fpNode, e *ContextEntry, p *Package) {
	ffp := &footprinter{pkg: p, info: p.Info, nodes: map[any]*fpNode{}, owners: fp.owners, foreign: true}
	m := &fpNode{}
	ffp.walk(m, e.Provider)
	for _, t := range m.caps {
		n.addCap(t.(*Named))
	}
	n.tasks = n.tasks || m.tasks
	n.opaque = n.opaque || m.opaque || len(m.edges) > 0
}

// overridden are the entries w's replaces override that w's builder does
// not run: an entry runs while it still binds one of its capabilities, or
// while the replace that overrides it is built over it (usesCap).
func (fp *footprinter) overridden(w *Context) []*ContextEntry {
	var out []*ContextEntry
	for _, o := range w.Overrides {
		if o.Entry != nil && len(runsIn(w, []*ContextEntry{o.Entry})) == 0 && !usesCap(o.By, o.Cap) && !slices.Contains(out, o.Entry) {
			out = append(out, o.Entry)
		}
	}
	return out
}

// runsIn is the subset of entries that w's builder runs: each entry that
// binds one of its capabilities in w (Context.Provider).
func runsIn(w *Context, entries []*ContextEntry) []*ContextEntry {
	var out []*ContextEntry
	for _, e := range entries {
		for _, cap := range e.Caps {
			if w.Provider(cap) == e {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// without is the node of what w's builder runs except the entries of
// hidden, each of which w runs: w's own node when hidden is empty, else a
// node made once per w and hidden set.
func (fp *footprinter) without(w *Context, hidden []*ContextEntry) *fpNode {
	if len(hidden) == 0 {
		return fp.context(w)
	}
	for _, m := range fp.trimmed[w] {
		if sameEntries(m.hidden, hidden) {
			return m.n
		}
	}
	n := &fpNode{walked: true}
	fp.list = append(fp.list, n)
	if fp.trimmed == nil {
		fp.trimmed = map[*Context][]trimmedNode{}
	}
	fp.trimmed[w] = append(fp.trimmed[w], trimmedNode{hidden: hidden, n: n})
	fp.provides(n, w, hidden)
	return n
}

// trimmedNode is a node of a context without some of its entries (without).
type trimmedNode struct {
	hidden []*ContextEntry
	n      *fpNode
}

// sameEntries reports whether a and b hold the same entries, each once.
func sameEntries(a, b []*ContextEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for _, e := range a {
		if !slices.Contains(b, e) {
			return false
		}
	}
	return true
}

// entry is the node of one provider entry of this package: what its
// provider expression runs.
func (fp *footprinter) entry(e *ContextEntry) *fpNode {
	if en := fp.nodes[e]; en != nil {
		return en
	}
	en := fp.node(e)
	if e.Provider != nil {
		fp.walk(en, e.Provider)
	}
	return en
}

// with adds what the lowering runs for a with in n's frame: the
// construction of its providers and, when its block ends, the release of
// each acquired provider that has a Close (Scope.EndWith runs each
// With.Acquired[i].Close in this frame, whatever the context's spelling).
func (fp *footprinter) with(n *fpNode, w *With) {
	if cb := w.Value; cb != nil {
		// A with of a context value runs its operand here (walked as an
		// argument) and the protocol's two functions on it, which the
		// lowering calls to open the binding (runtime.md, G1). Opening and
		// restoring the binding waits for nothing; a read of a binding is a
		// host call, opaque like every one.
		fp.runs(n, cb.Key, false)
		fp.runs(n, cb.Text, false)
		return
	}
	if w.Installs != nil {
		// A with of a Context value calls the value, which writes its
		// providers into the environment copy (contextvalues.go).
		n.opaque = true
		return
	}
	if len(w.Contexts) == 0 {
		return
	}
	fp.build(n, w)
	for _, a := range w.Acquired {
		if a.Close == nil {
			continue
		}
		if a.Close.Func == nil {
			// An operation of the provider's type: unknown code.
			n.opaque = true
			continue
		}
		fp.runs(n, a.Close.Func, false)
	}
}

// build adds what the lowering runs to build a with's providers, read from
// the facts the lowering reads. `with W` calls W's builder frame, whose
// node joins every provider W binds (fp.context), a superset of the with's
// With.Acquired entries. An inline context builds its With.Acquired entries
// in this frame (buildProviders): its own entries are walked here
// (inspectFrame), and every other acquired entry, an embedded named
// context's at any depth, adds its entry node, so `with context { W }` cannot
// omit a provider that `with W` counts. An imported entry joins its
// context's recorded footprint. A context whose bindings are unknown, or an
// entry with no known context, is opaque.
func (fp *footprinter) build(n *fpNode, w *With) {
	root := w.Contexts[0]
	switch {
	case root.unknown || root.binds == nil:
		n.opaque = true
		return
	case root.Lit != nil:
	case root.pkg == fp.pkg && root.Decl != nil:
		n.edges = append(n.edges, fp.context(root))
		return
	default:
		if p := root.pkg; p != nil && p.Info != nil && root.Decl != nil {
			if g, ok := p.Info.Footprints[root.Decl]; ok {
				n.join(g)
				return
			}
		}
		n.opaque = true
		return
	}
	fp.owners.add(root)
	if root.Local {
		// A local context's literal is at its let, not in this with: each of
		// its own providers runs here, at every with that builds it.
		for _, e := range root.Entries {
			if e != nil && e.Provider != nil {
				n.edges = append(n.edges, fp.entry(e))
			}
		}
	}
	for _, a := range w.Acquired {
		ow := fp.owners.of[a.Entry]
		switch {
		case ow == nil:
			n.opaque = true
		case ow == root:
			// Walked in this frame, or above for a local context.
		case ow.pkg == fp.pkg:
			n.edges = append(n.edges, fp.entry(a.Entry))
		case ow.Decl != nil && providerInfo(ow) != nil:
			if g, ok := ow.pkg.Info.Footprints[ow.Decl]; ok {
				n.join(g)
			} else {
				n.opaque = true
			}
		default:
			n.opaque = true
		}
	}
}

// walk adds what root runs in n's frame: its calls, and the bodies of its
// with blocks. A function literal and the trailing block of a call other
// than with are frames of their own: making one runs nothing.
func (fp *footprinter) walk(n *fpNode, root syntax.Node) {
	n.walked = true
	inspectFrame(fp.info, root, func(x syntax.Node, _ []*syntax.CallExpr) bool {
		switch x := x.(type) {
		case *syntax.DeclStmt:
			// The let of a local context runs nothing: each with that
			// builds it runs its providers (build).
			for _, spec := range x.Decl.Specs {
				if localContextLit(spec) != nil {
					return false
				}
			}
		case *syntax.RangeStmt:
			// A for-in over a Seq calls the Seq, a function value, which
			// calls the body back: unknown code runs here.
			if l := fp.info.Loops[x]; l == nil || l.Domain == LoopSeq {
				n.opaque = true
			}
		case *syntax.CallExpr:
			c := fp.info.Calls[x]
			fp.call(n, x, c)
		case syntax.Expr:
			// A conversion to a Context value builds its providers here
			// and reads the environment, which a pure frame has not
			// (contextvalues.go): opaque, as a context read is.
			if w := fp.info.ContextValues[x]; w != nil {
				n.opaque = true
				if !fp.foreign {
					fp.build(n, w)
				}
			}
		}
		return true
	})
}

// call adds one call's own effect to n.
func (fp *footprinter) call(n *fpNode, x *syntax.CallExpr, c *Call) {
	if c == nil {
		n.opaque = true
		return
	}
	switch c.Kind {
	case CallGoError:
		if c.Name == "go.New" {
			// go.New makes a Go value with identity, which no pure frame
			// may create; with no row (GBX1b) it is opaque as a
			// memory-only call is.
			n.opaque = true
		}
	case CallConversion:
		if WrappingProviderOf(c.Type) != nil {
			n.opaque = true
			if inst, ok := c.Type.(*Named); ok {
				if st, ok := inst.Underlying().(*Struct); ok && len(st.Fields) > 0 {
					if pc := st.Fields[0].ProviderCalls(); pc != nil && pc.New != nil {
						fp.runs(n, pc.New, false)
					}
				}
			}
		}
	case CallLen, CallPrelude, CallEmbed, CallPattern, CallHash, CallTestSeed, CallTestShown, CallTestSource, CallTestReport, CallTestFile:
		// These calls add no footprint of their own. CallPrelude is
		// retained compatibility metadata, never produced by the checker.
	case CallProviderOp:
		if sel, ok := unparen(x.Fun).(*syntax.SelectorExpr); ok {
			if t, ok := fp.info.Types[sel.X].(*Named); ok {
				n.addCap(t)
				return
			}
		}
		n.opaque = true
	case CallFunc:
		if !fp.foreign && fp.knownCall(n, x, c) {
			return
		}
		fp.runs(n, c.Func, c.StartsTask)
	case CallFuncValue:
		if id, ok := unparen(x.Fun).(*syntax.Ident); ok && !fp.foreign {
			if v, ok := fp.info.Uses[id].(*Var); ok && fp.holeVars[v] {
				// A call of a non-escaping parameter runs the argument of
				// the call that runs this frame (H2-fp).
				if n.holes == nil {
					n.holes = map[*Var]bool{}
				}
				n.holes[v] = true
				return
			}
		}
		if lit, ok := unparen(x.Fun).(*syntax.FuncLit); ok {
			// A literal called where it is written runs its body here.
			if fp.foreign {
				if g, ok := fp.info.Footprints[lit]; ok {
					n.join(g)
				} else {
					n.opaque = true
				}
				return
			}
			n.edges = append(n.edges, fp.node(lit))
			return
		}
		n.opaque = true
	case CallOp:
		// A rowless operation of a value of a type parameter runs the
		// function its type argument implements it with: a type hole,
		// which a copy for the instance fills (TypeParams). Any other
		// operation is of an operation-type value: unknown code.
		if tp, ok := fp.info.Types[c.Recv].(*TypeParam); ok && !fp.foreign && c.Op != nil && c.Op.Sig != nil && rowless(c.Op.Sig) {
			if n.tholes == nil {
				n.tholes = map[*TypeParam]bool{}
			}
			n.tholes[tp] = true
			return
		}
		n.opaque = true
	case CallLawOp, CallEncode, CallDecode:
		// A law's operation has no body until laws and proofs picks an implementation;
		// encode and decode call the operations of a Writer or Reader value.
		n.opaque = true
	case CallWith:
		// The block's calls are walked in this frame; the with also runs
		// the providers it acquires.
		w := fp.info.Withs[x]
		if w == nil || fp.foreign {
			n.opaque = true
			return
		}
		// Each operand builds its own context (rows.md, With 7).
		for ; w != nil; w = w.Next {
			fp.with(n, w)
		}
	default:
		panic(fmt.Sprintf("check: unknown call kind %d in footprint", c.Kind))
	}
}

// runs adds a run of the function f to n: an edge to its node when it is
// a function of the package, the footprint its package recorded when it
// is imported, and opaque when its body is unknown. A host function's
// body is Go; taskResult reports that its result holds a Task. A std
// extern whose Go body is pure (pureStd) adds nothing but that Task.
func (fp *footprinter) runs(n *fpNode, f *Func, taskResult bool) {
	switch {
	case f == nil || f.Decl == nil:
		n.opaque = true
	case pureStd(f):
		n.tasks = n.tasks || taskResult
	case MakesHost(f):
		// NewHost makes an empty cell, which an actor's entry binds: known
		// code that acts on nothing outside, so it adds nothing and a
		// durable step may make hosts (runtime.md, Machines and actors 17;
		// wf10 DH1). Its Go body reads its task, so it is not pureStd: the
		// lowering's pure-call walk keeps the environment of each frame
		// that calls it (lower/pure.go).
	case f.Decl.Extern != nil || f.Decl.Body == nil:
		n.opaque = true
		n.tasks = n.tasks || taskResult
	case f.Pkg == fp.pkg && !fp.foreign:
		n.edges = append(n.edges, fp.node(f.Decl))
	default:
		if f.Pkg != nil && f.Pkg.Info != nil {
			if g, ok := f.Pkg.Info.Footprints[f.Decl]; ok {
				n.join(g)
				return
			}
		}
		n.opaque = true
	}
}

// knownCall adds a call of a function with a body and non-escaping
// function parameters, of this package or of an imported one that
// recorded its footprint, as a call whose known arguments fill the
// callee's holes (H2-fp; rows.md, Footprints 3). It reports false for
// every other call, which runs adds as before.
func (fp *footprinter) knownCall(n *fpNode, x *syntax.CallExpr, c *Call) bool {
	f := c.Func
	if f == nil || f.Decl == nil || f.Decl.Extern != nil || f.Decl.Body == nil || f.Sig == nil || pureStd(f) || MakesHost(f) {
		return false
	}
	var to *fpNode
	switch {
	case f.Pkg == fp.pkg:
		to = fp.node(f.Decl)
	case f.Pkg != nil && f.Pkg.Info != nil:
		g, ok := f.Pkg.Info.Footprints[f.Decl]
		if !ok || len(g.Params) == 0 && len(g.TypeParams) == 0 {
			return false
		}
		to = fp.importedFunc(f, g)
	default:
		return false
	}
	ops := make([]syntax.Node, 0, len(x.Args)+2)
	if c.Recv != nil {
		ops = append(ops, c.Recv)
	}
	for _, a := range x.Args {
		ops = append(ops, a)
	}
	if x.Trailing != nil {
		ops = append(ops, x.Trailing)
	}
	args := make([]*fpArg, len(f.Sig.Params))
	known := false
	for i, p := range f.Sig.Params {
		if i < len(ops) && fpParam(p.Type) {
			args[i] = fp.arg(ops[i])
			known = true
		}
	}
	targs := fp.typeArgs(x, f)
	if !known && targs == nil {
		return false
	}
	n.calls = append(n.calls, fpCall{to: to, args: args, targs: targs})
	return true
}

// typeArgs are the type arguments of the call x of the generic f whose
// operations f may run, by f's type-parameter position (fpCall.targs), or
// nil when f has no type parameter whose operations a witness carries.
// An argument whose every operation is a known function runs those
// functions; one that is a type parameter of the caller whose operations
// the witness takes from the caller's own is that type hole; any other
// (an operation-type value's operations) is unknown.
func (fp *footprinter) typeArgs(x *syntax.CallExpr, f *Func) []*fpTArg {
	inst := fp.info.Instances[x]
	if inst == nil || inst.Func != f || len(inst.Witnesses) == 0 {
		return nil
	}
	out := make([]*fpTArg, len(f.Sig.TParams))
	some := false
	for _, w := range inst.Witnesses {
		i := slices.Index(f.Sig.TParams, w.Param)
		if i < 0 || len(w.Ops) == 0 {
			continue
		}
		known, viaCaller := true, true
		for _, op := range w.Ops {
			known = known && op.Func != nil
			viaCaller = viaCaller && op.Func == nil
		}
		tp, _ := w.Arg.(*TypeParam)
		switch {
		case known:
			m := &fpNode{walked: true}
			fp.list = append(fp.list, m)
			for _, op := range w.Ops {
				if op.Inst != nil && len(op.Inst.Witnesses) > 0 {
					m.opaque = true // a generic implementation's own operations
				}
				fp.runs(m, op.Func, false)
			}
			out[i] = &fpTArg{node: m}
		case viaCaller && tp != nil:
			out[i] = &fpTArg{hole: tp}
		default:
			continue
		}
		some = true
	}
	if !some {
		return nil
	}
	return out
}

// rowless reports an operation that declares no failure and needs no
// capability: a call of it adds nothing but the code that implements it.
func rowless(sig *Signature) bool {
	return (sig.Errors == nil || sig.Errors.Empty()) && (sig.Uses == nil || sig.Uses.Empty())
}

// fpParam reports a parameter type whose argument a call can fill: a
// non-escaping function. An escaping parameter may run after the call
// returns or on another task, so its argument stays unknown code.
func fpParam(t Type) bool { return nonEscaping(t) }

// importedFunc is the node of an imported function f whose package
// recorded the footprint g: g less its parameters' arguments, with a hole
// for each parameter at g.Params. It is made once per function.
func (fp *footprinter) importedFunc(f *Func, g Footprint) *fpNode {
	if m := fp.nodes[f]; m != nil {
		return m
	}
	m := fp.node(f)
	m.params = declParams(f.Pkg.Info, f.Decl)
	for _, t := range g.Caps {
		if nt, ok := t.(*Named); ok {
			m.addCap(nt)
		}
	}
	m.tasks, m.opaque = g.Tasks, g.OpaqueRest
	m.holes = map[*Var]bool{}
	for _, i := range g.Params {
		if i < len(m.params) && m.params[i] != nil {
			m.holes[m.params[i]] = true
		} else {
			m.opaque = true
		}
	}
	if f.Sig != nil {
		m.tparams = f.Sig.TParams
	}
	m.tholes = map[*TypeParam]bool{}
	for _, i := range g.TypeParams {
		if i < len(m.tparams) {
			m.tholes[m.tparams[i]] = true
		} else {
			m.opaque = true
		}
	}
	return m
}

// arg is the known argument x, or nil: a function literal or trailing
// block runs its own frame, a named function runs its body (as a call of
// it with no known argument), and a non-escaping parameter of the
// caller's function is a hole of the caller.
func (fp *footprinter) arg(x syntax.Node) *fpArg {
	if b, ok := x.(*syntax.BlockStmt); ok {
		return &fpArg{node: fp.node(b)}
	}
	e, ok := x.(syntax.Expr)
	if !ok {
		return nil
	}
	e = unparen(e)
	if sel, ok := e.(*syntax.SelectorExpr); ok {
		// A function of an imported package (qualified records no use of
		// its name).
		if id, ok := unparen(sel.X).(*syntax.Ident); ok {
			if pn, ok := fp.info.Uses[id].(*PkgName); ok && pn.Pkg != nil {
				if f, ok := pn.Pkg.member(sel.Sel.Name); ok {
					if f, ok := f.(*Func); ok {
						return fp.funcArg(f)
					}
				}
			}
		}
		return nil
	}
	switch a := e.(type) {
	case *syntax.FuncLit:
		return &fpArg{node: fp.node(a)}
	case *syntax.Ident:
		switch o := fp.info.Uses[a].(type) {
		case *Var:
			if fp.holeVars[o] {
				return &fpArg{hole: o}
			}
		case *Func:
			return fp.funcArg(o)
		}
	}
	return nil
}

// funcArg is the argument f, a named function: a frame that runs it.
func (fp *footprinter) funcArg(f *Func) *fpArg {
	m := &fpNode{walked: true}
	fp.list = append(fp.list, m)
	fp.runs(m, f, false)
	return &fpArg{node: m}
}

// declParams are the variables of d's parameters, by position (nil for
// one with no name).
func declParams(info *Info, d *syntax.FuncDecl) []*Var {
	var out []*Var
	if d == nil || d.Type == nil || d.Type.Params == nil {
		return nil
	}
	for _, field := range d.Type.Params.List {
		if len(field.Names) == 0 {
			out = append(out, nil)
			continue
		}
		for _, id := range field.Names {
			v, _ := info.Defs[id].(*Var)
			out = append(out, v)
		}
	}
	return out
}

// pureStdAlso is a test seam, nil outside tests (export_test.go,
// SetPureStdForTest): it counts more std externs as pure, so the footprint
// property reaches the path of runs that a pure std body whose result holds
// a Task takes (tasks without opaque), before std has such a body
// (fu-pure-task). It only widens pureStd over std externs.
var pureStdAlso func(*Func) bool

// pureStd reports an extern whose bound runtime/v1 Go body carries the
// reviewed purity fact (Body.Pure; docs/spec/stdlib.md, Pure bodies), a
// Go builtin, or a Go function of the reviewed pure tier (pureGo). The
// fact is the body's, for an extern of any package (NP4b); any other Go
// body is outside the reviewed set and is never pure.
func pureStd(f *Func) bool {
	if pureGo(f) {
		return true
	}
	if GoBuiltin(f) != "" {
		// A Go builtin calls no Ergo code and no capability (builtin.go).
		return !(pureCollections == "off" && preludeCollection(f))
	}
	if f == nil || f.Decl == nil || f.Decl.Extern == nil || f.Pkg == nil {
		return false
	}
	if pureStdAlso != nil && pureStdAlso(f) {
		return true
	}
	if pureCollections == "off" && preludeCollection(f) {
		return false
	}
	return BodyOf(f).Pure
}

// pureGo reports a Go function or method of import go in the reviewed pure
// tier (its binding charges no go.Foreign) that takes no function, so Go
// calls back no Ergo code: its call is transparent in footprints (owner
// q35, reversing stdlib.md Pure bodies 3 for the reviewed list), and its
// caller needs no environment or entry poll for it, as hand Go has none.
func pureGo(f *Func) bool {
	if f == nil || !f.Pkg.Host() || f.Sig == nil || !f.Sig.Uses.Empty() || GoEffect(f) {
		// A memory-only call (GBX6) charges nothing and is still not
		// pure: it reads or writes memory its arguments reach.
		return false
	}
	for _, p := range f.Sig.Params {
		if _, ok := under(p.Type).(*Signature); ok {
			return false
		}
	}
	return true
}

// PureStd reports a std extern whose runtime/v1 Go body is marked pure: the
// one fact the footprint and the lowering's pure functions both read
// (lower, pureStdBody).
func PureStd(f *Func) bool { return pureStd(f) }

// pureCollections, when "off", counts the prelude's Append, Get, Delete and Put
// as opaque calls again, as before lw-pure-prelude: the reference lowering,
// in which a function that calls them takes the environment and polls its
// task. A whole build selects it with
// -ldflags=-X=ergo.local/prototype/internal/sketch/check.pureCollections=off,
// and a test with SetPureCollectionsForTest.
var pureCollections string

// preludeCollection reports a primitive slice or Map operation whose Go
// binding appends a slice element or reads, writes, or deletes a Map entry,
// excluding bootstrap std helpers whose rewrite laws require pure builtins.
func preludeCollection(f *Func) bool {
	if f == nil || f.Pkg != nil && isBootstrapStd(f.Pkg.Path) {
		return false
	}
	b := BodyOf(f)
	return b.AppendsSlice || b.ReadsMap || b.WritesMap || b.DeletesMap
}

// SetPureCollectionsForTest sets whether the prelude's Append, Get and
// Delete are pure (pureCollections) until restore runs, for the property
// that compares lw-pure-prelude's lowering with the reference. It is
// process-wide: a caller runs it outside t.Parallel. The compiler never
// calls it.
func SetPureCollectionsForTest(pure bool) (restore func()) {
	saved := pureCollections
	pureCollections = ""
	if !pure {
		pureCollections = "off"
	}
	return func() { pureCollections = saved }
}

// solve joins every node's footprint with those of the nodes it reaches, by
// Tarjan's strongly connected components: a component is final once every
// component it reaches is, and all its members share one footprint.
func (fp *footprinter) solve() {
	next := 0
	var stack []*fpNode
	var strong func(v *fpNode)
	strong = func(v *fpNode) {
		next++
		v.index, v.low = next, next
		stack = append(stack, v)
		v.onStack = true
		// A context's node and a with's frame read their edges here: one
		// step each (withStep; TestWithSiteWorkLinear counts them).
		withStep(len(v.edges))
		visit := func(w *fpNode) {
			switch {
			case w.index == 0:
				strong(w)
				v.low = min(v.low, w.low)
			case w.onStack:
				v.low = min(v.low, w.index)
			}
		}
		for _, w := range v.edges {
			visit(w)
		}
		// A known call's callee and its argument frames are solved first,
		// or with v when they reach back to it (a literal that calls the
		// function that passes it on makes the pair recursive).
		for _, c := range v.calls {
			visit(c.to)
			for _, a := range c.args {
				if a != nil && a.node != nil {
					visit(a.node)
				}
			}
			for _, a := range c.targs {
				if a != nil && a.node != nil {
					visit(a.node)
				}
			}
		}
		if v.low != v.index {
			return
		}
		var comp []*fpNode
		for {
			w := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			w.onStack = false
			w.comp = v
			comp = append(comp, w)
			if w == v {
				break
			}
		}
		acc := &fpNode{}
		for _, w := range comp {
			for _, t := range w.caps {
				acc.addCap(t.(*Named))
			}
			acc.tasks = acc.tasks || w.tasks
			acc.opaque = acc.opaque || w.opaque
			w.cur = maps.Clone(w.holes)
			if w.cur == nil {
				w.cur = map[*Var]bool{}
			}
			w.tcur = maps.Clone(w.tholes)
			if w.tcur == nil {
				w.tcur = map[*TypeParam]bool{}
			}
		}
		// The members' holes grow to a fixpoint: a call within the
		// component passes a hole on to its caller.
		for changed := true; changed; {
			changed = false
			for _, w := range comp {
				for _, s := range w.edges {
					changed = fillHoles(v, acc, w, s, nil, nil) || changed
				}
				for _, c := range w.calls {
					changed = fillHoles(v, acc, w, c.to, c.args, c.targs) || changed
				}
			}
		}
		f := Footprint{Tasks: acc.tasks, OpaqueRest: acc.opaque}
		for _, t := range acc.caps {
			f.Caps = append(f.Caps, t)
		}
		sort.Slice(f.Caps, func(i, j int) bool {
			a, b := f.Caps[i].(*Named).Obj, f.Caps[j].(*Named).Obj
			if pa, pb := pkgPath(a.Pkg), pkgPath(b.Pkg); pa != pb {
				return pa < pb
			}
			return a.Name < b.Name
		})
		recursive := len(comp) > 1
		for _, s := range v.edges {
			recursive = recursive || s == v
		}
		for _, c := range v.calls {
			recursive = recursive || c.to == v
		}
		for _, w := range comp {
			wf := f
			wf.Opaque = f.OpaqueRest || len(w.cur) > 0 || len(w.tcur) > 0
			wf.Params = nil
			for i, p := range w.params {
				if p != nil && w.cur[p] {
					wf.Params = append(wf.Params, i)
				}
			}
			wf.TypeParams = nil
			for i, tp := range w.tparams {
				if w.tcur[tp] {
					wf.TypeParams = append(wf.TypeParams, i)
				}
			}
			if _, fn := w.key.(*syntax.FuncDecl); fn {
				for tp := range w.tcur {
					if !slices.Contains(w.tparams, tp) {
						// A type parameter that is no type parameter of
						// the function's own (a generic record's, read
						// through a method): no copy fills it.
						wf.OpaqueRest = true
					}
				}
			}
			wf.EntryPoll = !wf.Empty() && (recursive || wf.Opaque)
			w.final = wf
		}
	}
	for _, n := range fp.list {
		if n.index == 0 {
			strong(n)
		}
	}
}

// fillHoles adds to the component of root (its footprint acc, and w, a
// member) a run of t, which w calls with the known arguments args (nil
// for a run with none, such as a literal called in place). A t outside
// the component adds its final footprint less its holes. Each hole of t
// that is one of its parameters runs the argument there: a frame's
// footprint and holes, a hole of w, or unknown code when the argument is
// unknown. Every other hole of t (a literal's call of a parameter of the
// function it is written in) becomes a hole of w. It reports whether w
// gained a hole.
func fillHoles(root, acc, w, t *fpNode, args []*fpArg, targs []*fpTArg) bool {
	changed := false
	add := func(h *Var) {
		if !w.cur[h] {
			w.cur[h] = true
			changed = true
		}
	}
	addT := func(h *TypeParam) {
		if !w.tcur[h] {
			w.tcur[h] = true
			changed = true
		}
	}
	// Each type hole of t that is one of its type parameters runs the
	// operations of the type argument there (fpTArg), as a parameter's
	// hole runs its argument; any other (a literal's call of an operation
	// of a type parameter of the function it is written in) becomes a
	// type hole of w.
	for h := range t.tcur {
		i := slices.Index(t.tparams, h)
		if i < 0 {
			addT(h)
			continue
		}
		var a *fpTArg
		if i < len(targs) {
			a = targs[i]
		}
		switch {
		case a == nil:
			acc.opaque = true
		case a.hole != nil:
			addT(a.hole)
		default:
			changed = fillHoles(root, acc, w, a.node, nil, nil) || changed
		}
	}
	if t.comp != root {
		for _, c := range t.final.Caps {
			if nt, ok := c.(*Named); ok {
				acc.addCap(nt)
			}
		}
		acc.tasks = acc.tasks || t.final.Tasks
		acc.opaque = acc.opaque || t.final.OpaqueRest
	}
	for h := range t.cur {
		i := slices.Index(t.params, h)
		if i < 0 {
			add(h)
			continue
		}
		var a *fpArg
		if i < len(args) {
			a = args[i]
		}
		switch {
		case a == nil:
			acc.opaque = true
		case a.hole != nil:
			add(a.hole)
		default:
			changed = fillHoles(root, acc, w, a.node, nil, nil) || changed
		}
	}
	return changed
}

func pkgPath(p *Package) string {
	if p == nil {
		return ""
	}
	return p.Path
}
