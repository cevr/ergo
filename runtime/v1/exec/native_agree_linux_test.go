//go:build linux

package exec

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
	"github.com/cevr/ergo/runtime/rt"
	v1 "github.com/cevr/ergo/runtime/v1"
	v1signal "github.com/cevr/ergo/runtime/v1/signal"
)

// The law of the native host primitives of std exec and std term
// (compiler/nativert ergo_exec.c and ergo_os.c) against their Go twins
// (exec_host.go, ExecAlive, ExecKill; runtime/v1 term.go and signal
// term.go): compiler/nativert's host_test.c drives each C primitive, and
// this test binary, re-run as the oracle (TestNativeExecOracle), drives
// the Go twin on the same script; their answers must be equal. Both run
// as programs of their own because the primitives act on the process
// itself: its children, its working directory, its image (Replace) and
// its terminal. std native.laws names these tests for each primitive.

// nativeHostSources are the C files of host_test.c's driver
// (compiler/nativert's Makefile, HOST_SRCS and host_test.c).
var nativeHostSources = []string{"ergo_sys.c", "ergo_thread.c", "ergo_alloc.c", "ergo_rc.c", "ergo_rc_alloc.c", "ergo_io.c", "ergo_sys_fs.c", "ergo_fs.c", "ergo_os.c", "ergo_exec.c", "ergo_queue.c", "ergo_desc.c", "ergo_unwind.c", "ergo_task.c", "ergo_ref.c", "ergo_map.c", "ergo_std.c", "host_test.c"}

// nativeHostDriver builds host_test.c's driver. It builds C because the
// primitives make direct system calls: no in-process check reaches them.
func nativeHostDriver(t *testing.T, ctx context.Context) string {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: builds C")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("the host primitives make x86-64 Linux system calls")
	}
	if _, err := os.Stat("/usr/bin/cc"); err != nil {
		t.Skip("no /usr/bin/cc")
	}
	drv := filepath.Join(t.TempDir(), "host_test_bin")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-O2", "-o", drv}
	for _, s := range nativeHostSources {
		args = append(args, filepath.Join("..", "..", "..", "compiler", "nativert", s))
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
		t.Fatalf("cc host_test.c: %v\n%s", err, out)
	}
	return drv
}

// nativeRun runs prog under the kernel memory bound and gives its
// standard output.
func nativeRun(t *testing.T, ctx context.Context, cmd *exec.Cmd) string {
	t.Helper()
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("%s: %v\n%s", filepath.Base(cmd.Path), err, errb.String())
	}
	return out.String()
}

// oracle is this test binary re-run as the Go twins' driver for mode,
// with the arguments args.
func oracle(ctx context.Context, mode string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestNativeExecOracle$")
	cmd.Env = append(os.Environ(), "ERGO_EXEC_ORACLE="+mode, "ERGO_EXEC_ARGS="+strings.Join(args, " "))
	return cmd
}

func hostReq(fs ...string) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(strconv.Itoa(len(f)) + ":" + f)
	}
	return b.String()
}

// runReq is ExecHostRun's request of name with args in dir, with stdin
// and PATH /usr/bin:/bin.
func runReq(name, dir, stdin string, args ...string) string {
	fs := append([]string{name, dir, stdin, "/usr/bin:/bin", strconv.Itoa(len(args))}, args...)
	return hostReq(append(fs, "PATH=/usr/bin:/bin")...)
}

// spawnReq is ExecHostSpawn's request: the sinks, then runReq's.
func spawnReq(out, outPath, outApp, errKind, errPath, errApp, run string) string {
	return hostReq(out, outPath, outApp, errKind, errPath, errApp) + run
}

func line(op string, args ...string) string {
	for _, a := range args {
		op += " " + hex.EncodeToString([]byte(a))
	}
	return op + "\n"
}

