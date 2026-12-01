package eval

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0/testplan"
	"github.com/cevr/ergo/runtime/explore"
	"github.com/cevr/ergo/runtime/testgen"
)

// Machine laws at check time (L7 EV4; types.md, Laws 13). A reachability
// law (`reaches V`, `never reaches V`, `path [V1, …]`) runs on the same
// explorer the test build runs (runtime/explore: Search, Path and Moves),
// with the
// machine's step interpreted: Enter, Stay and Emit go to their Next;
// Ignore, Reject and a step's typed failure keep the state; Done ends the
// run, so it is no edge. States are keyed by the encoding the test build's
// key functions write (testplan, encoding.go), so a float keeps its bits.
// When the graph cannot be listed or keyed, or the budget of states stops
// the search first, the law runs over the 100 generated runs the test
// build draws ($ExploreRuns, lower/machinelaws.go), from the same stream
// and in the same order, so the two find the same run.
//
// Work is metered as everywhere in the evaluator: each call of the step,
// each target test and each key component and byte costs steps. The search
// holds its frontier's states (SearchHeld), so a whole search steps each
// edge once; the test build's Search rebuilds each state it expands by
// stepping its run again, to keep node indexes only, but check time has
// paid for every state in its byte budget already (MX-VTLAWS: the replays
// were 31,981 of vt's 75,651 step calls). A search the step budget stops
// is incomplete, never proved; the budget of states (Budget.States, the
// test build's --states) is the explorer's own bound, and past it a law is
// not proved, as the test build says.
//
// Prior art: TLC and Quint decide an invariant by breadth-first search over
// fingerprints of states; TLC's evaluator and its explorer are one
// program, as here: the interpreted step is the explorer's successor
// function, and no second search is written for check time.

// MachineSearch is what a reachability law's run did: the explorer's
// counters, Steps the calls of the interpreted step (a replayed step
// included), Complete when the whole graph was seen, and Run the witness or
// counterexample run, as the test build prints it.
type MachineSearch struct {
	States, Edges, Depth, Checked int
	Steps                         int64
	Complete                      bool
	Runs                          int
	Run                           string
}

// machine is a machine type's checked parts, as the test build reads them
// (lower/machine.go machineOf): its step and its start entries
// (MACHINE-EXPR), and, once a law runs it, their function values.
type machine struct {
	tn            *check.TypeName
	state, signal check.Type
	step, start   *check.MachineEntry
	stepV, startV Value
}

func machineOf(tn *check.TypeName) machine {
	m, ok := tn.Type.(*check.Named).Underlying().(*check.MachineType)
	es := tn.Pkg.Info.MachineEntries[tn]
	if !ok || es == nil || es.Step == nil {
		ice("the machine %s has no checked declaration or step", tn.Name)
	}
	return machine{tn: tn, state: m.State, signal: m.Signal, step: es.Step, start: es.Start}
}

// values computes m's step and start values (entryValue), at the
// declaration's own type.
func (m *machine) values(in *interp, fr *frame) *abrupt {
	v, ab := in.entryValue(fr, m.tn.Decl, m.tn, m.step, m.tn.Type)
	if ab != nil {
		return ab
	}
	m.stepV = v
	if m.start != nil {
		v, ab := in.entryValue(fr, m.tn.Decl, m.tn, m.start, m.tn.Type)
		if ab != nil {
			return ab
		}
		m.startV = v
	}
	return nil
}

