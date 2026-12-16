package v1

import (
	"os"
	"syscall"
	"unsafe"
)

// statfsUnit is the byte size of one of st's blocks on macOS: its
// block size (as hostfs.Statfs reads it; Darwin has no fragment size).
func statfsUnit(st *syscall.Statfs_t) int64 {
	return int64(st.Bsize)
}

// syncDataFile flushes f's data: f.Sync invokes fcntl(F_FULLFSYNC) with
// Go's ENOTSUP -> fsync fallback.
func syncDataFile(f *os.File) error { return f.Sync() }

// physicalPath is the path macOS gives for f's descriptor (F_GETPATH),
// else path resolved (absResolved).
func physicalPath(f *os.File, path string) string {
	var buf [1024]byte // MAXPATHLEN
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, f.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	if errno == 0 {
		for i, b := range buf {
			if b == 0 {
				return string(buf[:i])
			}
		}
	}
	return absResolved(path)
}
