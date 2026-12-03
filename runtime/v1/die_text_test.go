package v1

import (
	"testing"

	"github.com/cevr/ergo/runtime/rt"
)

type dieRecord struct{ N int }

// TestDieTextNamesNoAddress is the smallest repro of the nb2order
// finding (wf10 U9): a die of a record in a program that links no fmt
// wrote Go's panic text of it, the type and the interface's data word, so
// two runs of one program wrote two first lines. There the text is the
// type alone; a program that links fmt keeps fmt's text of the value
// (examples/runtime-faults' crash report reads it).
func TestDieTextNamesNoAddress(t *testing.T) {
	text := func(n int) string { return DieAt(dieRecord{N: n}, "prog.ergo:13:2").String() }
	if got, want := text(0), "die at prog.ergo:13:2: {0}"; got != want {
		t.Fatalf("with fmt linked: die text %q, want %q", got, want)
	}
	prev := rt.UseHostText(nil)
	defer rt.UseHostText(prev)
	a, b := text(0), text(7)
	want := "die at prog.ergo:13:2: (v1.dieRecord)"
	if a != want || b != want {
		t.Fatalf("with no fmt: die texts %q and %q, want %q for both", a, b, want)
	}
}
