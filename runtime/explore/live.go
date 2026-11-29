package explore

// Liveness (types.md, Laws 13, X-LIVE): `law L leadsto p q` holds when
// every fair run that meets a state where p holds meets, then or later, a
// state where q holds; `law L never leadsto p q` when some fair run does
// not. Both are decided on the whole graph: a violation of leadsto is a
// lasso, a shortest run to a state where p holds and q does not, then a
// path through states where q does not hold to a cycle of such states that
// a fair run may follow forever.
//
// A run may stay at a state forever (it stutters: no signal is sent), and a
// signal whose step keeps the state (Ignore, Reject, a step failure) or
// ends the run (Done) is not enabled there. Fairness is declared per
// signal: a weakly fair signal is not enabled forever without being sent,
// a strongly fair one is not enabled infinitely often without being sent.
// An unfair signal promises nothing, so with no fairness every state where
// p holds and q does not is the stem of a lasso that stays there.
//
// The cycle is found as Streett emptiness is (Emerson and Lei): the
// strongly connected components of the states where q does not hold, each
// kept when every weakly fair signal is sent inside it or disabled at one
// of its states, and searched again without the states that enable a
// strongly fair signal that is not sent inside it. Prior art: TLC checks
// `P ~> Q` under WF and SF by the same search on its behaviour graph
// (tableau times states); SPIN's acceptance-cycle search with weak
// fairness; Quint passes liveness to Apalache or TLC.

// Fair is the fairness a machine declares for a signal.
type Fair uint8

const (
	// Unfair is a signal with no fairness declared: a run may never send it.
	Unfair Fair = iota
	// Weak is `fair weak V`: a signal that stays enabled is sent.
	Weak
	// Strong is `fair strong V`: a signal enabled again and again is sent.
	Strong
)

// Lasso is a run that a fair run may follow forever: from Starts[Start] by
// the signals Stem to the cycle's first state, then by the signals Cycle
// back to it, again and again. At is the number of stem signals to the
// state where p holds and q does not; from there on q holds at no state.
// An empty Cycle stays at the cycle's first state forever.
type Lasso struct {
	Start int
	Stem  []int
	At    int
	Cycle []int
}

// Live is what a liveness search did: Found and its Lasso when some fair
// run violates the leads-to; the states and edges seen; Complete when the
// whole graph was seen within the budget (only then does Found decide).
type Live struct {
	Found         bool
	Lasso         Lasso
	States, Edges int
	Complete      bool
}

// liveGraph is the explored graph as the decision reads it: node i was
// reached by the signal via[i] from parent[i] (or is Starts[via[i]] when
// parent[i] is -1), in breadth-first order, so a node's tree path is a
// shortest run; next[i] are its edges to other states, in signal order;
// p and q the predicates at each node.
type liveGraph struct {
	parent, via []int
	next        [][]liveEdge
	p, q        []bool
}

type liveEdge struct{ sig, to int }

// Leadsto decides `leadsto p q` on g under fair, the fairness of each of
// g's signals, within budget states.
func Leadsto[S, E any](g Graph[S, E], p, q func(S) bool, fair []Fair, budget int) Live {
	lg, out := exploreLive(g, p, q, budget)
	if !out.Complete {
		return out
	}
	out.Lasso, out.Found = lg.decide(fair)
	return out
}

// exploreLive explores g breadth first, as Search does, and keeps every
// edge. It holds the pending layer's states, never the whole graph's.
func exploreLive[S, E any](g Graph[S, E], p, q func(S) bool, budget int) (liveGraph, Live) {
	var lg liveGraph
	var out Live
	ids := map[Hash]int{}
	var k Key
	id := func(s S) (int, bool) {
		k.Reset()
		g.Key(&k, s)
		h := k.Sum()
		if i, ok := ids[h]; ok {
			return i, false
		}
		i := len(lg.parent)
		ids[h] = i
		return i, true
	}
	add := func(s S, parent, via int) {
		lg.parent = append(lg.parent, parent)
		lg.via = append(lg.via, via)
		lg.next = append(lg.next, nil)
		lg.p = append(lg.p, p(s))
		lg.q = append(lg.q, q(s))
	}
	type held struct {
		s  S
		id int
	}
	var frontier []held
	for i, s := range g.Starts {
		n, fresh := id(s)
		if !fresh {
			continue
		}
		if n == budget {
			out.States = n
			return lg, out
		}
		add(s, -1, i)
		frontier = append(frontier, held{s, n})
	}
	for len(frontier) > 0 {
		var next []held
		for _, f := range frontier {
			for e, sig := range g.Signals {
				t, ok := g.Step(f.s, sig)
				if !ok {
					continue
				}
				out.Edges++
				n, fresh := id(t)
				if fresh {
					if n == budget {
						out.States = n
						return lg, out
					}
					add(t, f.id, e)
					next = append(next, held{t, n})
				}
				if n != f.id {
					lg.next[f.id] = append(lg.next[f.id], liveEdge{e, n})
				}
			}
		}
		frontier = next
	}
	out.States, out.Complete = len(lg.parent), true
	return lg, out
}