// initMachines computes the initial value of each machine of p that has
// one, in declaration order, after every package's lets, as the test
// build's initializer does (lower/decls.go initFunc): a defect in one is
// the run's, even when no law reads it.
func (in *interp) initMachines(p *check.Package) *initFailure {
	for _, f := range p.Files() {
		for _, d := range f.Decls {
			td, ok := d.(*syntax.TypeDecl)
			if !ok {
				continue
			}
			spec, ok := td.Spec.(*syntax.MachineType)
			if !ok || spec.Initial == nil {
				continue
			}
			tn, ok := p.Info.Defs[td.Name].(*check.TypeName)
			if !ok {
				ice("the machine %s has no Defs entry", td.Name.Name)
			}
			if len(tn.Type.(*check.Named).TParams) > 0 {
				// A generic machine's initial value and entries are computed
				// per instance, at its first conversion (machinevalue.go).
				continue
			}
			fr := in.newFrame(p, td)
			var ab *abrupt
			at := spec.Initial.Pos()
			if es := p.Info.MachineEntries[tn]; es == nil || es.Start == nil {
				var v Value
				if v, ab = in.expr(fr, spec.Initial); ab == nil {
					in.initials[tn] = v
				}
			}
			if ab == nil {
				ab = in.computedEntries(fr, tn)
				if ab != nil && ab.at.IsValid() {
					at = ab.at
				}
			}
			if ab == nil {
				continue
			}
			site := in.site(p, td, at)
			switch ab.kind {
			case ctlDefect:
				return &initFailure{Defect, "a machine's initial value hit a defect: " + ab.msg, site}
			case ctlExhausted:
				return &initFailure{Incomplete, "a machine's initial value: " + ab.msg, site}
			case ctlUnsupported:
				return &initFailure{Skipped, fmt.Sprintf("the initial value of machine %s at %s cannot run at check time: %s", tn.Name, siteText(site), ab.msg), site}
			}
			ice("the control %d left machine %s's initial value", ab.kind, tn.Name)
		}
	}
	return nil
}

