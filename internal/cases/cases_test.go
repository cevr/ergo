package cases

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestCaseSubprocessInOwnGroupIsStopped: a case's child that leaves the
// case's process group (setsid, or a Go program's Setpgid) is stopped with
// the case, both when the case hangs and its timeout stops the leader and
// when the case exits non-zero first, leaving the child reparented.
//
// Why a Go test: internal/cases is the Go case runner itself; a case cannot
// observe the runner's cleanup of its own process tree.
//
// Mutant: stopGroup kills only -process.Pid (cases-own-group-child-survives).
func TestCaseSubprocessInOwnGroupIsStopped(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("reads /proc to see a child that left the case's group")
	}
	if _, err := os.Stat("/usr/bin/setsid"); err != nil {
		t.Skip("no /usr/bin/setsid on this host")
	}
	for _, row := range []struct {
		name         string
		timeout      time.Duration
		last         string // the case's own last line
		wantStatus   int
		wantTimedOut bool
	}{
		// The timeout is short on purpose: the case and its child sleep 60
		// s, so only the runner can end them first.
		{"timeout", 10 * time.Second, "sleep 60\n", -1, true},
		{"exit", 0, "exit 3\n", 3, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			marks := t.TempDir()
			pidFile := filepath.Join(marks, "child.pid")
			ticks := filepath.Join(marks, "ticks")
			script := filepath.Join(marks, "program")
			body := "#!/bin/sh\n" + ownGroupChild() + row.last
			if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
			c := &Case{Name: row.name, Dir: marks, Env: []string{"PIDFILE=" + pidFile, "TICKS=" + ticks}}
			o, f := NewLive().Exec(c, []string{script}, Options{Timeout: row.timeout})
			if f != nil {
				t.Fatalf("%s", f.What)
			}
			if o.TimedOut != row.wantTimedOut || o.Status != row.wantStatus {
				t.Fatalf("outcome timed out %v, status %d; want timed out %v, status %d", o.TimedOut, o.Status, row.wantTimedOut, row.wantStatus)
			}
			data, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatalf("the case's own-group child never wrote its pid: %v", err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			if !killed(pid) {
				// The child is this test's own; it dies even when the case
				// runner left it.
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
				}
				t.Fatalf("the case's own-group child %d still runs after the case stopped, with no SIGKILL pending", pid)
			}
		})
	}
}

// ownGroupChild starts a ticker in a session of its own (setsid leaves the
// case's process group), records its pid and waits until it ticked once and
// wrote its pid: a slow host only lengthens that wait. The ticker ends by
// itself 60 s after it started, so a runner that fails to stop it cannot
// leak it for long.
func ownGroupChild() string {
	return "/usr/bin/setsid sh -c 'echo $$ > \"$PIDFILE\"; end=$(( $(date +%s) + 60 )); while [ \"$(date +%s)\" -lt \"$end\" ]; do echo tick >> \"$TICKS\"; sleep 0.05; done' &\n" +
		"until [ -s \"$PIDFILE\" ] && [ -s \"$TICKS\" ]; do sleep 0.01; done\n"
}

// killed reports a process that is gone (no such process, or a zombie) or
// has SIGKILL pending: kill(2) has returned, so the signal is queued even
// when the process has not yet run to its exit. The test runs on Linux, so
// signal 9 is SIGKILL's bit in SigPnd and ShdPnd.
func killed(pid int) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/status")
	if err != nil {
		return true
	}
	const sigkillBit = 1 << (9 - 1)
	for _, line := range strings.Split(string(data), "\n") {
		key, value, _ := strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		switch key {
		case "State":
			if strings.HasPrefix(value, "Z") || strings.HasPrefix(value, "X") {
				return true
			}
		case "SigPnd", "ShdPnd":
			if mask, err := strconv.ParseUint(value, 16, 64); err == nil && mask&sigkillBit != 0 {
				return true
			}
		}
	}
	return false
}
