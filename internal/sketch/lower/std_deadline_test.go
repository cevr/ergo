package lower

import "testing"

// TestDeadlineProviderABI checks the public Scheduler and resource route,
// including the live, manual and auto providers, without building a binary.
// Its unique mutant drops the native Deadline.Wait binding: the model of
// rt timers cannot see an emitted call with the wrong hidden task.
func TestDeadlineProviderABI(t *testing.T) {
	o := lowerSource("deadline", `import time
import testing
import task

func use() needs Scheduler {
	let d = Scheduler.NewDeadline()
	d.Arm(1h)
	let waiter = task.Go() { d.Wait() }
	d.Rearm(0s)
	waiter.Wait()
	d.Cancel()
}

func main() needs Ambient {
	with context { Scheduler: NewLiveScheduler() } { use() }
	let m = time.NewManual(0)
	with context { Scheduler: m } { use() }
	let c = testing.NewVirtualClock(0)
	with context { Scheduler: c } { use() }
}
`, false)
	if o.err != nil || len(o.diags) != 0 || len(o.refused) != 0 || o.panicked != nil {
		t.Fatalf("deadline: err=%v diagnostics=%v refusals=%v panic=%v", o.err, o.diags, o.refused, o.panicked)
	}
	typecheckGo(t, []*lowered{o})
}
