package lower

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// hangVariable makes this test binary run TestHungProgramIsNamed's hung
// program: a program that never ends, under runProgram.
const hangVariable = "ERGO_LOWER_HANG"

// TestHungProgramIsNamed: a program a test runs that is still running at
// the test's deadline is killed with its process group, and the test fails
// naming it, before go test's -timeout stops the binary (runWatched). The
// inner run is this test binary again, with a -timeout of its own, running
// tail -f /dev/null under runProgram; the outer waits for it to exit.
// Mutant: runWatched has no watchdog: the inner binary ends by go test's
// timeout panic, which names no program, and the program is left to its
// parent-death signal (a stduihost a law test started ran 28 hours, wf10
// 2026-11-19).
//
// It runs a program because the question is what happens to a running
// child at the deadline, which only a running child shows.
func TestHungProgramIsNamed(t *testing.T) {
	needsBuild(t)
	if os.Getenv(hangVariable) != "" {
		runExeArgs(t, "tail", "-f", "/dev/null")
		return
	}
	inner := exec.Command(os.Args[0], "-test.run=^TestHungProgramIsNamed$", "-test.count=1", "-test.timeout=30s")
	inner.Env = append(os.Environ(), hangVariable+"=1")
	var out bytes.Buffer
	inner.Stdout, inner.Stderr = &out, &out
	inner.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := inner.Start(); err != nil {
		t.Fatal(err)
	}
	group := inner.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
	_ = inner.Wait()
	if !strings.Contains(out.String(), `still ran at the test's deadline`) || !strings.Contains(out.String(), "/dev/null") {
		t.Fatalf("the inner test did not name its hung program at its deadline:\n%s", firstLines(out.String(), 30))
	}
}
