package v1

import (
	"os"
	"path/filepath"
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
