//go:build !linux && !darwin

package v1

import "syscall"

// cloneFile has no copy-on-write clone to call on this host (Linux has
// FICLONE, fs_clone_linux.go; macOS has clonefile, fs_clone_darwin.go):
// ENOSYS with nothing made, never a byte copy.
func cloneFile(from string, to string) (int, int) {
	return int(syscall.ENOSYS), cloneUnsupportedNoMade
}
