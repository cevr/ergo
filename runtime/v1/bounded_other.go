//go:build !linux && !darwin

package v1

import (
	"os"
	"syscall"
)

// statfsUnit is the byte size of one of st's blocks on this host: its
// block size (as FreeBSD's hostfs.Statfs reads it; FreeBSD has no
// fragment size).
func statfsUnit(st *syscall.Statfs_t) int64 {
	return int64(st.Bsize)
}

// syncDataFile flushes f's data: f.Sync on this host.
func syncDataFile(f *os.File) error { return f.Sync() }

// physicalPath is path resolved (absResolved): this host has no name for
// a descriptor that the runtime reads.
func physicalPath(_ *os.File, path string) string { return absResolved(path) }
