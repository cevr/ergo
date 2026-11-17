package lower

import (
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Known callbacks (OPT1, F3). A function value has one Go shape, the
// uniform func(*Env, …) (R, error) (typeCtx.funcType), and its call is
// opaque: the checker cannot see what it runs, so the frame that calls it
// has an opaque footprint and polls at entry (runtime.md, I1 2, Frame
// entry). Go cannot inline such a frame into its caller: the poll and the
// error test of the indirect call cost more than its budget.
//
// When a call names, for every callback parameter of its callee, a known
// pure function literal, or a callback parameter of a known variant that
// forwards it, the call goes to the callee's known variant: the same body
// lowered once more, where
//   - each callback parameter has the plain Go type func(…) R: no
//     environment and no error, since its row is empty;
//   - a call of one is a direct Go call of it, with no error test;
//   - a call that forwards one to another function goes to that
//     function's known variant;
//   - the entry poll is dropped. It exists because unknown code may
//     re-enter the frame (I1 2); a pure literal calls only pure code,
//     which cannot call the frame, so nothing re-enters it. Every other
//     point stays: a loop of the variant still polls at its back-edge,
//     since its footprint is the checker's, which counts the callback as
//     opaque. So a variant never polls less often in a loop than the
//     frame it stands for, and an infinite loop of it stays stoppable.
//
// The plain literal runs on the caller's task: it captures the caller's
// environment, as a host callback does (envClosure, capturedEnv), and it
// is called only while the call runs (no variant keeps a callback: its
// parameter is only called or forwarded).
//
// A literal is known pure when its checked signature has empty rows and
// no Task result, its footprint is empty (no capability, task start or
// opaque call: it calls no function value), and it opens no frame scope.
// A function has a known variant (knownVariant) when it has an Ergo body,
// takes the environment (a pure function calls no function value), has no
// capability, task start, with, Seq loop or context value in its body, no
// witness and no Task result (an owned parameter, V5, makes the variant
// its owned body, which every direct call reaches as an owned call, as
// drop.go's variant is), and every call in
// its body is a built-in, a pure std body, a function with an empty
// footprint, a call of one of its callback parameters, or a call of a
// function with a known variant that passes its callback parameters on.
// A callback parameter is used nowhere else. A cycle of variants is
// refused: recursion polls at entry for its own reason.
//
// Every other call keeps today's ABI and polls: a function value read from
// a binding, a field or a parameter that is not forwarded, a literal with
// a capability call or a failure, and a package function named as a
// value.
//
// The reference lowering is callbackLowering "opaque", set by a test or by
// a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.callbackLowering=opaque:
// every call takes the uniform ABI. TestKnownCallbacksAgree runs its
// programs under both and against a model.
//
// Prior art: GHC specializes a function on a known function argument
// (SpecConstr, and the inliner's worker/wrapper split); MLton
// defunctionalizes the whole program, so every call of a known lambda is
// direct; OCaml's flambda inlines and specializes a closure argument when
// it knows the closure; Rust monomorphizes a generic `impl Fn` parameter
// per closure type, so a callback inlines. Gleam, Elixir and ReScript pass
// a closure through the host's indirect call (BEAM's fun call, a
// JavaScript function) with no specialization; ReScript relies on the
// JavaScript engine's inline caches.
var callbackLowering string

// knownStats counts what the known-callback and result-alias rules did in
// one lowering, for the in-process evidence (TestKnownCallbacksAgree,
// TestResultAliasAgrees): never read by the lowering itself.
type knownStats struct {
	// Sites is the calls that go to a known variant.
	Sites int
	// Variants is the known variants emitted, each without its entry poll.
	Variants int
	// ClosedEntries is the closed frames emitted without their entry poll.
	ClosedEntries int
	// ArgsShared is the by-value arguments read from a root that the
	// result-alias rule passes uncopied (values.go, resultDeps).
	ArgsShared int
	// Moves is the reads of a place the next write overwrites whole, taken
	// with no copy (values.go V7, moves.go).
	Moves int
	// Unkept is the arguments read from a root that a call keeps nothing
	// of by the callee's keeps summary, passed with no copy (keeps.go).
	Unkept int
	// ResultCopies is the call results copied instead of their argument.
	ResultCopies int
	// RepeatFills is the slices.Repeat calls of a constant length made in
	// the caller (repeat.go).
	RepeatFills int
	// BorrowCopies is the generic results through a borrow copied at the
	// caller (alias.go, borrowResult).
	BorrowCopies int
	// FlatOptions is the Option values the lowering puts into the flat
	// Option by their tag (flatunion.go, flatValue).
	FlatOptions int
	// OptionBails is the times a lowering of the program bailed on the
	// flat Option, so that it lowered the program again with Option an
	// interface (lowerAgain).
	OptionBails int
	// FlatUnions is the values of the program's own unions the lowering
	// puts into their flat union by their tag (flatunion.go, flatValue).
	FlatUnions int
	// UnionBails is the times a lowering of the program bailed on a flat
	// union of the program's own, so that it lowered the program again
	// with that union an interface (lowerAgain).
	UnionBails int
	// UsedFlat is the unions past the register bound that are flat
	// because no call carries a value of them (carry.go, R3b).
	UsedFlat int
	// NicheOptions is the Option values of a go.Ref the lowering spells as
	// the Go pointer itself (flatunion.go, the pointer niche).
	NicheOptions int
	// Inlined is the calls written at their site (inline.go), and
	// Substituted the literals written where an inlined body calls them.
	Inlined     int
	Substituted int
	// ColdCalls is the inlined bodies whose growth guard calls the
	// function out of line (coldhead.go).
	ColdCalls int
	// Specialized is the copies for known records made (record.go).
	Specialized int
	// Providers is the copies for known providers made (provider.go).
	Providers int
	// Witnessed is the copies for known witnesses made (witspec.go).
	Witnessed int
	// Tabulated is the functions called through a table (tabulate.go).
	Tabulated int
	// Folded is the matches whose inlined subject's returns jump to the
	// arms (knownmatch.go).
	Folded int
	// FoldedGeneral is the folded matches that also switch on the tag of
	// a value a return wrote (knownmatch.go).
	FoldedGeneral int
	// Scalars is the locals in the scalar form (scalar.go), Joins those
	// whose inlined call writes them, and Aliases the parameters of an
	// inlined call bound to one.
	Scalars, Joins, Aliases int
	// Aliased is the lets and catches that name a fresh temporary, and
	// Renamed the inlined bodies whose tail temporary is the result
	// (forms.go).
	Aliased int
	Renamed int
	// Consts is the package lets written as Go consts (forms.go).
	Consts int
	// MapStores is the in-place Map writes whose store back is dropped
	// (forms.go).
	MapStores int
	// SoleFailures is the catches of a closed one-variant row written as
	// the error's nil test (forms.go).
	SoleFailures int
	// Dropped is the calls whose discarded result goes to the variant
	// with no result (forms.go).
	Dropped int
	// FailsAround is the catches and tries whose handler the success path
	// jumps around, and FailsJoined the failure labels placed at the
	// join (inline.go, failJump; placeFail). Of FailsAround, AliasesAround
	// are catches whose value is named and TriesAround tries.
	FailsAround, FailsJoined, AliasesAround, TriesAround int
	// Loops is the loops written as a fill, a move or a collect
	// (loops.go).
	Loops int
	// Taken is the sites that took each shortcut, by its name in the
	// registry (shortcuts.go).
	Taken map[string]int
	// SlotSites is the calls that went to a slot variant, by the callee's
	// name, and SlotKept the calls of a callee with one that kept the box
	// (slot.go).
	SlotSites map[string]int
	SlotKept  int
	// Copies is the form of each Append and owned-form site
	// (handover.go, the copy report).
	Copies []CopySite
	// Layouts is the layout report: a row per record emitted (layout.go).
	Layouts []LayoutRow
	// TupleLets is the lets of a tuple pattern whose if or match arms
	// write the names straight, with no tuple value (tuplelet.go).
	TupleLets int
	// TupleInlines is the inlined calls of such an arm whose returns write
	// the names (inline.go, inlineRet.tuple).
	TupleInlines int
}

// statsHook is a test seam, nil outside tests: it receives the counts of
// each lowering when it ends.
var statsHook func(knownStats)

// knownState is a function's known-variant decision.
type knownState int8

const (
	knownDeciding knownState = iota + 1
	knownYes
	knownNo
)

// callbackParams are the indices of g's parameters of a function type
// (not a named one, such as Seq), counting a method's receiver first.
func callbackParams(g *check.Func) []int {
	var out []int
	for i, p := range g.Sig.Params {
		if _, ok := p.Type.(*check.Signature); ok {
			out = append(out, i)
		}
	}
	return out
}

// plainSig reports a callback signature the plain Go type can carry: empty
// rows, no type parameter and at most one result (a Task result needs no
// hidden destination since #197 L8 B3t).
func plainSig(s *check.Signature) bool {
	return s != nil && len(rowElems(s.Errors)) == 0 && len(rowElems(s.Uses)) == 0 && len(s.TParams) == 0 && len(s.Results) <= 1
}

// paramVars are g's parameter objects in order, nil for an unnamed one.
func paramVars(g *check.Func) []*check.Var {
	var out []*check.Var
	if g.Decl == nil || g.Decl.Type == nil || g.Decl.Type.Params == nil {
		return nil
	}
	for _, field := range g.Decl.Type.Params.List {
		if len(field.Names) == 0 {
			out = append(out, nil)
			continue
		}
		for _, id := range field.Names {
			v, _ := g.Pkg.Info.Defs[id].(*check.Var)
			out = append(out, v)
		}
	}
	return out
}

// knownVariant reports whether g has a known variant (above).
func (l *lowerer) knownVariant(g *check.Func) bool {
	if callbackLowering == "opaque" || g == nil {
		return false
	}
	if l.known == nil {
		l.known = map[*check.Func]knownState{}
	}
	switch l.known[g] {
	case knownDeciding, knownNo:
		return false
	case knownYes:
		return true
	}
	l.known[g] = knownDeciding
	ok := l.knownBody(g, false)
	l.known[g] = knownNo
	if ok {
		l.known[g] = knownYes
	}
	return ok
}

// knownClosed reports whether every function value g's frame calls, at
// any depth, is a known pure literal: its footprint is opaque only
// through known sites. Then g's own entry poll guards nothing (no unknown
// code runs to re-enter it) and is dropped as a variant's is; its other
// points stay. A cycle is refused, so g is not recursive.
func (l *lowerer) knownClosed(g *check.Func) bool {
	if callbackLowering == "opaque" || g == nil {
		return false
	}
	if l.closed == nil {
		l.closed = map[*check.Func]knownState{}
	}
	switch l.closed[g] {
	case knownDeciding, knownNo:
		return false
	case knownYes:
		return true
	}
	l.closed[g] = knownDeciding
	ok := l.knownBody(g, true)
	l.closed[g] = knownNo
	if ok {
		l.closed[g] = knownYes
	}
	return ok
}

// knownBody decides knownVariant (closed false) or knownClosed (closed
// true) for an undecided g: the rules of the comment above. A closed
// frame may make literals (each a frame of its own, judged where a known
// site passes it); a variant makes none, so no literal holds a callback.
func (l *lowerer) knownBody(g *check.Func, closed bool) bool {
	d := g.Decl
	if d == nil || d.Body == nil || d.Extern != nil || g.Pkg == nil || g.Pkg.Info == nil || g.Name == "main" || isClose(g) {
		return false
	}
	info := g.Pkg.Info
	s := g.Sig
	if len(witnessParams(s)) > 0 || len(rowElems(s.Uses)) > 0 || l.hasGoRow(s) {
		return false
	}
	fp, ok := info.Footprints[d]
	if !ok || fp.Empty() || len(fp.Caps) > 0 || fp.Tasks {
		return false
	}
	// A variant of a function with owned parameters (V5) is its owned
	// body: a known site goes to it only where the value analysis passes
	// the owned arguments unshared (knownSite, vals.ownCall), as the call
	// of the owned body does (GB-CALLBACK-2: a sort through Go writes its
	// parameter, GBX2-OWN).
	if l.isPure(g) || closed && len(l.ownedParams(g)) > 0 {
		return false
	}
	vars := paramVars(g)
	if len(vars) != len(s.Params) {
		return false
	}
	plain := map[*check.Var]bool{}
	if !closed {
		for _, i := range callbackParams(g) {
			// A non-escaping parameter lives no longer than the call
			// (types.md, Function values 2): the checker's own guarantee
			// that the plain literal is only called while the call runs.
			if cb := s.Params[i].Type.(*check.Signature); !plainSig(cb) || !cb.NonEscaping {
				return false
			}
			if vars[i] != nil {
				plain[vars[i]] = true
			}
		}
		if len(plain) == 0 {
			return false
		}
	}
	allowed := map[*syntax.Ident]bool{}
	ok = true
	syntax.Inspect(d.Body, func(n syntax.Node) bool {
		if !ok {
			return false
		}
		switch n := n.(type) {
		case *syntax.FuncLit:
			if closed {
				return false // a frame of its own: making it runs nothing
			}
			ok = false
		case *syntax.RangeStmt:
			if lp := info.Loops[n]; lp == nil || lp.Domain == check.LoopSeq {
				ok = false
			}
		case *syntax.Ident:
			if v, isVar := info.Uses[n].(*check.Var); isVar && plain[v] && !allowed[n] {
				ok = false
			}
		case *syntax.CallExpr:
			ok = l.knownBodyCall(info, n, plain, allowed, closed)
		}
		if x, isExpr := n.(syntax.Expr); isExpr && ok && info.ContextValues[x] != nil {
			ok = false
		}
		return ok
	})
	return ok
}

// knownBodyCall reports whether the call x in the body of a known variant
// or a closed frame is one it may make (knownBody), and marks the callback
// parameters it uses in allowed.
func (l *lowerer) knownBodyCall(info *check.Info, x *syntax.CallExpr, plain map[*check.Var]bool, allowed map[*syntax.Ident]bool, closed bool) bool {
	c := info.Calls[x]
	if c == nil || x.Trailing != nil {
		return false
	}
	switch c.Kind {
	case check.CallConversion, check.CallLen, check.CallGoError, check.CallEmbed:
		return true
	case check.CallFuncValue:
		id, ok := unparen(x.Fun).(*syntax.Ident)
		if !ok {
			return false
		}
		v, ok := info.Uses[id].(*check.Var)
		if !ok || !plain[v] {
			return false
		}
		allowed[id] = true
		return true
	case check.CallFunc:
	default:
		return false
	}
	f := c.Func
	if f == nil || c.StartsTask {
		return false
	}
	if check.IsUnreachable(c) || pureStdBody(f) {
		return true
	}
	if f.Pkg != nil && f.Pkg.Host() {
		return knownHostCall(info, x, c, plain, allowed)
	}
	if f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || f.Pkg == nil || f.Pkg.Info == nil {
		return false
	}
	if fp, ok := f.Pkg.Info.Footprints[f.Decl]; ok && fp.Empty() {
		return true
	}
	var lit func(*syntax.FuncLit) bool
	if closed {
		// A closed frame is impure, so it binds an environment.
		lit = func(n *syntax.FuncLit) bool { return l.pureLit(info, n, true) }
	}
	list := callOperands(x, c)
	ids, ok := knownOperands(info, f, list, func(v *check.Var) bool { return plain[v] }, lit)
	if ok && l.knownVariant(f) {
		for _, id := range ids {
			allowed[id] = true
		}
		return true
	}
	return l.knownClosed(f)
}

// knownHostCall reports whether the call x of c, a Go function of import
// go, is one a known variant or a closed frame may make (GB-CALLBACK),
// and marks the callback parameters it passes in allowed. Its footprint
// holds no capability (knownBody: a go.Foreign call is refused there), so
// Go runs only its own code and the callbacks it is given. Each callback
// operand must be a callback parameter of the variant: its value is
// already Go's plain func(…) R, so Go calls it directly, with no adapter
// (gocallback.go, plainHostOperand). The binding's callback must be
// non-escaping (Go keeps it no longer than the call), not fallible (no Go
// error to carry an Ergo failure through), and of a plain Go shape: each
// parameter and result a type parameter or a basic type, which Ergo and
// Go spell alike, so no value needs converting on the way.
//
// Prior art: Rust passes a closure to a generic `impl Fn` parameter with
// no wrapper, monomorphized; GHC's worker/wrapper unboxes a known
// function argument. Gleam and Elixir pass a fun to an Erlang function as
// it is (BEAM funs have one calling convention); ReScript passes a
// function to a JavaScript one uncurried (@uncurry), its one adapter
// removed when the arity is known.
func knownHostCall(info *check.Info, x *syntax.CallExpr, c *check.Call, plain map[*check.Var]bool, allowed map[*syntax.Ident]bool) bool {
	f := c.Func
	if c.Recv != nil || f.Sig.Fallible || check.GoVariadic(f) || check.GoContext(f) || len(x.Args) != len(f.Sig.Params) {
		return false
	}
	var ids []*syntax.Ident
	for i, p := range f.Sig.Params {
		cb, ok := p.Type.(*check.Signature)
		if !ok {
			continue
		}
		if cb.Fallible || !cb.NonEscaping || !plainGoShape(cb) {
			return false
		}
		id, ok := unparen(x.Args[i]).(*syntax.Ident)
		if !ok {
			return false
		}
		if v, ok := info.Uses[id].(*check.Var); !ok || !plain[v] {
			return false
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		allowed[id] = true
	}
	return true
}

// plainGoShape reports a Go callback type whose parameters and result are
// each a type parameter or a basic type with one spelling in Ergo and Go
// (hostBasic), with at most one result.
func plainGoShape(cb *check.Signature) bool {
	if len(cb.Results) > 1 {
		return false
	}
	for _, t := range cb.Params {
		if !plainGoType(t.Type) {
			return false
		}
	}
	for _, t := range cb.Results {
		if !plainGoType(t) {
			return false
		}
	}
	return true
}

func plainGoType(t check.Type) bool {
	if _, ok := t.(*check.TypeParam); ok {
		return true
	}
	return hostBasic(t)
}

// callOperands are the operands of the call x, a dot call's receiver
// first, or nil when the call has a trailing block.
func callOperands(x *syntax.CallExpr, c *check.Call) []syntax.Expr {
	if x.Trailing != nil {
		return nil
	}
	if c.Recv != nil {
		return append([]syntax.Expr{c.Recv}, x.Args...)
	}
	return x.Args
}

// knownOperands reports whether each callback operand of a call of f in
// list is known: a callback parameter of the variant being lowered
// (plain) or a known pure literal (lit, nil inside a variant's body). It
// returns the parameter identifiers it passes on.
func knownOperands(info *check.Info, f *check.Func, list []syntax.Expr, plain func(*check.Var) bool, lit func(*syntax.FuncLit) bool) ([]*syntax.Ident, bool) {
	cbs := callbackParams(f)
	if len(cbs) == 0 || len(list) != len(f.Sig.Params) {
		return nil, false
	}
	var ids []*syntax.Ident
	for _, i := range cbs {
		switch a := unparen(list[i]).(type) {
		case *syntax.Ident:
			v, ok := info.Uses[a].(*check.Var)
			if !ok || !plain(v) {
				return nil, false
			}
			ids = append(ids, a)
		case *syntax.FuncLit:
			if lit == nil || !lit(a) {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return ids, true
}

// pureLit reports whether lit is a known pure literal (above) where it is
// written, in a frame that binds an environment when env is set. Without
// one, its body may call only functions that take none.
func (l *lowerer) pureLit(info *check.Info, lit *syntax.FuncLit, env bool) bool {
	if !plainSig(info.Literals[lit]) {
		return false
	}
	fp, ok := info.Footprints[lit]
	if !ok || !fp.Empty() || fp.EntryPoll || lit.Body == nil || l.bodyNeedsFrame(lit.Body.List) {
		return false
	}
	if env {
		return true
	}
	ok = true
	syntax.Inspect(lit.Body, func(n syntax.Node) bool {
		if !ok {
			return false
		}
		switch n := n.(type) {
		case *syntax.FuncLit:
			ok = n == lit
		case *syntax.CallExpr:
			c := info.Calls[n]
			switch {
			case c == nil || n.Trailing != nil:
				ok = false
			case c.Kind == check.CallLen || c.Kind == check.CallConversion:
			case c.Kind == check.CallFunc && c.Func != nil && !c.StartsTask && (pureStdBody(c.Func) || l.isPure(c.Func)):
			default:
				ok = false
			}
		}
		return ok
	})
	return ok
}

// knownSite reports whether the call x of c.Func goes to its known variant
// from the code fc writes, and marks its literal operands to be lowered
// plain (plainLit).
func (fc *funcCtx) knownSite(x *syntax.CallExpr, c *check.Call) bool {
	if callbackLowering == "opaque" || c.Kind != check.CallFunc || c.Func == nil || c.StartsTask {
		return false
	}
	// The variant of a function with owned parameters is its owned body
	// (knownBody): only a call that passes them unshared reaches it.
	if len(fc.l.ownedParams(c.Func)) > 0 && (fc.l.vals == nil || !fc.l.vals.ownCall[x]) {
		return false
	}
	info := fc.l.info
	list := callOperands(x, c)
	var lits []*syntax.FuncLit
	_, ok := knownOperands(info, c.Func, list, func(v *check.Var) bool { return fc.plain[v] }, func(lit *syntax.FuncLit) bool {
		if !fc.l.pureLit(info, lit, fc.env != "") {
			return false
		}
		lits = append(lits, lit)
		return true
	})
	if !ok || !fc.l.knownVariant(c.Func) {
		return false
	}
	if fc.plainLits == nil {
		fc.plainLits = map[*syntax.FuncLit]bool{}
	}
	for _, lit := range lits {
		fc.plainLits[lit] = true
	}
	fc.l.stats.Sites++
	return true
}

// knownKey is the package-scope key of a function's known variant.
func knownKey(g *check.Func) pkgKey { return pkgKey{"known", g} }

// reserveKnown gives, in the naming pass, the name of the known variant of
// each package-scope function of pkgs that has one; a method's variant is a
// method name (knownName).
func (l *lowerer) reserveKnown(pkgs []*check.Package) {
	for _, p := range pkgs {
		for _, f := range l.canon.funcs(p) {
			if l.knownVariant(f) {
				if td, _ := l.methodReceiver(f); td == nil {
					l.pkgName(knownKey(f), f.Name+"Known")
				}
			}
		}
	}
}

// knownName is the Go name of g's known variant, queued for emission once.
// A Go method's variant is a method of the same receiver, under a name no
// field or other method of the receiver has.
func (l *lowerer) knownName(g *check.Func, gd *funcDecl) string {
	if gd.known != "" {
		return gd.known
	}
	if gd.method != nil {
		taken := map[string]bool{}
		for _, n := range gd.method.fieldName {
			taken[n] = true
		}
		for _, f := range l.methodsOf(gd.method.tn) {
			taken[l.funcDecl(f).name] = true
		}
		name := gd.name + "Known"
		for taken[name] {
			name += "_"
		}
		gd.known = name
	} else {
		gd.known = l.pkgName(knownKey(g), g.Name+"Known")
	}
	l.stats.Variants++
	l.pending = append(l.pending, func() { l.emitBody(gd, true, nil, false) })
	return gd.known
}

// plainFuncType is the plain Go type of a known callback: func(params)
// result, with no environment and no error.
func (tc *typeCtx) plainFuncType(s *check.Signature) string {
	params := make([]string, len(s.Params))
	for i, p := range s.Params {
		params[i] = tc.goType(p.Type)
	}
	out := "func(" + strings.Join(params, ", ") + ")"
	if len(s.Results) == 1 {
		out += " " + tc.goType(s.Results[0])
	}
	return out
}

// plainLit lowers the known pure literal lit (knownSite) to a plain Go
// closure on the caller's environment: its parameters, its result, and
// its body as its own frame, with no point (its footprint is empty).
func (fc *funcCtx) plainLit(lit *syntax.FuncLit) string {
	sig := fc.l.info.Literals[lit]
	return fc.snapshot(lit, func() string {
		inner := fc.innerFuncCtx()
		return fc.envClosure(plainEnv, "", lit, func(env string) (parts []string, results, body string) {
			inner.env = env
			var result check.Type
			if len(sig.Results) == 1 {
				result = sig.Results[0]
			}
			inner.frame = newFrame(result, false, false)
			var params []*check.Var
			if lit.Type != nil && lit.Type.Params != nil {
				for _, field := range lit.Type.Params.List {
					for _, id := range field.Names {
						v, _ := fc.l.info.Defs[id].(*check.Var)
						params = append(params, v)
					}
				}
			}
			if len(params) != len(sig.Params) {
				ice(lit, "a literal declares %d parameters and its signature has %d", len(params), len(sig.Params))
			}
			for i, p := range sig.Params {
				name := fc.scope.alloc("_p")
				if params[i] != nil {
					name = inner.declare(params[i])
				}
				parts = append(parts, name+" "+fc.goType(p.Type))
			}
			if result != nil {
				results = " " + fc.goType(result)
			}
			inner.depth = fc.depth + 1
			inner.body(lit.Body.List)
			return parts, results, inner.out.String()
		})
	})
}
