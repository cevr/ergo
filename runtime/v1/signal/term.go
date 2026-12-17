//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd

package signal

import (
	"errors"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// TermPeek is the body of term.Host's ReadKey's wait on t, the caller's
// task: it waits until io's one shared reader of standard input holds more
// than have bytes, the input ends, or the window's size changes, and
// returns what the buffer holds without taking it, so a byte the key did
// not use stays for the next read, a line read's included. term's Cut and
// Decode name the key and TermDrop takes its bytes: the splitting is
// Ergo's, in one place. A stop of t ends the wait and raises
// rt.Interrupted. A read failure other than the end of the input fails
// ReadFailed, once. It lives in this leaf because the size watch is
// os/signal's, whose init a program pays only when it reads keys.
//
//ergo:host
//ergo:wait caller
func TermPeek(t *rt.Task, have int) (v1.TermPeeked, error) {
	t.Check()
	if err := takeTermPollError(); err != nil {
		return v1.TermPeeked{}, v1.ReadFailed{Reason: v1.FSReason(err)}
	}
	b, end, resized, err, ok := v1.StdinPeek(t, have, termResizes())
	switch {
	case !ok:
		panic(rt.Interrupted)
	case err != nil:
		return v1.TermPeeked{}, v1.ReadFailed{Reason: v1.FSReason(err)}
	}
	return v1.TermPeeked{Bytes: string(b), End: end, Resized: resized}, nil
}

// TermHostPeek is TermPeek as a primitive: the buffer, whether the input
// ended after it, whether the window's size changed, or the errno of a
// read failure, which std term's body names ReadFailed (os.ErrnoText, Go's
// text of it). compiler/nativert's ergo_term_peek is its C twin.
//
//ergo:host
//ergo:wait caller
func TermHostPeek(t *rt.Task, have int) (string, bool, bool, int) {
	t.Check()
	if err := takeTermPollError(); err != nil {
		var e syscall.Errno
		if !errors.As(err, &e) {
			panic("signal: a read of standard input failed with no errno: " + err.Error())
		}
		return "", false, false, int(e)
	}
	b, end, resized, err, ok := v1.StdinPeek(t, have, termResizes())
	switch {
	case !ok:
		panic(rt.Interrupted)
	case err != nil:
		var e syscall.Errno
		if !errors.As(err, &e) {
			panic("signal: a read of standard input failed with no errno: " + err.Error())
		}
		return "", false, false, int(e)
	}
	return string(b), end, resized, 0
}

// termPollError is a read failure TermHostPoll consumed while checking
// standard input, for the TermPeek call that names it ReadFailed.
var termPollErrorState struct {
	sync.Mutex
	err error
}

func takeTermPollError() error {
	termPollErrorState.Lock()
	defer termPollErrorState.Unlock()
	err := termPollErrorState.err
	termPollErrorState.err = nil
	return err
}

func setTermPollError(err error) {
	termPollErrorState.Lock()
	termPollErrorState.err = err
	termPollErrorState.Unlock()
}

type termPollResult struct {
	timeout bool
	ready   bool
	err     error
	stopped bool
}

// termPollWaiter is one TermHostPoll wait's event: a done result or the
// timeout fires it once and wakes the parked task.
type termPollWaiter struct {
	mu     sync.Mutex
	got    bool
	result termPollResult
	signal chan struct{}
}

func newTermPollWaiter() *termPollWaiter {
	return &termPollWaiter{signal: make(chan struct{})}
}

func (w *termPollWaiter) fire(t *rt.Task, r termPollResult) {
	rt.Wake(t, w, func() {
		w.mu.Lock()
		if !w.got {
			w.got, w.result = true, r
			close(w.signal)
		}
		w.mu.Unlock()
	})
}

func (w *termPollWaiter) signaled() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.got
}

func (w *termPollWaiter) take() termPollResult {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.result
}

