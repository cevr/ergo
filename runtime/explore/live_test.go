package explore

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"
)

// liveTable is a generated graph for Leadsto: a table (next, starts,
// budget) with the predicates p and q at each state and the fairness of
// each signal.
type liveTable struct {
	table
	p, q []bool
	fair []Fair
}

func genLive(r *rand.Rand) liveTable {
	n, m := 1+r.Intn(8), 1+r.Intn(3)
	t := liveTable{table: table{next: make([][]int, n), budget: 1 + r.Intn(n+4)}}
	for i := range t.next {
		t.next[i] = make([]int, m)
		for e := range t.next[i] {
			switch r.Intn(5) {
			case 0:
				t.next[i][e] = -1
			case 1:
				t.next[i][e] = i
			default:
				t.next[i][e] = r.Intn(n)
			}
		}
		t.p = append(t.p, r.Intn(2) == 0)
		t.q = append(t.q, r.Intn(3) == 0)
	}
	for k := 1 + r.Intn(2); k > 0; k-- {
		t.starts = append(t.starts, r.Intn(n))
	}
	for e := 0; e < m; e++ {
		t.fair = append(t.fair, Fair(r.Intn(3)))
	}
	return t
}

// refLive is the brute-force answer: every reachable state's depth, and
// whether a lasso exists, with the least depth of its state where p holds
// and q does not, or -1. A set D of states where q does not hold, strongly
// connected by its inner edges (a lone state is, since a run may stay),
// is a fair cycle when each weakly fair signal is sent inside D or
// disabled at a state of D, and each strongly fair one sent inside D or
// disabled at every state of D; every subset is tried.
func refLive(t liveTable) (depth map[int]int, at int) {
	depth = map[int]int{}
	var layer []int
	for _, s := range t.starts {
		if _, ok := depth[s]; !ok {
			depth[s] = 0
			layer = append(layer, s)
		}
	}
	for d := 1; len(layer) > 0; d++ {
		var next []int
		for _, s := range layer {
			for _, n := range t.next[s] {
				if _, ok := depth[n]; n >= 0 && !ok {
					depth[n] = d
					next = append(next, n)
				}
			}
		}
		layer = next
	}
	moves := func(s, e int) bool { n := t.next[s][e]; return n >= 0 && n != s }
	n := len(t.next)
	cyclic := map[int]bool{}
	for set := 1; set < 1<<n; set++ {
		in := func(s int) bool { return set&(1<<s) != 0 }
		var members []int
		ok := true
		for s := 0; s < n; s++ {
			if in(s) {
				_, reached := depth[s]
				ok = ok && reached && !t.q[s]
				members = append(members, s)
			}
		}
		if !ok {
			continue
		}
		// strongly connected by inner edges
		for _, a := range members {
			seen := map[int]bool{a: true}
			work := []int{a}
			for len(work) > 0 {
				v := work[0]
				work = work[1:]
				for e := range t.next[v] {
					if w := t.next[v][e]; moves(v, e) && in(w) && !seen[w] {
						seen[w] = true
						work = append(work, w)
					}
				}
			}
			ok = ok && len(seen) == len(members)
		}
		for e, f := range t.fair {
			sent, some, all := false, false, true
			for _, s := range members {
				if moves(s, e) {
					some = true
					sent = sent || in(t.next[s][e])
				} else {
					all = false
				}
			}
			switch f {
			case Weak:
				ok = ok && (sent || !all)
			case Strong:
				ok = ok && (sent || !some)
			}
		}
		if ok {
			for _, s := range members {
				cyclic[s] = true
			}
		}
	}
	at = -1
	for s, d := range depth {
		if !t.p[s] || t.q[s] || (at >= 0 && d >= at) {
			continue
		}
		seen := map[int]bool{s: true}
		work := []int{s}
		found := false
		for len(work) > 0 && !found {
			v := work[0]
			work = work[1:]
			found = cyclic[v]
			for e := range t.next[v] {
				if w := t.next[v][e]; moves(v, e) && !t.q[w] && !seen[w] {
					seen[w] = true
					work = append(work, w)
				}
			}
		}
		if found {
			at = d
		}
	}
	return depth, at
}