// decide finds a lasso of lg under fair: the first node in breadth-first
// order where p holds and q does not and from which a fair cycle of states
// where q does not hold is reachable through such states.
func (lg liveGraph) decide(fair []Fair) (Lasso, bool) {
	n := len(lg.parent)
	core := make([]int, n) // the fair component a node is in, or -1
	for i := range core {
		core[i] = -1
	}
	comps := lg.fairComponents(fair, core)
	if len(comps) == 0 {
		return Lasso{}, false
	}
	// back: the nodes where q does not hold that reach a fair component
	// through such nodes.
	back := make([]bool, n)
	rev := make([][]int, n)
	for i := range lg.next {
		for _, e := range lg.next[i] {
			rev[e.to] = append(rev[e.to], i)
		}
	}
	var work []int
	for i := range core {
		if core[i] >= 0 {
			back[i] = true
			work = append(work, i)
		}
	}
	for len(work) > 0 {
		v := work[len(work)-1]
		work = work[:len(work)-1]
		for _, u := range rev[v] {
			if !back[u] && !lg.q[u] {
				back[u] = true
				work = append(work, u)
			}
		}
	}
	at := -1
	for i := 0; i < n; i++ {
		if lg.p[i] && !lg.q[i] && back[i] {
			at = i
			break
		}
	}
	if at < 0 {
		return Lasso{}, false
	}
	var l Lasso
	l.Start, l.Stem = lg.treeRun(at)
	l.At = len(l.Stem)
	notQ := func(v int) bool { return !lg.q[v] }
	path, c := lg.walk(at, notQ, func(v int) bool { return core[v] >= 0 })
	l.Stem = append(l.Stem, path...)
	l.Cycle = lg.cycle(c, comps[core[c]], fair)
	return l, true
}

// treeRun is the shortest run to node i: its start and its signals.
func (lg liveGraph) treeRun(i int) (int, []int) {
	var sigs []int
	for lg.parent[i] >= 0 {
		sigs = append(sigs, lg.via[i])
		i = lg.parent[i]
	}
	for a, b := 0, len(sigs)-1; a < b; a, b = a+1, b-1 {
		sigs[a], sigs[b] = sigs[b], sigs[a]
	}
	return lg.via[i], sigs
}

// walk is a shortest path from `from` through nodes where inside holds to
// the first node where goal holds (from itself when goal holds there):
// its signals and that node. A goal must be reachable.
func (lg liveGraph) walk(from int, inside, goal func(int) bool) ([]int, int) {
	if goal(from) {
		return nil, from
	}
	prev := map[int]liveEdge{from: {-1, -1}}
	queue := []int{from}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, e := range lg.next[v] {
			if _, seen := prev[e.to]; seen || !inside(e.to) {
				continue
			}
			prev[e.to] = liveEdge{e.sig, v}
			if goal(e.to) {
				var sigs []int
				for w := e.to; w != from; w = prev[w].to {
					sigs = append(sigs, prev[w].sig)
				}
				for a, b := 0, len(sigs)-1; a < b; a, b = a+1, b-1 {
					sigs[a], sigs[b] = sigs[b], sigs[a]
				}
				return sigs, e.to
			}
			queue = append(queue, e.to)
		}
	}
	panic("explore: the lasso's goal is unreachable")
}

// enabled reports whether the signal sig moves node v to another state.
func (lg liveGraph) enabled(v, sig int) bool {
	for _, e := range lg.next[v] {
		if e.sig == sig {
			return true
		}
	}
	return false
}

// fairComponents are the fair components of the nodes where q does not
// hold, each a set of nodes; core[v] is the index of v's.
func (lg liveGraph) fairComponents(fair []Fair, core []int) [][]int {
	var out [][]int
	in := make([]bool, len(lg.parent))
	var all []int
	for i := range lg.q {
		if !lg.q[i] {
			all = append(all, i)
		}
	}
	work := [][]int{all}
	for len(work) > 0 {
		set := work[len(work)-1]
		work = work[:len(work)-1]
		for _, v := range set {
			in[v] = true
		}
		comps := lg.components(set, in)
		for _, v := range set {
			in[v] = false
		}
		for _, c := range comps {
			keep, drop := lg.judge(c, fair)
			switch {
			case !keep:
			case len(drop) > 0:
				var rest []int
				for _, v := range c {
					if !drop[v] {
						rest = append(rest, v)
					}
				}
				if len(rest) > 0 {
					work = append(work, rest)
				}
			default:
				for _, v := range c {
					core[v] = len(out)
				}
				out = append(out, c)
			}
		}
	}
	return out
}

