package stdlib_test

import (
	"testing"

	"github.com/cevr/ergo/internal/lawledger"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// TestAllocsLaws runs the law of allocs.Allocs (std testing/allocs, MX-P3
// F6) against the Go body Counter.PerRun lowers to, v1.AllocsPerRun, with
// the callback shape a lowered func() {} takes, func(): a call that does nothing counts
// 0. It is the ledger's runner for the law. A runs that starts lazily (it
// allocates on its first call only) counts 0 too, since the warm-up call
// pays it (mutant f6-allocs-no-warmup), and a call that allocates one object
// counts 1 per run, not the total (f6-allocs-total-not-mean).
func TestAllocsLaws(t *testing.T) {
	laws := map[string]lawledger.Law{
		"testing/allocs Allocs.EmptyCallIsZero": {Statement: `EmptyCallIsZero() { PerRun(10, func() {}) == 0 }`, Check: func(t *testing.T) {
			if n := v1.AllocsPerRun(10, func() {}); n != 0 {
				t.Errorf("EmptyCallIsZero: PerRun(10, func() {}) is %d", n)
			}
		}},
	}
	lawledger.Run(t, laws)
	var lazy []int
	if n := v1.AllocsPerRun(1, func() {
		if lazy == nil {
			lazy = make([]int, 64)
		}
	}); n != 0 {
		t.Errorf("a call that allocates on its first run only counts %d after the warm-up, want 0", n)
	}
	var keep []*[64]int
	if n := v1.AllocsPerRun(10, func() { keep = append(keep[:0], new([64]int)) }); n != 1 {
		t.Errorf("a call that allocates one object counts %d per run, want 1", n)
	}
}
