package rt_test

import (
	"testing"

	"github.com/cevr/ergo/runtime/rt"
	"github.com/cevr/ergo/runtime/rt/rttrace"
)

// The traced benchmarks run the bodies of BenchmarkPoll, BenchmarkSpawnWait
// and BenchmarkAcquireRelease (bench_test.go) on a tree traced by the real
// bounded recorder. The recorder is reset every resetEvery iterations, while
// no task runs, so it keeps recording instead of measuring the drop path; the
// reset's cost is amortized into ns/op.
const resetEvery = 512

var sinkTraced bool

func BenchmarkPollTraced(b *testing.B) {
	t := rt.TracedRoot("bench", rttrace.New(rttrace.DefaultCapacity))
	stopped := false
	for b.Loop() {
		stopped = stopped || t.Stopped()
	}
	sinkTraced = stopped
}

func emptyTracedBody(*rt.Task) (struct{}, error) { return struct{}{}, nil }

func BenchmarkSpawnWaitTraced(b *testing.B) {
	rec := rttrace.New(rttrace.DefaultCapacity)
	root := rt.TracedRoot("bench", rec)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		s := rt.NewScope(root)
		h := rt.Go(&s, "empty", emptyTracedBody)
		if _, err := h.Wait(); err != nil {
			b.Fatal(err)
		}
		s.End(nil)
		if i++; i%resetEvery == 0 {
			rec.Reset()
		}
	}
	if rec.Dropped() != 0 {
		b.Fatalf("recorder dropped %d events; the benchmark measured the drop path", rec.Dropped())
	}
}

// BenchmarkTraceCallOff is what emitted code pays around each capability call
// when no tracer is installed: Task.TraceCall and Task.TraceCallExit, each
// inlined to one load and compare.
func BenchmarkTraceCallOff(b *testing.B) {
	t := rt.Root("bench")
	for b.Loop() {
		c := t.TraceCall("app.Gateway.Authorize", "app.sketch:9:14")
		t.TraceCallExit(c, "app.Gateway.Authorize", "app.sketch:9:14", nil)
	}
}

// BenchmarkTraceCallOn is one capability call, its call and call-exit
// events, recorded by the bounded recorder: two events per op.
func BenchmarkTraceCallOn(b *testing.B) {
	rec := rttrace.New(rttrace.DefaultCapacity)
	t := rt.TracedRoot("bench", rec)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		c := t.TraceCall("app.Gateway.Authorize", "app.sketch:9:14")
		t.TraceCallExit(c, "app.Gateway.Authorize", "app.sketch:9:14", nil)
		if i += 2; i%resetEvery == 0 {
			rec.Reset()
		}
	}
	if rec.Dropped() != 0 {
		b.Fatalf("recorder dropped %d events; the benchmark measured the drop path", rec.Dropped())
	}
}

type tracedNoop struct{ closed int }

func closeTracedNoop(r *tracedNoop) { r.closed++ }

func BenchmarkAcquireReleaseTraced(b *testing.B) {
	rec := rttrace.New(rttrace.DefaultCapacity)
	root := rt.TracedRoot("bench", rec)
	r := &tracedNoop{}
	open := func() (*tracedNoop, error) { return r, nil }
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		func() {
			s := rt.NewScope(root)
			defer s.End(nil)
			_, _ = rt.Acquire(&s, open, closeTracedNoop)
		}()
		if i++; i%resetEvery == 0 {
			rec.Reset()
		}
	}
	if r.closed == 0 || rec.Dropped() != 0 {
		b.Fatalf("releases %d, dropped %d", r.closed, rec.Dropped())
	}
}
