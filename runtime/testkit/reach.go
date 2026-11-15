package testkit

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"ergo.local/prototype/runtime/explore"
	"ergo.local/prototype/runtime/testgen"
)

// Graph is a machine as a reachability law explores it (MU6, X1): its
// starts when they can be listed (else Start draws one), its signals when
// they can be listed (else Signal draws one), its step as an edge (false
// when the step ends the run), its literals, the law's targets in order,
// the key of its state (nil, and Keyless says why, when it has none), and
// the texts a counterexample's test is written with: the machine of each
// listed start, machines.From and machines.Running as the file names
// them, the target, the import the test needs, and the source file. An
// invariant law (X2) has Pred, its predicate's name, and no target: its
// Targets[0] is the predicate's failure for always (decided as never) and
// the predicate for sometimes (decided as reaches).
type Graph[S, E any] struct {
	Starts     []S
	Start      func(*Rand, int) S
	Signals    []E
	Signal     func(*Rand, int) E
	Step       func(S, E) (S, bool)
	Show       func(S) string
	ShowSignal func(E) string
	SignalType string
	Targets    []func(S) bool
	Names      []string
	Key        func(*explore.Key, S)
	Keyless    string
	Machines   []string
	From       string
	Running    string
	Target     string
	Pred       string
	Needs      string
	File       string
}

// Goal is the text of the law's first target: a variant's name, or the
// states where an invariant law's predicate is false (always) or true
// (sometimes).
func Goal[S, E any](g Graph[S, E], kind string) string {
	switch {
	case g.Pred == "":
		return g.Names[0]
	case kind == "never":
		return "a state where " + g.Pred + " is false"
	}
	return "a state where " + g.Pred + " holds"
}

// Broken is what a counterexample's last state breaks: ", where p is
// false" for an always law, else "".
func Broken[S, E any](g Graph[S, E]) string {
	if g.Pred == "" {
		return ""
	}
	return ", where " + g.Pred + " is false"
}

// Verdict is the line of a law that holds: the head, then how in
// parentheses; the lines after how's first are a witness's program, which
// follow the parentheses.
func Verdict(head, how string) string {
	if i := strings.Index(how, "\n"); i >= 0 {
		return head + " (" + how[:i] + ")" + how[i:]
	}
	return head + " (" + how + ")"
}

// Node is a state a generated run reached: from the start of its run, or
// from the node parent by the signal sig.
type Node[S, E any] struct {
	s      S
	parent int
	sig    E
}

// Explore decides the law of kind ("reaches", "never" or "path") on g
// with a budget of states. It returns how the law holds; a law that does
// not hold sets where and panics as a refuted law (Refuted).
func Explore[S, E any](g Graph[S, E], kind string, seed uint64, budget int, name, at string, where *string) string {
	note, bounded := "", false
	if g.Starts != nil && g.Signals != nil {
		if g.Key == nil {
			note = "the state has no key: " + g.Keyless
		} else {
			how, decided := ExploreAll(g, kind, budget, name, at, where)
			if decided {
				return how
			}
			note, bounded = how, true
		}
	}
	how := ExploreRuns(g, kind, seed, budget, name, at, where, note)
	switch {
	case how != "100 runs" || note == "":
		return how
	case bounded:
		return note + "; 100 runs; not proved"
	}
	return how + "; " + note
}

// Signals is the Ergo text of the signals of a run.
func Signals[S, E any](g Graph[S, E], sigs []E) string {
	parts := make([]string, len(sigs))
	for i, e := range sigs {
		parts[i] = g.ShowSignal(e)
	}
	return "[]" + g.SignalType + "{" + strings.Join(parts, ", ") + "}"
}

// Block is a counterexample of a never law as an Ergo test that fails by
// itself (the run from start by sigs, on the machine of the listed start
// m, or none when the start was drawn), then the command that replays the
// search.
func Block[S, E any](g Graph[S, E], name string, m int, start S, sigs []E, replay string) string {
	check := []string{"match r.State {", "case " + g.Target + ":", "\tassert false", "case _:", "}"}
	if g.Pred != "" {
		check = []string{"assert " + g.Pred + "(r.State)"}
	}
	return Program(g, name, "Counterexample", m, start, sigs, check, nil) + "\n" + Replay(g.File, strings.TrimPrefix(name, "law "), replay)
}

