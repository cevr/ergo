//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/cevr/ergo/internal/proclimit"
)

// parentDeathSignal sets this system's parent-death signal on a child
// before it starts, when the system has one: mutants_proc_linux.go makes
// it Linux's SIGKILL when the thread that forked the child ends. The other
// unices have none, and a runner killed with SIGKILL then cannot end its
// children at all (their TERM and INT handler still stops them).
var parentDeathSignal = func(*exec.Cmd) {}

func prepareBoundedChild(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	parentDeathSignal(cmd)
	proclimit.Watch(cmd)
	cmd.Env = capChildGOMAXPROCS(cmd.Env, 4)
}

func killProcessGroup(pid int) {
	if pid > 1 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

// mutantChildren are the bounded children the runner has running. A TERM
// or INT of the runner must kill their process groups before it exits: a
// system with no parent-death signal (the other unices) has no other way
// to end them, and the signal reaches the runner's own child only, never a
// grandchild of it.
//
// The start lock is held across a child's fork and its recording, so a TERM
// or INT that arrives while the child is being forked still finds it; the
// handler never waits for the child's run, only for that fork.
var mutantChildren = mutantChildSet{ch: make(chan os.Signal, 1)}

type mutantChildSet struct {
	start sync.Mutex // held across a child's fork and its recording
	mu    sync.Mutex // guards live
	live  map[int]struct{}
	serve sync.Once
	ch    chan os.Signal
}

// arm makes the handler hear TERM and INT before a child is forked. It is
// done once per process and never undone: after it, the runner ends by the
// signal's default action, the status it has with no handler at all.
func (c *mutantChildSet) arm() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.serve.Do(func() {
		signal.Notify(c.ch, os.Interrupt, syscall.SIGTERM)
		go c.endOnSignal()
	})
}

// track records a child whose fork returned; the caller holds start.
func (c *mutantChildSet) track(pid int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.live == nil {
		c.live = map[int]struct{}{}
	}
	c.live[pid] = struct{}{}
}

// untrack forgets a child that ended.
func (c *mutantChildSet) untrack(pid int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.live, pid)
}

// endOnSignal is the runner's answer to a TERM or INT: it kills the process
// group of every child still running, then ends the runner with the
// signal's default action and status, so a caller (a timeout, a job) still
// sees why it stopped. The kernel's parent-death signal reaches a child
// after a SIGKILL; that one has no handler (mutants_proc_linux.go).
func (c *mutantChildSet) endOnSignal() {
	for sig := range c.ch {
		c.start.Lock()
		c.mu.Lock()
		pids := make([]int, 0, len(c.live))
		for pid := range c.live {
			pids = append(pids, pid)
		}
		c.mu.Unlock()
		c.start.Unlock()
		for _, pid := range pids {
			killProcessGroup(pid)
		}
		signal.Reset(sig)
		if s, ok := sig.(syscall.Signal); ok {
			_ = syscall.Kill(os.Getpid(), s)
		}
		os.Exit(1)
	}
}

func runBoundedChild(ctx context.Context, cmd *exec.Cmd, memLimit uint64) error {
	prepareBoundedChild(cmd)
	// The Linux parent-death signal follows the thread that forked the
	// child, not the process (mutants_proc_linux.go): hold this goroutine on
	// its thread until the child is reaped, or the runtime retiring the
	// thread would end a child whose runner is alive. A thread per running
	// child is the price of the guarantee; the judge runs one child per
	// obligation, not thousands.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// arm and record the child under the start lock, so a TERM or INT that
	// arrives between the fork and the recording kills it too.
	mutantChildren.start.Lock()
	mutantChildren.arm()
	if err := proclimit.Start(cmd, memLimit); err != nil {
		mutantChildren.start.Unlock()
		return err
	}
	pid := cmd.Process.Pid
	mutantChildren.track(pid)
	mutantChildren.start.Unlock()
	defer mutantChildren.untrack(pid)
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()
	select {
	case err := <-done:
		killProcessGroup(pid)
		return err
	case <-ctx.Done():
		killProcessGroup(pid)
		_ = cmd.Process.Kill()
		<-done
		return ctx.Err()
	}
}

func capChildGOMAXPROCS(env []string, maxProcs int) []string {
	if len(env) == 0 {
		env = os.Environ()
	}
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if val, ok := strings.CutPrefix(kv, "GOMAXPROCS="); ok {
			found = true
			if n, err := strconv.Atoi(val); err == nil && n > 0 && n <= maxProcs {
				out = append(out, kv)
			} else {
				out = append(out, "GOMAXPROCS="+strconv.Itoa(maxProcs))
			}
			continue
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, "GOMAXPROCS="+strconv.Itoa(maxProcs))
	}
	return out
}
