//go:build linux

package irspike

import "syscall"

// boundedSysProcAttr is the SysProcAttr of every program the agreement
// tests start: a process group of its own, and the SIGKILL death signal to
// the thread that starts it. A test shard that is killed or times out kills
// its programs with it instead of leaving them running on the host:
// opcount.Count starts each program on a thread it locks until the program
// is reaped, and a dying process ends every thread, so the signal reaches
// the program its run started.
func boundedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}
