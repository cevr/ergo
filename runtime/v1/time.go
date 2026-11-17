package v1

import (
	"sync/atomic"
	"time"

	"ergo.local/prototype/runtime/rt"
)

// The host and manual-clock bodies of std time (docs/spec/stdlib.md, time;
// std-align S2b). The Ergo package keeps time.Time as a record of its own
// with unexported fields, so only package time builds one; these bodies
// give its parts as Reading, the one record they share with it. The pure
// bodies (Format, Parse, Sub) are in timetext.go.

// Reading is time.Reading: one read of a clock, as Unix seconds,
// nanoseconds in 0..999,999,999 and a monotonic reading in nanoseconds.
// The lowering binds the std record of this name to this Go type
// (docs/spec/stdlib.md, Types 4).
type Reading struct {
	Sec  int64
	Nsec int64
	Mono int64
}

// hostStart is the host clock's reading at the program's start. A host
// Reading's Mono is the monotonic time since it, so two readings compare by
// the monotonic clock, as Go's time.Time does.
var hostStart = time.Now()

// TimeHostNow is one read of the host clock (time.Host's Now): one
// time.Now, whose wall part gives Sec and Nsec and whose monotonic part
// gives Mono.
//
//ergo:host
//ergo:wait none
func TimeHostNow() Reading {
	n := time.Now()
	return Reading{Sec: n.Unix(), Nsec: int64(n.Nanosecond()), Mono: int64(n.Sub(hostStart))}
}

// TimeHostMono is the Mono of a read of the host clock, read from the
// monotonic clock alone: Go's time.Since of a time with a monotonic
// reading reads no wall clock (std-speed-1; time.Host's Since).
//
//ergo:host
//ergo:wait none
func TimeHostMono() int64 { return int64(time.Since(hostStart)) }

// Timeline is the state of a time.Manual clock: a virtual time that moves
// only by Advance, and the sleepers waiting on it. Sleepers wake in
// deadline order, ties in the order they slept (rt.Virtual). It is a
// pointer, so every copy of a Manual shares one timeline.
//
// A testing.VirtualClock made inside a synctest bubble (VirtualInBubble)
// has an rt.Bubble instead of an rt.Virtual: its time is the bubble's and
// its sleeps are the bubble's timers, so it moves when every goroutine of
// the bubble is durably blocked (runtime/bubble).
type Timeline struct {
	v     *rt.Virtual
	b     *rt.Bubble
	start time.Time
}

// inBubble is set once the test build's root runs inside a synctest
// bubble (runtime/bubble): every later NewVirtualTimeline is the bubble's.
var inBubble atomic.Bool

// VirtualInBubble marks the process as running inside a synctest bubble,
// so testing.VirtualClock reads and waits on the bubble's time. Only
// runtime/bubble calls it, from inside the bubble, before the root task.
//
//ergo:wait none
func VirtualInBubble() { inBubble.Store(true) }

// NewTimeline is time.Manual's timeline: a manual clock (rt.NewManual)
// that reads time.Unix(sec, nsec). t, the calling task, is the first
// member of its domain, so Advance waits for the tasks below it (fua-b).
//
//ergo:wait member
func NewTimeline(t *rt.Task, sec int64, nsec int64) *Timeline {
	start := time.Unix(sec, nsec).UTC()
	return &Timeline{v: rt.NewManual(t, start), start: start}
}

// NewVirtualTimeline is testing.VirtualClock's timeline: an auto clock
// (rt.NewAuto) that reads time.Unix(sec, nsec). t, the calling task, is the
// first member of its domain, so the time moves on its own when every task
// of the domain waits; Advance still moves it by hand.
//
//ergo:wait member
func NewVirtualTimeline(t *rt.Task, sec int64, nsec int64) *Timeline {
	start := time.Unix(sec, nsec).UTC()
	if inBubble.Load() {
		return &Timeline{b: rt.NewBubble(start), start: start}
	}
	return &Timeline{v: rt.NewAuto(t, start), start: start}
}

// Read is the timeline's time; Mono is the virtual time since the start.
//
//ergo:wait none
func (l *Timeline) Read() Reading {
	var now rt.Instant
	if l.b != nil {
		now = l.b.Now()
	} else {
		now = l.v.Now()
	}
	n := time.Unix(0, int64(now))
	return Reading{Sec: n.Unix(), Nsec: int64(n.Nanosecond()), Mono: int64(n.Sub(l.start))}
}

// Wait suspends the caller's task t until Advance moves the time to d past
// the time Wait began. A d of zero or less returns at once. It is an
// interruption point: a stop of t ends the wait with rt.Interrupted, and
// the stopped sleeper's timer is removed, so it never wakes.
//
//ergo:wait caller
func (l *Timeline) Wait(t *rt.Task, d time.Duration) {
	var s rt.Scheduler = l.v
	if l.b != nil {
		s = l.b
	}
	if err := rt.Sleep(t, s, d); err != nil {
		raise(err)
	}
}

// Advance is Advance(d) on the caller's task t: it moves the time forward
// by d, one deadline at a time, waking each sleeper whose deadline it
// reaches, in deadline order, and it returns once every task of the
// clock's domain but t waits again on a wait the clock sees
// (rt.AdvanceSettled): each timer due by then has fired and every task it
// woke has run to its next wait, an actor's step included (fua-b). A
// negative d is a defect: time never falls. One Advance of a clock runs at
// a time: a call while another task's Advance runs is a defect
// (rt.AdvanceRunning; batch-13 round 2, B1). A stop of t raises
// rt.Interrupted.
//
//ergo:wait settle
func (l *Timeline) Advance(t *rt.Task, d time.Duration) {
	if d < 0 {
		panic("time.Manual: Advance by a negative duration")
	}
	if err := l.v.AdvanceSettled(t, rt.Span(d)); err != nil {
		if err == rt.AdvanceRunning {
			panic("time.Manual: Advance while " + err.Error() + "; one task advances a clock")
		}
		raise(err)
	}
}

// Sleepers is the number of sleepers waiting.
//
//ergo:wait none
func (l *Timeline) Sleepers() int { return l.v.Pending() }
