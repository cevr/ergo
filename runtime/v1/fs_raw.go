package v1

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cevr/ergo/runtime/rt"
)

// The raw twins of fs.Entries', fs.Readlink's, fs.Symlink's and
// fs.Resolve's host bodies: what the
// native route's primitives give (compiler/nativert ergo_fs.c), so std
// fs's one Ergo body over them (entries.ergo) answers alike on both
// routes. A failure is e and reason: 2 (NotFound) or 13 (Denied) with no
// reason, or -1 with Failed's reason.

// rawFailure is err (a NotFound, Denied or Failed of fsErr) as e, the path
// it names, and reason.
func rawFailure(err error) (int, string, string) {
	switch f := err.(type) {
	case NotFound:
		return 2, f.Path, ""
	case Denied:
		return 13, f.Path, ""
	case Failed:
		return -1, f.Path, f.Reason
	}
	return -1, "", err.Error()
}

// entryFields is en's ten fields in FSEntry's order.
func entryFields(en FSEntry) []int {
	return []int{en.Kind, en.Size, en.AllocatedBytes, int(en.ModSec), int(en.ModNsec), int(en.AccessSec), int(en.AccessNsec), en.Nlink, int(en.Dev), int(en.Ino)}
}

// FSHostLstatEntry is FSLstatEntry(path)'s ten fields, or its failure.
//
//ergo:host
//ergo:wait none
func FSHostLstatEntry(path string) ([]int, int, string) {
	en, err := FSLstatEntry(path)
	if err != nil {
		e, _, reason := rawFailure(err)
		return []int{}, e, reason
	}
	return entryFields(en), 0, ""
}

// FSHostDirPage is FSReadDirPage(path, from, limit): its children's names
// and their fields, ten each, Next and More; or its failure and the name
// of the child it names ("" for the folder's own).
//
//ergo:host
//ergo:wait none
func FSHostDirPage(path string, from int64, limit int) ([]string, []int, int64, bool, int, string, string) {
	pg, err := FSReadDirPage(path, from, limit)
	if err != nil {
		e, at, reason := rawFailure(err)
		name := ""
		if at != path {
			name = filepath.Base(at)
		}
		return []string{}, []int{}, 0, false, e, name, reason
	}
	names := make([]string, len(pg.Children))
	fields := make([]int, 0, 10*len(pg.Children))
	for i, c := range pg.Children {
		names[i] = c.Name
		fields = append(fields, entryFields(c.Entry)...)
	}
	return names, fields, pg.Next, pg.More, 0, "", ""
}

// FSHostResolve is FSResolve(path), or its failure.
//
//ergo:host
//ergo:wait none
func FSHostResolve(path string) (string, int, string) {
	p, err := FSResolve(path)
	if err != nil {
		e, _, reason := rawFailure(err)
		return "", e, reason
	}
	return p, 0, ""
}

// FSHostReadlink is FSReadlink(path), or its failure.
//
//ergo:host
//ergo:wait none
func FSHostReadlink(path string) (string, int, string) {
	t, err := FSReadlink(path)
	if err != nil {
		e, _, reason := rawFailure(err)
		return "", e, reason
	}
	return t, 0, ""
}

// FSHostSymlink is FSSymlink(target, path)'s failure, or 0.
//
//ergo:host
//ergo:wait none
func FSHostSymlink(target, path string) (int, string) {
	if err := FSSymlink(target, path); err != nil {
		e, _, reason := rawFailure(err)
		return e, reason
	}
	return 0, ""
}

// FSHostOwnership is FSReadOwnership(path)'s fields and its Lstat errno.
//
//ergo:host
//ergo:wait none
func FSHostOwnership(path string) (int, int, bool, int) {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, 0, false, hostErrno(err)
	}
	var e FSEntry
	fillFSEntryStat(fi, &e)
	allocated := e.AllocatedBytes
	if !fi.Mode().IsRegular() {
		return allocated, 0, false, 0
	}
	shared := 0
	measured := false
	if s, ok := sharedExtentBytes(path, e.Dev, e.Ino); ok {
		shared = min(s, allocated)
		measured = true
	}
	return allocated, shared, measured, 0
}

// FSHostLockFile is FSLockFile(path, wait nanoseconds) on t: the lock's
// number, -1 for none; or its failure and whether it names the gate
// (path + ".gate"). A stop of t ends the wait and raises rt.Interrupted,
// holding nothing.
//
//ergo:host
//ergo:wait caller
func FSHostLockFile(t *rt.Task, path string, wait int64) (int, int, bool, string) {
	n, err := lockFile(t, path, time.Duration(wait))
	if err != nil {
		e, at, reason := rawFailure(err)
		return -1, e, at != path, reason
	}
	return n, 0, false, ""
}

// The raw twins of fs.HostRoot's bodies (roots.ergo): what the native
// route's primitives give (ergo_fs.c, ergo_root_*), a failure as e and
// reason as rawFailure gives it, and a step out of the root as -1 with
// os.Root's own text (rootErrEscapes), which fs's body reads as Escapes.

