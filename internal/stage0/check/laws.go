package check

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Title is the law's report and selection name in from's test build. Imported
// laws use their declaring package's name, matching every generated runner.
func (law *Law) Title(from *Package) string {
	title := law.Name
	switch {
	case law.Owner != nil:
		title = law.Owner.Name + "." + law.Name
	case law.Machine != nil:
		title = law.Machine.Name + "." + law.Name
	}
	if law.Pkg != nil && law.Pkg != from && law.Pkg.Path != stdlib.PreludePath {
		// A prelude name is written bare in every package, so its law
		// is named bare (Hashing.EqualKeysHashEqual; CONSTRAINTS C5).
		title = law.Pkg.Name + "." + title
	}
	return title
}

// Laws (196l; spec D-E4; law-top; law-run-1). A law is checked here
// and run by ergo test (rules 7 to 9). Its placement sets what it is
// quantified over: a top-level
// law over its parameters; a member of an operation type over its
// parameters and every provider of its type. Both placements take one
// checker path (checkLaw); they differ only in the operation scope of rule
// 3. Each rule is an invariant over its whole domain:
//
//  1. A law declares no value: it is never entered in a value scope, so a
//     use of its name resolves as any undeclared name does (S104), and its
//     type has no member of that name (S104). A top-level law's name is in
//     the namespace of the package's tests (tests.go, claimTestName): a
//     second top-level law of one name, or one named like an earlier test,
//     is S108 at the second. A member law's name is in its type's own
//     namespace: a second law of one name in one type is S108 at the
//     second, and so is a law named like an operation of its type. A type
//     with laws and no operations is S108 once, at its name, with the fix
//     "write it as a top-level law"; its laws are still checked, with no
//     operation scope, so their bodies report their own errors (D3).
//  2. A law's body is a failure target: an escaping failure refutes the
//     law, so its failure row is inferred and unbounded (Law.Fails). Its
//     service row, after its own with blocks, is empty for a top-level law
//     and holds only its own operation type for a member law of a
//     non-generic type (Law.capability): a run binds that capability to
//     the provider under test, so a helper that needs it runs. Any other
//     charging call that no with of the law discharges is S102.
//  3. Its scope is its parameters, then, for a member law, the operations
//     of its type, then the package. An operation therefore wins over a
//     package function of its name, and no binder of a member law may take
//     an operation's name (D-D2: the operation scope encloses the law's
//     body, so shadowed refuses it). A top-level law has no operation
//     scope, so rules 4 and 6 have nothing to apply to.
//  4. An operation is call-only in a law: a call of it is checked against
//     the operation's signature and recorded as CallLawOp, whose failures
//     join the law's row and which charges nothing; any other use is S108.
//  5. The body ends in a bool: a tail whose type's underlying type is not
//     bool is S108 once, at the tail; a body that can end with no value is
//     S108 at the end of that path. A fallible tail must be tried (S105), as
//     every value position's. An invalid tail adds nothing (D3).
//  6. A member law's parameters are typed in its type's bracket parameters,
//     and a law of a generic type is generic in them, as a generic function
//     body is in its own (funcCtx.typeParams). A top-level law has no type
//     parameters (the parser refuses them). A parameter written as a function type
//     without `escaping` is non-escaping, as a function's is (writtenParamType).
//     They need not be generatable: a law whose parameter has no generator
//     is checked and not run (rule 8).
//  7. Running (planLaws): a law quantifies over generated values of its
//     parameters and over each operation type it names (Law.Slots): its
//     owner, for a member law, and each parameter whose type is a
//     non-generic operation type. A run binds
//     each slot to a provider, a named type that implements it, and draws
//     a value of each other parameter per case. A law of a generic
//     operation type runs at each provider's instance, which the
//     provider's operations fix (lawProvider, lawInstance; L4). The test
//     build of a
//     package P runs a binding when P sees the law and every bound
//     provider (each is declared in P or in a package P imports, at any
//     depth, the prelude and std included) and no other package that P
//     sees sees them all (Package.LawRuns): the least package that sees
//     the binding runs it, once in the module. So the laws of an operation
//     type run in the package of each of its providers, wherever the type
//     is declared (the domain package declares the type, a memory package
//     provides it), and a law over two packages' providers runs in a
//     package that imports both (G-exup-1, G-exup-3). A law with no slots
//     runs in its own package. Each value is generated with the
//     construction authority of the package that owns it: a parameter
//     with the law's package's, a provider with its own package's.
//  8. A law that cannot run says why (Law.Unrun): a parameter with no
//     generator or of a generic operation type, for example;
//     its own package reports it.
//     A provider is built for each case as its package builds it: by its
//     package's constructor New<P> when it declares one (LawProvider.Ctor;
//     fs4), else generated; one with neither says why (LawProvider.Unrun).
//     The constructor is the one a generator builds any value of P with
//     (tests.go rule 3, TypeName.Constructor), so a provider and a value
//     are built by one rule.
//     The test build reports each skip, and counts the skips in its
//     summary, never as passed. A law with no binding in its own package
//     is no skip: its own test build names it as run where its providers
//     are, so it is never silent.
//  9. A false tail or an escaping failure refutes the law for that
//     provider and case.
//
// Its facts are owned by OwnerLaw (owners.go): the run build never reads
// them, and the test build reads them to run the law.
//
// Prior art (doc.go; types.md, Laws 12): Elixir StreamData's `check all`
// and QuickCheck state properties as code, run by a test runner. MoonBit,
// Gleam and ReScript have no law construct, and Haskell's class laws are
// documentation only. Idris's interface laws (proofs carried by the
// implementation) are the "proved" tier. Ergo checks a law as code and
// keeps it out of the binary, as Zig keeps its `test` blocks out of
// non-test builds.

// collectTopLaw records a top-level law (rule 1), owned by OwnerLaw, with no
// owning type (Law.Owner nil). Its body is checked by checkLaws, once every
// type is resolved.
func (c *checker) collectTopLaw(d *syntax.LawDecl, fi *fileInfo) {
	c.ownBody(d, OwnerLaw)
	law := &Law{Name: d.Name.Name, Decl: d, Pkg: c.pkg, Sometimes: d.IsSometimes(), file: fi}
	c.def(d.Name, law)
	// A second law of a name is checked as well, so which one is reported
	// does not decide which body's diagnostics appear.
	c.pkg.Laws = append(c.pkg.Laws, law)
	c.claimTestName(d.Name, "law")
}

// collectLaws records the laws of tn's operation type spec in source order
// (rule 1), each owned by OwnerLaw. Their bodies are checked by checkLaws,
// once every type is resolved. A spec with laws and no operations is S108
// at the type's name, once; its laws are recorded as any type's are.
func (c *checker) collectLaws(spec *syntax.InterfaceType, tn *TypeName, fi *fileInfo) {
	ops := map[string]bool{}
	for _, m := range spec.Methods {
		for _, id := range m.Names {
			ops[id.Name] = true
		}
	}
	if len(spec.Methods) == 0 && len(spec.Includes) == 0 && len(spec.Laws) > 0 {
		c.errorf(tn.Decl.Name, CodeType, "%s has laws and no operations; write it as a top-level law: law %s(…) { … }", tn.Name, spec.Laws[0].Name.Name)
	}
	names := map[string]bool{}
	for _, d := range spec.Laws {
		law := &Law{Name: d.Name.Name, Decl: d, Owner: tn, Pkg: c.pkg, Sometimes: d.IsSometimes(), file: fi}
		c.def(d.Name, law)
		// A second law of a name is checked as well, so which one is
		// reported does not decide which body's diagnostics appear.
		c.pkg.Laws = append(c.pkg.Laws, law)
		switch {
		case names[law.Name]:
			// The duplicate form the declaration-order oracle reads,
			// keyed by its owner (export_classh_test.go, duplicateKey):
			// a top-level law's duplicate has the same message.
			c.errorf(d.Name, CodeType, "law %s is declared twice", law.Name)
			continue
		case ops[law.Name]:
			c.errorf(d.Name, CodeType, "law %s is named like an operation of %s", law.Name, tn.Name)
		}
		names[law.Name] = true
		tn.Laws = append(tn.Laws, law)
	}
}

