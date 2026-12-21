package v1

// FSDirPage is one batch of a folder's children for fs.Host's
// ReadDirPage: Next is where the following batch starts and More says
// whether there is one.
type FSDirPage struct {
	Children []FSDirEntry
	Next     int64
	More     bool
}

// FSReadDirPage reads at most limit children of the folder at path,
// starting at from (0 is the start), each with its non-following lstat
// metadata. On Linux (amd64, arm64) it reads getdents from the kernel
// offset from and returns the offset after the last child it keeps, so a
// folder of millions of entries is never held whole; elsewhere it pages a
// sorted listing by index. A page with More is never empty.
//
//ergo:host
//ergo:wait none
func FSReadDirPage(path string, from int64, limit int) (FSDirPage, error) {
	if limit < 1 {
		limit = 1
	}
	return readDirPagePlatform(path, from, limit)
}

// readDirPageSorted pages the sorted listing of path by index: the
// portable reader, which reads the whole folder for every page.
func readDirPageSorted(path string, from int64, limit int) (FSDirPage, error) {
	all, err := FSScanDir(path)
	if err != nil {
		return FSDirPage{}, err
	}
	start := int(from)
	if start < 0 || start > len(all) {
		start = len(all)
	}
	end := min(start+limit, len(all))
	return FSDirPage{Children: all[start:end:end], Next: int64(end), More: end < len(all)}, nil
}