// machineLaw runs the reachability law law (Machine laws, above).
func (in *interp) machineLaw(law *check.Law, res Result) (out Result) {
	m := machineOf(law.Machine)
	fr := in.newFrame(law.Pkg, law.Decl)
	start := in.steps
	ms := &MachineSearch{}
	out = res
	out.Machine = ms
	defer func() {
		if r := recover(); r != nil {
			ab, ok := r.(*abrupt)
			if !ok {
				panic(r)
			}
			out.Status, out.Reason, out.Site = statusOf(ab), ab.msg, in.site(ab.pkg, ab.decl, ab.at)
			out.Evidence = ""
			ms.Complete = false
		}
		out.Steps = in.steps - start
	}()
	skip := func(why string) Result {
		out.Status, out.Reason = Skipped, why
		return out
	}
	pre := preflight{in: in, seen: map[syntax.Node]bool{}}
	if !m.step.Computed() {
		if why := pre.function(fr, m.step.Func); why != "" {
			return skip(why)
		}
	}
	if ab := m.values(in, fr); ab != nil {
		panic(ab)
	}
	// An always or sometimes law (X2) reads each state through its
	// predicate, a pure Ergo function of the state the checker admitted
	// (check/machinelaw.go); it runs where the step runs.
	if law.Pred != nil {
		if why := pre.function(fr, law.Pred); why != "" {
			return skip(why)
		}
	}
	std := ""
	keyless := testplan.KeyWhy(m.state, func(n *check.Named) bool {
		if p := n.Obj.Pkg; p != nil && p.Std() && std == "" {
			std = in.argumentType(n)
		}
		return false
	}, in.argumentType)
	if std != "" {
		return skip("the machine's state holds the std type " + std + ", whose key the test build may take from its runtime value")
	}

	// The starts: Initial, or the start of each listed input, or a drawn one.
	var starts []Value
	var startTypes []check.Type
	if m.start == nil {
		v, ok := in.initials[m.tn]
		if !ok {
			ice("machine %s has no initial value", m.tn.Name)
		}
		starts = []Value{v}
	} else {
		if !m.start.Computed() {
			if why := pre.function(fr, m.start.Func); why != "" {
				return skip(why)
			}
		}
		for _, p := range m.start.Type.Params {
			startTypes = append(startTypes, p.Type)
		}
		if lists, ok := listRun(startTypes); ok {
			combos := [][]testplan.Value{nil}
			for _, vs := range lists {
				var next [][]testplan.Value
				for _, c := range combos {
					for _, v := range vs {
						next = append(next, append(c[:len(c):len(c)], v))
					}
				}
				combos = next
			}
			for _, c := range combos {
				args := make([]Value, len(c))
				for i, v := range c {
					args[i] = in.listValue(fr, v)
				}
				starts = append(starts, mustValue(in.callValue(fr, nil, m.startV, args)))
			}
		} else {
			for _, t := range startTypes {
				if why := pre.generator(fr, t, nil, map[check.Type]bool{}); why != "" {
					return skip(why)
				}
			}
		}
	}
	var signals []Value
	if vs, ok := testplan.Domain(m.signal); ok {
		for _, v := range vs {
			signals = append(signals, in.listValue(fr, v))
		}
	} else if why := pre.generator(fr, m.signal, nil, map[check.Type]bool{}); why != "" {
		return skip(why)
	}

	g := explore.Graph[Value, Value]{Starts: starts, Signals: signals}
	g.Step = func(s, e Value) (Value, bool) {
		ms.Steps++
		mustCharge(in, fr, 1)
		return in.machineStep(fr, m, s, e)
	}
	if keyless == "" {
		g.Key = func(k *explore.Key, s Value) {
			in.keyOf(fr, k, m.state, s)
			mustCharge(in, fr, int64(len(k.Bytes()))) // the hash reads each byte
		}
	}
	if law.To != nil {
		if why := pre.function(fr, law.To); why != "" {
			return skip(why)
		}
		if starts == nil || signals == nil || g.Key == nil {
			return skip("a liveness law is decided only on the machine's whole graph, which cannot be listed or keyed here")
		}
		in.liveLaw(law, m, fr, g, ms, &out)
		return out
	}
	var targets []func(Value) bool
	var names []string
	for _, t := range law.Targets {
		t := t
		targets = append(targets, func(s Value) bool {
			mustCharge(in, fr, 1)
			return isVariant(t, s)
		})
		names = append(names, t.Obj.Name)
	}
	kind := law.Decl.Reach.Kind()
	broken := ""
	if law.Pred != nil {
		// As ergo test decides it (lower machinelaws.go): always p never
		// reaches a state where p is false, and sometimes p reaches one
		// where p holds. The predicate is called as the step is: a call
		// that does not complete unwinds the search.
		pred, holds := law.Pred, true
		name := law.Decl.Reach.Pred.Name
		if kind == "always" {
			kind, holds = "never", false
			names = append(names, "a state where "+name+" is false")
			broken = ", where " + name + " is false"
		} else {
			kind = "reaches"
			names = append(names, "a state where "+name+" holds")
		}
		targets = append(targets, func(s Value) bool {
			return mustValue(in.call(fr, nil, pred, nil, []Value{s})).(bool) == holds
		})
	}
	l := &machineRun{in: in, fr: fr, m: m, g: g, targets: targets, names: names, ms: ms, res: &out, broken: broken, invariant: law.Pred != nil}
	note, bounded := "", false
	if starts != nil && signals != nil {
		if g.Key == nil {
			note = "the state has no key: " + keyless
		} else {
			how, decided := l.all(kind)
			if decided {
				return out
			}
			note, bounded = how, true
		}
	}
	how := l.runs(kind, startTypes, note)
	if out.Status != "" {
		return out
	}
	out.Status = Passed
	switch {
	case how != "100 runs" || note == "":
		out.Reason = how
	case bounded:
		out.Reason = note + "; 100 runs; not proved"
	default:
		out.Reason = how + "; " + note
	}
	return out
}

