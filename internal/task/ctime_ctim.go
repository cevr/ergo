//go:build aix || dragonfly || illumos || linux || openbsd || solaris

package task

import "syscall"

// ctimeOf is the change time of the stat calls that name it Ctim (darwin,
// freebsd and netbsd name it Ctimespec; ctime_bsd.go). The conversions keep
// the sum an int64 where the field is narrower (aix's Nsec is int32).
func ctimeOf(s *syscall.Stat_t) int64 {
	return int64(s.Ctim.Sec)*1e9 + int64(s.Ctim.Nsec)
}
