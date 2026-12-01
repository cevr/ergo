//go:build !linux && !darwin

package source

import "os"

// StatOf is the stat of the file at abs, a symbolic link followed: its
// size and modification time (this system's change time and inode are
// not read).
func StatOf(abs string) (Stat, error) {
	info, err := os.Stat(abs)
	if err != nil {
		return Stat{}, err
	}
	return Stat{Size: info.Size(), Mtime: info.ModTime().UnixNano()}, nil
}
