package lower

import (
	"fmt"
	"math/big"
	"path"
	"slices"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketch/testplan"
)

// Test mode (196l; check-v1 spec D-E4, ledger row C20). A test is lowered
// only by LowerTests, a separate build of the same checked unit:
//
//  1. Lower, the run build, emits no Go for a test: decl skips every test
//     declaration and nameTests reserves nothing, so no Go line of the run
//     build comes from a test body (TestRunBuildOmitsTests proves it on the
//     emitted Go, by its //line directives). An assert outside a test body
//     is refused by the checker (S108), so the run build never meets one.
//  2. LowerTests lowers the whole package as the run build does, plus one Go
//     function per test, `func ergoTestName(env *Env, params...) error`,
//     and replaces the entry: Go's main reads --seed N (1 by default) and
//     runs every test in source order inside the program's root task
//     (v1.Main), after the package initializer.
//  3. An example test runs once. A property whose parameters can all be
//     listed runs once for each combination of values and is reported
//     proved, by the rule of laws (listedTest, lawcases.go); any other
//     property runs 100 cases, each with arguments a generator derived
//     from its parameter types draws (testGen). A case fails when an assert in it fails, wherever the
//     assert is (a with body, a function literal, a task it starts), or
//     when a typed failure escapes the body. A failure prints
//     `FAIL Name (case K of 100, seed S: x = …): …` and the run goes on; a
//     defect prints its FAIL line and stops the run with the runtime's own
//     report (exit 2). The run ends with `PASS (N tests)`, or with
//     `FAIL (K of N tests)` and exit status 1.
//
// An assert lowers to `if !(cond) { testkit.AssertFail(pos, text) }`, which
// panics with the failed assert; a comparison whose operands have literals
// binds each operand once and adds them to the text (assertCompare). The frames the panic crosses (a with
// scope, an exit action, a task boundary) record it as a defect of the
// exit they carry on, beside whatever else ended them. The case reads that
// exit through the runtime (v1.Capture), never a record of what happened
// on the way: it fails when every reason is a failed assert or a typed
// failure, and otherwise raises the exit again whole (v1.Raise), so a
// defect, one an exit action raised after an assert included, keeps its
// stack for the runtime's report and stops the run (E3a M3).
//
// Prior art: Go's test binary is a separate build with a generated main
// that calls each TestX and stops at a panic; Elixir's ExUnit and Gleam's
// gleeunit run test functions the build of the program never contains.
// QuickCheck and Hypothesis derive a sized generator from the type and
// print the seed and the failing arguments; Elixir's StreamData and Gleam's
// qcheck shrink as well. This runner shrinks as Hypothesis and Go's rapid
// do (L10): on the recorded draws, not per type, so every generated type
// shrinks with no shrinker of its own ($Prop, v1.ShrinkTape).

// testCases is the number of cases a property runs.
const testCases = testplan.Cases

// testDepth is the size a property's arguments start with: each record,
// tuple, union, slice or Map level lowers it by one, and at zero a slice
// and a Map are empty and a union takes its smallest variant.
const testDepth = testplan.Depth

// testLowering is the test build's state; the run build has none.
type testLowering struct {
	gens map[pkgKey]bool // generator functions emitted
	lits map[pkgKey]bool // argument literal functions emitted (literal.go)
	keys map[pkgKey]bool // state key functions emitted (machinelaws.go)
	// law is the law whose body is being lowered, nil outside one: a bare
	// operation call in it (CallLawOp) calls its operation type's
	// capability, which the run binds to the provider under test.
	law *check.Law
	// lawOwn is the Go parameter that holds the provider under test in a
	// law of a generic operation type, whose bare operation calls call it;
	// "" in any other law.
	lawOwn string
	// lawPkgs are the imported packages whose laws the build lowers
	// (owners.go, viewOf), set on first use.
	lawPkgs map[*check.Package]bool
	// instances are the unit's site instances of rewrite laws.
	instances []RewriteInstance
	// posts are the unit's post laws that run from drawn reached states
	// (Unit.Posts, postRun).
	posts []*check.Law
}

// LowerTests lowers the checked unit to the Go module of its test binary:
// the package as Lower lowers it, each test as a Go function, and a main
// that runs the tests (see Test mode). It takes the unit Lower takes.
func LowerTests(u Unit) ([]File, error) {
	if err := u.Validate(); err != nil {
		return nil, err
	}
	l := newTestLowerer(u)
	code, err := l.program()
	if err != nil {
		return nil, err
	}
	return append(moduleFiles(u.Go, code), l.assetFiles()...), nil
}

// newTestLowerer is the lowerer of u's test binary.
func newTestLowerer(u Unit) *lowerer {
	return newBuildLowerer(u, &testLowering{gens: map[pkgKey]bool{}, lits: map[pkgKey]bool{}, instances: u.Instances, posts: u.Posts})
}

// testHelpers are the test build's package-scope names in main: key and
// preferred name, in the order the naming pass reserves them. The harness
// itself is the runtime package testkit (FT13), which every test binary of
// a store shares, so main declares none of it.
var testHelpers = []struct{ key, base string }{
	{"fmt", "fmt"}, {"os", "os"}, {"sort", "sort"}, {"strconv", "strconv"}, {"strings", "strings"},
	{"Tests", "ergoTests"}, {"explore", "explore"}, {"testgen", "testgen"}, {"testkit", "testkit"},
}

// testkitNames are the harness's entities, each by its name in testkit.
var testkitNames = []string{
	"Assertion", "AssertFail", "AssertDiff", "Refuted", "Case", "Asserted", "Where",
	"Rand", "NewRand", "GenSlice", "GenMap", "GenIn", "GenStrLen", "GenSliceLen",
	"LitFloat", "LitComplex", "LitDuration", "LitEntries",
	"Seed", "Only", "Want", "Try", "Prop", "Receipt", "Record", "RecordSearch", "WriteReceipt", "JSON",
	"Graph", "Node", "Explore", "Signals", "Block", "ExploreAll", "ExploreRuns", "Trace", "Refute",
	"States", "Verdict", "Program", "Goal", "Witness", "Broken", "Flag", "Source", "Replay",
}

// helper is the Go name of the test build's entity key: a name of main, or
// a harness entity qualified by testkit's import name.
func (l *lowerer) helper(key string) string {
	for _, h := range testHelpers {
		if h.key == key {
			return l.pkgName(pkgKey{"test helper", key}, h.base)
		}
	}
	if slices.Contains(testkitNames, key) {
		return l.helper("testkit") + "." + key
	}
	panic("lower: unknown test helper " + key)
}

