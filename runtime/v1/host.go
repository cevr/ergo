package v1

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"iter"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/cevr/ergo/runtime/rt"
	"github.com/cevr/ergo/runtime/v1/hostfs"
)

// The bodies of std os (docs/spec/stdlib.md, host packages). Each is a
// top-level function of basic and slice types with no hidden argument, so
// BodyOf binds it as written. The names carry their std package, because
// the lowering keys runtime bindings by bare name. They read the host
// process, so none is pure.

// Exit is os.Exit, the failure that ends main with status Code. When it is
// main's only reason, report writes Message verbatim (docs/spec/runtime.md,
// Exit causes). It is a record of a v1 package, so the lowering binds
// os.Exit to this Go type (docs/spec/stdlib.md, Types 4).
type Exit struct {
	Code    Code
	Message string
}

// Code is os.Code, an exit status, which os.ergo's declaration names as
// its Go type (docs/spec/stdlib.md, The body contract). The refinement
// (1..125 or 129..192) is the checker's; reportExit holds a Code outside
// it to 1.
type Code int

// Error is the failure's text: its Ergo name and fields, as the lowering
// writes a record's. report writes it when Exit is not main's only reason.
func (e Exit) Error() string {
	return "os.Exit{Code:" + strconv.Itoa(int(e.Code)) + " Message:" + e.Message + "}"
}

// OSArgs is the body of os.Host's Args: the arguments after the program
// name, in a fresh slice. A process started with no argv at all has none.
//
//ergo:host
//ergo:wait none
func OSArgs() []string {
	if len(os.Args) < 2 {
		return []string{}
	}
	return append([]string{}, os.Args[1:]...)
}

// OSHasEnv reports whether the environment variable key is set, even to
// the empty string.
//
//ergo:host
//ergo:wait none
func OSHasEnv(key string) bool {
	_, ok := os.LookupEnv(key)
	return ok
}

// OSGetenv is the value of the environment variable key; it is empty when
// key is unset, so os.Host's Getenv asks OSHasEnv first.
//
//ergo:host
//ergo:wait none
func OSGetenv(key string) string { return os.Getenv(key) }

// OSNumCPU is the body of os.NumCPU: the number of processors this
// process may run on, at least 1 (Go's runtime.NumCPU).
//
//ergo:host
//ergo:wait none
func OSNumCPU() int { return runtime.NumCPU() }

// OSEnviron is the body of os.Process.Environ on the host, the one place
// a program reads this process's whole environment. It gives a fresh map
// with the same values as os.Getenv.
//
//ergo:host
//ergo:wait none
func OSEnviron() map[string]string {
	entries := os.Environ()
	env := make(map[string]string, len(entries))
	for _, kv := range entries {
		if name, value, ok := strings.Cut(kv, "="); ok && name != "" {
			env[name] = value
		}
	}
	return env
}

// NoWorkdir is os.NoWorkdir: the host cannot name the process's working
// directory. It is a record of a v1 package, so the lowering binds
// os.NoWorkdir to this Go type (docs/spec/stdlib.md, Types 4).
type NoWorkdir struct{ Message string }

// Error is the failure's text: its Ergo name and fields, as the lowering
// writes a record's.
func (e NoWorkdir) Error() string { return "os.NoWorkdir{Message:" + e.Message + "}" }

// OSGetwd is the body of os.Host's Getwd: the working directory, an
// absolute path (Go's os.Getwd). Every error of os.Getwd is NoWorkdir with
// Go's text, so the Ergo row holds it whole.
//
// It fails with NoWorkdir when the working directory has been removed, on
// every host. Go's os.Getwd does not promise that: Linux's getcwd fails,
// but darwin's gives the removed directory's old path. So the path it
// gives must name the same file as ".", or the directory is gone. The
// usual path costs what os.Getwd costs: an absolute $PWD that names "."
// is the answer (os.Getwd's own first step, with the same two stats), and
// only a process whose $PWD does not name "." pays os.Getwd and one more
// stat.
//
//ergo:host
//ergo:wait none
func OSGetwd() (string, error) {
	dot, err := os.Stat(".")
	if err != nil {
		return "", NoWorkdir{Message: err.Error()}
	}
	if pwd := os.Getenv("PWD"); strings.HasPrefix(pwd, "/") {
		if named, err := os.Stat(pwd); err == nil && os.SameFile(named, dot) {
			return pwd, nil
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", NoWorkdir{Message: err.Error()}
	}
	named, err := os.Stat(dir)
	if err != nil {
		return "", NoWorkdir{Message: err.Error()}
	}
	if !os.SameFile(named, dot) {
		return "", NoWorkdir{Message: "getwd: " + dir + " no longer names the working directory"}
	}
	return dir, nil
}

// The bodies of std fs (docs/spec/stdlib.md, fs). Each reads or writes
// the host file system and returns one of the three failures below, so
// none is pure. No body keeps a file open after it returns.

// NotFound is fs.NotFound: no file is at Path. It is a record of a v1
// package, so the lowering binds fs.NotFound to this Go type
// (docs/spec/stdlib.md, Types 4).
type NotFound struct{ Path string }

// Error is the failure's text: its Ergo name and fields, as the lowering
// writes a record's.
func (e NotFound) Error() string { return "fs.NotFound{Path:" + e.Path + "}" }

// Denied is fs.Denied: the process may not read Path.
type Denied struct{ Path string }

// Error is the failure's text, as NotFound's is.
func (e Denied) Error() string { return "fs.Denied{Path:" + e.Path + "}" }

// Failed is fs.Failed: any other failure at Path. Reason is the host's
// text for it without the operation and the path.
type Failed struct {
	Path   string
	Reason string
}

// Error is the failure's text, as NotFound's is.
func (e Failed) Error() string { return "fs.Failed{Path:" + e.Path + " Reason:" + e.Reason + "}" }

// CrossDevice is fs.CrossDevice: a hard link from From to To cannot be
// made, because the two paths are on different file systems (EXDEV).
type CrossDevice struct {
	From string
	To   string
}

// Error is the failure's text, as NotFound's is.
func (e CrossDevice) Error() string { return "fs.CrossDevice{From:" + e.From + " To:" + e.To + "}" }

// Info is fs.Info: the last element of a path, its size in bytes,
// whether it is a directory, and its permission bits.
type Info struct {
	Name string
	Size int
	Dir  bool
	Perm int
}

// fsErr is the std fs failure of err, a failure of an operation at path:
// NotFound for fs.ErrNotExist, Denied for fs.ErrPermission, and Failed
// with the cause of a *fs.PathError or *os.LinkError (or err's text)
// otherwise.
func fsErr(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return NotFound{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return Denied{Path: path}
	}
	return Failed{Path: path, Reason: fsReason(err)}
}

// fsReason is the host's text for err without the operation and the
// paths: the cause of a *fs.PathError or *os.LinkError, else err's text.
func fsReason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Err.Error()
	}
	return err.Error()
}

// FSReadFile is the body of fs.Host's ReadFile: the whole file at path as
// text.
//
//ergo:host
//ergo:wait none
func FSReadFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fsErr(path, err)
	}
	return string(data), nil
}

// MappedText is the Go type of std fs's Text, a borrow of a Mapped's text:
// an alias of string, so every string operation reads it as one. fs
// declares Text by naming it (extern go …/runtime/v1.MappedText), so the
// checker's borrow rule and the lowering read that declaration, not the
// package's path: a copy of fs lowers and checks as fs (STD-COPY-SAME).
type MappedText = string

