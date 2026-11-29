package v1

import "os"

// FSOwnership is the body type of fs.Owns.ReadOwnership on the host:
// Allocated is the entry's allocated bytes (512 * blocks), Shared the part
// of them the file system reports as shared with other files, and Measured
// whether an extent map was read (false: Shared is 0 and says nothing).
type FSOwnership struct {
	Allocated int
	Shared    int
	Measured  bool
}

// FSReadOwnership is the body of fs.Host's ReadOwnership. It reads the
// entry at path without following a trailing link; only a regular file is
// measured, and a failure after the entry was read (a file it may not
// open, a file system with no extent map) leaves it Unmeasured.
//
//ergo:host
//ergo:wait none
func FSReadOwnership(path string) (FSOwnership, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return FSOwnership{}, fsErr(path, err)
	}
	var e FSEntry
	fillFSEntryStat(fi, &e)
	out := FSOwnership{Allocated: e.AllocatedBytes}
	if !fi.Mode().IsRegular() {
		return out, nil
	}
	if shared, ok := sharedExtentBytes(path, e.Dev, e.Ino); ok {
		out.Shared = min(shared, out.Allocated)
		out.Measured = true
	}
	return out, nil
}
