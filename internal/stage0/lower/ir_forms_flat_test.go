package lower

import "testing"

// TestIRShiftLocalsLeavesNonLocalKindsZero proves a flat worker's local
// shift moves only the kinds that have a local: an if statement keeps its
// zero local while a def's moves.
//
// Mutants it alone catches: testdata/mutants.json, row
// lower-flat-shift-moves-every-kind-local.
func TestIRShiftLocalsLeavesNonLocalKindsZero(t *testing.T) {
	ifStmt := &irStmt{K: "if"}
	defStmt := &irStmt{K: "def", Local: 0}
	irShiftLocals([]*irStmt{ifStmt, defStmt}, 0)
	if ifStmt.Local != 0 {
		t.Fatalf("an if's local moved to %d; a kind without a local writes none", ifStmt.Local)
	}
	if defStmt.Local != 1 {
		t.Fatalf("a def's local at 0 moved to %d, want 1", defStmt.Local)
	}
}
