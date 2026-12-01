package source

import (
	"os"
	"path/filepath"
	"testing"
)

// TestInsideRefusesAnotherCheckout: go run ./scripts/residue runs only in
// the repository it was built from, so a command started from another
// directory (an agent's default one, another checkout) reads and writes
// nothing there. A folder of the root, through a link or not, is inside;
// a sibling whose name starts with the root's, the parent and no root are
// not. Mutant: residue-inside-sibling (Inside takes a path that leaves the root
// for a sibling for inside).
func TestInsideRefusesAnotherCheckout(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	for _, d := range []string{"repo/sub/deep", "repo-other"} {
		if err := os.MkdirAll(filepath.Join(base, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(filepath.Join(root, "sub"), link); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cwd, root string
		inside    bool
	}{
		{root, root, true},
		{filepath.Join(root, "sub", "deep"), root, true},
		{link, root, true},
		{filepath.Join(base, "repo-other"), root, false},
		{base, root, false},
		{root, "", false},
		{root, "repo", false},
	} {
		if err := Inside(c.cwd, c.root); (err == nil) != c.inside {
			t.Errorf("Inside(%q, %q) = %v, want inside %v", c.cwd, c.root, err, c.inside)
		}
	}
}