// Witness is the witness of a sometimes law (X2) as an Ergo test that
// passes by itself: the run ends running, in a state where the predicate
// holds.
func Witness[S, E any](g Graph[S, E], name string, m int, start S, sigs []E) string {
	return Program(g, name, "Witness", m, start, sigs, []string{"assert " + g.Pred + "(r.State)"}, []string{"assert false"})
}

// Program is the run from start by sigs, on the machine of the listed
// start m, as an Ergo test named for the law name and suffix: running are
// its statements when the run ends running (its last state is r.State),
// other those when it does not. It is "" when the start was drawn.
func Program[S, E any](g Graph[S, E], name, suffix string, m int, start S, sigs []E, running, other []string) string {
	if m < 0 || m >= len(g.Machines) {
		return ""
	}
	text := "\n" + g.Needs +
		"\ttest " + strings.ReplaceAll(strings.TrimPrefix(name, "law "), ".", "") + suffix + " {\n" +
		"\t\tmatch try " + g.From + g.Machines[m] + ", " + g.Show(start) + ", " + Signals(g, sigs) + ") {\n" +
		"\t\tcase " + g.Running + " as r:\n"
	for _, line := range running {
		text += "\t\t\t" + line + "\n"
	}
	text += "\t\tcase _:\n"
	for _, line := range other {
		text += "\t\t\t" + line + "\n"
	}
	return text + "\t\t}\n\t}"
}

// Refute ends a reachability law that does not hold, at its declaration.
func Refute(at, text string) {
	panic(Assertion{at: at, text: text, what: "law refuted", declaration: at})
}

// ExploreAll decides the law on the graph by runtime/explore's
// breadth-first search, within budget states. When the budget stops it
// first, it returns what it checked and false.
func ExploreAll[S, E any](g Graph[S, E], kind string, budget int, name, at string, where *string) (string, bool) {
	x := explore.Graph[S, E]{Starts: g.Starts, Signals: g.Signals, Step: g.Step, Key: g.Key}
	itoa := strconv.Itoa
	run := func(r explore.Result) (int, []E, string) {
		start, idx := r.Run(r.Found)
		sigs := make([]E, len(idx))
		for i, e := range idx {
			sigs[i] = g.Signals[e]
		}
		return start, sigs, "from " + g.Show(g.Starts[start]) + " with " + Signals(g, sigs)
	}
	if kind == "path" {
		r := explore.Path(x, g.Targets, budget)
		if r.Found >= 0 {
			_, _, text := run(r)
			return "proved by the run " + text, true
		}
		if r.Complete {
			*where = itoa(r.States) + " states, every run"
			Refute(at, "no run follows the path ["+strings.Join(g.Names, ", ")+"]\n"+Replay(g.File, strings.TrimPrefix(name, "law "), "--states "+itoa(budget)))
		}
		return "no run follows the path in " + itoa(r.States) + " states", false
	}
	r := explore.Search(x, g.Targets[0], budget)
	if r.Found >= 0 {
		start, sigs, text := run(r)
		if kind == "reaches" {
			if g.Pred != "" {
				text += Witness(g, name, start, g.Starts[start], sigs)
			}
			return "proved by the run " + text, true
		}
		*where = itoa(r.States) + " states, " + itoa(len(sigs)) + " signals"
		end := g.Starts[start]
		for _, e := range sigs {
			end, _ = g.Step(end, e)
		}
		Refute(at, "the run "+text+" reaches "+g.Show(end)+Broken(g)+Block(g, name, start, g.Starts[start], sigs, "--states "+itoa(r.States)))
	}
	if r.Complete {
		if kind == "reaches" {
			*where = itoa(r.States) + " states, every run"
			Refute(at, "no run reaches "+Goal(g, kind)+" ("+itoa(r.States)+" states)\n"+Replay(g.File, strings.TrimPrefix(name, "law "), "--states "+itoa(budget)))
		}
		return "proved: " + itoa(r.States) + " states, " + itoa(r.Edges) + " edges, longest shortest run " + itoa(r.Depth), true
	}
	if kind == "reaches" {
		return "no run of at most " + itoa(r.Checked) + " signals reaches " + Goal(g, kind) + "; " + itoa(r.States) + " states", false
	}
	return "no counterexample in runs of at most " + itoa(r.Checked) + " signals; " + itoa(r.States) + " states", false
}

