package main

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/build"
	"ergo.local/prototype/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCeilingHoldsAfterAWrite is the acceptance of the byte cap on a
// fixture store (STORE-EVICTION item 5): a root of 12 GiB (sparse files,
// apparent bytes as du -sb counts them; no disk is spent) is over the
// machine ceiling, and after one write reported to the store's ledger, as
// every writer reports, -ceiling passes: the eviction ran by itself, at
// the default cap. Mutant default-cap-over-ceiling.
func TestCeilingHoldsAfterAWrite(t *testing.T) {
	root := t.TempDir()
	t.Setenv(build.RootVariable, root)
	t.Setenv(store.CapVariable, "")
	for i := range 4 {
		f, err := os.Create(filepath.Join(mkdir(t, root, "go", "blobs"), fmt.Sprintf("b%d", i)))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(3 << 30); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if err := os.WriteFile(filepath.Join(mkdir(t, root, "laws", "v1", "ab"), "v"), []byte("proved"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"-ceiling"}); code != 1 {
		t.Fatalf("a 12 GiB root passes -ceiling (exit %d)", code)
	}
	store.Wrote(root, 1)
	if code := run([]string{"-ceiling"}); code != 0 {
		t.Fatalf("after a write the root is still over the ceiling (exit %d)", code)
	}
	if _, err := os.Stat(filepath.Join(root, "laws", "v1", "ab", "v")); err != nil {
		t.Fatalf("the eviction took a proof: %v", err)
	}
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestClassesCoverTheRoot: every top-level entry of a cache root is one
// class, and a class holds at least the bytes of the files under it.
func TestClassesCoverTheRoot(t *testing.T) {
	root := t.TempDir()
	files := map[string]int{"go/a/x": 3000, "go/b": 5000, "modules/m": 70000, "trim.txt": 12}
	want := map[string]uint64{}
	for name, size := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		top, _, _ := strings.Cut(name, "/")
		want[top] += uint64(size)
	}
	classes, err := measure(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) != len(want) {
		t.Fatalf("classes %v, want one each of %v", classes, want)
	}
	for _, c := range classes {
		if w, ok := want[c.name]; !ok || c.bytes < w {
			t.Errorf("class %s: %d bytes, want at least %d (known %t)", c.name, c.bytes, w, ok)
		}
	}
}
