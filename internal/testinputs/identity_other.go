//go:build !unix

package testinputs

import (
	"io/fs"
	"path/filepath"
)

// identity names the directory that info, the stat of name, describes. Off
// Unix it resolves the path, which also logs each ancestor as an input: more
// than the run reads, never less.
func identity(name string, _ fs.FileInfo) (string, error) {
	return filepath.EvalSymlinks(name)
}
