package residue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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

// TestLedgerSharedCommandsMerge catches mutants-shared-cmd-residue-merge-dropped:
// the shared table merges into a ledger beside its own commands, a
// redeclaration is named, and a missing table is an error.
func TestLedgerSharedCommandsMerge(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scripts", "mutants")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string][]string{"residue": {"go", "run", "./scripts/residue"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "commands.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	shared, err := loadSharedCommands(root)
	if err != nil {
		t.Fatal(err)
	}
	merged, redeclared := mergeSharedCommands(map[string][]string{"mine": {"sh", "-c", "true"}}, shared)
	if len(redeclared) != 0 {
		t.Errorf("redeclared = %v; want none", redeclared)
	}
	if got := merged["residue"]; !slices.Equal(got, []string{"go", "run", "./scripts/residue"}) {
		t.Errorf("merged residue = %v; want the shared words", got)
	}
	if got := merged["mine"]; !slices.Equal(got, []string{"sh", "-c", "true"}) {
		t.Errorf("merged mine = %v; want its own words kept", got)
	}
	_, redeclared = mergeSharedCommands(map[string][]string{"residue": {"x"}}, shared)
	if !slices.Equal(redeclared, []string{"residue"}) {
		t.Errorf("redeclared = %v; want [residue]", redeclared)
	}
	if shared, err := loadSharedCommands(t.TempDir()); err != nil || len(shared) != 0 {
		t.Errorf("missing shared table: shared = %v, err = %v; want empty, no error", shared, err)
	}
}
