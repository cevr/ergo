//go:build !linux

package irspike

import "syscall"

// boundedSysProcAttr is the SysProcAttr of every program the agreement
// tests start: a process group of its own. Off Linux there is no death
// signal to the thread that starts a program (the Linux form is in
// sysproc_linux_test.go).
func boundedSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