// nameTests reserves the test build's package names: the harness, each
// test's function, and the generator and the argument literal function of
// each type a property's parameters reach. The run build reserves none
// (rule 1).
func (l *lowerer) nameTests() {
	if l.tests == nil {
		return
	}
	for _, h := range testHelpers {
		l.helper(h.key)
	}
	reserveLit := func(t check.Type) {
		l.litTypes(t, map[string]bool{}, func(t check.Type) {
			key, base, _ := l.litKey(t)
			l.pkgName(key, base)
		})
	}
	reserveGen := func(t check.Type) {
		l.genNamed(t, map[check.Type]bool{}, func(n *check.Named) { l.genName(n) })
		reserveLit(t)
	}
	for _, r := range l.runLaws() {
		l.lawFunc(r.Law)
		if r.Law.Rewrite != nil {
			l.rewriteSide(r.Law, false)
			l.rewriteSide(r.Law, true)
			for _, side := range [][]check.RewriteCall{r.Law.Rewrite.Lhs, r.Law.Rewrite.Rhs} {
				for _, call := range side {
					for _, t := range call.Op.Sig.Results {
						if l.keyWhy(t) == "" {
							l.keyTypes(t, map[string]bool{}, func(t check.Type) {
								key, base, _ := l.keyName(t)
								l.pkgName(key, base)
							})
						} else {
							reserveLit(t)
						}
					}
				}
			}
			if r.Law.Rewrite.Guard != nil {
				l.rewriteGuard(r.Law)
			}
		}
	}
	// The key functions of the states of the machines whose reachability
	// laws run (machinelaws.go, State keys).
	for _, r := range l.runLaws() {
		if r.Law.Rewrite != nil {
			for _, bd := range r.Bindings {
				if len(bd) == 1 && bd[0].Value && l.keyWhy(bd[0].Type) == "" {
					reserveLit(bd[0].Type)
					l.keyTypes(bd[0].Type, map[string]bool{}, func(t check.Type) {
						reserveLit(t)
						key, base, _ := l.keyName(t)
						l.pkgName(key, base)
					})
				}
			}
		}
		if law := r.Law; lawLowered(r) && law.Machine != nil && law.Decl.Reach != nil {
			state := law.Machine.Type.(*check.Named).Underlying().(*check.MachineType).State
			if l.keyWhy(state) == "" {
				l.keyTypes(state, map[string]bool{}, func(t check.Type) {
					key, base, _ := l.keyName(t)
					l.pkgName(key, base)
				})
			}
		}
	}
	// Each base (ergoLaw, ergoGen, ergoLit) is its own, so the order of
	// the law functions and the generators decides no name.
	l.genRoots(reserveGen)
	for _, t := range l.runTests() {
		l.testFunc(t)
		// The literal functions of the operands a failed assert shows.
		syntax.Inspect(t.Decl, func(n syntax.Node) bool {
			if a, ok := n.(*syntax.AssertStmt); ok {
				if _, lt, rt, shown := l.assertShown(a.X); shown {
					reserveLit(lt)
					reserveLit(rt)
				}
			}
			return true
		})
	}
}

// genRoots calls f on each type the test build generates a value of: the
// parameters of each law run that are not slots, each provider (or its
// constructor's parameters) and each property's parameters.
func (l *lowerer) genRoots(f func(check.Type)) {
	for _, r := range l.runLaws() {
		law := r.Law
		if !lawLowered(r) {
			continue
		}
		// A law of a generic operation type draws its parameters at each
		// provider's instance (lawRuns), not at its own type parameters.
		generic := lawGenericOwner(law) != nil
		for i, v := range law.Params {
			if !lawSlotParam(law, i) && !generic {
				f(v.Type)
			}
		}
		if law.Rewrite != nil {
			// A rewrite law (rewritelaw.go) draws its steps' arguments.
			for _, m := range law.Rewrite.Steps {
				for _, p := range m.Sig.Params {
					f(p.Type)
				}
			}
		}
		if law.Decl.Reach != nil {
			// A machine's reachability law (MU6) generates its signals.
			for _, t := range l.reachTypes(law) {
				f(t)
			}
		}
		for _, b := range r.Bindings {
			if bindingUnrun(b) != "" {
				continue
			}
			if generic {
				for i, t := range b[0].Params {
					if !lawSlotParam(law, i) {
						f(t)
					}
				}
			}
			for _, p := range b {
				if p.Ctor != nil {
					for _, v := range p.Ctor.Sig.Params {
						f(v.Type)
					}
				} else {
					f(p.Type)
				}
			}
		}
	}
	for _, t := range l.runTests() {
		for _, v := range t.Params {
			f(v.Type)
		}
	}
}

// testImports are the import lines the test build adds; the harness uses
// each of them.
func (l *lowerer) testImports() []string {
	if l.tests == nil {
		return nil
	}
	var out []string
	for _, p := range []string{"fmt", "os", "sort", "strconv", "strings"} {
		out = append(out, l.helper(p)+" "+strconv.Quote(p))
	}
	out = append(out, l.helper("explore")+" "+strconv.Quote(runtimeModule+"/runtime/explore"))
	out = append(out, l.helper("testgen")+" "+strconv.Quote(runtimeModule+"/runtime/testgen"))
	out = append(out, l.helper("testkit")+" "+strconv.Quote(runtimeModule+"/runtime/testkit"))
	return out
}

// runTests are the tests the test build runs: the root package's only. An
// imported package's tests belong to that package's own test build, as Go's
// go test runs the tests of the package it names, not of its imports.
// They are in canonical order (canon.go), so the runner, the names and the
// report do not depend on the order the checker met the files.
func (l *lowerer) runTests() []*check.Test {
	return l.canon.tests(l.pkg)
}

func (l *lowerer) testFunc(t *check.Test) string {
	return l.pkgName(pkgKey{"test", t}, "ergoTest"+t.Name)
}

// runLaws are the laws the test build reports: the root package's law
// runs (check.Package.LawRuns), its own laws and the laws of its imports
// bound to providers it is the least package to see, in canonical order,
// as runTests are its tests (Laws). A law that does not run (Law.Unrun) is
// reported as skipped and has no body in the build.
func (l *lowerer) runLaws() []check.LawRun {
	return l.canon.lawRuns(l.pkg)
}

// lawLowered reports whether the build lowers the run's law: it runs and
// has a binding whose providers all run.
func lawLowered(r check.LawRun) bool {
	if r.Law.Unrun != "" {
		return false
	}
	for _, b := range r.Bindings {
		if bindingUnrun(b) == "" {
			return true
		}
	}
	for _, lc := range r.Contexts {
		if lc.Unrun == "" {
			return true
		}
	}
	return false
}

// lawContexts are the contexts the test build runs laws under
// (LawRun.Contexts), in the runs' order; none in a run build.
func (l *lowerer) lawContexts() []check.LawContext {
	if l.tests == nil {
		return nil
	}
	var out []check.LawContext
	for _, r := range l.runLaws() {
		if r.Law.Unrun != "" {
			continue
		}
		for _, lc := range r.Contexts {
			if lc.Unrun == "" {
				out = append(out, lc)
			}
		}
	}
	return out
}

// bindingUnrun is why a binding does not run: its first provider's, "" when
// every provider runs.
func bindingUnrun(b []check.LawProvider) string {
	for _, p := range b {
		if p.Unrun != "" {
			return p.Unrun
		}
	}
	return ""
}

// lawTitle is the name a law's report uses: Name at top level, Type.Name
// for a member law, each with its package's name before it when the law
// is of another package than the one under test.
func (l *lowerer) lawTitle(law *check.Law) string {
	return law.Title(l.pkg)
}

// providerTitle is the name a report gives a provider: its type's name,
// with its package's name before it when it is of another package than
// the one under test.
func (l *lowerer) providerTitle(p check.LawProvider) string {
	if pkg := p.Type.Obj.Pkg; pkg != nil && pkg != l.pkg {
		return pkg.Name + "." + p.Type.Obj.Name
	}
	return p.Type.Obj.Name
}

// bindingLabel is the report's name of a run of law with the binding b:
// `law T.L for P` for a member law's owner, then `with x = P` for each
// parameter of an operation type.
func (l *lowerer) bindingLabel(law *check.Law, b []check.LawProvider) string {
	label := "law " + l.lawTitle(law)
	var with []string
	for k, s := range law.Slots {
		if s.Param < 0 {
			label += " for " + l.providerTitle(b[k])
			continue
		}
		with = append(with, law.Params[s.Param].Name+" = "+l.providerTitle(b[k]))
	}
	if len(with) > 0 {
		label += " with " + strings.Join(with, ", ")
	}
	return label
}

func (l *lowerer) lawFunc(law *check.Law) string {
	base := "ergoLaw" + law.Name
	switch {
	case law.Owner != nil:
		base = "ergoLaw" + law.Owner.Name + law.Name
	case law.Machine != nil:
		base = "ergoLaw" + law.Machine.Name + law.Name
	}
	return l.pkgName(pkgKey{"law", law}, base)
}

// lawFrame is the frame of a law's Go function, a member law's or a
// rewrite law's side (rewritelaw.go): fallible, polling as the checker
// placed the law's polls.
func lawFrame(info *check.Info, d *syntax.LawDecl, result check.Type) *frame {
	return newFrame(result, true, framePolls(info, d))
}

