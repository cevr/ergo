//go:build unix

package main

import "syscall"

// dataLimit is the process's data limit (RLIMIT_DATA), when it has one.
// RLIM_INFINITY differs by system (all ones on Linux, 1<<63-1 on Darwin);
// any value from 1<<62 up is none.
func dataLimit() (uint64, bool) {
	var r syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_DATA, &r); err != nil || uint64(r.Cur) >= 1<<62 {
		return 0, false
	}
	return uint64(r.Cur), true
}
