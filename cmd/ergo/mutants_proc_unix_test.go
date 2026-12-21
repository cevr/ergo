//go:build unix

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// These process tests are about what the kernel and the runner's signal
// handling do to a child when the mutant judge (runBoundedChild) dies. No
// in-process check sees it: after a SIGKILL the runner runs no code at
// all, and the fact is the kernel's. Each test runs this test binary again
// in a mode of its own (mutantProcModeVariable): the judge mode holds one
// bounded child as the judge does, and the child writes its pid to a pipe
// the test reads and then spins, as a law that a mutant made loop does. The
// pipe's end is the child's death, and it is the only thing that ends the
// wait.
const (
	mutantProcModeVariable  = "ERGO_TEST_MUTANT_PROC_MODE"
	mutantProcChildVariable = "ERGO_TEST_MUTANT_PROC_CHILD"

	mutantProcJudge = "judge" // holds a bounded child, as the mutant judge does
	mutantProcChild = "child" // writes its pid and spins: the law a mutant looped
	mutantProcTree  = "tree"  // starts a spinning grandchild in its group, reports both, spins
	mutantProcSpin  = "spin"  // spins, writes nothing: the grandchild
)

// init takes the mode before TestMain (main_test.go) would run the
// package's tests.
func init() {
	switch mode := os.Getenv(mutantProcModeVariable); mode {
	case mutantProcJudge:
		mutantProcRunJudge()
	case mutantProcChild, mutantProcTree:
		mutantProcRunChild(mode == mutantProcTree)
	case mutantProcSpin:
		mutantProcSpinForever()
	}
}

// TestMutantChildDiesWithItsRunner: a mutant judge that the kernel ends
// with SIGKILL (timeout(1), a job's stop, the kernel's OOM killer) takes
// the test binary it started with it. On Linux the kernel sends each child
// SIGKILL when the thread that forked it ends (PR_SET_PDEATHSIG), and
// runBoundedChild holds that thread until the child is reaped. A system
// with no parent-death signal cannot keep this: the test skips there with
// that reason (darwin; a Follow-up of the unit).
func TestMutantChildDiesWithItsRunner(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("no parent-death signal on this system: a SIGKILLed runner's child cannot be ended")
	}
	mutantProcEndsWithRunner(t, syscall.SIGKILL, false)
}

// TestMutantRunnerSignalKillsItsChildren: a TERM or INT of the mutant
// judge kills the process group of every child it still runs before it
// exits, on every unix, then ends by the signal as it would have without a
// handler. The kernel's parent-death signal (the Linux fact above) reaches
// the judge's own child only, so the child in tree mode also starts a
// grandchild in its group: the grandchild's end is what the handler's
// group kill alone can produce.
func TestMutantRunnerSignalKillsItsChildren(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		mutantProcEndsWithRunner(t, sig, true)
	}
}

// mutantProcEndsWithRunner runs one judge, holds it until its child (in
// tree mode also its grandchild) reports, sends sig to the judge, and waits
// for the pipe to end. pids still alive at the end of the test's deadline
// are the failure's evidence, and cleanup ends whatever survived.
func mutantProcEndsWithRunner(t *testing.T, sig syscall.Signal, tree bool) {
	t.Helper()
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	runner := exec.Command(os.Args[0])
	runner.Env = mutantProcEnv(mutantProcModeVariable, mutantProcJudge)
	if tree {
		runner.Env = append(runner.Env, mutantProcChildVariable+"="+mutantProcTree)
	}
	runner.ExtraFiles = []*os.File{write}
	var stderr bytes.Buffer
	runner.Stdout, runner.Stderr = io.Discard, &stderr
	runner.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	testwait.WaitDelay(t, runner)
	if err := runner.Start(); err != nil {
		_ = write.Close()
		t.Fatal(err)
	}
	// The pipe now ends with the runner and what it starts: the test holds
	// no copy, so its end is the child's death.
	_ = write.Close()
	judge := mutantProcOf(runner.Process.Pid)
	waitDone := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		waitDone <- runner.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		judge.kill(true)
		<-exited
	})
	want := 1
	if tree {
		want = 2
	}
	pipe := mutantProcRead(read, want)
	var pids []int
	select {
	case pids = <-pipe.pids:
		if len(pids) < want {
			t.Fatalf("the child did not report itself: %v (judge stderr %q)", <-pipe.end, stderr.String())
		}
	case <-testwait.After(t):
		t.Fatalf("the child did not report itself (judge stderr %q)", stderr.String())
	}
	// The judge still runs its child: a child that died before the judge
	// would let the wait below pass with nothing to prove.
	for _, pid := range pids {
		if !processAlive(pid) {
			t.Fatalf("child %d died before its judge", pid)
		}
	}
	children := make([]mutantProcStarted, len(pids))
	for i, pid := range pids {
		children[i] = mutantProcOf(pid)
	}
	t.Cleanup(func() {
		for i, child := range children {
			child.kill(i == 0) // only the child leads a group; the grandchild joins it
		}
	})
	if err := runner.Process.Signal(sig); err != nil {
		t.Fatalf("%v the judge: %v", sig, err)
	}
	select {
	case err := <-pipe.end:
		if err != nil {
			t.Fatalf("read the child's end: %v", err)
		}
	case <-testwait.After(t):
		var alive []int
		for _, child := range children {
			if processAlive(child.pid) {
				alive = append(alive, child.pid)
			}
		}
		t.Fatalf("the child outlived its judge (%v): pids still alive: %v; the judge must end its children before it dies", sig, alive)
	}
	select {
	case <-waitDone:
	case <-testwait.After(t):
		t.Fatalf("the judge did not end after %v", sig)
	}
	t.Logf("the child ended with the judge (%v)", sig)
}