// liveLaw decides a liveness law (X-LIVE) on the whole graph g, as ergo
// test does ($ExploreLive, lower machinelaws.go): leadsto p q is proved
// when no fair run meets p and never q after it, never leadsto p q when
// one does, shown by its lasso; a search the budget stops proves
// neither, so leadsto passes, not proved, and never leadsto fails.
func (in *interp) liveLaw(law *check.Law, m machine, fr *frame, g explore.Graph[Value, Value], ms *MachineSearch, out *Result) {
	pred := func(f *check.Func) func(Value) bool {
		return func(s Value) bool { return mustValue(in.call(fr, nil, f, nil, []Value{s})).(bool) }
	}
	var fair []explore.Fair
	vs, _ := testplan.Domain(m.signal)
	for _, v := range vs {
		f := explore.Unfair
		if len(v.Children) == 1 {
			if vn, ok := v.Children[0].Type.(*check.Named); ok {
				switch law.Fair[vn.Obj] {
				case "weak":
					f = explore.Weak
				case "strong":
					f = explore.Strong
				}
			}
		}
		fair = append(fair, f)
	}
	r := explore.Leadsto(g, pred(law.Pred), pred(law.To), fair, in.budget.States)
	ms.States, ms.Edges, ms.Complete = r.States, r.Edges, r.Complete
	itoa := strconv.Itoa
	leads := law.Pred.Name + " leads to " + law.To.Name
	never := law.Decl.Reach.Never != syntax.NoPos
	l := &machineRun{in: in, fr: fr, m: m, g: g, ms: ms, res: out}
	out.Status = Passed
	switch {
	case !r.Complete && !never:
		out.Reason = "not proved: explored " + itoa(r.States) + " states"
	case !r.Complete:
		l.refute("not found: the search stopped at " + itoa(r.States) + " states, and only a fair run it saw whole shows that " + leads + " does not hold")
	case !r.Found && never:
		l.refute("every fair run " + leads + " (" + itoa(r.States) + " states)")
	case !r.Found:
		l.proved("proved: "+itoa(r.States)+" states, "+itoa(r.Edges)+" edges", "")
	default:
		lasso := r.Lasso
		sigs := func(idx []int) []Value {
			out := make([]Value, len(idx))
			for i, e := range idx {
				out[i] = g.Signals[e]
			}
			return out
		}
		start := g.Starts[lasso.Start]
		text := l.text(start, sigs(lasso.Stem))
		met := explore.Replay(g, lasso.Start, lasso.Stem[:lasso.At])
		text += ", which meets " + in.argument(fr, m.state, met) + ", where " + law.Pred.Name + " holds, after " + itoa(lasso.At) + " signals"
		if len(lasso.Cycle) == 0 {
			text += ", then stays forever"
		} else {
			cycle := l.text(start, sigs(lasso.Cycle))
			text += ", then repeats " + cycle[strings.Index(cycle, " with ")+len(" with "):] + " forever"
		}
		text += ", and " + law.To.Name + " holds at none of its states after that"
		if never {
			l.proved("proved by the fair run "+text, text)
			return
		}
		ms.Run = text
		l.refute("the fair run " + text)
	}
}

// machineRun is one reachability law's run.
type machineRun struct {
	in      *interp
	fr      *frame
	m       machine
	g       explore.Graph[Value, Value]
	targets []func(Value) bool
	names   []string
	ms      *MachineSearch
	res     *Result
	// broken is what a never law's counterexample breaks: ", where p is
	// false" for an always law, else "". invariant marks an always or
	// sometimes law (X2).
	broken    string
	invariant bool
}

func (l *machineRun) refute(why string) {
	l.res.Status, l.res.Reason, l.res.Evidence = Refuted, why, ""
	l.res.Site = l.in.site(l.fr.pkg, l.fr.decl, l.fr.decl.Pos())
}

func (l *machineRun) proved(how, run string) {
	l.res.Status, l.res.Reason, l.res.Evidence, l.ms.Run = Passed, how, "proved", run
}

// text is the run from start by sigs, as $Trace writes it.
func (l *machineRun) text(start Value, sigs []Value) string {
	parts := make([]string, len(sigs))
	for i, e := range sigs {
		parts[i] = l.in.argument(l.fr, l.m.signal, e)
	}
	return "from " + l.in.argument(l.fr, l.m.state, start) + " with []" + l.in.argumentType(l.m.signal) + "{" + strings.Join(parts, ", ") + "}"
}

