//go:build linux

package v1

import (
	"os"
	"syscall"
)

// linuxFICLONE is FICLONE, _IOW(0x94, 9, int) (linux/fs.h): the ioctl on
// a destination descriptor that makes it share the source's extents.
const linuxFICLONE = 0x40049409

// cloneFile opens from, makes to (O_EXCL, so a file or a link there is
// EEXIST and nothing is replaced) and clones from into it with FICLONE.
// A file system without reflink answers EOPNOTSUPP (tmpfs, ext4), an old
// kernel ENOTTY or ENOSYS, and a file the clone cannot take EINVAL: each
// is stage 3. Two file systems are EXDEV at stage 2.
func cloneFile(from string, to string) (int, int) {
	src, err := os.Open(from)
	if err != nil {
		return hostErrno(err), cloneAtSource
	}
	defer src.Close()
	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return hostErrno(err), cloneAtDestination
	}
	defer dst.Close()
	sc, err := src.SyscallConn()
	if err != nil {
		return int(syscall.EINVAL), cloneFailedMade
	}
	dc, err := dst.SyscallConn()
	if err != nil {
		return int(syscall.EINVAL), cloneFailedMade
	}
	var errno syscall.Errno
	_ = sc.Control(func(sfd uintptr) {
		_ = dc.Control(func(dfd uintptr) {
			for {
				_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, dfd, linuxFICLONE, sfd)
				if errno != syscall.EINTR {
					return
				}
			}
		})
	})
	switch errno {
	case 0:
		return 0, cloneAtSource
	case syscall.EOPNOTSUPP, syscall.ENOTTY, syscall.ENOSYS, syscall.EINVAL:
		return int(errno), cloneUnsupportedMade
	}
	return int(errno), cloneFailedMade
}
