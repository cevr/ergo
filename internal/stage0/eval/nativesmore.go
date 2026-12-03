package eval

import (
	"cmp"
	"slices"
	"time"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// More std natives (ORACLE O16), each from its std doc comment and Go's
// own function: slices' WithCapacity (Go's make), SortStableFunc (Go's
// stable sort of a copy), largest (Go's slices.Max), arena's
// grow (Go's append, as the prelude's Append) and takeValue (the stored
// value, its cell cleared), and machines' notPositive (the defect of a
// timer that is not positive, in the runtime's text).
func registerNativesmore(t nativeTables) {
	natives := t.std
	t.reads["slices.WithCapacity"] = "int64"
	natives["slices.WithCapacity"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		n := args[0].(int64)
		if n < 0 {
			return nil, fr.defect(at, "runtime error: makeslice: cap out of range")
		}
		if ab := in.charge(fr, at, 1); ab != nil {
			return nil, ab
		}
		// Room for n is a number on the store, never n slots (coll.go).
		return sliceV{b: &backing{room: int(n)}}, nil
	}
	// dense's room is Go's builtin cap (interop.md, Go builtins 13): the
	// capacity the evaluator's store carries.
	t.reads["dense.room"] = "sliceV"
	natives["dense.room"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		if ab := in.charge(fr, at, 1); ab != nil {
			return nil, ab
		}
		return int64(args[0].(sliceV).capacity()), nil
	}
	t.reads["slices.SortStableFunc"] = "sliceV func/2"
	natives["slices.SortStableFunc"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		xs := args[0].(sliceV).elems()
		if ab := in.build(fr, at, int64(len(xs)), int64(len(xs)), 0); ab != nil {
			return nil, ab
		}
		out := slices.Clone(xs)
		var stop *abrupt
		slices.SortStableFunc(out, func(a, b Value) int {
			if stop != nil {
				return 0
			}
			v, ab := in.callValue(fr, at, args[1], []Value{a, b})
			if ab != nil {
				stop = ab
				return 0
			}
			return cmp.Compare(v.(int64), 0)
		})
		if stop != nil {
			return nil, stop
		}
		return newSlice(out), nil
	}
	t.reads["arena.grow"] = "sliceV T"
	natives["arena.grow"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		return in.appendTo(fr, at, args[0].(sliceV), args[1], nil)
	}
	t.reads["arena.takeValue"] = "mut:host:arena.stored"
	natives["arena.takeValue"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		p, ok := args[0].(*ptrV)
		if !ok {
			ice("arena.takeValue of %T", args[0])
		}
		cur, ab := in.read(fr, p.root.v, p.path)
		if ab != nil {
			return nil, ab
		}
		cell, ok := cur.(*record)
		if !ok {
			ice("an arena cell is %T", cur)
		}
		i := fieldIndex(cell.t, "Value")
		v := cell.fields[i]
		cleared := &record{t: cell.t, fields: slices.Clone(cell.fields)}
		cleared.fields[i] = clearedCell{}
		nv, ab := in.storePath(fr, p.root, p.root.v, p.path, 0, cleared)
		if ab != nil {
			return nil, ab
		}
		p.root.v = nv
		return v, nil
	}
	t.reads["machines.notPositive"] = "int64 int64"
	natives["machines.notPositive"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		now, wait := time.Duration(args[0].(int64)), time.Duration(args[1].(int64))
		return nil, fr.defect(at, "%s", "a Machine built from parts: the timer armed at "+now.String()+" has In "+wait.String()+", which is not positive; a timer waits a positive duration")
	}
	// std machines' firing mark (AfterFiring): set and cleared on the
	// running task, read by a machine's After (machinevalue.go,
	// everyTimeout).
	t.reads["machines.firingOn"] = ""
	natives["machines.firingOn"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		in.firing = true
		return unit{}, in.charge(fr, at, 1)
	}
	t.reads["machines.firingOff"] = ""
	natives["machines.firingOff"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		in.firing = false
		return unit{}, in.charge(fr, at, 1)
	}
	t.reads["testing.recordCaseEvidence"] = "int64 int64 int64 string string bool bool string"
	natives["testing.recordCaseEvidence"] = func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		in.recordCaseEv(
			args[0].(int64),
			args[1].(int64),
			args[2].(int64),
			args[3].(string),
			args[4].(string),
			args[5].(bool),
			args[6].(bool),
			args[7].(string),
		)
		return unit{}, in.charge(fr, at, 1)
	}
}

type evalCaseEvidence struct {
	active     bool
	tested     int64
	matched    int64
	planned    int64
	scope      string
	summary    string
	complete   bool
	refuted    bool
	incomplete bool
	reason     string
}

func (in *interp) resetCaseEv() { in.caseEv = evalCaseEvidence{} }

func (in *interp) recordCaseEv(tested, matched, planned int64, scope, summary string, complete, refuted bool, reason string) {
	incomplete := !complete && !refuted
	if !in.caseEv.active {
		in.caseEv = evalCaseEvidence{
			active:     true,
			tested:     tested,
			matched:    matched,
			planned:    planned,
			scope:      scope,
			summary:    summary,
			complete:   complete,
			refuted:    refuted,
			incomplete: incomplete,
			reason:     reason,
		}
		return
	}
	in.caseEv.tested += tested
	in.caseEv.matched += matched
	in.caseEv.planned += planned
	if in.caseEv.scope == "" {
		in.caseEv.scope = scope
	} else if scope != "" && scope != in.caseEv.scope {
		in.caseEv.scope += "; " + scope
	}
	if in.caseEv.summary == "" {
		in.caseEv.summary = summary
	} else if summary != "" {
		in.caseEv.summary += "; " + summary
	}
	if refuted {
		in.caseEv.refuted = true
		in.caseEv.complete = false
		if in.caseEv.reason == "" {
			in.caseEv.reason = reason
		}
	} else if incomplete {
		in.caseEv.incomplete = true
		in.caseEv.complete = false
		if in.caseEv.reason == "" {
			in.caseEv.reason = reason
		}
	}
}

func (in *interp) applyCaseEv(out *Result, law bool) bool {
	ev := in.caseEv
	in.caseEv = evalCaseEvidence{}
	if !ev.active {
		return true
	}
	if !ev.complete {
		why := ev.reason
		if why == "" {
			why = "bounded campaign hit a hard cap"
		}
		out.Status = Refuted
		out.Reason = "incomplete bounded campaign: " + why
		out.Message = "incomplete bounded campaign: " + why
		out.Evidence = ""
		return false
	}
	if law && out.Status == Passed {
		out.Evidence = "tested"
		if ev.summary != "" {
			out.Reason = ev.summary
		}
	}
	return true
}

// clearedCell is the value of an arena cell takeValue emptied: no live
// Ref reads it.
type clearedCell struct{}
