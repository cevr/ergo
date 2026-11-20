package eval

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// std tasks' Transform and Race on the evaluator's scheduler (sched.go),
// written from their doc comments (std/tasks) and the runtime's
// rt.MapSpan and rt.RaceSpan, which the built program runs: each call is
// a child task of the caller, the caller waits for whichever ends first,
// and every child has ended, its defects kept, when the native returns.
// Which call ends first is the schedule's (the obligation's seed), as it
// is the Go scheduler's in a built program; a law that observes the order
// (a VirtualClock's sleeps) sees the same order in both.

func registerTasksMap(t nativeTables) {
	natives := t.std
	t.reads["tasks.Transform"] = "sliceV int64 func/1"
	natives["tasks.Transform"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		xs, limit := args[0].(sliceV).elems(), args[1].(int64)
		if limit < 1 {
			return nil, fr.defect(at, "tasks.Transform: limit %d is less than 1", limit)
		}
		if in.sched == nil {
			return nil, fr.unsupported(at, "a tasks.Transform outside an obligation's body")
		}
		if in.stoppedNow() {
			return nil, fr.interrupt(at)
		}
		call, end := in.childCalls(fr, at, args[2])
		out := make([]Value, len(xs))
		kids := make([]*etask, len(xs)) // started and not yet seen to end
		var ended []int                 // the calls that returned, in order
		site := in.siteOf(fr, at, "tasks.Transform")
		var failed *abrupt
		next, running := 0, 0
		for seen := 0; seen < len(xs) && failed == nil; seen++ {
			for running < int(limit) && next < len(xs) {
				i, x := next, xs[next]
				next++
				running++
				kids[i] = in.start(site, func(t *etask) (Value, *abrupt) {
					v, ab := call([]Value{x})
					ended = append(ended, i)
					return v, ab
				})
			}
			if ab := in.block(fr, at, "a tasks.Transform call to end", func() bool { return len(ended) > 0 }); ab != nil {
				failed = ab // stopped: the drain below stops the calls
				break
			}
			i := ended[0]
			ended = ended[1:]
			k := kids[i]
			if ab := in.waitDone(fr, at, k, fmt.Sprintf("task #%d to end", k.id)); ab != nil {
				failed = ab
				break
			}
			kids[i] = nil
			running--
			if k.exit != nil {
				failed = k.exit // no call starts after it; the rest are stopped
				break
			}
			out[i] = k.val
		}
		defects := in.drainKids(fr, at, kids, -1)
		if ab := end(); ab != nil && defects == nil {
			defects = ab
		}
		return taskResult(fr, at, newSlice(out), failed, defects)
	}
	t.reads["tasks.Race"] = "sliceV"
	natives["tasks.Race"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		blocks := args[0].(sliceV).elems()
		if len(blocks) == 0 {
			return nil, fr.defect(at, "tasks.Race: no blocks to race")
		}
		if in.sched == nil {
			return nil, fr.unsupported(at, "a tasks.Race outside an obligation's body")
		}
		if in.stoppedNow() {
			return nil, fr.interrupt(at)
		}
		n := len(blocks)
		kids := make([]*etask, n)
		own := make([]bool, n) // block i ended with its own exit, not by the stop
		vals := make([]Value, n)
		exits := make([]*abrupt, n)
		var ends []func() *abrupt
		var ended []int
		site := in.siteOf(fr, at, "tasks.Race")
		for i, b := range blocks {
			call, end := in.childCalls(fr, at, b)
			ends = append(ends, end)
			kids[i] = in.start(site, func(t *etask) (Value, *abrupt) {
				v, ab := call(nil)
				own[i], vals[i], exits[i] = ab == nil || ab.kind != ctlInterrupt, v, ab
				ended = append(ended, i)
				return v, ab
			})
		}
		var failed *abrupt
		win := -1
		if ab := in.block(fr, at, "a tasks.Race block to end", func() bool { return len(ended) > 0 }); ab != nil {
			failed = ab
		} else {
			win = ended[0]
		}
		defects := in.drainKids(fr, at, kids, win)
		for _, end := range ends {
			if ab := end(); ab != nil && defects == nil {
				defects = ab
			}
		}
		if failed != nil {
			return taskResult(fr, at, nil, failed, defects)
		}
		// The lowest index that ended with its own exit wins: the call seen
		// first is one of them (rt.RaceSpan).
		for i := range own {
			if own[i] {
				win = i
				break
			}
		}
		if win >= 0 && own[win] {
			return taskResult(fr, at, vals[win], exits[win], defects)
		}
		return taskResult(fr, at, kids[win].val, kids[win].exit, defects)
	}
}

// childCalls is f as the body of child tasks: call runs f on the child
// that calls it, with args, and end releases what the calls share, once
// every child has ended. A literal's captures are copied once and its
// moved resource captures are owned by one root that all calls share (f
// is one value, moved into the native); any other function value is
// called as it is (timeout.After's rule).
func (in *interp) childCalls(fr *frame, at syntax.Node, f Value) (call func(args []Value) (Value, *abrupt), end func() *abrupt) {
	c, ok := f.(*closure)
	if !ok {
		return func(args []Value) (Value, *abrupt) { return in.callValue(fr, at, f, args) }, func() *abrupt { return nil }
	}
	run, newRoot := in.taskBody(fr, at, c)
	in.handCaptures(fr, c)
	root := newRoot()
	return func(args []Value) (Value, *abrupt) { return run(root, args) }, func() *abrupt { return in.endFrame(root, nil) }
}

// drainKids stops every child still listed but keep, then waits for each,
// uninterruptibly (rt.MapSpan's and RaceSpan's deferred drain): their
// defects are kept, the first one returned; a typed failure or the stop's
// interruption of a child is dropped.
func (in *interp) drainKids(fr *frame, at syntax.Node, kids []*etask, keep int) *abrupt {
	for i, k := range kids {
		if k != nil && i != keep {
			stopTree(k)
		}
	}
	var defect *abrupt
	for _, k := range kids {
		if k == nil {
			continue
		}
		if ab := in.waitDone(fr, at, k, fmt.Sprintf("task #%d to stop", k.id)); ab != nil && defect == nil {
			defect = ab
		}
		if k.exit != nil && (k.exit.kind == ctlDefect || k.exit.kind == ctlAssert) && defect == nil {
			defect = k.exit
		}
	}
	return defect
}

// taskResult is the exit of Transform or Race: a defect of any child
// first, then the deciding exit (a typed failure the caller's catch takes,
// a stop, a defect), else v.
func taskResult(fr *frame, at syntax.Node, v Value, exit, defects *abrupt) (Value, *abrupt) {
	if exit != nil && (exit.kind == ctlDefect || exit.kind == ctlAssert || stops(exit)) {
		return nil, exit
	}
	if defects != nil {
		return nil, defects
	}
	switch {
	case exit == nil:
		return v, nil
	case exit.kind == ctlFail || exit.kind == ctlEscape:
		return nil, fr.abrupt(ctlFail, at, exit.val, "")
	case exit.kind == ctlInterrupt:
		return nil, fr.interrupt(at)
	}
	return nil, exit
}
