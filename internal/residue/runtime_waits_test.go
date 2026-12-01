package residue

import (
	"testing"
)

// TestRuntimeWaitRule holds that the rule reads the function literals of a
// function: a wait in a literal is the function's. It is the one form that
// RuntimeWaitsPark (with its stale rows) does not pin: the mutant
// mk1-residue-skips-literals (unparkedWaits does not enter a FuncLit)
// passes it, since no admitted function of runtime/v1 waits only in a
// literal.
func TestRuntimeWaitRule(t *testing.T) {
	src := "package p\n\nfunc f() {\n\tgo func() { <-done }()\n}\n"
	if got := unparkedWaits(t, "p.go", []byte(src)); len(got) != 1 {
		t.Errorf("a wait in a function literal: %d functions flagged, want 1", len(got))
	}
}
