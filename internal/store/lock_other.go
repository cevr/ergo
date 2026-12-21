//go:build !unix

package store

import (
	"io/fs"
	"os"
)

const evicts = false

type inodeKey struct{ dev, ino uint64 }

func inodeOf(fs.FileInfo) (inodeKey, bool) { return inodeKey{}, false }

func statOf(path string) FileStat {
	info, err := os.Stat(path)
	if err != nil {
		return FileStat{}
	}
	return FileStat{Size: info.Size(), MTime: info.ModTime().UnixNano()}
}

func lockShared(*os.File) error { return nil }

func tryLockExclusive(*os.File) bool { return false }

func sameFile(f *os.File, path string) bool { return true }

func held(string) bool { return true }

func removeRecord(string) bool { return false }

func takeAside(string, string) bool { return false }
