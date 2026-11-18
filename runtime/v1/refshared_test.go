package v1

import "testing"

// TestRefEnterHalves: RefEnter and RefLeave, the shared form's locked
// halves (FORK REF-SHARED), hold r's lock between them, copy a shared
// value under it, and leave r unlocked; on a poisoned r, RefEnter raises
// the poison defect and leaves r unlocked, as the locked forms' deferred
// end does, so the next operation raises it too instead of waiting.
// Mutants: f7s-enter-keeps-lock (no unlock before the poison panic),
// f7s-enter-skips-poison (no poison read) and f7s-leave-keeps-shared
// (RefLeave ignores fresh) fail it.
func TestRefEnterHalves(t *testing.T) {
	clone := func(v []int) []int { return append([]int(nil), v...) }
	given := []int{1, 2}
	r := NewRef(given) // shared: NewRef's value is the caller's
	p := RefEnter(r, clone)
	if r.mu.TryLock() {
		t.Fatal("RefEnter left r unlocked")
	}
	(*p)[0] = 9
	if given[0] != 1 {
		t.Errorf("the write through RefEnter reached the caller's value: %v", given)
	}
	RefLeave(r, true)
	if !r.mu.TryLock() {
		t.Fatal("RefLeave left r locked")
	}
	r.mu.Unlock()
	if r.shared {
		t.Error("RefLeave with fresh left r's value shared")
	}
	r.poison = true
	if p := raisedPanic(func() { RefEnter(r, clone) }); p != refPoisoned {
		t.Errorf("RefEnter on a poisoned r raised %v, want the poison defect", p)
	}
	if !r.mu.TryLock() {
		t.Fatal("RefEnter left a poisoned r locked")
	}
	r.mu.Unlock()
}

func raisedPanic(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}
