package irspike

import "testing"

// TestIRSeqViewsMatchSource is the seeded property over the fors on views'
// Seqs (SEQ-COST, GenerateSeqViews): std's slices.Values, maps.Values and
// maps.Keys and a user's views, in loops that break, continue, return
// early, grow or write what they walk, nest, and evaluate a printing
// argument, beside fors on near views and other Seqs, print the same
// under the source path (the Seq's closure, called per element through
// Go's range-over-func) and the IR path (the plain loop the view wraps),
// and the views' callers have IR bodies. A failing seed prints the Ergo
// source, both outcomes and its replay command.
//
// It builds Go because the source path's Seq runs only as Go's
// range-over-func, which the in-process IR reading cannot run.
//
// Mutants (testdata/mutants.json): seqview-off (no view: the functions
// keep their source bodies), seqview-pos-dropped (a view of keys or
// indices yields the values), seqview-pos-binding (the position slot's
// view binds the value slot), seqview-sense-unchecked (a loop that stops
// when yield says go on is a view), seqview-param-unchecked (a loop over
// a package let is a view of the parameter), seqview-call-unchecked (a
// Seq from an operation, a queue's Values, reaches the view's test
// without a function).
func TestIRSeqViewsMatchSource(t *testing.T) {
	f7Property(t, "TestIRSeqViewsMatchSource", GenerateSeqViews, seqViewFuncs...)
}