// collectMachineLaws records the laws of the machine tn in source order
// (Machine laws, MU6), each owned by OwnerLaw. A machine law's name is in
// its machine's namespace, as a member law's is in its type's.
func (c *checker) collectMachineLaws(spec *syntax.MachineType, tn *TypeName, fi *fileInfo) {
	names := map[string]bool{}
	for _, d := range spec.Laws {
		law := &Law{Name: d.Name.Name, Decl: d, Machine: tn, Pkg: c.pkg, Sometimes: d.IsSometimes(), file: fi}
		c.def(d.Name, law)
		c.pkg.Laws = append(c.pkg.Laws, law)
		if names[law.Name] {
			c.errorf(d.Name, CodeType, "law %s is declared twice", law.Name)
			continue
		}
		names[law.Name] = true
	}
}

// checkReachLaw checks a machine's reachability law (MU6): each target
// names a variant of the machine's state.
func (c *checker) checkReachLaw(law *Law) {
	n, _ := law.Machine.Type.(*Named)
	var u *Union
	var state Type
	if n != nil {
		if m, ok := n.Underlying().(*MachineType); ok {
			state, u = m.State, asUnion(m.State)
		}
	}
	if law.Decl.Reach.Pred != nil {
		c.checkLawPred(law, state)
		return
	}
	for _, id := range law.Decl.Reach.Targets {
		tn, ok := c.pkg.Scope.names[id.Name].(*TypeName)
		if !ok {
			c.errorf(id, CodeUnknown, "unknown type %s", id.Name)
			continue
		}
		c.pkg.Info.Uses[id] = tn
		if u == nil {
			continue // the machine's state was refused where it is written
		}
		found := false
		for _, v := range u.Variants {
			if vn, ok := v.(*Named); ok && vn.Obj == tn {
				law.Targets = append(law.Targets, vn)
				found = true
			}
		}
		if !found {
			c.errorf(id, CodeType, "%s is not a variant of %s, the state of machine %s", id.Name, state, law.Machine.Name)
		}
	}
}

// planMachineLaw decides whether a machine's reachability law runs
// (Machine laws, MU6): its step must need no capability, and its state,
// its signal and its start's input must have generators, since a run
// prints them and draws them when they cannot be listed.
func (c *checker) planMachineLaw(law *Law) {
	n, _ := law.Machine.Type.(*Named)
	if n == nil {
		law.Unrun = "its machine is invalid"
		return
	}
	m, ok := n.Underlying().(*MachineType)
	_, ok2 := law.Machine.Decl.Spec.(*syntax.MachineType)
	// An invariant law reads its state through its predicate, so a record
	// state serves; a reachability law names variants of a union.
	inv := law.Decl.Reach.Pred != nil
	if !ok || !ok2 || !(asUnion(m.State) != nil || inv && unionLike(m.State)) || asUnion(m.Signal) == nil || len(law.Targets) != len(law.Decl.Reach.Targets) || inv && law.Pred == nil || law.Decl.Reach.To != nil && law.To == nil {
		law.Unrun = "its machine is invalid"
		return
	}
	// The step's checks (checkMachine) come later; a step that is
	// refused there gives no entry, and this law has nothing to run.
	step := c.machineEntry(law.Machine, entryStep)
	if step == nil || step.Type == nil || !c.stepShape(step.Type, m.State, m.Signal) {
		law.Unrun = "its machine is invalid"
		return
	}
	if !c.types.resolve(step.Type.Uses).known(c.types).Empty() {
		law.Unrun = "its step " + entryLabel(step.Expr) + "needs a capability, and a law runs a step with none"
		return
	}
	for _, part := range []struct {
		what string
		t    Type
	}{{"state", m.State}, {"signal", m.Signal}} {
		if why := c.ungeneratable(part.t); why != "" {
			law.Unrun = "its " + part.what + " type has no generator: " + why
			c.reportUnfedLaw(law, law.Decl.Name)
			return
		}
	}
	if start := c.machineEntry(law.Machine, entryStart); start != nil && start.Type != nil {
		for _, p := range start.Type.Params {
			if why := c.ungeneratable(p.Type); why != "" {
				law.Unrun = "its start's input " + p.Name + " has no generator: " + why
				c.reportUnfedLaw(law, law.Decl.Name)
				return
			}
		}
		if !c.types.resolve(start.Type.Uses).known(c.types).Empty() || start.Type.Fallible {
			law.Unrun = "its start " + entryLabel(start.Expr) + "has a row, and a law runs a start with none"
		}
	}
	if law.Decl.Reach.Invariant == "leadsto" && law.Unrun == "" {
		// A liveness law (X-LIVE) is decided only on the whole graph: no
		// generated run shows that a fair run never meets q.
		law.Fair = c.fairOf(law.Machine)
		var inputs []*Var
		if start := c.machineEntry(law.Machine, entryStart); start != nil && start.Type != nil {
			inputs = start.Type.Params
		}
		if why := c.graphWhy(m.State, m.Signal, inputs); why != "" {
			law.Unrun = why
			c.errorf(law.Decl.Name, CodeType, "law %s of machine %s is a liveness law, decided only on the machine's whole graph, and %s (types.md, Laws 13)", law.Name, law.Machine.Name, why)
		}
	}
}

// typeParams are the type parameters of the law's type (rule 6); a
// top-level law has none.
// lawTypeParams declares a top-level rewrite law's type parameters (owner
// q234), as a function's are declared (funcSig): each is a type, never a
// row, since a rewrite's function parameters fail nothing and need
// nothing (funcrewrite.go, rule 4).
func (c *checker) lawTypeParams(list *syntax.FieldList, owner ...*TypeParam) []*TypeParam {
	ctx := &typeCtx{params: map[string]*TypeParam{}}
	for _, p := range owner {
		ctx.params[p.Name] = p
	}
	var out []*TypeParam
	type pending struct {
		tp *TypeParam
		x  syntax.Expr
	}
	var constraints []pending
	for _, field := range list.List {
		cons := c.constraintExpr(field)
		for _, name := range field.Names {
			tp := &TypeParam{Name: name.Name, Pos: name.Pos(), Own: field.Own != nil, id: newID()}
			c.def(name, tp)
			if cons != nil {
				constraints = append(constraints, pending{tp, cons})
			}
			if _, dup := ctx.params[name.Name]; dup {
				c.errorf(name, CodeType, "type parameter %s is declared twice", name.Name)
			}
			ctx.params[name.Name] = tp
			out = append(out, tp)
		}
	}
	for _, p := range constraints {
		p.tp.Constraint = c.constraint(p.x, ctx)
	}
	return out
}

func (l *Law) typeParams() []*TypeParam {
	if l.Owner == nil {
		return l.TParams
	}
	if n, ok := l.Owner.Type.(*Named); ok {
		return slices.Concat(n.TParams, l.TParams)
	}
	return nil
}

