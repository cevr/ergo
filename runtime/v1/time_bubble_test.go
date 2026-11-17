package v1

import (
	"os"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"ergo.local/prototype/runtime/rt"
)

// The two clocks of testing.VirtualClock (RT-SYNCTEST): the reference, an
// rt auto clock whose domain is the tasks it can see, and the bubble's,
// which runtime/bubble gives a test build: Go's testing/synctest time,
// which moves when every goroutine of the bubble is durably blocked.

// bubbled runs f inside a synctest bubble with the bubble's
// VirtualClock, as runtime/bubble's Main does for a test build.
func bubbled(t *testing.T, f func()) {
	synctest.Test(t, func(*testing.T) {
		inBubble.Store(true)
		defer inBubble.Store(false)
		f()
	})
}

// TestVirtualClockBubbleAgrees (RT-SYNCTEST): the bubble's VirtualClock
// runs TestVirtualClockModel's generated programs (sleeps, sends and
// receives over queues, timeout.After races, yields and stops, on 1 to 5
// tasks) to the reference model's stamps, as the rt auto clock does in
// that test: every step ends at the model's time, so the bubble's clock
// moved neither while a task could run nor past an earlier deadline. The
// count of the clock's own moves is the rt clock's alone (a bubble's is
// Go's), so it is left out here; TestVirtualClockModel keeps it for rt.
// 300 seeds, the model test's; ERGO_BUBBLE_SEED=N replays one. Mutants
// bubble-read-start and bubble-wait-none.
func TestVirtualClockBubbleAgrees(t *testing.T) {
	first, last := uint64(0), uint64(300)
	if s := os.Getenv("ERGO_BUBBLE_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, last = n, n+1
	}
	for seed := first; seed < last; seed++ {
		prog, want := virtualProgram(seed)
		for k, w := range want {
			w.steps = -1
			want[k] = w
		}
		var got map[vkey]vstamp
		bubbled(t, func() { got = virtualRun(prog) })
		if diff := virtualDiff(want, got); diff != "" {
			t.Fatalf("seed %d (replay: ERGO_BUBBLE_SEED=%d go test -run 'TestVirtualClockBubbleAgrees$' ./runtime/v1): %s\nprogram %v", seed, seed, diff, prog)
		}
	}
}

// goWait reads line, waits for a goroutine of its own that sleeps d on
// Go's timers (Go code, as an import go call or a std body runs it), and
// reads line again: the clock's move across the wait.
func goWait(line *Timeline, d time.Duration) time.Duration {
	before := line.Read().Mono
	done := make(chan struct{})
	go func() {
		time.Sleep(d)
		close(done)
	}()
	<-done
	return time.Duration(line.Read().Mono - before)
}

// TestVirtualClockSeesGoWaits (RT-SYNCTEST): a wait on a Go goroutine that
// sleeps d moves the bubble's VirtualClock by exactly d, the goroutine's
// sleep being one more sleeper of the test's time; the rt auto clock does
// not see the wait, so it reads +0 across it (the case the bubble adds).
// Mutant bubble-not-chosen.
func TestVirtualClockSeesGoWaits(t *testing.T) {
	const d = 3 * time.Millisecond
	ref := goWait(NewVirtualTimeline(rt.Root("rt"), 0, 0), d)
	var bub time.Duration
	bubbled(t, func() { bub = goWait(NewVirtualTimeline(rt.Root("bubble"), 0, 0), d) })
	if ref != 0 || bub != d {
		t.Fatalf("a Go goroutine's sleep of %v moved the rt clock %v (want 0s) and the bubble's %v (want %v)", d, ref, bub, d)
	}
}
