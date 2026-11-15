//go:build !linux

package toolchain

import (
	"errors"
	"testing"
)

// ownBytes has no FIEMAP here; the base image's tests run on linux only.
func ownBytes(string) (int64, error) { return 0, errors.New("no FIEMAP") }

// noCloneDir: the base image's tests run on linux only.
func noCloneDir(t *testing.T) string {
	t.Skip("no tmpfs here")
	return ""
}