// capability is the operation type a member law's row holds (rule 2): its
// owner, when the owner is an operation type with no type parameters (a
// capability takes no type arguments). nil for a top-level law and for a
// law of a generic type.
func (l *Law) capability() *Named {
	if l.Owner == nil {
		return nil
	}
	n, ok := l.Owner.Type.(*Named)
	if !ok || len(n.TParams) > 0 || copiesOnly(n) {
		return nil
	}
	if _, isOps := n.Underlying().(*Interface); !isOps {
		return nil
	}
	return n
}

// planLaws decides how ergo test runs each law (Running, rules 7 to 9):
// its providers and, when it does not run, why. A duplicate law is
// refused (S108), so its plan is never read.
func (c *checker) planLaws() {
	saved := c.cur
	for _, law := range c.pkg.Laws {
		c.cur = law.file
		if law.Decl.Reach != nil {
			c.planMachineLaw(law)
			continue
		}
		c.planLaw(law)
	}
	c.cur = saved
	c.pkg.LawRuns = c.lawRuns()
	for _, r := range c.pkg.LawRuns {
		if r.Law.Decl.Rewrite == nil || r.Law.Claimed() {
			continue
		}
		// A rewrite law runs each side on a fresh provider (Laws 14): its
		// constructor builds one per side from the case's arguments.
		for _, b := range r.Bindings {
			if b[0].Ctor == nil && b[0].Unrun == "" && !b[0].Value {
				b[0].Unrun = "a rewrite law runs each side on a fresh provider, and only a constructor func " + syntax.ConstructorName(b[0].Type.Obj.Name) + "(…) " + b[0].Type.Obj.Name + " builds one"
			}
		}
		// A run under a named context is planned later (lawContext).
	}
}

// pairUngeneratable is why the round-trip law of a by-name pair over t
// does not run, or "" (types.md, Codecs 7; GX11). The law draws x from t's
// own generator: the values t's package makes, by its constructor New<T>,
// or any value of a record or union that every package may build field by
// field. A generator that only t's own authority makes, a record of an
// unexported field built field by field or a defined type over a basic
// type drawn as its base, makes values t's ParseX may refuse, so it is not
// t's own: the law does not run, and the test build reports why, rather
// than draw the base type, whose values ParseX almost never reads.
func (c *checker) pairUngeneratable(t Type) string {
	n, ok := t.(*Named)
	if !ok {
		return ""
	}
	if _, built := c.constructorWhy(n); built {
		return ""
	}
	switch n.Underlying().(type) {
	case *Struct, *Union:
		if c.ungeneratableFrom(n, nil) == "" {
			return ""
		}
	}
	return "its pair draws " + n.String() + " from " + n.String() + "'s own generator, and it has none: declare " + syntax.ConstructorName(n.Obj.Name) + ", or make " + n.String() + " a record or union of exported fields"
}

// planLaw sets the law's slots, or why it does not run (rules 7 and 8).
func (c *checker) planLaw(law *Law) {
	if law.Claimed() {
		law.Slots = []LawSlot{{Param: -1, Type: law.Owner.Type.(*Named)}}
		return // Its parameter generators are checked after reading the claim.
	}
	if law.Owner != nil && len(law.TParams) != 0 {
		law.Unrun = "a member law's own parameters need a constraint-only claim"
		return
	}
	if len(law.TParams) > 0 {
		// A rewrite over functions (owner q234): the property run has no
		// instantiation and no generator of functions; ergo test's licence
		// run (eval/licencefuncs.go) runs it at int over a family of pure
		// functions, and its verdict goes to ergo.laws.
		law.Unrun = "a law with type parameters of its own runs as its licence run, at int, not as a property"
		return
	}
	var slots []LawSlot
	for i, v := range law.Params {
		if isInvalid(v.Type) {
			law.Unrun = "a parameter has an invalid type"
			return
		}
		if n, ok := v.Type.(*Named); ok {
			if _, isOps := n.Underlying().(*Interface); isOps {
				if len(n.TParams) > 0 || len(n.origin().TParams) > 0 {
					law.Unrun = "its parameter " + v.Name + " has the generic operation type " + n.String() + ", and a run has no type arguments for it"
					return
				}
				slots = append(slots, LawSlot{Param: i, Type: n})
				continue
			}
		}
		steps := 0
		if hasParam(v.Type, &steps) {
			// Typed in the owner's type parameters: generated at each
			// provider's instance (lawRuns).
			continue
		}
		if why := c.ungeneratable(v.Type); why != "" {
			law.Unrun = "its parameter " + v.Name + " has no generator: " + why
			// A top-level rewrite law's function parameter is fed by its
			// licence run, which draws a family of pure functions for it
			// (types.md, Over function parameters), as a law with type
			// parameters of its own is above.
			if _, fn := v.Type.(*Signature); !fn || law.Owner != nil || law.Decl == nil || law.Decl.Equation == nil {
				c.reportUnfedLaw(law, lawParamNode(law, i))
			}
			return
		}
		if law.Decl.Pair != nil {
			if why := c.pairUngeneratable(v.Type); why != "" {
				law.Unrun = why
				return
			}
		}
	}
	if law.Owner != nil {
		own := law.capability()
		if own == nil {
			n, _ := law.Owner.Type.(*Named)
			if n == nil {
				law.Unrun = "its owner " + law.Owner.Name + " is not an operation type"
				return
			}
			if _, isOps := n.Underlying().(*Interface); !isOps {
				law.Unrun = "its owner " + law.Owner.Name + " is not an operation type"
				return
			}
			// A provider or named context fixes the instance, including
			// its rows, before any case runs (rule 7).
			own = n
		}
		slots = append([]LawSlot{{Param: -1, Type: own}}, slots...)
		if law.Decl.Rewrite != nil {
			// A rewrite law runs two sides on fresh providers of its
			// owner (Laws 14): a parameter of an operation type or a
			// generic owner has no such run yet.
			switch {
			case len(own.TParams) > 0 || len(own.origin().TParams) > 0:
				law.Unrun = "a rewrite law of a generic operation type does not run yet"
				return
			case len(slots) > 1:
				law.Unrun = "a rewrite law's parameters are values, not operation types"
				return
			}
			if law.Rewrite != nil {
				// The prefix and the continuation of a case draw
				// operations whose parameters have generators.
				it, _ := own.Underlying().(*Interface)
				for _, m := range it.Methods {
					drawn := true
					for _, p := range m.Sig.Params {
						if c.ungeneratable(p.Type) != "" {
							drawn = false
							break
						}
					}
					if drawn {
						law.Rewrite.Steps = append(law.Rewrite.Steps, m)
					}
				}
			}
		}
	}
	law.Slots = slots
	for i, adm := range law.Admit {
		// An admission law quantifies over the slots of the parameters up
		// to its own (lawwhere.go).
		if adm == nil {
			continue
		}
		adm.Slots = nil
		for _, s := range slots {
			if s.Param <= i {
				adm.Slots = append(adm.Slots, s)
			}
		}
	}
}

