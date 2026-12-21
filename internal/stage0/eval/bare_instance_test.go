package eval

import "testing"

// TestBareGenericRecordInstance is the smallest repro of the evaluator
// stop on std cmp (wf10 CONFORM-IGNORE r4): a generic record with no
// fields named bare at an instance, Natural[int], is a value, as Natural
// is; the evaluator read it as an index expression and stopped with "a
// bare value of int is not a record with no fields", so no law of cmp ran
// (MaxMinAreGoBuiltins among them).
//
// Mutant it kills (testdata/mutants.json): eval-bare-instance-indexed.
func TestBareGenericRecordInstance(t *testing.T) {
	src := `type Natural[T comparable] {}

func pick[T comparable](n Natural[T], a T, b T) bool { a == b }

test BareInstanceIsAValue {
	assert pick(Natural[int], 1, 1)
}
`
	if got := runSource(t, src); got != "passed" {
		t.Fatalf("verdict %s, want passed", got)
	}
}
