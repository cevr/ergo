//go:build unix

package toolchain

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// locks says whether lock excludes other installs.
const locks = true

// holds says whether a process's hold excludes an entry's removal.
const holds = true

// lock takes an exclusive flock on path, the install lock of one release.
// When another process holds it, waiting runs (when set) and lock waits.
// The kernel drops the lock when its holder dies.
func lock(path string, waiting func()) (func(), error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		if waiting != nil {
			waiting()
		}
		for err = syscall.Flock(fd, syscall.LOCK_EX); errors.Is(err, syscall.EINTR); {
			err = syscall.Flock(fd, syscall.LOCK_EX)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// acquireHold takes this process's shared hold on the entry at dir/name:
// the shared flock on its hold file. It fails with fs.ErrNotExist when
// the entry (or its hold file) is not there. Every process may hold the
// entry at once; the lock is shared.
func acquireHold(dir, name string) (*entryHold, error) {
	f, err := os.Open(filepath.Join(dir, name, holdName))
	if err != nil {
		return nil, err
	}
	fd := int(f.Fd())
	for {
		err = syscall.Flock(fd, syscall.LOCK_SH)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &entryHold{f: f}, nil
}

// heldEntryProblem is Patch's refusal to replace the entry at out, which
// does not prove itself (problem), while a process holds it: that process
// executes the entry's compile, so it is replaced when that process ends.
func heldEntryProblem(out, problem string) error {
	return fmt.Errorf("the IR compiler entry %s does not prove itself (%s) and a process is using it: it is replaced when that process ends", out, problem)
}

// freeHold tries to take the exclusive lock on the entry's hold file,
// which succeeds only when no process holds the entry: the caller
// removes the entry and then calls release. It never waits, for a holder
// may run until its process ends; free is false when one holds the
// entry. An entry with no hold file is free: no process holds it.
func freeHold(dir, name string) (release func(), free bool, err error) {
	f, err := os.Open(filepath.Join(dir, name, holdName))
	if errors.Is(err, fs.ErrNotExist) {
		return func() {}, true, nil
	}
	if err != nil {
		return func() {}, false, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		f.Close()
		return func() {}, false, nil
	}
	if err != nil {
		f.Close()
		return func() {}, false, err
	}
	return func() { f.Close() }, true, nil
}