// TermHostPoll is std term's PollKey's wait: until standard input holds
// more than have bytes or ends (ready), a size change (resized), an
// async wake (woke), timeoutNs nanoseconds pass, or t stops (stopped).
//
//ergo:host
//ergo:wait caller
func TermHostPoll(t *rt.Task, have int, timeoutNs int64) (bool, bool, bool, bool) {
	if t != nil && t.Stopped() {
		return false, false, false, true
	}
	// The buffer already ready wins over wake, timer and size, as the C
	// primitive checks it before polling. A closed signal channel makes
	// StdinPeek return at once when it is not ready.
	probe := make(chan os.Signal)
	close(probe)
	b, end, _, err, ok := v1.StdinPeek(t, have, probe)
	if !ok {
		return false, false, false, true
	}
	if err != nil {
		setTermPollError(err)
		return true, false, false, false
	}
	if len(b) > have || end {
		return true, false, false, false
	}
	// Wait for input, a size change, a wake, the timeout or a stop.
	cancel := make(chan os.Signal)
	waiter := newTermPollWaiter()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		b, end, _, err, ok := v1.StdinPeek(t, have, cancel)
		waiter.fire(t, termPollResult{ready: ok && (err != nil || len(b) > have || end), err: err, stopped: !ok})
	}()
	abandon := func() {
		close(cancel)
		<-finished
	}
	drain := func() (bool, bool, bool, bool) {
		if t != nil && t.Stopped() {
			return false, false, false, true
		}
		return false, false, false, false
	}
	if timeoutNs == 0 {
		select {
		case <-waiter.signal:
			r := waiter.take()
			if r.stopped || (t != nil && t.Stopped()) {
				return false, false, false, true
			}
			if r.err != nil {
				setTermPollError(r.err)
			}
			return true, false, false, false
		case <-termResizes():
			abandon()
			if t != nil && t.Stopped() {
				return false, false, false, true
			}
			return false, true, false, false
		case <-termHostWakes:
			abandon()
			if t != nil && t.Stopped() {
				return false, false, false, true
			}
			return false, false, true, false
		default:
			abandon()
			return drain()
		}
	}
	var timerStop func()
	if timeoutNs > 0 {
		d := time.Duration(timeoutNs)
		if t != nil {
			if v := rt.DomainOf(t); v != nil {
				vt := v.AfterFunc(rt.Span(d), func() {
					waiter.fire(t, termPollResult{timeout: true})
				})
				timerStop = func() { vt.Stop() }
			}
		}
		if timerStop == nil {
			ht := time.AfterFunc(d, func() {
				waiter.fire(t, termPollResult{timeout: true})
			})
			timerStop = func() { ht.Stop() }
		}
	}
	stopTimer := func() {
		if timerStop != nil {
			timerStop()
		}
	}
	var stop <-chan struct{}
	if t != nil {
		stop = t.Done()
	}
	var parked rt.Parked
	if t != nil {
		parked = rt.Park(t, waiter, stop, waiter.signaled)
	}
	select {
	case <-waiter.signal:
		stopTimer()
		parked.Unpark()
		r := waiter.take()
		if r.timeout {
			abandon()
			if t != nil && t.Stopped() {
				return false, false, false, true
			}
			return false, false, false, false
		}
		if r.stopped || (t != nil && t.Stopped()) {
			return false, false, false, true
		}
		if r.err != nil {
			setTermPollError(r.err)
		}
		return true, false, false, false
	case <-termResizes():
		stopTimer()
		parked.Unpark()
		abandon()
		if t != nil && t.Stopped() {
			return false, false, false, true
		}
		return false, true, false, false
	case <-termHostWakes:
		stopTimer()
		parked.Unpark()
		abandon()
		if t != nil && t.Stopped() {
			return false, false, false, true
		}
		return false, false, true, false
	case <-stop:
		stopTimer()
		parked.Unpark()
		abandon()
		return false, false, false, true
	}
}

// TermHostWake is std term's Wake: marks the next or waiting poll woken.
//
//ergo:host
//ergo:wait none
func TermHostWake() {
	select {
	case termHostWakes <- struct{}{}:
	default:
	}
}

type termPollSignal int

func (termPollSignal) String() string { return "ergo term poll" }
func (termPollSignal) Signal()        {}

var termHostWakes = make(chan struct{}, 1)

var termResizesOnce struct {
	sync.Once
	ch <-chan os.Signal
}

func termResizes() <-chan os.Signal {
	// The channel a change of the window's size (SIGWINCH) sends on, made
	// at the first call. Its buffer of one keeps a change that came while
	// no peek waited, so the next peek returns at once.
	termResizesOnce.Do(func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGWINCH)
		termResizesOnce.ch = ch
	})
	return termResizesOnce.ch
}