func (l *machineRun) counters(r explore.Result) {
	l.ms.States, l.ms.Edges, l.ms.Depth, l.ms.Checked, l.ms.Complete = r.States, r.Edges, r.Depth, r.Checked, r.Complete
}

// all decides the law on the graph ($ExploreAll), or returns what it
// checked and false when the budget of states stops it first.
func (l *machineRun) all(kind string) (string, bool) {
	budget := l.in.budget.States
	itoa := strconv.Itoa
	run := func(r explore.Result) (int, []Value, string) {
		start, idx := r.Run(r.Found)
		sigs := make([]Value, len(idx))
		for i, e := range idx {
			sigs[i] = l.g.Signals[e]
		}
		return start, sigs, l.text(l.g.Starts[start], sigs)
	}
	if kind == "path" {
		r := explore.Path(l.g, l.targets, budget)
		l.counters(r)
		if r.Found >= 0 {
			_, _, text := run(r)
			l.proved("proved by the run "+text, text)
			return "", true
		}
		if r.Complete {
			l.refute("no run follows the path [" + strings.Join(l.names, ", ") + "]")
			return "", true
		}
		return "no run follows the path in " + itoa(r.States) + " states", false
	}
	r := explore.SearchHeld(l.g, l.targets[0], budget)
	l.counters(r)
	if r.Found >= 0 {
		start, _, text := run(r)
		if kind == "reaches" {
			l.proved("proved by the run "+text, text)
			return "", true
		}
		l.ms.Run = text
		_, idx := r.Run(r.Found)
		l.refute("the run " + text + " reaches " + l.in.argument(l.fr, l.m.state, explore.Replay(l.g, start, idx)) + l.broken)
		return "", true
	}
	if r.Complete {
		if kind == "reaches" {
			l.refute("no run reaches " + l.names[0] + " (" + itoa(r.States) + " states)")
			return "", true
		}
		l.proved("proved: "+itoa(r.States)+" states, "+itoa(r.Edges)+" edges, longest shortest run "+itoa(r.Depth), "")
		return "", true
	}
	if kind == "reaches" {
		return "no run of at most " + itoa(r.Checked) + " signals reaches " + l.names[0] + "; " + itoa(r.States) + " states", false
	}
	return "no counterexample in runs of at most " + itoa(r.Checked) + " signals; " + itoa(r.States) + " states", false
}

