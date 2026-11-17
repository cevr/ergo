package toolchain

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"ergo.local/prototype/internal/proclimit"
)

// boundsMisreported are the targets on which stock Go misreports the value
// of a bounds panic whose index is a constant outside 0..31
// (golang/go#83150): the four whose LoweredPanicBoundsCR omits xIsReg.
var boundsMisreported = map[string]bool{"arm64": true, "ppc64": true, "ppc64le": true, "riscv64": true, "s390x": true}

// TestBoundsValuesExact: the stock release (the go command on PATH) reports
// the value of a bounds panic exactly on every target but the four of
// golang/go#83150. Mutant tc-bounds-probe-never-exact (a right probe read
// as a misreport) loosens the agreement tests' panic comparison on every
// target. When the pinned release carries the fix, this test fails on those
// targets: drop the four fix hunks (toolchain/ir/hooks, GOBOUNDS) and this
// target list.
//
// It builds Go because the question is the machine code a compile writes
// for a bounds check; no in-process check reaches it.
func TestBoundsValuesExact(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatalf("go env GOROOT: %v", err)
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	exact, err := BoundsValuesExact(strings.TrimSpace(string(out)), func(cmd *exec.Cmd) error { return proclimit.Run(cmd, limit) })
	if err != nil {
		t.Fatal(err)
	}
	if want := !boundsMisreported[runtime.GOARCH]; exact != want {
		t.Errorf("the Go on PATH reports bounds-panic values exactly on %s: %v, want %v (golang/go#83150)", runtime.GOARCH, exact, want)
	}
}