// Mapped is fs.Mapped: the text of a file read through a read-only shared
// mapping of it (FSMapFile), or a text held in memory (FSMapText). Close
// unmaps it. Its methods take no hidden argument.
//
// Safety invariant (unsafe.String in FSMapFile): the bytes text points at
// never change and stay mapped while anything reads text. The mapping is
// PROT_READ, so no store through it is possible; Close alone unmaps it,
// once. The checker keeps every read before Close: text reaches the
// program only as an fs.Text, a borrow of its Mapped that no record,
// collection, result, send or escaping frame holds and whose every use is
// a use of the Mapped, so no use follows Close (types.md, Borrows 8;
// TestMappedTextModel). fs.Clone copies a text into a string that may
// outlive it. TestFSMappedKeepsItsInvariant checks the protection, the
// text, and that Close unmaps.
//
// The host keeps one fact out of the program's reach: a file truncated by
// another process while it is mapped faults on the next read of a missing
// page (SIGBUS). The mapping is registered with rt (MapRegister), so a
// task that reads it panics on the fault instead of crashing, and the
// defect names the file (rt.MappedFault; TestMappedTruncationIsADefect).
type Mapped struct {
	text string
	data []byte // the mapping; nil for a text in memory or an unmapped one
	id   uint64 // the rt registration of data
	// The file's identity and physical path, kept by MapBounded alone
	// (bounded.go): known is false for MapFile and MapText.
	phys     string
	dev, ino uint64
	known    bool
}

// Text is the mapped text.
//
//ergo:wait none
func (m *Mapped) Text() string { return m.text }

// Close unmaps the mapping, once: a second Close does nothing.
//
//ergo:host
//ergo:wait none
func (m *Mapped) Close() {
	if m.data == nil {
		return
	}
	rt.MapUnregister(m.id)
	data := m.data
	m.data, m.text = nil, ""
	fsUnmap(data)
}

// FSMapFile is the body of fs.MapFile: the Mapped of the whole file at
// path, read through a read-only shared mapping of the file, not copied.
// A large file costs no read and no heap: the text is the page cache's
// bytes, faulted in as they are first read.
//
// An empty file maps nothing and its text is "". A directory fails as
// FSReadFile fails for it, and any other file that is not regular (a
// pipe, a device) is read as FSReadFile reads it, into memory.
//
//ergo:host
//ergo:wait none
func FSMapFile(path string) (*Mapped, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fsErr(path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fsErr(path, err)
	}
	if !info.Mode().IsRegular() {
		text, err := FSReadFile(path)
		if err != nil {
			return nil, err
		}
		return &Mapped{text: text}, nil
	}
	size := info.Size()
	if size == 0 {
		return &Mapped{}, nil
	}
	if int64(int(size)) != size {
		return nil, Failed{Path: path, Reason: "file too large"}
	}
	data, err := fsMap(f, int(size))
	if err != nil {
		return nil, Failed{Path: path, Reason: err.Error()}
	}
	m := &Mapped{text: unsafe.String(&data[0], len(data)), data: data}
	m.id = rt.MapRegister(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), path)
	return m, nil
}

// FSReadDir is the body of fs.Host's ReadDir: the names of the entries of
// the directory at path, sorted by name (Go's os.ReadDir sorts them).
//
//ergo:host
//ergo:wait none
func FSReadDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fsErr(path, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, nil
}

// FSStat is the body of fs.Host's Stat: the file at path, after symbolic
// links.
//
//ergo:host
//ergo:wait none
func FSStat(path string) (Info, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return Info{}, fsErr(path, err)
	}
	return Info{Name: fi.Name(), Size: int(fi.Size()), Dir: fi.IsDir(), Perm: int(fi.Mode().Perm())}, nil
}

// Escapes is fs.Escapes: Path leaves the root of an fs.Root.
type Escapes struct{ Path string }

// Error is the failure's text, as NotFound's is.
func (e Escapes) Error() string { return "fs.Escapes{Path:" + e.Path + "}" }

// HostRoot is fs.HostRoot, the host's fs.Root: the directory opened once
// by FSOpenRoot, held until the acquiring frame ends. A rename or a
// replacement of its original name never changes that directory.
// os.Root resolves every
// element with openat below the root's descriptor and reads each link
// itself, so a path or a link that leads out is refused in the same host
// operation that reads, never by a check before an ordinary read.
type HostRoot struct{ root *os.Root }

// FSOpenRoot is the body of fs.OpenRoot. Acquisition and registration on
// the caller's frame are one masked step. Until local resource tracking,
// the handle may be used only while this frame is alive.
//
//ergo:host
//ergo:wait none
func FSOpenRoot(s *Scope, dir string) (*HostRoot, error) {
	s = s.current()
	if s.ended {
		panic("fs.OpenRoot: the acquiring frame has returned")
	}
	return rt.AcquireInto(s.t, func() (*HostRoot, error) {
		r, err := os.OpenRoot(dir)
		if err != nil {
			return nil, fsErr(dir, err)
		}
		return &HostRoot{root: r}, nil
	}, func(r *HostRoot) {
		OnExit(s, func() { _ = r.root.Close() })
	})
}

// hostRooted marks the runtime's type as the one fs.HostRoot.
func (r *HostRoot) hostRooted() {}

// Name is the directory given to FSOpenRoot (os.Root.Name).
//
//ergo:wait none
func (r *HostRoot) Name(_ *rt.Task) string { return r.root.Name() }

// rootErrEscapes is the text of os.Root's unexported errPathEscapes; the
// host agreement tests pin it, so a Go release that changes it fails them.
const rootErrEscapes = "path escapes from parent"

// rootErr is the std fs failure of err at path: Escapes for a step out of
// the root, else fsErr's.
func rootErr(path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Err.Error() == rootErrEscapes {
		return Escapes{Path: path}
	}
	return fsErr(path, err)
}

// in runs f on the held root. Only the acquisition opens the directory.
func (r *HostRoot) in(path string, f func(*os.Root) error) error {
	if err := f(r.root); err != nil {
		return rootErr(path, err)
	}
	return nil
}

// ReadFile is the whole file at path below the root.
//
//ergo:host
//ergo:wait none
func (r *HostRoot) ReadFile(_ *rt.Task, path string) (string, error) {
	var text string
	err := r.in(path, func(root *os.Root) error {
		data, err := root.ReadFile(path)
		// The text is data itself, not a copy (HTTP-FAST-c9): the slice
		// ReadFile made is held by nothing else and is never written again.
		// A read under half the slice's room (a small file in os's
		// 512-byte minimum) is copied, so its text keeps only its bytes.
		text = unsafe.String(unsafe.SliceData(data), len(data))
		if len(data) < cap(data)/2 {
			text = string(data)
		}
		return err
	})
	return text, err
}

// ReadDir is the names of the entries of the directory path below the
// root, sorted by name.
//
//ergo:host
//ergo:wait none
func (r *HostRoot) ReadDir(_ *rt.Task, path string) ([]string, error) {
	var names []string
	err := r.in(path, func(root *os.Root) error {
		f, err := root.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		entries, err := f.ReadDir(-1)
		if err != nil {
			return err
		}
		names = make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		slices.Sort(names)
		return nil
	})
	return names, err
}

// Stat is the file at path below the root, after symbolic links; its Name
// is the last element of path as given.
//
//ergo:host
//ergo:wait none
func (r *HostRoot) Stat(_ *rt.Task, path string) (Info, error) {
	var info Info
	err := r.in(path, func(root *os.Root) error {
		fi, err := root.Stat(path)
		if err != nil {
			return err
		}
		info = Info{Name: fi.Name(), Size: int(fi.Size()), Dir: fi.IsDir(), Perm: int(fi.Mode().Perm())}
		return nil
	})
	return info, err
}

// beforeRename, when it is set, runs on the complete, closed new file of
// FSWriteFile just before the rename. An error from it stops the write at
// that point, as a crash there would, so a test sees the old file whole
// and the new file removed. Only tests set it.
var beforeRename func(tmp string) error

