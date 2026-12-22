// Package eval runs a checked program's pure obligations at check time,
// with no Go build (L7, plan section 3). It interprets the checked syntax
// together with the checker's Info: it reads every type, resolution,
// conversion, pattern and failure fact the checker recorded and derives
// none again, so it has no second semantics to drift. A missing fact is an
// internal error, never a guess.
//
// The evaluator runs only what it can prove has no effect: an obligation
// whose footprint (check.Footprint, rows.md Footprints) is not empty is a
// visible skip, and so is a form the evaluator does not interpret yet (a
// Go call or an unresolved function value). Because what runs is pure, a
// skip found part way through a run is sound: nothing observable happened.
//
// Work is bounded by a budget of steps and of call depth, never by time:
// each evaluated node, call and copied byte costs steps before the work
// is done, and a run that exhausts the budget is incomplete, never passed.
//
// Values follow the Go target's semantics, as the lowering does: integers
// wrap at their checked width (int and uint are 64 bits), integer division
// by zero and a negative shift are defects, floats are IEEE at their width,
// strings are bytes. Records, tuples and union values are immutable here,
// so their value copies cost nothing; collections use metered copy-on-write.
//
// Prior art: Zig's comptime runs ordinary functions at compile time under
// an evaluation quota and refuses runtime-only operations by name; Lean's
// #eval runs a checked term with an interactive executor and is no proof.
// Ergo takes the quota and the named refusals, and keeps evaluation apart
// from proof: an example that passes is evaluated, a sampled law tested.
package eval