// ExploreRuns runs the law over 100 generated runs: each from a start,
// with up to the run's size of signals. When the state has a key and the
// signals are listed, each step picks among the signals that change the
// state (runtime/explore Moves), else each listed signal is as likely as
// another. A never law fails at the first run that reaches its target; a
// reaches or path law holds at the first run that is a witness, and fails
// when no run is; note says why the graph was not decided.
func ExploreRuns[S, E any](g Graph[S, E], kind string, seed uint64, budget int, name, at string, where *string, note string) string {
	replay := "--seed " + strconv.FormatUint(seed, 10)
	if g.Key != nil && g.Starts != nil && g.Signals != nil {
		replay = "--states " + strconv.Itoa(budget) + " " + replay
	}
	r := NewRand(seed, name)
	draw := g.Signal
	if g.Signals != nil {
		draw = func(r *Rand, _ int) E { return g.Signals[r.Intn(len(g.Signals))] }
	}
	walk := g.Key != nil && g.Signals != nil
	x := explore.Graph[S, E]{Signals: g.Signals, Step: g.Step, Key: g.Key}
	for i := 1; i <= 100; i++ {
		r.size = i / 4
		var s S
		m := -1
		if g.Starts != nil {
			m = r.Intn(len(g.Starts))
			s = g.Starts[m]
		} else {
			s = g.Start(r, testgen.Depth)
		}
		sigs := GenSlice(r, testgen.Depth, draw)
		nodes := []Node[S, E]{{s: s, parent: -1}}
		for _, e := range sigs {
			if walk {
				moves := explore.Moves(x, s)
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
			nodes = append(nodes, Node[S, E]{s: s, parent: len(nodes) - 1, sig: e})
		}
		for k := range nodes {
			switch {
			case kind == "never" && g.Targets[0](nodes[k].s):
				*where = "run " + strconv.Itoa(i) + " of 100, seed " + strconv.FormatUint(seed, 10) + ", size " + strconv.Itoa(i/4)
				var run []E
				for _, n := range nodes[1 : k+1] {
					run = append(run, n.sig)
				}
				Refute(at, "the run "+Trace(g, nodes, k)+" reaches "+g.Show(nodes[k].s)+Broken(g)+Block(g, name, m, nodes[0].s, run, replay))
			case kind == "reaches" && g.Targets[0](nodes[k].s):
				text := "proved by the run " + Trace(g, nodes, k)
				if g.Pred != "" {
					var run []E
					for _, n := range nodes[1 : k+1] {
						run = append(run, n.sig)
					}
					text += Witness(g, name, m, nodes[0].s, run)
				}
				return text
			case kind == "path" && k == len(g.Targets)-1:
				held := true
				for j := 0; j <= k; j++ {
					held = held && g.Targets[j](nodes[j].s)
				}
				if held {
					return "proved by the run " + Trace(g, nodes, k)
				}
			}
		}
	}
	if kind == "never" {
		return "100 runs"
	}
	*where = "100 runs, seed " + strconv.FormatUint(seed, 10)
	if note != "" {
		*where += "; " + note
	}
	if kind == "path" {
		Refute(at, "no generated run follows the path ["+strings.Join(g.Names, ", ")+"]\n"+Replay(g.File, strings.TrimPrefix(name, "law "), replay))
	}
	if g.Pred != "" {
		// A sometimes law with no witness in the runs is not found: the
		// graph was not decided, so no witness is no proof either way.
		Refute(at, "not found: no generated run reaches "+Goal(g, kind)+"\n"+Replay(g.File, strings.TrimPrefix(name, "law "), replay))
	}
	Refute(at, "no generated run reaches "+g.Names[0]+"\n"+Replay(g.File, strings.TrimPrefix(name, "law "), replay))
	return ""
}

// Trace is the run that reached nodes[i]: its start and its signals.
func Trace[S, E any](g Graph[S, E], nodes []Node[S, E], i int) string {
	var sigs []E
	for ; nodes[i].parent >= 0; i = nodes[i].parent {
		sigs = append(sigs, nodes[i].sig)
	}
	for a, b := 0, len(sigs)-1; a < b; a, b = a+1, b-1 {
		sigs[a], sigs[b] = sigs[b], sigs[a]
	}
	return "from " + g.Show(nodes[i].s) + " with " + Signals(g, sigs)
}

// States reads --states N, N a positive decimal, the budget of states of
// every reachability law's search; 1,000,000 by default.
func States() int {
	v, given := Flag("states")
	if !given {
		return 1000000
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		fmt.Fprintln(os.Stderr, "usage: [--states N], N a positive number, not "+v)
		os.Exit(2)
	}
	return n
}
