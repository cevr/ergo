package residue_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rowInference matches a spec sentence that states row inference.
var rowInference = regexp.MustCompile(`(?i)inferred (error |capability )?rows?|infers each unwritten row|row inference|rows are inferred|is inferred for an unexported|inferred and unbounded`)

// TestExplicitSignatureDocs holds the spec to explicit signatures
// (NORTH_STAR.md, Tiebreaks): no line of docs/spec states row inference,
// since the checker infers no row. Mutant: a spec line that promises
// inference.
func TestExplicitSignatureDocs(t *testing.T) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	specs, err := filepath.Glob(filepath.Join(repo, "docs", "spec", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range specs {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if rowInference.MatchString(line) {
				rel, _ := filepath.Rel(repo, path)
				t.Errorf("%s:%d states row inference, which the checker does not do", rel, i+1)
			}
		}
	}
}