// checkLasso replays l on t: the stem from its start, p and not q after At
// signals, q nowhere after, and a cycle back to its first state that a
// fair run may follow forever. It returns what is wrong, or "".
func checkLasso(t liveTable, l Lasso) string {
	if l.Start < 0 || l.Start >= len(t.starts) || l.At > len(l.Stem) {
		return "the lasso's start or At is out of range"
	}
	s := t.starts[l.Start]
	step := func(e int) bool {
		n := t.next[s][e]
		if n < 0 || n == s {
			return false
		}
		s = n
		return true
	}
	for i, e := range l.Stem {
		if i == l.At && !(t.p[s] && !t.q[s]) {
			return fmt.Sprintf("state %d after %d signals is no state where p holds and q does not", s, i)
		}
		if i >= l.At && t.q[s] {
			return fmt.Sprintf("q holds at state %d of the stem", s)
		}
		if !step(e) {
			return fmt.Sprintf("signal %d of the stem does not move state %d", e, s)
		}
	}
	if l.At == len(l.Stem) && !(t.p[s] && !t.q[s]) {
		return fmt.Sprintf("the stem ends at %d, where p does not hold or q does", s)
	}
	c := s
	visited := map[int]bool{s: true}
	sent := map[int]bool{}
	for _, e := range l.Cycle {
		if t.q[s] || !step(e) {
			return fmt.Sprintf("the cycle's signal %d does not move state %d, or q holds there", e, s)
		}
		visited[s] = true
		sent[e] = true
	}
	if s != c || t.q[s] {
		return fmt.Sprintf("the cycle ends at %d, not %d", s, c)
	}
	for e, f := range t.fair {
		some, all := false, true
		for v := range visited {
			n := t.next[v][e]
			if n >= 0 && n != v {
				some = true
			} else {
				all = false
			}
		}
		if f == Weak && all && !sent[e] || f == Strong && some && !sent[e] {
			return fmt.Sprintf("the cycle is unfair to signal %d (%d)", e, f)
		}
	}
	return ""
}

// TestLeadstoAgreesWithReference is the property of the liveness decision
// (X-LIVE): on generated graphs (up to 8 states, 3 signals with every
// fairness, Done, Ignore and Reject edges, random p, q and budgets)
// Leadsto finds a lasso exactly when the brute-force reference finds a
// fair cycle reachable from a state where p holds and q does not; its
// lasso replays as a run to such a state at the least depth the reference
// finds, followed by a fair cycle where q never holds; it is Complete
// exactly when the budget covers the reachable states.
// ERGO_EXPLORE_SEED replays one seed; a failure prints the graph and both
// answers.
func TestLeadstoAgreesWithReference(t *testing.T) {
	first, count := int64(1), int64(3000)
	if s := os.Getenv("ERGO_EXPLORE_SEED"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatalf("ERGO_EXPLORE_SEED: %v", err)
		}
		first, count = n, 1
	}
	var found, held, weak, strong, bounded bool
	for seed := first; seed < first+count; seed++ {
		tb := genLive(rand.New(rand.NewSource(seed)))
		depth, at := refLive(tb)
		got := Leadsto(tb.graph(), func(s state) bool { return tb.p[s.id] }, func(s state) bool { return tb.q[s.id] }, tb.fair, tb.budget)
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d: %s\ngraph: next %v, starts %v, p %v, q %v, fair %v, budget %d\nLeadsto: %+v\nreference: lasso at depth %d, %d states\nreplay: ERGO_EXPLORE_SEED=%d go test -count=1 -run '^TestLeadstoAgreesWithReference$' ./runtime/explore",
				seed, fmt.Sprintf(format, args...), tb.next, tb.starts, tb.p, tb.q, tb.fair, tb.budget, got, at, len(depth), seed)
		}
		complete := len(depth) <= tb.budget
		if got.Complete != complete {
			fail("Complete %v, want %v", got.Complete, complete)
		}
		if !complete {
			bounded = true
			if got.Found {
				fail("a search the budget stopped found a lasso")
			}
			continue
		}
		if got.States != len(depth) {
			fail("%d states, want %d", got.States, len(depth))
		}
		if got.Found != (at >= 0) {
			fail("found %v, the reference %v", got.Found, at >= 0)
		}
		if !got.Found {
			held = true
			continue
		}
		found = true
		if got.Lasso.At != at {
			fail("the lasso's state where p holds is %d signals deep, the reference's least is %d", got.Lasso.At, at)
		}
		if why := checkLasso(tb, got.Lasso); why != "" {
			fail("%s", why)
		}
		for _, f := range tb.fair {
			weak = weak || f == Weak && len(got.Lasso.Cycle) > 0
			strong = strong || f == Strong && len(got.Lasso.Cycle) > 0
		}
	}
	if count > 1 && !(found && held && weak && strong && bounded) {
		t.Fatalf("the generator missed a case: lasso %v, held %v, weak cycle %v, strong cycle %v, bounded %v", found, held, weak, strong, bounded)
	}
}