// lawDecl lowers a law that runs to a Go function of its body in the test
// build (Laws): `func ergoLawName(env *Env, params...) (bool, error)`. Its
// result is the law's tail, or a returned value; what escapes it is its
// error. A member law's bare operation calls read the capability of its
// operation type from env, which the run binds to the provider under test.
// A rewrite law lowers to its sides instead (rewriteDecl).
func (l *lowerer) lawDecl(law *check.Law) {
	if law.Rewrite != nil {
		l.rewriteDecl(law)
		return
	}
	d := law.Decl
	l.tests.law = law
	defer func() { l.tests.law = nil }()
	// A law of an imported package is lowered within its file, reading its
	// package's Info, as that package's functions are (sources.go); a law
	// of std, as a std body is: with no line directive (decls.go).
	defer l.leave(l.enter(d.Name, law.Pkg))
	sourced := l.isSourced(law.Pkg)
	if !sourced {
		l.info = law.Pkg.Info
	}
	l.bodies++
	scope := newNamer(l.names)
	fc := newFuncCtx(l, scope, sourced)
	fc.site = d
	fc.owner = "law " + l.lawTitle(law)
	if sourced {
		l.recordDecl(fc.owner, d)
	}
	fc.env = scope.alloc("env")
	parts := []string{fc.env + " *" + l.env()}
	tparams := ""
	if own := lawGenericOwner(law); own != nil {
		// A law of a generic operation type is a Go generic function in
		// the type's parameters (types.md, Generics 5), and takes the
		// provider under test after the environment: its instance is no
		// environment field, since the law's own type names T (Laws 10).
		var names map[*check.TypeParam]string
		tparams, names = l.typeParams(own.TParams, scope, d)
		fc.params = names
		args := make([]string, len(own.TParams))
		for i, tp := range own.TParams {
			args[i] = names[tp]
		}
		l.tests.lawOwn = scope.alloc("own")
		parts = append(parts, l.tests.lawOwn+" "+fc.goType(own)+"["+strings.Join(args, ", ")+"]")
		defer func() { l.tests.lawOwn = "" }()
	}
	result := check.Type(check.Typ[check.Bool])
	fc.frame = lawFrame(l.info, d, result)
	fc.frame.law = true
	for _, v := range law.Params {
		if v.Name == "_" {
			parts = append(parts, scope.alloc("_p")+" "+fc.goType(v.Type))
			continue
		}
		n := scope.alloc(v.Name)
		fc.locals[v] = n
		parts = append(parts, n+" "+fc.goType(v.Type))
	}
	head := "func " + l.lawFunc(law) + tparams + "(" + strings.Join(parts, ", ") + ")"
	frameErr := ""
	needsFrame := l.bodyNeedsFrame(d.Body.List)
	if needsFrame {
		frameErr = scope.alloc("err")
		head += fc.namedResults(result, frameErr)
	} else {
		head += fc.resultList(result, true)
	}
	fc.depth = 1
	if needsFrame {
		fc.site = d
		fc.openFrame(frameErr)
	}
	fc.entryPoll(l.info, d)
	fc.body(d.Body.List)
	if sourced {
		l.user.WriteString(l.directive(d))
	}
	l.user.WriteString(head + " {\n")
	l.user.WriteString(fc.out.String())
	l.user.WriteString("}\n\n")
}

// testOf is the checked test of the declaration d.
func (l *lowerer) testOf(d *syntax.TestDecl) *check.Test {
	for _, t := range l.runTests() {
		if t.Decl == d {
			return t
		}
	}
	ice(d, "the test %s has no Tests entry", d.Name.Name)
	return nil
}

// testDecl lowers a test declaration: nothing in the run build (rule 1), a
// Go function of the test body in the test build. The body is a failure
// target, so the function returns what escapes it.
func (l *lowerer) testDecl(d *syntax.TestDecl) {
	if l.tests == nil {
		return
	}
	t := l.testOf(d)
	l.bodies++
	scope := newNamer(l.names)
	fc := newFuncCtx(l, scope, true)
	fc.site = d
	fc.owner = "test " + t.Name
	l.recordDecl(fc.owner, d)
	fc.env = scope.alloc("env")
	parts := []string{fc.env + " *" + l.env()}
	fc.frame = newFrame(nil, true, framePolls(l.info, d))
	for _, v := range t.Params {
		if v.Name == "_" {
			parts = append(parts, scope.alloc("_p")+" "+fc.goType(v.Type))
			continue
		}
		n := scope.alloc(v.Name)
		fc.locals[v] = n
		parts = append(parts, n+" "+fc.goType(v.Type))
	}
	head := "func " + l.testFunc(t) + "(" + strings.Join(parts, ", ") + ")"
	frameErr := ""
	needsFrame := l.bodyNeedsFrame(d.Body.List)
	if needsFrame {
		frameErr = scope.alloc("err")
		head += fc.namedResults(nil, frameErr)
	} else {
		head += fc.resultList(nil, true)
	}
	l.user.WriteString(l.directive(d))
	l.user.WriteString(head + " {\n")
	fc.depth = 1
	if needsFrame {
		fc.site = d
		fc.openFrame(frameErr)
	}
	fc.entryPoll(l.info, d)
	l.analyzeValues(d, l.info)
	fc.body(d.Body.List)
	l.user.WriteString(fc.out.String())
	l.user.WriteString("}\n\n")
}

// assert lowers `assert cond` in the test build. The run build never meets
// one: the checker refuses an assert outside a test or law body (S108), and
// the run build lowers no test body.
func (fc *funcCtx) assert(s *syntax.AssertStmt) {
	if fc.l.tests == nil {
		ice(s, "an assert reached the run build, which lowers no test or law body")
	}
	i, _, _, _ := fc.l.at(s.X, s.X.Pos())
	text := strconv.Quote(fc.l.srcs[i].text[s.X.Pos():s.X.End()])
	var cond string
	if x, lt, rt, ok := fc.l.assertShown(s.X); ok {
		// A try that starts the assert covers the whole comparison: its
		// operands are lowered under it, as (try a) == b lowers a (q105).
		inTry := tried(s.X) != s.X
		if inTry {
			fc.tries++
		}
		cond, text = fc.assertCompare(x, lt, rt, text)
		if inTry {
			fc.tries--
		}
	} else {
		cond = fc.value(s.X)
	}
	fc.line("if !(" + cond + ") {")
	fc.line("\t" + fc.l.helper("AssertFail") + "(" + strconv.Quote(fc.l.siteText(s)) + ", " + text + ")")
	fc.line("}")
}

// assertCompare lowers the comparison x of an assert whose operands the
// report shows (assertShown): each operand is evaluated once, left to right,
// into a temporary (a constant stays inline), the comparison is binaryOf of
// those, and the failure text is the source text, then `: left L, right R`,
// each operand an Ergo literal of its type (literal.go, the property
// printer). Two strings, either of more than one line, add a line diff
// ($AssertDiff). The text is built only when the assert fails.
func (fc *funcCtx) assertCompare(x *syntax.BinaryExpr, lt, rt check.Type, text string) (cond, failure string) {
	operands := []syntax.Expr{x.X, x.Y}
	parts := fc.operands(operands, false)
	for k, e := range operands {
		if !fc.isConst(e) {
			parts[k] = fc.spill(parts[k])
		}
	}
	l := fc.l
	failure = text + " + " + strconv.Quote(": left ") + " + " + l.litExpr(lt, parts[0], x) + " + " + strconv.Quote(", right ") + " + " + l.litExpr(rt, parts[1], x)
	if isStringLike(lt) && isStringLike(rt) {
		failure += " + " + l.helper("AssertDiff") + "(string(" + parts[0] + "), string(" + parts[1] + "))"
	}
	return fc.binaryOf(x, parts), failure
}

// isStringLike reports string or a defined type over it.
func isStringLike(t check.Type) bool {
	if n, ok := t.(*check.Named); ok {
		t = n.Underlying()
	}
	return isBasic(t, check.String)
}

