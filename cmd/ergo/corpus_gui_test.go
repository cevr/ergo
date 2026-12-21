package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// The helpers of the GUI corpus programs' agreement properties
// (examples/stars-gui, editor-gui, draw-gui): each links its
// program with `ergo build`, links its hand Go control from
// testdata/<program>/control with the emitted module's go line, and runs
// both, each under proclimit's kernel memory bound, waiting for the exit.

// buildCorpusControl links testdata/<name>/control in a module with the go
// line of the program's emitted module in work, so one toolchain compiles
// both.
func buildCorpusControl(t *testing.T, work, name string) string {
	t.Helper()
	mod, err := os.ReadFile(filepath.Join(work, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goLine := regexp.MustCompile(`(?m)^go [0-9.]+$`).Find(mod)
	if goLine == nil {
		t.Fatalf("the emitted go.mod has no go line:\n%s", mod)
	}
	src, err := os.ReadFile(filepath.Join("testdata", name, "control", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "go.mod"), "module control\n\n"+string(goLine)+"\n")
	writeFile(t, filepath.Join(dir, "main.go"), string(src))
	bin := filepath.Join(dir, "control")
	command := exec.Command("go", "build", "-o", bin, ".")
	command.Dir = dir
	var out bytes.Buffer
	command.Stdout, command.Stderr = &out, &out
	if err := proclimit.Run(command, 4<<30); err != nil {
		t.Fatalf("go build of the %s control: %v\n%s", name, err, out.Bytes())
	}
	return bin
}
