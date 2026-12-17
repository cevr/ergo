package kernelprobe_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// TestAtlasHostsItsWorker runs two Luau cells through Atlas's own host:
// atlas kernel-cell starts the real worker (atlas-kernel) as its child,
// binds the hosted kernel port over the worker process, and runs the cells
// in one session, so the second reads the global the first set. It builds
// Go because the worker is a cgo Luau VM in another process and Atlas is a
// binary that starts it; no in-process check reaches that boundary (the
// host's laws run on the in-process link, kernel/host). Each program runs
// under the memory bound runBounded computes, and a watchdog at the test's
// deadline kills a hung atlas and names the hang.
func TestAtlasHostsItsWorker(t *testing.T) {
	needsBuild(t)
	out := runKernelCell(t, t.TempDir(), "x = 41", "return x + 1")
	if want := "cell c2: completed 42"; !strings.Contains(out+"\n", want+"\n") {
		t.Fatalf("atlas kernel-cell printed no line %q:\n%s", want, out)
	}
}

// TestAtlasCellCallsATool runs a Luau cell that calls Atlas's read tool
// through Atlas's own host: the real worker sends the call out of its
// process, the host asks the call host atlas kernel-cell binds (Atlas's
// tools, on the working directory), and the cell returns the tool's
// answer. It builds Go because the call crosses the worker's process
// boundary from a cgo Luau VM to a binary's tools; the host's laws
// (kernel/host) answer calls on the in-process link and a scripted call
// host, so no Ergo test reaches the Luau call surface or the binding. It
// catches a call host that passes the call's arguments as text, not JSON.
func TestAtlasCellCallsATool(t *testing.T) {
	needsBuild(t)
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "note.txt"), []byte("hello from atlas"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runKernelCell(t, home, `return tools.read({path = "note.txt"})`)
	if want := `cell c1: completed "1: hello from atlas"`; !strings.Contains(out+"\n", want+"\n") {
		t.Fatalf("atlas kernel-cell printed no line %q:\n%s", want, out)
	}
}

// TestAtlasCutsAWaitingCell runs a Luau cell whose call outlives its
// waiting clock through Atlas's own host: the cell reads a named pipe no
// one writes, so Atlas's read tool does not answer, under --wait-ms 1. The
// host cuts the cell, the real worker answers the cut, and atlas prints the
// cut with the call pending as its handle; once that line is out the test
// opens the pipe's other end, so the read ends (its answer reaches no
// cell) and atlas exits 1, the cell not completed; the test waits for that
// exit. It builds Go because the cut crosses the worker's process boundary
// (the cgo Luau VM hears it on its own reader) and the call is a binary's
// tool blocked in the operating system; the host's laws (WaitClockCutsOnce,
// UnansweredCutKills, AutomationIsKilledNotCut in kernel/host) cut on the
// in-process link under a manual clock, so no Ergo test reaches either. It
// catches a cut that tallies the kept call as interrupted, with no handle.
func TestAtlasCutsAWaitingCell(t *testing.T) {
	needsBuild(t)
	home := t.TempDir()
	pipe := filepath.Join(home, "pipe")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := kernelCellCommand(t, home, []string{"--wait-ms", "1"}, `return tools.read({path = "pipe"})`)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var errs bytes.Buffer
	cmd.Stderr = &errs
	limit, err := boundOf(proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Start(cmd, limit); err != nil {
		t.Fatalf("atlas: %v", err)
	}
	var hung atomic.Bool
	stop := testwait.AfterFunc(t, func() {
		hung.Store(true)
		_ = cmd.Process.Kill()
	})
	var out strings.Builder
	released := false
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		line := lines.Text()
		out.WriteString(line + "\n")
		if !released && strings.HasPrefix(line, "cell c1: cut ") {
			released = true
			// The open waits for the read tool's open of the pipe; closing
			// it at once ends that read with nothing.
			go func() {
				if f, err := os.OpenFile(pipe, os.O_WRONLY, 0); err == nil {
					_ = f.Close()
				}
			}()
		}
	}
	err = cmd.Wait()
	stop()
	if hung.Load() {
		t.Fatalf("hung: atlas kernel-cell did not end by the test's deadline (killed); it printed:\n%s\nstderr:\n%s", out.String(), errs.String())
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("atlas kernel-cell: want exit 1 (a cell not completed), got %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errs.String())
	}
	if want := "cell c1: cut null (cut: the cell was cut: waiting); read: pending as handle h-c1-"; !strings.Contains(out.String(), want) {
		t.Fatalf("atlas kernel-cell printed no line with %q:\n%s", want, out.String())
	}
}

// TestAtlasRestartsItsWorker runs a session through Atlas's own host whose
// worker the test kills with SIGKILL between cells: cell 1 binds data, a
// store keeps it, cell 2 defines a function, then the test kills the
// worker and sends cell 3 on standard input, which calls the function and
// reads the data. Atlas starts a fresh worker for cell 3 and rebuilds the
// session in it from the store and the cells since, so cell 3 completes
// with 83. It builds Go because the death is a real worker process's,
// killed by the operating system, and its restart is the binary's process
// starter (cmd/atlas); the host's laws (RestartReplaysTheLogSinceStored,
// CleanRestartTellsNoLoss in kernel/host) kill in-process workers, so no
// Ergo test reaches either. It catches a restart that restores the store
// without replaying the cells since it (the function is gone).
func TestAtlasRestartsItsWorker(t *testing.T) {
	needsBuild(t)
	home := t.TempDir()
	worker := builtWorker(t)
	cmd := kernelCellCommand(t, home, nil, "x = 41", ":store", "function f() return x + 1 end", "-")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var errs bytes.Buffer
	cmd.Stderr = &errs
	limit, err := boundOf(proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Start(cmd, limit); err != nil {
		t.Fatalf("atlas: %v", err)
	}
	var hung atomic.Bool
	stop := testwait.AfterFunc(t, func() {
		hung.Store(true)
		_ = cmd.Process.Kill()
	})
	var out strings.Builder
	killed := 0
	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		out.WriteString(lines.Text() + "\n")
		if strings.HasPrefix(lines.Text(), "cell c2: ") && killed == 0 {
			killed = killWorkersOf(t, cmd.Process.Pid, worker)
			if _, err := stdin.Write([]byte("return f() + x\n")); err != nil {
				t.Errorf("atlas's standard input: %v", err)
			}
			_ = stdin.Close()
		}
	}
	err = cmd.Wait()
	stop()
	if hung.Load() {
		t.Fatalf("hung: atlas kernel-cell did not end by the test's deadline (killed); it printed:\n%s\nstderr:\n%s", out.String(), errs.String())
	}
	if killed != 1 {
		t.Fatalf("the test killed %d workers of atlas, want 1:\n%s\nstderr:\n%s", killed, out.String(), errs.String())
	}
	if err != nil {
		t.Fatalf("atlas kernel-cell: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errs.String())
	}
	for _, want := range []string{"cell c1: completed", "\nstored\n", "cell c2: completed", "cell c3: completed 83\n"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("atlas kernel-cell printed no line %q:\n%s\nstderr:\n%s", want, out.String(), errs.String())
		}
	}
}

// killWorkersOf kills with SIGKILL each process whose parent is parent and
// whose program is worker, and gives how many it killed. It does not wait
// for their end: atlas sees it as the end of the worker's output, whether
// before or after it sends the next cell.
func killWorkersOf(t *testing.T, parent int, worker string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(worker); err == nil {
		worker = real
	}
	var pids []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
		if len(fields) < 2 || fields[1] != strconv.Itoa(parent) {
			continue
		}
		exe, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		if err != nil || exe != worker {
			continue
		}
		pids = append(pids, pid)
	}
	for _, pid := range pids {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
			t.Fatalf("kill %d: %v", pid, err)
		}
	}
	return len(pids)
}

