package opcount_test

import (
	"testing"

	"github.com/cevr/ergo/internal/opcount"
)

// Ergo's runtime is the package path an emitted program links it under,
// github.com/cevr/ergo/runtime/..., not the module folder that holds its
// copy. The smallest repro of the bug the backfill found: the first
// classifier matched ergo.local/program/ergo/runtime/v1, so every receipt
// read InstrErgo 0 and put Ergo's runtime in InstrProgram.
//
// Mutant: share-ergo-runtime-path.
func TestErgoRuntimeIsItsPart(t *testing.T) {
	for _, name := range []string{"github.com/cevr/ergo/runtime/v1.LineageAppend[go.shape.struct { Text string; Mine bool }]", "github.com/cevr/ergo/runtime/v1.(*Lineage).take", "github.com/cevr/ergo/runtime/rt.(*Cause).Add"} {
		if got := opcount.Classify(name); got != opcount.Ergo {
			t.Errorf("%s: part %s, want %s", name, got.Counter(), opcount.Ergo.Counter())
		}
	}
}

// Parts whose sampling events counted less than the run are refused: the
// shares are then of part of the run (a throttled event stops counting
// while stopped). The smallest repro of the rule, since the kernel's
// throttle cannot be caused on demand in a test.
//
// Mutant: parts-short-admitted.
func TestShortPartsAreRefused(t *testing.T) {
	run := opcount.Run{Instructions: 1_000_000}
	for counted, want := range map[uint64]opcount.Refusal{1_000_000: "", 990_000: opcount.PartsShort, 1_010_000: opcount.PartsShort} {
		s := opcount.Shares{Counted: counted}
		s.Samples[opcount.Program] = 10
		s.Check(run)
		if s.Refused != want {
			t.Errorf("sampling events counted %d of %d: refusal %q (%s), want %q", counted, run.Instructions, s.Refused, s.Why, want)
		}
	}
}

// The host's throttle is its own condition, not the program's: its refusal
// names it (PartsShort with the kernel-throttle cause), and a test that
// measures parts retries at the wider period NextUnthrottledPeriod admits.
// The smallest repro of the rule, since the kernel's throttle cannot be
// caused on demand in a test: no other refusal is mistaken for it, and the
// period steps only while it leaves enough samples to report parts.
//
// Mutant: opcount-throttled-host-not-recognized.
func TestThrottledHostPeriodStep(t *testing.T) {
	throttled := opcount.Shares{Refused: opcount.PartsShort, Why: "the kernel throttled the sampling 3 times (kernel.perf_event_max_sample_rate is 16000; the kernel lowers it after a slow perf interrupt)"}
	if !opcount.IsHostThrottled(throttled) {
		t.Errorf("a throttled sampling (%s) is the host's condition", throttled.Why)
	}
	for _, s := range []opcount.Shares{
		{Refused: opcount.PartsShort, Why: "the rings lost 3 samples"},
		{Refused: opcount.PartsShort, Why: "the sampling events counted 990 of the run's 1000 instructions: the parts are not of the whole run"},
		{Refused: opcount.NoSampler, Why: "the kernel throttled the sampling 3 times"},
		{},
	} {
		if opcount.IsHostThrottled(s) {
			t.Errorf("refusal %q (%s) is not the host's throttle", s.Refused, s.Why)
		}
	}
	cur, instructions := uint64(1000), uint64(2_000_000)
	for i, want := range []uint64{4001, 16005} {
		next, ok := opcount.NextUnthrottledPeriod(cur, instructions)
		if !ok || next != want {
			t.Fatalf("step %d from period %d in %d instructions: %d, %v, want %d, true", i, cur, instructions, next, ok, want)
		}
		cur = next
	}
	if next, ok := opcount.NextUnthrottledPeriod(cur, instructions); ok {
		t.Errorf("period %d in %d instructions leaves fewer than 32 samples, but stepped to %d", cur, instructions, next)
	}
	if next, ok := opcount.NextUnthrottledPeriod(0, instructions); ok {
		t.Errorf("period 0 stepped to %d", next)
	}
}