// assertShown reports whether a failed assert of x shows its operands: x is
// a comparison (==, !=, <, <=, >, >=), not of two constants, whose operand
// types both have an argument literal (printable). It returns the
// comparison and the operand types. The naming pass (nameTests) and the
// lowering (assert) ask it the same question. A try that starts x is
// looked through (tried): try a == b shows a and b as (try a) == b does.
func (l *lowerer) assertShown(x syntax.Expr) (*syntax.BinaryExpr, check.Type, check.Type, bool) {
	b, ok := unparen(tried(x)).(*syntax.BinaryExpr)
	if !ok {
		return nil, nil, nil, false
	}
	switch b.Op.String() {
	case "==", "!=", "<", "<=", ">", ">=":
	default:
		return nil, nil, nil, false
	}
	_, lc := l.info.Values[b.X]
	_, rc := l.info.Values[b.Y]
	lt, lok := l.typedExpr(b.X)
	rt, rok := l.typedExpr(b.Y)
	if (lc && rc) || !lok || !rok || !l.printable(lt, map[*check.Named]bool{}) || !l.printable(rt, map[*check.Named]bool{}) {
		return nil, nil, nil, false
	}
	return b, lt, rt, true
}

// typedExpr is x's checked type, through parentheses.
func (l *lowerer) typedExpr(x syntax.Expr) (check.Type, bool) {
	for {
		if t, ok := l.info.Types[x]; ok {
			return t, true
		}
		p, isParen := x.(*syntax.ParenExpr)
		if !isParen {
			return nil, false
		}
		x = p.X
	}
}

// printable reports a type that has an argument literal (litExpr): a basic
// type; a slice, Map or tuple of printable types; or a record, union or
// defined type of the package under test over printable types. A type of
// another package, of std or of the prelude, an operation type, a function,
// a borrow and a machine have none here, so their asserts show only the
// source text, as before.
func (l *lowerer) printable(t check.Type, seen map[*check.Named]bool) bool {
	switch u := t.(type) {
	case *check.Basic:
		return true
	case *check.Slice:
		return l.printable(u.Elem, seen)
	case *check.Map:
		return l.printable(u.Key, seen) && l.printable(u.Elem, seen)
	case *check.Tuple:
		for _, e := range u.Types {
			if !l.printable(e, seen) {
				return false
			}
		}
		return true
	case *check.Union:
		// A row value prints as its member (q47).
		for _, v := range u.Variants {
			if !l.printable(v, seen) {
				return false
			}
		}
		return len(u.Variants) > 0
	case *check.Named:
		if seen[u] {
			return true
		}
		seen[u] = true
		if u.Obj.Pkg != l.pkg {
			return false
		}
		switch under := u.Underlying().(type) {
		case *check.Struct:
			for _, f := range under.Fields {
				if !l.printable(f.Type, seen) {
					return false
				}
			}
			return true
		case *check.Union:
			for _, v := range under.Variants {
				if !l.printable(v, seen) {
					return false
				}
			}
			return true
		case *check.Basic, *check.Slice, *check.Map, *check.Tuple:
			return l.printable(under, seen)
		}
	}
	return false
}

// siteText is the position of the node n as a report names it:
// file:line:column, the file, the one that holds n (locate). A program's
// file is named by its base name; a std body's node, which no source of
// the program holds, by its std path (std/maps/maps.ergo), as noCase names
// it: the prelude's Unreachable called from std code (fs5, batch 12), and a
// law of std (law-xpkg).
func (l *lowerer) siteText(n syntax.Node) string {
	file, line, column := l.locate(n, n.Pos())
	if _, ok := l.sourceOf(n); ok {
		file = path.Base(strings.ReplaceAll(file, "\\", "/"))
	}
	return file + ":" + strconv.Itoa(line) + ":" + strconv.Itoa(column)
}

// testEntry writes the test build's Go main and harness (Test mode, rule 2).
func (l *lowerer) testEntry(b *strings.Builder) {
	rt := l.rt()
	locals := newNamer(l.names)
	seed := locals.alloc("seed")
	b.WriteString("func main() {\n")
	b.WriteString("\t" + seed + " := " + l.helper("Seed") + "()\n")
	b.WriteString("\t" + rt + ".Main(" + l.rootTask(locals, "error", nil, func(env string) string {
		s := l.initSlot(env)
		return s + "\t\treturn " + l.helper("Tests") + "(" + env + ", " + seed + ")\n"
	}) + ")\n}\n\n")
	for _, r := range l.runLaws() {
		if lawLowered(r) && r.Law.Decl.Reach == nil {
			l.lawDecl(r.Law)
		}
	}
	b.WriteString(l.testRunner())
	b.WriteString(l.harness())
}

// testRunnerHead is the runner's declared header. It is apart from
// testRunner so that the runner's closures, which take no Env and capture
// the runner's, are written by a function that never names the Env type:
// only envClosure writes a closure that takes one.
func (l *lowerer) testRunnerHead(env, seed string) string {
	return "func " + l.helper("Tests") + "(" + env + " *" + l.env() + ", " + seed + " uint64) error {\n"
}

// testRunner is the Go function that runs every test in source order, or
// the one test or law that --run names ($Seed reads it, $Want selects): a
// test by its name, a law by the title its report prints (Name, Type.Name,
// with another package's name before it), every run of that law. A name
// that no test or law of the build has is a usage error (exit 2) that runs
// nothing. The summary counts the runs that ran.
func (l *lowerer) testRunner() string {
	scope := newNamer(l.names)
	env, seed, failed, total := scope.alloc("env"), scope.alloc("seed"), scope.alloc("failed"), scope.alloc("total")
	fmtPkg, want := l.helper("fmt"), l.helper("Want")
	var b strings.Builder
	b.WriteString("// " + l.helper("Tests") + " runs every test in source order (196l).\n")
	b.WriteString(l.testRunnerHead(env, seed))
	// An explored worker runs the tests once per schedule in one process,
	// so each run starts its receipt empty: it holds each law run once.
	b.WriteString("\t" + l.helper("Receipt") + ".Laws = nil\n")
	tests := l.runTests()
	// --run NAME (X8) selects one test or law by name ($Want); a name that
	// no test or law of the build has is a usage error that runs nothing.
	var names []string
	named := map[string]bool{}
	for _, t := range tests {
		if !named[t.Name] {
			named[t.Name] = true
			names = append(names, t.Name)
		}
	}
	for _, r := range l.runLaws() {
		if title := l.lawTitle(r.Law); !named[title] {
			named[title] = true
			names = append(names, title)
		}
	}
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = strconv.Quote(n)
	}
	b.WriteString("\tswitch " + l.helper("Only") + " {\n\tcase " + strings.Join(append([]string{`""`}, quoted...), ", ") + ":\n\tdefault:\n")
	b.WriteString("\t\t" + fmtPkg + ".Fprintln(" + l.helper("os") + ".Stderr, " + strconv.Quote("usage: --run NAME: no test or law is named ") + " + " + l.helper("strconv") + ".Quote(" + l.helper("Only") + ") + " + strconv.Quote("; the names: "+strings.Join(names, ", ")) + ")\n")
	b.WriteString("\t\t" + l.helper("os") + ".Exit(2)\n\t}\n")
	// --law NAME runs only the law of that title (lawTitle), and no test;
	// --skip-law NAME runs every test and law but that one, and prints its
	// skip line. The total and the skips count what runs.
	pick, picked, skip, matched, skips := scope.alloc("pick"), scope.alloc("picked"), scope.alloc("skip"), scope.alloc("matched"), scope.alloc("skips")
	flag := l.helper("Flag")
	b.WriteString("\t" + pick + ", " + picked + " := " + flag + "(\"law\")\n")
	b.WriteString("\t" + skip + ", _ := " + flag + "(\"skip-law\")\n")
	b.WriteString("\t" + failed + ", " + total + ", " + skips + ", " + matched + " := 0, 0, 0, false\n")
	b.WriteString("\t_ = " + skip + "\n")
	b.WriteString("\tif !" + picked + " {\n")
	for _, t := range tests {
		b.WriteString("\tif " + want + "(" + strconv.Quote(t.Name) + ") {\n\t" + total + "++\n")
		l.testRun(&b, t, scope, env, seed, failed)
		b.WriteString("\t}\n")
	}
	b.WriteString("\t}\n")
	for _, law := range l.runLaws() {
		title := strconv.Quote(l.lawTitle(law.Law))
		runs, skipped := lawCounts(law)
		b.WriteString("\tif (!" + picked + " || " + pick + " == " + title + ") && " + want + "(" + title + ") {\n")
		b.WriteString("\t" + matched + " = true\n")
		b.WriteString("\tif " + skip + " == " + title + " {\n")
		b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("skip law "+l.lawTitle(law.Law)+": --skip-law") + ")\n")
		b.WriteString("\t" + skips + "++\n")
		b.WriteString("\t" + l.helper("Record") + "(" + strconv.Quote("law "+l.lawTitle(law.Law)) + ", nil, \"--skip-law\")\n")
		b.WriteString("\t} else {\n")
		b.WriteString("\t" + total + ", " + skips + " = " + total + " + " + strconv.Itoa(runs) + ", " + skips + " + " + strconv.Itoa(skipped) + "\n")
		l.lawRuns(&b, law, scope, env, seed, failed)
		b.WriteString("\t}\n\t}\n")
	}
	werr := scope.alloc("err")
	b.WriteString("\tif " + werr + " := " + l.helper("WriteReceipt") + "(" + seed + "); " + werr + " != nil {\n\t\treturn " + werr + "\n\t}\n")
	// A skip is never silent (fs4): each prints its skip line, and the
	// summary counts them.
	conv, shown := l.helper("strconv"), scope.alloc("shown")
	b.WriteString("\tif " + picked + " && !" + matched + " {\n")
	b.WriteString("\t\t" + fmtPkg + ".Println(\"FAIL no law \" + " + pick + " + \" in this package (--law)\")\n")
	b.WriteString("\t\treturn " + fmtPkg + ".Errorf(\"no law %s\", " + pick + ")\n\t}\n")
	b.WriteString("\t" + shown + " := \"\"\n")
	b.WriteString("\tif " + skips + " > 0 {\n\t\t" + shown + " = \", \" + " + conv + ".Itoa(" + skips + ") + \" skipped\"\n\t}\n")
	b.WriteString("\tif " + failed + " > 0 {\n")
	b.WriteString("\t\t" + fmtPkg + ".Printf(\"FAIL (%d of %d tests%s)\\n\", " + failed + ", " + total + ", " + shown + ")\n")
	b.WriteString("\t\treturn " + fmtPkg + ".Errorf(\"%d of %d tests failed\", " + failed + ", " + total + ")\n\t}\n")
	b.WriteString("\t" + fmtPkg + ".Printf(\"PASS (%d tests%s)\\n\", " + total + ", " + shown + ")\n")
	b.WriteString("\treturn nil\n}\n\n")
	return b.String()
}

