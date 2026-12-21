//go:build darwin

package v1

import (
	"os"
	"syscall"
	"unsafe"
)

// sysClonefileat is SYS_CLONEFILEAT, the system call behind libc's
// clonefile and clonefileat (xnu's syscalls.master; golang.org/x/sys/unix
// zsysnum_darwin_{amd64,arm64}.go). Go's syscall package does not bind it;
// syscall.Syscall6 traps it directly, as exchangePaths traps
// renameatx_np (exchange_darwin.go says why that is no libc call).
const sysClonefileat = 462

// cloneFile is clonefile(from, to, 0): one call that makes to, a clone of
// from with its mode, and fails EEXIST when anything is at to. A file
// system without clones (not APFS) is ENOTSUP and makes nothing (stage
// 4). The call does not say which name a failure is of: one at from when
// from cannot be read (Lstat), else at to.
func cloneFile(from string, to string) (int, int) {
	pf, err := syscall.BytePtrFromString(from)
	if err != nil {
		return int(syscall.EINVAL), cloneAtSource
	}
	pt, err := syscall.BytePtrFromString(to)
	if err != nil {
		return int(syscall.EINVAL), cloneAtDestination
	}
	fd := atFDCWDDarwin
	var errno syscall.Errno
	for {
		_, _, errno = syscall.Syscall6(sysClonefileat, uintptr(fd), uintptr(unsafe.Pointer(pf)), uintptr(fd), uintptr(unsafe.Pointer(pt)), 0, 0)
		if errno != syscall.EINTR {
			break
		}
	}
	switch errno {
	case 0:
		return 0, cloneAtSource
	case syscall.ENOTSUP, syscall.EOPNOTSUPP, syscall.ENOSYS, syscall.EINVAL:
		return int(errno), cloneUnsupportedNoMade
	}
	if _, err := os.Stat(from); err != nil {
		return int(errno), cloneAtSource
	}
	return int(errno), cloneAtDestination
}
