package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLibraryLicencesItsOwnGoBody is LF2m (types.md Laws 14): ergo test of
// a library's package whose top-level rewrite law calls the module's own
// Go body builds that body's driver with the go command and validates the
// law in ergo.laws. A library's ledger write resolves no toolchain of its
// own (stage0front.HasMain; GATE-CORE-COST), so without the licence run's
// own request to the go command the law's run is skipped, and a skipped
// licence is no verdict (AC10) and fails the test: the library's obligation
// is dropped exactly where the toolchain is.
//
// It runs the CLI because the wiring under test is the ledger write's
// toolchain, which no in-process stand-in reaches; and it builds Go
// because the licence run calls the compiled body through its driver
// (there is no in-process implementation of a module's own Go body).
//
// Mutants: ledger-library-go-body-toolchain-dropped (a library resolves no
// go command for its licence run's driver: the law is skipped and the test
// fails).
func TestLibraryLicencesItsOwnGoBody(t *testing.T) {
	needsBuild(t)
	binary := buildTestCLI(t)
	dir := t.TempDir()
	pkg := filepath.Join(dir, "sum")
	if err := os.Mkdir(pkg, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"ergo.mod":   "module example.com/lib\n",
		"go.mod":     "module example.com/lib\n\ngo 1.27\n",
		"sum/sum.go": "package sum\n\nfunc Add(a, b int) int { return a + b }\n",
		"sum/sum.ergo": "extern go example.com/lib/sum.Add func add(a int, b int) int\n\n" +
			"func AddRef(a int, b int) int { a + b }\n\n" +
			"law AddIsRef(a int, b int) { AddRef(a, b) } == { add(a, b) }\n",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stdout, stderr, code := runTestCLIDir(t, binary, dir, "", "test", pkg)
	if code != 0 || !strings.Contains(string(stdout), "PASS (") || !strings.Contains(string(stderr), "licence law AddIsRef: validated") {
		t.Fatalf("ergo test of the library: exit %d, want 0 and a validated licence\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	ledger, err := os.ReadFile(filepath.Join(dir, "ergo.laws"))
	if err != nil || !strings.Contains(string(ledger), ".AddIsRef validated by eval ") {
		t.Fatalf("ergo.laws:\n%s\n%v\nwant law example.com/lib.sum.AddIsRef validated by eval: the killed law's Go body runs in the licence run", ledger, err)
	}
}
