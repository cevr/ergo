package v1

import (
	"path/filepath"
	"time"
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

// FSHostLockFile is FSLockFile(path, wait nanoseconds): the lock's
// number, -1 for none; or its failure and whether it names the gate
// (path + ".gate").
//
//ergo:host
//ergo:wait none
func FSHostLockFile(path string, wait int64) (int, int, bool, string) {
	n, err := FSLockFile(path, time.Duration(wait))
	if err != nil {
		e, at, reason := rawFailure(err)
		return -1, e, at != path, reason
	}
	return n, 0, false, ""
}
