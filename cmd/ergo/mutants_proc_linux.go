//go:build linux

package main

import (
	"os/exec"
	"syscall"
)

// init arms the Linux parent-death signal: the kernel sends a forked child
// SIGKILL when the thread that forked it ends (prctl(2), PR_SET_PDEATHSIG),
// and the signal survives the child's exec. A runner killed with SIGKILL
// runs no handler, so this is the one thing that ends its children then
// (timeout(1), a job's stop, the out-of-memory killer; the runaways of
// 2026-12-07 were two /tmp/ergo-mutant-*.test processes, 47 hours each).
//
// The signal follows the creating THREAD, not the process: runBoundedChild
// holds the forking goroutine on its OS thread (runtime.LockOSThread)
// until the child is reaped, so the runtime never retires the thread that
// holds a child whose runner is alive.
func init() {
	parentDeathSignal = func(cmd *exec.Cmd) {
		cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL
	}
}
