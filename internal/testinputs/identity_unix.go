//go:build unix

package testinputs

import (
	"io/fs"
	"path/filepath"
	"strconv"
	"syscall"
)

// identity names the directory that info, the stat of name, describes,
// without consulting the file system again.
func identity(name string, info fs.FileInfo) (string, error) {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return strconv.FormatUint(uint64(stat.Dev), 10) + ":" + strconv.FormatUint(uint64(stat.Ino), 10), nil
	}
	return filepath.EvalSymlinks(name)
}