// FSWriteFile is the body of fs.Host's WriteFile: path holds text after
// it. It makes a new file in the directory of path (so the rename stays on
// one device), writes text, syncs it, gives it the mode of the file at
// path if there is one, closes it and renames it over path. So a reader
// sees the old text or the new, never a part. A new file is opened with
// mode 0666, so the umask applies, as for Go's os.WriteFile. On any
// failure the new file is removed. A symbolic link at path is followed,
// as Go's os.WriteFile and Effect's FileSystem.writeFile follow it: the
// file the link names gets the text and the link stays (a link to a
// missing name makes that file; a link to a directory is Failed "is a
// directory", as a directory is). The new file is made beside the file
// the link names, so the rename replaces that file, not the link.
//
//ergo:host
//ergo:wait none
func FSWriteFile(path string, text string) error {
	return writeFile(path, text, 0, false)
}

// FSWriteFileMode is the body of fs.Host's WriteFileMode: FSWriteFile,
// but the file at path ends with exactly the permission bits perm, also
// when a file was there. The new file is opened with perm (the umask can
// only narrow it), then given exactly perm before any byte is written, so
// no reader outside perm can open it at any point.
//
//ergo:host
//ergo:wait none
func FSWriteFileMode(path string, text string, perm int) error {
	return writeFile(path, text, fs.FileMode(perm)&fs.ModePerm, true)
}

// afterCreate, when it is set, runs on the new file of writeFile just
// after it is created, before its mode is set and before any byte is
// written. Only tests set it, to see the mode a file is created with.
var afterCreate func(tmp string)

// writeFile writes text to path through a new file renamed over it. With
// exact, the new file is created with perm and given exactly perm before
// it is written; otherwise it is created with 0666 less the umask and
// takes the mode of the file at path, if one is there.
func writeFile(path string, text string, perm fs.FileMode, exact bool) error {
	if err := writeFileErr(path, text, perm, exact); err != nil {
		return fsErr(path, err)
	}
	return nil
}

// writeFileErr is writeFile's host error, unwrapped: a directory at the
// followed path is EISDIR (fsErr's Failed "is a directory"), so
// FSHostWriteFile answers its errno.
func writeFileErr(path string, text string, perm fs.FileMode, exact bool) error {
	_, err := writeFileErrDest(path, text, perm, exact)
	return err
}

// writeFileErrDest is writeFileErr, also answering the path of the file
// it replaced (the link at path followed) for a durable write's parent
// directory sync.
func writeFileErrDest(path string, text string, perm fs.FileMode, exact bool) (string, error) {
	dest, err := followLink(path)
	if err != nil {
		return "", err
	}
	mode, keep := perm, exact
	switch fi, err := os.Stat(dest); {
	case err == nil && fi.IsDir():
		return "", syscall.EISDIR
	case err == nil && !exact:
		mode, keep = fi.Mode().Perm(), true
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	create := fs.FileMode(0o666)
	if exact {
		create = perm
	}
	f, err := createSibling(dest, create)
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	if afterCreate != nil {
		afterCreate(tmp)
	}
	if exact {
		// Before the first byte: the umask may have narrowed perm.
		err = f.Chmod(mode)
	}
	if err == nil {
		err = fillSibling(f, text, mode, keep && !exact)
	} else {
		_ = f.Close()
	}
	if err == nil && beforeRename != nil {
		err = beforeRename(tmp)
	}
	if err == nil {
		err = os.Rename(tmp, dest)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return dest, nil
}

// syncParentDir syncs the directory that holds dest, so a rename over dest
// is durable.
func syncParentDir(dest string) error {
	d, err := os.OpenFile(filepath.Dir(dest), os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// writeNewFileErr is WriteNewFile's host error, unwrapped: an exclusive
// create with exact perm, then the text, file sync, close and parent
// directory sync. A failure before the parent sync removes the file.
func writeNewFileErr(path string, text string, perm fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if err = f.Chmod(perm); err == nil {
		_, err = f.WriteString(text)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	return syncParentDir(path)
}

// syncFileErr is SyncFile's host error, unwrapped: a directory at path is
// EISDIR.
func syncFileErr(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	if fi.IsDir() {
		_ = f.Close()
		return syscall.EISDIR
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// syncDirErr is SyncDir's host error, unwrapped: a path that is not a
// directory is ENOTDIR.
func syncDirErr(path string) error {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// maxLinks is the most symbolic links followLink follows; one more is
// ELOOP, as for Linux's open.
const maxLinks = 40

// followLink is the path of the file that an open of path for writing
// reaches: while the last element of path is a symbolic link, it is the
// link's text, read relative to the directory of the link. It does not
// clean the path, so ".." after a linked directory stays the host's to
// resolve, as it is for open. A path that is no link, or that Lstat cannot
// read, is returned as it is; the Stat after it reports the failure.
func followLink(path string) (string, error) {
	for n := 0; ; n++ {
		fi, err := os.Lstat(path)
		if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
			return path, nil
		}
		if n == maxLinks {
			return "", &fs.PathError{Op: "open", Path: path, Err: syscall.ELOOP}
		}
		text, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(text) {
			text = path[:strings.LastIndexByte(path, os.PathSeparator)+1] + text
		}
		path = text
	}
}

// createSibling creates a new file beside path, named path.tmpN for a
// random N, with mode perm less the umask. It retries a name that exists.
func createSibling(path string, perm fs.FileMode) (*os.File, error) {
	for i := 0; ; i++ {
		name := path + ".tmp" + strconv.FormatUint(uint64(rand.Uint32()), 10)
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) && i < 100 {
			continue
		}
		return f, err
	}
}

// fillSibling writes text to f, syncs it, sets mode when keep is true, and
// closes f in every case.
func fillSibling(f *os.File, text string, mode fs.FileMode, keep bool) error {
	_, err := f.WriteString(text)
	if err == nil {
		err = f.Sync()
	}
	if err == nil && keep {
		err = f.Chmod(mode)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// FSMkdirAll is the body of fs.Host's MkdirAll: os.MkdirAll with mode
// 0777, so the umask applies. Its row has no NotFound, so a missing path
// (the empty path, or a parent removed during the call) is Failed with the
// host's reason.
//
//ergo:host
//ergo:wait none
func FSMkdirAll(path string) error {
	err := os.MkdirAll(path, 0o777)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return Failed{Path: path, Reason: fsReason(err)}
	}
	return fsErr(path, err)
}

// FSMkdirAllMode is the body of fs.Host's MkdirAllMode: FSMkdirAll, but
// each directory it makes is made with perm (the umask can only narrow
// it) and then given exactly perm. A directory that is there keeps its
// mode. Its row is FSMkdirAll's.
//
//ergo:host
//ergo:wait none
func FSMkdirAllMode(path string, perm int) error {
	err := mkdirAllExact(path, fs.FileMode(perm)&fs.ModePerm)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return Failed{Path: path, Reason: fsReason(err)}
	}
	return fsErr(path, err)
}

// mkdirAllExact makes path and each missing parent, as os.MkdirAll does,
// and gives each directory it makes exactly perm.
func mkdirAllExact(path string, perm fs.FileMode) error {
	if fi, err := os.Stat(path); err == nil {
		if fi.IsDir() {
			return nil
		}
		return &fs.PathError{Op: "mkdir", Path: path, Err: syscall.ENOTDIR}
	}
	trimmed := strings.TrimRight(path, string(os.PathSeparator))
	if parent := filepath.Dir(trimmed); trimmed != "" && parent != trimmed && parent != "." {
		if err := mkdirAllExact(parent, perm); err != nil {
			return err
		}
	}
	if err := os.Mkdir(path, perm); err != nil {
		// Another writer may have made it since the Stat.
		if fi, serr := os.Lstat(path); serr == nil && fi.IsDir() {
			return nil
		}
		return err
	}
	return os.Chmod(path, perm)
}

// FSAppendFile is the body of fs.Host's AppendFile: text at the end of
// the file at path, in one write of a file opened with O_APPEND, so two
// appends never interleave their texts on a local file system. A missing
// file is made with mode 0666 less the umask, as Go's os.OpenFile with
// O_CREATE makes it. The file is not synced.
//
//ergo:host
//ergo:wait none
func FSAppendFile(path string, text string) error {
	if err := appendFile(path, text); err != nil {
		return fsErr(path, err)
	}
	return nil
}

// appendFile is FSAppendFile's host error, unwrapped.
func appendFile(path string, text string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o666)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// FSChmod is the body of fs.Host's Chmod: os.Chmod with the permission
// bits perm. A symbolic link is followed.
//
//ergo:host
//ergo:wait none
func FSChmod(path string, perm int) error {
	if err := os.Chmod(path, fs.FileMode(perm)&fs.ModePerm); err != nil {
		return fsErr(path, err)
	}
	return nil
}

// FSRename is the body of fs.Host's Rename: os.Rename. The host says only
// that a name is missing, not which: NotFound names from when nothing is
// at from, and to otherwise (a missing directory on the way to to). A move
// between two file systems (EXDEV) is CrossDevice, as FSLink's. Every
// other failure names from.
//
//ergo:host
//ergo:wait none
func FSRename(from string, to string) error {
	err := os.Rename(from, to)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.EXDEV):
		return CrossDevice{From: from, To: to}
	case errors.Is(err, fs.ErrNotExist):
		if _, lerr := os.Lstat(from); lerr == nil {
			return NotFound{Path: to}
		}
		return NotFound{Path: from}
	}
	return fsErr(from, err)
}

// FSExchange is the body of fs.Host's Exchange: the files at a and b
// trade places in one host call, so a reader of either path sees the old
// file or the new one and never no file (Linux's renameat2 with
// RENAME_EXCHANGE). Both must be there: a missing one is NotFound,
// naming it, and nothing moves. A host or a file system that has no
// atomic exchange is Failed "no atomic exchange on this host", never a
// sequence of renames that a reader could see half done (SEMTOOLS SEM4b;
// code.md, Apply).
//
//ergo:host
//ergo:wait none
func FSExchange(a string, b string) error {
	err := exchangePaths(a, b)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errNoExchange):
		return Failed{Path: a, Reason: errNoExchange.Error()}
	case errors.Is(err, fs.ErrNotExist):
		if _, lerr := os.Lstat(a); lerr != nil {
			return NotFound{Path: a}
		}
		return NotFound{Path: b}
	}
	return fsErr(a, err)
}

// FSLink is the body of fs.Host's Link (G6): a hard link at to of the
// file at from (os.Link), so both names are one file. A file at to is
// Failed ("file exists"): Link never replaces one. Two file systems are
// CrossDevice, never a copy.
//
//ergo:host
//ergo:wait none
func FSLink(from string, to string) error {
	err := os.Link(from, to)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.EXDEV):
		return CrossDevice{From: from, To: to}
	case errors.Is(err, fs.ErrNotExist):
		if _, lerr := os.Lstat(from); lerr != nil {
			return NotFound{Path: from}
		}
		return NotFound{Path: to}
	}
	return fsErr(to, err)
}

