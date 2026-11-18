package v1

import (
	"sync"

	"ergo.local/prototype/runtime/rt"
)

// Ref is sync.Ref[T], the body of the std package sync (docs/spec/stdlib.md,
// Sync and STM 1): one value of T that several tasks may read and change.
// It is a pointer, so every copy of a Ref, in a field, an argument, a
// capture or a task, is the same cell: a Ref is a synchronised handle,
// which runtime.md, Tasks rule 6, lets tasks share. The contract:
//
//   - NewRef(v) is a new cell that holds v.
//   - Get() is the value the last Set, Update or Modify stored, or the
//     value of NewRef when none has.
//   - Set(v) stores v.
//   - Update(f) stores f(v), with v the value held. No other operation of
//     the cell runs between the read of v and the store, so two Updates at
//     once never lose one of them. f is called exactly once, never
//     retried, so a function that counts its calls sees one.
//   - RefModify(r, f) is sync.Modify: it stores the second element of
//     f(v) and returns the first, under the same lock as Update.
//
// A Ref owns its value (V6, owner q46): no binding outside the cell sees a
// later write to it. Most functions never write their parameter in place
// (the value rule copies a parameter before a write), but a function
// literal written at the call of Update or Modify takes the held value
// over and may write it in place (RefUpdateOwned, RefModifyOwned), as the
// lowering decides. The cell keeps that sound by copy on write: shared
// records that the held value may be reached from outside the cell (NewRef,
// Get, Set, and the plain Update and Modify, whose function may keep its
// argument or return a shared value). An owned call copies a shared value,
// under the lock, before its function gets it, so a value that Get handed
// out is never written again; the copy happens at most once per share, and
// never when nothing outside holds the value.
//
// A defect in an Update's or Modify's function (a Go panic) poisons the
// cell: an owned function may have written part of the value in place, so
// the cell no longer holds a whole value. The panic goes on to the caller
// as it is: the cell does not recover it (only a task's boundary records a
// defect, runtime199 DefectOwner), so the defect keeps its own stack. Every
// later Get, Set, Update and Modify raises the defect refPoisoned, as
// Rust's Mutex reports a lock whose holder panicked with a PoisonError.
// The unlock is deferred, so a poisoned cell is never left locked. Get and
// Set run no program code under the lock and unlock inline. f has an empty
// row (the lowering's adaptPlainFunc), so it neither waits nor needs a
// capability while the lock is held. No operation is an interruption
// point: none waits for another task beyond the length of one operation.
//
// The control is a hand-written Go value guarded by a sync.Mutex
// (sync_bench_test.go); the body is that value. A Ref built on
// atomic.Pointer reads without the lock, but each store allocates a new
// value, and an Update still needs the lock to call f once; the benchmark
// measures it as a second control.
//
// Prior art: Effect's Ref (an AtomicReference, whose update is a pure
// function and whose SynchronizedRef serialises effectful updates); Go's
// sync.Mutex and sync/atomic; Elixir's Agent, whose update runs in the
// agent's process; Haskell's IORef and atomicModifyIORef; Rust's
// std::sync::Mutex, which a panic in a holder poisons; Swift's copy on
// write, which tests uniqueness by a reference count where this cell keeps
// one flag.
type Ref[T any] struct {
	mu     sync.Mutex
	v      T
	shared bool
	poison bool
}

// refPoisoned is the defect an operation of a poisoned Ref raises.
const refPoisoned = "sync.Ref is poisoned: a defect in an earlier Update or Modify may have left its value half written"

// NewRef is sync.NewRef: a new cell that holds v. v may be reached from
// outside the cell, so it is shared.
//
//ergo:wait none
func NewRef[T any](v T) *Ref[T] {
	r := &Ref[T]{v: v, shared: true}
	if rt.Exploring {
		nameHandle([]string{"sync.NewRef"}, "", r)
	}
	return r
}