// rootFailure is a HostRoot failure err as e and reason.
func rootFailure(err error) (int, string) {
	if _, escapes := err.(Escapes); escapes {
		return -1, rootErrEscapes
	}
	e, _, reason := rawFailure(err)
	return e, reason
}

// FSHostOpenRoot is os.OpenRoot(dir) held by nothing (no frame closes it;
// fs's OpenRoot body registers its release), or its failure.
//
//ergo:host
//ergo:wait none
func FSHostOpenRoot(dir string) (*HostRoot, int, string) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		e, _, reason := rawFailure(fsErr(dir, err))
		return nil, e, reason
	}
	return &HostRoot{root: r}, 0, ""
}

// FSHostRootOpenRoot is r's os.Root.OpenRoot(dir), held by nothing, or
// its failure (Escapes for a step out of r).
//
//ergo:host
//ergo:wait none
func FSHostRootOpenRoot(r *HostRoot, dir string) (*HostRoot, int, string) {
	sub, err := r.root.OpenRoot(dir)
	if err != nil {
		e, reason := rootFailure(rootErr(dir, err))
		return nil, e, reason
	}
	return &HostRoot{root: sub}, 0, ""
}

// FSHostRootReadFile is r.ReadFile(path), or its failure.
//
//ergo:host
//ergo:wait none
func FSHostRootReadFile(r *HostRoot, path string) (string, int, string) {
	text, err := r.ReadFile(nil, path)
	if err != nil {
		e, reason := rootFailure(err)
		return "", e, reason
	}
	return text, 0, ""
}

// FSHostRootReadDir is r.ReadDir(path), or its failure.
//
//ergo:host
//ergo:wait none
func FSHostRootReadDir(r *HostRoot, path string) ([]string, int, string) {
	names, err := r.ReadDir(nil, path)
	if err != nil {
		e, reason := rootFailure(err)
		return []string{}, e, reason
	}
	return names, 0, ""
}

// FSHostRootStat is r.Stat(path)'s size and mode (its type bits and
// permissions), or its failure; r.Lstat(path)'s when follow is false, a
// link that is the last element described itself.
//
//ergo:host
//ergo:wait none
func FSHostRootStat(r *HostRoot, path string, follow bool) (int, int, int, string) {
	stat := r.Stat
	if !follow {
		stat = r.Lstat
	}
	info, err := stat(nil, path)
	if err != nil {
		e, reason := rootFailure(err)
		return 0, 0, e, reason
	}
	mode := info.Perm
	if info.Dir {
		mode |= 0o040000
	}
	return info.Size, mode, 0, ""
}

// rootIsEscape reports whether err or an error it wraps is os.Root's
// path-escapes error.
func rootIsEscape(err error) bool {
	for err != nil {
		if err.Error() == rootErrEscapes {
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// rootWriteFailure is err from an os.Root operation as FSHostRootWrite's
// e and reason: a step out of the root is -1 with rootErrEscapes, an
// errno is its number, and any other error is -1 with its text.
func rootWriteFailure(err error) (int, string) {
	if _, escapes := err.(Escapes); escapes || rootIsEscape(err) {
		return -1, rootErrEscapes
	}
	var e syscall.Errno
	if errors.As(err, &e) {
		return int(e), ""
	}
	return -1, fsReason(err)
}

// rootFollowLink is followLink below r: while the last element of path is
// a symbolic link, it is the link's text, read relative to the directory
// of the link. It does not clean the path, so ".." stays the root's to
// resolve; a path that is no link, or whose Lstat fails, is returned as
// it is for the root operation to refuse.
func rootFollowLink(r *HostRoot, path string) (string, error) {
	for n := 0; ; n++ {
		fi, err := r.root.Lstat(path)
		if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
			return path, nil
		}
		if n == maxLinks {
			return "", &fs.PathError{Op: "open", Path: path, Err: syscall.ELOOP}
		}
		text, err := r.root.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(text) {
			if i := strings.LastIndexByte(path, os.PathSeparator); i >= 0 {
				text = path[:i+1] + text
			}
		}
		path = text
	}
}

// rootCreateSibling makes a new file beside dest below r, named dest.tmpN
// for a random N, with mode perm less the umask, retrying a name that
// exists.
func rootCreateSibling(r *HostRoot, dest string, perm fs.FileMode) (*os.File, string, error) {
	for i := 0; ; i++ {
		name := dest + ".tmp" + strconv.FormatUint(uint64(rand.Uint32()), 10)
		f, err := r.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) && i < 100 {
			continue
		}
		return f, name, err
	}
}

// rootWriteFileErr is WriteDurable (exact false) or WriteDurableMode
// (exact true) below r: replace dest through a synced sibling rename and
// sync dest's parent directory.
func rootWriteFileErr(r *HostRoot, path string, text string, perm fs.FileMode, exact bool) error {
	dest, err := rootFollowLink(r, path)
	if err != nil {
		return err
	}
	mode, keep := perm, exact
	switch fi, err := r.root.Stat(dest); {
	case err == nil && fi.IsDir():
		return syscall.EISDIR
	case err == nil && !exact:
		mode, keep = fi.Mode().Perm(), true
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return err
	}
	create := fs.FileMode(0o666)
	if exact {
		create = perm
	}
	f, tmp, err := rootCreateSibling(r, dest, create)
	if err != nil {
		return err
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
	if err == nil {
		err = r.root.Rename(tmp, dest)
	}
	if err != nil {
		_ = r.root.Remove(tmp)
		return err
	}
	return rootSyncDirErr(r, filepath.Dir(dest))
}

// rootWriteNewFileErr is WriteNewFile below r: exclusive create with
// exact perm, text, file sync, close and parent directory sync, removing
// the file on a failure before the parent sync.
func rootWriteNewFileErr(r *HostRoot, path string, text string, perm fs.FileMode) error {
	f, err := r.root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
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
		_ = r.root.Remove(path)
		return err
	}
	return rootSyncDirErr(r, filepath.Dir(path))
}

// rootOpenNew is RootDurable's CreateNew below r.
func rootOpenNew(r *HostRoot, path string, perm fs.FileMode) (*os.File, error) {
	f, err := r.root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return nil, err
	}
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		_ = r.root.Remove(path)
		return nil, err
	}
	return f, nil
}

