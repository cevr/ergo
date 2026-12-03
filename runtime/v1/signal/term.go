//go:build linux || darwin || dragonfly || freebsd || netbsd || openbsd

package signal

import (
	"os"
	"os/signal"
	"sync"
	"syscall"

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
	b, end, resized, err, ok := v1.StdinPeek(t, have, termResizes())
	switch {
	case !ok:
		panic(rt.Interrupted)
	case err != nil:
		return v1.TermPeeked{}, v1.ReadFailed{Reason: v1.FSReason(err)}
	}
	return v1.TermPeeked{Bytes: string(b), End: end, Resized: resized}, nil
}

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
