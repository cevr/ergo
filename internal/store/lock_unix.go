//go:build unix

package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// evicts reports that this platform has flock(2), which every removal
// rests on; elsewhere the store removes nothing.
const evicts = true

type inodeKey struct{ dev, ino uint64 }

// inodeOf is info's inode, and whether the platform names one.
func inodeOf(info fs.FileInfo) (inodeKey, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return inodeKey{}, false
	}
	return inodeKey{uint64(st.Dev), uint64(st.Ino)}, true
}

// statOf is the status of the file at path, following links; the zero
// value when there is none.
func statOf(path string) FileStat {
	info, err := os.Stat(path)
	if err != nil {
		return FileStat{}
	}
	k, _ := inodeOf(info)
	return FileStat{Dev: k.dev, Ino: k.ino, Size: info.Size(), MTime: info.ModTime().UnixNano()}
}

func flock(f *os.File, how int) error {
	for {
		err := syscall.Flock(int(f.Fd()), how)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

func lockShared(f *os.File) error { return flock(f, syscall.LOCK_SH) }

func tryLockExclusive(f *os.File) bool { return flock(f, syscall.LOCK_EX|syscall.LOCK_NB) == nil }

// sameFile reports whether path still names the file f has open.
func sameFile(f *os.File, path string) bool {
	open, err := f.Stat()
	if err != nil {
		return false
	}
	named, err := os.Stat(path)
	return err == nil && os.SameFile(open, named)
}

// held reports whether a process holds the record at path (Register).
func held(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return !tryLockExclusive(f)
}

// removeRecord removes the head record at path unless a process holds it,
// and reports whether it did.
func removeRecord(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	return tryLockExclusive(f) && sameFile(f, path) && os.Remove(path) == nil
}

// takeAside removes the directory entry at path when its exclusive flock
// is free: under the lock, and with path still naming the locked folder,
// it renames the folder into Root/staging under a name no builder uses,
// then removes it. A reader then finds the entry whole or not at all. It
// reports whether the entry left path.
func takeAside(root, path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	if !tryLockExclusive(f) || !sameFile(f, path) {
		f.Close()
		return false
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		f.Close()
		return false
	}
	staging := filepath.Join(root, "staging")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		f.Close()
		return false
	}
	aside := filepath.Join(staging, "removing-"+hex.EncodeToString(nonce[:]))
	err = os.Rename(path, aside)
	f.Close()
	if err != nil {
		return false
	}
	removeTree(aside)
	return true
}

// removeTree removes a tree whose folders an entry made read-only (the
// shared IR compiler's): it gives each folder its write bit back first.
func removeTree(path string) {
	if os.RemoveAll(path) == nil {
		return
	}
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o755)
		}
		return nil
	})
	_ = os.RemoveAll(path)
}
