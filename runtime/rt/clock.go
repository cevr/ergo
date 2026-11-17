package rt

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// Instant is a time on a clock: nanoseconds since the Unix epoch, as
// time.Time.UnixNano gives it. Span is a duration in nanoseconds, as
// time.Duration. Neither has a method: the clock types, which the type
// graph of every Task reaches, name no type of package time, so no program
// keeps time.Time's String and Format, or time.Duration's String, for them
// (binsize BS3). The std time bodies convert at their boundary.
type (
	Instant int64
	Span    int64
)

// Clock is the time-reading capability.
type Clock interface {
	Now() Instant
}

// Timer is one armed deadline. C delivers once when it fires; Stop disarms it
// and reports whether it was still armed.
type Timer interface {
	C() <-chan Instant
	Stop() bool
}

// Scheduler is the capability that arms deadlines. Sleep and After use it, so
// a virtual scheduler drives both without real waiting.
type Scheduler interface {
	NewTimer(d Span) Timer
}

// Live is the wall clock and the host's timers.
type Live struct{}

// Now returns the wall-clock time.
func (Live) Now() Instant { return Instant(time.Now().UnixNano()) }

// NewTimer arms a host timer. time.AfterFunc's goroutine sends on its
// channel, so liveTimer holds no *time.Timer, whose C is a channel of
// time.Time (binsize BS3).
func (Live) NewTimer(d Span) Timer { return newLiveTimer(d) }

func newLiveTimer(d Span) liveTimer {
	c := make(chan Instant, 1)
	t := time.AfterFunc(time.Duration(d), func() { c <- Instant(time.Now().UnixNano()) })
	return liveTimer{c: c, stop: t.Stop}
}

type liveTimer struct {
	c    chan Instant
	stop func() bool
}

func (l liveTimer) C() <-chan Instant { return l.c }
func (l liveTimer) Stop() bool        { return l.stop() }

// Bubble is the clock of a testing/synctest bubble as a test's virtual
// clock reads it (runtime/bubble; testing.VirtualClock in a test build):
// start, plus the bubble's time since the clock was made. Inside a bubble,
// Go's time is the bubble's: it moves only when every goroutine of the
// bubble is durably blocked, to the next timer, so it is no host state.
// Its sleeps reuse the timers of ended sleeps, as Live's do, but from a
// pool of the Bubble's own, not the process's: a bubble's timer used
// outside the bubble panics, and a Bubble lives in the bubble that made it.
type Bubble struct {
	start, origin time.Time
	timers        sync.Pool
}

// NewBubble is a Bubble that reads start now. Call it inside the bubble.
func NewBubble(start time.Time) *Bubble { return &Bubble{start: start, origin: time.Now()} }

// Now is start plus the bubble's time since NewBubble.
func (b *Bubble) Now() Instant { return Instant(b.start.Add(time.Since(b.origin)).UnixNano()) }

// NewTimer arms one of the bubble's timers.
func (b *Bubble) NewTimer(d Span) Timer { return newLiveTimer(d) }

// Virtual is a deterministic clock and scheduler. Time moves only by Advance,
// which fires each due timer in deadline order, ties in arming order. Tests
// call AwaitTimers to know a task has armed its deadline before advancing.
type Virtual struct {
	mu     sync.Mutex
	armed  *sync.Cond
	now    Instant
	seq    uint64
	timers []*virtualTimer // sorted by (when, seq)
	// A clock with a domain (idle.go: an auto clock or a manual one)
	// counts its live members and the parked ones; an auto clock also
	// moves when every live member is parked, and steps counts those
	// moves. change is closed when a member parks or leaves, so a Settle
	// looks again.
	domain, auto bool
	live, parked int
	steps        int
	change       chan struct{}
	// advancing is set while an AdvanceSettled runs: one at a time.
	advancing bool
}

// AdvanceRunning is AdvanceSettled's result when another AdvanceSettled of
// the clock runs (batch-13 round 2, B1). The first waits until every other
// member is parked, and a caller of AdvanceSettled is not, so a second
// member's call can only come while the first runs; waiting for it would
// wait forever, and both moving the time would have no order.
var AdvanceRunning = errors.New("another task's Advance of this clock is running")

