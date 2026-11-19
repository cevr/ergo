//go:build linux

package proclimit

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"ergo.local/prototype/internal/testwait"
)

// starterVariable makes this test binary the starter of
// TestProgramDiesWithItsStarter: it starts a program that never ends with
// Start and waits for it.
const starterVariable = "ERGO_PROCLIMIT_STARTER"

// TestProgramDiesWithItsStarter: a program Start starts ends when the
// process that started it dies, however it dies. The starter (this test
// binary, run again) starts a program that never ends and is then killed,
// as a go test -timeout or a killed test kills a test binary; the program
// holds the report pipe, so the pipe's end is the program's. The wait is
// the test's deadline, an event, not a fixed time. Mutant: start sets no
// parent-death signal (Pdeathsig): the program is reparented and runs on
// (a stduihost a lower law test started ran 28 hours, wf10 2026-11-19).
func TestProgramDiesWithItsStarter(t *testing.T) {
	if os.Getenv(starterVariable) != "" {
		cmd := exec.Command("sh", "-c", "echo $$ >&3; exec tail -f /dev/null")
		cmd.ExtraFiles = []*os.File{os.NewFile(3, "report")}
		if err := Start(cmd, DefaultLimit); err != nil {
			t.Fatal(err)
		}
		_ = cmd.Wait()
		return
	}
	report, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()
	starter := exec.Command(os.Args[0], "-test.run=^TestProgramDiesWithItsStarter$", "-test.count=1")
	starter.Env = append(os.Environ(), starterVariable+"=1")
	starter.ExtraFiles = []*os.File{write}
	// Its own process group, which the program joins: the cleanup ends
	// whatever of it is left.
	starter.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := starter.Start(); err != nil {
		t.Fatal(err)
	}
	group := starter.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-group, syscall.SIGKILL) })
	write.Close()
	ended := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(report).ReadString('\n')
		ended <- strings.TrimSpace(line)
		_, _ = io.Copy(io.Discard, report)
		close(ended)
	}()
	var pid string
	select {
	case pid = <-ended:
	case <-testwait.After(t):
		t.Fatal("the starter's program did not start by the test's deadline")
	}
	if pid == "" {
		t.Fatal("the starter's program reported no pid")
	}
	_ = starter.Process.Kill()
	_ = starter.Wait()
	select {
	case <-ended:
	case <-testwait.After(t):
		t.Fatalf("program %s still ran at the test's deadline, after its starter was killed", pid)
	}
}
