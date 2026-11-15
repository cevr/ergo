package toolchain

import (
	"encoding/binary"
	"os"
	"syscall"
	"testing"
	"unsafe"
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

// ownBytes is the bytes of the file at path's extents that it shares with
// no other file (FIEMAP; an extent without FIEMAP_EXTENT_SHARED).
func ownBytes(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	const (
		fsIocFiemap  = 0xC020660B
		flagSync     = 0x1
		extentLast   = 0x1
		extentShared = 0x2000
		header       = 32
		extentSize   = 56
		perCall      = 256
	)
	le := binary.LittleEndian
	var own int64
	var start uint64
	for {
		buf := make([]byte, header+perCall*extentSize)
		le.PutUint64(buf[0:], start)
		le.PutUint64(buf[8:], ^uint64(0)-start)
		le.PutUint32(buf[16:], flagSync)
		le.PutUint32(buf[24:], perCall)
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), fsIocFiemap, uintptr(unsafe.Pointer(&buf[0]))); errno != 0 {
			return 0, errno
		}
		n := int(le.Uint32(buf[20:]))
		if n == 0 {
			return own, nil
		}
		for i := range n {
			e := buf[header+i*extentSize:]
			logical, length, flags := le.Uint64(e[0:]), le.Uint64(e[16:]), le.Uint32(e[40:])
			if flags&extentShared == 0 {
				own += int64(length)
			}
			if flags&extentLast != 0 {
				return own, nil
			}
			start = logical + length
		}
	}
}
