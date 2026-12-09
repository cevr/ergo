package residue

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// worktreeFiles lists, in git's order, every file under root that a
// pathspec matches and that a commit of the working tree would take: the
// tracked files still on disk, and the untracked files that are not
// ignored. A tracked path deleted in the working tree is left out, so a
// rule reads the tree a person has, not the index's last recorded state:
// a violation typed but not yet added fails a run, and a deleted file is
// never read.
func worktreeFiles(t TB, root string, pathspecs ...string) []string {
	t.Helper()
	files, err := worktreeFileList(root, pathspecs...)
	if err != nil {
		t.Fatalf("%v", err)
	}
	return files
}

// worktreeFileList is worktreeFiles for a caller that reports errors
// instead of failing a test.
func worktreeFileList(root string, pathspecs ...string) ([]string, error) {
	ls := exec.Command("git", append([]string{"--no-optional-locks", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, pathspecs...)...)
	ls.Dir = root
	out, err := ls.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %v", err)
	}
	var files []string
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if name == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, name)); err != nil {
			if os.IsNotExist(err) {
				continue // tracked, deleted in the working tree
			}
			return nil, fmt.Errorf("stat %s: %v", name, err)
		}
		files = append(files, name)
	}
	return files, nil
}