// rootOpenExisting is RootDurable's OpenExisting below r: it refuses a
// link at path's last element without following it.
func rootOpenExisting(r *HostRoot, path string) (*os.File, error) {
	fi, err := r.root.Lstat(path)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return nil, syscall.ELOOP
	}
	return r.root.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
}

// rootOpenAppend is RootDurable's OpenAppend below r: follows links at
// path, keeps an existing file's mode, and makes a missing one
// exclusively with exactly perm, retrying a creation race.
func rootOpenAppend(r *HostRoot, path string, perm fs.FileMode) (*os.File, error) {
	dest, err := rootFollowLink(r, path)
	if err != nil {
		return nil, err
	}
	for i := 0; ; i++ {
		f, err := r.root.OpenFile(dest, os.O_WRONLY|os.O_APPEND, 0)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		f, err = r.root.OpenFile(dest, os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, perm)
		if err == nil {
			if err := f.Chmod(perm); err != nil {
				_ = f.Close()
				_ = r.root.Remove(dest)
				return nil, err
			}
			return f, nil
		}
		if !errors.Is(err, fs.ErrExist) || i >= 100 {
			return nil, err
		}
	}
}

// rootSyncFileErr is SyncFile below r: opens path read-only (links
// followed), refuses a directory with EISDIR, and syncs it.
func rootSyncFileErr(r *HostRoot, path string) error {
	f, err := r.root.Open(path)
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

// rootSyncDirErr is SyncDir below r: "." syncs r's own directory
// descriptor; another path opens as a directory and syncs it.
func rootSyncDirErr(r *HostRoot, path string) error {
	var (
		f   *os.File
		err error
	)
	if path == "." {
		f, err = r.root.Open(".")
	} else {
		f, err = r.root.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	}
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// FSHostRootWrite is the raw twin of RootDurable's operations over r:
// how 0 CreateNew(path, perm), how 1 OpenExisting(path) and how 2
// OpenAppend(path, perm) open a confined file and answer its slot in the
// shared file table; how 3 WriteDurable(path, arg), how 4
// WriteDurableMode(path, arg, perm), how 5 WriteNewFile(path, arg, perm),
// how 6 SyncFile(path), how 7 SyncDir(path) and how 8 Rename(path, arg)
// act below the root and answer slot 0. A failure is e and reason: an
// errno is its number, a step out of the root is -1 with rootErrEscapes,
// and any other failure is -1 with its text.
//
//ergo:host
//ergo:wait none
func FSHostRootWrite(r *HostRoot, path string, arg string, perm int, how int) (int, int, string) {
	mode := fs.FileMode(perm) & fs.ModePerm
	var (
		slot int
		err  error
	)
	switch how {
	case 0:
		var f *os.File
		if f, err = rootOpenNew(r, path, mode); err == nil {
			slot = holdFile(f)
		}
	case 1:
		var f *os.File
		if f, err = rootOpenExisting(r, path); err == nil {
			slot = holdFile(f)
		}
	case 2:
		var f *os.File
		if f, err = rootOpenAppend(r, path, mode); err == nil {
			slot = holdFile(f)
		}
	case 3:
		err = rootWriteFileErr(r, path, arg, 0, false)
	case 4:
		err = rootWriteFileErr(r, path, arg, mode, true)
	case 5:
		err = rootWriteNewFileErr(r, path, arg, mode)
	case 6:
		err = rootSyncFileErr(r, path)
	case 7:
		err = rootSyncDirErr(r, path)
	case 8:
		err = r.root.Rename(path, arg)
	default:
		return 0, int(syscall.EINVAL), ""
	}
	if err != nil {
		e, reason := rootWriteFailure(err)
		return 0, e, reason
	}
	return slot, 0, ""
}