// FSSameFile is the body of fs.Host's SameFile (G6): whether the paths a
// and b name one file, after symbolic links, by the host's identity of a
// file (os.SameFile: the device and the inode on Unix), not by name or
// bytes. A path with no file is NotFound, naming it.
//
//ergo:host
//ergo:wait none
func FSSameFile(a string, b string) (bool, error) {
	fa, err := os.Stat(a)
	if err != nil {
		return false, fsErr(a, err)
	}
	fb, err := os.Stat(b)
	if err != nil {
		return false, fsErr(b, err)
	}
	return os.SameFile(fa, fb), nil
}

// errNoExchange is exchangePaths's failure on a host or a file system with
// no atomic exchange.
var errNoExchange = errors.New("no atomic exchange on this host")

// FSRemove is the body of fs.Host's Remove: os.Remove, which removes a
// file, a symbolic link (not what it names) or an empty directory.
//
//ergo:host
//ergo:wait none
func FSRemove(path string) error {
	if err := os.Remove(path); err != nil {
		return fsErr(path, err)
	}
	return nil
}

// fileLocks are the locks FSLockFile holds, by a number it gives each
// lock and never gives again (a descriptor's number is reused once it is
// closed): each lock's descriptor and its path's turn. So FSUnlockFile
// closes only a descriptor this process locked, once: a second unlock of
// a lock, or one of a number no lock gave, closes nothing.
var fileLocks = struct {
	sync.Mutex
	next int
	held map[int]heldLock
}{held: map[int]heldLock{}}

type heldLock struct {
	fd   int
	path string
}

// lockTurns are the turns of this process's callers of FSLockFile, by
// path: one caller holds a path's turn at a time, and a release hands it
// to the caller that has waited longest (first in, first out). So within
// one process a waiter takes the lock after at most one release for each
// caller queued before it, however often another caller takes it again
// (a hot re-taker queues behind the waiter). flock alone gives no such
// order: a released lock goes to whichever caller's next try wins, and a
// caller that re-takes at once wins over one that sleeps between tries.
var lockTurns = struct {
	sync.Mutex
	paths map[string]*lockTurn
	// releases counts the turns released, for the fairness test.
	releases int
}{paths: map[string]*lockTurn{}}

type lockTurn struct {
	held    bool
	waiting []chan struct{}
}

// takeTurn takes path's turn: at once when it is free and no caller
// waits, else when a release hands it over, until wait has passed. It
// reports whether it took the turn. A caller that gives up leaves the
// queue; a turn handed to it as it gave up is passed on.
func takeTurn(task *rt.Task, path string, wait time.Duration) bool {
	var stop <-chan struct{}
	if task != nil {
		task.Check()
		stop = task.Done()
	}
	lockTurns.Lock()
	t := lockTurns.paths[path]
	if t == nil {
		t = &lockTurn{}
		lockTurns.paths[path] = t
	}
	if !t.held && len(t.waiting) == 0 {
		t.held = true
		lockTurns.Unlock()
		return true
	}
	if wait <= 0 {
		lockTurns.Unlock()
		return false
	}
	ch := make(chan struct{})
	t.waiting = append(t.waiting, ch)
	lockTurns.Unlock()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	interrupted := false
	select {
	case <-ch:
		select {
		case <-stop:
			releaseTurn(path)
			panic(rt.Interrupted)
		default:
		}
		return true
	case <-timer.C:
	case <-stop:
		interrupted = true
	}
	if removeTurnWaiter(t, ch) {
		if interrupted {
			releaseTurn(path)
			panic(rt.Interrupted)
		}
		// The turn was handed over as the wait ended: take it.
		return true
	}
	if interrupted {
		panic(rt.Interrupted)
	}
	return false
}

var errLockInterrupted = errors.New("file lock interrupted")

func removeTurnWaiter(t *lockTurn, ch chan struct{}) bool {
	lockTurns.Lock()
	defer lockTurns.Unlock()
	for i, w := range t.waiting {
		if w == ch {
			t.waiting = slices.Delete(t.waiting, i, i+1)
			return false
		}
	}
	return true
}

// releaseTurn hands path's turn to its longest waiter, or frees it.
func releaseTurn(path string) {
	lockTurns.Lock()
	defer lockTurns.Unlock()
	lockTurns.releases++
	t := lockTurns.paths[path]
	if t == nil {
		return
	}
	if len(t.waiting) > 0 {
		next := t.waiting[0]
		t.waiting = t.waiting[1:]
		close(next)
		return
	}
	t.held = false
	delete(lockTurns.paths, path)
}

