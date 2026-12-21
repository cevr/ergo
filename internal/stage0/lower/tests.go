package lower

import (
	"fmt"
	"math/big"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0/testplan"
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
//     defect prints its FAIL line, `FAIL Name: defect: <reason> at
//     <file>:<line>:<col>`, and the run goes on too: a defect fails only the
//     obligation whose body raised it. The run ends with `PASS (N tests)`, or
//     with `FAIL (K of N tests)` and exit status 1, or 2 when any defect
//     happened. A defect while the package initializes stops the run before
//     any test, with exit 2 (the entry's `v1.Main` reports it).
//
// An assert lowers to `if !(cond) { ergoAssertFail(pos, text) }`, which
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
	// importLaws are the imported packages' law runs the build runs
	// beside the root's (Unit.ImportLaws).
	importLaws []check.LawRun
	// sometimesIdx maps each static `sometimes` statement in a lowered law
	// to its index in that law's static site table.
	sometimesIdx map[*syntax.SometimesStmt]int
	// sometimesSites caches each law's static [site, exprText] table.
	sometimesSites map[*syntax.LawDecl][][2]string
}

// testLoweringOf is the record of a test build of u, the one every test
// entry point takes, text and IR (LAW-RUNS-PARITY): the unit's site
// instances, post laws and imported law runs, and nothing emitted yet. A
// record built without them would run none of them, silently.
func testLoweringOf(u Unit) *testLowering {
	return &testLowering{gens: map[pkgKey]bool{}, lits: map[pkgKey]bool{}, instances: u.Instances, posts: u.Posts, importLaws: u.ImportLaws}
}

// fresh is a record for a lowering that starts again (a round of
// lowerIRRounds, flatunion.go lowerAgain): the unit's inputs t was made
// with, and nothing a lowering emitted or set; nil for nil.
func (t *testLowering) fresh() *testLowering {
	if t == nil {
		return nil
	}
	return &testLowering{gens: map[pkgKey]bool{}, lits: map[pkgKey]bool{}, instances: t.instances, posts: t.posts, importLaws: t.importLaws}
}

// LowerTests lowers the checked unit to the Go module of its test binary:
// the package as Lower lowers it, each test as a Go function, and a main
// that runs the tests (see Test mode). It takes the unit Lower takes.
func LowerTests(u Unit) ([]File, error) {
	code, assets, err := lowerTestParts(u)
	if err != nil {
		return nil, err
	}
	return append(moduleFiles(u.Go, code), assets...), nil
}

// lowerTestParts is the test build's main.go and its embedded assets.
func lowerTestParts(u Unit) ([]byte, []File, error) {
	if err := u.Validate(); err != nil {
		return nil, nil, err
	}
	l := newTestLowerer(u)
	code, err := l.program()
	if err != nil {
		return nil, nil, err
	}
	return code, l.assetFiles(), nil
}

// newTestLowerer is the lowerer of u's test binary.
func newTestLowerer(u Unit) *lowerer {
	return newBuildLowerer(u, testLoweringOf(u))
}

// testHelpers are the harness's package-scope entities: key and preferred
// name, in the order the naming pass reserves them.
var testHelpers = []struct{ key, base string }{
	{"fmt", "fmt"}, {"os", "os"}, {"sort", "sort"}, {"strconv", "strconv"}, {"strings", "strings"},
	{"Assertion", "ergoAssertion"}, {"AssertFail", "ergoAssertFail"}, {"AlwaysFail", "ergoAlwaysFail"}, {"Reported", "ergoReported"}, {"AssertDiff", "ergoAssertDiff"}, {"Refuted", "ergoRefuted"},
	{"SometimesCheck", "ergoSometimesCheck"}, {"PropExist", "ergoPropExist"}, {"CaseExist", "ergoCaseExist"},
	{"Case", "ergoCase"}, {"Asserted", "ergoAsserted"}, {"Where", "ergoWhere"},
	{"Rand", "ergoRand"}, {"NewRand", "ergoNewRand"},
	{"GenSlice", "ergoGenSlice"}, {"GenMap", "ergoGenMap"},
	{"GenIn", "ergoGenIn"}, {"GenStrLen", "ergoGenStrLen"}, {"GenMatch", "ergoGenMatch"}, {"GenSliceLen", "ergoGenSliceLen"},
	{"LitFloat", "ergoLitFloat"}, {"LitComplex", "ergoLitComplex"},
	{"LitDuration", "ergoLitDuration"}, {"LitEntries", "ergoLitEntries"},
	{"Seed", "ergoSeed"}, {"Tests", "ergoTests"}, {"Only", "ergoOnly"}, {"Select", "ergoSelect"}, {"SelectOn", "ergoSelectOn"}, {"Allow", "ergoAllow"}, {"Want", "ergoWant"},
	{"Try", "ergoTry"}, {"Prop", "ergoProp"}, {"Receipt", "ergoReceipt"}, {"DefectExit", "ergoDefectExit"}, {"Defect", "ergoDefect"}, {"Defected", "ergoDefected"},
	{"LastEvidence", "ergoLastEvidence"}, {"ApplyEvidence", "ergoApplyEvidence"}, {"FinishListedLaw", "ergoFinishListedLaw"},
	{"Record", "ergoRecord"}, {"RecordSearch", "ergoRecordSearch"}, {"WriteReceipt", "ergoWriteReceipt"}, {"JSON", "ergoJSON"},
	{"Graph", "ergoGraph"}, {"Node", "ergoNode"}, {"Explore", "ergoExplore"}, {"Signals", "ergoSignals"}, {"Block", "ergoBlock"},
	{"ExploreAll", "ergoExploreAll"}, {"ExploreLive", "ergoExploreLive"}, {"ExploreRuns", "ergoExploreRuns"}, {"Trace", "ergoTrace"}, {"Refute", "ergoRefute"},
	{"States", "ergoStates"}, {"explore", "explore"}, {"Verdict", "ergoVerdict"}, {"Program", "ergoProgram"},
	{"Goal", "ergoGoal"}, {"Witness", "ergoWitness"}, {"Broken", "ergoBroken"}, {"testgen", "testgen"},
	{"Flag", "ergoFlag"}, {"Source", "ergoSource"}, {"Replay", "ergoReplay"},
	{"Cached", "ergoCached"}, {"CachedRun", "ergoCachedRun"}, {"CachedHere", "ergoCachedHere"},
	{"StoredTape", "ergoStoredTape"}, {"StoredTapes", "ergoStoredTapes"}, {"PruneTapes", "ergoPruneTapes"}, {"ReplayStored", "ergoReplayStored"}, {"EncodeTape", "ergoEncodeTape"}, {"ExtraNote", "ergoExtraNote"},
	{"TestAmbient", "ergoTestAmbient"}, {"TestLoopback", "ergoTestLoopback"},
	{"SkipOf", "ergoSkipOf"}, {"Skipping", "ergoSkipping"}, {"Skipped", "ergoSkipped"}, {"Skippable", "ergoSkippable"}, {"SkipRun", "ergoSkipRun"}, {"SkipNow", "ergoSkipNow"}, {"SkipNote", "ergoSkipNote"},
}

// helper is the Go name of the harness entity key.
func (l *lowerer) helper(key string) string {
	for _, h := range testHelpers {
		if h.key == key {
			return l.pkgName(pkgKey{"test helper", key}, h.base)
		}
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
		if r.Law.Claimed() || lawGenericOwner(r.Law) != nil && r.Law.Rewrite == nil {
			l.reserveLawMono(r.Law) // mono.go
		}
		for _, adm := range r.Law.Admit {
			if adm != nil {
				l.lawFunc(adm) // its where's function (lawnear.go)
				if lawGenericOwner(adm) != nil {
					l.reserveLawMono(adm)
				}
			}
		}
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
					if l.ir != nil {
						l.pkgName(assertShowKey(a), "ergoAssertShow") // ir_assert.go
					}
				}
			}
			// A harnessed test's rewritten shown assert (check harness.go).
			if x, ok := n.(*syntax.CallExpr); ok {
				if c := l.info.Calls[x]; c != nil && c.Kind == check.CallTestShown && len(x.Args) == 2 {
					lt, lok := l.typedExpr(x.Args[0])
					rt, rok := l.typedExpr(x.Args[1])
					if lok && rok {
						reserveLit(lt)
						reserveLit(rt)
					}
					l.pkgName(assertShowKey(x), "ergoAssertShow")
				}
			}
			return true
		})
	}
	for _, r := range l.runLaws() {
		if r.Law == nil {
			continue
		}
		l.lawSometimesSites(r.Law)
		syntax.Inspect(r.Law.Decl, func(n syntax.Node) bool {
			var x syntax.Expr
			switch a := n.(type) {
			case *syntax.AssertStmt:
				if l.ir != nil {
					l.pkgName(assertShowKey(a), "ergoAssertShow")
				}
				x = a.X
			case *syntax.AlwaysStmt:
				if l.ir != nil {
					l.pkgName(assertShowKey(a), "ergoAssertShow")
				}
				x = a.X
			}
			if x != nil && r.Law.Pkg == l.pkg {
				if _, lt, rt, shown := l.assertShown(x); shown {
					reserveLit(lt)
					reserveLit(rt)
				}
			}
			return true
		})
	}
	if l.ir != nil {
		l.pkgName(refutedKey, "ergoLawRefuted") // ir_assert.go
	}
}

// lawSometimesSites registers and returns the static [site, exprText] table
// of every `sometimes` statement inside law's body (including nested closures).
func (l *lowerer) lawSometimesSites(law *check.Law) [][2]string {
	if l.tests == nil || law == nil || law.Decl == nil || law.Decl.Body == nil {
		return nil
	}
	if sites, ok := l.tests.sometimesSites[law.Decl]; ok {
		return sites
	}
	if l.tests.sometimesSites == nil {
		l.tests.sometimesSites = map[*syntax.LawDecl][][2]string{}
	}
	if l.tests.sometimesIdx == nil {
		l.tests.sometimesIdx = map[*syntax.SometimesStmt]int{}
	}
	defer l.leave(l.enter(law.Decl.Name, law.Pkg))
	var sites [][2]string
	syntax.Inspect(law.Decl.Body, func(n syntax.Node) bool {
		if s, ok := n.(*syntax.SometimesStmt); ok {
			idx := len(sites)
			l.tests.sometimesIdx[s] = idx
			i, _, _, _ := l.at(s.X, s.X.Pos())
			exprText := ""
			if i >= 0 && i < len(l.srcs) && int(s.X.End()) <= len(l.srcs[i].text) {
				exprText = l.srcs[i].text[s.X.Pos():s.X.End()]
			}
			sites = append(sites, [2]string{l.siteText(s), exprText})
		}
		return true
	})
	l.tests.sometimesSites[law.Decl] = sites
	return sites
}

