package toolchain

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// BoundsValuesExact reports whether the programs the Go at goroot builds
// report the value of a bounds panic exactly, so tests can compare the
// message of such a panic between two lowerings byte for byte.
//
// Stock Go (go1.27.4 and master before the fix) does not on arm64, ppc64,
// riscv64 and s390x: when the index is a constant outside 0..31 and the
// length is in a register, cmd/compile's LoweredPanicBoundsCR moves the
// constant into a register but does not set xIsReg, so the runtime prints
// the register's number ("[1]" for "[-3]"; golang/go#83150). Ergo's
// patched compile carries the fix (toolchain/ir/hooks, GOBOUNDS) and is
// exact by that patch, not by a probe: a patch that loses the fix makes
// the exact comparisons fail on those targets (mutant gobounds-fix-dropped).
// Any other Go is probed: a two-line program is built and run with run,
// which bounds it, and its two panic messages are compared with the right
// ones. So a Go release with the fix is exact on every target.
//
// The probe builds Go because the question is the machine code of the
// compile at goroot; no in-process check reaches it. It builds in a new
// temporary directory, with no -trimpath, so the go command's cache cannot
// hand it an object another compile wrote.
func BoundsValuesExact(goroot string, run func(*exec.Cmd) error) (bool, error) {
	compile := filepath.Join(goroot, "pkg", "tool", hostTools(), "compile"+exe())
	help, _ := exec.Command(compile, "-h").CombinedOutput()
	if bytes.Contains(help, []byte("-ergoir")) {
		return true, nil
	}
	dir, err := os.MkdirTemp("", "ergo-boundsprobe-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(boundsProbe), 0o644); err != nil {
		return false, err
	}
	bin := filepath.Join(dir, "probe"+exe())
	build := exec.Command(filepath.Join(goroot, "bin", "go"+exe()), "build", "-o", bin, "main.go")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOROOT="+goroot, "GOTOOLCHAIN=local", "GOWORK=off", "GOFLAGS=", "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		return false, fmt.Errorf("build the bounds probe with %s: %v\n%s", goroot, err, out)
	}
	var out bytes.Buffer
	probe := exec.Command(bin)
	probe.Stdout, probe.Stderr = &out, &out
	if err := run(probe); err != nil {
		return false, fmt.Errorf("run the bounds probe built with %s: %v\n%s", goroot, err, out.String())
	}
	got := out.String()
	switch {
	case got == boundsProbeRight:
		return true, nil
	case strings.Count(got, "index out of range [") == 2:
		return false, nil
	}
	return false, fmt.Errorf("the bounds probe built with %s printed %q, not two bounds panics", goroot, got)
}

// boundsProbe panics with a constant index below 0 and one above 31,
// each with the length in a register (LoweredPanicBoundsCR).
const boundsProbe = `package main

import "fmt"

var s = make([]int, 8)

func at(i, c int) int { return s[i-c] } // inlined: i-c folds to -3

//go:noinline
func neg() int { return at(-1, 2) }

//go:noinline
func big() int { return s[40] }

func try(f func() int) {
	defer func() { fmt.Println(recover()) }()
	f()
}

func main() {
	try(neg)
	try(big)
}
`

// boundsProbeRight is what boundsProbe prints when the values are right.
const boundsProbeRight = "runtime error: index out of range [-3]\nruntime error: index out of range [40] with length 8\n"
