//go:build !linux

package stage0front

// statFile gives no stat off Linux, so StatSums hashes every file.
func statFile(name string) (FileStat, bool) { return FileStat{}, false }
