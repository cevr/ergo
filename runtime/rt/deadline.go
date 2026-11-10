package rt

import (
	"sort"
	"sync"
	"time"
)

// NewLiveDeadline is the host-provider bridge of LiveScheduler.NewDeadline.
func NewLiveDeadline() Deadline { return (Live{}).NewDeadline() }

// NewDeadline allocates one host timer, reused by every arm. Go's
// synchronous timer channels guarantee no stale delivery after Reset/Stop.
func (Live) NewDeadline() Deadline {
	t := time.NewTimer(time.Hour)
	t.Stop()
	return &liveDeadline{t: t}
}

type liveDeadline struct {
	mu     sync.Mutex
	t      *time.Timer
	closed bool
}

func (d *liveDeadline) C() <-chan time.Time     { return d.t.C }
func (d *liveDeadline) Arm(after time.Duration) { d.Rearm(after) }
func (d *liveDeadline) Rearm(after time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		panic("deadline: arm after Close")
	}
	d.t.Reset(after)
}
func (d *liveDeadline) Stop() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.t.Stop()
}
func (d *liveDeadline) Cancel() { d.Stop() }
func (d *liveDeadline) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.t.Stop()
	d.closed = true
}

// NewDeadline allocates one virtual timer slot, not a sleeping task.
func (v *Virtual) NewDeadline() Deadline {
	return &virtualDeadline{virtualTimer: &virtualTimer{v: v, c: make(chan time.Time, 1)}, changed: make(chan struct{})}
}

type virtualDeadline struct {
	*virtualTimer
	closed  bool          // guarded by v.mu
	changed chan struct{} // control changes wake a waiter to recheck and park
}

func (d *virtualDeadline) Arm(after time.Duration) { d.Rearm(after) }
func (d *virtualDeadline) Rearm(after time.Duration) {
	v := d.v
	v.mu.Lock()
	defer v.mu.Unlock()
	if d.closed {
		panic("deadline: arm after Close")
	}
	d.cancelLocked()
	d.notifyLocked()
	v.seq++
	d.when, d.seq = v.now.Add(after), v.seq
	if after <= 0 {
		d.when = v.now
		v.fire(d.virtualTimer)
	} else {
		i := sort.Search(len(v.timers), func(i int) bool { return d.before(v.timers[i]) })
		v.timers = append(v.timers, nil)
		copy(v.timers[i+1:], v.timers[i:])
		v.timers[i] = d.virtualTimer
	}
	v.armed.Broadcast()
}

func (d *virtualDeadline) cancelLocked() bool {
	v := d.v
	armed := false
	for i, tm := range v.timers {
		if tm == d.virtualTimer {
			v.timers = append(v.timers[:i], v.timers[i+1:]...)
			armed = true
			break
		}
	}
	select {
	case <-d.c:
	default:
	}
	v.armed.Broadcast()
	return armed
}

func (d *virtualDeadline) Stop() bool {
	d.v.mu.Lock()
	defer d.v.mu.Unlock()
	armed := d.cancelLocked()
	d.notifyLocked()
	return armed
}
func (d *virtualDeadline) Cancel() { d.Stop() }
func (d *virtualDeadline) Close() {
	d.v.mu.Lock()
	defer d.v.mu.Unlock()
	d.cancelLocked()
	d.closed = true
	d.notifyLocked()
}

// A control change can discard a fire after it made its waiter runnable,
// but before that waiter received it. Wake the select as well, so the
// waiter rechecks and parks on the replacement instead of holding the
// virtual domain runnable forever with a discarded event.
func (d *virtualDeadline) notifyLocked() {
	if d.task != nil {
		if m := d.task.member.Load(); m != nil && m.v == d.v && m.parked && m.on[0] == any(d.virtualTimer) {
			m.release()
		}
	}
	close(d.changed)
	d.changed = make(chan struct{})
}

// WaitDeadline waits for the current arm, not the arm at entry: Rearm
// moves a pending wait too. Cancel leaves it waiting for a future arm.
// Closing a deadline requires its waiter to have ended (owned-resource
// structured lend). A stop ends the wait without consuming the resource.
func WaitDeadline(t *Task, d Deadline) error {
	if t.Stopped() {
		return Interrupted
	}
	stop := t.Done()
	if vd, ok := d.(*virtualDeadline); ok {
		v := vd.v
		defer func() {
			v.mu.Lock()
			vd.task = nil
			v.mu.Unlock()
		}()
		for {
			v.mu.Lock()
			if vd.closed {
				v.mu.Unlock()
				panic("deadline: Wait after Close")
			}
			vd.task = t
			changed := vd.changed
			m := t.member.Load()
			if m != nil && m.v == v {
				if len(vd.c) == 0 && !(stop != nil && t.stopped.Load()) {
					m.parked, m.stop, m.on = true, stop != nil, [2]any{vd.virtualTimer, nil}
					v.parked++
				}
				v.idle()
			} else {
				m = nil
			}
			v.mu.Unlock()
			select {
			case <-vd.c:
				m.unpark()
				return nil
			case <-stop:
				m.unpark()
				return Interrupted
			case <-changed:
				m.unpark()
			}
		}
	}
	select {
	case <-d.C():
		return nil
	case <-stop:
		return Interrupted
	}
}