// Get is the value r holds. The caller keeps it, so the cell marks it
// shared: the next owned Update or Modify copies it first. A copy of a T
// cannot panic, so the unlock needs no defer.
//
//ergo:wait none
func (r *Ref[T]) Get() T {
	rt.PointRunning(rt.Op{Kind: rt.OpRead, On: r})
	r.mu.Lock()
	if r.poison {
		r.mu.Unlock()
		panic(refPoisoned)
	}
	r.shared = true
	v := r.v
	r.mu.Unlock()
	return v
}

// Set stores v in r. v may be reached from outside the cell, so it is
// shared. A store cannot panic, so the unlock needs no defer.
//
//ergo:wait none
func (r *Ref[T]) Set(v T) {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	if r.poison {
		r.mu.Unlock()
		panic(refPoisoned)
	}
	r.v, r.shared = v, true
	r.mu.Unlock()
}

// Update stores f of the value r holds, with no other operation of r
// between the read and the store, and calls f once. f may keep its
// argument or return a value reached from elsewhere, so the stored value
// is shared. The unlock is deferred: f is the program's code, and a defect
// in it poisons r and must not leave r locked.
//
//ergo:wait none
func (r *Ref[T]) Update(f func(v T) T) {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	done := false
	defer r.end(&done)
	r.check()
	r.v = f(r.v)
	r.shared, done = true, true
}

// RefModify is sync.Modify: under r's lock, it calls f once on the value
// r holds, stores the second element of f's result and returns the first.
// The result is the Go form of the Ergo tuple (R, T), an unnamed struct
// with the fields F0 and F1 (the lowering's goType of a tuple). As in
// Update, the stored value is shared.
//
//ergo:wait none
func RefModify[T, R any](r *Ref[T], f func(v T) struct {
	F0 R
	F1 T
}) R {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	done := false
	defer r.end(&done)
	r.check()
	out := f(r.v)
	r.v, r.shared, done = out.F1, true, true
	return out.F0
}

// RefUpdateOwned is Ref.Update called with a function literal that takes
// the held value over (the lowering's owned site, V6): f gets a value no
// binding outside the cell reaches, and may write it in place. A shared
// value is copied first, with clone, under the lock. fresh is the
// lowering's proof that f's result is unshared too; without it the stored
// value is shared.
//
//ergo:wait none
func RefUpdateOwned[T any](r *Ref[T], f func(v T) T, clone func(v T) T, fresh bool) {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	done := false
	defer r.end(&done)
	r.check()
	v := r.v
	if r.shared {
		v = clone(v)
	}
	r.v = f(v)
	r.shared, done = !fresh, true
}

// RefModifyOwned is sync.Modify called with a function literal that takes
// the held value over, as RefUpdateOwned is for Update. fresh is the proof
// that both elements of f's result are unshared, so the value returned
// reaches no part of the value stored.
//
//ergo:wait none
func RefModifyOwned[T, R any](r *Ref[T], f func(v T) struct {
	F0 R
	F1 T
}, clone func(v T) T, fresh bool) R {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	done := false
	defer r.end(&done)
	r.check()
	v := r.v
	if r.shared {
		v = clone(v)
	}
	out := f(v)
	r.v, r.shared, done = out.F1, !fresh, true
	return out.F0
}

// RefUpdateInPlace is RefUpdateOwned for a literal that binds the held
// value to one let mut and returns it (G1, refown.go, inPlace): f writes
// the held value through p, under the lock, and the cell keeps it, so no
// copy of T is made in or out. A shared value is copied first, as
// RefUpdateOwned does. A defect poisons the cell, which then holds a
// value f may have written in part.
//
//ergo:wait none
func RefUpdateInPlace[T any](r *Ref[T], f func(p *T), clone func(v T) T, fresh bool) {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	done := false
	defer r.end(&done)
	r.check()
	if r.shared {
		r.v = clone(r.v)
	}
	f(&r.v)
	r.shared, done = !fresh, true
}