// FSLockFile is the body of fs.Host's LockFile: an exclusive kernel lock
// (flock) on the file at path, made with mode 0666 less the umask when it
// is missing, and the lock's number. Within this process the callers of
// one path take it in turn, first come first served (lockTurns), so a
// process is one contender for the kernel lock. Across processes, the
// kernel gives no order: neither Linux nor macOS documents an order in
// which blocked flock callers get a released lock, and a caller that asks
// again at once (a hot writer) can take it before any waiter wakes. So a
// caller that finds the lock held and may wait goes through a gate, a
// second kernel lock on path + ".gate" (gateLock): it takes the gate,
// then the lock, then gives the gate back. Once the gate file is there,
// every caller takes the gate before the lock, so a caller that holds the
// gate takes the lock after at most one release by another process: no
// one else can reach the lock past it (TestFSLockFileGateBound). The gate
// is held only while its holder waits for the lock, never while a caller
// works under it, so a hot writer competes for the gate as a waiter does
// and cannot hold it across its writes. Each try is at once, then again
// after pauses of 1 ms doubling to 32 ms. Both waits together end when
// wait has passed; a lock still held then is -1 with no error (None), and
// the caller holds nothing: no turn, no gate, no descriptor. The lock is
// on the open file description, so two LockFile calls of one process
// exclude each other as two processes do, and the kernel releases it
// when the process ends, however it ends (a dead gate holder holds no
// gate either). The descriptors are close-on-exec, so a program the
// holder starts does not keep the lock.
//
//ergo:host
//ergo:wait none
func FSLockFile(path string, wait time.Duration) (int, error) {
	return lockFile(nil, path, wait)
}

func lockFile(task *rt.Task, path string, wait time.Duration) (int, error) {
	if task != nil {
		task.Check()
	}
	deadline := time.Now().Add(wait)
	if !takeTurn(task, path, wait) {
		return -1, nil
	}
	fd, err := flockFileFor(task, path, deadline)
	if fd < 0 {
		releaseTurn(path)
		if errors.Is(err, errLockInterrupted) {
			panic(rt.Interrupted)
		}
		return -1, err
	}
	fileLocks.Lock()
	defer fileLocks.Unlock()
	fileLocks.next++
	fileLocks.held[fileLocks.next] = heldLock{fd: fd, path: path}
	return fileLocks.next, nil
}

// gateTaken is the gate test's hook: it is called with the lock's path
// each time a caller takes the lock's gate.
var gateTaken = func(string) {}

// flockFile is FSLockFile's descriptor, or -1: the lock at once when no
// gate file is there and it is free, else through the gate, until
// deadline.
func flockFile(path string, deadline time.Time) (int, error) {
	return flockFileFor(nil, path, deadline)
}

func flockFileFor(task *rt.Task, path string, deadline time.Time) (int, error) {
	fd, err := openLockFile(path)
	if err != nil {
		return -1, err
	}
	gate := path + ".gate"
	if _, serr := os.Lstat(gate); serr != nil {
		got, err := tryFlock(path, fd)
		if err != nil || got {
			if err != nil {
				_ = syscall.Close(fd)
				return -1, err
			}
			return fd, nil
		}
		if !time.Now().Before(deadline) {
			_ = syscall.Close(fd)
			return -1, nil
		}
	}
	gfd, err := openLockFile(gate)
	if err != nil {
		_ = syscall.Close(fd)
		return -1, err
	}
	defer syscall.Close(gfd)
	if ok, err := flockUntilFor(task, gate, gfd, deadline); !ok {
		_ = syscall.Close(fd)
		return -1, err
	}
	gateTaken(path)
	if ok, err := flockUntilFor(task, path, fd, deadline); !ok {
		_ = syscall.Close(fd)
		return -1, err
	}
	// The deferred close of gfd gives the gate back.
	return fd, nil
}

// openLockFile opens the file at path for its lock, made when missing; a
// directory is opened read-only, which flock locks as well, so a folder's
// lock is the one another tool takes on the same folder (the store's
// eviction of a directory entry, internal/store takeAside).
func openLockFile(path string) (int, error) {
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_CLOEXEC, 0o666)
	if err == syscall.EISDIR {
		fd, err = syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	}
	if err != nil {
		return -1, fsErr(path, &fs.PathError{Op: "open", Path: path, Err: err})
	}
	return fd, nil
}

// tryFlock tries fd's exclusive lock once.
func tryFlock(path string, fd int) (bool, error) {
	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		switch err {
		case nil:
			return true, nil
		case syscall.EINTR:
			continue
		case syscall.EWOULDBLOCK:
			return false, nil
		}
		return false, fsErr(path, &fs.PathError{Op: "flock", Path: path, Err: err})
	}
}

// flockUntil tries fd's lock at once, then after pauses of 1 ms doubling
// to 32 ms, until deadline.
func flockUntil(path string, fd int, deadline time.Time) (bool, error) {
	return flockUntilFor(nil, path, fd, deadline)
}

func flockUntilFor(task *rt.Task, path string, fd int, deadline time.Time) (bool, error) {
	pause := time.Millisecond
	stop := lockTaskDone(task)
	for {
		select {
		case <-stop:
			return false, errLockInterrupted
		default:
		}
		got, err := tryFlock(path, fd)
		if err != nil || got {
			return got, err
		}
		left := time.Until(deadline)
		if left <= 0 {
			return false, nil
		}
		time.Sleep(min(pause, left))
		pause = min(pause*2, 32*time.Millisecond)
	}
}

func lockTaskDone(task *rt.Task) <-chan struct{} {
	if task == nil {
		return nil
	}
	return task.Done()
}

// FSUnlockFile is the body of fs.Host's UnlockFile: it closes the
// descriptor of the lock FSLockFile numbered n, which releases the lock,
// and hands its path's turn to the longest waiter of this process.
//
//ergo:host
//ergo:wait none
func FSUnlockFile(n int) {
	fileLocks.Lock()
	l, held := fileLocks.held[n]
	delete(fileLocks.held, n)
	fileLocks.Unlock()
	if held {
		_ = syscall.Close(l.fd)
		releaseTurn(l.path)
	}
}

// The bodies of std io (docs/spec/stdlib.md, io). Each writes or reads a
// standard stream of the host process, so none is pure. A write is one
// unbuffered WriteString, as Console.Println is, so writes of Console and
// io keep program order. A read of standard input waits for the host on
// the caller's task, and a stop of that task ends the wait (io 3; batch-12
// C3); a read of a file is still an uninterruptible host wait.

// ReadFailed is io.ReadFailed: a read of standard input failed. It is a
// record of a v1 package, so the lowering binds io.ReadFailed to this Go
// type (docs/spec/stdlib.md, Types 4).
type ReadFailed struct {
	Reason string
}

// Error is the failure's text, its Ergo name and field.
func (e ReadFailed) Error() string { return "io.ReadFailed{Reason:" + e.Reason + "}" }

// IOPrint is the body of io.Host's Print: text on standard output, as it
// is, in one write; buffered when standard output is not a terminal
// (writeStdout).
//
//ergo:host
//ergo:wait none
func IOPrint(text string) {
	writeStdout(text)
}

// IOEprint is the body of io.Errors' Eprint: text on standard error, as it
// is, in one write, after what standard output holds (stderrSink).
//
//ergo:host
//ergo:wait none
func IOEprint(text string) {
	_, _ = io.WriteString(stderrSink{}, text)
}

// IOIsTerminal is the body of io.Host's IsTerminal: whether standard
// output is a terminal.
//
//ergo:host
//ergo:wait none
func IOIsTerminal() bool {
	return fileIsTerminal(os.Stdout)
}

// IOStdinIsTerminal is the body of io.In's IsTerminal: whether standard
// input is a terminal.
//
//ergo:host
//ergo:wait none
func IOStdinIsTerminal() bool {
	return fileIsTerminal(os.Stdin)
}

// IOStderrIsTerminal is the body of io.Errors' IsTerminal: whether
// standard error is a terminal.
//
//ergo:host
//ergo:wait none
func IOStderrIsTerminal() bool {
	return fileIsTerminal(os.Stderr)
}

