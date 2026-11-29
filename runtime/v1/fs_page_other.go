//go:build !linux || (!amd64 && !arm64)

package v1

func readDirPagePlatform(path string, from int64, limit int) (FSDirPage, error) {
	return readDirPageSorted(path, from, limit)
}
