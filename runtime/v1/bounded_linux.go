package v1

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// statfsUnit is the byte size of one of st's blocks on Linux: the
// fragment size when the kernel gives one, else the block size (as
// hostfs.Statfs reads it).
func statfsUnit(st *syscall.Statfs_t) int64 {
	if st.Frsize > 0 {
		return st.Frsize
	}
	return st.Bsize
}

// syncDataFile flushes f's data and the metadata needed to read it
// (fdatasync), retrying EINTR.
func syncDataFile(f *os.File) error {
	for {
		err := syscall.Fdatasync(int(f.Fd()))
		if err != syscall.EINTR {
			return err
		}
	}
}

// physicalPath is the path Linux gives for f's descriptor
// (/proc/self/fd), else path resolved (absResolved).
func physicalPath(f *os.File, path string) string {
	if p, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(f.Fd()))); err == nil && filepath.IsAbs(p) {
		return p
	}
	return absResolved(path)
}