type virtualTimer struct {
	v    *Virtual
	when Instant
	seq  uint64
	c    chan Instant
	task *Task // the sleeper of an auto clock's Sleep, nil otherwise
}

// NewVirtual returns a virtual clock that reads start.
func NewVirtual(start time.Time) *Virtual {
	v := &Virtual{now: Instant(start.UnixNano())}
	v.armed = sync.NewCond(&v.mu)
	return v
}

// Now returns the virtual time.
func (v *Virtual) Now() Instant {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.now
}

// NewTimer arms a timer d after the virtual now. A deadline at or before now
// fires at once.
func (v *Virtual) NewTimer(d Span) Timer {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.seq++
	t := &virtualTimer{v: v, when: v.now + Instant(d), seq: v.seq, c: make(chan Instant, 1)}
	if d <= 0 {
		t.c <- v.now
		return t
	}
	i := sort.Search(len(v.timers), func(i int) bool { return t.before(v.timers[i]) })
	v.timers = append(v.timers, nil)
	copy(v.timers[i+1:], v.timers[i:])
	v.timers[i] = t
	v.armed.Broadcast()
	return t
}

func (t *virtualTimer) before(u *virtualTimer) bool {
	return t.when < u.when || t.when == u.when && t.seq < u.seq
}

func (t *virtualTimer) C() <-chan Instant { return t.c }

func (t *virtualTimer) Stop() bool {
	v := t.v
	v.mu.Lock()
	defer v.mu.Unlock()
	for i, u := range v.timers {
		if u == t {
			v.timers = append(v.timers[:i], v.timers[i+1:]...)
			v.armed.Broadcast()
			return true
		}
	}
	return false
}

// Advance moves the virtual time forward by d, firing every timer due by the
// new time in deadline order. While a timer fires, Now reads its deadline.
func (v *Virtual) Advance(d Span) {
	v.mu.Lock()
	defer v.mu.Unlock()
	target := v.now + Instant(d)
	for len(v.timers) > 0 && v.timers[0].when <= target {
		t := v.timers[0]
		v.timers = v.timers[1:]
		v.now = t.when
		v.fire(t)
	}
	v.now = target
	v.armed.Broadcast()
}

// AdvanceSettled is Advance for a clock with a domain (time.Manual,
// fua-b), called by t: it waits until the domain settles (Settle), then
// moves the time to the earliest deadline due by now+d, fires every timer
// of that instant, in arming order, and settles again, until no timer is
// due; then the time reads now+d. So when it returns, each timer due by
// then has fired at its own instant, and every task it woke, and every
// task those woke, has run to a wait the clock sees. On a clock with no
// domain it is Advance. It is an interruption point of t: a stop of t
// returns Interrupted, with the timers of the instants not reached armed.
// One runs at a time: a call while another runs returns AdvanceRunning at
// once and moves nothing.
func (v *Virtual) AdvanceSettled(t *Task, d Span) error {
	if !v.domain {
		v.Advance(d)
		return nil
	}
	Point(t, Op{OpWrite, v})
	v.mu.Lock()
	if v.advancing {
		v.mu.Unlock()
		return AdvanceRunning
	}
	v.advancing = true
	target := v.now + Instant(d)
	v.mu.Unlock()
	defer func() {
		v.mu.Lock()
		v.advancing = false
		v.mu.Unlock()
	}()
	for {
		if err := v.Settle(t); err != nil {
			return err
		}
		v.mu.Lock()
		if len(v.timers) == 0 || v.timers[0].when > target {
			if target > v.now {
				v.now = target
			}
			v.armed.Broadcast()
			v.mu.Unlock()
			return nil
		}
		when := v.timers[0].when
		v.now = when
		for len(v.timers) > 0 && v.timers[0].when == when {
			tm := v.timers[0]
			v.timers = v.timers[1:]
			v.fire(tm)
		}
		v.armed.Broadcast()
		v.mu.Unlock()
	}
}