// runs runs the law over 100 generated runs ($ExploreRuns): the same draws
// in the same order from the stream of the law's name. It returns how the
// law held, or sets the result when a run refutes or proves it.
func (l *machineRun) runs(kind string, startTypes []check.Type, note string) string {
	in, fr, g := l.in, l.fr, l.g
	seed := in.budget.Seed
	r := testgen.New(seed, l.res.Name)
	r.Charge = func(n int64) { mustCharge(in, fr, n) }
	walk := g.Key != nil && g.Signals != nil
	type node struct {
		s      Value
		parent int
		sig    Value
	}
	trace := func(nodes []node, i int) (string, []Value) {
		var sigs []Value
		for ; nodes[i].parent >= 0; i = nodes[i].parent {
			sigs = append(sigs, nodes[i].sig)
		}
		for a, b := 0, len(sigs)-1; a < b; a, b = a+1, b-1 {
			sigs[a], sigs[b] = sigs[b], sigs[a]
		}
		return l.text(nodes[i].s, sigs), sigs
	}
	for i := 1; i <= testplan.Cases; i++ {
		l.ms.Runs = i
		r.SetSize(i / 4)
		var s Value
		if g.Starts != nil {
			s = g.Starts[r.Intn(len(g.Starts))]
		} else {
			args := make([]Value, len(startTypes))
			for k, t := range startTypes {
				args[k] = in.generate(fr, r, t, testplan.Depth, nil)
			}
			s = mustValue(in.callValue(fr, nil, l.m.startV, args))
		}
		var sigs []Value
		if d := testplan.Depth; d > 0 {
			n := r.Intn(r.Limit(d) + 1)
			mustCharge(in, fr, int64(n))
			sigs = make([]Value, n)
			for k := range sigs {
				if g.Signals != nil {
					sigs[k] = g.Signals[r.Intn(len(g.Signals))]
				} else {
					sigs[k] = in.generate(fr, r, l.m.signal, d-1, nil)
				}
			}
		}
		nodes := []node{{s: s, parent: -1}}
		for _, e := range sigs {
			if walk {
				moves := explore.Moves(g, s)
				if len(moves) == 0 {
					break
				}
				e = g.Signals[moves[r.Intn(len(moves))]]
			}
			next, ok := g.Step(s, e)
			if !ok {
				break
			}
			s = next
			nodes = append(nodes, node{s: s, parent: len(nodes) - 1, sig: e})
		}
		for k := range nodes {
			switch {
			case kind == "never" && l.targets[0](nodes[k].s):
				text, _ := trace(nodes, k)
				l.ms.Run = text
				l.refute("the run " + text + " reaches " + in.argument(fr, l.m.state, nodes[k].s) + l.broken)
				return ""
			case kind == "reaches" && l.targets[0](nodes[k].s):
				text, _ := trace(nodes, k)
				l.proved("proved by the run "+text, text)
				return ""
			case kind == "path" && k == len(l.targets)-1:
				held := true
				for j := 0; j <= k; j++ {
					held = held && l.targets[j](nodes[j].s)
				}
				if held {
					text, _ := trace(nodes, k)
					l.proved("proved by the run "+text, text)
					return ""
				}
			}
		}
	}
	if kind == "never" {
		l.res.Evidence = "tested"
		return "100 runs"
	}
	if kind == "path" {
		l.refute("no generated run follows the path [" + strings.Join(l.names, ", ") + "]")
		return ""
	}
	if l.invariant {
		// A sometimes law with no witness in the runs is not found: the
		// graph was not decided, so no witness is no proof either way.
		l.refute("not found: no generated run reaches " + l.names[0])
		return ""
	}
	l.refute("no generated run reaches " + l.names[0])
	return ""
}

// listRun lists each input's values, every combination at most
// testplan.CaseCap (lower lawcases.go enumRun).
func listRun(types []check.Type) ([][]testplan.Value, bool) {
	n := 1
	var all [][]testplan.Value
	for _, t := range types {
		vs, ok := testplan.Domain(t)
		if !ok || n*len(vs) > testplan.CaseCap {
			return nil, false
		}
		n *= len(vs)
		all = append(all, vs)
	}
	return all, true
}

// machineStep is one edge of the machine: the next state, and false when
// the decision is Done. Another completion than a typed failure (a defect,
// the budget, a form check time does not run) unwinds the search.
func (in *interp) machineStep(fr *frame, m machine, s, e Value) (Value, bool) {
	d, ab := in.callValue(fr, nil, m.stepV, []Value{s, e})
	if ab != nil {
		if ab.kind == ctlFail {
			return s, true // a step's failure keeps the state, as Reject does
		}
		panic(ab)
	}
	r, ok := d.(*record)
	if !ok || r.t.Obj.Pkg == nil || r.t.Obj.Pkg.Path != "prelude" {
		ice("the step of machine %s returned %T, not a Decision", m.tn.Name, d)
	}
	switch r.t.Obj.Name {
	case "Enter", "Stay", "Emit", "Tell":
		for i, f := range structOf(r.t).Fields {
			if f.Name == "Next" {
				return r.fields[i], true
			}
		}
		ice("the prelude's %s has no Next", r.t.Obj.Name)
	case "Done":
		return s, false
	}
	return s, true // Ignore and Reject keep the state
}

