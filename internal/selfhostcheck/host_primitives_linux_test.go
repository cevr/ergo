package selfhostcheck

import (
	"fmt"
	"strings"
	"syscall"
	"testing"
)

// deepFolder makes under root/top a chain of n folders of 250-byte names
// (each beside a sibling, so a walk up must search), longer than PATH_MAX
// in all, and gives the names to enter in turn from root. At level deny
// (if not negative) the folder can be entered but not read, until the test
// ends. It builds the chain through mkdirat and openat, which only Linux's
// syscall package offers; host_primitives_other_test.go is its twin elsewhere.
func deepFolder(t *testing.T, root, top string, n, deny int) []string {
	t.Helper()
	comps := []string{top}
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkdirat(fd, top, 0o755); err != nil {
		t.Fatal(err)
	}
	next, err := syscall.Openat(fd, top, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	syscall.Close(fd)
	if err != nil {
		t.Fatal(err)
	}
	fd = next
	defer syscall.Close(fd)
	for i := range n {
		name := fmt.Sprintf("%03d", i) + strings.Repeat("d", 247)
		for _, s := range []string{"a" + name[1:], name} {
			if err := syscall.Mkdirat(fd, s, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		next, err := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		if i == deny {
			if err := syscall.Fchmod(next, 0o311); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				syscall.Fchmod(next, 0o755)
				syscall.Close(next)
			})
		}
		if i != deny {
			defer syscall.Close(next)
		}
		comps = append(comps, name)
		fd = next
	}
	return comps
}