// IOReadAll is the body of io.Host's ReadAll on t, the caller's task: the
// rest of standard input, from where the last read stopped. A stop of t
// ends the wait and raises rt.Interrupted; the text it had read stays for
// the next read (stdlib.md, io 3).
//
//ergo:host
//ergo:wait caller
func IOReadAll(t *rt.Task) (string, error) {
	s, err := stdinReader().readAll(t)
	if err != nil {
		return "", ReadFailed{Reason: fsReason(err)}
	}
	return s, nil
}

// IOLines is the body of io.Host's Lines on t, the iterating task: the
// rest of standard input, one line at a time, each without its line feed;
// a last line with no line feed is a line. A line has no length limit
// (bufio.Reader, not bufio.Scanner). A read failure other than the end of
// the input panics: a Seq has no failure row, and ending it early would
// hide the failure. A break leaves the rest of the input in the shared
// reader for the next read. Each step is an interruption point of t: a
// stop ends the wait for the next line and raises rt.Interrupted, and the
// line read after the stop stays for the next read.
//
//ergo:host
//ergo:wait caller
func IOLines(t *rt.Task) iter.Seq[string] {
	return stdinReader().lines(t)
}

// IORead is the body of io.In's Read (In as a Source) on t, the caller's task: the
// next chunk of standard input, at most max bytes (io.DefaultChunk when
// max is not positive), from where the last read stopped, or "" at the
// end. It takes what the shared reader holds, or what the next host read
// lands, and does not wait to fill max. A stop of t ends the wait and
// raises rt.Interrupted; the bytes read meanwhile stay for the next read.
//
//ergo:host
//ergo:wait caller
func IORead(t *rt.Task, max int) (string, error) {
	if max <= 0 {
		max = ioDefaultChunk
	}
	t.Check()
	chunk, err, ok := stdinReader().take(t, func(b []byte, _ bool) int { return min(len(b), max) })
	switch {
	case !ok:
		panic(rt.Interrupted)
	case err == io.EOF:
		return "", nil
	case err != nil:
		return "", ReadFailed{Reason: fsReason(err)}
	}
	return string(chunk), nil
}

// ioDefaultChunk is std io's DefaultChunk.
const ioDefaultChunk = 65536

// lineReader is one buffered reader that every read of its input goes
// through, lines, the whole rest and term's keys alike, so a read starts
// where the one before it stopped: the bytes read ahead stay in buf for
// the next read, whatever its kind.
//
// A read that may wait on the host runs on a goroutine of its own, at most
// one at a time (reading), so the waiting task can leave on a stop while
// the read goes on: the bytes it lands go to buf, and the next read takes
// them first, so no byte is lost and the order holds. A read that buf
// already holds whole takes it in place, since it cannot wait. Its lock
// makes each read whole when two tasks read at once. Prior art: Go's
// reader goroutine with a select on its channel and ctx.Done(); Effect's
// Terminal.readInput, a stream that interruption ends.
type lineReader struct {
	mu    sync.Mutex
	r     io.Reader
	chunk []byte // the read goroutine's buffer, used by it alone while reading
	buf   []byte // the bytes read and not taken
	// sink is the text of the ReadAll that waits, if one does: a read lands
	// there, in place of buf, so its bytes are copied once.
	sink    *strings.Builder
	err     error         // the read error after buf (io.EOF at the end), taken once
	reading bool          // a read goroutine is out
	landed  chan struct{} // closed when the read out lands
}

// readChunk is the most one read of the host takes. A terminal or a pipe
// gives what it holds, so a line or a key does not wait for it to fill; a
// file gives it whole, so ReadAll makes one read goroutine per 64 KiB.
const readChunk = 64 << 10

func newLineReader(r io.Reader) *lineReader {
	return &lineReader{r: r, chunk: make([]byte, readChunk)}
}

// take is the next item at the front of the input, as cut finds it, or
// the read error once the bytes before it are taken (io.EOF at the end).
// cut(b, end) is the length of the item at the front of b, or -1 when b
// holds only its start and more input may come; when end is true no more
// comes, and cut takes what b holds. ok is false when a stop of t comes
// first: then nothing is taken. t is nil for a take no stop ends. t's stop
// is asked for only when take must wait on the host: Done is a wait of the
// runtime, where held standard output is flushed (stdlib.md io 11), so a
// prompt shows before the read, and a line already read flushes nothing.
func (l *lineReader) take(t *rt.Task, cut func(b []byte, end bool) int) (item []byte, err error, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var stop <-chan struct{}
	asked := false
	for {
		if len(l.buf) > 0 {
			if n := cut(l.buf, l.err != nil); n > 0 {
				item = l.buf[:n:n]
				l.buf = l.buf[n:]
				if len(l.buf) == 0 {
					l.buf = nil
				}
				return item, nil, true
			}
		}
		if l.err != nil {
			err, l.err = l.err, nil
			return nil, err, true
		}
		if !asked && t != nil {
			stop, asked = t.Done(), true
		}
		if !l.reading {
			l.reading = true
			l.landed = make(chan struct{})
			go l.read()
		}
		landed := l.landed
		l.mu.Unlock()
		select {
		case <-landed:
		case <-stop:
			l.mu.Lock()
			return nil, nil, false
		}
		l.mu.Lock()
	}
}

// read is the read goroutine: it reads once, which may wait on the host,
// and lands what it read.
func (l *lineReader) read() {
	n, err := l.r.Read(l.chunk)
	l.mu.Lock()
	if l.sink != nil {
		growWrite(l.sink, l.chunk[:n])
	} else {
		l.buf = append(l.buf, l.chunk[:n]...)
	}
	if err != nil {
		l.err = err
	}
	l.reading = false
	close(l.landed)
	l.mu.Unlock()
}

// growWrite writes p to b, growing b by doubling (append's growth is 1.25
// for a large buffer).
func growWrite(b *strings.Builder, p []byte) {
	if b.Cap()-b.Len() < len(p) {
		b.Grow(max(len(p), b.Cap()))
	}
	b.Write(p)
}

// lineLen is the length of the first line of b with its line feed, as
// take's cut: the rest of b at the end of the input.
func lineLen(b []byte, end bool) int {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return i + 1
	}
	if end {
		return len(b)
	}
	return -1
}

// stdin is the process's one lineReader over os.Stdin, and stdinFile the
// os.Stdin it reads. A Go test that sets os.Stdin to a new file gets a new
// reader; a program never sets it.
var (
	stdinMu   sync.Mutex
	stdin     *lineReader
	stdinFile *os.File
)

// stdinReader is the shared reader of standard input.
func stdinReader() *lineReader {
	stdinMu.Lock()
	defer stdinMu.Unlock()
	if stdin == nil || stdinFile != os.Stdin {
		stdin, stdinFile = newLineReader(os.Stdin), os.Stdin
	}
	return stdin
}

// readAll is the rest of the input, read on t, and the end of the input
// after it, so the next read starts there. A stop of t puts back what it
// read, in front of what the buffer holds, and raises rt.Interrupted. A
// read failure after some bytes fails the whole: the bytes are dropped,
// and the read's error is the result.
//
// The text is built in a strings.Builder, whose String is its own bytes
// with no copy: each landed read is copied into it once and the result is
// handed over, never copied again. It grows by doubling, and once to a
// regular file's size when the input is one, as os.ReadFile does, so a
// file costs one allocation of its size and a pipe at most about twice
// its size (io.ReadAll: twice, the chunks and the final copy).
func (l *lineReader) readAll(t *rt.Task) (string, error) {
	t.Check()
	l.mu.Lock()
	defer l.mu.Unlock()
	var all strings.Builder
	if f, ok := l.r.(*os.File); ok {
		if size := regularSize(f); size > 0 {
			// A hint: the offset may be past 0, so this may be more than
			// the rest, never less unless the file grows.
			all.Grow(len(l.buf) + int(size) + 1)
		}
	}
	growWrite(&all, l.buf)
	l.buf = nil
	l.sink = &all
	defer func() { l.sink = nil }()
	for {
		if l.err != nil {
			err := l.err
			l.err = nil
			if err != io.EOF {
				return "", err
			}
			return all.String(), nil
		}
		if !l.reading {
			l.reading = true
			l.landed = make(chan struct{})
			go l.read()
		}
		landed := l.landed
		l.mu.Unlock()
		select {
		case <-landed:
			l.mu.Lock()
		case <-t.Done():
			// Every landed read went to all, so buf is empty: what this
			// ReadAll read is the whole buffer again (the deferred
			// funcs drop the sink, then unlock).
			l.mu.Lock()
			if all.Len() > 0 {
				l.buf = []byte(all.String())
			}
			panic(rt.Interrupted)
		}
	}
}

