package rt

import (
	"math/rand/v2"
	"testing"
	"time"
)

// TestDeadlineAgreesWithModel holds reusable deadlines against a single-slot
// reference clock. Sleep's tests cannot observe replacement or stale delivery.
// Replay: go test ./runtime/rt -run TestDeadlineAgreesWithModel -v.
func TestDeadlineAgreesWithModel(t *testing.T) {
	for seed := uint64(1); seed <= 100; seed++ {
		v := NewVirtual(time.Unix(0, 0))
		d := v.NewDeadline()
		r := rand.New(rand.NewPCG(seed, 31))
		var now, due time.Duration
		armed, pending := false, false
		for step := 0; step < 200; step++ {
			op := r.IntN(5)
			n := time.Duration(r.IntN(15) - 2)
			switch op {
			case 0, 1:
				if op == 0 {
					d.Arm(n)
				} else {
					d.Rearm(n)
				}
				due, armed, pending = now+n, n > 0, n <= 0
			case 2:
				d.Cancel()
				armed, pending = false, false
			case 3:
				n = max(n, 0)
				v.Advance(n)
				now += n
				if armed && due <= now {
					armed, pending = false, true
				}
			case 4:
				got := false
				select {
				case <-d.C():
					got = true
				default:
				}
				if got != pending {
					t.Fatalf("seed %d step %d now %v due %v: delivery %v, model %v (replay seed in TestDeadlineAgreesWithModel)", seed, step, now, due, got, pending)
				}
				pending = false
			}
			if got := v.Pending(); got != btoi(armed) {
				t.Fatalf("seed %d step %d: armed %d, model %v", seed, step, got, armed)
			}
		}
		d.Close()
		if v.Pending() != 0 {
			t.Fatalf("seed %d: close left an armed deadline", seed)
		}
	}
}

// TestLiveDeadlineReuse catches a host Reset that keeps an old delivery or
// cannot restart after a fire. Only immediate arms are awaited; the test
// waits for events, never host durations or goroutine scheduling windows.
func TestLiveDeadlineReuse(t *testing.T) {
	d := NewLiveDeadline()
	defer d.Close()
	for seed := uint64(1); seed <= 100; seed++ {
		r := rand.New(rand.NewPCG(seed, 43))
		for step := 0; step < 20; step++ {
			future := time.Duration(1+r.IntN(1000)) * time.Hour
			d.Arm(0)
			d.Rearm(future)
			select {
			case <-d.C():
				t.Fatalf("seed %d step %d: stale fire after later rearm", seed, step)
			default:
			}
			d.Rearm(0)
			if err := WaitDeadline(Root("immediate"), d); err != nil {
				t.Fatal(err)
			}
			d.Arm(0)
			d.Cancel()
			select {
			case <-d.C():
				t.Fatalf("seed %d step %d: cancelled fire", seed, step)
			default:
			}
		}
	}
}

// TestDeadlineWaitAdvancesAutoClock catches a Wait that is invisible to
// the clock domain: the generated sequence would then hang rather than
// reach the model's next instant. The slot model alone never waits a task.
func TestDeadlineWaitAdvancesAutoClock(t *testing.T) {
	for seed := uint64(1); seed <= 100; seed++ {
		root := Root("deadline auto")
		v := NewAuto(root, time.Unix(0, 0))
		d := v.NewDeadline()
		r := rand.New(rand.NewPCG(seed, 59))
		var now time.Duration
		for step := 0; step < 20; step++ {
			n := time.Duration(1 + r.IntN(1000))
			d.Arm(2 * n)
			d.Rearm(n)
			if err := WaitDeadline(root, d); err != nil {
				t.Fatal(err)
			}
			now += n
			if got := v.Now().Sub(time.Unix(0, 0)); got != now {
				t.Fatalf("seed %d step %d: virtual now %v, model %v", seed, step, got, now)
			}
		}
		d.Close()
	}
}

// TestDeadlineRearmWakesItsWaiter covers the fire/control interleaving:
// Cancel may discard an unread fire after that fire made its waiter
// runnable. The waiter must either have completed that fire already, or
// park again and observe the replacement; it must never strand the domain.
func TestDeadlineRearmWakesItsWaiter(t *testing.T) {
	for seed := uint64(1); seed <= 100; seed++ {
		root := Root("deadline control")
		v := NewManual(root, time.Unix(0, 0))
		d := v.NewDeadline()
		r := rand.New(rand.NewPCG(seed, 61))
		n := time.Duration(1 + r.IntN(1000))
		d.Arm(n)
		scope := NewScope(root)
		h := Go(&scope, "wait for current arm", func(ct *Task) (struct{}, error) {
			return struct{}{}, WaitDeadline(ct, d)
		})
		if err := v.Settle(root); err != nil {
			t.Fatal(err)
		}
		v.Advance(n)
		d.Cancel()
		d.Rearm(n)
		if err := v.AdvanceSettled(root, n); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if _, err := h.Wait(); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		d.Close()
		if v.Pending() != 0 {
			t.Fatalf("seed %d: release left a pending arm", seed)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
