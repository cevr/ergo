//go:build darwin

package v1

import "syscall"

// selectRead is select(2) over the read set r, which it leaves holding the
// readable descriptors.
func selectRead(nfd int, r *syscall.FdSet, timeout *syscall.Timeval) error {
	return syscall.Select(nfd, r, nil, nil, timeout)
}
