package irspike

import "testing"

// TestIRSeqViewsMatchSource is the seeded property over the fors on the
// std view Seqs (SEQ-COST, GenerateSeqViews): slices.Values, maps.Values
// and maps.Keys in loops that break, continue, return early, grow or write
// what they walk, nest, and evaluate a printing argument, beside fors on
// other Seqs, print the same under the source path (the Seq's closure,
// called per element through Go's range-over-func) and the IR path (the
// plain loop the view wraps), and their functions have IR bodies. A
// failing seed prints the Ergo source, both outcomes and its replay
// command.
//
// It builds Go because the source path's Seq runs only as Go's
// range-over-func, which the in-process IR reading cannot run.
//
// Mutants (testdata/mutants.json): seqview-off (no view: the functions
// keep their source bodies), seqview-keys-as-values (maps.Keys yields the
// values), seqview-values-as-keys (maps.Values yields the keys),
// seqview-slice-dropped (slices.Values is no view), seqview-key-binding
// (the Keys loop binds the value slot), seqview-any-call (every call's Seq
// is a view of its first argument), seqview-call-unchecked (a Seq from an
// operation, a queue's Values, reaches the view's test without a function).
func TestIRSeqViewsMatchSource(t *testing.T) {
	f7Property(t, "TestIRSeqViewsMatchSource", GenerateSeqViews, seqViewFuncs...)
}