import (
	"errors"
	"fmt"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Budget bounds one evaluation request: Steps is the total work, Depth the
// deepest call nesting. Both must be positive.
type Budget struct {
	Steps int64
	Depth int
	Seed  uint64
	// Source is the path ergo test was given (a file or a package's
	// folder), which a harnessed test's replay command names, as the
	// native test binary's --source; "" names the test's file.
	Source string
	// States is the explorer's budget of states for a machine law's
	// search, the test build's --states; 0 is its default, 1,000,000.
	States int
	// Bytes bounds the bytes the evaluation allocates for values (ergo
	// check --eval-bytes); 0 is its default, 64 MiB. It is a conservative
	// allocation count, charged before each allocation: every string byte
	// and, per collection slot it builds, its element type's size in the
	// Go target (slotsize.go; valueBytes when the store's type is not
	// known), never freed. It measures what the built program would
	// allocate, not the process's memory.
	Bytes int64
	// Verdicts, when set, is the store of law verdicts (lawcache): a law
	// run whose verdict it holds is not run, and a run that held is
	// stored in it.
	Verdicts Verdicts
	// Tests, when set, is the store of test verdicts (TESTSPEED FT2): a
	// test whose verdict it holds is not run, and a test that passed is
	// stored in it.
	Tests TestVerdicts
	// Select, when set, restricts evaluation to obligations whose name
	// satisfies Select (a test's Name or a law target's name).
	Select func(name string) bool
	// StoredCases maps an obligation's name (test Name or law target label)
	// to stored shrunk draw tapes from ergo.cases to replay before random
	// draws (PROPERTY-TESTING P8).
	StoredCases map[string][]StoredCase
	// PruneCases, when true, replays only StoredCases (no random draws) and
	// records which stored indices passed on Result.PassedStored.
	PruneCases bool
	// HandsOn, when true, says a later tier (such as the native test
	// runner) runs whatever this evaluation leaves undecided: the run
	// stops at its first undecided obligation, and each case of a
	// multi-case obligation is capped at Budget.Steps instead of sharing
	// the full case pool. Callers with no later tier (such as ergo check's
	// envelope) leave it false.
	HandsOn bool
	// OwnBudgets, when true, gives each obligation its own budget although
	// no later tier runs (ergo check --strict, which wants a verdict for
	// each law): the package step pool is off; nothing else changes, so
	// an undecided obligation does not stop the ones after it.
	OwnBudgets bool
}

// StoredCase is one persisted shrunk draw tape from ergo.cases to replay
// before random draws. Stale is true when the tape's recorded reach digest
// differs from the property's current reach digest.
type StoredCase struct {
	Key    string
	Digest string
	Tape   []uint64
	Stale  bool
}

// TestVerdicts is a store of the verdicts of tests that passed, keyed by
// every input of the run (the reach digest of the test, the seed): Cached
// gives a passed test's verdict, Held stores one. A test the store does
// not key gives none and stores nothing.
type TestVerdicts interface {
	Cached(t *check.Test) (Verdict, bool)
	Held(t *check.Test, v Verdict)
}

// formOf is the case form of a passed run of evidence (a stored verdict
// keeps its evidence, not its form).
func formOf(evidence string) caseForm {
	switch evidence {
	case "evaluated":
		return formSingle
	case "proved":
		return formListed
	case "tested":
		return formDrawn
	}
	return formNone
}

// Verdicts is a store of the verdicts of law runs that held, keyed by
// every input of the run (lawcache; v1 audit 3, F7): the law, its
// binding (none for a machine's law), the seed and the budget of states.
// Cached gives the verdict of a held run; Held stores one. A run the
// store does not key gives none and stores nothing.
type Verdicts interface {
	Cached(law *check.Law, binding []check.LawProvider) (Verdict, bool)
	Held(law *check.Law, binding []check.LawProvider, v Verdict)
}

// Verdict is what a cached run reports of a run that held: its evidence
// (proved or tested), its cases, and for a reachability law its reason
// and its search.
type Verdict struct {
	Evidence          string
	Cases, TotalCases int
	Reason            string
	Machine           *MachineSearch
	// Here marks a verdict this process computed (an earlier evaluation
	// or test build of the same request), never one another run kept.
	Here bool
}

// DefaultBudget is the editor budget the plan proposes (section 5): one
// million steps, 64 MiB of values and a call depth of 1024. It is a work
// bound, not a time bound.
func DefaultBudget() Budget {
	return Budget{Steps: 1_000_000, Depth: 1024, Seed: 1, Bytes: defaultBytes}
}

// defaultStates is the test build's --states default ($States).
const defaultStates = 1_000_000

// defaultBytes is the default byte budget, 64 MiB.
const defaultBytes = 64 << 20

// valueBytes is what one collection slot costs of the byte budget when
// its store's element type is not known (a native's result), and the size
// of a value whose layout the evaluator does not read: a Go interface
// value, two words.
const valueBytes = 16

// Status is one obligation's verdict.
type Status string

const (
	// Passed: the obligation ran to its end and held.
	Passed Status = "passed"
	// Refuted: an assert was false, a law's body was false, or a typed
	// failure escaped the body. The run goes on.
	Refuted Status = "refuted"
	// Defect: the body hit a defect. A body defect fails only its
	// obligation and the run goes on; one raised while the package
	// initialized stops the run before any test (runtime.md, Tests 3).
	Defect Status = "defect"
	// Skipped: the obligation cannot run at check time; Reason says why.
	Skipped Status = "skipped"
	// Native: a law binding whose provider calls Go (README Gap 17). The
	// evaluator runs no Go; the test binary's law case builds the
	// provider and runs it (types.md, Laws 10; owner q277). Reason names
	// the provider, and the result's replay is the command that runs it.
	Native Status = "native"
	// Incomplete: the budget ran out inside the obligation.
	Incomplete Status = "incomplete"
	// NotRun: an earlier defect or an exhausted budget stopped the run
	// before the obligation.
	NotRun Status = "not run"
)

// Site is a source position: the file's name in its package ("" for one
// source text), a 1-based line and byte column.
type Site struct {
	File         string
	Line, Column int
}

// Result is one obligation's record. Every selected obligation has exactly
// one, in the native runner's order: the tests in source order, then the
// package's law runs.
type Result struct {
	// Name is the test's name, or "law L" (top-level) and "law T.L" (a
	// member law), as ergo test names them.
	Name   string
	Status Status
	// Reason is why the obligation was skipped, incomplete or not run, or
	// what refuted it or what the defect was.
	Reason string
	// Site is where it was refuted or hit its defect, or the declaration
	// for a skip.
	Site Site
	// Declaration is related information for a refuted law. Site remains
	// the failing expression (or the reachability clause).
	Declaration *Site
	// Steps is the work this obligation used.
	Steps int64
	// Cases is the number executed, Case the first bad case (1 based).
	// Evidence is evaluated, proved (a whole finite domain), or tested.
	Cases, Case int
	TotalCases  int
	Evidence    string
	Seed        uint64
	Arguments   []Argument
	// Schedule is the schedule seed of the case that decided the result
	// when it started a task, else 0: the evaluator runs one schedule per
	// seed (sched.go), and says which.
	Schedule uint64
	// Machine is a reachability law's search (machine.go), else nil.
	Machine *MachineSearch
	// Cached marks a law run that did not run: Budget.Verdicts held its
	// verdict, from an earlier evaluation or test build of the same
	// inputs.
	Cached bool
	// Here marks a Cached verdict this process computed (Verdict.Here):
	// the runner prints it evaluated, not cached.
	Here bool
	// Drawn is a refuted drawn case's arguments as drawn, when shrinking
	// (shrink.go) found a smaller case that fails the same way: Arguments
	// are then the smaller case's, as the native runner's FAIL line shows
	// them before "shrunk from:" (TESTSPEED FT1).
	Drawn []Argument
	// Message is a refuted or defective result's report as the native
	// runner prints it after "): " on its FAIL line: "assert failed at
	// main.ergo:9:2: x < 3: left 4, right 3", "law refuted at …: the law is
	// false" with its declaration's line, "defect: <reason> at <file:line:col>".
	// It is empty when the evaluator cannot write the native text (a typed
	// failure that escaped, an assert under a try whose operands the native
	// runner shows): that verdict's line is the native runner's to write
	// (TESTSPEED FT1).
	Message string
	// escaped says a refutation is a typed failure that escaped the body,
	// not a failed assert or a false law: a shrink keeps a candidate only
	// when it fails the same way.
	escaped bool
	// bodyFalse says a refutation came from the law's body evaluating to false
	// (rather than an always/assert failure or escaped error), which an
	// existential `law Name sometimes(...)` treats as "not a witness yet".
	bodyFalse bool
	// form is how its cases are made (verdict.go).
	form caseForm
	// title is a law's name in its replay command (--law), check.Law.Title.
	title string
	// pins is how many pin cases of the law ran (types.md, Laws 16),
	// before its stored and drawn cases, and pinIdx the pin that refuted
	// it, from 1 (0: the refuting case is no pin); paste is the line
	// "pin (…)," that pins a refuted drawn case; overTable and overSource
	// are an over law's table name and source text (Laws 17). They are
	// compiler/eval/verdict.ergo LawVerdict's Pins, PinIdx, Paste,
	// OverTable and OverSource (cases.go, lawclausesOver).
	pins, pinIdx                 int
	paste, overTable, overSource string
	// ShrunkTape is the shrunk draw tape of a refuted drawn property
	// (PROPERTY-TESTING P8), to persist in ergo.cases.
	ShrunkTape []uint64
	// StoredCaseHit is true when the property was refuted at case 0 by a
	// stored tape from Budget.StoredCases.
	StoredCaseHit bool
	// StoredStale is true when the failing stored tape's reach digest
	// differed from the property's current reach digest.
	StoredStale bool
	// StoredOldDigest is the stored tape's digest when StoredStale is true.
	StoredOldDigest string
	// ExtraStaleCases counts stored tapes with a stale digest that were
	// replayed as extra cases and passed.
	ExtraStaleCases int
	// PassedStored records the indices into Budget.StoredCases[Name] that
	// passed during replay.
	PassedStored []int
	// ranged reports that a for over a Map ran inside the obligation: its
	// outcome is a verdict only if the other Map order agrees
	// (maporder.go, orderNote).
	ranged bool
}

type Argument struct {
	Name, Value string
	// inexact says Value is no Ergo literal that reads back as the same
	// value at its parameter's type (lawclausesLiteral): a refuted drawn
	// case prints the pin that keeps it unless one of its arguments is.
	inexact bool
}

// Report is the evaluation of one checked package.
type Report struct {
	Results []Result
	// Steps is the work used, of Limit.
	Steps, Limit int64
	// Bytes is the value bytes allocated, of BytesLimit.
	Bytes, BytesLimit int64
}

// Refuted reports whether some obligation was refuted.
func (r Report) Refuted() bool { return r.has(Refuted) }

// Defected reports whether a defect happened: a body defect fails its
// obligation and the run goes on; a defect raised while the package
// initialized is the run's last obligation.
func (r Report) Defected() bool { return r.has(Defect) }

func (r Report) has(s Status) bool {
	for _, res := range r.Results {
		if res.Status == s {
			return true
		}
	}
	return false
}

func resultDecided(res Result, source string) bool {
	_, ok := VerdictLine(res, source)
	return ok
}

func (r Report) hasUndecided(source string) bool {
	for _, res := range r.Results {
		if !resultDecided(res, source) {
			return true
		}
	}
	return false
}

// ErrBudget is returned for a budget that is not positive.
var ErrBudget = errors.New("eval: the budget's steps and depth must be positive")

// Run evaluates the obligations of pkg, a package the checker accepted
// with no diagnostic. Imports supply definitions; their own tests do not
// run. An error is an internal error: a fact the checker should have
// recorded is missing.
func Run(pkg *check.Package, b Budget) (rep Report, err error) {
	if b.Steps <= 0 || b.Depth <= 0 {
		return Report{}, ErrBudget
	}
	defer raiseGC()()
	if pkg == nil || pkg.Info == nil {
		return Report{}, errors.New("eval: no checked package")
	}
	if b.States < 0 || b.Bytes < 0 {
		return Report{}, ErrBudget
	}
	if b.States == 0 {
		b.States = defaultStates
	}
	if b.Bytes == 0 {
		b.Bytes = defaultBytes
	}
	// With no later tier (ergo check's envelope) the obligations after the
	// initializers share one package step pool of Budget.Steps instead of
	// each getting its own p.Count times the budget (the self-hosted
	// compiler/testexec/evaluate.ergo): each gets what the pool leaves, or
	// one step when it is spent.
	pool := int64(0)
	if !b.HandsOn {
		pool = b.Steps
	}
	if b.OwnBudgets {
		pool = 0
	}
	rep, ranged, initUsed, err := runOrdered(pkg, b, mapAscending, pool)
	if err != nil || !ranged {
		return rep, err
	}
	if b.HandsOn && rep.hasUndecided(b.Source) {
		return rep, nil
	}
	used := rep.Steps - initUsed
	if pool > 0 && used >= pool {
		// The package pool is spent, so the other Map order has nothing
		// to run: what this order decided after ranging over a Map is no
		// verdict (maporder.go, orderNote).
		demoteRanged(&rep, b.Source)
		return rep, nil
	}
	// A for over a Map ran: only what the other order also reaches is a
	// verdict (maporder.go). The package pool is shared across the two
	// orders.
	descPool := int64(0)
	if pool > 0 {
		descPool = pool - used
	}
	other, _, _, err := runOrdered(pkg, b, mapDescending, descPool)
	if err != nil {
		return rep, err
	}
	rep.Steps += other.Steps
	for i := range rep.Results {
		if i >= len(other.Results) || !sameResult(rep.Results[i], other.Results[i]) {
			r := &rep.Results[i]
			r.Status, r.Reason, r.Case, r.Arguments = Skipped, orderNote, 0, nil
		}
	}
	return rep, nil
}

// obligationEnded, when set, sees each obligation's result as Run adds it:
// a receipt reads each one's instructions and wall time between calls.
var obligationEnded func(Result)

// demoteRanged marks every decided obligation that ranged over a Map as
// skipped: without the other order its outcome is no verdict.
func demoteRanged(rep *Report, source string) {
	for i := range rep.Results {
		r := &rep.Results[i]
		if r.ranged && resultDecided(*r, source) {
			r.Status, r.Reason, r.Case, r.Arguments = Skipped, orderNote, 0, nil
		}
	}
}

// runOrdered is Run with every Map visited in order; it says whether a
// for over a Map ran and the steps the package's initializers used. pool
// is the steps this pass may spend in all, initializers included; 0
// leaves each obligation its own budget (Budget.HandsOn, a licence run).
func runOrdered(pkg *check.Package, b Budget, order mapOrder, pool int64) (rep Report, ranged bool, initUsed int64, err error) {
	in := &interp{budget: b, root: pkg, files: map[syntax.Decl]*syntax.File{}, initials: map[*check.TypeName]Value{}, mapOrder: order, walk: walkOnly.Load()}
	rep.Limit, rep.BytesLimit = b.Steps, b.Bytes
	defer func() {
		if r := recover(); r != nil {
			ie, ok := r.(internalError)
			if !ok {
				panic(r)
			}
			err = ie
		}
	}()
	stopped := "" // why the rest of the run does not run
	initFail := in.initialize(pkg)
	initUsed = in.steps
	if pool > 0 {
		// The obligations after the initializers share the pool; the
		// initializers have their own bound (initSteps, runtime.md,
		// Tests 9) and are not drawn from it.
		in.pool, in.poolAt = pool, in.steps
	}
	add := func(res Result) {
		if initFail != nil && stopped == "" {
			// No obligation runs without its package's initialized
			// world: a skipped initializer skips every one; a defect or
			// an exhausted budget is the first one's, and stops the run.
			res.Status, res.Reason = initFail.status, initFail.reason
			if initFail.status != Skipped {
				res.Site = initFail.site
				res.Steps = in.steps
			}
		}
		if stopped != "" {
			res = Result{Name: res.Name, Status: NotRun, Reason: stopped, Site: res.Site}
		}
		rep.Results = append(rep.Results, res)
		if h := obligationEnded; h != nil {
			h(res) // a receipt's per-obligation work (export_test.go)
		}
		// An incomplete obligation used its own budget (begin): the next
		// one has the whole budget again. A defect in a body fails only
		// its obligation; an exhausted initializer or one that defected
		// stops every one (initFail). With HandsOn, a later tier runs, so
		// the first undecided obligation ends the run.
		switch {
		case initStopsRun(initFail, res) && res.Status == Defect:
			stopped = "a defect stopped the run"
		case initStopsRun(initFail, res):
			stopped = "the evaluation budget ran out"
		case b.HandsOn && !resultDecided(res, b.Source):
			stopped = "an earlier obligation ended undecided"
		}
	}
	for _, t := range pkg.Tests {
		if b.Select != nil && !b.Select(t.Name) {
			continue
		}
		res := Result{Name: t.Name, Site: in.site(pkg, t.Decl, t.Decl.Pos())}
		if stopped != "" || initFail != nil {
			add(res)
			continue
		}
		if b.Tests != nil {
			if v, ok := b.Tests.Cached(t); ok {
				add(Result{Name: t.Name, Site: in.site(pkg, t.Decl, t.Decl.Pos()), Status: Passed, Evidence: v.Evidence, Seed: b.Seed, Cases: v.Cases, TotalCases: v.TotalCases, Cached: true, Here: v.Here, form: formOf(v.Evidence)})
				continue
			}
		}
		in.begin()
		// A test that ranged over a Map is a verdict only if the other
		// order agrees (Run), so it is never stored from one order.
		before := in.mapRanged
		in.mapRanged = false
		out := in.runTest(pkg, t)
		ranged := in.mapRanged
		out.ranged = ranged
		in.mapRanged = before || ranged
		if b.Tests != nil && !ranged && out.Status == Passed && formOf(out.Evidence) != formNone {
			b.Tests.Held(t, Verdict{Evidence: out.Evidence, Cases: out.Cases, TotalCases: out.TotalCases})
		}
		add(out)
	}
	for _, run := range pkg.LawRuns {
		for _, target := range lawTargets(pkg, run) {
			if b.Select != nil && !b.Select(target.name) {
				continue
			}
			res := Result{Name: target.name, Site: in.site(run.Law.Pkg, run.Law.Decl, run.Law.Decl.Pos()), title: run.Law.Title(pkg)}
			if stopped != "" || initFail != nil {
				add(res)
				continue
			}
			// A target with no why is a binding of the run (lawTargets).
			keyed := b.Verdicts != nil && target.why == "" && (target.ctx == nil || target.ctx.Claim == nil)
			if keyed {
				if v, ok := b.Verdicts.Cached(run.Law, target.binding); ok {
					res.Status, res.Evidence, res.Seed, res.Cached, res.Here = Passed, v.Evidence, b.Seed, true, v.Here
					res.Cases, res.TotalCases, res.Reason, res.Machine = v.Cases, v.TotalCases, v.Reason, v.Machine
					if v.Machine == nil {
						res.form = formOf(v.Evidence)
					}
					// The store's key covers the pins' text: the count is
					// the declaration's (lawclausesPinCount).
					res.pins = lawclausesPinCount(run.Law)
					add(res)
					continue
				}
			}
			in.begin()
			before := in.mapRanged
			in.mapRanged = false
			out := in.runLawTarget(run.Law, target, res)
			ranged := in.mapRanged
			out.ranged = ranged
			in.mapRanged = before || ranged
			if keyed && out.Status == Passed && (out.Evidence == "proved" || out.Evidence == "tested") {
				b.Verdicts.Held(run.Law, target.binding, Verdict{Evidence: out.Evidence, Cases: out.Cases, TotalCases: out.TotalCases, Reason: out.Reason, Machine: out.Machine})
			}
			add(out)
		}
	}
	rep.Steps, rep.Bytes = in.steps, in.bytes
	return rep, in.mapRanged, initUsed, nil
}

func lawName(l *check.Law) string {
	switch {
	case l.Owner != nil:
		return "law " + l.Owner.Name + "." + l.Name
	case l.Machine != nil:
		return "law " + l.Machine.Name + "." + l.Name
	}
	return "law " + l.Name
}

// internalError is a missing or contradictory checker fact: the evaluator
// stops and Run returns it, so a gap in Info is never read as success.
type internalError struct{ msg string }

func (e internalError) Error() string { return "eval: internal error: " + e.msg }

func ice(format string, args ...any) {
	panic(internalError{fmt.Sprintf(format, args...)})
}

// runTest runs a test: an example once; a property (a test with
// parameters) takes generated cases, which EV3 brings.
func (in *interp) runTest(pkg *check.Package, t *check.Test) Result {
	res := Result{Name: t.Name, Site: in.site(pkg, t.Decl, t.Decl.Pos())}
	return in.testCases(pkg, t, res)
}

// impure is why the frame key's footprint forbids running it, "" when it
// is empty. A missing footprint is an internal error: an absent fact is
// not an empty one (rows.md, Footprints 2).
func (in *interp) impure(pkg *check.Package, key syntax.Node) string {
	fp, ok := pkg.Info.Footprints[key]
	if !ok {
		ice("no footprint for the frame at %d", key.Pos())
	}
	switch {
	case fp.Tasks:
		return "it starts a task, which check-time evaluation never runs"
	case len(fp.Caps) > 0:
		return fmt.Sprintf("it uses the capability %s, which check-time evaluation never runs", fp.Caps[0])
	case fp.Opaque:
		return "it calls code whose footprint is unknown (a function value, an operation or a Go function)"
	}
	return ""
}

// runBody runs one obligation's body as a frame and turns its outcome into
// the result.
func (in *interp) runBody(pkg *check.Package, decl syntax.Decl, body *syntax.BlockStmt, law bool, res Result) Result {
	fr := in.newFrame(pkg, decl)
	return in.runBodyFrame(fr, body, law, res)
}

// rootTask runs body, fr's statements, as the root task of a schedule of
// its own (sched.go), ends fr, and ends every task still running. It
// returns the schedule's seed when body started a task (else 0) and the
// exit: the stop of another task, or a deadlock, ends the root's too.
func (in *interp) rootTask(fr *frame, name string, body func() *abrupt) (uint64, *abrupt) {
	in.bodies++
	s := in.newScheduler(scheduleSeed(in.budget.Seed, name, in.bodies))
	in.sched, in.taskState = s, taskState{cur: s.root}
	defer func() {
		if r := recover(); r != nil {
			if s.fatal == nil {
				s.fatal = &abrupt{kind: ctlAbort, msg: "an internal error"}
			}
			s.panicked = nil
			in.shutdown()
			panic(r)
		}
	}()
	ab := in.endFrame(fr, body())
	started := s.nextID > 2
	in.shutdown()
	if s.fatal != nil && s.fatal.kind != ctlAbort {
		ab = s.fatal
	}
	if !started {
		return 0, ab
	}
	return s.seed, ab
}

func (in *interp) runBodyFrame(fr *frame, body *syntax.BlockStmt, law bool, res Result) Result {
	pkg, decl := fr.pkg, fr.decl
	start := in.steps
	var val Value
	var ab *abrupt
	res.Schedule, ab = in.rootTask(fr, res.Name, func() *abrupt {
		var ab *abrupt
		if law {
			val, ab = in.bodyValue(fr, body.List)
		} else {
			ab = in.stmts(fr, body.List)
		}
		return ab
	})
	res.Steps = in.steps - start
	if res.Schedule != 0 && res.Seed == 0 {
		res.Seed = in.budget.Seed // the schedule's seed is the run's (scheduleSeed)
	}
	if ab == nil {
		if law && val != nil && !truth(val) {
			return in.lawFalse(res, pkg, decl, fr.resultPos)
		}
		res.Status = Passed
		return res
	}
	res.Site = in.site(ab.pkg, ab.decl, ab.at)
	switch ab.kind {
	case ctlReturn:
		if law && !truth(ab.val) {
			return in.lawFalse(res, pkg, decl, fr.resultPos)
		}
		res.Status = Passed
		res.Site = in.site(pkg, decl, decl.Pos())
	case ctlAssert:
		res.Status, res.Reason = Refuted, "assert failed"
		if a, ok := ab.val.(*shownAssert); ok {
			if a.what != "" {
				res.Reason = a.what
			}
			if !a.unshown {
				res.Message = in.assertMessage(fr, res.Site, a)
			}
		}
	case ctlFail, ctlEscape:
		res.Status, res.Reason = Refuted, "a failure escaped: "+describeWithRoot(in.root, ab.val)
		res.Site = in.site(pkg, decl, decl.Pos())
		res.escaped = true
	case ctlDefect:
		res.Status, res.Reason, res.Message = Defect, ab.msg, defectMessage(ab.msg, res.Site)
	case ctlExhausted:
		res.Status, res.Reason = Incomplete, ab.msg
	case ctlUnsupported:
		res.Status, res.Reason = Skipped, ab.msg
	case ctlInterrupt:
		// Nothing stops the root task; an interruption that reaches it
		// came from a task it waited for.
		res.Status, res.Reason, res.Message = Defect, "interrupted", defectMessage("interrupted", res.Site)
	default:
		ice("the control %d left the body", ab.kind)
	}
	return res
}

// site locates pos of the declaration decl of pkg.
func (in *interp) site(pkg *check.Package, decl syntax.Decl, pos syntax.Pos) Site {
	f := in.fileOf(pkg, decl)
	if f == nil {
		return Site{}
	}
	line, col := f.Position(pos)
	return Site{File: f.Name, Line: line, Column: col}
}

// fileOf is the file of pkg that declares decl: a top-level declaration,
// or a law inside an operation or machine type.
func (in *interp) fileOf(pkg *check.Package, decl syntax.Decl) *syntax.File {
	if decl == nil || pkg == nil {
		return nil
	}
	if f, ok := in.files[decl]; ok {
		return f
	}
	for _, f := range pkg.Files() {
		for _, d := range f.Decls {
			found := d == decl
			if td, isType := d.(*syntax.TypeDecl); isType && !found {
				// A member law: inside its type's declaration.
				syntax.Inspect(td, func(n syntax.Node) bool {
					found = found || n == decl
					return !found
				})
			}
			if found {
				in.files[decl] = f
				return f
			}
		}
	}
	in.files[decl] = nil
	return nil
}