// testRun writes the run of one test into the runner b: an example test
// once, a property over every listed value or over testCases generated
// cases.
func (l *lowerer) testRun(b *strings.Builder, t *check.Test, scope *namer, env, seed, failed string) {
	fmtPkg, run := l.helper("fmt"), l.helper("Case")
	{
		// The case runner takes the test's name, and its declaration's
		// site, which a typed failure that escapes the body names.
		name := strconv.Quote(t.Name) + ", " + strconv.Quote(l.siteText(t.Decl))
		if len(t.Params) == 0 {
			b.WriteString("\tif " + run + "(" + taskOf(env) + ", " + name + ", nil, func() error { return " + l.testFunc(t) + "(" + env + ") }) {\n")
			b.WriteString("\t\t" + fmtPkg + ".Println(" + strconv.Quote("ok "+t.Name) + ")\n")
			b.WriteString("\t} else {\n\t\t" + failed + "++\n\t}\n")
			return
		}
		// A property follows the rule of laws (Listed laws): when its
		// parameters can all be listed, it takes each value once and is
		// proved; else it draws testCases generated cases.
		if l.listedTest(b, t, scope, env, failed) {
			return
		}
		inner := newNamer(scope)
		r, ok, i := inner.alloc("r"), inner.alloc("ok"), inner.alloc("i")
		b.WriteString("\t{\n")
		b.WriteString("\t\t" + r + " := " + l.helper("NewRand") + "(" + seed + ", " + strconv.Quote(t.Name) + ")\n")
		b.WriteString("\t\t" + r + ".Env = " + env + "\n")
		b.WriteString("\t\t" + ok + " := true\n")
		b.WriteString("\t\tfor " + i + " := 1; " + ok + " && " + i + " <= " + strconv.Itoa(testCases) + "; " + i + "++ {\n")
		// The case's size grows with its number (QuickCheck's sized):
		// case i draws collections of up to i/4 elements at the top.
		b.WriteString("\t\t\t" + r + ".Start(" + i + ")\n")
		b.WriteString("\t\t\t" + ok + " = " + l.helper("Prop") + "(" + taskOf(env) + ", " + name + ", " + r + ", func() (func() string, func() error) {\n")
		args := []string{env}
		conv := l.helper("strconv")
		// The case's report: its number, the seed, the size and each
		// argument as an Ergo literal of its type (literal.go), written
		// only when it fails.
		shown := []string{strconv.Quote("case "), conv + ".Itoa(" + i + ")", strconv.Quote(" of " + strconv.Itoa(testCases) + ", seed "), conv + ".FormatUint(" + seed + ", 10)", strconv.Quote(", size "), conv + ".Itoa(" + i + " / 4)"}
		for k, v := range testplan.Test(t).Inputs {
			base := v.Name
			if base == "_" {
				base = "arg"
			}
			a := inner.alloc(base)
			b.WriteString("\t\t\t" + a + " := " + l.genExpr(v.Type, r, strconv.Itoa(testDepth), inner, t.Decl) + "\n")
			args = append(args, a)
			sep := ", "
			if k == 0 {
				sep = ": "
			}
			shown = append(shown, strconv.Quote(sep+v.Name+" = "), l.litExpr(v.Type, a, t.Decl))
		}
		b.WriteString("\t\t\treturn func() string { return " + strings.Join(shown, " + ") + " }, func() error { return " + l.testFunc(t) + "(" + strings.Join(args, ", ") + ") }\n\t\t\t})\n")
		b.WriteString("\t\t}\n")
		b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + strconv.Quote(fmt.Sprintf("ok %s (%d cases)", t.Name, testCases)) + ")\n")
		b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n\t\t}\n\t}\n")
	}
}

// lawSlotParam reports whether the law's parameter i is a slot, an
// operation type a run binds to a provider (check.Law.Slots).
// lawOwnOf is the provider parameter a law operation call c calls in a
// law of a generic operation type, "" for any other call or outside the
// test build.
func (t *testLowering) lawOwnOf(c *check.Call) string {
	if t == nil || c.Kind != check.CallLawOp {
		return ""
	}
	return t.lawOwn
}

// lawGenericOwner is the operation type of a law of a generic operation
// type that runs (its first slot), nil for any other law.
func lawGenericOwner(law *check.Law) *check.Named {
	return testplan.GenericOwner(law)
}

func lawSlotParam(law *check.Law, i int) bool {
	for _, s := range law.Slots {
		if s.Param == i {
			return true
		}
	}
	return false
}

