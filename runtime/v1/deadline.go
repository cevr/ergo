package v1

import (
	"time"

	"ergo.local/prototype/runtime/rt"
)

// Deadline is the native body of the prelude's owned Deadline interface.
// It owns one provider timer; no task or goroutine is created by an arm.
type Deadline struct{ timer rt.Deadline }

// LiveDeadline is LiveScheduler.NewDeadline. The returned value is owned
// by the source scope, whose ordinary resource lowering calls Close.
//
//ergo:host
func LiveDeadline() *Deadline { return &Deadline{timer: rt.NewLiveDeadline()} }

// NewDeadline is Timeline's Scheduler factory, shared by Manual and VirtualClock.
func (l *Timeline) NewDeadline() *Deadline { return &Deadline{timer: l.v.NewDeadline()} }

func (d *Deadline) Arm(after time.Duration)   { d.timer.Arm(after) }
func (d *Deadline) Rearm(after time.Duration) { d.timer.Rearm(after) }
func (d *Deadline) Cancel()                   { d.timer.Cancel() }
func (d *Deadline) Close()                    { d.timer.Close() }
func (d *Deadline) Wait(t *rt.Task) {
	if err := rt.WaitDeadline(t, d.timer); err != nil {
		raise(err)
	}
}