// judge decides a component c: keep is false when a weakly fair signal is
// enabled at each of its states and sent inside it at none (no run inside
// c is fair); drop is the states that enable a strongly fair signal that
// is never sent inside c (a fair run inside c avoids them), else nil.
func (lg liveGraph) judge(c []int, fair []Fair) (keep bool, drop map[int]bool) {
	member := make(map[int]bool, len(c))
	for _, v := range c {
		member[v] = true
	}
	sent := map[int]bool{}
	for _, v := range c {
		for _, e := range lg.next[v] {
			if member[e.to] {
				sent[e.sig] = true
			}
		}
	}
	for sig, f := range fair {
		if f == Unfair || sent[sig] {
			continue
		}
		everywhere := true
		for _, v := range c {
			if lg.enabled(v, sig) {
				if f == Strong {
					if drop == nil {
						drop = map[int]bool{}
					}
					drop[v] = true
				}
			} else {
				everywhere = false
			}
		}
		if f == Weak && everywhere {
			return false, nil
		}
	}
	return true, drop
}

// components are the strongly connected components of the nodes set
// (in[v] marks them), by Tarjan's algorithm without recursion. Every node
// is a component's member: a run may stay at a state, so even a lone node
// is a cycle.
func (lg liveGraph) components(set []int, in []bool) [][]int {
	index := map[int]int{}
	low := map[int]int{}
	onStack := map[int]bool{}
	var stack []int
	var out [][]int
	type frame struct{ v, edge int }
	for _, root := range set {
		if _, seen := index[root]; seen {
			continue
		}
		calls := []frame{{root, 0}}
		index[root], low[root] = len(index), len(index)
		stack = append(stack, root)
		onStack[root] = true
		for len(calls) > 0 {
			f := &calls[len(calls)-1]
			v := f.v
			if f.edge < len(lg.next[v]) {
				w := lg.next[v][f.edge].to
				f.edge++
				if !in[w] {
					continue
				}
				if _, seen := index[w]; !seen {
					index[w], low[w] = len(index), len(index)
					stack = append(stack, w)
					onStack[w] = true
					calls = append(calls, frame{w, 0})
				} else if onStack[w] {
					low[v] = min(low[v], index[w])
				}
				continue
			}
			calls = calls[:len(calls)-1]
			if len(calls) > 0 {
				u := calls[len(calls)-1].v
				low[u] = min(low[u], low[v])
			}
			if low[v] == index[v] {
				var c []int
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					onStack[w] = false
					c = append(c, w)
					if w == v {
						break
					}
				}
				out = append(out, c)
			}
		}
	}
	return out
}

// cycle is a fair cycle from c through the fair component comp: it visits
// a state that disables each weakly fair signal enabled at c (or sends it
// when it is enabled at every state of comp), sends each strongly fair
// signal sent inside comp, and comes back to c. Its signals, in order.
func (lg liveGraph) cycle(c int, comp []int, fair []Fair) []int {
	member := make(map[int]bool, len(comp))
	for _, v := range comp {
		member[v] = true
	}
	inside := func(v int) bool { return member[v] }
	var sigs []int
	at := c
	send := func(sig int) {
		for _, u := range comp {
			for _, e := range lg.next[u] {
				if e.sig == sig && member[e.to] {
					path, _ := lg.walk(at, inside, func(v int) bool { return v == u })
					sigs = append(append(sigs, path...), sig)
					at = e.to
					return
				}
			}
		}
	}
	for sig, f := range fair {
		switch f {
		case Weak:
			if !lg.enabled(c, sig) {
				continue
			}
			off := -1
			for _, u := range comp {
				if !lg.enabled(u, sig) {
					off = u
					break
				}
			}
			if off < 0 {
				send(sig)
				continue
			}
			path, _ := lg.walk(at, inside, func(v int) bool { return v == off })
			sigs = append(sigs, path...)
			at = off
		case Strong:
			send(sig)
		}
	}
	if at != c {
		path, _ := lg.walk(at, inside, func(v int) bool { return v == c })
		sigs = append(sigs, path...)
	}
	return sigs
}
