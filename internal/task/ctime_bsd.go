//go:build darwin || freebsd || netbsd

package task

import "syscall"

// ctimeOf is the BSDs' change time, whose stat calls it Ctimespec (openbsd
// and dragonfly call it Ctim; ctime_ctim.go).
func ctimeOf(s *syscall.Stat_t) int64 { return s.Ctimespec.Sec*1e9 + s.Ctimespec.Nsec }
