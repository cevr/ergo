package v1

import (
	"strconv"
	"strings"
)

// The pure bodies of std fs's mapped texts (wf10 MAPPED): a Mapped held in
// memory and the copy of a text. Mapped and FSMapFile are in host.go.

// FSMapText is the body of fs.MapText: a Mapped whose text is text, held
// in memory. Its Close releases nothing.
//
//ergo:pure
//ergo:wait none
func FSMapText(text string) *Mapped { return &Mapped{text: text} }

// FSClone is the body of fs.Clone: a copy of the text t, which outlives
// the Mapped t borrows.
//
//ergo:pure
//ergo:wait none
func FSClone(t string) string { return strings.Clone(t) }

// ShmFailed is fs.ShmFailed: an operation on a shared-memory object failed
// because it was closed, its span was outside the object, or the host
// refused the call.
type ShmFailed struct{ Reason string }

// Error is the failure's text: its Ergo name and fields, as the lowering
// writes a record's.
func (e ShmFailed) Error() string { return "fs.ShmFailed{Reason:" + e.Reason + "}" }

// FSHostShm is fs.Shm on the Go route: an anonymous read-write shared
// memory file, owned by one Shm and closed once. On the native route the
// same extern type is the Ergo-bodied handle state shmBody.
type FSHostShm struct {
	slot   int
	path   string
	size   int
	closed bool
}

// shmNext names a fresh shared-memory file in the process's temporary
// directory; fileHandles' lock protects it and shmDupSlots.
var shmNext int

// shmDupSlots maps a descriptor DupFD returned to the file-table slot that
// owns its open file, so FSHostShmCloseFD closes it once.
var shmDupSlots = map[int]int{}

// runtimeOnly implements fs.Shm's private operation.
func (*FSHostShm) runtimeOnly() {}

// FSHostShmCreate is the body of fs.CreateShm: a new anonymous
// shared-memory object of size bytes, backed by an unlinked temporary
// file on every host.
//
//ergo:host
//ergo:wait none
func FSHostShmCreate(name string, size int) (*FSHostShm, error) {
	if size <= 0 {
		return nil, ShmFailed{Reason: "invalid shared-memory size"}
	}
	base := OSGetenv("TMPDIR")
	if base == "" {
		base = "/tmp"
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	var path string
	var slot int
	var errno int
	for i := 0; i < 100; i++ {
		fileHandles.Lock()
		shmNext++
		n := shmNext
		fileHandles.Unlock()
		path = base + "ergo-shm-" + strconv.Itoa(OSPid()) + "-" + strconv.Itoa(n)
		slot, errno = FSHostFileOp(0, path, 0o600, 0)
		if errno == 0 || errno != 17 {
			break
		}
	}
	if errno != 0 {
		return nil, ShmFailed{Reason: "create shm: " + OSErrnoGoText(errno)}
	}
	f := fileHandle(slot)
	if f == nil {
		FSHostRemove(path)
		return nil, ShmFailed{Reason: "create shm: lost file handle"}
	}
	if err := f.Truncate(int64(size)); err != nil {
		takeFile(slot)
		_ = f.Close()
		FSHostRemove(path)
		return nil, ShmFailed{Reason: fsReason(err)}
	}
	return &FSHostShm{slot: slot, path: path, size: size}, nil
}

// Size is the size in bytes of the shared-memory object.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) Size() (int, error) {
	fileHandles.Lock()
	defer fileHandles.Unlock()
	if s.closed {
		return 0, ShmFailed{Reason: "use of closed Shm"}
	}
	return s.size, nil
}

// Resize changes the shared-memory object's size in bytes.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) Resize(size int) error {
	if size <= 0 {
		return ShmFailed{Reason: "invalid shared-memory size"}
	}
	fileHandles.Lock()
	defer fileHandles.Unlock()
	if s.closed {
		return ShmFailed{Reason: "use of closed Shm"}
	}
	f := fileHandles.held[s.slot]
	if f == nil {
		return ShmFailed{Reason: "use of closed Shm"}
	}
	if err := f.Truncate(int64(size)); err != nil {
		return ShmFailed{Reason: fsReason(err)}
	}
	s.size = size
	return nil
}

// DupFD returns a close-on-exec duplicate of the shared-memory descriptor.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) DupFD() (int, error) {
	fileHandles.Lock()
	closed := s.closed
	path := s.path
	fileHandles.Unlock()
	if closed {
		return -1, ShmFailed{Reason: "use of closed Shm"}
	}
	slot, errno := FSHostFileOp(0, path, 0, 2)
	if errno != 0 {
		return -1, ShmFailed{Reason: "duplicate shm: " + OSErrnoGoText(errno)}
	}
	f := fileHandle(slot)
	if f == nil {
		return -1, ShmFailed{Reason: "duplicate shm: lost file handle"}
	}
	raw := int(f.Fd())
	fileHandles.Lock()
	shmDupSlots[raw] = slot
	fileHandles.Unlock()
	return raw, nil
}

// Write copies src into the shared-memory object at off.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) Write(off int, src string) error {
	fileHandles.Lock()
	defer fileHandles.Unlock()
	if s.closed {
		return ShmFailed{Reason: "use of closed Shm"}
	}
	if off < 0 || off > s.size || len(src) > s.size-off {
		return ShmFailed{Reason: "write outside the shared-memory span"}
	}
	if len(src) == 0 {
		return nil
	}
	f := fileHandles.held[s.slot]
	if f == nil {
		return ShmFailed{Reason: "use of closed Shm"}
	}
	if _, err := f.WriteAt([]byte(src), int64(off)); err != nil {
		return ShmFailed{Reason: fsReason(err)}
	}
	return nil
}

