//go:build linux || darwin

package v1

import (
	"io"
	"os"
	"syscall"
)

// readyNow reports whether a read of r returns at once: r is a file whose
// descriptor select(2) finds readable now (bytes or its end are waiting;
// a regular file always is). Any other reader, or a descriptor past
// select's set, may wait: the lineReader reads it on its read goroutine,
// so a stop still ends the wait. The descriptor is reached through
// SyscallConn, not Fd, which would set a pollable file blocking. A second
// reader of the same pipe, outside this process, may take the bytes
// between the select and the read; then that read waits on the task.
func readyNow(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	c, err := f.SyscallConn()
	if err != nil {
		return false
	}
	ready := false
	_ = c.Control(func(fd uintptr) { ready = readable(int(fd)) })
	return ready
}

// readable is whether select(2) with a zero timeout finds fd readable.
func readable(fd int) bool {
	var set syscall.FdSet
	// The set is 1024 bits in words of 32 or 64 (by port).
	w := 1024 / len(set.Bits)
	if fd < 0 || fd >= w*len(set.Bits) {
		return false
	}
	set.Bits[fd/w] |= 1 << (fd % w)
	var zero syscall.Timeval
	if selectRead(fd+1, &set, &zero) != nil {
		return false
	}
	return set.Bits[fd/w]&(1<<(fd%w)) != 0
}
