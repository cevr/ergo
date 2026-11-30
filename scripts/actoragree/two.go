package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The second families (NB-5A r5), played by player2.ergo.txt on the Go
// route and by `actor_test_bin --play2 SEED INTS` natively. One driver
// plays each script in order, so the logs must be equal line for line:
//
//   - 0, the surface: a bounded or unbounded actor sent, asked (a failed
//     Ask included), read (State), made to fire its entry's timer, to make
//     a timer stale, to run a work of k sends, fed a source, then drained
//     or stopped;
//   - 1, supervision (rule 16): sends, Asks, State reads and defects under
//     tasks.Restart{Limit}, past the limit included;
//   - 2, a DynamicSupervisor: children of each restart kind under a
//     strategy and an Intensity, crashed by a defect, a failure or a Done,
//     or stopped, until the give-up or the end, then Shutdown;
//   - 3 (r6), children of an entry (rule 13): a parent whose entry's work
//     starts children (actor.Child), their outputs, Done, failure and
//     defect, the parent's re-entry and end (kids below).
//
// A crash of the supervisor family's driver knows its answer (dyn below,
// the model of std actor's supervisor): a restart, the child gone, or the
// give-up; it waits for that, and a wait that never ends prints a line
// the other route does not. A give-up comes from a defect or a failure,
// and op 4 defects two children at once: before NB-5A r6 the Go route's
// supervisor, stopping a child that had defected by itself (StopPeer),
// raised that defect as its own, and its Shutdown raised it.
func gen2(r *rand.Rand) []int {
	caps := []int{1, 2, 64}
	switch r.IntN(4) {
	case 0:
		xs := []int{0, caps[r.IntN(3)]}
		n := 1 + r.IntN(8)
		var ops []int
		for range n {
			op := r.IntN(7)
			v := 0
			switch op {
			case 0:
				v = 1 + r.IntN(99)
			case 1:
				if r.IntN(5) != 0 {
					v = 1 + r.IntN(99)
				}
			case 5:
				v = 1 + r.IntN(4)
			case 6:
				v = 1 + r.IntN(10)
			}
			ops = append(ops, op, v)
		}
		if r.IntN(2) == 0 {
			ops = append(ops, 7, r.IntN(6))
		} else {
			// A State read first: a Send just before a Stop is stepped
			// or dropped as the runner's race goes, on both routes.
			ops = append(ops, 2, 0, 8, 0)
		}
		xs = append(xs, len(ops)/2)
		return append(xs, ops...)
	case 1:
		xs := []int{1, r.IntN(4), caps[r.IntN(3)]}
		n := 1 + r.IntN(10)
		// A State read last, as in family 0: the player's Stop after a
		// Send is a race on both routes.
		xs = append(xs, n+1)
		for range n {
			op := r.IntN(4)
			v := 0
			if op < 2 {
				v = 1 + r.IntN(50)
			}
			xs = append(xs, op, v)
		}
		return append(xs, 2, 0)
	case 2:
		return dyn(r)
	default:
		return kids(r)
	}
}

// kids draws a script of family 3, children of an entry (rule 13): the
// parent's capacity, the children's, their number, then ops as pairs: 0
// an Ask of child v/8 with v%8+1 (a Tell, so an output to the parent); 1
// an Ask of child v's Done; 2 child v fails; 3 the parent re-enters (its
// children stop, last first, and new ones start); 4 child v defects, which
// ends the parent, so the script ends; 5 the parent's State. A defect is
// drawn only for a child that runs, else the parent would not end.
func kids(r *rand.Rand) []int {
	caps := []int{1, 2, 64}
	nk := 1 + r.IntN(3)
	xs := []int{3, caps[r.IntN(3)], caps[r.IntN(3)], nk}
	alive := make([]bool, nk)
	for i := range alive {
		alive[i] = true
	}
	var ops []int
	n := 1 + r.IntN(10)
	for range n {
		op, k := r.IntN(6), r.IntN(nk)
		switch op {
		case 0:
			ops = append(ops, 0, k*8+r.IntN(8))
		case 1, 2:
			ops = append(ops, op, k)
			alive[k] = false
		case 3:
			ops = append(ops, 3, 0)
			for i := range alive {
				alive[i] = true
			}
		case 4:
			if alive[k] {
				ops = append(ops, 4, k)
				xs = append(xs, len(ops)/2)
				return append(xs, ops...)
			}
			ops = append(ops, 5, 0)
		default:
			ops = append(ops, 5, 0)
		}
	}
	xs = append(xs, len(ops)/2)
	return append(xs, ops...)
}

