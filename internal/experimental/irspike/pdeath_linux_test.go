//go:build linux

package irspike

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// pdeathVariable carries the middle role of
// TestExecBoundedKillsChildOnParentExit into the process it starts again,
// and pdeathPidFile names the file that process writes its child's pid to.
const (
	pdeathVariable  = "ERGO_IRSPIKE_PDEATH_PROBE"
	pdeathPidFile   = "ERGO_IRSPIKE_PDEATH_PIDFILE"
	pdeathMiddle    = "middle"
	pdeathChildTime = "86400" // the child's own end, far past any test deadline
)

// sysPidfdOpen is pidfd_open(2), the same number on amd64 and arm64.
const sysPidfdOpen = 434

// TestExecBoundedKillsChildOnParentExit holds boundedSysProcAttr to its
// rule: a program started with it dies (SIGKILL) when the thread that
// started it ends, so a killed or timed-out shard leaves nothing running
// on the host. The middle process starts a child that only a signal can
// end, writes its pid, and ends; the test then waits for that child to
// exit, bounded by the test's own deadline (internal/testwait), and names
// the wait a leak when it is not over by then. The killer of mutant
// irspike-execbounded-drops-pdeathsig.
func TestExecBoundedKillsChildOnParentExit(t *testing.T) {
	if os.Getenv(pdeathVariable) == pdeathMiddle {
		pdeathMiddleProcess(t)
		return
	}
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := exec.Command(os.Args[0], "-test.run=^TestExecBoundedKillsChildOnParentExit$")
	cmd.Env = append(os.Environ(), pdeathVariable+"="+pdeathMiddle, pdeathPidFile+"="+pidFile)
	cmd.SysProcAttr = boundedSysProcAttr()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("the middle process that starts the child: %v\n%s", err, stderr.String())
	}
	data, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read the child's pid: %v\n%s", err, stderr.String())
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		t.Fatalf("the middle process wrote no child pid: %q", data)
	}
	fd, running, err := pdeathPidfd(pid)
	if err != nil {
		t.Fatal(err)
	}
	if !running {
		return // the child was already killed: the middle process ended
	}
	defer syscall.Close(fd)
	var pollErr error
	ended := testwait.Until(t, func() bool {
		ended, err := pdeathEnded(fd)
		if err != nil && pollErr == nil {
			pollErr = err
		}
		return ended
	})
	if pollErr != nil {
		t.Fatal(pollErr)
	}
	if ended {
		return
	}
	syscall.Kill(-pid, syscall.SIGKILL)
	syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("child %d still runs after the process that started it ended: boundedSysProcAttr carries no death signal, so a shard's programs outlive it", pid)
}

// pdeathMiddleProcess is the middle process: it starts the child on a
// locked thread, writes the child's pid for the test, and ends. Its own end
// ends the thread that started the child, and the child's death signal
// follows it.
func pdeathMiddleProcess(t *testing.T) {
	t.Helper()
	pidFile := os.Getenv(pdeathPidFile)
	if pidFile == "" {
		t.Fatal("the middle process has no pid file")
	}
	cmd := exec.Command("sleep", pdeathChildTime)
	cmd.SysProcAttr = boundedSysProcAttr()
	// The death signal follows the thread that starts the child; hold the
	// goroutine on that thread, and let the process's end end it.
	runtime.LockOSThread()
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the child: %v", err)
	}
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600); err != nil {
		t.Fatalf("write the child's pid: %v", err)
	}
	// The child is never waited: this test is the child's death, and this
	// process's end sends it.
}

// pdeathPidfd opens a pidfd of pid. running is false when pid has already
// ended (pidfd_open fails with ESRCH), since the test's question is the
// child's death.
func pdeathPidfd(pid int) (fd int, running bool, err error) {
	ofd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	switch {
	case errno == syscall.ESRCH:
		return -1, false, nil
	case errno != 0:
		return -1, false, fmt.Errorf("pidfd_open %d: %w", pid, errno)
	}
	return int(ofd), true, nil
}

// pdeathEnded reports whether fd (a pidfd: readable once the process
// exits, a zombie included) is readable now.
func pdeathEnded(fd int) (bool, error) {
	var set syscall.FdSet
	set.Bits[fd/64] |= int64(1) << (uint(fd) % 64)
	none := syscall.Timeval{}
	n, err := syscall.Select(fd+1, &set, nil, nil, &none)
	if err == syscall.EINTR {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("select the child's pidfd: %w", err)
	}
	return n > 0, nil
}
