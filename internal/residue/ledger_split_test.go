package residue

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/scripts/mutants/suitename"
)

type recordingTB struct {
	errors []string
}

func (r *recordingTB) Helper()                              {}
func (r *recordingTB) Error(args ...any)                    { r.errors = append(r.errors, fmt.Sprint(args...)) }
func (r *recordingTB) Errorf(format string, args ...any)    { r.errors = append(r.errors, fmt.Sprintf(format, args...)) }
func (r *recordingTB) Fatal(args ...any)                    { r.errors = append(r.errors, fmt.Sprint(args...)) }
func (r *recordingTB) Fatalf(format string, args ...any)    { r.errors = append(r.errors, fmt.Sprintf(format, args...)) }
func (r *recordingTB) Log(args ...any)                      {}
func (r *recordingTB) Logf(format string, args ...any)      {}

// TestSplitLedgerFilesAndDuplicates checks that residue recognizes
// testdata/mutants/*.json beside testdata/mutants.json and rejects a
// duplicate row id across two files of the same package, naming both files.
// Mutants (internal/residue/testdata/mutants.json):
// residue-split-dir-ignored, residue-split-dup-across-files-allowed.
func TestSplitLedgerFilesAndDuplicates(t *testing.T) {
	if !isLedgerFile("compiler/nb2/emit/testdata/mutants.json") {
		t.Fatal("testdata/mutants.json must be recognized as a ledger file")
	}
	if !isLedgerFile("compiler/nb2/emit/testdata/mutants/agg.json") {
		t.Fatal("testdata/mutants/agg.json must be recognized as a ledger file")
	}
	if isLedgerFile("compiler/nb2/emit/testdata/other.json") {
		t.Fatal("testdata/other.json must not be recognized as a ledger file")
	}
	if got := ledgerPackageDir("compiler/nb2/emit/testdata/mutants/agg.json"); got != filepath.FromSlash("compiler/nb2/emit") {
		t.Fatalf("ledgerPackageDir = %q, want compiler/nb2/emit", got)
	}

	root := t.TempDir()
	pkgDir := filepath.Join(root, "pkg")
	splitDir := filepath.Join(pkgDir, "testdata", "mutants")
	if err := os.MkdirAll(splitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/test\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "p.go"), []byte("package pkg\n\nfunc F() int { return 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "p_test.go"), []byte("package pkg\nimport \"testing\"\nfunc TestF(t *testing.T) {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(splitDir, "a.json")
	fileB := filepath.Join(splitDir, "b.json")
	row := `{"about":"part","mutants":[{"name":"dup-id","origin":"test","file":"pkg/p.go","from":"return 1","to":"return 2","rule":"r","killers":["pkg:TestF"]}]}`
	if err := os.WriteFile(fileA, []byte(row), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte(row), 0o644); err != nil {
		t.Fatal(err)
	}

	var rec recordingTB
	var faults []ledgerFault
	fault := func(path, name, class, file, msg string) {
		faults = append(faults, ledgerFault{key: name, file: file, msg: msg})
	}
	paths := []string{fileB, fileA}
	sortLedgerGroupFiles(paths)
	checkLedgerPackage(&rec, root, paths, suitename.At(root), map[string][]testFile{}, fault)
	if len(faults) != 0 {
		t.Fatalf("unexpected faults: %+v", faults)
	}
	foundDup := false
	for _, msg := range rec.errors {
		if strings.Contains(msg, "dup-id") && strings.Contains(msg, "a.json") && strings.Contains(msg, "b.json") {
			foundDup = true
		}
	}
	if !foundDup {
		t.Fatalf("expected duplicate error naming dup-id, a.json, and b.json; got errors: %v", rec.errors)
	}
}
