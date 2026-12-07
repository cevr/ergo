package residue

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExampleCaseKillerNamesACaseFolder: a killer examples/PROGRAM:case:CASE
// (scripts/mutants runs it as the examples tool's PROGRAM:case:CASE) names a
// test when the program holds the case folder CASE, and no test otherwise.
//
// Mutant (testdata/mutants.json): case-killer-any-case-named.
func TestExampleCaseKillerNamesACaseFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "examples", "qualify", "cases", "infra-memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	for id, named := range map[string]bool{
		"examples/qualify:case:infra-memory": true,
		"examples/qualify:case:nope":         false,
		"examples/qualify:case:":             false,
	} {
		if why := killerMissing(root, id, map[string][]testFile{}); (why == "") != named {
			t.Errorf("killerMissing(%q) = %q; want named %v", id, why, named)
		}
	}
}