// lawRuns are the laws the package's test build runs or reports (rule 7):
// for each law the package sees, the bindings of its slots to the
// providers the package sees, of which it is the least package to see
// all. Its own laws come first, then each seen package's, the prelude
// and std included; the lowering orders them canonically.
func (c *checker) lawRuns() []LawRun {
	sees := lawClosures(c.pkg)
	seen := sees[c.pkg]
	pkgs := make([]*Package, 0, len(seen))
	for q := range seen {
		if q != c.pkg {
			pkgs = append(pkgs, q)
		}
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Path < pkgs[j].Path })
	pkgs = append([]*Package{c.pkg}, pkgs...)
	providers := map[*Named][]LawProvider{}
	providersOf := func(own *Named) []LawProvider {
		if ps, ok := providers[own]; ok {
			return ps
		}
		var ps []LawProvider
		for _, q := range pkgs {
			for _, tn := range q.Types {
				if lp, ok := c.lawProvider(tn, own); ok {
					ps = append(ps, lp)
				}
			}
		}
		providers[own] = ps
		return ps
	}
	// least reports that no package c.pkg sees, other than c.pkg, sees
	// every package of parts.
	least := func(parts []*Package) bool {
		for _, q := range pkgs[1:] {
			all := true
			for _, p := range parts {
				if !sees[q][p] {
					all = false
					break
				}
			}
			if all {
				return false
			}
		}
		return true
	}
	var runs []LawRun
	for _, q := range pkgs {
		for _, law := range q.Laws {
			own := q == c.pkg
			if law.Claimed() {
				run := LawRun{Law: law, Bindings: c.claimBindings(law)}
				if own || len(run.Bindings) > 0 {
					runs = append(runs, run)
				}
				continue
			}
			if law.Unrun != "" || len(law.Slots) == 0 {
				if own {
					run := LawRun{Law: law}
					if law.Unrun == "" {
						run.Bindings = [][]LawProvider{nil}
					}
					runs = append(runs, run)
				}
				continue
			}
			bindings := [][]LawProvider{nil}
			for _, s := range law.Slots {
				var next [][]LawProvider
				for _, b := range bindings {
					for _, p := range providersOf(s.Type) {
						next = append(next, append(slices.Clone(b), p))
					}
				}
				bindings = next
			}
			run := LawRun{Law: law}
			for _, b := range bindings {
				parts := []*Package{q}
				for _, p := range b {
					parts = append(parts, p.Type.Obj.Pkg)
				}
				if least(parts) {
					for _, p := range b {
						c.recordLegacy(p.Type, p.Slot, "law")
					}
					run.Bindings = append(run.Bindings, c.lawInstance(law, b))
				}
			}
			if own || len(run.Bindings) > 0 {
				runs = append(runs, run)
			}
		}
	}
	return runs
}

// lawInstance is the binding b of a law of a generic operation type at
// its owner's provider's instance (rule 7): the law's parameter types with
// the instance's type arguments, and why the binding does not run when one
// of them has no generator. Any other law's binding is b.
func (c *checker) lawInstance(law *Law, b []LawProvider) []LawProvider {
	if len(law.Slots) == 0 || law.Slots[0].Param >= 0 || len(law.Slots[0].Type.TParams) == 0 {
		return b
	}
	own := law.Slots[0].Type
	b = slices.Clone(b)
	p := b[0]
	m := map[*TypeParam]Type{}
	for i, tp := range own.TParams {
		m[tp] = p.Slot.TArgs[i]
	}
	p.Params = make([]Type, len(law.Params))
	for i, v := range law.Params {
		p.Params[i] = c.subst(v.Type, m)
		if p.Unrun != "" || lawSlotParam(law, i) {
			continue
		}
		if why := c.ungeneratableFrom(p.Params[i], law.Pkg); why != "" {
			p.Unrun = "its parameter " + v.Name + " has no generator at " + p.Slot.String() + ": " + why
			p.noGenerator = true
		}
	}
	if p.Unrun == "" {
		var why string
		p.Witnesses, why = c.lawWitnesses(own, p.Slot.TArgs)
		if why != "" {
			p.Unrun = why
		}
	}
	b[0] = p
	return b
}

// lawWitnesses are the witnesses a law of the generic operation type own
// takes at the instance targs (CONSTRAINTS C2): one per type parameter
// that operations constrain, Ranked's T in type Ranked[T Ranked[T]], built
// as a call's are (instanceWitnesses), or why one cannot be.
func (c *checker) lawWitnesses(own *Named, targs []Type) ([]Witness, string) {
	m := paramMap(own.TParams, targs)
	var out []Witness
	for i, tp := range own.TParams {
		if tp.Kind != KindType || tp.Constraint == nil || i >= len(targs) {
			continue
		}
		constraint := c.subst(tp.Constraint, m)
		it := asInterface(constraint)
		if it == nil || len(it.Methods) == 0 {
			continue
		}
		if why := c.satisfies(targs[i], constraint); why != "" {
			return nil, "its instance " + targs[i].String() + " does not satisfy " + constraint.String() + ": " + why
		}
		w := Witness{Param: tp, Arg: targs[i]}
		for _, op := range it.Methods {
			method, f := c.methodOf(targs[i], op.Name)
			if method == nil {
				return nil, "its instance " + targs[i].String() + " has no operation " + op.Name
			}
			sig := *op.Sig
			sig.Params = append([]*Var{{Name: "self", Type: targs[i]}}, op.Sig.Params...)
			wo := WitnessOp{Name: op.Name, Sig: &sig, Func: f}
			if f != nil && f.Sig != nil && len(f.Sig.TParams) > 0 {
				var why string
				if wo.Inst, why = c.witnessInstance(f, receiverTypeArgs(targs[i], f)); why != "" {
					return nil, why
				}
			}
			w.Ops = append(w.Ops, wo)
		}
		out = append(out, w)
	}
	return out, ""
}

// lawSlotParam reports whether the law's parameter i is a slot.
func lawSlotParam(law *Law, i int) bool {
	for _, s := range law.Slots {
		if s.Param == i {
			return true
		}
	}
	return false
}