// kernelCellCommand is atlas kernel-cell over the built worker in home,
// with opts before codes, its cells, in an environment whose home and
// state are home's.
func kernelCellCommand(t *testing.T, home string, opts []string, codes ...string) *exec.Cmd {
	t.Helper()
	worker := builtWorker(t)
	atlas := builtAtlas(t)
	args := append(append([]string{"kernel-cell", "--worker", worker}, opts...), codes...)
	cmd := exec.Command(atlas, args...)
	cmd.Dir = home
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_STATE_HOME=") || strings.HasPrefix(kv, "GOGC=") || strings.HasPrefix(kv, "GOMEMLIMIT=") {
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "XDG_STATE_HOME="+filepath.Join(home, "state"))
	return cmd
}

// runKernelCell runs atlas kernel-cell over the built worker in home with
// codes as its cells, under the bound runBounded computes and a watchdog
// at the test's deadline, and gives what it printed; a run that fails or
// hangs fails the test with its output.
func runKernelCell(t *testing.T, home string, codes ...string) string {
	t.Helper()
	cmd := kernelCellCommand(t, home, nil, codes...)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	limit, err := boundOf(proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Start(cmd, limit); err != nil {
		t.Fatalf("atlas: %v", err)
	}
	var hung atomic.Bool
	stop := testwait.AfterFunc(t, func() {
		hung.Store(true)
		_ = cmd.Process.Kill()
	})
	err = cmd.Wait()
	stop()
	if hung.Load() {
		t.Fatalf("hung: atlas kernel-cell did not end by the test's deadline (killed); it printed:\n%s\nstderr:\n%s", out.String(), errs.String())
	}
	if err != nil {
		t.Fatalf("atlas kernel-cell: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errs.String())
	}
	return out.String()
}

// builtAtlas is examples/atlas/cmd/atlas built by this checkout's ergo
// (bin/ergo, else built here) into the test's directory, under the bound of
// a build.
func builtAtlas(t *testing.T) string {
	t.Helper()
	bin, err := buildAtlas(t.TempDir())
	if err != nil {
		t.Fatalf("atlas does not build: %v", err)
	}
	return bin
}

// buildAtlas builds atlas (and ergo when bin/ergo is missing) into dir; it
// builds Go because the test runs atlas as the parent of a real worker
// process.
func buildAtlas(dir string) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root := filepath.Join(wd, "..", "..", "..")
	ergo := filepath.Join(root, "bin", "ergo")
	if _, err := os.Stat(ergo); err != nil {
		ergo = filepath.Join(dir, "ergo")
		var log bytes.Buffer
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", ergo, "./cmd/ergo")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = &log, &log
		if err := runBounded(cmd, buildLimit); err != nil {
			return "", fmt.Errorf("go build ./cmd/ergo: %v\n%s", err, tail(log.String()))
		}
	}
	bin := filepath.Join(dir, "atlas")
	var log bytes.Buffer
	cmd := exec.Command(ergo, "build", "./cmd/atlas", "-o", bin)
	cmd.Dir = filepath.Join(root, "examples", "atlas")
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := runBounded(cmd, buildLimit); err != nil {
		return "", fmt.Errorf("ergo build ./cmd/atlas: %v\n%s", err, tail(log.String()))
	}
	return bin, nil
}
