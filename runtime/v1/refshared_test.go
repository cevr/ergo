package v1

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestRefEnterHalves: the shared form's parts (FORK REF-SHARED,
// REF-ENTER-INLINE) hold r's lock from RefEnter to RefLeave. RefDirty
// reports a shared or poisoned value and marks the body's result shared
// unless it is fresh. RefRepair copies a shared value under the lock, and
// on a poisoned r raises the poison defect with r unlocked, as the locked
// forms' deferred end does, so the next operation raises it too instead of
// waiting. Mutants: f7s-enter-keeps-lock (no unlock before the poison
// panic), f7s-enter-skips-poison (RefDirty reads no poison) and
// f7s-leave-keeps-shared (RefDirty ignores fresh) fail it.
func TestRefEnterHalves(t *testing.T) {
	clone := func(v []int) []int { return append([]int(nil), v...) }
	given := []int{1, 2}
	r := NewRef(given) // shared: NewRef's value is the caller's
	p := RefEnter(r)
	if r.mu.TryLock() {
		t.Fatal("RefEnter left r unlocked")
	}
	if !RefDirty(r, true) {
		t.Fatal("RefDirty: a shared value is not dirty")
	}
	RefRepair(r, clone)
	(*p)[0] = 9
	if given[0] != 1 {
		t.Errorf("the write after RefRepair reached the caller's value: %v", given)
	}
	RefLeave(r)
	if !r.mu.TryLock() {
		t.Fatal("RefLeave left r locked")
	}
	r.mu.Unlock()
	if r.shared {
		t.Error("RefDirty with fresh left r's value shared")
	}
	RefEnter(r)
	if RefDirty(r, false) {
		t.Error("RefDirty: an unshared, unpoisoned value is dirty")
	}
	RefLeave(r)
	if !r.shared {
		t.Error("RefDirty without fresh left r's value unshared")
	}
	r.poison, r.shared = true, false // poisoned alone: RefDirty must read the poison
	RefEnter(r)
	if !RefDirty(r, true) {
		t.Fatal("RefDirty: a poisoned r is not dirty")
	}
	if p := raisedPanic(func() { RefRepair(r, clone) }); p != refPoisoned {
		t.Errorf("RefRepair on a poisoned r raised %v, want the poison defect", p)
	}
	if !r.mu.TryLock() {
		t.Fatal("RefRepair left a poisoned r locked")
	}
	r.mu.Unlock()
}

// TestRefEnterInlines: Go inlines RefEnter and RefLeave at their call, so
// the shared form's lock is sync.Mutex's fast path written at the site, as
// a person's Lock and Unlock are (REF-ENTER-INLINE). The calls in
// TestRefEnterHalves are the sites. A RefEnter that also checks the flags,
// or calls the scheduling point outside `if rt.Exploring`, costs past Go's
// budget (80; Lock alone is 70) and fails it (f7e-enter-checks).
//
// It builds Go because the question is the Go compiler's inlining
// decision, which only its -m report gives.
func TestRefEnterInlines(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: compiles runtime/v1's tests")
	}
	cmd := exec.Command("go", "test", "-c", "-o", os.DevNull, "-gcflags=-m", ".")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test -c -gcflags=-m: %v\n%s", err, out)
	}
	for _, name := range []string{"RefEnter", "RefLeave"} {
		if !hasInlined(string(out), name) {
			t.Errorf("Go does not inline %s at its call in refshared_test.go", name)
		}
	}
}

// hasInlined reports a line of the -m report that inlines a call to name
// in refshared_test.go.
func hasInlined(report, name string) bool {
	for _, line := range strings.Split(report, "\n") {
		if strings.Contains(line, "refshared_test.go") && strings.Contains(line, "inlining call to "+name+"[") {
			return true
		}
	}
	return false
}

func raisedPanic(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}
