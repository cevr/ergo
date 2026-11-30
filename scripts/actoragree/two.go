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
//     or stopped, until the give-up or the end, then Shutdown.
//
// A crash of the supervisor family's driver knows its answer (dyn below,
// the model of std actor's supervisor): a restart, the child gone, or the
// give-up; it waits for that, and a wait that never ends prints a line
// the other route does not. The give-up comes from a failure: on the Go
// route, a supervisor that gives up on a child's defect ends with that
// defect, which its Shutdown raises (Follow-up in the unit's state.md).
func gen2(r *rand.Rand) []int {
	caps := []int{1, 2, 64}
	switch r.IntN(3) {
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
			ops = append(ops, 8, 0)
		}
		xs = append(xs, len(ops)/2)
		return append(xs, ops...)
	case 1:
		xs := []int{1, r.IntN(4), caps[r.IntN(3)]}
		n := 1 + r.IntN(10)
		xs = append(xs, n)
		for range n {
			op := r.IntN(4)
			v := 0
			if op < 2 {
				v = 1 + r.IntN(50)
			}
			xs = append(xs, op, v)
		}
		return xs
	default:
		return dyn(r)
	}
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
			ops, wants = append(ops, 1, k), append(wants, 3)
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
	fams := [3]int{}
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
	fmt.Printf("actoragree: %d second-family scripts (%d surface, %d supervised, %d supervisor), %d lines on the Go route, %d disagreements\n", len(ss), fams[0], fams[1], fams[2], lines, bad)
	if bad != 0 {
		return 1
	}
	return 0
}
