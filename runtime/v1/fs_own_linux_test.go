//go:build linux && (amd64 || arm64)

package v1

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const linuxFiClone = 0x40049409 // _IOW(0x94, 9, int)

// TestFSReadOwnershipSeesClones writes a file, measures it, reflinks it
// (FICLONE) and measures both: the original shares nothing, and after the
// clone each shares its whole extent. It skips where the test's temporary
// file system has no extent map or cannot clone (tmpfs, ext4). Mutants
// fs-own-shared-any (every extent counted shared) and fs-own-shared-never.
func TestFSReadOwnershipSeesClones(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte(strings.Repeat("reclaim ", 64*1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(a, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	before, err := FSReadOwnership(a)
	if err != nil {
		t.Fatal(err)
	}
	if !before.Measured {
		t.Skip("the temporary file system has no extent map")
	}
	if before.Allocated == 0 || before.Shared != 0 {
		t.Fatalf("a fresh file: %+v, want allocated bytes and none shared", before)
	}
	src, err := os.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.Create(b)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, dst.Fd(), linuxFiClone, src.Fd()); errno != 0 {
		t.Skipf("the temporary file system cannot clone: %v", errno)
	}
	for _, p := range []string{a, b} {
		got, err := FSReadOwnership(p)
		if err != nil {
			t.Fatal(err)
		}
		if !got.Measured || got.Shared == 0 || got.Shared != got.Allocated {
			t.Fatalf("%s after the clone: %+v, want every allocated byte shared", filepath.Base(p), got)
		}
	}
	dirGot, err := FSReadOwnership(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirGot.Measured || dirGot.Shared != 0 {
		t.Fatalf("a directory: %+v, want unmeasured and none shared", dirGot)
	}
}
