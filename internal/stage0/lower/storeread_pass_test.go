package lower

import (
	"fmt"
	"strings"
	"testing"
)

// borrowCycleSource is a cycle of n functions that pass the borrow s on
// to the next two (mod n), each with a let of an element that own-read
// judges by what the calls write through s.
func borrowCycleSource(n int) string {
	var b strings.Builder
	b.WriteString("type Bag { Items []int, N int }\n\ntype Store { bags []Bag }\n\nfunc show(b Bag) string { \"\\(b.N)\" }\n")
	for i := range n {
		fmt.Fprintf(&b, `
func f%d(s mut Store, i int, d int) string {
	let b = s.bags[i]
	if d > 0 {
		s.bags[i].N = s.bags[i].N + %d
		f%d(s, i, d - 1)
		f%d(s, i, d - 2)
	}
	show(b)
}
`, i, i+1, (i+1)%n, (i+2)%n)
	}
	b.WriteString("\nfunc main() needs Console {\n\tlet mut s = Store{bags: []Bag{Bag{Items: []int{1}, N: 0}}}\n\tConsole.Println(f0(&s, 0, 3))\n}\n")
	return b.String()
}

// TestBorrowSummariesGrowLinearly is the growth guard of the borrow and
// field summaries (borrowWrites.fix, BUILD-MEMORY): over a cycle of n
// functions each summary's body runs at most a number of times linear in
// n, so the pass's work grows as n squared, not exponentially (a summary
// of the cycle computed again at every round of every enclosing one: 32
// GB allocated building a compiler-sized program). It counts summaryRounds; it
// does not time.
//
// Mutant (testdata/mutants.json): borrow-summary-no-tentative-reuse.
func TestBorrowSummariesGrowLinearly(t *testing.T) {
	for _, n := range []int{2, 4, 8, 16} {
		before := summaryRounds.Load()
		p := lowerSource(fmt.Sprintf("cycle%d", n), borrowCycleSource(n), true)
		if p.err != nil || len(p.diags) > 0 || p.refused != nil || p.panicked != nil {
			t.Fatalf("n=%d: the cycle does not lower: %v %v %v %v", n, p.err, p.diags, p.refused, p.panicked)
		}
		rounds := summaryRounds.Load() - before
		// Two kinds of summary (borrow, field) of n functions, each run
		// at most 4n times.
		if bound := int64(2 * n * 4 * n); rounds > bound {
			t.Errorf("n=%d: %d summary rounds, more than %d (2 kinds x %d functions x 4n)", n, rounds, bound, n)
		}
		t.Logf("n=%d: %d summary rounds", n, rounds)
	}
}
