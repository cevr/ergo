//go:build linux

package opcount

// A program's peak resident set is not wait4's Maxrss. At each exec the
// kernel records the peak of the memory image it replaces
// (setmax_mm_hiwater_rss in exec_mmap), so a program spawned from a 20 MiB
// Go process reports that process's peak even when it is a 52 KB binary
// that never used more than 2 MiB (the 2026-12-09 oom table printed
// 20,295,680 bytes on both sides of its program-peak row). VmHWM is the
// new image's own peak, but it is gone once the process dies, so Count
// reads it at the stop the kernel makes just before the process exits
// (PTRACE_EVENT_EXIT).
//
// Count starts the program the way proclimit.Start does, through a re-exec
// of the caller's binary: the helper raises its own oom_score_adj, sets its
// own RLIMIT_DATA, and execs the program. It then calls PTRACE_TRACEME, so
// the program is stopped at its own exec and the tracer (Count's locked
// thread, which forked the helper) can set PTRACE_O_TRACEEXIT before the
// program's first instruction runs. A host that refuses ptrace still runs
// the program, bounded, and reports no peak (the helper's stageNoTrace
// report), rather than a contaminated number.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/cevr/ergo/internal/proclimit"
)

// peakHelperMarker is argv[1] of the bound helper: the caller's binary, run
// again as /proc/self/exe, which bounds itself, traces the program from its
// exec, and execs it.
const peakHelperMarker = "-ergo-opcount-peak-exec"

// The helper's report stages: the step that failed (or that tracing is
// unavailable), then an errno.
const (
	stageScore   = 's'
	stageLimit   = 'l'
	stageExec    = 'e'
	stageNoTrace = 'n'
)

// ptrace requests and options (linux/ptrace.h).
const (
	ptraceTraceMe    = 0
	ptraceCont       = 7
	ptraceDetach     = 17
	ptraceSetOptions = 0x4200
	ptraceOExit      = 0x40 // PTRACE_O_TRACEEXIT
	ptraceEventExit  = 6    // PTRACE_EVENT_EXIT
)

// init is the bound helper. Every binary that imports opcount links it, so
// /proc/self/exe reaches it in each. It runs before main and TestMain; a
// binary not started as the helper only compares one argument.
func init() {
	if len(os.Args) > 5 && os.Args[1] == peakHelperMarker {
		peakExec(os.Args[2], os.Args[3], os.Args[4], os.Args[5:])
	}
}

// peakExec is the helper's body: raise the score, set the limit, ask to be
// traced from the program's exec, then exec the program, and report the step
// that fails on fd, then exit. It never returns.
func peakExec(limitArg, fdArg, path string, argv []string) {
	fd, err := strconv.Atoi(fdArg)
	if err != nil {
		os.Exit(127)
	}
	syscall.CloseOnExec(fd)
	fail := func(stage byte, err error) {
		var errno syscall.Errno
		if !errors.As(err, &errno) {
			errno = syscall.EINVAL
		}
		var b [5]byte
		b[0] = stage
		binary.LittleEndian.PutUint32(b[1:], uint32(errno))
		_, _ = syscall.Write(fd, b[:])
		os.Exit(127)
	}
	limit, err := strconv.ParseUint(limitArg, 10, 64)
	if err != nil {
		fail(stageLimit, syscall.EINVAL)
	}
	// A read-only /proc (a sandbox that mounts everything read-only, as the
	// closure sweep does) leaves the score as it is; the memory limit,
	// which needs no /proc, still holds.
	if err := writeOOMScore(proclimit.OOMScore); err != nil && !errors.Is(err, syscall.EROFS) {
		fail(stageScore, err)
	}
	if limit != 0 {
		if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: limit, Max: limit}); err != nil {
			fail(stageLimit, err)
		}
	}
	// PTRACE_TRACEME overrides errno only: the tracer is the process's
	// parent, the thread Count locked before it started the helper.
	if _, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, ptraceTraceMe, 0, 0, 0, 0, 0); errno != 0 {
		// No trace: the program still runs under the bound; it just has no
		// measured peak, and Count must not wait for an exec stop.
		var b [5]byte
		b[0] = stageNoTrace
		binary.LittleEndian.PutUint32(b[1:], uint32(errno))
		_, _ = syscall.Write(fd, b[:])
	}
	fail(stageExec, syscall.Exec(path, argv, os.Environ()))
}

// writeOOMScore raises the helper's own oom_score_adj with system calls,
// not package os, whose test log would make the file an input of Go's test
// cache: a /proc file is new on each run, so a test that started a program
// through it would never be cached.
func writeOOMScore(score int) error {
	const path = "/proc/self/oom_score_adj"
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer syscall.Close(fd)
	if _, err := syscall.Write(fd, []byte(strconv.Itoa(score))); err != nil {
		return &os.PathError{Op: "write", Path: path, Err: err}
	}
	return nil
}

