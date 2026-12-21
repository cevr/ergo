package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

// TestUnknownTargetRefused checks that an unknown target exits 2 (typed refusal,
// never mistaken for exit 1 "unchanged"). Catches mutant
// land-input-gate-changed-unknown-target-ok in scripts/land/testdata/mutants.json.
func TestUnknownTargetRefused(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"-base", "HEAD", "-dir", repoRoot(t), "bogus"}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("unknown target exited %d, want 2 (stderr: %s)", code, errBuf.String())
	}
}

// TestMatchesClosureHandlesDeletedAndTestGoFiles checks that a deleted .go/.s
// file or a _test.go generator file in a closure package directory still
// matches the closure while non-Go files in that directory do not. Catches
// mutant land-input-gate-changed-no-deleted-go in scripts/land/testdata/mutants.json.
func TestMatchesClosureHandlesDeletedAndTestGoFiles(t *testing.T) {
	files := map[string]bool{
		"runtime/v1/files.go": true,
	}
	dirs := map[string]bool{
		"runtime/v1": true,
	}
	got := matchesClosure([]string{
		"runtime/v1/deleted_old.go",
		"runtime/v1/files_gen_test.go",
		"runtime/v1/README.md",
		"docs/unrelated.md",
	}, files, dirs, nil)
	want := []string{
		"runtime/v1/deleted_old.go",
		"runtime/v1/files_gen_test.go",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("matchesClosure = %v, want %v", got, want)
	}
}

// TestLinkedTargetReadsTheGeneratorsInputs checks that the linked target is
// the linked generator's own input list: an existing C source under
// compiler/nativert (a folder go list cannot see), a new .ergo or C source in
// a linked module, a new or deleted .go file in the generator's Go closure,
// one of the linked packages the generator imports and go.mod match; a docs
// change and an unrelated .ergo do not. Catches mutant
// land-mode-derived-ignores-c-sources in scripts/land/testdata/mutants.json.
func TestLinkedTargetReadsTheGeneratorsInputs(t *testing.T) {
	spec := targets["linked"]
	if spec.match == nil {
		t.Fatal("the linked target has no match")
	}
	match, err := spec.match(repoRoot(t))
	if err != nil {
		t.Fatalf("linked match: %v", err)
	}
	var got []string
	for _, rel := range []string{
		"compiler/nativert/ergo_die.c",
		"compiler/nativert/dry-probe.c",
		"compiler/dry-probe.ergo",
		"internal/stage0/check/dry_probe.go",
		"internal/stage0/check/gone.go",
		"go.mod",
		"internal/linked/code/code.go",
		"docs/unrelated.md",
		"examples/dry/main.ergo",
	} {
		if match(rel) {
			got = append(got, rel)
		}
	}
	want := []string{
		"compiler/nativert/ergo_die.c",
		"compiler/nativert/dry-probe.c",
		"compiler/dry-probe.ergo",
		"internal/stage0/check/dry_probe.go",
		"internal/stage0/check/gone.go",
		"go.mod",
		"internal/linked/code/code.go",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("linked target matched %v, want %v", got, want)
	}
}

// TestGoListClosures verifies that goListClosure computes each target's Go
// package closure from go list -deps (including exportgen's parsed packages
// and transitive deps) while excluding unrelated top-level directories. Catches
// mutant land-input-gate-changed-no-golist in scripts/land/testdata/mutants.json.
func TestGoListClosures(t *testing.T) {
	root := repoRoot(t)
	bodiesFiles, bodiesDirs, err := goListClosure(root, targets["bodies"].pkgs)
	if err != nil {
		t.Fatalf("bodies goListClosure: %v", err)
	}
	for _, wantDir := range []string{"scripts/exportgen", "internal/stage0/check", "internal/stage0/syntax", "runtime/v1"} {
		if !bodiesDirs[wantDir] {
			t.Errorf("bodies closure missing dir %s", wantDir)
		}
	}
	if !bodiesFiles["scripts/exportgen/main.go"] {
		t.Errorf("bodies closure missing scripts/exportgen/main.go")
	}
	if len(matchesClosure([]string{"docs/readme.md", "modules/foo/bar.ergo", "compiler/nb2/x.ergo"}, bodiesFiles, bodiesDirs, targets["bodies"].extra)) != 0 {
		t.Errorf("bodies closure falsely matched docs/modules/compiler")
	}

	stdFiles, stdDirs, err := goListClosure(root, targets["stdsnap"].pkgs)
	if err != nil {
		t.Fatalf("stdsnap goListClosure: %v", err)
	}
	for _, wantDir := range []string{"scripts/stdlaws", "internal/stage0front"} {
		if !stdDirs[wantDir] {
			t.Errorf("stdsnap closure missing dir %s", wantDir)
		}
	}
	if len(matchesClosure([]string{"docs/readme.md", "modules/foo/bar.ergo", "compiler/nb2/x.ergo"}, stdFiles, stdDirs, targets["stdsnap"].extra)) != 0 {
		t.Errorf("stdsnap closure falsely matched docs/modules/compiler")
	}

	dodFiles, dodDirs, err := goListClosure(root, targets["dodfloor"].pkgs)
	if err != nil {
		t.Fatalf("dodfloor goListClosure: %v", err)
	}
	for _, wantDir := range []string{"scripts/dodfloor", "scripts/dodfloor/static"} {
		if !dodDirs[wantDir] {
			t.Errorf("dodfloor closure missing dir %s", wantDir)
		}
	}
	if len(matchesClosure([]string{"docs/readme.md", "modules/foo/bar.ergo"}, dodFiles, dodDirs, targets["dodfloor"].extra)) != 0 {
		t.Errorf("dodfloor closure falsely matched docs/modules")
	}
	if len(matchesClosure([]string{"compiler/nb2/x.ergo"}, dodFiles, dodDirs, targets["dodfloor"].extra)) != 1 {
		t.Errorf("dodfloor closure missed compiler/nb2/x.ergo")
	}
}
