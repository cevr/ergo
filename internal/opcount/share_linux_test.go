//go:build linux

package opcount_test

import (
	"math"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/cevr/ergo/internal/opcount"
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

// sharesAt runs mode under CountShares at period. Period is read in this
// process (the sampler opens here), so the variable is set here and rides
// to the child in the environment shares copies.
func sharesAt(t *testing.T, mode string, period uint64) (opcount.Run, opcount.Shares) {
	t.Helper()
	t.Setenv(opcount.PeriodVariable, strconv.FormatUint(period, 10))
	return shares(t, mode)
}

// unthrottledShares runs mode and, when this host's kernel throttled the
// sampling (IsHostThrottled), retries at the wider period
// NextUnthrottledPeriod admits, up to three steps, logging each retry and
// its period. The throttle is the host's condition under load, not the
// program's, so the same run at a wider period measures it; the last
// step's refusal is returned, so the caller fails with it by name rather
// than passing without a measured sum.
func unthrottledShares(t *testing.T, mode string) (opcount.Run, opcount.Shares) {
	t.Helper()
	t.Setenv(opcount.PeriodVariable, "") // the host's rate, not a prior retry's period
	period := opcount.Period()
	var r opcount.Run
	var s opcount.Shares
	for step := 0; step <= 3; step++ {
		r, s = sharesAt(t, mode, period)
		if !opcount.IsHostThrottled(s) {
			return r, s
		}
		next, ok := opcount.NextUnthrottledPeriod(period, r.Instructions)
		if !ok {
			break
		}
		t.Logf("%s: host condition (%s) at period %d; retrying at period %d", mode, s.Why, period, next)
		period = next
	}
	return r, s
}

// The parts of a run sum to its count: the sampling events count the
// instructions the counting event counts, over the whole process tree (a
// child the program waits for, the threads the runtime starts), and each
// part is its share of the samples of that count. Real processes, because
// the claim is about the kernel's sampling of a real process tree, which
// no in-process check shows; it builds no Go (the children are this test
// binary), each child is bounded by proclimit, and the test waits for its
// exit. A host that cannot count or sample skips it and says why; a host
// whose kernel throttled the sampling retries at a wider period
// (unthrottledShares), since that refusal is the host's, not the run's.
//
// Mutants: share-no-inherit (the sampling events count none of the
// program: PartsShort), share-runtime-as-program (the allocating child's
// allocation and collector parts are 0).
func TestPartsSumToTheCount(t *testing.T) {
	if err := opcount.Available(); err != nil {
		t.Skipf("no counter: %v", err)
	}
	for _, mode := range []string{"spawn:100000000", "alloc:10000000"} {
		r, s := unthrottledShares(t, mode)
		if s.Refused == opcount.NoSampler {
			t.Skipf("no sampler: %s", s.Why)
		}
		if s.Refused != "" {
			t.Fatalf("%s: parts refused %s: %s (%d samples of period %d; %d counted, %d sampled-counted)", mode, s.Refused, s.Why, s.Total(), opcount.Period(), r.Instructions, s.Counted)
		}
		sum := 0.0
		for _, p := range opcount.Parts {
			sum += s.Instructions(p)
		}
		if d := math.Abs(sum - float64(r.Instructions)); d > opcount.PartsTolerance*float64(r.Instructions)+1 {
			t.Errorf("%s: the parts sum to %.0f of the run's %d instructions", mode, sum, r.Instructions)
		}
		t.Logf("%s: %d instructions, %d sampled-counted, %d samples: %v", mode, r.Instructions, s.Counted, s.Total(), s.Samples)
	}
	_, s := unthrottledShares(t, "alloc:10000000")
	if s.Refused == opcount.NoSampler {
		t.Skipf("no sampler: %s", s.Why)
	}
	if s.Refused != "" {
		t.Fatalf("alloc:10000000: parts refused %s: %s", s.Refused, s.Why)
	}
	if s.Samples[opcount.Alloc] == 0 || s.Samples[opcount.GC] == 0 {
		t.Errorf("a child that allocates 10M objects: %d allocation and %d collector samples of %d", s.Samples[opcount.Alloc], s.Samples[opcount.GC], s.Total())
	}
}

// A wider period still measures the same run: the host's throttle is a
// condition of its sampling rate, not of the program, so at four times the
// period the allocating child's parts still hold its allocation and
// collector work and sum to its count. A host that is still throttled
// steps wider (up to three steps), as unthrottledShares does. Real
// processes, because the claim is about the kernel's sampling; it builds
// no Go.
//
// Mutant: opcount-throttled-host-not-recognized (a throttled host is not
// recognised, so no run is retried at the wider period).
func TestSharesAtWiderPeriod(t *testing.T) {
	if err := opcount.Available(); err != nil {
		t.Skipf("no counter: %v", err)
	}
	period := (opcount.Period() * 4) | 1
	var r opcount.Run
	var s opcount.Shares
	for step := 0; ; step++ {
		r, s = sharesAt(t, "alloc:10000000", period)
		if !opcount.IsHostThrottled(s) || step == 3 {
			break
		}
		next, ok := opcount.NextUnthrottledPeriod(period, r.Instructions)
		if !ok {
			break
		}
		t.Logf("alloc:10000000: host condition (%s) at period %d; retrying at period %d", s.Why, period, next)
		period = next
	}
	if s.Refused == opcount.NoSampler {
		t.Skipf("no sampler: %s", s.Why)
	}
	if s.Refused != "" {
		t.Fatalf("alloc:10000000 at period %d: parts refused %s: %s", period, s.Refused, s.Why)
	}
	if s.Samples[opcount.Alloc] == 0 || s.Samples[opcount.GC] == 0 {
		t.Errorf("a child that allocates 10M objects at period %d: %d allocation and %d collector samples of %d", period, s.Samples[opcount.Alloc], s.Samples[opcount.GC], s.Total())
	}
	sum := 0.0
	for _, p := range opcount.Parts {
		sum += s.Instructions(p)
	}
	if d := math.Abs(sum - float64(r.Instructions)); d > opcount.PartsTolerance*float64(r.Instructions)+1 {
		t.Errorf("at period %d the parts sum to %.0f of the run's %d instructions", period, sum, r.Instructions)
	}
}