// startTraced starts cmd the way proclimit.Start does: through the bound
// helper, which sets OOMScore and the limit (0: none) before the program's
// first instruction, then execs the program. It answers whether the program
// is stopped at its own exec, ready for tracePeak; false, with no error, is
// a host that refused ptrace (the program still runs, bounded).
func startTraced(cmd *exec.Cmd, limit uint64) (traced bool, err error) {
	if cmd.Err != nil {
		return false, cmd.Err
	}
	report, write, err := os.Pipe()
	if err != nil {
		return false, err
	}
	defer report.Close()
	path, args, extra := cmd.Path, cmd.Args, cmd.ExtraFiles
	fd := 3 + len(extra)
	cmd.Path = "/proc/self/exe"
	cmd.Args = append([]string{args[0], peakHelperMarker, strconv.FormatUint(limit, 10), strconv.Itoa(fd), path}, args...)
	cmd.ExtraFiles = append(extra[:len(extra):len(extra)], write)
	err = cmd.Start()
	cmd.Path, cmd.Args, cmd.ExtraFiles = path, args, extra
	write.Close()
	if err != nil {
		return false, err
	}
	var failed [5]byte
	n, err := io.ReadFull(report, failed[:])
	switch {
	case n == 0 && err == io.EOF:
		// The exec closed the pipe: the program runs (or is stopped at its
		// exec), bounded.
		return true, nil
	case err != nil:
		_ = cmd.Wait()
		return false, fmt.Errorf("read the bound helper's report: %w", err)
	}
	// The helper reported the step that failed (or that it could not be
	// traced) and exited 127.
	_ = cmd.Wait()
	errno := syscall.Errno(binary.LittleEndian.Uint32(failed[1:]))
	switch failed[0] {
	case stageNoTrace:
		return false, nil
	case stageScore:
		return false, fmt.Errorf("raise oom_score_adj: %w", errno)
	case stageLimit:
		return false, fmt.Errorf("setrlimit(RLIMIT_DATA, %s): %w", proclimit.Format(limit), errno)
	case stageExec:
		return false, &os.PathError{Op: "fork/exec", Path: path, Err: errno}
	}
	return false, fmt.Errorf("the bound helper reported %q", failed[:])
}

// tracePeak continues a program stopped at its exec (startTraced), and
// answers its peak resident set in KiB, read from VmHWM at the stop the
// kernel makes just before the process exits. It answers 0, false when the
// peak cannot be read (the process was never stopped, or the kernel did not
// make the exit stop); Count then reports no peak rather than wait4's
// Maxrss, which still carries the peak of the pre-exec image.
func tracePeak(cmd *exec.Cmd) (peakKiB int64, ok bool) {
	pid := cmd.Process.Pid
	var ws syscall.WaitStatus
	var ru syscall.Rusage
	if _, err := syscall.Wait4(pid, &ws, 0, &ru); err != nil || !ws.Stopped() || ws.StopSignal() != syscall.SIGTRAP {
		if ws.Stopped() {
			detach(pid)
		}
		return 0, false
	}
	if _, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, ptraceSetOptions, uintptr(pid), 0, ptraceOExit, 0, 0); errno != 0 {
		detach(pid)
		return 0, false
	}
	if errno := ptraceContPid(pid, 0); errno != 0 {
		detach(pid)
		return 0, false
	}
	for {
		_, err := syscall.Wait4(pid, &ws, 0, &ru)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return 0, false
		}
		switch {
		case ws.Exited() || ws.Signaled():
			// No exit stop arrived; the process is reaped and has no peak
			// to read. (cmd.Wait then reports no child; a trace that
			// stops being reported is already a broken run.)
			return 0, false
		case !ws.Stopped():
			continue
		case ws.TrapCause() == ptraceEventExit:
			peak := readPeak(pid)
			detach(pid)
			return peak, peak > 0
		}
		sig := int(ws.StopSignal())
		if sig == int(syscall.SIGTRAP) && ws.TrapCause() == 0 {
			// A later exec's stop (PTRACE_TRACEME stays on across execs):
			// continue without delivering a SIGTRAP the program did not get.
			sig = 0
		}
		switch syscall.Signal(sig) {
		case syscall.SIGSTOP, syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU:
			// A group stop continues without delivering the stop again.
			sig = 0
		}
		if errno := ptraceContPid(pid, sig); errno != 0 {
			detach(pid)
			return 0, false
		}
	}
}

// detach resumes a traced process and ends the trace; if it cannot (it is
// gone), the process is killed so a later wait does not block on it.
func detach(pid int) {
	if _, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, ptraceDetach, uintptr(pid), 0, 0, 0, 0); errno != 0 {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// ptraceContPid continues a stopped tracee, delivering sig (0: none).
func ptraceContPid(pid, sig int) syscall.Errno {
	_, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, ptraceCont, uintptr(pid), 0, uintptr(sig), 0, 0)
	return errno
}

// readPeak reads VmHWM (KiB) from a live process's /proc/<pid>/status with
// system calls, for the same test-cache reason as writeOOMScore.
func readPeak(pid int) int64 {
	path := "/proc/" + strconv.Itoa(pid) + "/status"
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0
	}
	defer syscall.Close(fd)
	var buf [16 << 10]byte
	n, _ := syscall.Read(fd, buf[:])
	for _, line := range strings.Split(string(buf[:n]), "\n") {
		if !strings.HasPrefix(line, "VmHWM:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0
		}
		peak, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || peak <= 0 {
			return 0
		}
		return peak
	}
	return 0
}
