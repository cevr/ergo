//go:build !linux

package main

import "testing"

// noCloneDir: the base image is linux only.
func noCloneDir(t *testing.T) string {
	t.Skip("no tmpfs here")
	return ""
}
