package main

import (
	"bytes"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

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