// lines is the rest of the input, as IOLines gives it, read on t.
func (l *lineReader) lines(t *rt.Task) iter.Seq[string] {
	return func(yield func(string) bool) {
		for {
			t.Check()
			line, err, ok := l.take(t, lineLen)
			switch {
			case !ok:
				panic(rt.Interrupted)
			case err == io.EOF:
				return
			case err != nil:
				panic("io.Stdin.Lines: " + err.Error())
			}
			if !yield(strings.TrimSuffix(string(line), "\n")) {
				return
			}
		}
	}
}

// The host primitives (HOST-EXTERNS-NATIVE): the Go route's twins of
// compiler/nativert's ergo_fs.c and ergo_os.c. std's host bodies are Ergo
// over them (fs.hostReadFile, os.hostGetwd, io.hostReadAll …), so one body
// makes the same failure of the same errno on both routes, with the text of
// std os's ErrnoText. Each answers a value and an errno, 0 on success.

// hostErrno is err's errno, 0 for nil. Every error the os calls below
// give on a Unix host wraps a syscall.Errno; any other is a defect.
func hostErrno(err error) int {
	if err == nil {
		return 0
	}
	var e syscall.Errno
	if errors.As(err, &e) {
		return int(e)
	}
	panic("runtime/v1: a host call failed with no errno: " + err.Error())
}

// OSErrnoGoText is Go's text of errno e (syscall.Errno's Error): the
// oracle std os's law ErrnoTextIsGos holds ErrnoText to.
//
//ergo:host
//ergo:wait none
func OSErrnoGoText(e int) string { return syscall.Errno(e).Error() }

// FSHostReadFile is os.ReadFile(path) as text, and its errno.
//
//ergo:host
//ergo:wait none
func FSHostReadFile(path string) (string, int) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", hostErrno(err)
	}
	return string(b), 0
}

// FSHostStat is os.Stat(path)'s size, mode bits (st_mode), device and
// inode, and its errno.
//
//ergo:host
//ergo:wait none
func FSHostStat(path string) (int, int, int, int, int) {
	return hostStat(os.Stat(path))
}

// FSHostLstat is FSHostStat by os.Lstat: a link is described itself.
//
//ergo:host
//ergo:wait none
func FSHostLstat(path string) (int, int, int, int, int) {
	return hostStat(os.Lstat(path))
}

func hostStat(fi os.FileInfo, err error) (int, int, int, int, int) {
	if err != nil {
		return 0, 0, 0, 0, hostErrno(err)
	}
	st := fi.Sys().(*syscall.Stat_t)
	return int(st.Size), int(st.Mode), int(st.Dev), int(st.Ino), 0
}

// FSHostReadDir is os.ReadDir(path)'s names, sorted, and its errno.
//
//ergo:host
//ergo:wait none
func FSHostReadDir(path string) ([]string, int) {
	es, err := os.ReadDir(path)
	if err != nil {
		return []string{}, hostErrno(err)
	}
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = e.Name()
	}
	return names, 0
}

// FSHostConfine is FSConfine(root, path): the path resolved in root, and
// false when it leads out.
//
//ergo:host
//ergo:wait none
func FSHostConfine(root string, path string) (string, bool) {
	p, err := FSConfine(root, path)
	return p, err == nil
}

// FSHostConfineLast is FSConfineLast(root, path), as FSHostConfine.
//
//ergo:host
//ergo:wait none
func FSHostConfineLast(root string, path string) (string, bool) {
	p, err := FSConfineLast(root, path)
	return p, err == nil
}

// OSEnvEntries is every entry of the process's environment (os.Environ),
// in order: std os's Environ makes its map from them.
//
//ergo:host
//ergo:wait none
func OSEnvEntries() []string { return os.Environ() }

// FSHostMkdir is os.Mkdir(path, perm)'s errno: std fs's Mkdir body
// makes Exists of EEXIST and gives the directory exactly perm after
// (FSHostChmod), as FSMkdir does.
//
//ergo:host
//ergo:wait none
func FSHostMkdir(path string, perm int) int {
	return hostErrno(os.Mkdir(path, fs.FileMode(perm)&fs.ModePerm))
}

// FSHostChmod is os.Chmod(path, perm)'s errno.
//
//ergo:host
//ergo:wait none
func FSHostChmod(path string, perm int) int {
	return hostErrno(os.Chmod(path, fs.FileMode(perm)&fs.ModePerm))
}

// FSHostRemove is os.Remove(path)'s errno.
//
//ergo:host
//ergo:wait none
func FSHostRemove(path string) int { return hostErrno(os.Remove(path)) }

// FSHostRename is os.Rename(from, to)'s errno (a folder at to is EEXIST
// before the call, as os.Rename checks on Unix).
//
//ergo:host
//ergo:wait none
func FSHostRename(from string, to string) int { return hostErrno(os.Rename(from, to)) }

// FSHostLink is os.Link(from, to)'s errno.
//
//ergo:host
//ergo:wait none
func FSHostLink(from string, to string) int { return hostErrno(os.Link(from, to)) }

// FSHostExchange is exchangePaths(a, b)'s errno; a host or a file system
// with no atomic exchange is ENOSYS, which FSExchange's Ergo body reads
// as errNoExchange (host.go's FSExchange answers it for errNoExchange).
//
//ergo:host
//ergo:wait none
func FSHostExchange(a string, b string) int {
	err := exchangePaths(a, b)
	if errors.Is(err, errNoExchange) {
		return int(syscall.ENOSYS)
	}
	return hostErrno(err)
}

// FSHostWriteFile is the errno of FSWriteFile's write (how 0),
// FSWriteFileMode's with perm (how 1), FSAppendFile's (how 2),
// WriteDurable's (how 3), WriteDurableMode's (how 4), WriteNewFile's
// (how 5), SyncFile's (how 6) or SyncDir's (how 7).
//
//ergo:host
//ergo:wait none
func FSHostWriteFile(path string, text string, perm int, how int) int {
	mode := fs.FileMode(perm) & fs.ModePerm
	switch how {
	case 2:
		return hostErrno(appendFile(path, text))
	case 3:
		dest, err := writeFileErrDest(path, text, 0, false)
		if err == nil {
			err = syncParentDir(dest)
		}
		return hostErrno(err)
	case 4:
		dest, err := writeFileErrDest(path, text, mode, true)
		if err == nil {
			err = syncParentDir(dest)
		}
		return hostErrno(err)
	case 5:
		return hostErrno(writeNewFileErr(path, text, mode))
	case 6:
		return hostErrno(syncFileErr(path))
	case 7:
		return hostErrno(syncDirErr(path))
	}
	return hostErrno(writeFileErr(path, text, mode, how == 1))
}

// fileHandles are the open files FSHostFileOp and FSHostRootWrite hold,
// by a slot number the runtime gives each file and never gives again: a
// stale slot names no descriptor, and Close closes a slot's descriptor at
// most once.
var fileHandles = struct {
	sync.Mutex
	next int
	held map[int]*os.File
}{held: map[int]*os.File{}}

// holdFile stores f in a new slot of the file table and answers its slot.
func holdFile(f *os.File) int {
	fileHandles.Lock()
	fileHandles.next++
	slot := fileHandles.next
	fileHandles.held[slot] = f
	fileHandles.Unlock()
	return slot
}