// lawRuns writes the runs of one law into the runner b (Laws): a skip line
// when it does not run; a note when it is of the package under test and
// none of its bindings runs here (its providers' packages run it); a
// reachability run for a machine's reachability law (MU6); else one run per
// binding of its slots, a law with no slots having one. A run whose values
// can all be listed takes every value (listedRuns); another run takes
// testCases generated cases. Each run draws from its own stream, named by
// the law and the binding, so adding a law or a provider changes no other run's cases. A
// case builds each bound provider, binds the owner's, converted to the
// law's operation type, in a copy of the runner's environment, passes each
// parameter's, draws the other parameters, and calls the law's function: a
// false result refutes it ($Refuted), and an escaping failure or a failed
// assert fails it as a test's case does.
func (l *lowerer) lawRuns(b *strings.Builder, lr check.LawRun, scope *namer, env, seed, failed string) {
	law := lr.Law
	fmtPkg, conv := l.helper("fmt"), l.helper("strconv")
	title := l.lawTitle(law)
	if law.Unrun != "" {
		b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("skip law "+title+": "+law.Unrun) + ")\n")
		b.WriteString("\t" + l.helper("Record") + "(" + strconv.Quote("law "+title) + ", nil, " + strconv.Quote(law.Unrun) + ")\n")
		return
	}
	// A machine's reachability law has no operation-type slot, so no
	// context binds it: it runs before the context runs are deferred.
	if l.machineLawRuns(b, law, scope, env, seed, failed) {
		return
	}
	// The runs under a context take the case's task from here, the one
	// classified reader of a law case's task (TestRuntime199TaskReaders).
	defer l.lawContextRuns(b, lr, scope, env, taskOf(env), seed, failed)
	if len(lr.Bindings) == 0 && len(lr.Contexts) > 0 {
		return
	}
	if len(lr.Bindings) == 0 {
		var types []string
		for _, s := range law.Slots {
			types = append(types, s.Type.Obj.Name)
		}
		b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("law "+title+" runs where "+strings.Join(types, " and ")+" has a provider: none is in this package or its imports") + ")\n")
		return
	}
	type target struct {
		label string // the report's name of the run
		b     []check.LawProvider
	}
	var targets []target
	for _, bd := range lr.Bindings {
		label := l.bindingLabel(law, bd)
		if why := bindingUnrun(bd); why != "" {
			b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("skip "+label+": "+why) + ")\n")
			b.WriteString("\t" + l.helper("Record") + "(" + strconv.Quote(label) + ", nil, " + strconv.Quote(why) + ")\n")
			continue
		}
		targets = append(targets, target{label: label, b: bd})
	}
	at := strconv.Quote(l.siteText(law.Decl))
	for _, tg := range targets {
		if law.Rewrite != nil {
			l.rewriteRuns(b, law, tg.label, tg.b[0], scope, env, seed, failed, at)
			continue
		}
		plan := testplan.Law(law, tg.b)
		// One rule for every law (Listed laws): a run whose values can
		// all be listed takes each once and is proved; else it draws.
		if l.listedRuns(b, law, tg.label, tg.b, scope, env, failed) {
			continue
		}
		inner := newNamer(scope)
		r, ok, i := inner.alloc("r"), inner.alloc("ok"), inner.alloc("i")
		name := strconv.Quote(tg.label) + ", " + at
		cases := testCases
		if l.postRun(law, tg.b) {
			cases = rewriteCases // from deep reached states (rewritePrefix)
		}
		b.WriteString("\t{\n")
		b.WriteString("\t\t" + r + " := " + l.helper("NewRand") + "(" + seed + ", " + strconv.Quote(tg.label) + ")\n")
		b.WriteString("\t\t" + r + ".Env = " + env + "\n")
		b.WriteString("\t\t" + ok + " := true\n")
		b.WriteString("\t\tfor " + i + " := 1; " + ok + " && " + i + " <= " + strconv.Itoa(cases) + "; " + i + "++ {\n")
		b.WriteString("\t\t\t" + r + ".Start(" + i + ")\n")
		b.WriteString("\t\t\t" + ok + " = " + l.helper("Prop") + "(" + taskOf(env) + ", " + name + ", " + r + ", func() (func() string, func() error) {\n")
		shown := []string{strconv.Quote("case "), conv + ".Itoa(" + i + ")", strconv.Quote(" of " + strconv.Itoa(cases) + ", seed "), conv + ".FormatUint(" + seed + ", 10)", strconv.Quote(", size "), conv + ".Itoa(" + i + " / 4)"}
		sep := ": "
		var bind []string
		e, held, err := inner.alloc("e"), inner.alloc("held"), inner.alloc("err")
		fc := newFuncCtx(l, inner, false)
		fc.site = law.Decl
		// provide writes the case's build of the provider p, named by base
		// and shown as `name = …`, and returns its value converted to the
		// slot's operation type.
		provide := func(p check.LawProvider, base, name string) string {
			pv := inner.alloc(base)
			if ctor := p.Ctor; ctor != nil {
				// The provider has no generator: its constructor builds
				// it for the case, from generated arguments (fs4).
				cargs := []string{env}
				shownArgs := []string{}
				for _, v := range ctor.Sig.Params {
					a := inner.alloc(v.Name)
					b.WriteString("\t\t\t" + a + " := " + l.genExpr(v.Type, r, strconv.Itoa(testDepth), inner, law.Decl) + "\n")
					cargs = append(cargs, a)
					shownArgs = append(shownArgs, l.litExpr(v.Type, a, law.Decl))
				}
				b.WriteString("\t\t\t" + pv + ", _ := " + fc.funcValue(ctor, ctor.Sig, law.Decl, nil) + "(" + strings.Join(cargs, ", ") + ")\n")
				call := strconv.Quote(sep + name + " = " + ctor.Name + "(")
				if len(shownArgs) > 0 {
					call += " + " + strings.Join(shownArgs, ` + ", " + `)
				}
				shown = append(shown, call, strconv.Quote(")"))
			} else {
				b.WriteString("\t\t\t" + pv + " := " + l.genExpr(p.Type, r, strconv.Itoa(testDepth), inner, law.Decl) + "\n")
				shown = append(shown, strconv.Quote(sep+name+" = "), l.litExpr(p.Type, pv, law.Decl))
			}
			sep = ", "
			return fc.lawProvider(p, pv, law.Decl)
		}
		args := []string{"&" + e}
		callee := l.lawFunc(law)
		generic := lawGenericOwner(law) != nil
		for k, s := range law.Slots {
			if s.Param < 0 && generic {
				// A law of a generic operation type takes its provider
				// after the environment, at the instance the provider
				// fixes (lawDecl).
				args = append(args, provide(tg.b[k], "provider", "provider"))
				tc := &typeCtx{l: l, site: law.Decl}
				targs := make([]string, len(tg.b[k].Slot.TArgs))
				for i, a := range tg.b[k].Slot.TArgs {
					targs[i] = tc.goType(a)
				}
				callee += "[" + strings.Join(targs, ", ") + "]"
				continue
			}
			if s.Param < 0 {
				bind = append(bind, e+"."+l.envField(s.Type)+" = "+provide(tg.b[k], "provider", "provider"))
				continue
			}
		}
		paramPlans := plan.Inputs
		if len(paramPlans) > 0 && paramPlans[0].Param < 0 {
			paramPlans = paramPlans[1:]
		}
		for k, v := range law.Params {
			input := paramPlans[k]
			vt := input.Type
			base := v.Name
			if base == "_" {
				base = "arg"
			}
			if p := input.Provider; p != nil {
				args = append(args, provide(*p, base, v.Name))
				continue
			}
			a := inner.alloc(base)
			gen := l.genExpr(vt, r, strconv.Itoa(testDepth), inner, law.Decl)
			if input.Where != nil {
				gen = l.genRefined(vt, input.Where, r, strconv.Itoa(testDepth), inner, law.Decl)
			}
			b.WriteString("\t\t\t" + a + " := " + gen + "\n")
			args = append(args, a)
			shown = append(shown, strconv.Quote(sep+v.Name+" = "), l.litExpr(vt, a, law.Decl))
			sep = ", "
		}
		prefix := ""
		if l.postRun(law, tg.b) {
			// A post law of the check build runs from a reached state
			// (Unit.Posts): a drawn prefix on the case's provider first.
			list := l.drawPrefix(b, law, tg.b[0], r, taskOf(env), inner, &shown)
			s := inner.alloc("s")
			prefix = "for _, " + s + " := range " + list + " { " + s + "(" + e + "." + l.envField(tg.b[0].Slot) + ") }; "
		}
		body := e + " := *" + env + "; " + strings.Join(append(bind, ""), "; ") + prefix +
			held + ", " + err + " := " + callee + "(" + strings.Join(args, ", ") + "); if " + err + " != nil { return " + err + " }; if !" + held + " { " + l.helper("Refuted") + "(" + at + ") }; return nil"
		b.WriteString("\t\t\treturn func() string { return " + strings.Join(shown, " + ") + " }, func() error { " + body + " }\n\t\t\t})\n")
		b.WriteString("\t\t}\n")
		okLine := strconv.Quote(fmt.Sprintf("ok %s (%d cases)", tg.label, cases))
		if l.postRun(law, tg.b) {
			okLine = strconv.Quote(fmt.Sprintf("ok %s (%d cases, prefixes up to ", tg.label, cases)) + " + " + conv + ".Itoa(" + r + ".Deepest) + " + strconv.Quote(" operations)")
		}
		b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + okLine + ")\n")
		b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n")
		b.WriteString("\t\t\t" + l.replayLine(law, strconv.Quote("--seed ")+" + "+conv+".FormatUint("+seed+", 10)") + "\n\t\t}\n")
		b.WriteString("\t\t" + l.helper("Record") + "(" + strconv.Quote(tg.label) + ", " + r + ", \"\")\n\t}\n")
	}
}