// isVariant reports whether the state s is a value of the variant t.
func isVariant(t check.Type, s Value) bool {
	r, ok := s.(*record)
	if !ok {
		return false
	}
	switch u := t.(type) {
	case *check.Named:
		if _, isUnion := u.Underlying().(*check.Union); isUnion {
			return variantIndex(u.Underlying().(*check.Union).Variants, s) >= 0
		}
		return r.t.Obj == u.Obj
	case *check.Union:
		return variantIndex(u.Variants, s) >= 0
	}
	return false
}

// variantIndex is the index of the first variant of vs that s is a value
// of, as a Go type switch picks its first matching case, or -1.
func variantIndex(vs []check.Type, s Value) int {
	for i, v := range vs {
		if isVariant(v, s) {
			return i
		}
	}
	return -1
}

// keyOf writes the key of v, of type t, to k (testplan, encoding.go): the
// bytes the test build's key function writes for the same value. Each
// component costs a step before it is written; a string its bytes; a Map's
// ordering its comparisons.
func (in *interp) keyOf(fr *frame, k *explore.Key, t check.Type, v Value) {
	mustCharge(in, fr, 1)
	switch u := t.(type) {
	case *check.Basic:
		in.keyScalar(fr, k, u, v)
	case *check.Slice:
		xs := v.(sliceV).elems()
		k.Tag(len(xs))
		for _, x := range xs {
			in.keyOf(fr, k, u.Elem, x)
		}
	case *check.Map:
		m := v.(mapV).b.plain()
		n := int64(len(m))
		mustCharge(in, fr, n*int64(bits.Len64(uint64(n))+1))
		explore.Map(k, m, func(sub *explore.Key, a, b Value) {
			in.keyOf(fr, sub, u.Key, a)
			in.keyOf(fr, sub, u.Elem, b)
		})
	case *check.Tuple:
		for i, x := range v.(tuple).elems {
			in.keyOf(fr, k, u.Types[i], x)
		}
	case *check.Union:
		in.keyVariant(fr, k, t, u.Variants, v)
	case *check.Named:
		switch under := u.Underlying().(type) {
		case *check.Struct:
			r := v.(*record)
			for i, f := range under.Fields {
				in.keyOf(fr, k, f.Type, r.fields[i])
			}
		case *check.Union:
			in.keyVariant(fr, k, t, under.Variants, v)
		default:
			in.keyOf(fr, k, under, v)
		}
	default:
		ice("a state key of %s", t)
	}
}

func (in *interp) keyVariant(fr *frame, k *explore.Key, t check.Type, vs []check.Type, v Value) {
	i := variantIndex(vs, v)
	if i < 0 {
		panic(fr.unsupported(fr.decl, "a state key of a %s value that is not a record variant", t))
	}
	k.Tag(i)
	in.keyOf(fr, k, vs[i], v)
}

func (in *interp) keyScalar(fr *frame, k *explore.Key, b *check.Basic, v Value) {
	switch testplan.ScalarOf(b.Kind) {
	case testplan.ScalarBool:
		k.Bool(v.(bool))
		return
	case testplan.ScalarString:
		s := v.(string)
		mustCharge(in, fr, int64(len(s)))
		k.String(s)
		return
	case testplan.ScalarInt:
		switch x := v.(type) {
		case int8:
			k.Int(int64(x))
		case int16:
			k.Int(int64(x))
		case int32:
			k.Int(int64(x))
		case int64:
			k.Int(x)
		}
		return
	case testplan.ScalarUint:
		switch x := v.(type) {
		case uint8:
			k.Uint(uint64(x))
		case uint16:
			k.Uint(uint64(x))
		case uint32:
			k.Uint(uint64(x))
		case uint64:
			k.Uint(x)
		}
		return
	case testplan.ScalarFloat:
		switch x := v.(type) {
		case float32:
			k.Float(float64(x))
		case float64:
			k.Float(x)
		}
		return
	case testplan.ScalarComplex:
		switch x := v.(type) {
		case complex64:
			k.Complex(complex128(x))
		case complex128:
			k.Complex(x)
		}
		return
	}
	ice("a state key of the basic type %s", b)
}
