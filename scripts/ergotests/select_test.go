package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/eval"
)

// TestKillerEvaluatesOnlySelectedObligation: a -killer's check-time
// evaluation runs the obligation the killer names and no other. Before,
// every obligation of the package ran and all but the selected one was
// thrown away, so a killer of compiler/eval paid for the package's 60-odd
// other obligations (MUTANT-RUN-COST).
//
// Mutants (testdata/mutants.json): ergotests-select-ignored.
func TestKillerEvaluatesOnlySelectedObligation(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/app\n\ngo 1.27\n")
	write("ergo.mod", "module app\ntrust go app\n")
	write("a/a.ergo", "test Chosen {\n\tassert true\n}\n\ntest Other {\n\tassert false\n}\n")
	dir := filepath.Join(root, "a")
	_, full, err := evaluatePkg(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(full.Results) != 2 {
		t.Fatalf("the package's obligations: %v; want Chosen and Other", full.Results)
	}
	_, rep, err := evaluatePkg(dir, func(name string) bool { return name == "Chosen" })
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Name != "Chosen" || rep.Results[0].Status != eval.Passed {
		t.Fatalf("with Chosen selected, evaluation ran %v; want Chosen alone, passed", rep.Results)
	}
	if rep.Steps >= full.Steps {
		t.Errorf("the selected evaluation spent %d steps, the whole package %d: an unselected obligation ran", rep.Steps, full.Steps)
	}
	var out strings.Builder
	if code := runKiller(&out, []string{dir}, "Chosen", ""); code != 0 {
		t.Errorf("ergotests -killer Chosen: exit %d, want 0\n%s", code, out.String())
	}
}
