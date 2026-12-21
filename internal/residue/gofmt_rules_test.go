package residue

import (
	"strings"
	"testing"
)

// TestGoFilesAreFormatted tests goFileFormatProblems, the check behind
// GoFilesAreFormatted: formatted sources pass and unformatted sources
// fail, for a .go file and for a *_test.go file alike.
// Mutants: residue-gofmt-skips-test-files.
func TestGoFilesAreFormatted(t *testing.T) {
	formatted := []byte("package p\n\nfunc F() {\n\tprintln(1)\n}\n")
	for _, rel := range []string{"pkg/p.go", "pkg/p_test.go"} {
		if probs := goFileFormatProblems(rel, formatted); len(probs) != 0 {
			t.Errorf("%s: formatted source refused: %v", rel, probs)
		}
	}
	unformatted := []byte("package p\nfunc F() {println(1)}\n")
	for _, rel := range []string{"pkg/p.go", "pkg/p_test.go"} {
		probs := goFileFormatProblems(rel, unformatted)
		want := rel + ": not gofmt-formatted (run gofmt -w " + rel + ")"
		if len(probs) != 1 || !strings.Contains(probs[0], want) {
			t.Errorf("%s: got %v, want problem %q", rel, probs, want)
		}
	}
}
