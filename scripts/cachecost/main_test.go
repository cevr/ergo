package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