func (l *lowerer) emitSometimesBegin(b *strings.Builder, ind string, law *check.Law) bool {
	sites := l.lawSometimesSites(law)
	if len(sites) == 0 {
		return false
	}
	parts := make([]string, len(sites))
	for i, s := range sites {
		parts[i] = "{" + strconv.Quote(s[0]) + ", " + strconv.Quote(s[1]) + "}"
	}
	b.WriteString(ind + l.rt() + ".LawSometimesBegin([][2]string{" + strings.Join(parts, ", ") + "})\n")
	return true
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
		if law.Claimed() {
			for _, b := range r.Bindings {
				for _, in := range testplan.Law(law, b).Inputs {
					f(in.Type)
				}
			}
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
// reported as skipped and has no body in the build. A rewrite check's
// build runs the imported packages' runs it was given after them
// (Unit.ImportLaws), each law once.
func (l *lowerer) runLaws() []check.LawRun {
	runs := l.canon.lawRuns(l.pkg)
	if l.tests == nil || len(l.tests.importLaws) == 0 {
		return runs
	}
	seen := map[*check.Law]bool{}
	for _, r := range runs {
		seen[r.Law] = true
	}
	for _, r := range l.tests.importLaws {
		if !seen[r.Law] {
			seen[r.Law] = true
			runs = append(runs, r)
		}
	}
	return runs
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
	return providerTitleIn(l.pkg, p)
}

// bindingLabel is the report's name of a run of law with the binding b
// (BindingLabel).
func (l *lowerer) bindingLabel(law *check.Law, b []check.LawProvider) string {
	return BindingLabel(l.pkg, law, b)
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
func (l *lowerer) lawDecl(law *check.Law, sp *specCopy) {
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
	name := l.lawFunc(law)
	if sp != nil && sp.claim != nil {
		var why string
		fc.mono, fc.claim, name = true, sp.claim, sp.name
		fc.readCopy, why = sp.claim.Subst(law)
		if why != "" {
			ice(d, "claim law %s: %s", law.Name, why)
		}
		l.info, why = sp.claim.ClaimInfo(law)
		if why != "" {
			ice(d, "claim law %s: %s", law.Name, why)
		}
	}
	if own := lawGenericOwner(law); own != nil {
		// A law of a generic operation type takes the provider under
		// test after the environment: its instance is no environment
		// field, since the law's own type names T (Laws 10). Its run
		// calls its copy at the provider's instance (sp, mono.go
		// lawMonoFor), each type parameter bound to its Go type; under
		// the reference (genericLowering "stencil") it is a Go generic
		// function in the type's parameters (types.md, Generics 5).
		var names map[*check.TypeParam]string
		if sp != nil {
			names, fc.mono, fc.bound = sp.typeArgs, true, sp.bound
			name = sp.name
		} else {
			tparams, names = l.typeParams(lawGoParams(own), scope, d)
		}
		fc.params = names
		l.tests.lawOwn = scope.alloc("own")
		parts = append(parts, l.tests.lawOwn+" "+fc.lawReceiverType(own))
		defer func() { l.tests.lawOwn = "" }()
		// A parameter that operations constrain, Ranked's T in
		// type Ranked[T Ranked[T]], takes its witness after the provider,
		// as a generic function does (witness.go; CONSTRAINTS C2).
		for _, tp := range lawWitnessParams(own) {
			fc.witness[tp] = scope.alloc("w" + tp.Name)
			parts = append(parts, fc.witness[tp]+" "+fc.witnessType(tp, tp))
		}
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
	head := "func " + name + tparams + "(" + strings.Join(parts, ", ") + ")"
	frameErr := ""
	needsFrame := l.bodyNeedsFrame(d.Body.List)
	if needsFrame {
		frameErr = scope.alloc("err")
		head += fc.namedResults(result, frameErr)
	} else {
		head += fc.resultList(result, true)
	}
	fc.depth = 1
	// The value rule decides a law body's copies as it does a function's
	// or a test's, before either path lowers it: unanalyzed, `let mut y =
	// x` would share x (the law-body copy bug, corpus wave HP; on the IR
	// path, KMEANS-LAW). newBuilder refuses an IR body it has not analyzed.
	l.analyzeValues(d, l.info)
	// LowerIR and CensusIR only (ir.go): a body in the IR builder's subset
	// leaves its Go declaration without a body (ir_assert.go).
	if l.ir != nil && l.ir.lawBody(fc, law, name, needsFrame) {
		if sourced {
			l.user.WriteString(l.directive(d))
		}
		l.user.WriteString(head + "\n\n")
		return
	}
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

// lawReceiverType spells the owner at the law body's bindings. The
// checked owner itself is the origin and has no type arguments.
func (fc *funcCtx) lawReceiverType(own *check.Named) string {
	recv := fc.goType(own)
	var args []string
	for _, tp := range lawGoParams(own) {
		args = append(args, fc.params[tp])
	}
	if len(args) != 0 {
		recv += "[" + strings.Join(args, ", ") + "]"
	}
	return recv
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
	fc.depth = 1
	l.analyzeValues(d, l.info)
	// LowerIR and CensusIR only (ir.go): a body in the IR builder's subset
	// leaves its Go declaration without a body (ir_assert.go).
	if l.ir != nil && l.ir.testBody(fc, d, l.testFunc(t), t.Params, needsFrame) {
		l.user.WriteString(l.directive(d) + head + "\n\n")
		return
	}
	l.user.WriteString(l.directive(d))
	l.user.WriteString(head + " {\n")
	if needsFrame {
		fc.site = d
		fc.openFrame(frameErr)
	}
	fc.entryPoll(l.info, d)
	fc.body(d.Body.List)
	l.user.WriteString(fc.out.String())
	l.user.WriteString("}\n\n")
}

// assert lowers `assert cond` in the test build. The run build never meets
// one: the checker refuses an assert outside a test or law body (S108), and
// the run build lowers no test body.
func (fc *funcCtx) assert(s *syntax.AssertStmt) {
	fc.checkAssertStmt(s, s.X, "AssertFail")
}

func (fc *funcCtx) always(s *syntax.AlwaysStmt) {
	fc.checkAssertStmt(s, s.X, "AlwaysFail")
}

func (fc *funcCtx) sometimes(s *syntax.SometimesStmt) {
	if fc.l.tests == nil {
		ice(s, "a sometimes reached the run build, which lowers no test or law body")
	}
	idx, ok := fc.l.tests.sometimesIdx[s]
	if !ok {
		ice(s, "sometimes statement not registered")
	}
	cond := fc.value(s.X)
	fc.line(fc.l.rt() + ".LawSometimesHit(" + strconv.Itoa(idx) + ", bool(" + cond + "))")
}

func (fc *funcCtx) checkAssertStmt(s syntax.Stmt, expr syntax.Expr, helper string) {
	if fc.l.tests == nil {
		ice(s, "an assert reached the run build, which lowers no test or law body")
	}
	text := strconv.Quote(fc.l.nodeText(expr))
	var cond string
	if x, lt, rt, ok := fc.l.assertShown(expr); ok {
		// A try that starts the assert covers the whole comparison: its
		// operands are lowered under it, as (try a) == b lowers a (q105).
		cond, text = fc.underTriedAssert(expr, func() (string, string) { return fc.assertCompare(x, lt, rt, text) })
	} else {
		cond = fc.value(expr)
	}
	fc.line("if !(" + cond + ") {")
	fc.line("\t" + fc.l.helper(helper) + "(" + strconv.Quote(fc.l.siteText(s)) + ", " + text + ")")
	fc.line("}")
}

// skip lowers `skip "reason"` in the test build: the harness's $SkipNow,
// which ends the run ($Try). The run build never meets one, as for assert.
func (fc *funcCtx) skip(s *syntax.SkipStmt) {
	if fc.l.tests == nil {
		ice(s, "a skip reached the run build, which lowers no test or law body")
	}
	why, _ := s.Text()
	fc.line(fc.l.helper("SkipNow") + "(" + strconv.Quote(why) + ")")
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

// assertShown is check.ShownCompare in the package under test, looking
// through a try that starts x (tried): try a == b shows a and b as
// (try a) == b does. The naming pass (nameTests) and the lowering (assert)
// ask it the same question.
func (l *lowerer) assertShown(x syntax.Expr) (*syntax.BinaryExpr, check.Type, check.Type, bool) {
	return check.ShownCompare(l.pkg, l.info, tried(x))
}

// typedExpr is x's checked type, through parentheses.
func (l *lowerer) typedExpr(x syntax.Expr) (check.Type, bool) { return check.TypedExpr(l.info, x) }

// printable is check.Printable in the package under test: a type that has
// an argument literal (litExpr).
func (l *lowerer) printable(t check.Type) bool { return check.Printable(l.pkg, t) }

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

// testFile is the file as the harness reports it, without line or column.
func (l *lowerer) testFile(n syntax.Node) string {
	site := l.siteText(n)
	for range 2 {
		site = site[:strings.LastIndexByte(site, ':')]
	}
	return site
}

// testShown uses the same report helper as the IR for a rewritten assert.
func (fc *funcCtx) testShown(x *syntax.CallExpr) operand {
	l := fc.l
	lt, lok := l.typedExpr(x.Args[0])
	rt, rok := l.typedExpr(x.Args[1])
	if !lok || !rok || !l.printable(lt) || !l.printable(rt) {
		ice(x, "ergo·shown of an operand that does not print")
	}
	vals := fc.callArgs(x.Args, x)
	return operand{val: l.assertShowFunc(x, lt, rt, x) + "(" + strings.Join(vals, ", ") + ")"}
}

// testEntry writes the test build's Go main and harness (Test mode, rule 2).
func (l *lowerer) testEntry(b *strings.Builder) {
	rt := l.rt()
	locals := newNamer(l.names)
	seed := locals.alloc("seed")
	b.WriteString("func main() {\n")
	b.WriteString("\t" + seed + " := " + l.helper("Seed") + "()\n")
	// The harness writes its report through Go's os.Stdout, so a test's
	// host output stays direct and in order with it (stdlib.md io 11).
	b.WriteString("\t" + rt + ".StdoutDirect()\n")
	b.WriteString("\t" + rt + ".Main(" + l.rootTask(locals, "error", nil, func(env string) string {
		s := l.initSlot(env)
		return s + "\t\treturn " + l.helper("Tests") + "(" + env + ", " + seed + ")\n"
	}) + ")\n}\n\n")
	for _, r := range l.runLaws() {
		if !lawLowered(r) || r.Law.Decl.Reach != nil {
			continue
		}
		if r.Law.Claimed() {
			continue // no body exists outside a concrete claim
		}
		copies := l.monoTaken()
		for _, adm := range r.Law.Admit {
			if adm != nil && !(lawGenericOwner(adm) != nil && copies) {
				l.lawDecl(adm, nil) // lawnear.go; a generic one's runs call its copies
			}
		}
		if lawGenericOwner(r.Law) != nil && r.Law.Rewrite == nil && copies {
			continue // its runs call its copies (mono.go lawMonoFor), drained after
		}
		l.lawDecl(r.Law, nil)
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
	b.WriteString("\t" + l.helper("Receipt") + ".laws = nil\n")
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
	allow := l.helper("Allow")
	flag := l.helper("Flag")
	b.WriteString("\t" + pick + ", " + picked + " := " + flag + "(\"law\")\n")
	b.WriteString("\t" + skip + ", _ := " + flag + "(\"skip-law\")\n")
	b.WriteString("\t" + failed + ", " + total + ", " + skips + ", " + matched + " := 0, 0, 0, false\n")
	b.WriteString("\t_ = " + skip + "\n")
	b.WriteString("\tif !" + picked + " {\n")
	for _, t := range tests {
		b.WriteString("\tif " + want + "(" + strconv.Quote(t.Name) + ") && " + allow + "(" + strconv.Quote(t.Name) + ") {\n\t" + total + "++\n")
		l.skippable(&b, func() { l.testRun(&b, t, scope, env, seed, failed) })
		b.WriteString("\t}\n")
	}
	b.WriteString("\t}\n")
	for _, law := range l.runLaws() {
		title := strconv.Quote(l.lawTitle(law.Law))
		runs, skipped := lawCounts(law)
		b.WriteString("\tif (!" + picked + " || " + pick + " == " + title + ") && " + want + "(" + title + ") && " + allow + "(" + title + ") {\n")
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
	b.WriteString("\t" + total + ", " + skips + " = " + total + " - " + l.helper("Skipped") + ", " + skips + " + " + l.helper("Skipped") + "\n")
	b.WriteString("\t" + shown + " := \"\"\n")
	b.WriteString("\tif " + skips + " > 0 {\n\t\t" + shown + " = \", \" + " + conv + ".Itoa(" + skips + ") + \" skipped\"\n\t}\n")
	b.WriteString("\tif " + failed + " > 0 {\n")
	b.WriteString("\t\t" + fmtPkg + ".Printf(\"FAIL (%d of %d tests%s)\\n\", " + failed + ", " + total + ", " + shown + ")\n")
	// A run in which a defect happened exits 2, a failed test 1: the
	// summary is the exit's message, so it reads as a run without a
	// summary line reads (docs/testing.md, Exit status).
	b.WriteString("\t\tif " + l.helper("Defected") + " {\n\t\t\treturn " + l.rt() + ".Exit{Code: 2, Message: " + fmtPkg + ".Sprintf(\"error: %d of %d tests failed\", " + failed + ", " + total + ")}\n\t\t}\n")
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
		r, ok, i, drawFn, extra := inner.alloc("r"), inner.alloc("ok"), inner.alloc("i"), inner.alloc("draw"), inner.alloc("extra")
		b.WriteString("\t{\n")
		b.WriteString("\t\t" + r + " := " + l.helper("NewRand") + "(" + seed + ", " + strconv.Quote(t.Name) + ")\n")
		b.WriteString("\t\t" + r + ".env = " + env + "\n")
		b.WriteString("\t\t" + i + " := 0\n")
		b.WriteString("\t\t" + drawFn + " := func() (func() string, func() error) {\n")
		args := []string{env}
		conv := l.helper("strconv")
		// The case's report: its number, the seed, the size and each
		// argument as an Ergo literal of its type (literal.go), written
		// only when it fails.
		shown := []string{strconv.Quote("case "), conv + ".Itoa(" + i + ")", strconv.Quote(" of " + strconv.Itoa(testCases) + ", seed "), conv + ".FormatUint(" + seed + ", 10)", strconv.Quote(", size "), conv + ".Itoa(" + i + " / 4)"}
		plan := testplan.Test(t)
		drawn := make([]string, len(plan.Inputs))
		for k, v := range plan.Inputs {
			base := v.Name
			if base == "_" {
				base = "arg"
			}
			a := inner.alloc(base)
			drawn[k] = a
			b.WriteString("\t\t\t" + a + " := " + l.tieExpr(plan, k, drawn, v.Type, r, l.genExpr(v.Type, r, strconv.Itoa(testDepth), inner, t.Decl), t.Decl) + "\n")
			args = append(args, a)
			sep := ", "
			if k == 0 {
				sep = ": "
			}
			shown = append(shown, strconv.Quote(sep+v.Name+" = "), l.litExpr(v.Type, a, t.Decl))
		}
		b.WriteString("\t\t\treturn func() string { return " + strings.Join(shown, " + ") + " }, func() error { return " + l.testFunc(t) + "(" + strings.Join(args, ", ") + ") }\n\t\t}\n")
		b.WriteString("\t\t" + ok + ", " + extra + " := " + l.helper("ReplayStored") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
		b.WriteString("\t\tif !" + l.helper("PruneTapes") + " {\n")
		b.WriteString("\t\t\tfor " + i + " = 1; " + ok + " && " + i + " <= " + strconv.Itoa(testCases) + "; " + i + "++ {\n")
		// The case's size grows with its number (QuickCheck's sized):
		// case i draws collections of up to i/4 elements at the top.
		b.WriteString("\t\t\t\t" + r + ".start(" + i + ")\n")
		b.WriteString("\t\t\t\t" + ok + " = " + l.helper("Prop") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
		b.WriteString("\t\t\t}\n\t\t}\n")
		b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + strconv.Quote("ok "+t.Name+" ("+strconv.Itoa(testCases)+" cases") + " + " + l.helper("ExtraNote") + "(" + extra + ") + \")\")\n")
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

// lawWitnessParams are the type parameters of a generic owner that take a
// witness in its law's function: those operations constrain, in order
// (check.LawProvider.Witnesses holds one for each).
func lawWitnessParams(own *check.Named) []*check.TypeParam {
	var out []*check.TypeParam
	for _, tp := range witnessParams(&check.Signature{TParams: own.TParams}) {
		if !isWireParam(tp) {
			out = append(out, tp)
		}
	}
	return out
}

// lawWitnessArgs are the witnesses a run of law passes at its provider
// p's instance, after the provider (lawDecl).
func (fc *funcCtx) lawWitnessArgs(p check.LawProvider, site syntax.Node) []string {
	out := make([]string, len(p.Witnesses))
	for i := range p.Witnesses {
		out[i] = fc.witnessValue(&p.Witnesses[i], site)
	}
	return out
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
	if law.ClaimEquation() {
		return // reported by the licence runner
	}
	fmtPkg := l.helper("fmt")
	title := l.lawTitle(law)
	if byLicence(law) {
		b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("law "+title+" runs as its licence run (ergo.laws): "+law.Unrun) + ")\n")
		return
	}
	if law.Unrun != "" {
		b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("skip law "+title+": "+law.Unrun) + ")\n")
		b.WriteString("\t" + l.helper("Record") + "(" + strconv.Quote("law "+title) + ", nil, " + strconv.Quote(law.Unrun) + ")\n")
		return
	}
	// A top-level law's pins and table rows (types.md, Laws 16 and 17)
	// run on the evaluator (eval/lawclauses.go); this binary does not
	// lower them, so it never runs such a law without them: it names the
	// law skipped, with where it runs.
	if d := law.Decl; law.Owner == nil && law.Machine == nil && (len(d.Pins) > 0 || d.Table != nil) {
		why := testsClausesUnlowered
		b.WriteString("\t" + fmtPkg + ".Println(" + strconv.Quote("skip law "+title+": "+why) + ")\n")
		b.WriteString("\t" + l.helper("Record") + "(" + strconv.Quote("law "+title) + ", nil, " + strconv.Quote(why) + ")\n")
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
		if law.Claimed() {
			return
		}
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
		// A run whose verdict ergo test found in its store (--cached;
		// lawcache) prints that verdict, marked, and does not run.
		b.WriteString("\tif !" + l.helper("CachedRun") + "(" + strconv.Quote(tg.label) + ") {\n")
		l.skippable(b, func() { l.lawTarget(b, law, tg.label, tg.b, scope, env, seed, failed, at) })
		b.WriteString("\t}\n")
	}
}

// testsClausesUnlowered is why the test binary skips a law with a pin or
// over clause: the evaluator runs its pins and rows, and the binary lowers
// neither.
const testsClausesUnlowered = "its pin or over clause runs on the evaluator (ergo test with every obligation evaluated), not in the test binary"

// skippable writes the run run writes into b inside a function that
// $Skippable calls: a skip in the run's body ends the run there
// (runtime.md, Tests 4), after $Case or $Prop printed its skip line, and
// the runner goes on with the next run.
func (l *lowerer) skippable(b *strings.Builder, run func()) {
	b.WriteString("\t" + l.helper("Skippable") + "(func() {\n")
	run()
	b.WriteString("\t})\n")
}

// lawTarget writes the run of law with the binding bd, reported as label.
func (l *lowerer) lawTarget(b *strings.Builder, law *check.Law, label string, bd []check.LawProvider, scope *namer, env, seed, failed, at string) {
	fmtPkg, conv := l.helper("fmt"), l.helper("strconv")
	tg := struct {
		label string
		b     []check.LawProvider
	}{label, bd}
	{
		if law.Rewrite != nil {
			l.rewriteRuns(b, law, tg.label, tg.b[0], scope, env, seed, failed, at)
			return
		}
		plan := testplan.Law(law, tg.b)
		// One rule for every law (Listed laws): a run whose values can
		// all be listed takes each once and is proved; else it draws.
		if l.listedRuns(b, law, tg.label, tg.b, scope, env, failed) {
			return
		}
		inner := newNamer(scope)
		r, ok, i, drawFn := inner.alloc("r"), inner.alloc("ok"), inner.alloc("i"), inner.alloc("draw")
		extra := ""
		if !law.Sometimes {
			extra = inner.alloc("extra")
		}
		name := strconv.Quote(tg.label) + ", " + at
		cases := testCases
		if l.postRun(law, tg.b) {
			cases = rewriteCases // from deep reached states (rewritePrefix)
		}
		b.WriteString("\t{\n")
		b.WriteString("\t\t" + r + " := " + l.helper("NewRand") + "(" + seed + ", " + strconv.Quote(tg.label) + ")\n")
		b.WriteString("\t\t" + r + ".env = " + env + "\n")
		b.WriteString("\t\t" + i + " := 0\n")
		if law.Sometimes {
			b.WriteString("\t\t" + drawFn + " := func() (func() string, func() (bool, error)) {\n")
		} else {
			b.WriteString("\t\t" + drawFn + " := func() (func() string, func() error) {\n")
		}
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
				call := strconv.Quote(sep + name + " = " + l.pkg.Qualified(ctor.Pkg, ctor.Name) + "(")
				if len(shownArgs) > 0 {
					call += " + " + strings.Join(shownArgs, ` + ", " + `)
				}
				shown = append(shown, call, strconv.Quote(")"))
			} else {
				b.WriteString("\t\t\t" + pv + " := " + l.genExpr(p.Type, r, strconv.Itoa(testDepth), inner, law.Decl) + "\n")
				shown = append(shown, strconv.Quote(sep+name+" = "), l.litExpr(p.Type, pv, law.Decl))
			}
			sep = ", "
			if p.Ptr {
				// A borrow provider: its operations take *P, so the run
				// binds the address of the case's P (types.md, Laws 10).
				return fc.convert(p.Conv, "&"+pv, law.Decl)
			}
			return fc.lawProvider(p, pv, law.Decl)
		}
		args := []string{"&" + e}
		callee := l.lawFunc(law)
		var copyArgs []check.Type // the instance a generic law runs at (lawCallee)
		generic := lawGenericOwner(law) != nil
		for k, s := range law.Slots {
			if s.Param < 0 && law.Claimed() {
				callee = l.claimLawCallee(law, tg.b[k])
				continue
			}
			if s.Param < 0 && generic {
				// A law of a generic operation type takes its provider
				// after the environment, at the instance the provider
				// fixes (lawDecl).
				args = append(args, provide(tg.b[k], "provider", "provider"))
				args = append(args, fc.lawWitnessArgs(tg.b[k], law.Decl)...)
				callee = l.lawCallee(law, lawGenericOwner(law), tg.b[k].Slot.TArgs) // mono.go
				copyArgs = tg.b[k].Slot.TArgs
				continue
			}
			if s.Param < 0 {
				bind = append(bind, e+"."+l.envField(s.Type)+" = "+provide(tg.b[k], "provider", "provider"))
				continue
			}
		}
		paramPlans := plan.Inputs
		offset := 0
		if len(paramPlans) > 0 && paramPlans[0].Param < 0 {
			paramPlans = paramPlans[1:]
			offset = 1
		}
		drawn := make([]string, len(plan.Inputs))
		admitted, distinct := "", "" // a searched case's flags (lawnear.go)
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
			draw := func(dst string, t check.Type) {
				if build := input.ClaimCtor; build != nil {
					l.drawClaimCtor(b, fc, law.Decl, dst, env, r, build, t)
				} else {
					b.WriteString("\t\t\t" + dst + " := " + l.genExpr(t, r, strconv.Itoa(testDepth), inner, law.Decl) + "\n")
				}
			}
			if sig := input.Callback; sig != nil {
				t := sig.Results[0]
				kind, x := inner.alloc("callbackClass"), inner.alloc("x")
				first, second := inner.alloc("firstResult"), inner.alloc("secondResult")
				b.WriteString("\t\t\t" + kind + " := " + r + ".stream.Intn(" + strconv.Itoa(testplan.CallbackVariants) + ")\n")
				draw(first, t)
				draw(second, t)
				formals := "_ *" + l.env() + ", "
				if len(sig.Params) == 2 {
					formals += "_ int, "
				}
				formals += x + " int"
				b.WriteString("\t\t\t" + a + " := func(" + formals + ") (" + fc.goType(t) + ", error) { " +
					"if " + kind + " == 1 || " + kind + " == 2 && " + x + "%2 != 0 || " + kind + " == 3 && " + x + " < 0 { return " + second +
					", nil }; return " + first + ", nil }\n")
				args = append(args, a)
				shown = append(shown, strconv.Quote(sep+v.Name+" = callback class "), conv+".Itoa("+kind+")")
				sep = ", "
				continue
			}
			if input.ClaimCtor != nil {
				draw(a, vt)
				args = append(args, a)
				shown = append(shown, strconv.Quote(sep+v.Name+" = "), l.litExpr(vt, a, law.Decl))
				sep = ", "
				continue
			}
			gen := l.genExpr(vt, r, strconv.Itoa(testDepth), inner, law.Decl)
			if input.Where != nil {
				gen = l.genRefined(vt, input.Where, r, strconv.Itoa(testDepth), inner, law.Decl)
			}
			drawn[k+offset] = a
			if adm := admissionOf(law, k); adm != nil {
				// A where over earlier parameters: found by search
				// (lawnear.go).
				if admitted == "" {
					admitted, distinct = inner.alloc("admitted"), inner.alloc("distinct")
					b.WriteString("\t\t\t" + admitted + ", " + distinct + " := true, false\n")
				}
				// The admission runs at the law's instance: its copy
				// there, as the law's (mono.go lawCallee).
				admCallee := l.lawFunc(adm)
				if own := lawGenericOwner(adm); own != nil && copyArgs != nil {
					admCallee = l.lawCallee(adm, own, copyArgs)
				}
				l.nearDraw(b, adm, k, a, vt, gen, args, bind, admCallee, e, env, r, admitted, distinct, inner, drawn, offset, law)
				args = append(args, a)
				shown = append(shown, strconv.Quote(sep+v.Name+" = "), l.litExpr(vt, a, law.Decl))
				sep = ", "
				continue
			}
			b.WriteString("\t\t\t" + a + " := " + l.tieExpr(plan, k+offset, drawn, vt, r, gen, law.Decl) + "\n")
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
		if admitted != "" {
			// A case its wheres do not admit is not run (lawnear.go).
			b.WriteString("\t\t\tif " + admitted + " { " + r + ".admitted++ }; if " + admitted + " && " + distinct + " { " + r + ".distinct++ }\n")
			prefix = "if !" + admitted + " { return nil }; " + prefix
		}
		if law.Sometimes {
			prefixExist := prefix
			if admitted != "" {
				prefixExist = "if !" + admitted + " { return false, nil }; " + prefixExist[len("if !"+admitted+" { return nil }; "):]
			}
			body := e + " := *" + env + "; " + strings.Join(append(bind, ""), "; ") + prefixExist +
				"return " + callee + "(" + strings.Join(args, ", ") + ")"
			b.WriteString("\t\t\treturn func() string { return " + strings.Join(shown, " + ") + " }, func() (bool, error) { " + body + " }\n\t\t}\n")
			hasSometimes := l.emitSometimesBegin(b, "\t\t", law)
			found, witness := inner.alloc("found"), inner.alloc("witness")
			b.WriteString("\t\t" + ok + ", " + found + ", " + witness + " := true, false, \"\"\n")
			b.WriteString("\t\tfor " + i + " = 1; " + ok + " && !" + found + " && " + i + " <= " + strconv.Itoa(cases) + "; " + i + "++ {\n")
			b.WriteString("\t\t\t" + r + ".start(" + i + ")\n")
			b.WriteString("\t\t\t" + ok + ", " + found + ", " + witness + " = " + l.helper("PropExist") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
			b.WriteString("\t\t}\n")
			b.WriteString("\t\tif " + ok + " && !" + found + " {\n")
			b.WriteString("\t\t\t" + ok + " = false\n")
			b.WriteString("\t\t\t" + r + ".failure = " + strconv.Quote(fmt.Sprintf("no witness found across %d cases", cases)) + "\n")
			b.WriteString("\t\t\t" + fmtPkg + ".Println(" + strconv.Quote(fmt.Sprintf("FAIL %s: no witness found across %d cases", tg.label, cases)) + ")\n")
			b.WriteString("\t\t}\n")
			if hasSometimes {
				b.WriteString("\t\tif " + ok + " {\n\t\t\t" + ok + " = " + l.helper("SometimesCheck") + "(" + strconv.Quote(tg.label) + ", " + r + ".cases, " + r + ")\n\t\t} else {\n\t\t\t_, _, _ = " + l.rt() + ".LawSometimesEnd()\n\t\t}\n")
			}
			b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + strconv.Quote("ok "+tg.label+" (witness found at ") + " + " + witness + " + \")\")\n")
			b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n")
			b.WriteString("\t\t\t" + l.replayLine(law, strconv.Quote("--seed ")+" + "+conv+".FormatUint("+seed+", 10)") + "\n\t\t}\n")
			b.WriteString("\t\t" + l.helper("Record") + "(" + strconv.Quote(tg.label) + ", " + r + ", \"\")\n\t}\n")
			return
		}
		body := e + " := *" + env + "; " + strings.Join(append(bind, ""), "; ") + prefix +
			held + ", " + err + " := " + callee + "(" + strings.Join(args, ", ") + "); if " + err + " != nil { return " + err + " }; if !" + held + " { " + l.helper("Refuted") + "(" + at + ") }; return nil"
		b.WriteString("\t\t\treturn func() string { return " + strings.Join(shown, " + ") + " }, func() error { " + body + " }\n\t\t}\n")
		hasSometimes := l.emitSometimesBegin(b, "\t\t", law)
		b.WriteString("\t\t" + ok + ", " + extra + " := " + l.helper("ReplayStored") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
		b.WriteString("\t\tif !" + l.helper("PruneTapes") + " {\n")
		b.WriteString("\t\t\tfor " + i + " = 1; " + ok + " && " + i + " <= " + strconv.Itoa(cases) + "; " + i + "++ {\n")
		b.WriteString("\t\t\t\t" + r + ".start(" + i + ")\n")
		b.WriteString("\t\t\t\t" + ok + " = " + l.helper("Prop") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
		b.WriteString("\t\t\t}\n\t\t}\n")
		if hasSometimes {
			b.WriteString("\t\tif " + ok + " && !" + l.helper("PruneTapes") + " {\n\t\t\t" + ok + " = " + l.helper("SometimesCheck") + "(" + strconv.Quote(tg.label) + ", " + r + ".cases, " + r + ")\n\t\t} else {\n\t\t\t_, _, _ = " + l.rt() + ".LawSometimesEnd()\n\t\t}\n")
		}
		okLine := strconv.Quote(fmt.Sprintf("ok %s (%d cases", tg.label, cases)) + " + " + l.helper("ExtraNote") + "(" + extra + ") + \")\""
		if l.postRun(law, tg.b) {
			okLine = strconv.Quote(fmt.Sprintf("ok %s (%d cases, prefixes up to ", tg.label, cases)) + " + " + conv + ".Itoa(" + r + ".deepest) + " + strconv.Quote(" operations") + " + " + l.helper("ExtraNote") + "(" + extra + ") + \")\""
		}
		if admitted != "" {
			l.nearReport(b, law, tg.label, cases, r, ok)
			okLine = strconv.Quote(fmt.Sprintf("ok %s (%d cases, ", tg.label, cases)) + " + " + conv + ".Itoa(" + r + ".distinct) + " + strconv.Quote(" with distinct admitted values") + " + " + l.helper("ExtraNote") + "(" + extra + ") + \")\""
		}
		b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + okLine + ")\n")
		b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n")
		b.WriteString("\t\t\t" + l.replayLine(law, strconv.Quote("--seed ")+" + "+conv+".FormatUint("+seed+", 10)") + "\n\t\t}\n")
		b.WriteString("\t\t" + l.helper("Record") + "(" + strconv.Quote(tg.label) + ", " + r + ", \"\")\n\t}\n")
	}
}

func (l *lowerer) drawClaimCtor(b *strings.Builder, fc *funcCtx, site syntax.Node, dst, env, r string, build *check.LawProvider, result check.Type) {
	ctor := build.ClaimCtor
	sig := *ctor.Sig
	sig.Params = make([]*check.Var, len(build.ClaimCtorParams))
	for i, t := range build.ClaimCtorParams {
		p := *ctor.Sig.Params[i]
		p.Type = t
		sig.Params[i] = &p
	}
	sig.Results = []check.Type{result}
	call := fc.funcValue(ctor, &sig, site, &check.Instance{Func: ctor, TypeArgs: build.ClaimCtorArgs})
	args := []string{env}
	for _, t := range build.ClaimCtorParams {
		args = append(args, l.genExpr(t, r, strconv.Itoa(testDepth), fc.scope, site))
	}
	b.WriteString("\t\t\t" + dst + ", _ := " + call + "(" + strings.Join(args, ", ") + ")\n")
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

// byLicence reports a rewrite law in scope that its cases cannot draw (a
// function parameter): its licence run decides it, which ergo test runs as
// it writes the ledger and which fails the test when skipped (AC10,
// LICENCE-ADT). The runner prints a note for it and counts it neither as a
// run nor as a skip.
func byLicence(law *check.Law) bool {
	return law.Unrun != "" && law.TopRewrite() != nil
}

// lawCounts are the runs of the law that count in the runner's total, and
// the runs it skips: one per binding of its slots, and one per context it
// runs under.
func lawCounts(r check.LawRun) (runs, skips int) {
	if r.Law.ClaimEquation() || byLicence(r.Law) {
		return 0, 0
	}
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

// harness is the test build's fixed Go: the assert, the case runner, the
// generator's source of randomness and the seed flag. Every package name
// it uses is a reserved helper or one of the two runtime imports ($Runtime,
// $Task); its locals name nothing else.
func (l *lowerer) harness() string {
	names := map[string]string{"Runtime": l.rt(), "Task": l.taskPkg(), "Depth": strconv.Itoa(testDepth)}
	for _, h := range testHelpers {
		names[h.key] = l.helper(h.key)
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	// Replace longer keys first, so no key eats a longer one it begins.
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	pairs := []string{}
	for _, k := range keys {
		pairs = append(pairs, "$"+k, names[k])
	}
	return strings.NewReplacer(pairs...).Replace(harnessGo + harnessReachGo)
}

const harnessGo = `// $TestAmbient is the test runner's provider of TestAmbient (rows.md,
// Test's ambient): the folder of one case, which the with or the law case that
// builds the context made and removes when the case ends.
type $TestAmbient struct{ dir *$Runtime.TestDirectory }

func (a $TestAmbient) folder(_ *$Task.Task) *$Runtime.TestDirectory { return a.dir }

// end releases the case's folder: the IR defers it (ir_with.go testAmbient).
func (a $TestAmbient) end() { a.dir.End() }

type $TestLoopback struct{}

func ($TestLoopback) loopbackOnly(_ *$Task.Task) {}

// $Assertion is a failed assert, the panic that ends its case (196l).
// A refuted law is one too: its what is "law refuted", not "assert failed".
// report, when given, is the whole of a harnessed test's report ($Reported).
type $Assertion struct{ at, text, what, declaration, report string }

func (a $Assertion) String() string {
	if a.report != "" {
		return a.report
	}
	what := a.what
	if what == "" {
		what = "assert failed"
	}
	text := what + " at " + a.at + ": " + a.text
	if a.declaration != "" {
		text += "\n\tlaw declared at " + a.declaration
	}
	return text
}

func $AssertFail(at, text string) { panic($Assertion{at: at, text: text}) }

func $AlwaysFail(at, text string) { panic($Assertion{at: at, text: text, what: "always failed"}) }

func $SometimesCheck(label string, cases int, r *$Rand) bool {
	site, expr, ok := $Runtime.LawSometimesEnd()
	if ok {
		return true
	}
	msg := site + ": sometimes " + expr + " was never true across " + $strconv.Itoa(cases) + " cases"
	if r != nil {
		r.failure = msg
	}
	$fmt.Println("FAIL " + label + ": " + msg)
	return false
}

// $Reported fails a harnessed test with its harness's message as the
// whole report (check.CallTestReport).
func $Reported(text string) { panic($Assertion{report: text}) }

// $Refuted ends a false law at its failing expression. declaration, when
// given, is related information, not the primary failure position.
func $Refuted(at string, declaration ...string) {
	a := $Assertion{at: at, text: "the law is false", what: "law refuted"}
	if len(declaration) > 0 { a.declaration = declaration[0] }
	panic(a)
}

// $AssertDiff is the line diff of a failed comparison of two strings, when
// they differ and either holds more than one line: a line feed, then each line of the
// longest common subsequence of their lines as "  " + line, a line only the
// left holds as "- " + line and one only the right holds as "+ " + line.
// One-line strings need none: the two literals show them.
func $AssertDiff(a, b string) string {
	if a == b || (!$strings.Contains(a, "\n") && !$strings.Contains(b, "\n")) {
		return ""
	}
	x, y := $strings.Split(a, "\n"), $strings.Split(b, "\n")
	// lcs[i][j] is the length of the longest common subsequence of x[i:]
	// and y[j:].
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var out $strings.Builder
	out.WriteString("\n--- left\n+++ right")
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			out.WriteString("\n  " + x[i])
			i, j = i+1, j+1
		case j == len(y) || (i < len(x) && lcs[i+1][j] >= lcs[i][j+1]):
			out.WriteString("\n- " + x[i])
			i++
		default:
			out.WriteString("\n+ " + y[j])
			j++
		}
	}
	return out.String()
}

// $Defected is whether a case or law printed a defect's FAIL line: the
// run's summary then exits 2, as a run with a defect does (runtime.md,
// Tests 3; docs/decisions.md 2026-12-06).
var $Defected bool

// $DefectExit is exit's first defect that is not the case's own assert:
// when an exit action defects after an assert began the unwind, the assert
// is a defect reason beside the real one, and the real defect is the one
// the FAIL line names (E3a M3: the defect wins).
func $DefectExit(exit error) error {
	c, ok := exit.(*$Task.Cause)
	if !ok || c == nil {
		return exit
	}
	for _, r := range c.Reasons {
		if r.Kind != $Task.KindDefect {
			continue
		}
		v := r.Value
		if p, isPanic := v.(*$Runtime.Panic); isPanic {
			v = p.Value
		}
		if _, isAssert := v.($Assertion); isAssert {
			continue
		}
		return &$Task.Cause{Reasons: []$Task.Reason{r}}
	}
	return exit
}

// $Defect prints the FAIL line of the defect exit err, which failed the case
// or law named name with the argument text args: the runtime's reason and
// the faulting expression's site, as the runtime report names them. The run
// goes on, and its summary exits 2. A drawn case goes through $DefectDrawn,
// whose line names its replay command as the evaluator's does.
func $Defect(name string, args func() string, exit error) {
	$fmt.Println("FAIL " + name + $Where(args) + ": " + $Runtime.DefectReport($DefectExit(exit)))
	$Defected = true
}

// $DefectDrawn prints the FAIL line of a drawn case's defect, name, with
// the case text args and, for a test, the command that replays the seed,
// as $Prop's refuted line names it (the evaluator writes both the same
// way). A law's replay is a line of its own, which the law's run prints
// ($Replay), so a law keeps $Defect's line.
func $DefectDrawn(name string, args func() string, r *$Rand, exit error) {
	text := ""
	if args != nil {
		text = args()
	}
	if $Receipt.source != "" && !$strings.HasPrefix(name, "law ") {
		text += "; replay: ergo test " + $Receipt.source + " --seed " + $strconv.FormatUint(r.seed, 10)
	}
	$fmt.Println("FAIL " + name + " (" + text + "): " + $Runtime.DefectReport($DefectExit(exit)))
	$Defected = true
}

// $Case runs one case of the test name, declared at at, on the task t. A
// typed failure that escapes the body fails it: it prints a FAIL line that
// names the failure and the test's site, and returns false. A
// panic is read as the exit that survived the body's unwinding
// ($Runtime.Capture): when its reasons are failed asserts, with typed
// failures beside them, the case fails with the first assert. Any other
// exit, a defect an exit action raised after an assert began the unwind
// included, prints the defect's FAIL line with its reason and site and
// fails the case; the run goes on and its summary exits 2.
func $Case(t *$Task.Task, name, at string, args func() string, body func() error) bool {
	msg, kind, exit := $Try(t, at, body)
	switch kind {
	case 0:
		return true
	case 3:
		$Defect(name, args, exit)
		return false
	case 4:
		$Skipping(name, msg)
	}
	$fmt.Println("FAIL " + name + $Where(args) + ": " + msg)
	return false
}

func $CaseExist(t *$Task.Task, name, at string, args func() string, body func() (bool, error)) (bool, bool) {
	var held bool
	msg, kind, exit := $Try(t, at, func() error {
		var err error
		held, err = body()
		return err
	})
	switch kind {
	case 0:
		return true, held
	case 3:
		$Defect(name, args, exit)
		return false, false
	case 4:
		$Skipping(name, msg)
	}
	$fmt.Println("FAIL " + name + $Where(args) + ": " + msg)
	return false, false
}

// $Try runs one case's body on the task t and says how it ended, printing
// nothing: kind 0 when it held, 1 for a failed assert or a refuted law
// (msg is the assert's text), 2 for a typed failure that escaped the body
// declared at at, 4 for a skip (msg is its reason), 3 for any other
// exit (a defect), which exit holds. A
// body that held a Script call and never released it fails with kind 1
// and the report that names the Script and the operation (stdlib.md,
// Testing 12); every exit empties the report for the next case.
// $LastEvidence holds the structured case evidence taken at the end of the
// most recent $Try call.
var $LastEvidence $Runtime.CaseEvidence

// $ApplyEvidence merges ev into r, downgrading proof to bounded tested
// evidence whenever any structured case evidence was submitted.
func $ApplyEvidence(r *$Rand, ev $Runtime.CaseEvidence) {
	if !ev.Active || r == nil {
		return
	}
	r.hasEvidence = true
	r.evTested += ev.Tested
	r.evMatched += ev.Matched
	r.evPlanned += ev.Planned
	if r.evScope == "" {
		r.evScope = ev.Scope
	} else if ev.Scope != "" && ev.Scope != r.evScope {
		r.evScope += "; " + ev.Scope
	}
	if r.evSummary == "" {
		r.evSummary = ev.Summary
	} else if ev.Summary != "" {
		r.evSummary += "; " + ev.Summary
	}
	if ev.Refuted {
		r.evRefuted = true
		if r.evReason == "" {
			r.evReason = ev.Reason
		}
	}
	if ev.Incomplete {
		r.evIncomplete = true
		if r.evReason == "" {
			r.evReason = ev.Reason
		}
	}
}

// $FinishListedLaw finalizes a passing finite-domain law run: if the case
// submitted structured bounded evidence, the verdict is downgraded to tested
// (never proved); otherwise it is proved over the listed domain.
func $FinishListedLaw(label string, cases int, r *$Rand) {
	if r != nil && r.hasEvidence {
		r.proved = false
		summary := r.evSummary
		if summary == "" {
			summary = $strconv.Itoa(r.evTested) + " tested"
		}
		$fmt.Println("ok " + label + " (tested: " + summary + ")")
		return
	}
	if r != nil {
		r.proved = true
	}
	if cases == 1 {
		$fmt.Println("ok " + label + " (proved: 1 case)")
	} else {
		$fmt.Println("ok " + label + " (proved: all " + $strconv.Itoa(cases) + " cases)")
	}
}

func $Try(t *$Task.Task, at string, body func() error) (msg string, kind int, exit error) {
	$Runtime.CaseEvidenceReset()
	$LastEvidence = $Runtime.CaseEvidence{}
	done := false
	defer func() {
		ev := $Runtime.CaseEvidenceTake()
		$LastEvidence = ev
		held := $Runtime.ScriptHeldTake()
		if done {
			if kind == 0 && held != "" {
				msg, kind = held, 1
			}
			if kind == 0 && ev.Active && ev.Refuted {
				reason := ev.Reason
				if reason == "" {
					reason = "bounded campaign refuted"
				}
				msg, kind = "refuted bounded campaign: "+reason, 1
			} else if kind == 0 && ev.Active && ev.Incomplete {
				reason := ev.Reason
				if reason == "" {
					reason = "bounded campaign hit a hard cap"
				}
				msg, kind = "incomplete bounded campaign: "+reason, 1
			}
			return
		}
		exit = $Runtime.Capture(t, recover())
		if a, failed := $Asserted(exit); failed {
			msg, kind, exit = a.String(), 1, nil
			return
		}
		if why, skipped := $SkipOf(exit); skipped {
			msg, kind, exit = why, 4, nil
			return
		}
		kind = 3
	}()
	err := body()
	done = true
	if err != nil {
		return "a failure escaped the test at " + at + ": " + err.Error(), 2, nil
	}
	return "", 0, nil
}

// $Prop runs one drawn case of the property or law name, declared at at:
// draw draws the case's arguments from r and returns its report text and
// its body. A case that fails (kind 1 or 2) is shrunk ($Runtime.ShrinkTape,
// at most 500 replays): its draws are replayed from smaller tapes, quietly,
// while it fails the same way, and the FAIL line shows the smallest case,
// then the drawn one and the replay command. A defect is never shrunk: it
// stops the run as $Case says.
func $Prop(t *$Task.Task, name, at string, r *$Rand, draw func() (func() string, func() error)) bool {
	r.stream.Record()
	r.cases++
	var args func() string
	msg, kind, exit := $Try(t, at, func() error {
		var body func() error
		args, body = draw()
		return body()
	})
	$ApplyEvidence(r, $LastEvidence)
	switch kind {
	case 0:
		return true
	case 3:
		$DefectDrawn(name, args, r, exit)
		if args != nil {
			r.failure = args()
		}
		return false
	case 4:
		$Skipping(name, msg)
	}
	drawn := r.stream.Tape()
	replay := func(c []uint64) (func() string, string, int) {
		r.stream.Replay(c)
		var shown func() string
		m, k, _ := $Try(t, at, func() error {
			var body func() error
			shown, body = draw()
			return body()
		})
		return shown, m, k
	}
	best, _ := $Runtime.ShrinkTape(drawn, func(c []uint64) bool {
		_, _, k := replay(c)
		return k == kind
	}, 500)
	shown, smsg, skind := args, msg, kind
	steps := len(best) != len(drawn)
	for i := 0; !steps && i < len(best); i++ {
		steps = best[i] != drawn[i]
	}
	if steps {
		shown, smsg, skind = replay(best)
		if skind != kind { // not deterministic: report the drawn case
			shown, smsg, steps = args, msg, false
		}
	}
	r.stream.EndReplay()
	r.failure = shown()
	// One line, as an unshrunk FAIL line: the smallest case, the drawn
	// arguments when they differ, and the replay command when ergo test
	// named the source. A law's replay is a line of its own, which reruns
	// the law alone ($Replay, X1b).
	text := r.failure
	if drawn := args(); steps && drawn != text {
		if i := $strings.Index(drawn, ": "); i >= 0 {
			drawn = drawn[i+2:]
		}
		text += "; shrunk from: " + drawn
	}
	if $Receipt.source != "" && !$strings.HasPrefix(name, "law ") {
		text += "; replay: ergo test " + $Receipt.source + " --seed " + $strconv.FormatUint(r.seed, 10)
	}
	if $os.Getenv("ERGO_RECORD_TAPES") == "1" {
		$fmt.Fprintln($os.Stderr, "ergo:tape "+name+"\t"+$EncodeTape(best))
	}
	$fmt.Println("FAIL " + name + " (" + text + "): " + smsg)
	return false
}

func $PropExist(t *$Task.Task, name, at string, r *$Rand, draw func() (func() string, func() (bool, error))) (bool, bool, string) {
	r.stream.Record()
	r.cases++
	var args func() string
	var held bool
	msg, kind, exit := $Try(t, at, func() error {
		var body func() (bool, error)
		args, body = draw()
		var err error
		held, err = body()
		return err
	})
	$ApplyEvidence(r, $LastEvidence)
	switch kind {
	case 0:
		if held {
			w := ""
			if args != nil {
				w = args()
			}
			return true, true, w
		}
		return true, false, ""
	case 3:
		$DefectDrawn(name, args, r, exit)
		if args != nil {
			r.failure = args()
		}
		return false, false, ""
	case 4:
		$Skipping(name, msg)
	}
	drawn := r.stream.Tape()
	replay := func(c []uint64) (func() string, string, int) {
		r.stream.Replay(c)
		var shown func() string
		m, k, _ := $Try(t, at, func() error {
			var body func() (bool, error)
			shown, body = draw()
			_, err := body()
			return err
		})
		return shown, m, k
	}
	best, _ := $Runtime.ShrinkTape(drawn, func(c []uint64) bool {
		_, _, k := replay(c)
		return k == kind
	}, 500)
	shown, smsg, skind := args, msg, kind
	steps := len(best) != len(drawn)
	for i := 0; !steps && i < len(best); i++ {
		steps = best[i] != drawn[i]
	}
	if steps {
		shown, smsg, skind = replay(best)
		if skind != kind {
			shown, smsg, steps = args, msg, false
		}
	}
	r.stream.EndReplay()
	r.failure = shown()
	text := r.failure
	if drawn := args(); steps && drawn != text {
		if i := $strings.Index(drawn, ": "); i >= 0 {
			drawn = drawn[i+2:]
		}
		text += "; shrunk from: " + drawn
	}
	$fmt.Println("FAIL " + name + " (" + text + "): " + smsg)
	return false, false, ""
}

type $StoredTape struct {
	stale  bool
	digest string
	tape   []uint64
}

var $StoredTapes map[string][]$StoredTape
var $PruneTapes bool

func $EncodeTape(tape []uint64) string {
	if len(tape) == 0 {
		return "-"
	}
	parts := make([]string, len(tape))
	for i, v := range tape {
		parts[i] = $strconv.FormatUint(v, 16)
	}
	return $strings.Join(parts, ",")
}

func $ExtraNote(n int) string {
	if n <= 0 {
		return ""
	}
	return ", " + $strconv.Itoa(n) + " extra case(s): digest changed"
}

func $ReplayStored(t *$Task.Task, name, at string, r *$Rand, draw func() (func() string, func() error)) (bool, int) {
	list := $StoredTapes[name]
	extra := 0
	for idx, sc := range list {
		r.start(0)
		r.stream.Replay(sc.tape)
		var args func() string
		msg, kind, exit := $Try(t, at, func() error {
			var body func() error
			args, body = draw()
			return body()
		})
		r.stream.EndReplay()
		switch kind {
		case 0:
			if sc.stale {
				extra++
			}
			if $PruneTapes {
				$fmt.Fprintln($os.Stderr, "ergo:tape-pass "+name+"\t"+$strconv.Itoa(idx))
			}
			continue
		case 3:
			$Defect(name, args, exit)
			if args != nil {
				r.failure = args()
			}
			return false, extra
		case 4:
			$Skipping(name, msg)
		}
		best := append([]uint64(nil), sc.tape...)
		shown, smsg := args, msg
		if sc.stale {
			replay := func(c []uint64) (func() string, string, int) {
				r.stream.Replay(c)
				var sh func() string
				m, k, _ := $Try(t, at, func() error {
					var body func() error
					sh, body = draw()
					return body()
				})
				return sh, m, k
			}
			b2, _ := $Runtime.ShrinkTape(sc.tape, func(c []uint64) bool {
				_, _, k := replay(c)
				return k == kind
			}, 500)
			if sh2, m2, k2 := replay(b2); k2 == kind {
				best, shown, smsg = b2, sh2, m2
			}
			r.stream.EndReplay()
		}
		if $os.Getenv("ERGO_RECORD_TAPES") == "1" {
			$fmt.Fprintln($os.Stderr, "ergo:tape "+name+"\t"+$EncodeTape(best))
		}
		rawArgs := shown()
		argTail := ""
		if ci := $strings.Index(rawArgs, ": "); ci >= 0 {
			argTail = rawArgs[ci:]
		}
		label := "case 0, stored case"
		if sc.stale {
			label = "case 0, extra case, digest changed"
		}
		r.failure = label + argTail
		$fmt.Println("FAIL " + name + " (" + r.failure + "): " + smsg)
		return false, extra
	}
	return true, extra
}

// $Receipt is the run's law receipt (L10): --receipt names its file, and
// --source and --revision, which ergo test passes, name what ran. laws
// holds one JSON object per law run, in report order.
var $Receipt struct {
	path, source, revision string
	laws                   []string
}

// $Record adds the law run label to the receipt: proved (a listed run that
// held for every value), tested, refuted with its counterexample (shrunk
// when drawn), or skipped with why (r nil).
func $Record(label string, r *$Rand, why string) {
	rec := "{\"run\": " + $JSON(label)
	switch {
	case r == nil:
		rec += ", \"status\": \"skipped\", \"why\": " + $JSON(why)
	case r.skip != "" && r.failure == "":
		rec += ", \"status\": \"skipped\", \"why\": " + $JSON(r.skip)
	case r.hasEvidence && r.evIncomplete && !r.evRefuted && r.failure == "":
		rec += ", \"status\": \"incomplete\", \"cases\": " + $strconv.Itoa(r.cases) + ", \"why\": " + $JSON(r.evReason)
	case r.failure != "":
		if r.hasEvidence && r.evIncomplete && !r.evRefuted {
			rec += ", \"status\": \"incomplete\", \"cases\": " + $strconv.Itoa(r.cases) + ", \"why\": " + $JSON(r.evReason) + ", \"counterexample\": " + $JSON(r.failure)
		} else {
			rec += ", \"status\": \"refuted\", \"cases\": " + $strconv.Itoa(r.cases) + ", \"counterexample\": " + $JSON(r.failure)
		}
	case r.proved && !r.hasEvidence:
		rec += ", \"status\": \"proved\", \"cases\": " + $strconv.Itoa(r.cases)
	default:
		rec += ", \"status\": \"tested\", \"cases\": " + $strconv.Itoa(r.cases)
	}
	if r != nil && r.hasEvidence {
		rec += ", \"evidence\": {\"tested\": " + $strconv.Itoa(r.evTested) +
			", \"matched\": " + $strconv.Itoa(r.evMatched) +
			", \"planned\": " + $strconv.Itoa(r.evPlanned) +
			", \"scope\": " + $JSON(r.evScope) +
			", \"summary\": " + $JSON(r.evSummary) +
			", \"complete\": " + $strconv.FormatBool(!r.evIncomplete && !r.evRefuted) + "}"
	}
	if r != nil && r.rewrite && !r.hasEvidence {
		insts := make([]string, len(r.instances))
		for i, s := range r.instances {
			insts[i] = $JSON(s)
		}
		rec += ", \"rewrite\": true, \"admitted\": " + $strconv.Itoa(r.admitted) + ", \"deepest\": " + $strconv.Itoa(r.deepest) + ", \"instances\": [" + $strings.Join(insts, ", ") + "]"
	}
	$Receipt.laws = append($Receipt.laws, rec+"}")
}

// $RecordSearch adds a reachability law's run label to the receipt (L10,
// Machine laws): refuted with the counterexample when it failed, else
// proved when the search proved it, else tested; search is the search's
// report, as its ok line shows it.
func $RecordSearch(label string, held bool, search, where string) {
	rec := "{\"run\": " + $JSON(label)
	switch {
	case !held:
		rec += ", \"status\": \"refuted\", \"counterexample\": " + $JSON(where)
	case $strings.HasPrefix(search, "proved"):
		rec += ", \"status\": \"proved\", \"search\": " + $JSON(search)
	default:
		rec += ", \"status\": \"tested\", \"search\": " + $JSON(search)
	}
	$Receipt.laws = append($Receipt.laws, rec+"}")
}

// $WriteReceipt writes the receipt when --receipt asked for one: schema 1,
// the source, its revision, the seed, the target and the law runs. A
// drawn law that holds is tested, not proved; only a listed run, which
// takes every value, is proved.
func $WriteReceipt(seed uint64) error {
	if $Receipt.path == "" {
		return nil
	}
	laws := ""
	if len($Receipt.laws) > 0 {
		laws = "\n    " + $strings.Join($Receipt.laws, ",\n    ") + "\n  "
	}
	text := "{\n  \"schema\": 1,\n  \"source\": " + $JSON($Receipt.source) + ",\n  \"revision\": " + $JSON($Receipt.revision) +
		",\n  \"seed\": " + $strconv.FormatUint(seed, 10) + ",\n  \"target\": \"go\",\n  \"laws\": [" + laws + "]\n}\n"
	return $os.WriteFile($Receipt.path, []byte(text), 0o644)
}

// $JSON is s as a JSON string: quotes, backslashes and control bytes
// escaped, and a byte that is not UTF-8 written as U+FFFD.
func $JSON(s string) string {
	var b $strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteRune(c)
		case c < 0x20:
			b.WriteString("\\u00")
			b.WriteByte("0123456789abcdef"[c>>4])
			b.WriteByte("0123456789abcdef"[c&15])
		default:
			b.WriteRune(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// $Asserted is the first failed assert of exit, when every reason of exit is
// a failed assert or a typed failure and one is an assert. A failed assert
// is a defect whose value is an $Assertion: the panic itself, or the record
// a boundary made of it.
func $Asserted(exit error) (first $Assertion, failed bool) {
	c, isCause := exit.(*$Task.Cause)
	if !isCause || c == nil {
		return first, false
	}
	for _, r := range c.Reasons {
		switch r.Kind {
		case $Task.KindFailure:
		case $Task.KindDefect:
			v := r.Value
			if p, isPanic := v.(*$Runtime.Panic); isPanic {
				v = p.Value
			}
			a, isAssert := v.($Assertion)
			if !isAssert {
				return first, false
			}
			if !failed {
				first, failed = a, true
			}
		default:
			return first, false
		}
	}
	return first, failed
}

// $SkipNote is the panic of skip "reason" (runtime.md, Tests 4), which
// $SkipNow raises: it ends its case, and $Try reads it as a skip.
type $SkipNote struct{ why string }

// $SkipNow is skip "reason": it ends the running case as skipped.
func $SkipNow(why string) { panic($SkipNote{why: why}) }

// $SkipOf is the reason of the skip that ended a case, when every reason
// of exit is that skip (a with's release that failed beside it is a
// defect, which stops the run).
func $SkipOf(exit error) (why string, skipped bool) {
	c, isCause := exit.(*$Task.Cause)
	if !isCause || c == nil || len(c.Reasons) != 1 || c.Reasons[0].Kind != $Task.KindDefect {
		return "", false
	}
	v := c.Reasons[0].Value
	if p, isPanic := v.(*$Runtime.Panic); isPanic {
		v = p.Value
	}
	s, isSkip := v.($SkipNote)
	return s.why, isSkip
}

// $Skipped counts the runs a skip ended (runtime.md, Tests 4): the
// summary counts each as a skip, not as a test.
var $Skipped int

// $SkipRun is the panic that carries a skipped run from its case to the
// run's $Skippable.
type $SkipRun struct{}

// $Skipping ends the run name, a case of which skip ended with
// why: it prints the skip line, records a law run's receipt entry as
// skipped, and unwinds to the run's $Skippable, so the rest of its cases
// do not run and no ok or FAIL line follows.
func $Skipping(name, why string) {
	$fmt.Println("skip " + name + ": " + why)
	if $strings.HasPrefix(name, "law ") {
		$Record(name, nil, why)
	}
	$Skipped++
	panic($SkipRun{})
}

// $Skippable runs one test's or one law run's code, which a skip
// ends early ($Skipping); any other panic goes on.
func $Skippable(run func()) {
	defer func() {
		if p := recover(); p != nil {
			if _, skipped := p.($SkipRun); !skipped {
				panic(p)
			}
		}
	}()
	run()
}

func $Where(args func() string) string {
	if args == nil {
		return ""
	}
	return " (" + args() + ")"
}

// $Rand draws a property's arguments: splitmix64, so a seed replays every
// case. size is the case's size, set by the runner before each case: case
// i of 100 has size i/4, so collections grow with the run (QuickCheck's
// sized). env is the test runner's environment, which a constructor that a
// generator calls runs in (check/tests.go rule 3): it has no rows, so it
// reads only the task. world is the case's values of the builders with no
// parameters (check/builders.go rule 4), by builder.
//
// Every draw goes through next, which records it on the case's tape. A
// shrink ($Prop) replays a case from an edited tape (replay; past its end
// a draw is 0), and each generator maps a zero draw to its simplest value:
// 0, 0.0, false, an empty string, slice or Map, a union's first variant.
// failure and cases are the run's report, which $Record reads, and
// proved, set by a listed run.
type $Rand struct {
	stream  *$testgen.Stream
	seed    uint64
	size    int // compatibility with the context runner's case boundary
	env     any
	cases   int
	failure string
	proved  bool
	// A rewrite law's run (rewritelaw.go): the cases its guard admitted,
	// and the site instances among its cases, which its receipt entry
	// lists.
	rewrite   bool
	admitted  int
	instances []string
	// deepest is the longest drawn prefix of a rewrite or post law's
	// run: the depth of the states its cases reached.
	deepest int
	// A run with a where over earlier parameters (lawnear.go): the
	// admitted cases whose searched values differ from their sources,
	// and the reason it is a skip when none did.
	distinct int
	skip     string
	// Structured bounded-testing evidence submitted by the law's case(s).
	hasEvidence  bool
	evTested     int
	evMatched    int
	evPlanned    int
	evScope      string
	evSummary    string
	evRefuted    bool
	evIncomplete bool
	evReason     string
}

// start begins case i of a run: its size is i/4, and its world is empty,
// so no case sees another's file system or output.
func (r *$Rand) start(i int) {
	r.stream.Start(i)
	r.size = i / 4
}

// built is the case's one value of the builder key, which build makes on
// the case's first use of it.
func (r *$Rand) built(key string, build func() any) any {
	return r.stream.Built(key, build)
}

// $NewRand is the generator of the test name under seed: each property
// draws its own stream, so adding a test changes no other test's cases.
func $NewRand(seed uint64, name string) *$Rand {
	return &$Rand{stream: $testgen.New(seed, name), seed: seed}
}

// next is a draw of any 64 bits; intn records its draw reduced below n, so
// a shrink lowering a recorded draw lowers the value it gives.
func (r *$Rand) next() uint64 {
	return r.stream.Next()
}

func (r *$Rand) intn(n int) int { return r.stream.Intn(n) }

func (r *$Rand) bool() bool { return r.stream.Bool() }

// The stream owns the seed mixer, every primitive distribution and the
// case's tape.
func (r *$Rand) i64() int64 {
	return r.stream.I64()
}

// integer is i64 narrowed to bits (0: int), recorded on the tape as sign
// and magnitude so a shrink moves toward zero (testgen.Stream.Integer).
func (r *$Rand) integer(bits uint, signed bool) uint64 {
	return r.stream.Integer(bits, signed)
}

// f64 is always finite: a small half-integer half the time.
func (r *$Rand) f64() float64 {
	return r.stream.F64()
}

// str is a string biased to short ones: half the time 0..5 units, else
// 0..size. Each unit is drawn from a class a codec treats apart, so every
// class appears in a run: half the time a rune of a fixed set, else a quote, a
// backslash, a control byte (0x00..0x1F), DEL, a byte that is not UTF-8
// (a lone continuation byte 0x80..0xBF, or 0xFE or 0xFF), an astral rune
// (U+10000..U+10FFFF), another BMP rune (no surrogate) or printable ASCII.
func (r *$Rand) str() string {
	r.stream.SetSize(r.size)
	return r.stream.Str()
}

// $GenIn draws an integer of one of the closed spans of a refinement
// (types.md, Refinements 9): a span, each as likely, then its low end, its
// high end, or any value in it, half the time an end. An unsigned type's
// spans hold its values' bits.
func $GenIn(r *$Rand, spans [][2]int64) int64 {
	return r.stream.In(spans)
}

// $GenStrLen is a string of n bytes, of str's units; a unit that would
// pass n is cut, as a codec meets a cut rune.
func $GenStrLen(r *$Rand, n int) string {
	return r.stream.StrLen(n)
}

// $GenMatch is a string of n bytes that a refinement's pattern matches
// (types.md, Refinements 11): the walk of check.Matcher.Generate over the
// automaton's edges {lo, hi, to} and accepting states. Each step takes an
// edge and a UTF-8 width that still reach an accepting state in the bytes
// left, each pair as likely, then a rune of that width on the edge: half
// the time printable ASCII when the edge has some.
func $GenMatch(r *$Rand, n int, edges [][][3]int32, accept []bool) string {
	bands := [5][][2]int32{nil, {{0, 0x7F}}, {{0x80, 0x7FF}}, {{0x800, 0xD7FF}, {0xE000, 0xFFFF}}, {{0x10000, 0x10FFFF}}}
	width := func(lo, hi int32, w int) [][2]int32 {
		var out [][2]int32
		for _, b := range bands[w] {
			if l, h := max(lo, b[0]), min(hi, b[1]); l <= h {
				out = append(out, [2]int32{l, h})
			}
		}
		return out
	}
	reach := make([][]bool, n+1)
	reach[0] = append([]bool(nil), accept...)
	for k := 1; k <= n; k++ {
		reach[k] = make([]bool, len(edges))
		for q := range edges {
			for _, e := range edges[q] {
				for w := 1; w <= 4 && w <= k && !reach[k][q]; w++ {
					reach[k][q] = reach[k-w][e[2]] && len(width(e[0], e[1], w)) > 0
				}
			}
		}
	}
	var b []rune
	q := 0
	for left := n; left > 0; {
		type option struct {
			e [3]int32
			w int
		}
		var ok []option
		for _, e := range edges[q] {
			for w := 1; w <= 4 && w <= left; w++ {
				if reach[left-w][e[2]] && len(width(e[0], e[1], w)) > 0 {
					ok = append(ok, option{e, w})
				}
			}
		}
		o := ok[r.intn(len(ok))]
		spans := width(o.e[0], o.e[1], o.w)
		var c int32
		if lo, hi := max(spans[0][0], 0x20), min(spans[0][1], 0x7e); len(spans) == 1 && lo <= hi && r.intn(2) == 0 {
			c = lo + int32(r.intn(int(hi-lo+1)))
		} else {
			total := 0
			for _, s := range spans {
				total += int(s[1] - s[0] + 1)
			}
			k := r.intn(total)
			for _, s := range spans {
				if size := int(s[1] - s[0] + 1); k >= size {
					k -= size
					continue
				}
				c = s[0] + int32(k)
				break
			}
		}
		b = append(b, c)
		q, left = int(o.e[2]), left-o.w
	}
	return string(b)
}

// $GenSliceLen is a slice of n elements.
func $GenSliceLen[T any](r *$Rand, d int, n int, elem func(*$Rand, int) T) []T {
	xs := make([]T, n)
	for i := range xs {
		xs[i] = elem(r, d-1)
	}
	return xs
}

// limit is the largest collection length at depth d: the case's size at
// the top ($Depth), halved at each level below it, so nested collections
// stay small.
func (r *$Rand) limit(d int) int {
	r.stream.SetSize(r.size)
	return r.stream.Limit(d)
}

func $GenSlice[T any](r *$Rand, d int, elem func(*$Rand, int) T) []T {
	if d <= 0 {
		return []T{}
	}
	xs := make([]T, r.intn(r.limit(d)+1))
	for i := range xs {
		xs[i] = elem(r, d-1)
	}
	return xs
}

func $GenMap[K comparable, V any](r *$Rand, d int, key func(*$Rand, int) K, val func(*$Rand, int) V) map[K]V {
	m := map[K]V{}
	if d <= 0 {
		return m
	}
	for n := r.intn(r.limit(d) + 1); n > 0; n-- {
		m[key(r, d-1)] = val(r, d-1)
	}
	return m
}

// $LitFloat is the shortest text that reads back as v, with a decimal
// point or an exponent, so it is a float literal in any context.
func $LitFloat(v float64, bits int) string {
	s := $strconv.FormatFloat(v, 'g', -1, bits)
	if !$strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}

// $LitComplex is Go's form of a complex value, each part of bits: Ergo has
// no complex literal.
func $LitComplex(v complex128, bits int) string {
	return "complex(" + $LitFloat(real(v), bits) + ", " + $LitFloat(imag(v), bits) + ")"
}

// $LitDuration writes a duration in its largest exact unit: 1500ms, 2h.
func $LitDuration(n int64) string {
	if n == -1<<63 {
		return "-9223372036854775807ns - 1ns"
	}
	units := []struct {
		suffix string
		size   int64
	}{{"h", 3600e9}, {"m", 60e9}, {"s", 1e9}, {"ms", 1e6}, {"us", 1e3}}
	for _, u := range units {
		if n != 0 && n%u.size == 0 {
			return $strconv.FormatInt(n/u.size, 10) + u.suffix
		}
	}
	return $strconv.FormatInt(n, 10) + "ns"
}

// $LitEntries writes a Map literal of the type typ, its keys sorted: by
// less when the key type is ordered, else by the keys' text.
func $LitEntries[K comparable, V any](typ string, m map[K]V, key func(K) string, val func(V) string, less func(a, b K) bool) string {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	if less == nil {
		less = func(a, b K) bool { return key(a) < key(b) }
	}
	$sort.Slice(keys, func(i, j int) bool { return less(keys[i], keys[j]) })
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = key(k) + ": " + val(m[k])
	}
	return typ + "{" + $strings.Join(parts, ", ") + "}"
}

// $Only is the one test or law that --run NAME selects; "" runs every one.
var $Only string

// $Select and $SelectOn restrict runs to comma-listed names from --filter/--skip.
var (
	$Select   string
	$SelectOn bool
)

// $Want reports whether the test or law name runs: every one runs when
// --run names none.
func $Want(name string) bool { return $Only == "" || $Only == name }

// $Allow reports whether name is admitted by the CLI --select allowlist.
func $Allow(name string) bool {
	return !$SelectOn || $strings.Contains(","+$Select+",", ","+name+",")
}

// $Flag is the value of the test binary's flag --name, given as --name V
// or --name=V, and whether it is given; given twice, the last value
// counts. The flags are --seed, --states, --law, --skip-law, --run,
// --select, --source, --receipt, --revision and --cached; any other argument, or a
// flag with no value, is a usage error (exit 2).
func $Flag(name string) (string, bool) {
	value, given := "", false
	args := $os.Args[1:]
	for i := 0; i < len(args); i++ {
		key, v, joined := $strings.Cut(args[i], "=")
		switch key {
		case "--seed", "--states", "--law", "--skip-law", "--run", "--select", "--source", "--receipt", "--revision", "--cached", "--tapes":
		case "--prune-tapes":
			if key == "--"+name {
				value, given = "1", true
			}
			continue
		default:
			$fmt.Fprintln($os.Stderr, "usage: [--seed N] [--states N] [--law NAME] [--skip-law NAME] [--run NAME] [--source PATH] [--receipt FILE] [--revision R] [--cached FILE] [--tapes FILE] [--prune-tapes], not "+args[i])
			$os.Exit(2)
		}
		if !joined {
			if i+1 == len(args) {
				$fmt.Fprintln($os.Stderr, "usage: "+key+" requires a value")
				$os.Exit(2)
			}
			i++
			v = args[i]
		}
		if key == "--"+name {
			value, given = v, true
		}
	}
	return value, given
}

// $Seed reads --seed N, N a decimal uint64, the seed of every property;
// 1 by default. --receipt FILE, --source PATH and --revision R fill
// $Receipt (L10); --run NAME fills $Only (X8).
func $Seed() uint64 {
	$Only, _ = $Flag("run")
	$Select, $SelectOn = $Flag("select")
	$Receipt.path, _ = $Flag("receipt")
	$Receipt.source, _ = $Flag("source")
	$Receipt.revision, _ = $Flag("revision")
	if path, given := $Flag("cached"); given && $Receipt.path == "" {
		// A receipt lists what ran, so a run that writes one takes no
		// cached verdict.
		data, err := $os.ReadFile(path)
		if err != nil {
			$fmt.Fprintln($os.Stderr, "usage: --cached FILE: "+err.Error())
			$os.Exit(2)
		}
		$Cached, $CachedHere = map[string]string{}, map[string]bool{}
		for _, line := range $strings.Split(string(data), "\n") {
			label, rest, ok := $strings.Cut(line, "\t")
			quoted, mark, _ := $strings.Cut(rest, "\t")
			if text, err := $strconv.Unquote(quoted); ok && err == nil {
				$Cached[label] = text
				$CachedHere[label] = mark == "evaluated"
			}
		}
	}
	if path, given := $Flag("tapes"); given {
		data, err := $os.ReadFile(path)
		if err != nil {
			$fmt.Fprintln($os.Stderr, "usage: --tapes FILE: "+err.Error())
			$os.Exit(2)
		}
		$StoredTapes = map[string][]$StoredTape{}
		for _, line := range $strings.Split(string(data), "\n") {
			if line == "" {
				continue
			}
			parts := $strings.Split(line, "\t")
			if len(parts) != 4 {
				continue
			}
			var tape []uint64
			if parts[3] != "-" && parts[3] != "" {
				for _, tok := range $strings.Split(parts[3], ",") {
					v, err := $strconv.ParseUint(tok, 16, 64)
					if err == nil {
						tape = append(tape, v)
					}
				}
			}
			$StoredTapes[parts[0]] = append($StoredTapes[parts[0]], $StoredTape{
				stale:  parts[1] == "1",
				digest: parts[2],
				tape:   tape,
			})
		}
	}
	if _, given := $Flag("prune-tapes"); given {
		$PruneTapes = true
	}
	v, given := $Flag("seed")
	if !given {
		return 1
	}
	n, err := $strconv.ParseUint(v, 10, 64)
	if err != nil {
		$fmt.Fprintln($os.Stderr, "usage: [--seed N], N a decimal number, not "+v)
		$os.Exit(2)
	}
	return n
}

// $Cached holds the verdicts ergo test found in its store for this run's
// seed and budget (--cached FILE, one "LABEL\tTEXT" line each, TEXT a Go
// quoted string; lawcache): the law run LABEL held, with the ok line's
// TEXT, and after a line break the lines that followed it (a search's
// run).
var $Cached map[string]string

// $CachedHere marks the cached verdicts this ergo test computed (the
// "evaluated" field of a --cached line: an evaluation earlier in the same
// process ran the law), which print evaluated, not cached.
var $CachedHere map[string]bool

// $CachedRun prints the cached verdict of the run label, marked, and
// reports whether there is one: then the run does not run.
func $CachedRun(label string) bool {
	text, ok := $Cached[label]
	if ok {
		head, rest, _ := $strings.Cut(text, "\n")
		if rest != "" {
			rest = "\n" + rest
		}
		mark := " (cached)"
		if $CachedHere[label] {
			mark = " (evaluated)"
		}
		$fmt.Println("ok " + label + " (" + head + ")" + mark + rest)
	}
	return ok
}

// $Source is the source as ergo test was given it (--source), the file or
// the folder a replay command names; file, the law's own file, when the
// test binary runs by itself.
func $Source(file string) string {
	if v, given := $Flag("source"); given {
		return v
	}
	return file
}

// $Replay is the line that reruns one law: ergo test on the source, only
// the law (--law), with the flags of the case (a seed or a budget), none
// for a law whose values were listed.
func $Replay(file, law, flags string) string {
	line := "\treplay: ergo test " + $Source(file) + " --law " + law
	if flags != "" {
		line += " " + flags
	}
	return line
}

`

// Generators (rule 3; check/tests.go rule 3 decides which types have one).
// A basic type, a slice, a Map and a tuple are drawn inline; each named type
// has one generated Go function, `func ergoGenT(r *ergoRand, d int) T`,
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
			return r + ".bool()"
		case u.Kind == check.String:
			return r + ".str()"
		case u.Kind == check.Duration:
			return tc.goType(u) + "(" + r + ".integer(64, true))"
		case u.Kind == check.Float32 || u.Kind == check.Float64:
			return u.Name + "(" + r + ".f64())"
		case u.Kind == check.Complex64:
			return "complex(float32(" + r + ".f64()), float32(" + r + ".f64()))"
		case u.Kind == check.Complex128:
			return "complex(" + r + ".f64(), " + r + ".f64())"
		case u.Kind >= check.Int && u.Kind <= check.Uintptr:
			bits := "0" // int, uint and uintptr have the host's width.
			for _, width := range []string{"8", "16", "32", "64"} {
				if strings.HasSuffix(u.Name, width) {
					bits = width
				}
			}
			signed := !strings.HasPrefix(u.Name, "u")
			return u.Name + "(" + r + ".integer(" + bits + ", " + strconv.FormatBool(signed) + "))"
		}
	case *check.Slice:
		return l.helper("GenSlice") + "(" + r + ", " + d + ", " + elem(u.Elem) + ")"
	case *check.Map:
		l.intMapConflict(u) // intmap.go: GenMap makes Go's map
		return l.helper("GenMap") + "(" + r + ", " + d + ", " + elem(u.Key) + ", " + elem(u.Elem) + ")"
	case *check.Tuple:
		parts := make([]string, len(u.Types))
		for i, e := range u.Types {
			parts[i] = tupleField(i) + ": " + l.genExpr(e, r, d+"-1", scope, site)
		}
		return tc.goType(u) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Named:
		return l.genFunc(u, site) + "(" + r + ", " + d + ")"
	case *check.Signature:
		if check.NoopFunc(u) {
			// func() with no rows: the one function that returns
			// (LAW-GEN-FUNC), in the uniform function value shape.
			return tc.funcType(u) + " { return struct{}{}, nil }"
		}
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
	if ref.Pattern != nil {
		// A pattern (Refinements 11): a length it reaches, then a walk.
		var lens []string
		for _, s := range ref.GenLengths(lenCap) {
			lens = append(lens, "{"+strconv.FormatInt(s[0], 10)+", "+strconv.FormatInt(s[1], 10)+"}")
		}
		edges, accept := patternTable(ref.Pattern)
		n := l.helper("GenIn") + "(" + r + ", [][2]int64{" + strings.Join(lens, ", ") + "})"
		return tc.goType(t) + "(" + l.helper("GenMatch") + "(" + r + ", int(" + n + "), " + edges + ", " + accept + "))"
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
	small := testplan.SmallVariants(l.pkg.Builder, variants)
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
		body.WriteString("\t\tswitch " + r + ".intn(" + strconv.Itoa(len(vs)) + ") {\n")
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
			body.WriteString("\t" + ev + ", _ := " + r + ".env.(*" + l.env() + ")\n")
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
		body.WriteString("\t" + ev + ", _ := " + r + ".env.(*" + l.env() + ")\n")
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
