package v1

import "testing"

type dieRecord struct{ N int }

// TestDieTextNamesNoAddress is the smallest repro of the nb2order
// finding (wf10 U9): a die of a record wrote Go's panic text of it, the
// type and the interface's data word, so two runs of one program wrote
// two first lines. The text is the type alone, the same for every value.
func TestDieTextNamesNoAddress(t *testing.T) {
	a := DieAt(dieRecord{N: 0}, "prog.ergo:13:2").String()
	b := DieAt(dieRecord{N: 7}, "prog.ergo:13:2").String()
	want := "die at prog.ergo:13:2: (v1.dieRecord)"
	if a != want || b != want {
		t.Fatalf("die texts %q and %q, want %q for both", a, b, want)
	}
}