// lawProvider is the provider tn's type is for the operation type own: a
// named type, not generic, not an operation type or a machine, that
// converts to own by its operations. It is built as its package builds it
// (rule 8): by its package's constructor New<P> when there is one, since
// a record whose fields only its package sets may hold an invariant that
// only its functions keep; else generated with its package's authority.
func (c *checker) lawProvider(tn *TypeName, own *Named) (LawProvider, bool) {
	p, ok := tn.Type.(*Named)
	if !ok || p == own || len(p.TParams) > 0 {
		return LawProvider{}, false
	}
	switch p.Underlying().(type) {
	case *Interface, *MachineType:
		return LawProvider{}, false
	}
	slot := own
	var targs []Type
	declared := slices.IndexFunc(c.declaredOps(p), func(o *Named) bool { return o.origin() == own.origin() })
	switch {
	case declared >= 0:
		// The written instance is the slot (implements Codec[int]
		// against a law of Codec[T]).
		slot = c.declaredOps(p)[declared]
		if !isCapability(slot) {
			return LawProvider{}, false
		}
	case legacyRecord == nil:
		// Only a type that declares the operation type provides it
		// (Laws 10; Interface assignability 1).
		return LawProvider{}, false
	}
	if declared < 0 {
		// ergo fix probes every type the package sees against the old
		// rule: the fix's work, not the package's, so it is charged to
		// no type budget. Charged, it took a std package that checks
		// within its budget past it under fix alone (std tasks, reached
		// from examples/pipeline through modules/domain, main 522).
		defer c.types.unbudgeted()()
	}
	switch {
	case declared >= 0:
	case len(own.TParams) > 0:
		// ergo fix: the old rule's provider, by unifying its functions'
		// signatures with the type's (Generics 6).
		in := &inferer{c: c, m: map[*TypeParam]Type{}, set: map[*TypeParam]bool{}}
		for _, tp := range own.TParams {
			in.set[tp] = true
		}
		it, _ := own.Underlying().(*Interface)
		if it == nil || !in.implements(it, p, 0) {
			return LawProvider{}, false
		}
		for _, tp := range own.TParams {
			if in.m[tp] == nil {
				return LawProvider{}, false
			}
			targs = append(targs, in.m[tp])
		}
		slot = c.instantiate(own, targs)
	}
	// A provider whose operations call Go converts only where its build
	// holds go.Foreign (README Gap 17). No test does, but a law case of the
	// test binary does (rows.md, Entry 4; owner q277): its binding runs
	// natively, built by a constructor whose row may be go.Foreign alone
	// (nativeConstructor) or by a generated value.
	savedProbing := legacyProbing
	legacyProbing = true
	defer func() { legacyProbing = savedProbing }()
	var held captured
	c.capture = &held
	a, _ := c.providerAssignability(p, slot)
	ptr := false
	value := false
	if _, record := p.Underlying().(*Struct); record {
		// A law owns a fresh record and may lend it to *P operations.
		// This is not a value-to-operation-type conversion (PS3).
		c.capture = &held
		a, _ = c.providerAssignability(&Pointer{Elem: p}, slot)
		value = a.ok()
	}
	if !a.ok() || a.conv.Kind != ConvOperations {
		// A borrow provider (rule 10): its operations take *P, as a
		// mutable store's do, so only *P provides the slot. The case's P
		// is built as any provider's is, and the run binds &P. A generic
		// operation type's instance is fixed by P's method set, so it
		// has none.
		if len(own.TParams) > 0 {
			return LawProvider{}, false
		}
		a, _ = c.providerAssignability(&Pointer{Elem: p}, slot)
		if !a.ok() || a.conv.Kind != ConvOperations {
			return LawProvider{}, false
		}
		ptr = true
	}
	if held.ambient != nil {
		// A provider whose operations read the host (HOST-ROW) is built
		// holding Ambient, which a law case does not hold: a test holds
		// TestAmbient only (rows.md, Entry 4). Its laws are a stated skip.
		lp := LawProvider{Type: p, Conv: a.conv, Slot: slot, Ptr: ptr, Value: value, Native: held.foreign}
		lp.Unrun = "building " + p.Obj.Name + " as " + slot.String() + " reads the host and requires Ambient, which a law case does not hold (HOST-ROW)"
		return lp, true
	}
	lp := LawProvider{Type: p, Conv: a.conv, Slot: slot, Ptr: ptr, Value: value, Native: held.foreign}
	if _, built := c.constructorWhy(p); built && p.Obj.ctor != nil {
		lp.Ctor = p.Obj.ctor
	} else if ctor := c.nativeConstructor(p); ctor != nil {
		lp.Ctor = ctor
		lp.Native = true
	} else if why := c.builtOnlyBy(p); why != "" {
		lp.Unrun = why
		lp.noGenerator = true
	} else if why := c.ungeneratableFrom(p, p.Obj.Pkg); why != "" {
		lp.Unrun = "its values have no generator: " + why
		lp.noGenerator = true
	}
	return lp, true
}

// builtOnlyBy is why a law case does not draw p from its fields, "" when
// it may: p is a record with a field private to its package, and the
// package declares a function, of any name and rows, whose one result is
// p, a constructor that keeps the invariants p's laws assume (std
// ratelimit/memory's New refuses a rule with a negative time; fstest's
// NewFolder makes files and writes from one host). A law run in p's own
// package sees the private fields, and a value drawn from them may be one
// no program can hold (INPLACE-REFUTED). If a case cannot call the
// constructor (planConstructor, nativeConstructor), a named context
// must build the provider, or the binding is unfed.
func (c *checker) builtOnlyBy(p *Named) string {
	st, ok := p.Underlying().(*Struct)
	tn := p.Obj
	if !ok || tn == nil || tn.Pkg == nil {
		return ""
	}
	private := slices.ContainsFunc(st.Fields, func(f *Field) bool { return !isExported(f.Name) })
	if !private {
		return ""
	}
	for _, f := range tn.Pkg.Funcs {
		sig := f.Sig
		if sig == nil || len(sig.TParams) > 0 || len(sig.Results) != 1 || !c.identical(sig.Results[0], p) {
			continue
		}
		// A function that takes a p (x.With(…)) makes one from another,
		// so it needs one first: it is no constructor.
		if slices.ContainsFunc(sig.Params, func(v *Var) bool {
			ptr, isPtr := v.Type.(*Pointer)
			return c.identical(v.Type, p) || isPtr && c.identical(ptr.Elem, p)
		}) {
			continue
		}
		var how []string
		if rowHolds(sig.Errors) {
			how = append(how, "fails "+sig.Errors.String())
		}
		if rowHolds(sig.Uses) {
			how = append(how, "needs "+sig.Uses.String())
		}
		if len(how) == 0 {
			how = append(how, "takes a value a case cannot draw")
		}
		return p.String() + " is built only by its constructor " + f.Name + ", which " + strings.Join(how, " and ") + "; a value drawn from its fields may be one " + f.Name + " refuses"
	}
	return ""
}

// nativeConstructor is the constructor a law case of the test binary can
// call even if the operations themselves do not call Go: the New<P>
// that planConstructor would take but for its go.Foreign row. Only the
// harness holds that authority for this build (types.md, Laws 10).
func (c *checker) nativeConstructor(p *Named) *Func {
	tn := p.Obj
	if tn == nil || tn.Pkg == nil || p.Orig != nil || len(p.TArgs) > 0 || len(p.TParams) > 0 {
		return nil
	}
	for _, f := range tn.Pkg.Funcs {
		sig := f.Sig
		if f.Name != syntax.ConstructorName(tn.Name) || sig == nil || len(sig.TParams) > 0 || len(sig.Results) != 1 || !c.identical(sig.Results[0], p) {
			continue
		}
		if rowHolds(sig.Errors) || !goForeignRow(sig.Uses) {
			continue
		}
		ok := true
		for _, v := range sig.Params {
			if isInvalid(v.Type) || c.ungeneratableFrom(v.Type, tn.Pkg) != "" {
				ok = false
			}
		}
		if ok {
			return f
		}
	}
	return nil
}

