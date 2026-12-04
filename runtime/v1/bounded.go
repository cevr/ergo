package v1

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"unsafe"

	"github.com/cevr/ergo/runtime/rt"
)

// The bodies of std fs's bounded mapping (CAP-FILE): MapBounded opens a
// file once, checks the open descriptor (regular, at most a limit), and
// maps it, keeping the file's identity and its path as the host names it,
// so a file swapped in after a stat by path is never read, and a later
// path is compared with the file that was read (SameAs).

// NotRegular is fs.NotRegular: MapBounded's failure for a path that is
// not a regular file (a directory, a pipe, a device).
type NotRegular struct{ Path string }

// Error is the failure's text, as NotFound's is.
func (e NotRegular) Error() string { return "fs.NotRegular{Path:" + e.Path + "}" }

// TooLarge is fs.TooLarge: MapBounded's failure for a file of more than
// Limit bytes; Size is the file's size when it was opened.
type TooLarge struct {
	Path  string
	Size  int
	Limit int
}

// Error is the failure's text, as NotFound's is.
func (e TooLarge) Error() string {
	return "fs.TooLarge{Path:" + e.Path + " Size:" + strconv.Itoa(e.Size) + " Limit:" + strconv.Itoa(e.Limit) + "}"
}

// FSMapBounded is the body of fs.MapBounded: the Mapped of the regular
// file at path, of at most limit bytes. It opens the file non-blocking (a
// pipe put at path never blocks the open), describes the open descriptor,
// and fails NotRegular for any file but a regular one and TooLarge for
// one over limit, before anything is read. The Mapped keeps the file's
// identity (SameAs) and the path the host gives for the descriptor
// (PhysicalPath).
//
//ergo:host
//ergo:wait none
func FSMapBounded(path string, limit int) (*Mapped, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fsErr(path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fsErr(path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, NotRegular{Path: path}
	}
	size := info.Size()
	if size > int64(limit) || int64(int(size)) != size {
		return nil, TooLarge{Path: path, Size: int(size), Limit: limit}
	}
	m := &Mapped{phys: physicalPath(f, path)}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		m.dev, m.ino, m.known = uint64(st.Dev), uint64(st.Ino), true
	}
	if size == 0 {
		return m, nil
	}
	data, err := fsMap(f, int(size))
	if err != nil {
		return nil, Failed{Path: path, Reason: err.Error()}
	}
	m.text, m.data = unsafe.String(&data[0], len(data)), data
	m.id = rt.MapRegister(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), path)
	return m, nil
}

// FSSameAs is the body of fs.SameAs: whether the file at path, its links
// followed (as fs.SameFile reads a path), is the file m was mapped from.
// A Mapped that kept no identity (MapText, MapFile) is the same as no
// file. The path comes first: the reach of the host is the Stat of path,
// whose authority is the fs.Host fs.SameAs takes; m is a value the call
// only reads, so Mapped stays a value and no host provider (stdlib.md,
// Host packages).
//
//ergo:host
//ergo:wait none
func FSSameAs(path string, m *Mapped) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, fsErr(path, err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && m.known && uint64(st.Dev) == m.dev && uint64(st.Ino) == m.ino, nil
}

// FSHostOpenBounded is the primitive std fs's mapBoundedHost is written
// over on a backend with no mapping of its own (native.externs): it opens
// the file at path once, non-blocking, and describes the open descriptor:
// its text (read whole, and only for a regular file of at most limit
// bytes), size, mode, device, inode and physical path, and the errno of
// the open, the describe or the read (0 on success). The file read is the
// file described, as FSMapBounded's is: no stat by path comes between.
//
//ergo:host
//ergo:wait none
func FSHostOpenBounded(path string, limit int) (string, int, int, int, int, string, int) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", 0, 0, 0, 0, "", hostErrno(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, 0, 0, 0, "", hostErrno(err)
	}
	st := info.Sys().(*syscall.Stat_t)
	size, mode, dev, ino := int(st.Size), int(st.Mode), int(st.Dev), int(st.Ino)
	if !info.Mode().IsRegular() || size > limit {
		return "", size, mode, dev, ino, "", 0
	}
	// A file cut short since it was described gives the bytes it still
	// holds (Go's mapping faults on the missing pages instead).
	buf := make([]byte, size)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", size, mode, dev, ino, "", hostErrno(err)
	}
	return string(buf[:n]), size, mode, dev, ino, physicalPath(f, path), 0
}

// FSHostMappedOf is a Mapped of text, held in memory, that keeps the
// identity dev, ino and the physical path phys of the file it was read
// from: MapBounded's on a backend that reads the file (mapBoundedHost).
//
//ergo:wait none
func FSHostMappedOf(text string, dev int, ino int, phys string) *Mapped {
	return &Mapped{text: text, phys: phys, dev: uint64(dev), ino: uint64(ino), known: true}
}

// FSHostMappedID is the identity m keeps: whether it keeps one (a Mapped
// of MapBounded), and the file's device and inode.
//
//ergo:wait none
func FSHostMappedID(m *Mapped) (bool, int, int) {
	return m.known, int(m.dev), int(m.ino)
}

// Size is the length of the mapped text in bytes: the file's size when it
// was opened.
//
//ergo:wait none
func (m *Mapped) Size() int { return len(m.text) }

// PhysicalPath is the absolute path the host gave for the file when it
// was opened by MapBounded (its links resolved), or "" for a Mapped that
// MapText or MapFile made.
//
//ergo:wait none
func (m *Mapped) PhysicalPath() string { return m.phys }

// absResolved is path with its links resolved and made absolute: the
// physical path where the host has no name for a descriptor.
func absResolved(path string) string {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		p = path
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