// mutantProcRunJudge starts one bounded child the way the mutant judge
// does (runBoundedChild) and waits for it. Its stdout, fd 3, is the pipe
// the test reads: the child reports itself there.
func mutantProcRunJudge() {
	ready := os.NewFile(3, "mutant-proc-ready")
	if ready == nil {
		fmt.Fprintln(os.Stderr, "mutant proc judge: no ready pipe")
		os.Exit(2)
	}
	childMode := os.Getenv(mutantProcChildVariable)
	if childMode == "" {
		childMode = mutantProcChild
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mutant proc judge:", err)
		os.Exit(2)
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = mutantProcEnv(mutantProcModeVariable, childMode)
	cmd.Stdout = ready
	cmd.Stderr = io.Discard
	if err := runBoundedChild(context.Background(), cmd, limit); err != nil {
		fmt.Fprintln(os.Stderr, "mutant proc judge:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// mutantProcRunChild is the child the judge holds: it reports its pid (in
// tree mode a grandchild's too, a member of its own process group) and then
// spins forever.
func mutantProcRunChild(tree bool) {
	fmt.Fprintf(os.Stdout, "%d\n", os.Getpid())
	if tree {
		grandchild := exec.Command(os.Args[0])
		grandchild.Env = mutantProcEnv(mutantProcModeVariable, mutantProcSpin)
		grandchild.Stdout, grandchild.Stderr = os.Stdout, io.Discard
		// Pgid joins the grandchild to this child's group (proclimit's
		// ownGroup leaves a named group alone), so the group a judge stops
		// reaches it, and the limit is what every program a test runs gets.
		grandchild.SysProcAttr = &syscall.SysProcAttr{Pgid: syscall.Getpgrp()}
		limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
		if err != nil {
			fmt.Fprintln(os.Stderr, "mutant proc child:", err)
			os.Exit(2)
		}
		if err := proclimit.Start(grandchild, limit); err != nil {
			fmt.Fprintln(os.Stderr, "mutant proc child:", err)
			os.Exit(2)
		}
		fmt.Fprintf(os.Stdout, "%d\n", grandchild.Process.Pid)
	}
	mutantProcSpinForever()
}

// mutantProcSpinForever is the runaway law: a process with no end of its
// own, so only the kernel or the runner can end it.
func mutantProcSpinForever() {
	for {
	}
}

// mutantProcEnv is the environment of this test binary re-run in mode,
// with no earlier value of variable left to win: os.Getenv reads the first
// entry of the environment, not the last.
func mutantProcEnv(variable, value string) []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, variable+"=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, variable+"="+value)
}

// mutantProcPipe reads the pids the child reports, then watches for the
// pipe's end with the same buffered reader (so no byte it read ahead is
// lost).
type mutantProcPipe struct {
	pids chan []int
	end  chan error
}

func mutantProcRead(r io.Reader, want int) *mutantProcPipe {
	pipe := &mutantProcPipe{pids: make(chan []int, 1), end: make(chan error, 1)}
	go func() {
		reader := bufio.NewReader(r)
		pids := make([]int, 0, want)
		for len(pids) < want {
			line, err := reader.ReadString('\n')
			if err != nil {
				pipe.pids <- pids
				pipe.end <- fmt.Errorf("read a child's pid: %w", err)
				return
			}
			pid, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil {
				pipe.pids <- pids
				pipe.end <- fmt.Errorf("child reported %q, not a pid", line)
				return
			}
			pids = append(pids, pid)
		}
		pipe.pids <- pids
		_, err := io.Copy(io.Discard, reader)
		pipe.end <- err
	}()
	return pipe
}

// mutantProcStarted is a process the test started: its pid and, on Linux,
// its start time, so a pid the kernel gave to another process after this
// one ended is never signaled.
type mutantProcStarted struct {
	pid   int
	start string
}

func mutantProcOf(pid int) mutantProcStarted {
	started := mutantProcStarted{pid: pid}
	started.start = mutantProcStartTime(mutantProcStat(pid))
	return started
}

func (p mutantProcStarted) kill(group bool) {
	if p.start != "" && mutantProcStartTime(mutantProcStat(p.pid)) != p.start {
		return
	}
	_ = syscall.Kill(p.pid, syscall.SIGKILL)
	if group {
		_ = syscall.Kill(-p.pid, syscall.SIGKILL)
	}
}

func mutantProcStat(pid int) []byte {
	data, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return data
}

// mutantProcStartTime is /proc/PID/stat's start time (field 22, since
// boot), or "" when the system has no /proc.
func mutantProcStartTime(stat []byte) string {
	fields := strings.Fields(string(stat))
	if len(fields) < 3 {
		return ""
	}
	if at := bytes.LastIndexByte(stat, ')'); at >= 0 {
		fields = strings.Fields(string(stat[at+1:]))
	}
	if len(fields) < 20 {
		return ""
	}
	return fields[19]
}