// reportUnfedProviders reports each law binding whose provider, or whose
// parameter at the provider's instance, no case can build (LAW-UNFED):
// a law no case can feed is an error, not a skip (types.md, Laws 10). It
// runs after the law contexts, so a provider a named context of this
// package builds is fed by that context and its binding is gone
// (builtByContext). The error sits at the provider's implements entry
// when this package declares the provider, else at the law when this
// package declares it, with the fix the law's shape admits
// (lawProviderFix); a binding of two other packages keeps its skip, with
// that fix, since this package can change neither. In a package of a
// module (std is one) the error is left to the module, and the binding
// leaves the package's runs (lawmodule.go).
func (c *checker) reportUnfedProviders() {
	saved := c.cur
	defer func() { c.cur = saved }()
	seen := map[[3]any]bool{}
	drop := map[[3]any]bool{}
	for _, r := range c.pkg.LawRuns {
		for _, b := range r.Bindings {
			for k := range b {
				p := &b[k]
				if !p.noGenerator {
					continue
				}
				p.noGenerator = false
				fix := ""
				if !strings.HasPrefix(p.Unrun, "its parameter ") {
					fix = c.lawProviderFix(r.Law, *p)
				}
				key := [3]any{r.Law, p.Type.Obj, p.ClaimSlot}
				if seen[key] {
					p.Unrun += fix
					continue
				}
				seen[key] = true
				tn := p.Type.Obj
				var at syntax.Node
				name := p.Type.String()
				law := r.Law.Title(c.pkg)
				switch {
				case tn.Pkg == c.pkg && tn.file != nil && tn.Decl != nil:
					// The pair provider × law is unfed, and its fix is
					// made at the provider: the error is there, and names
					// where the law is declared.
					c.cur = tn.file
					at, name = implementsEntry(p.Type, p.Slot, tn), tn.Name
					if p.ClaimExpr != nil {
						at = p.ClaimExpr
					}
					law += ", declared at " + c.lawSite(r.Law) + ","
				case r.Law.Pkg == c.pkg && r.Law.file != nil:
					c.cur = r.Law.file
					at = r.Law.Decl.Name
				}
				if at == nil {
					// A binding of two other packages keeps its skip,
					// with its fix: this package can change neither.
					p.Unrun += fix
					continue
				}
				if c.pkg.module == "" {
					// A package of no module is a program of its own,
					// which no other package imports: its contexts are
					// the only ones that could feed the binding.
					c.errorf(at, CodeType, "law %s cannot run at %s: %s%s (types.md, Laws 10)", law, name, p.Unrun, fix)
					continue
				}
				// A package of the module that imports this one may feed
				// it, and this check cannot see one (lawmodule.go): the
				// binding leaves the package's runs, neither run nor a
				// skip here, and the module's judgment reports the error
				// prepared here when no package of the module feeds it.
				u := unfedBinding{law: r.Law, provider: p.Type}
				if p.Claim != nil {
					u.provider = p.At
					copy := *p
					u.claim = &copy
				}
				u.diag = c.prepared(func() {
					c.errorf(at, CodeType, "law %s cannot run at %s: %s%s; no named context of a package of module %s builds one (types.md, Laws 10)", law, name, p.Unrun, fix, c.pkg.module)
				})
				c.pkg.unfed = append(c.pkg.unfed, u)
				drop[key] = true
			}
		}
	}
	for i := range c.pkg.LawRuns {
		r := &c.pkg.LawRuns[i]
		r.Bindings = slices.DeleteFunc(r.Bindings, func(b []LawProvider) bool {
			return slices.ContainsFunc(b, func(p LawProvider) bool { return p.Type != nil && drop[[3]any{r.Law, p.Type.Obj, p.ClaimSlot}] })
		})
	}
	c.prepareUnprovided()
}

// prepareUnprovided prepares, for each member law this package declares
// that no run of it holds, the error its module reports when no package
// of the module provides the law's operation type either (ReportUnfed):
// a law no case runs is an unfed law, not a printed line. A law of a
// generic operation type is not run yet (Laws 10), so it has none; a
// package of no module keeps the line, "runs where T has a provider".
func (c *checker) prepareUnprovided() {
	module := c.pkg.module
	if module == "" {
		return
	}
	saved := c.cur
	defer func() { c.cur = saved }()
	for _, law := range c.pkg.Laws {
		if law.Owner == nil || law.Unrun != "" || law.file == nil || law.Decl == nil || len(law.Slots) != 1 || law.Slots[0].Param >= 0 || len(law.Slots[0].Type.TParams) > 0 {
			continue
		}
		// A Go host type's law (atomic.Int64, time.Timeline) is under the
		// rule too (orchestrator ruling, LAW-UNFED r3): its provider is the
		// bound Go type, so a named context of the module that builds one
		// feeds it, and no context is an unfed law.
		c.cur = law.file
		u := unfedBinding{law: law}
		u.diag = c.prepared(func() {
			c.errorf(law.Decl.Name, CodeType, "law %s cannot run: no package of module %s provides %s, so no case runs it; implement it in a package of the module, or bind a provider in a named context (types.md, Laws 10)", law.Title(c.pkg), module, law.Owner.Name)
		})
		c.pkg.unprovided = append(c.pkg.unprovided, u)
	}
}

// implementsEntry is the entry of n's implements clause that names slot's
// operation type, else the declaration's name.
func implementsEntry(n *Named, slot *Named, tn *TypeName) syntax.Node {
	for i, op := range n.impls {
		if i < len(n.implExprs) && op.origin() == slot.origin() {
			return n.implExprs[i]
		}
	}
	return tn.Decl.Name
}

// reportUnfedLaw reports law, whose own parameter, state, signal or start
// input has no generator (law.Unrun), at at: no binding of it can run, so
// it is an error where it is declared (LAW-UNFED).
func (c *checker) reportUnfedLaw(law *Law, at syntax.Node) {
	c.errorf(at, CodeType, "law %s cannot run: %s (types.md, Laws 10)", law.Title(c.pkg), law.Unrun)
}

// lawParamNode is the type of law's i-th parameter as written.
func lawParamNode(law *Law, i int) syntax.Node {
	k := 0
	for _, field := range law.Decl.Params.List {
		n := max(len(field.Names), 1)
		if i < k+n {
			if len(field.Names) > 0 {
				return field.Names[i-k]
			}
			return field.Type
		}
		k += n
	}
	return law.Decl.Name
}

// lawProviderFix is the fix the skip of p, a provider with no generator
// bound to a slot of law, names. A member law whose one slot is its owner
// runs under a named context that binds the owner (lawcontexts.go), so
// the fix is the explicit one: a test file binds the provider in a named
// context, as cmd/NAME/main.ergo binds the binary's. A row-free New<P>
// that built the providers P holds would choose them away from the entry
// (lint with-at-entry). Any other law runs under no context, so its fix
// is the constructor.
func (c *checker) lawProviderFix(law *Law, p LawProvider) string {
	if law.Owner != nil && len(law.Slots) == 1 && law.Slots[0].Param < 0 {
		return "; bind one in a named context of a test file, let Name = context { " + p.Slot.String() + ": … }, and the law runs under it"
	}
	return "; a func " + syntax.ConstructorName(p.Type.Obj.Name) + "() " + p.Type.Obj.Name + " with no rows would build one for each case"
}

// lawClosures are, for pkg and each package it sees, the packages each
// sees: itself, the prelude and its imports at any depth (rule 7).
func lawClosures(pkg *Package) map[*Package]map[*Package]bool {
	pre := pkg
	if pkg.Path != stdlib.PreludePath && !isBootstrapStd(pkg.Path) {
		pre = prelude().pkg
	}
	out := map[*Package]map[*Package]bool{}
	var walk func(p *Package) map[*Package]bool
	walk = func(p *Package) map[*Package]bool {
		if s, ok := out[p]; ok {
			return s
		}
		s := map[*Package]bool{p: true, pre: true}
		out[p] = s
		for _, f := range p.files {
			for _, pn := range f.imports {
				if pn.Pkg == nil || pn.broken {
					continue
				}
				for q := range walk(pn.Pkg) {
					s[q] = true
				}
			}
		}
		return s
	}
	walk(pkg)
	walk(pre)
	return out
}

