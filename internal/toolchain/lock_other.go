//go:build !unix

package toolchain

import (
	"fmt"
	"os"
	"path/filepath"
)

// locks says whether lock excludes other installs.
const locks = false

// holds says whether a process's hold excludes an entry's removal: it
// cannot, where the platform has no flock. Nothing is evicted there, and
// an entry that does not prove itself is not replaced: the root keeps
// every entry until it is removed by hand.
const holds = false

// lock is a no-op where flock does not exist: two installs at once each
// download, and the rename that publishes a release lets one win.
func lock(string, func()) (func(), error) { return func() {}, nil }

// acquireHold opens the entry's hold file, so a Patch still takes an
// entry that is there, and excludes nothing.
func acquireHold(dir, name string) (*entryHold, error) {
	f, err := os.Open(filepath.Join(dir, name, holdName))
	if err != nil {
		return nil, err
	}
	return &entryHold{f: f}, nil
}

// heldEntryProblem is Patch's refusal to replace the entry at out, which
// does not prove itself (problem): freeHold cannot tell a live user from a
// free entry on this host, and removing it would be a guess, so it stays
// until a person removes it when no ergo runs.
func heldEntryProblem(out, problem string) error {
	return fmt.Errorf("the IR compiler entry %s does not prove itself (%s), and this host cannot tell whether a process is using it, so ergo does not remove it: remove %s by hand when no ergo runs", out, problem, out)
}

// freeHold cannot tell a live user from a free entry: it never says free.
func freeHold(string, string) (func(), bool, error) { return func() {}, false, nil }
