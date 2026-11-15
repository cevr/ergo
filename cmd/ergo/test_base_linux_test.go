package main

import (
	"os"
	"syscall"
	"testing"
)

// noCloneDir is a new directory on a tmpfs (/dev/shm), a file system
// that cannot clone a file; the test is skipped where there is none.
func noCloneDir(t *testing.T) string {
	t.Helper()
	const tmpfsMagic = 0x01021994
	var fs syscall.Statfs_t
	if err := syscall.Statfs("/dev/shm", &fs); err != nil || fs.Type != tmpfsMagic {
		t.Skip("no tmpfs at /dev/shm")
	}
	dir, err := os.MkdirTemp("/dev/shm", "ergo-noclone-")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