// rowHolds reports whether r holds an element, through its variables'
// solutions.
func rowHolds(r *Row) bool {
	for _, e := range r.Elems() {
		switch e := e.(type) {
		case *RowVar:
			if rowHolds(e.Solution()) {
				return true
			}
		case *RowArg:
			if rowHolds(e.Row) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// checkLaws checks each law body after every function body converged: no
// body refers to a law, so a law is a leaf of the body graph.
func (c *checker) checkLaws() {
	for _, law := range c.pkg.Laws {
		c.checkLaw(law)
	}
	c.checkUnfoldCycles()
}

func (c *checker) checkLaw(law *Law) {
	d := law.Decl
	saved := c.cur
	c.cur = law.file
	defer func() { c.cur = saved }()
	if d.Reach != nil {
		c.checkReachLaw(law)
		return
	}
	if d.Quant != "" && (d.Rewrite != nil || d.Equation != nil) {
		c.errorIn(d, d.QuantPos, d.QuantPos+syntax.Pos(len(d.Quant)), CodeType, "a rewrite law cannot take %s", d.Quant)
	}
	defer c.beginBodyCheck(law)()
	if d.TypeParams != nil && law.TParams == nil {
		law.TParams = c.lawTypeParams(d.TypeParams, law.typeParams()...)
	}
	tparams := law.typeParams()
	defer c.monoOwner(tparams)()
	name := "law " + law.Name
	// results gives a bare `return` its message; lawResult admits a value.
	// A member law's service row holds its own operation type, which the
	// run binds to the provider under test (rule 2), so a helper that
	// needs it runs inside the law.
	uses := newRow()
	if own := law.capability(); own != nil {
		uses = uses.with(c.types, own)
	}
	tg := &target{name: name, errors: newRow(), declUses: uses, results: []Type{Typ[Bool]}, resultKnown: true, isFunc: true, law: true}
	// A member law's operation scope sits between the law's frame and the
	// package; a top-level law's frame encloses the package directly (rule
	// 3). This is the only step the two placements do not share.
	outer := c.pkg.Scope
	if law.Owner != nil {
		ops := newScope(c.pkg.Scope)
		if it, ok := under(law.Owner.Type).(*Interface); ok {
			for _, m := range it.Methods {
				ops.insert(m.Name, m)
			}
		}
		outer = ops
	}
	frame := newScope(outer)
	frame.frame = true
	fc := &funcCtx{t: tg, scope: frame, law: law}
	prev := c.fn
	c.fn = fc
	defer func() { c.fn = prev }()
	ctx := c.localTypeCtx()
	ctx.param = true
	if d.Params != nil {
		// A law's parameters parse as a function's (paramPlain), so each
		// field has a type: a lone name is one (S104 when no type has it).
		for _, field := range d.Params.List {
			typ := writtenParamType(field, c.typExpr(field.Type, ctx))
			if len(field.Names) == 0 {
				law.Params = append(law.Params, &Var{Name: "_", Type: typ, Pos: field.Type.Pos(), param: true, used: true})
				continue
			}
			for _, id := range field.Names {
				v := &Var{Name: id.Name, Type: typ, Pos: id.Pos(), id: id, param: true, used: true}
				law.Params = append(law.Params, v)
				relational := field.Where != nil && c.relationalWhere(law, field.Where)
				if field.Where != nil && !containsInvalid(typ) && !relational {
					// A law parameter's where (types.md, Refinements 10):
					// its generator draws inside the predicate.
					c.refining = true
					r := c.refinement(id.Name, typ, field.Where, id.Name)
					c.refining = false
					if r != nil {
						for len(law.Where) < len(law.Params) {
							law.Where = append(law.Where, nil)
						}
						law.Where[len(law.Params)-1] = r
					}
				}
				if id.Name == "_" {
					continue
				}
				if prior, ok := frame.names[id.Name].(*Var); ok && prior.param {
					c.errorf(id, CodeType, "%s is already a parameter of %s", id.Name, name)
					continue
				}
				// D-D2 against the operations, unless the binder already
				// has its diagnostic; the parameter still binds.
				if !c.refusedBinder(id) {
					c.shadowed(id, frame)
				}
				c.def(id, v)
				frame.insert(id.Name, v)
				if relational && !containsInvalid(typ) {
					c.admission(law, d, len(law.Params)-1, field.Where) // lawwhere.go
				}
			}
		}
	}
	law.Ties = c.ties(law.Params, law.Where)
	for i, a := range law.Admit {
		// A parameter with a where over earlier parameters is drawn by
		// search (lawwhere.go), never repeated by the tie rule.
		if a != nil && i < len(law.Ties) {
			law.Ties[i] = nil
		}
	}
	// A top-level law's pin and over clauses (lawclausesCheck), typed in
	// the package's scope, with the law's facts.
	c.lawclausesCheck(law)
	if law.ClaimEquation() {
		c.checkClaimEquation(law)
	} else if d.Rewrite != nil {
		c.rewriteLaw(law, tg)
	} else {
		c.lawBody(d.Body)
	}
	c.reportGoCopyWrites(d.Body)
	law.Fails = c.types.resolve(tg.errors).known(c.types)
	c.reportUnused(fc)
	c.reportNeverReassigned(fc)
}

// lawBody checks a law's body, which ends in a bool (rule 5). Its tail is
// not a function's: a fallible tail does not escape implicitly (S105 unless
// tried), and an error value is a value like any other, so not a bool.
func (c *checker) lawBody(body *syntax.BlockStmt) {
	missed := false
	k := &sink{what: "the law's tail value"}
	k.missing = func(end syntax.Pos) {
		missed = true
		c.errorIn(body, end, end+1, CodeType, "a law's body ends in a bool, not nothing")
	}
	c.yieldList(body.List, k, body.Rbrace)
	if k.bad || missed || !k.valued {
		return
	}
	var at syntax.Node = body.List[len(body.List)-1]
	if s, ok := at.(*syntax.ExprStmt); ok {
		at = s.X
	}
	c.lawResult(at, k.typ())
}

// lawResult is the one rule for a law's success result (rule 8): its
// type's underlying type is bool, so a type over bool is one. The tail
// (lawBody) and every return from the law's own target (returnValue) ask
// it, so no exit admits a value another refuses: `return e` means the same
// as a tail e (rows.md, Totality 3). It reports at x when t breaks the rule;
// an invalid t was reported where it came from.
func (c *checker) lawResult(x syntax.Node, t Type) {
	switch {
	case containsInvalid(t), isBoolean(t):
	case t == NoValue:
		c.errorf(x, CodeType, "a law's body ends in a bool, not nothing")
	default:
		c.errorf(x, CodeType, "a law's body ends in a bool, not %s", t)
	}
}

// lawOpCall checks x when its callee is a bare name that resolves to an
// operation of the law around it (rule 4), and reports whether it did. The
// call has no receiver and charges nothing: an operation writes no
// capability row (interfaceType), so its Needs is empty.
func (c *checker) lawOpCall(x *syntax.CallExpr) (operand, bool) {
	id, ok := unparen(x.Fun).(*syntax.Ident)
	if !ok {
		return operand{}, false
	}
	m, ok := c.lookup(id.Name).(*Method)
	if !ok {
		return operand{}, false
	}
	c.recordUse(id, m)
	if law := c.fn.law; law != nil && law.Owner != nil && copiesOnly(law.Owner.Type) {
		c.errorf(id, CodeType, "%s needs a value: write x.%s(…)", m.Name, m.Name)
		return bad(x), true
	}
	fun := operand{mode: modeValue, typ: m.Sig, method: m}
	// The callee and each parenthesis around it have the operation's type.
	for e := x.Fun; ; {
		fun.expr = e
		c.record(e, fun)
		p, ok := e.(*syntax.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	call := c.callInfo(x)
	call.Kind, call.Op = CallLawOp, m
	return c.callSig(x, m.Sig, fun), true
}

// ties is, for each of params, the earlier parameters of an identical type
// (Law.Ties): a generated case repeats one of their values with
// probability 1/4 (the tie rule, runtime/testgen Stream.Tie). A parameter
// with a where neither ties nor is tied to, since a repeated value need
// not hold the other's predicate.
func (c *checker) ties(params []*Var, where []*Refinement) [][]int {
	var out [][]int
	for i, p := range params {
		var earlier []int
		if i >= len(where) || where[i] == nil {
			for j := range i {
				if (j >= len(where) || where[j] == nil) && !containsInvalid(p.Type) && c.identical(params[j].Type, p.Type) {
					earlier = append(earlier, j)
				}
			}
		}
		out = append(out, earlier)
	}
	if !slices.ContainsFunc(out, func(e []int) bool { return len(e) > 0 }) {
		return nil
	}
	return out
}

// The checks of a top-level law's pin and over clauses (types.md, Laws 16
// and 17), the Go route's twin of compiler/check/expr's pins.ergo and
// overs.ergo: the same refusals, with the same texts, at the same words.
// A member law's pin and over, and the needs clause of every law, stay
// refuseLawClauses' S108.

// lawclausesCheck checks the clauses of the top-level law law, inside its
// body check (its facts are the law's, so the evaluator reads them in the
// law's frame), after its parameters are typed. An over clause is checked
// first; a law with one takes no pin (the over check refuses it), so its
// pins are not typed.
func (c *checker) lawclausesCheck(law *Law) {
	d := law.Decl
	if law.Owner != nil || law.Machine != nil {
		return
	}
	if d.OverPos > 0 {
		c.lawclausesOver(law)
		return
	}
	if d.PinPos > 0 {
		c.lawclausesPins(law)
	}
}

// lawclausesScope runs check with a target of its own, named what, whose
// error and capability rows are empty (a pin case is pure, as a test's
// row is empty), in a frame that encloses the package directly: a pin's
// and a table's names are the package's, never the law's parameters.
func (c *checker) lawclausesScope(what string, check func()) {
	tg := &target{name: what, errors: newRow(), declUses: newRow(), resultKnown: true, isFunc: true}
	frame := newScope(c.pkg.Scope)
	frame.frame = true
	prev := c.fn
	c.fn = &funcCtx{t: tg, scope: frame}
	defer func() { c.fn = prev }()
	check()
}

// lawclausesPins types each pin case of law (pinsCheck): a sometimes law
// and a law with no parameter take no pin (S108 at the word); a case of
// another arity than the law's is S108 at the case and its values are
// typed with no expected type; each value of a case of the law's arity
// is typed as a call's argument of the parameter's type; a case whose
// text repeats an earlier case's is S108 at the later case.
func (c *checker) lawclausesPins(law *Law) {
	d := law.Decl
	name := law.Name
	if d.IsSometimes() {
		c.errorIn(d, d.PinPos, d.PinPos+3, CodeType, "a sometimes law takes no pin: law %s holds when one case holds, and a pin is a case it must hold for", name)
		return
	}
	n := len(law.Params)
	if n == 0 {
		c.errorIn(d, d.PinPos, d.PinPos+3, CodeType, "a law with no parameter takes no pin: law %s has no case to fix", name)
		return
	}
	var seen []string
	for i, cs := range d.Pins {
		m := len(cs.Elts)
		fits := m == n
		if !fits {
			c.errorf(cs, CodeType, "pin %d of law %s has %s; %s takes %d", i+1, name, lawclausesValues(m), name, n)
		}
		c.lawclausesScope(fmt.Sprintf("pin %d of law %s", i+1, name), func() {
			for j, v := range cs.Elts {
				if fits {
					pt := law.Params[j].Type
					op := c.valueExpr(v, pt)
					c.assign(&op, pt, "argument")
				} else {
					c.valueExpr(v, nil)
				}
			}
		})
		text := c.lawclausesCaseText(cs)
		earlier := -1
		for k, s := range seen {
			if s == text {
				earlier = k
				break
			}
		}
		if earlier >= 0 {
			c.errorf(cs, CodeType, "pin %d of law %s repeats pin %d", i+1, name, earlier+1)
		}
		seen = append(seen, text)
	}
}

// lawclausesValues is "1 value" or "n values".
func lawclausesValues(m int) string {
	if m == 1 {
		return "1 value"
	}
	return fmt.Sprintf("%d values", m)
}

// lawclausesCaseText is a case's tokens (syntax.TokenText) without a comma
// before its closing parenthesis: two cases are equal when their texts are
// (a comment or a line break does not tell them apart; 1 and 0x1 do).
func (c *checker) lawclausesCaseText(cs *syntax.TupleExpr) string {
	src := c.cur.syntax.Src
	if int(cs.End()) > len(src) || cs.Pos() < 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(syntax.TokenText(src[cs.Pos():cs.End()]), "\n"), "\n")
	if k := len(lines); k >= 2 && lines[k-2] == "," {
		lines = append(lines[:k-2], lines[k-1])
	}
	return strings.Join(lines, "\n")
}

// lawclausesOver checks the over clause of law (oversCheck): a sometimes
// law, a rewrite law and a law of other than one parameter take none
// (S108 at the word), nor does a law with a pin (S108 at the pin); the
// table names a let of this package whose value is a non-empty slice
// literal typed as a slice of the parameter's type (S108 at the table's
// name, or the message a let's value of another type gets); the source is
// not empty (S108 at it).
func (c *checker) lawclausesOver(law *Law) {
	d := law.Decl
	name := law.Name
	word := func(format string, args ...any) {
		c.errorIn(d, d.OverPos, d.OverPos+4, CodeType, format, args...)
	}
	if d.IsSometimes() {
		word("a sometimes law takes no over clause: law %s holds when one case holds, and an over law holds for every row of its table", name)
		return
	}
	if d.Rewrite != nil || d.Equation != nil {
		word("a rewrite law takes no over clause: law %s holds for every value of its parameters, not for the rows of a table", name)
		return
	}
	if n := len(law.Params); n != 1 {
		word("an over law takes one parameter, the row: law %s takes %d", name, n)
		return
	}
	if d.PinPos > 0 {
		c.errorIn(d, d.PinPos, d.PinPos+3, CodeType, "an over law takes no pin: law %s runs every row of its table, so the case is a row", name)
	}
	if tb := d.Table; tb != nil {
		c.lawclausesScope("the table of law "+name, func() { c.lawclausesTable(law, tb) })
	}
	if src := d.Source; src != nil && len(src.Value) <= 2 {
		c.errorf(src, CodeType, "the source of law %s is empty: say where its rows come from", name)
	}
}

// lawclausesTable checks the table tb of law (oversTable).
func (c *checker) lawclausesTable(law *Law, tb *syntax.Ident) {
	tn, name := tb.Name, law.Name
	want := &Slice{Elem: law.Params[0].Type}
	obj, declared := c.pkg.Scope.names[tn]
	if !declared {
		c.valueExpr(tb, nil)
		return
	}
	v, _ := obj.(*Var)
	var pv *pkgVar
	if v != nil {
		pv = c.pkgVarOf(v)
	}
	if pv == nil {
		c.errorf(tb, CodeType, "the table %s of law %s is not a let of this package", tn, name)
		return
	}
	var lit *syntax.CompositeLit
	if pv.group == nil && len(pv.spec.Names) == 1 && pv.idx < len(pv.spec.Values) {
		lit, _ = pv.spec.Values[pv.idx].(*syntax.CompositeLit)
	}
	if lit == nil {
		c.errorf(tb, CodeType, "the table %s of law %s is not a slice literal: its rows are written in the let, []V{…}", tn, name)
		return
	}
	before := len(c.diags)
	op := c.valueExpr(tb, want)
	c.assign(&op, want, "the table of law "+name)
	if len(c.diags) == before && len(lit.Elts) == 0 {
		c.errorf(tb, CodeType, "the table %s of law %s has no row: an over law runs every row, and an empty table decides nothing", tn, name)
	}
}