// TestNativeExecPrimitivesAgreeWithGo holds ergo_exec.c's primitives past
// Run to their Go twins: Spawn of each sink and failure, Alive, Kill with
// and without a grace and against a program that ignores SIGTERM,
// PollDetached and WaitDetached of a running, a killed, an exited and an
// unknown program; RunIn in a test folder's sandbox (a write in the
// folder, one outside it refused, the folder as the directory); Replace
// found, in a directory, not found and of a file that is no program. A
// file sink's text is compared after each script.
func TestNativeExecPrimitivesAgreeWithGo(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	drv := nativeHostDriver(t, ctx)
	t.Run("detached", func(t *testing.T) {
		dir := t.TempDir()
		f, in := filepath.Join(dir, "sink"), filepath.Join(dir, "in")
		ready := filepath.Join(dir, "ready")
		if err := syscall.Mkfifo(ready, 0o600); err != nil {
			t.Fatal(err)
		}
		var s strings.Builder
		s.WriteString(line("spawn", spawnReq("1", "", "", "1", "", "", runReq("sleep", "", "", "5"))))
		s.WriteString("alive\nalivebad\npoll\n")
		s.WriteString(line("kill", "1000000000"))
		s.WriteString("poll\nwait\nalive\n")
		s.WriteString(line("spawn", spawnReq("1", "", "", "1", "", "", runReq("sh", "", "", "-c", "trap '' TERM; echo > "+ready+"; exec sleep 5"))))
		s.WriteString(line("await", ready))
		s.WriteString(line("kill", "50000000"))
		s.WriteString("wait\n")
		s.WriteString(line("spawn", spawnReq("1", "", "", "1", "", "", runReq("sleep", "", "", "5"))))
		s.WriteString(line("kill", "0"))
		s.WriteString("wait\npoll\n")
		s.WriteString(line("spawn", spawnReq("2", f, "", "4", "", "", runReq("sh", "", "", "-c", "echo out; echo err >&2; exit 3"))))
		s.WriteString("wait\n")
		s.WriteString(line("spawn", spawnReq("2", f, "1", "1", "", "", runReq("sh", "", "", "-c", "echo more"))))
		s.WriteString("wait\n")
		s.WriteString(line("spawn", spawnReq("1", "", "", "1", "", "", runReq("sh", "", "hello stdin", "-c", "cat > "+in))))
		s.WriteString("wait\n")
		s.WriteString(line("spawn", spawnReq("0", "", "", "0", "", "", runReq("true", "", ""))))
		s.WriteString("wait\n")
		for _, r := range []string{
			spawnReq("3", "", "", "1", "", "", runReq("true", "", "")),
			spawnReq("1", "", "", "3", "", "", runReq("true", "", "")),
			spawnReq("4", "", "", "1", "", "", runReq("true", "", "")),
			spawnReq("2", "/nonexistent/loop-probe-x/y", "", "1", "", "", runReq("true", "", "")),
			spawnReq("1", "", "", "2", dir, "", runReq("true", "", "")),
			spawnReq("1", "", "", "1", "", "", runReq("no-such-program-x", "", "")),
			spawnReq("1", "", "", "1", "", "", runReq("/etc/hostname", "", "")),
			spawnReq("1", "", "", "1", "", "", runReq("true", "/nonexistent/loop-probe-x", "")),
			spawnReq("1", "", "", "1", "", "", runReq("true", "/etc/hostname", "")),
			spawnReq("1", "", "", "1", "", "", runReq("echo", "", "", "a\x00b")),
		} {
			s.WriteString(line("spawn", r))
		}
		for _, p := range [][2]string{{"1", "0"}, {"0", "0"}, {"-3", "0"}} {
			s.WriteString(line("pollpid", p[0], p[1]))
		}
		script := s.String()
		answers := func(cmd *exec.Cmd) string {
			for _, p := range []string{f, in} {
				_ = os.Remove(p)
			}
			cmd.Stdin = strings.NewReader(script)
			out := nativeRun(t, ctx, cmd)
			for _, p := range []string{f, in} {
				b, err := os.ReadFile(p)
				out += fmt.Sprintf("F %q %v\n", b, err == nil)
			}
			return out
		}
		got := answers(exec.CommandContext(ctx, drv, "batch"))
		want := answers(oracle(ctx, "batch"))
		if got != want {
			t.Errorf("ergo_exec.c's detached primitives differ from Go's twins\nC:\n%s\nGo:\n%s", got, want)
		}
	})
	t.Run("runin", func(t *testing.T) {
		root := t.TempDir()
		script := line("runin", root, runReq("sh", "", "", "-c", "echo in > in.txt && cat in.txt; touch /etc/loop-probe-x 2>&1; pwd; exit 4")) +
			line("runin", root, runReq("sh", root, "piped", "-c", "cat; pwd >&2")) +
			line("runin", root, runReq("no-such-program-x", "", "")) +
			line("runin", root, runReq("true", "/nonexistent/loop-probe-x", ""))
		run := func(cmd *exec.Cmd) string {
			cmd.Dir = root
			cmd.Stdin = strings.NewReader(script)
			return nativeRun(t, ctx, cmd)
		}
		got, want := run(exec.CommandContext(ctx, drv, "batch")), run(oracle(ctx, "batch"))
		if got != want {
			t.Errorf("ergo_exec_run_in differs from ExecHostRunIn\nC:\n%s\nGo:\n%s", got, want)
		}
	})
	t.Run("replace", func(t *testing.T) {
		dir := t.TempDir()
		junk := filepath.Join(dir, "junk")
		if err := os.WriteFile(junk, []byte("no program\x00\x01"), 0o755); err != nil {
			t.Fatal(err)
		}
		for _, r := range []string{
			runReq("echo", "", "", "replaced", "x"),
			runReq("pwd", "/tmp", ""),
			runReq("no-such-program-x", "", ""),
			runReq(junk, "", ""),
			runReq(junk, dir, ""),
			runReq("true", "/nonexistent/loop-probe-x", ""),
		} {
			h := hex.EncodeToString([]byte(r))
			got, want := nativeRun(t, ctx, exec.CommandContext(ctx, drv, "replace", h)), nativeRun(t, ctx, oracle(ctx, "replace", h))
			if got != want {
				t.Errorf("ergo_exec_replace %q differs from ExecHostReplace\nC:  %q\nGo: %q", r, got, want)
			}
		}
	})
}

