//go:build !linux

package toolchain

import "errors"

// ownBytes has no FIEMAP here; the base image's tests run on linux only.
func ownBytes(string) (int64, error) { return 0, errors.New("no FIEMAP") }
