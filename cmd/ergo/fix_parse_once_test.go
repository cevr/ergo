package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/internal/stage0front"
)

// TestFixParsesEachFileOnce runs the whole "ergo fix --check" command in
// process on a module where one leaf package is imported by every other
// package, at two sizes, and reads the work counter files_parsed. Each
// folder's check loads the program of that folder, which reaches the
// leaf: the base parsed every file of every package a folder reaches, so
// the leaf was parsed once per folder that imports it, again in each
// check mode. A run must parse a file once while its text is unchanged,
// so files_parsed equals the number of source files the test wrote.
//
// It counts work at small sizes and never times.
func TestFixParsesEachFileOnce(t *testing.T) {
	// The command installs the embedded std before its first check
	// (cmd/ergo/main.go); a test process runs no main, so it does here.
	// Without it std is checked from source, which the suite's type
	// budget refuses.
	stage0front.UseEmbeddedStd(true)
	for _, n := range []int{3, 6} {
		dir := t.TempDir()
		writeFixFan(t, dir, n)
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		t.Setenv("HOME", t.TempDir())

		stage.Reset()
		err := command([]string{"fix", "--check", dir})
		if err != nil {
			t.Fatalf("the premise: fix --check on a clean fan of %d packages = %v", n, err)
		}
		want := ergoSources(t, dir)
		if got := stage.Get(stage.FilesParsed); got != int64(want) {
			t.Fatalf("fix of %d packages parsed %d files, want the %d files written once each", n, got, want)
		}
	}
}

// writeFixFan writes a clean module to dir: the package leaf declares Add,
// and each of n packages imports leaf and calls its Add.
func writeFixFan(t *testing.T, dir string, n int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module example/fan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	leaf := filepath.Join(dir, "leaf")
	if err := os.MkdirAll(leaf, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(leaf, "leaf.ergo"), []byte("func Add(a int, b int) int {\n\ta + b\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		pkg := filepath.Join(dir, fmt.Sprintf("p%d", i))
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			t.Fatal(err)
		}
		src := fmt.Sprintf("import example/fan/leaf\n\nfunc Use%d(v int) int {\n\tleaf.Add(v, v)\n}\n", i)
		if err := os.WriteFile(filepath.Join(pkg, "pkg.ergo"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// ergoSources counts the .ergo files the test wrote under dir.
func ergoSources(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".ergo") {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}
