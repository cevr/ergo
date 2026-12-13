package v1

import (
	"os"

	"github.com/cevr/ergo/runtime/rt"
)

// The clone primitive of std fs's CloneFile (fs/hostwrites.ergo,
// cloneVia): a copy-on-write copy of a file, which shares the source's
// blocks until either is written. The per-host call is cloneFile
// (fs_clone_linux.go, fs_clone_darwin.go, fs_clone_other.go); the typed
// failures (fs.Unsupported is an Ergo type: only the body makes one), the
// mode and the removal of a half-made destination are the Ergo body's, so
// both routes give one outcome.

// The stage of FSHostCloneFile's failure: which step the errno is of.
const (
	cloneAtSource          = 0 // opening from
	cloneAtDestination     = 1 // making to: nothing was made
	cloneFailedMade        = 2 // the clone failed; to was made empty
	cloneUnsupportedMade   = 3 // no clone here; to was made empty
	cloneUnsupportedNoMade = 4 // no clone here; nothing was made
)

// FSHostCloneFile clones the file at from to a new file at to, which it
// makes (never replaces), and answers the errno, 0 on success, and its
// stage: 0 opening from, 1 making to, 2 the clone with to made, 3 no
// clone on this file system with to made, 4 no clone on this host with
// nothing made. A made to has mode 0600 less the umask until the body
// gives it from's mode; the body removes a made to on failure.
//
//ergo:host
//ergo:wait none
func FSHostCloneFile(from string, to string) (int, int) { return cloneFile(from, to) }

// Lstat is the file at path below the root, a symbolic link that is the
// last element of path described itself (os.Root.Lstat); its Name is the
// last element of path as given.
//
//ergo:host
//ergo:wait none
func (r *HostRoot) Lstat(_ *rt.Task, path string) (Info, error) {
	var info Info
	err := r.in(path, func(root *os.Root) error {
		fi, err := root.Lstat(path)
		if err != nil {
			return err
		}
		info = Info{Name: fi.Name(), Size: int(fi.Size()), Dir: fi.IsDir(), Perm: int(fi.Mode().Perm())}
		return nil
	})
	return info, err
}

// Remove removes the file, the link or the empty directory at path below
// the root (os.Root.Remove): a link that is the last element is removed,
// never followed.
//
//ergo:host
//ergo:wait none
func (r *HostRoot) Remove(_ *rt.Task, path string) error {
	return r.in(path, func(root *os.Root) error { return root.Remove(path) })
}

// RemoveAll removes path below the root and everything below it
// (os.Root.RemoveAll): nothing at path is no failure, and a link below it
// is removed, never followed.
//
//ergo:host
//ergo:wait none
func (r *HostRoot) RemoveAll(_ *rt.Task, path string) error {
	return r.in(path, func(root *os.Root) error { return root.RemoveAll(path) })
}

// FSHostRootLstat is r.Lstat(path)'s size and mode (its type bits and
// permissions), or its failure: the raw twin of fs's rootLstat.
//
//ergo:host
//ergo:wait none
func FSHostRootLstat(r *HostRoot, path string) (int, int, int, string) {
	info, err := r.Lstat(nil, path)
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

// FSHostRootRemove is r.Remove(path)'s failure, 0 for none: the raw twin
// of fs's rootRemove.
//
//ergo:host
//ergo:wait none
func FSHostRootRemove(r *HostRoot, path string) (int, string) {
	if err := r.Remove(nil, path); err != nil {
		return rootFailure(err)
	}
	return 0, ""
}

// FSHostRootRemoveAll is r.RemoveAll(path)'s failure, 0 for none: the raw
// twin of fs's rootRemoveAll.
//
//ergo:host
//ergo:wait none
func FSHostRootRemoveAll(r *HostRoot, path string) (int, string) {
	if err := r.RemoveAll(nil, path); err != nil {
		return rootFailure(err)
	}
	return 0, ""
}