// WriteBGRA copies the RGBA rectangle (x0,y0)-(x1,y1) of a frame srcW
// pixels wide to the destination buffer at byte dstOff with row stride
// dstStride, swapping R and B to little-endian ARGB8888.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) WriteBGRA(dstOff int, dstStride int, rgba string, srcW int, x0 int, y0 int, x1 int, y1 int) error {
	fileHandles.Lock()
	closed := s.closed
	size := s.size
	fileHandles.Unlock()
	if closed {
		return ShmFailed{Reason: "use of closed Shm"}
	}
	if dstOff < 0 || dstStride <= 0 || srcW <= 0 || x0 < 0 || y0 < 0 || x1 < x0 || y1 < y0 || x1 > srcW {
		return ShmFailed{Reason: "invalid WriteBGRA rectangle"}
	}
	if x1 == x0 || y1 == y0 {
		return nil
	}
	if (y1-1)*srcW*4+x1*4 > len(rgba) {
		return ShmFailed{Reason: "WriteBGRA source outside the frame"}
	}
	if x1*4 > dstStride {
		return ShmFailed{Reason: "WriteBGRA destination outside its stride"}
	}
	last := dstOff + (y1-1)*dstStride + x1*4
	if last > size {
		return ShmFailed{Reason: "WriteBGRA destination outside the shared-memory span"}
	}
	for y := y0; y < y1; y++ {
		row := make([]byte, (x1-x0)*4)
		base := (y*srcW + x0) * 4
		for c := 0; c < x1-x0; c++ {
			at := base + c*4
			row[c*4+0] = rgba[at+2]
			row[c*4+1] = rgba[at+1]
			row[c*4+2] = rgba[at]
			row[c*4+3] = rgba[at+3]
		}
		if err := s.Write(dstOff+y*dstStride+x0*4, string(row)); err != nil {
			return err
		}
	}
	return nil
}

// Read copies n bytes of the shared-memory object at off.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) Read(off int, n int) (string, error) {
	fileHandles.Lock()
	defer fileHandles.Unlock()
	if s.closed {
		return "", ShmFailed{Reason: "use of closed Shm"}
	}
	if off < 0 || n < 0 || off > s.size || n > s.size-off {
		return "", ShmFailed{Reason: "read outside the shared-memory span"}
	}
	if n == 0 {
		return "", nil
	}
	text, errno := FSHostReadFile(s.path)
	if errno != 0 {
		return "", ShmFailed{Reason: "read shm: " + OSErrnoGoText(errno)}
	}
	if off+n > len(text) {
		return "", ShmFailed{Reason: "read outside the shared-memory span"}
	}
	return text[off : off+n], nil
}

// Close releases the shared-memory object once; a second Close does nothing.
//
//ergo:host
//ergo:wait none
func (s *FSHostShm) Close() {
	fileHandles.Lock()
	if s.closed {
		fileHandles.Unlock()
		return
	}
	s.closed = true
	f := fileHandles.held[s.slot]
	delete(fileHandles.held, s.slot)
	path := s.path
	fileHandles.Unlock()
	if f != nil {
		_ = f.Close()
	}
	if path != "" {
		FSHostRemove(path)
	}
}

// FSHostShmRaw is the native c-row handle twin of the Go route's raw shm
// functions; the Go route's fs.Shm uses FSHostShm directly.
type FSHostShmRaw struct{ shm *FSHostShm }

// runtimeOnly implements shmRaw's private operation.
func (*FSHostShmRaw) runtimeOnly() {}

// FSHostShmRawCreate is shmRawCreate on the Go route.
//
//ergo:host
//ergo:wait none
func FSHostShmRawCreate(size int) *FSHostShmRaw {
	s, err := FSHostShmCreate("", size)
	if err != nil {
		return nil
	}
	return &FSHostShmRaw{shm: s}
}

// Resize is shmRaw.Resize on the Go route.
//
//ergo:host
//ergo:wait none
func (r *FSHostShmRaw) Resize(size int) int {
	if r == nil || r.shm == nil {
		return -9
	}
	if err := r.shm.Resize(size); err != nil {
		return -22
	}
	return 0
}

// DupFD is shmRaw.DupFD on the Go route.
//
//ergo:host
//ergo:wait none
func (r *FSHostShmRaw) DupFD() int {
	if r == nil || r.shm == nil {
		return -9
	}
	fd, err := r.shm.DupFD()
	if err != nil {
		return -9
	}
	return fd
}

// Write is shmRaw.Write on the Go route.
//
//ergo:host
//ergo:wait none
func (r *FSHostShmRaw) Write(off int, src string) int {
	if r == nil || r.shm == nil {
		return -9
	}
	if err := r.shm.Write(off, src); err != nil {
		return -9
	}
	return 0
}

// Close is shmRaw.Close on the Go route.
//
//ergo:host
//ergo:wait none
func (r *FSHostShmRaw) Close() {
	if r == nil || r.shm == nil {
		return
	}
	r.shm.Close()
}

// FSHostShmCloseFD closes a raw descriptor that DupFD returned, once,
// returning its errno or 0.
//
//ergo:host
//ergo:wait none
func FSHostShmCloseFD(fd int) int {
	fileHandles.Lock()
	slot, ok := shmDupSlots[fd]
	if ok {
		delete(shmDupSlots, fd)
	}
	fileHandles.Unlock()
	if !ok {
		return 9
	}
	f := takeFile(slot)
	if f == nil {
		return 0
	}
	if err := f.Close(); err != nil {
		return hostErrno(err)
	}
	return 0
}
