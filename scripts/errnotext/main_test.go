package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestErrnoTextIsCurrent holds the checked-in errno.ergo to Render over
// this Go's syscall tables, so a text edited by hand and a Go whose texts
// changed are both caught. Mutant errnotext-darwin-table-dropped (the
// darwin table rendered empty) is killed here only: os's law
// ErrnoTextIsGos reads the table of the host it runs on.
func TestErrnoTextIsCurrent(t *testing.T) {
	have, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(out)))
	if err != nil {
		t.Fatal(err)
	}
	want, err := Render(filepath.Join(runtime.GOROOT(), "src", "syscall"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(have, want) {
		t.Fatal("errno.ergo is stale: run go run ./scripts/errnotext")
	}
}
