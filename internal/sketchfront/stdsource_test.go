package sketchfront

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFolderNamedStdIsNotTheStandardLibrary is the repro of the std
// suffix-marker bug: an editor overlay or a schemata spec took any file
// whose absolute path held the std folder's name for a std source, so a
// user's copy at proj/internal/sketch/std/strings/builder.ergo replaced
// std strings. A file is std's only in std's module (std.Module).
func TestFolderNamedStdIsNotTheStandardLibrary(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	stdFile := filepath.Join(root, "internal", "sketch", "std", "strings", "builder.ergo")
	shadow := filepath.Join(root, "cmd", "ergo", "testdata", "packages", "shadow", "cmd", "std", "main.ergo")
	proj := t.TempDir()
	user := filepath.Join(proj, "internal", "sketch", "std", "strings", "builder.ergo")
	if err := os.MkdirAll(filepath.Dir(user), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, ModFile), []byte("module proj\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if rel, ok := stdSource(hostFS{}, stdFile); !ok || rel != "strings/builder.ergo" {
		t.Errorf("std's own strings/builder.ergo: got %q, %v", rel, ok)
	}
	for _, name := range []string{shadow, user} {
		if rel, ok := stdSource(hostFS{}, name); ok {
			t.Errorf("%s is read as std's %s", name, rel)
		}
	}

	if got := (overlayFS{contents: map[string]string{user: "func S() {}\n"}}).stdOverrides(); len(got) != 0 {
		t.Errorf("a user file in a folder named std replaces std: %v", got)
	}
	if got := (overlayFS{contents: map[string]string{stdFile: "func S() {}\n"}}).stdOverrides(); len(got["strings"]) != 1 {
		t.Errorf("std's own strings/builder.ergo is not an override: %v", got)
	}

	p := &program{root: &loadedPackage{}}
	if p.holds(shadow) || p.holds(user) {
		t.Error("a schemata build reads a file of a folder named std as a std file")
	}
	if !p.holds(stdFile) {
		t.Error("a schemata build does not read std's own file")
	}
}
