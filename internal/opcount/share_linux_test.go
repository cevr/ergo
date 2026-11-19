//go:build linux

package opcount_test

import (
	"math"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"ergo.local/prototype/internal/opcount"
)

// shares runs this test binary as the child program mode under
// CountShares.
func shares(t *testing.T, mode string) (opcount.Run, opcount.Shares) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "OPCOUNT_TEST_CHILD="+mode)
	r, s, err := opcount.CountShares(cmd, 1<<30, os.Args[0])
	if err != nil {
		t.Fatalf("%s: %v", mode, err)
	}
	return r, s
}

// The parts of a run sum to its count. Each part is its share of the
// samples times the sampling events' own count (Shares.Instructions), so
// the parts sum to that count by construction; what the kernel must give
// is that count equal to the counting event's, the sampling events being
// inherited by the whole process tree (a child the program waits for, the
// threads the runtime starts). The test compares those two exact counts,
// never samples: its sampling period is longer than the run, so the
// kernel takes no sample to throttle or lose under load (the earlier test
// counted samples and went red on a loaded host, 2026-11-19). Real
// processes, because the claim is about the kernel's counting of a real
// process tree, which no in-process check shows; it builds no Go (the
// children are this test binary), each child is bounded by proclimit, and
// the test waits for its exit. A host that cannot count or sample skips it
// and says why.
//
// Mutant: share-no-inherit (the sampling events count none of the
// program).
func TestPartsSumToTheCount(t *testing.T) {
	if err := opcount.Available(); err != nil {
		t.Skipf("no counter: %v", err)
	}
	t.Setenv(opcount.PeriodVariable, strconv.FormatUint(1<<62, 10))
	for _, mode := range []string{"spawn:100000000", "alloc:10000000"} {
		r, s := shares(t, mode)
		if s.Refused == opcount.NoSampler {
			t.Skipf("no sampler: %s", s.Why)
		}
		if id, why := r.Refusal(); id != "" {
			t.Fatalf("%s: the run is refused %s: %s", mode, id, why)
		}
		if d := math.Abs(float64(s.Counted) - float64(r.Instructions)); d > opcount.PartsTolerance*float64(r.Instructions) {
			t.Errorf("%s: the sampling events counted %d of the run's %d instructions", mode, s.Counted, r.Instructions)
		}
		t.Logf("%s: %d instructions, %d sampled-counted", mode, r.Instructions, s.Counted)
	}
}