// replayLine is the Go statement that prints the command that reruns the
// law alone, with flags, a Go string expression: the seed of its generated
// cases, or none when its values were listed.
func (l *lowerer) replayLine(law *check.Law, flags string) string {
	file := l.siteText(law.Decl)
	if i := strings.Index(file, ":"); i >= 0 {
		file = file[:i]
	}
	return l.helper("fmt") + ".Println(" + l.helper("Replay") + "(" + strconv.Quote(file) + ", " + strconv.Quote(l.lawTitle(law)) + ", " + flags + "))"
}

// lawCounts are the runs of the law that count in the runner's total, and
// the runs it skips: one per binding of its slots, and one per context it
// runs under.
func lawCounts(r check.LawRun) (runs, skips int) {
	if r.Law.Unrun != "" {
		return 0, 1
	}
	for _, b := range r.Bindings {
		if bindingUnrun(b) == "" {
			runs++
		} else {
			skips++
		}
	}
	for _, lc := range r.Contexts {
		if lc.Unrun == "" {
			runs++
		} else {
			skips++
		}
	}
	return runs, skips
}

// harness is what the test build's main keeps of its harness: the
// harness is the runtime package testkit (FT13), so main only uses the
// imports the test build adds (testImports) that its own code may not:
// the runner and the laws use them when the program has the forms that
// need them.
func (l *lowerer) harness() string {
	return "var _ = " + l.helper("sort") + ".Ints\nvar _ = " + l.helper("strings") + ".Cut\nvar _ *" +
		l.helper("explore") + ".Key\nvar _ *" + l.helper("testgen") + ".Stream\n\n"
}

// Generators (rule 3; check/tests.go rule 3 decides which types have one).
// A basic type, a slice, a Map and a tuple are drawn inline; each named type
// has one generated Go function, `func ergoGenT(r *testkit.Rand, d int) T`,
// keyed by its Go spelling (typeKey), so recursive types call themselves.
// d is the size left: a union at d <= 0 takes a variant of least rank
// (check.ValueRanks), which ends every recursion.

// genNamed calls visit on each named type t reaches through a generator.
func (l *lowerer) genNamed(t check.Type, seen map[check.Type]bool, visit func(*check.Named)) {
	switch u := t.(type) {
	case *check.Slice:
		l.genNamed(u.Elem, seen, visit)
	case *check.Map:
		l.genNamed(u.Key, seen, visit)
		l.genNamed(u.Elem, seen, visit)
	case *check.Tuple:
		for _, e := range u.Types {
			l.genNamed(e, seen, visit)
		}
	case *check.Union:
		for _, v := range u.Variants {
			l.genNamed(v, seen, visit)
		}
	case *check.Named:
		if seen[u] {
			return
		}
		seen[u] = true
		visit(u)
		if _, isOps := u.Underlying().(*check.Interface); isOps {
			if b := l.pkg.Builder(u); b != nil {
				_, params := b.Instance(u)
				for _, p := range params {
					l.genNamed(p, seen, visit)
				}
			}
			return
		}
		if ctor := genConstructor(u); ctor != nil {
			for _, v := range ctor.Sig.Params {
				l.genNamed(v.Type, seen, visit)
			}
			return
		}
		switch under := u.Underlying().(type) {
		case *check.Struct:
			for _, f := range under.Fields {
				l.genNamed(f.Type, seen, visit)
			}
		case *check.Union:
			for _, v := range under.Variants {
				l.genNamed(v, seen, visit)
			}
		default:
			l.genNamed(under, seen, visit)
		}
	}
}

// genConstructor is the constructor a generator builds n's values with, or
// nil when it builds them field by field (check/tests.go rule 3).
func genConstructor(n *check.Named) *check.Func {
	return testplan.Constructor(n)
}

func (l *lowerer) genName(n *check.Named) string {
	return l.pkgName(pkgKey{"gen", l.typeKey(n)}, "ergoGen"+n.Obj.Name)
}

// genExpr is the Go expression that draws a value of t from the generator
// r with size d; scope holds the enclosing locals.
func (l *lowerer) genExpr(t check.Type, r, d string, scope *namer, site syntax.Node) string {
	tc := &typeCtx{l: l, site: site}
	elem := func(e check.Type) string {
		inner := newNamer(scope)
		ir, id := inner.alloc("r"), inner.alloc("d")
		return "func(" + ir + " *" + l.helper("Rand") + ", " + id + " int) " + tc.goType(e) + " { return " + l.genExpr(e, ir, id, inner, site) + " }"
	}
	switch u := t.(type) {
	case *check.Basic:
		switch {
		case u.Kind == check.Bool:
			return r + ".Bool()"
		case u.Kind == check.String:
			return r + ".Str()"
		case u.Kind == check.Duration:
			return tc.goType(u) + "(" + r + ".Integer(64, true))"
		case u.Kind == check.Float32 || u.Kind == check.Float64:
			return u.Name + "(" + r + ".F64())"
		case u.Kind == check.Complex64:
			return "complex(float32(" + r + ".F64()), float32(" + r + ".F64()))"
		case u.Kind == check.Complex128:
			return "complex(" + r + ".F64(), " + r + ".F64())"
		case u.Kind >= check.Int && u.Kind <= check.Uintptr:
			bits := "0" // int, uint and uintptr have the host's width.
			for _, width := range []string{"8", "16", "32", "64"} {
				if strings.HasSuffix(u.Name, width) {
					bits = width
				}
			}
			signed := !strings.HasPrefix(u.Name, "u")
			return u.Name + "(" + r + ".Integer(" + bits + ", " + strconv.FormatBool(signed) + "))"
		}
	case *check.Slice:
		return l.helper("GenSlice") + "(" + r + ", " + d + ", " + elem(u.Elem) + ")"
	case *check.Map:
		return l.helper("GenMap") + "(" + r + ", " + d + ", " + elem(u.Key) + ", " + elem(u.Elem) + ")"
	case *check.Tuple:
		parts := make([]string, len(u.Types))
		for i, e := range u.Types {
			parts[i] = tupleField(i) + ": " + l.genExpr(e, r, d+"-1", scope, site)
		}
		return tc.goType(u) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Named:
		return l.genFunc(u, site) + "(" + r + ", " + d + ")"
	case *check.Union:
		// A row value (q47): a member, drawn as a union's variant is, in a
		// function literal called at once.
		inner := newNamer(scope)
		ir, id := inner.alloc("r"), inner.alloc("d")
		var body strings.Builder
		l.genPick(&body, u, u.Variants, ir, id, inner, site)
		return "func(" + ir + " *" + l.helper("Rand") + ", " + id + " int) error {\n" + body.String() + "}(" + r + ", " + d + ")"
	}
	ice(site, "a property parameter of type %s, which has no generator; the checker admits only generatable types", t)
	return ""
}