// TestNativeTermPrimitivesAgreeWithGo holds ergo_os.c's term primitives
// to their Go twins (TermHostEnter, TermLeave, TermHostSize, TermDrop,
// TermHostPeek): on a pseudo-terminal, raw and no-echo modes stacked and
// left (the terminal's state after each), the size of each standard
// stream, a peek that waits for typed bytes, one ended by a change of the
// window's size, and a drop; on a pipe, a peek to the input's end, which
// stays; on a directory, the read failure, given once per read; and the
// modes and size of a stream that is no terminal.
func TestNativeTermPrimitivesAgreeWithGo(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	drv := nativeHostDriver(t, ctx)
	ops := []string{"state", "enter0", "state", "enter1", "state", "leave", "state", "size0", "size1", "size2", "peek0", "peek3", "size0", "drop1", "peek0", "drop9", "leave", "state", "leave", "state"}
	onTTY := func(cmd *exec.Cmd) string {
		master, slave, _, err := openOSPTY()
		if err != nil {
			t.Fatal(err)
		}
		defer master.Close()
		if err := ptySetSizeOS(master, ExecWinsize{Rows: 30, Cols: 100}); err != nil {
			t.Fatal(err)
		}
		cmd.Stdin = slave
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		var errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = w, &errb
		limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
		if err != nil {
			t.Fatal(err)
		}
		if err := proclimit.Start(cmd, limit); err != nil {
			t.Fatal(err)
		}
		w.Close()
		slave.Close()
		var out strings.Builder
		lines := bufio.NewReader(r)
		peeks, typed := 0, false
		for {
			l, err := lines.ReadString('\n')
			out.WriteString(l)
			if err != nil {
				break
			}
			switch {
			case l == "E 1\n" && !typed:
				// raw: the typed bytes are readable at once
				typed = true
				if _, err := master.Write([]byte("abc")); err != nil {
					t.Fatal(err)
				}
			case strings.HasPrefix(l, "P "):
				peeks++
				if peeks == 1 {
					if err := ptySetSizeOS(master, ExecWinsize{Rows: 20, Cols: 90}); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("%v\n%s", err, errb.String())
		}
		return out.String()
	}
	if got, want := onTTY(exec.CommandContext(ctx, drv, append([]string{"term"}, ops...)...)), onTTY(oracle(ctx, "term", ops...)); got != want {
		t.Errorf("on a terminal, ergo_os.c's term primitives differ from Go's twins\nC:\n%s\nGo:\n%s", got, want)
	}
	pipeOps := []string{"enter0", "size0", "leave", "peek0", "peek2", "peek2", "drop1", "peek0", "drop5", "peek0"}
	onPipe := func(cmd *exec.Cmd) string {
		cmd.Stdin = strings.NewReader("xy")
		return nativeRun(t, ctx, cmd)
	}
	if got, want := onPipe(exec.CommandContext(ctx, drv, append([]string{"term"}, pipeOps...)...)), onPipe(oracle(ctx, "term", pipeOps...)); got != want {
		t.Errorf("on a pipe, ergo_os.c's term primitives differ from Go's twins\nC:\n%s\nGo:\n%s", got, want)
	}
	onDir := func(cmd *exec.Cmd) string {
		d, err := os.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		cmd.Stdin = d
		return nativeRun(t, ctx, cmd)
	}
	dirOps := []string{"peek0", "peek0"}
	if got, want := onDir(exec.CommandContext(ctx, drv, append([]string{"term"}, dirOps...)...)), onDir(oracle(ctx, "term", dirOps...)); got != want {
		t.Errorf("on a directory, ergo_term_peek differs from TermHostPeek\nC:\n%s\nGo:\n%s", got, want)
	}
}

// TestNativeExecOracle is the Go twins' driver, host_test.c's twin: run
// only by the tests above.
func TestNativeExecOracle(t *testing.T) {
	mode := os.Getenv("ERGO_EXEC_ORACLE")
	if mode == "" {
		t.Skip("run only as the native primitives' oracle")
	}
	args := strings.Fields(os.Getenv("ERGO_EXEC_ARGS"))
	task := rt.Root("exec oracle")
	switch mode {
	case "batch":
		oracleBatch(t, task)
	case "running":
		oracleRunning(t, task)
	case "replace":
		b, err := hex.DecodeString(args[0])
		if err != nil {
			t.Fatal(err)
		}
		k, e := ExecHostReplace(string(b))
		fmt.Printf("R %d %d\n", k, e)
	case "term":
		for _, op := range args {
			oracleTerm(task, op)
		}
	}
	os.Exit(0) // no test report on the compared output
}

func oracleBatch(t *testing.T, task *rt.Task) {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	var pid int
	var start int64
	text := func(s string) string { return strconv.Itoa(len(s)) + ":" + s }
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(in), "\n"), "\n") {
		f := strings.Fields(l)
		var a [2]string
		for i, h := range f[1:] {
			b, err := hex.DecodeString(h)
			if err != nil {
				t.Fatal(err)
			}
			a[i] = string(b)
		}
		switch f[0] {
		case "runin":
			status, out, errText, kind, e := ExecHostRunIn(task, a[0], a[1])
			if kind == 5 {
				fmt.Printf("X sandbox\n")
			} else {
				fmt.Printf("X %d %d %d %s %s\n", status, kind, e, text(out), text(errText))
			}
		case "spawn":
			var kind, e, which int
			pid, start, kind, e, which = ExecHostSpawn(task, a[0])
			fmt.Printf("N %d %d %d %d %d\n", kind, e, which, b2i(pid > 0), b2i(start > 0))
		case "alive", "alivebad":
			fmt.Printf("A %d\n", b2i(ExecAlive(pid, start+int64(b2i(f[0] == "alivebad")))))
		case "kill":
			grace, _ := strconv.ParseInt(a[0], 10, 64)
			ExecKill(task, pid, start, time.Duration(grace))
			fmt.Printf("K\n")
		case "await":
			_, err := os.ReadFile(a[0])
			fmt.Printf("R %d\n", b2i(err == nil))
		case "poll", "wait", "pollpid":
			p, s := pid, start
			if f[0] == "pollpid" {
				p, _ = strconv.Atoi(a[0])
				s, _ = strconv.ParseInt(a[1], 10, 64)
			}
			var kind, status, sig int
			var notChild bool
			var reason string
			if f[0] == "wait" {
				kind, status, sig, notChild, reason = ExecHostWaitDetached(task, p, s)
			} else {
				kind, status, sig, notChild, reason = ExecHostPollDetached(p, s)
			}
			fmt.Printf("O %d %d %d %d %s\n", kind, status, sig, b2i(notChild), text(reason))
		default:
			t.Fatalf("no op %s", f[0])
		}
	}
}

