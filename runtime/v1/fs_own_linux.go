//go:build linux && (amd64 || arm64)

package v1

import (
	"runtime"
	"syscall"
	"unsafe"
)

const (
	// linuxFSIocFiemap is _IOWR('f', 11, struct fiemap) with the 32-byte
	// struct fiemap header of linux/fiemap.h.
	linuxFSIocFiemap     = 0xC020660B
	linuxFiemapLast      = 0x00000001
	linuxFiemapShared    = 0x00002000
	linuxFiemapBatchSize = 64
)

type linuxFiemapExtent struct {
	Logical    uint64
	Physical   uint64
	Length     uint64
	reserved64 [2]uint64
	Flags      uint32
	reserved   [3]uint32
}

type linuxFiemap struct {
	Start         uint64
	Length        uint64
	Flags         uint32
	MappedExtents uint32
	ExtentCount   uint32
	reserved      uint32
	Extents       [linuxFiemapBatchSize]linuxFiemapExtent
}

// sharedExtentBytes sums the lengths of the extents FIEMAP flags shared
// for the regular file at path, which must still be the object (dev, ino)
// the caller read. ok is false when the file cannot be opened, was
// replaced, or its file system has no extent map.
func sharedExtentBytes(path string, dev uint64, ino uint64) (int, bool) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return 0, false
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if syscall.Fstat(fd, &st) != nil || uint64(st.Dev) != dev || uint64(st.Ino) != ino || st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return 0, false
	}
	var m linuxFiemap
	shared := uint64(0)
	start := uint64(0)
	for {
		m = linuxFiemap{Start: start, Length: ^uint64(0) - start, ExtentCount: linuxFiemapBatchSize}
		if !callLinuxFiemap(fd, &m) {
			return 0, false
		}
		n := int(m.MappedExtents)
		if n == 0 {
			break
		}
		n = min(n, linuxFiemapBatchSize)
		for i := range n {
			if m.Extents[i].Flags&linuxFiemapShared != 0 {
				shared += m.Extents[i].Length
			}
		}
		last := m.Extents[n-1]
		next := last.Logical + last.Length
		if last.Flags&linuxFiemapLast != 0 || next <= start {
			break
		}
		start = next
	}
	return int(shared), true
}

// callLinuxFiemap runs FS_IOC_FIEMAP on fd into m.
func callLinuxFiemap(fd int, m *linuxFiemap) bool {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), linuxFSIocFiemap, uintptr(unsafe.Pointer(m)))
	runtime.KeepAlive(m)
	return errno == 0
}