// fileHandle is the open file in slot, or nil.
func fileHandle(slot int) *os.File {
	fileHandles.Lock()
	f := fileHandles.held[slot]
	fileHandles.Unlock()
	return f
}

// takeFile removes and answers the open file in slot, or nil.
func takeFile(slot int) *os.File {
	fileHandles.Lock()
	f := fileHandles.held[slot]
	delete(fileHandles.held, slot)
	fileHandles.Unlock()
	return f
}

// fileOpErrno is err's errno: a closed descriptor is EBADF.
func fileOpErrno(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, fs.ErrClosed) {
		return int(syscall.EBADF)
	}
	return hostErrno(err)
}

// openNewFile is CreateNew: a new file at path with exactly perm, opened
// exclusively and never following a link at its last element.
func openNewFile(path string, perm fs.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, err
	}
	return f, nil
}

// openExistingFile is OpenExisting: the file at path, emptied, never
// following a link at its last element and creating nothing.
func openExistingFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_TRUNC|syscall.O_NOFOLLOW, 0)
}

// openAppendFile is OpenAppend: the file at path for appending, following
// links at path; an existing file keeps its mode, and a new one is made
// exclusively with exactly perm, retrying a creation race.
func openAppendFile(path string, perm fs.FileMode) (*os.File, error) {
	dest, err := followLink(path)
	if err != nil {
		return nil, err
	}
	for i := 0; ; i++ {
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_APPEND, 0)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		f, err = os.OpenFile(dest, os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			if err := f.Chmod(perm); err != nil {
				_ = f.Close()
				_ = os.Remove(dest)
				return nil, err
			}
			return f, nil
		}
		if !errors.Is(err, fs.ErrExist) || i >= 100 {
			return nil, err
		}
	}
}

// FSHostFileOp is the body of fs.Durable's File operations over an open
// file slot: how 0 CreateNew(path, perm), how 1 OpenExisting(path) and how
// 2 OpenAppend(path, perm) open a file and answer its slot; how 3
// Write(text), how 4 Sync, how 5 SyncData and how 6 Close act on slot and
// answer 0 for the slot. A failure is its errno; a stale slot is EBADF on
// Write, Sync or SyncData, and Close of a stale slot is 0.
//
//ergo:host
//ergo:wait none
func FSHostFileOp(slot int, text string, perm int, how int) (int, int) {
	mode := fs.FileMode(perm) & fs.ModePerm
	switch how {
	case 0:
		f, err := openNewFile(text, mode)
		if err != nil {
			return 0, hostErrno(err)
		}
		return holdFile(f), 0
	case 1:
		f, err := openExistingFile(text)
		if err != nil {
			return 0, hostErrno(err)
		}
		return holdFile(f), 0
	case 2:
		f, err := openAppendFile(text, mode)
		if err != nil {
			return 0, hostErrno(err)
		}
		return holdFile(f), 0
	case 3:
		f := fileHandle(slot)
		if f == nil {
			return 0, int(syscall.EBADF)
		}
		for len(text) > 0 {
			n, err := f.WriteString(text)
			if err != nil {
				return 0, fileOpErrno(err)
			}
			if n == 0 {
				return 0, int(syscall.EIO)
			}
			text = text[n:]
		}
		return 0, 0
	case 4:
		f := fileHandle(slot)
		if f == nil {
			return 0, int(syscall.EBADF)
		}
		return 0, fileOpErrno(f.Sync())
	case 5:
		f := fileHandle(slot)
		if f == nil {
			return 0, int(syscall.EBADF)
		}
		return 0, fileOpErrno(syncDataFile(f))
	case 6:
		f := takeFile(slot)
		if f == nil {
			return 0, 0
		}
		return 0, fileOpErrno(f.Close())
	}
	return 0, int(syscall.EINVAL)
}

// OSHostStatfs is the statfs system call's raw answer for path: its
// block count, free and available blocks, each as the kernel's unsigned
// word, the byte size of one block (statfsUnit), and the errno. std
// os/host's statfsBody turns it into bytes, as hostfs.Statfs does.
//
//ergo:host
//ergo:wait none
func OSHostStatfs(path string) (int64, int64, int64, int64, int) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, 0, 0, hostErrno(err)
	}
	return int64(st.Blocks), int64(st.Bfree), int64(st.Bavail), statfsUnit(&st), 0
}

// OSHostGetfsstat is hostfs.GetfsstatRaw's kernel words packed for std
// os/host's rawGetfsstat: per mounted filesystem three strings (mount
// point, source device, fs type) and seven int64 words (flags, block
// size, blocks, free blocks, available blocks, file system id words),
// flat, and the errno, 0 on success. Off Darwin hostfs.GetfsstatRaw
// fails ENOSYS, as this does; std os/host shapes the words itself, as
// hostfs.Getfsstat does over the same call.
//
//ergo:host
//ergo:wait none
func OSHostGetfsstat() ([]string, []int64, int) {
	mounts, err := hostfs.GetfsstatRaw()
	if err != nil {
		return nil, nil, hostErrno(err)
	}
	texts := make([]string, 0, len(mounts)*3)
	counts := make([]int64, 0, len(mounts)*7)
	for _, m := range mounts {
		texts = append(texts, m.MountPoint, m.Source, m.FSType)
		counts = append(counts, int64(m.Flags), int64(m.BlockSize), int64(m.Blocks), int64(m.Free), int64(m.Available), int64(m.Fsid0), int64(m.Fsid1))
	}
	return texts, counts, 0
}

// OSHostGetwd is os.Getwd after its $PWD step (std os's Getwd asks $PWD
// first itself): the folder, or the operation its error names ("getwd",
// or a step of its walk up, "open ../.." or "stat /") and the errno.
//
//ergo:host
//ergo:wait none
func OSHostGetwd() (string, int) {
	dir, err := os.Getwd()
	var se *os.SyscallError
	var pe *fs.PathError
	switch {
	case err == nil:
		return dir, 0
	case errors.As(err, &se):
		return se.Syscall, hostErrno(err)
	case errors.As(err, &pe):
		return pe.Op + " " + pe.Path, hostErrno(err)
	}
	return "getwd", hostErrno(err)
}

// IOHostRead is IORead's chunk on t, at most max bytes (ioDefaultChunk
// when max is not positive), and the errno of a read failure: "" and 0 at
// the end. It is std io's readBody's primitive, the native route's Read
// (compiler/nativert ergo_io_read_chunk).
//
//ergo:host
//ergo:wait caller
func IOHostRead(t *rt.Task, max int) (string, int) {
	if max <= 0 {
		max = ioDefaultChunk
	}
	t.Check()
	chunk, err, ok := stdinReader().take(t, func(held []byte, _ bool) int { return min(max, len(held)) })
	switch {
	case !ok:
		panic(rt.Interrupted)
	case err == io.EOF:
		return "", 0
	case err != nil:
		return "", hostErrno(err)
	}
	return string(chunk), 0
}

// IOHostLine is the next line IOLines gives on t, without its line feed,
// and 1; at the end "", 0 and the errno of a read failure (0 at the end).
// It is std io's linesBody's primitive, the native route's Lines
// (compiler/nativert ergo_io_line).
//
//ergo:host
//ergo:wait caller
func IOHostLine(t *rt.Task) (string, int, int) {
	t.Check()
	line, err, ok := stdinReader().take(t, lineLen)
	switch {
	case !ok:
		panic(rt.Interrupted)
	case err == io.EOF:
		return "", 0, 0
	case err != nil:
		return "", 0, hostErrno(err)
	}
	return strings.TrimSuffix(string(line), "\n"), 1, 0
}

// IOHostReadAll is IOReadAll's text on t, and the errno of a read
// failure (the text dropped).
//
//ergo:host
//ergo:wait caller
func IOHostReadAll(t *rt.Task) (string, int) {
	s, err := stdinReader().readAll(t)
	return s, hostErrno(err)
}