// nativeRunningDriver builds ergo_exec_test.c's driver: the host driver's
// sources with ergo_exec_test.c for host_test.c. It builds C because the
// Running primitives start programs and wait on them with direct system
// calls: no in-process check reaches them.
func nativeRunningDriver(t *testing.T, ctx context.Context) string {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: builds C")
	}
	if runtime.GOARCH != "amd64" {
		t.Skip("the host primitives make x86-64 Linux system calls")
	}
	if _, err := os.Stat("/usr/bin/cc"); err != nil {
		t.Skip("no /usr/bin/cc")
	}
	drv := filepath.Join(t.TempDir(), "exec_test_bin")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Werror", "-O2", "-o", drv}
	for _, s := range nativeHostSources {
		if s == "host_test.c" {
			s = "ergo_exec_test.c"
		}
		args = append(args, filepath.Join("..", "..", "..", "compiler", "nativert", s))
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/cc", args...).CombinedOutput(); err != nil {
		t.Fatalf("cc ergo_exec_test.c: %v\n%s", err, out)
	}
	return drv
}

// TestNativeExecRunningAgreesWithGo holds ergo_exec.c's Running
// primitives (the t row kind running) to their Go twins (ExecHostStart,
// ExecHostRunningNext, ExecHostRunningReader, ExecHostRunningUnread,
// ExecHostRunningWriteStdin, ExecHostRunningCloseStdin, ExecHostReplay
// and Running's Pid, Wait, Stop and Close): a program's two streams to the
// caller, merged, discarded and in a file (its text after the script);
// an interactive cat written, closed, read through a reader with a chunk
// put back, and written and closed again after its end; a stop with a
// grace of a program that ends on SIGTERM and of one that ignores it; a
// second Stop and a Close after a Stop; a start in a test folder's
// sandbox; a replay with and without the caller's chunks; and the start's
// failures (lookup, a file that is no program, a sink's file, ToStdout
// for standard output, an argument with a NUL). Go's failure reasons
// (kind 9) are the texts the C primitive gives as kinds 1 and 4; the
// oracle prints them the C way. A stream read to its end prints each
// stream's bytes joined (drain): how a pipe's bytes fall into chunks is
// the kernel's and the reader's timing, not the primitive's answer.
func TestNativeExecRunningAgreesWithGo(t *testing.T) {
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	drv := nativeRunningDriver(t, ctx)
	dir := t.TempDir()
	sink := filepath.Join(dir, "sink")
	ready := filepath.Join(dir, "ready")
	if err := syscall.Mkfifo(ready, 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	start := func(root, ia, grace, out, errK, outPath, run string) string {
		return line("start", root, ia, grace, spawnReq(out, outPath, "", errK, "", "", run))
	}
	var s strings.Builder
	s.WriteString(start("", "0", "0", "3", "3", "", runReq("sh", "", "", "-c", "echo out; echo err >&2; exit 3")))
	s.WriteString("pid\ndrain\nwait\nnext\nwait\n")
	s.WriteString(start("", "0", "0", "3", "4", "", runReq("sh", "", "in text", "-c", "cat; echo err >&2")))
	s.WriteString("drain\nstop\n")
	s.WriteString(start("", "0", "0", "2", "1", sink, runReq("sh", "", "", "-c", "echo to file; exit 2")))
	s.WriteString("next\nwait\nclose\n")
	// standard error discarded: the order of two streams' chunks is the
	// readers' timing in Go, not the primitive's answer.
	s.WriteString(start("", "1", "0", "3", "1", "", runReq("cat", "", "")))
	s.WriteString(line("write", "hello\nworld"))
	s.WriteString("closein\nreader\nnext\n")
	s.WriteString(line("unread", "x", "1"))
	s.WriteString("next\nnext\nnext\nnext\nclosein\n")
	s.WriteString(line("write", "y"))
	s.WriteString("stop\nstop\nclose\npid\n")
	s.WriteString(start("", "0", "1000000000", "1", "1", "", runReq("sleep", "", "", "5")))
	s.WriteString("pid\nstop\n")
	s.WriteString(start("", "0", "50000000", "1", "1", "", runReq("sh", "", "", "-c", "trap '' TERM; echo > "+ready+"; exec sleep 5")))
	s.WriteString(line("await", ready))
	s.WriteString("close\nwait\n")
	s.WriteString(start("", "0", "0", "3", "3", "", runReq("sleep", "", "", "5")))
	s.WriteString("close\nnext\nwait\n")
	s.WriteString(line("write", "z"))
	s.WriteString(start(root, "0", "0", "3", "4", "", runReq("sh", "", "", "-c", "echo in > in.txt && cat in.txt; touch /etc/loop-probe-x 2>&1; pwd; exit 4")))
	s.WriteString("drain\nwait\n")
	s.WriteString(line("replay", "7", "1", "a", "0", "b\n", "1", "", "0", "", "1"))
	s.WriteString("pid\nnext\n")
	s.WriteString(line("unread", "c", "0"))
	s.WriteString("next\nnext\nwait\nnext\nstop\n")
	s.WriteString(line("replay", "5", "0", "a", "0"))
	s.WriteString("next\nwait\n")
	for _, r := range []string{
		spawnReq("3", "", "", "3", "", "", runReq("no-such-program-x", "", "")),
		spawnReq("3", "", "", "3", "", "", runReq("/etc/hostname", "", "")),
		spawnReq("2", "/nonexistent/loop-probe-x/y", "", "3", "", "", runReq("true", "", "")),
		spawnReq("4", "", "", "3", "", "", runReq("true", "", "")),
		spawnReq("3", "", "", "3", "", "", runReq("echo", "", "", "a\x00b")),
	} {
		s.WriteString(line("start", "", "0", "0", r))
	}
	script := s.String()
	run := func(cmd *exec.Cmd) string {
		_ = os.Remove(sink)
		cmd.Dir = root
		cmd.Stdin = strings.NewReader(script)
		out := nativeRun(t, ctx, cmd)
		b, err := os.ReadFile(sink)
		return out + fmt.Sprintf("F %q %v\n", b, err == nil)
	}
	got := run(exec.CommandContext(ctx, drv))
	want := run(oracle(ctx, "running"))
	if got != want {
		t.Errorf("ergo_exec.c's Running primitives differ from Go's twins\nC:\n%s\nGo:\n%s", got, want)
	}
}

// oracleRunning is ergo_exec_test.c's twin over the Go twins.
func oracleRunning(t *testing.T, task *rt.Task) {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	text := func(s string) string { return " " + strconv.Itoa(len(s)) + ":" + s }
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	var cur *Running
	var rd *RunningReader
	stdin := func(kind, e int, name, reason string) {
		if kind == 9 && (reason == "process has no writable stdin pipe" || reason == "process has no open stdin pipe") {
			kind, reason = 1, ""
		}
		fmt.Printf("I %d %d%s%s\n", kind, e, text(name), text(reason))
	}
	for _, l := range strings.Split(strings.TrimSuffix(string(in), "\n"), "\n") {
		f := strings.Split(l, " ") // an empty argument is an empty field
		a := make([]string, len(f)-1)
		for i, h := range f[1:] {
			b, err := hex.DecodeString(h)
			if err != nil {
				t.Fatal(err)
			}
			a[i] = string(b)
		}
		switch f[0] {
		case "start":
			grace, _ := strconv.ParseInt(a[2], 10, 64)
			r, kind, e, which, reason := ExecHostStart(task, a[0], a[1] == "1", time.Duration(grace), a[3])
			cur, rd = r, (*RunningReader)(r)
			for n := syscall.Errno(1); kind == 9 && n < 134; n++ {
				if n.Error() == reason {
					kind, e, reason = 4, int(n), ""
				}
			}
			fmt.Printf("S %d %d %d%s\n", kind, e, which, text(reason))
		case "replay":
			var texts []string
			var errs []int
			for i := 2; i+1 < len(a); i += 2 {
				texts = append(texts, a[i])
				errs = append(errs, b2i(a[i+1] == "1"))
			}
			status, _ := strconv.Atoi(a[0])
			cur = ExecHostReplay(texts, errs, status, a[1] == "1")
			rd = (*RunningReader)(cur)
			fmt.Printf("R\n")
		case "reader":
			rd = ExecHostRunningReader(cur)
			fmt.Printf("V\n")
		case "next":
			c, stderr, ok := ExecHostRunningNext(task, rd)
			fmt.Printf("C %d %d%s\n", b2i(ok), b2i(stderr), text(c))
		case "drain":
			var got [2]string
			ends := 0
			for {
				c, stderr, ok := ExecHostRunningNext(task, rd)
				if !ok {
					break
				}
				got[b2i(stderr)] += c
				ends += b2i(c == "")
			}
			fmt.Printf("D%s%s %d\n", text(got[0]), text(got[1]), ends)
		case "unread":
			ExecHostRunningUnread(rd, a[0], a[1] == "1")
			fmt.Printf("U\n")
		case "pid":
			fmt.Printf("P %d\n", b2i(cur.Pid() > 0))
		case "wait":
			fmt.Printf("W %d\n", cur.Wait(task))
		case "stop":
			fmt.Printf("W %d\n", cur.Stop(task))
		case "close":
			cur.Close(task)
			fmt.Printf("Z\n")
		case "write":
			stdin(ExecHostRunningWriteStdin(cur, a[0]))
		case "closein":
			stdin(ExecHostRunningCloseStdin(cur))
		case "await":
			_, err := os.ReadFile(a[0])
			fmt.Printf("R %d\n", b2i(err == nil))
		default:
			t.Fatalf("no op %s", f[0])
		}
	}
}

func oracleTerm(task *rt.Task, op string) {
	n := func(p string) int { v, _ := strconv.Atoi(strings.TrimPrefix(op, p)); return v }
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	switch {
	case strings.HasPrefix(op, "enter"):
		fmt.Printf("E %d\n", b2i(v1.TermHostEnter(n("enter"))))
	case op == "leave":
		v1.TermLeave()
		fmt.Printf("L\n")
	case op == "state":
		var st syscall.Termios
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, 0, syscall.TCGETS, uintptr(unsafe.Pointer(&st)))
		bad := 0
		if errno != 0 {
			bad = -1
		}
		fmt.Printf("S %d %o %o %o %d %d\n", bad, st.Iflag, st.Lflag, st.Cflag, st.Cc[syscall.VMIN], st.Cc[syscall.VTIME])
	case strings.HasPrefix(op, "size"):
		c, r, ok := v1.TermHostSize(n("size"))
		fmt.Printf("W %d %d %d\n", c, r, b2i(ok))
	case strings.HasPrefix(op, "peek"):
		b, end, resized, e := v1signal.TermHostPeek(task, n("peek"))
		fmt.Printf("P %s %d %d %d\n", hex.EncodeToString([]byte(b)), b2i(end), b2i(resized), e)
	case strings.HasPrefix(op, "drop"):
		v1.TermDrop(n("drop"))
		fmt.Printf("D\n")
	}
}