// Settle waits until every live member of v's domain but t is parked:
// each waits on a wait the clock sees (idle.go). A member that runs, or
// waits on anything else, keeps it waiting. With no domain it returns at
// once. A stop of t ends it with Interrupted.
func (v *Virtual) Settle(t *Task) error {
	if !v.domain {
		return nil
	}
	v.mu.Lock()
	for {
		self := 0
		if m := t.member.Load(); m != nil && m.v == v && !m.parked {
			self = 1
		}
		if v.parked >= v.live-self {
			v.mu.Unlock()
			return nil
		}
		if v.change == nil {
			v.change = make(chan struct{})
		}
		ch := v.change
		v.mu.Unlock()
		stop := t.Done()
		if Exploring {
			// The settle is a wait the clock does not see: under the
			// explored scheduler the caller gives the baton away until a
			// member parks or leaves, or it is stopped.
			Await(t, func() bool {
				select {
				case <-ch:
					return true
				case <-stop:
					return true
				default:
					return false
				}
			})
		}
		select {
		case <-ch:
		case <-stop:
			return Interrupted
		}
		v.mu.Lock()
	}
}

// Pending returns the number of armed timers.
func (v *Virtual) Pending() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.timers)
}

// AwaitTimers blocks until exactly n timers are armed.
func (v *Virtual) AwaitTimers(n int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for len(v.timers) != n {
		v.armed.Wait()
	}
}

// Sleep waits d on s, or until t is stopped. It is an interruption point
// (I1): it returns Interrupted when t is stopped before or while it waits.
// Inside a masked region it waits the full duration.
func Sleep(t *Task, s Scheduler, d time.Duration) error {
	Point(t, Op{OpSleep, s})
	if t.Stopped() {
		return Interrupted
	}
	if v, ok := s.(*Virtual); ok && v.domain {
		return v.sleep(t, Span(d))
	}
	if _, ok := s.(Live); ok {
		return sleepLive(t, d)
	}
	if b, ok := s.(*Bubble); ok {
		return b.sleep(t, d)
	}
	timer := s.NewTimer(Span(d))
	select {
	case <-timer.C():
		return nil
	case <-t.Done():
		timer.Stop()
		return Interrupted
	}
}

// sleep is Sleep on a Bubble: one Go timer of the bubble, received
// directly beside the task's stop, with no AfterFunc goroutine and no
// channel of its own (newLiveTimer). It reuses a timer of an ended sleep
// of b (sleepLive's rule: since Go 1.23 a timer that Stop or a receive
// ended keeps no stale tick, so Reset arms it as a new one).
func (b *Bubble) sleep(t *Task, d time.Duration) error {
	timer, _ := b.timers.Get().(*time.Timer)
	if timer == nil {
		timer = time.NewTimer(d)
	} else {
		timer.Reset(d)
	}
	select {
	case <-timer.C:
		b.timers.Put(timer)
		return nil
	case <-t.Done():
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		b.timers.Put(timer)
		return Interrupted
	}
}

// liveTimers holds the host timers of ended live sleeps, for the next.
var liveTimers sync.Pool

// sleepLive is Sleep on the host's timers. It reuses a host timer of an
// ended sleep: since Go 1.23 a timer that Stop or a receive ended keeps no
// stale tick, so Reset arms it as a new one (a stopped phase timer or
// deadline would otherwise cost a timer and its channel each time).
func sleepLive(t *Task, d time.Duration) error {
	timer, _ := liveTimers.Get().(*time.Timer)
	if timer == nil {
		timer = time.NewTimer(d)
	} else {
		timer.Reset(d)
	}
	defer liveTimers.Put(timer)
	select {
	case <-timer.C:
		return nil
	case <-t.Done():
		if !timer.Stop() {
			// Fired as the stop came: with asynctimerchan=1 (the timers
			// of Go before 1.23) the tick may still wait in the channel;
			// take it, so the next Reset starts clean.
			select {
			case <-timer.C:
			default:
			}
		}
		return Interrupted
	}
}