// dyn draws a supervisor script and the answer of each op: 1 a restart of
// the child, 2 the child gone, 3 the give-up.
func dyn(r *rand.Rand) []int {
	strategy, max, nk := r.IntN(3), 1+r.IntN(3), 1+r.IntN(4)
	modes := make([]int, nk)
	for i := range modes {
		modes[i] = r.IntN(3)
	}
	present := make([]int, nk)
	for i := range present {
		present[i] = i
	}
	restarts := 0
	var ops, wants []int
	for len(present) > 0 && len(wants) < 8 {
		at := r.IntN(len(present))
		k := present[at]
		op := r.IntN(4)
		if j, ok := pairOf(r, strategy, modes, present, k); ok {
			// Two defects at once (op 4, k*8+j): under AllForOne the
			// supervisor stops the second child, mostly after it defected
			// by itself. Only within the budget: at a give-up, whether
			// the second child defected or was stopped first is a race,
			// and it shows in its exit.
			need := 2
			if strategy == 1 {
				need = 1
			}
			if restarts+need <= max {
				restarts += need
				ops, wants = append(ops, 4, k*8+j), append(wants, 4)
				var keep []int
				for _, p := range present {
					if p == k || p == j || strategy == 0 || modes[p] != 2 {
						keep = append(keep, p)
					}
				}
				present = keep
				continue
			}
		}
		if op == 3 {
			present = append(present[:at:at], present[at+1:]...)
			ops, wants = append(ops, op, k), append(wants, 2)
			continue
		}
		again := modes[k] == 0 || (modes[k] == 1 && op != 2)
		if !again {
			present = append(present[:at:at], present[at+1:]...)
			ops, wants = append(ops, op, k), append(wants, 2)
			continue
		}
		if restarts == max {
			ops, wants = append(ops, r.IntN(2), k), append(wants, 3)
			break
		}
		restarts++
		ops, wants = append(ops, op, k), append(wants, 1)
		var keep []int
		for i, j := range present {
			hit := strategy == 1 || (strategy == 2 && i > at)
			if j != k && hit && modes[j] == 2 {
				continue
			}
			keep = append(keep, j)
		}
		present = keep
	}
	xs := []int{2, strategy, max, nk}
	xs = append(xs, modes...)
	xs = append(xs, len(wants))
	xs = append(xs, ops...)
	return append(xs, wants...)
}

// pairOf draws, one time in four, a second child j to defect together
// with k: both restarted on a defect (not Temporary), under OneForOne or
// AllForOne. RestForOne is left out: which exit it takes first decides
// how often the later child restarts, so the lines would not be one.
func pairOf(r *rand.Rand, strategy int, modes, present []int, k int) (int, bool) {
	if strategy == 2 || modes[k] == 2 || r.IntN(4) != 0 {
		return 0, false
	}
	var js []int
	for _, j := range present {
		if j != k && modes[j] != 2 {
			js = append(js, j)
		}
	}
	if len(js) == 0 {
		return 0, false
	}
	return js[r.IntN(len(js))], true
}

func words(xs []int) []string {
	var out []string
	for _, x := range xs {
		out = append(out, strconv.Itoa(x))
	}
	return out
}

func agree2(dir, ergo string, ss [][]int) int {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	prog, err := build(dir, ergo, "actoragree2", player2, "player2")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if _, err := run("make", "-s", "-C", "compiler/nativert", "actor_test_bin"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	native := filepath.Join("compiler", "nativert", "actor_test_bin")
	defer os.Remove(native)
	bad, lines := 0, 0
	fams := [4]int{}
	for i, s := range ss {
		fams[s[0]]++
		goOut, err := run(prog, words(s)...)
		if err != nil {
			fmt.Fprintf(os.Stderr, "script2 %d (%v): %v\n", i, s, err)
			return 1
		}
		lines += strings.Count(string(goOut), "\n")
		for _, sd := range []string{"1", "2", "3"} {
			natOut, err := run(native, append([]string{"--play2", sd}, words(s)...)...)
			if err != nil {
				fmt.Fprintf(os.Stderr, "script2 %d (%v): %v\n", i, s, err)
				return 1
			}
			if string(natOut) != string(goOut) {
				fmt.Printf("script2 %d (%s) seed %s: native\n%sGo route\n%s", i, strings.Join(words(s), " "), sd, natOut, goOut)
				bad++
				break
			}
		}
	}
	fmt.Printf("actoragree: %d second-family scripts (%d surface, %d supervised, %d supervisor, %d children), %d lines on the Go route, %d disagreements\n", len(ss), fams[0], fams[1], fams[2], fams[3], lines, bad)
	if bad != 0 {
		return 1
	}
	return 0
}