// lenCap bounds the lengths a refinement's generator draws above a span's
// low end, so an unbounded `len(it) >= 1` stays small.
const lenCap = 32

// genRefined is the Go expression that draws a value of t inside the
// refinement ref (types.md, Refinements 9): t itself is refined, or t is a
// law parameter's type and ref its where.
func (l *lowerer) genRefined(t check.Type, ref *check.Refinement, r, d string, scope *namer, site syntax.Node) string {
	tc := &typeCtx{l: l, site: site}
	unsigned := false
	under := t
	if n, ok := t.(*check.Named); ok {
		under = n.Underlying()
	}
	if b, ok := under.(*check.Basic); ok {
		unsigned = b.Kind >= check.Uint && b.Kind <= check.Uintptr
	}
	var spans []string
	for _, s := range ref.Spans {
		lo, hi := new(big.Int).Set(s.Lo), new(big.Int).Set(s.Hi)
		if ref.Len {
			if top := new(big.Int).Add(lo, big.NewInt(lenCap)); hi.Cmp(top) > 0 {
				hi = top
			}
		}
		spans = append(spans, "{"+int64Bits(lo)+", "+int64Bits(hi)+"}")
	}
	in := l.helper("GenIn") + "(" + r + ", [][2]int64{" + strings.Join(spans, ", ") + "})"
	if !ref.Len {
		if unsigned {
			return tc.goType(t) + "(uint64(" + in + "))"
		}
		return tc.goType(t) + "(" + in + ")"
	}
	if s, ok := under.(*check.Slice); ok {
		inner := newNamer(scope)
		ir, id := inner.alloc("r"), inner.alloc("d")
		elem := "func(" + ir + " *" + l.helper("Rand") + ", " + id + " int) " + tc.goType(s.Elem) + " { return " + l.genExpr(s.Elem, ir, id, inner, site) + " }"
		return tc.goType(t) + "(" + l.helper("GenSliceLen") + "(" + r + ", " + d + ", int(" + in + "), " + elem + "))"
	}
	return tc.goType(t) + "(" + l.helper("GenStrLen") + "(" + r + ", int(" + in + ")))"
}

// int64Bits is v as a Go int64 literal of its two's-complement bits, so a
// uint64 above MaxInt64 keeps its bits.
func int64Bits(v *big.Int) string {
	if v.IsInt64() {
		return v.String()
	}
	return strconv.FormatInt(int64(v.Uint64()), 10)
}

// genPick writes the body that draws one of variants, the variants of the
// union t or the members of the row value t: at d <= 0 one of least rank,
// else any, each equally likely.
func (l *lowerer) genPick(body *strings.Builder, t check.Type, variants []check.Type, r, d string, scope *namer, site syntax.Node) {
	small := testplan.SmallVariants(variants)
	if len(small) == 0 {
		ice(site, "the union %s has no finite value; the checker admits only generatable types", t)
	}
	gen := func(v check.Type, depth string) string {
		e := l.genExpr(v, r, depth, scope, site)
		if fu := l.flatUnionOf(t); fu != nil {
			// A flat union (flatunion.go): the variant goes in by its
			// tag.
			tc := &typeCtx{l: l, site: site}
			return fu.flatValue(tc, tc.goType(t), fu.tagOf(v), e)
		}
		return e
	}
	pick := func(vs []check.Type, depth string) {
		if len(vs) == 1 {
			body.WriteString("\t\treturn " + gen(vs[0], depth) + "\n")
			return
		}
		body.WriteString("\t\tswitch " + r + ".Intn(" + strconv.Itoa(len(vs)) + ") {\n")
		for i, v := range vs[:len(vs)-1] {
			body.WriteString("\t\tcase " + strconv.Itoa(i) + ":\n\t\t\treturn " + gen(v, depth) + "\n")
		}
		body.WriteString("\t\t}\n\t\treturn " + gen(vs[len(vs)-1], depth) + "\n")
	}
	body.WriteString("\tif " + d + " <= 0 {\n")
	pick(small, d+"-1")
	body.WriteString("\t}\n\t{\n")
	pick(variants, d+"-1")
	body.WriteString("\t}\n")
}

// genFunc is the generator function of the named type n, emitted once.
func (l *lowerer) genFunc(n *check.Named, site syntax.Node) string {
	key := pkgKey{"gen", l.typeKey(n)}
	name := l.genName(n)
	if l.tests.gens[key] {
		return name
	}
	l.tests.gens[key] = true
	tc := &typeCtx{l: l, site: site}
	goType := tc.goType(n)
	scope := newNamer(l.names)
	r, d := scope.alloc("r"), scope.alloc("d")
	var body strings.Builder
	if b := l.opBuilder(n, site); b != nil {
		// A capability is built by its builder (builders.go), in the
		// runner's environment unless it is a runtime/v1 body.
		ev := ""
		if !l.stdBuilt(b, site) {
			ev = scope.alloc("env")
			body.WriteString("\t" + ev + ", _ := " + r + ".Env.(*" + l.env() + ")\n")
		}
		l.genBuilt(n, b, r, d, ev, scope, site, &body)
		l.gen.WriteString("func " + name + "(" + r + " *" + l.helper("Rand") + ", " + d + " int) " + goType + " {\n" + body.String() + "}\n\n")
		return name
	}
	if ctor := genConstructor(n); ctor != nil {
		// Built as its package builds it: by its constructor, from
		// generated arguments (check/tests.go rule 3). The constructor has
		// no rows, so it reads no environment and fails nothing.
		fc := newFuncCtx(l, scope, false)
		fc.site = site
		ev := scope.alloc("env")
		body.WriteString("\t" + ev + ", _ := " + r + ".Env.(*" + l.env() + ")\n")
		args := []string{ev}
		for _, v := range ctor.Sig.Params {
			a := scope.alloc(v.Name)
			body.WriteString("\t" + a + " := " + l.genExpr(v.Type, r, d+"-1", scope, site) + "\n")
			args = append(args, a)
		}
		v := scope.alloc("v")
		body.WriteString("\t" + v + ", _ := " + fc.funcValue(ctor, ctor.Sig, site, nil) + "(" + strings.Join(args, ", ") + ")\n")
		body.WriteString("\treturn " + v + "\n")
		l.gen.WriteString("func " + name + "(" + r + " *" + l.helper("Rand") + ", " + d + " int) " + goType + " {\n" + body.String() + "}\n\n")
		return name
	}
	if ref := check.RefinementOf(n); ref != nil {
		body.WriteString("\treturn " + l.genRefined(n, ref, r, d, scope, site) + "\n")
		l.gen.WriteString("func " + name + "(" + r + " *" + l.helper("Rand") + ", " + d + " int) " + goType + " {\n" + body.String() + "}\n\n")
		return name
	}
	switch under := n.Underlying().(type) {
	case *check.Struct:
		td := l.typeDecl(n.Obj, site)
		if td.goError {
			body.WriteString("\treturn " + l.rt() + ".GoErrorText(" + l.genExpr(under.Fields[0].Type, r, d+"-1", scope, site) + ")\n")
			break
		}
		parts := make([]string, len(under.Fields))
		for i, f := range under.Fields {
			field, ok := td.fieldName[f.Name]
			if !ok {
				ice(site, "%s has no field %s", td.name, f.Name)
			}
			parts[i] = field + ": " + l.genExpr(f.Type, r, d+"-1", scope, site)
		}
		body.WriteString("\treturn " + goType + "{" + strings.Join(parts, ", ") + "}\n")
	case *check.Union:
		l.genPick(&body, n, under.Variants, r, d, scope, site)
	default:
		body.WriteString("\treturn " + goType + "(" + l.genExpr(under, r, d, scope, site) + ")\n")
	}
	l.gen.WriteString("func " + name + "(" + r + " *" + l.helper("Rand") + ", " + d + " int) " + goType + " {\n" + body.String() + "}\n\n")
	return name
}