// RefModifyInPlace is RefModifyOwned for a literal that binds the held
// value to one let mut and returns (x, it): f writes the held value
// through p and returns x (RefUpdateInPlace).
//
//ergo:wait none
func RefModifyInPlace[T, R any](r *Ref[T], f func(p *T) R, clone func(v T) T, fresh bool) R {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	r.mu.Lock()
	done := false
	defer r.end(&done)
	r.check()
	if r.shared {
		r.v = clone(r.v)
	}
	x := f(&r.v)
	r.shared, done = !fresh, true
	return x
}

// RefHold begins the fused form of an owned Update or Modify (FORK-REFFUSE)
// in a program that starts no task (check.StartsTasks), whose Ref no other
// goroutine reaches: no lock is taken. It raises refPoisoned on a poisoned
// r, copies a shared value with clone, marks r poisoned until RefRelease,
// so a defect in the literal's body, inlined at the call site, leaves r
// poisoned as the locked forms' end does, and returns the held value's
// address: the body writes the value in place.
//
//ergo:wait none
func RefHold[T any](r *Ref[T], clone func(v T) T) *T {
	rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	if r.poison {
		panic(refPoisoned)
	}
	if r.shared {
		r.v = clone(r.v)
	}
	r.poison = true
	return &r.v
}

// RefRelease ends RefHold's fused form: the body finished, so r is not
// poisoned, and the value it holds is shared unless fresh proves the
// body's result unshared.
//
//ergo:wait none
func RefRelease[T any](r *Ref[T], fresh bool) {
	r.poison, r.shared = false, !fresh
}

// RefEnter begins the shared form of an Update or Modify whose body the
// lowering proved cannot raise a defect and placed inline at the call
// (FORK REF-SHARED): it takes r's lock and returns the held value's
// address. RefDirty follows it at once, and RefLeave always ends the form,
// so no defer unlocks it. It is Lock and an address, nothing more, so Go
// inlines it and the lock's fast path at the call (REF-ENTER-INLINE:
// sync.Mutex.Lock costs 70 of the inliner's budget of 80; the scheduling
// point is compiled only in the explored build).
//
//ergo:wait none
func RefEnter[T any](r *Ref[T]) *T {
	if rt.Exploring {
		rt.PointRunning(rt.Op{Kind: rt.OpWrite, On: r})
	}
	r.mu.Lock()
	return &r.v
}

// RefDirty is RefEnter's check, with r locked: it reports whether r is
// poisoned or holds a shared value, so RefRepair must run before the body,
// and marks the value the body leaves shared unless fresh proves the
// body's result unshared (the body cannot raise a defect, so it always
// stores that result).
//
//ergo:wait none
func RefDirty[T any](r *Ref[T], fresh bool) bool {
	dirty := r.poison || r.shared
	r.shared = !fresh
	return dirty
}

// RefRepair is RefDirty's cold path, with r locked: a poisoned r is
// unlocked and raises refPoisoned; a shared value is copied with clone, so
// the body writes its own.
//
//go:noinline
//ergo:wait none
func RefRepair[T any](r *Ref[T], clone func(v T) T) {
	if r.poison {
		r.mu.Unlock()
		panic(refPoisoned)
	}
	r.v = clone(r.v)
}

// RefLeave ends RefEnter's form: r is unlocked.
//
//ergo:wait none
func RefLeave[T any](r *Ref[T]) {
	r.mu.Unlock()
}

// check raises refPoisoned when r is poisoned, with r locked; end unlocks
// it.
func (r *Ref[T]) check() {
	if r.poison {
		panic(refPoisoned)
	}
}

// end unlocks r at the end of an Update or Modify. When the operation did
// not finish (done is false), a panic is on its way to the caller: it
// poisons r, and is not recovered here.
func (r *Ref[T]) end(done *bool) {
	if !*done {
		r.poison = true
	}
	r.mu.Unlock()
}
