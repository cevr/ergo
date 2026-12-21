//go:build !linux

package selfhostcheck

import "testing"

// deepFolder is the twin of the Linux helper in host_primitives_linux_test.go:
// the chain longer than PATH_MAX is built through mkdirat and openat, which
// this platform's syscall package does not offer, so the test that asks for
// it skips here (the native route it checks targets linux/amd64, NB-4).
func deepFolder(t *testing.T, _, _ string, _, _ int) []string {
	t.Helper()
	t.Skip("the deep-folder getwd law needs mkdirat and openat, which only Linux's syscall package offers (NB-4: the native route targets linux/amd64)")
	return nil
}
