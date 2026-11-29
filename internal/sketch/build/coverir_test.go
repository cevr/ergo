package build_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/build"
)

// TestCoverCopyRenamesTheIR makes the coverage copy of a module whose
// package has typed IR and checks that the IR names the copy's packages,
// as its Go files do: the patched compile refused std/exec and std/os
// under scripts/mutants -all ("the package does not import
// ergo.local/program/std/option"), the smallest repro of that bug.
// Mutant: cover-ir-path-kept (testdata/mutants.json).
func TestCoverCopyRenamesTheIR(t *testing.T) {
	module := t.TempDir()
	writeFiles(t, module, map[string]string{
		"go.mod":                 "module ergo.local/program\n\ngo 1.22\n",
		"shared/shared.go":       "package shared\n\ntype XergoFlat struct{}\n",
		"std/os/os.go":           "package os\n\nimport \"ergo.local/program/shared\"\n\nvar _ shared.XergoFlat\n",
		"std/os/" + build.IRFile: `{"imports":["ergo.local/program/shared"],"types":["ergo.local/program/shared.XergoFlat"]}`,
	})
	dir, importPath, err := build.CoverCopy(t.TempDir(), module)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "std", "os", build.IRFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "ergo.local/program/") || !strings.Contains(string(data), `"`+importPath+`/shared.XergoFlat"`) {
		t.Fatalf("the copy's IR names the emitted module, not %s:\n%s", importPath, data)
	}
}
