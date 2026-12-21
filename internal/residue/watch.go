package residue

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cevr/ergo/internal/residue/source"
)

// The listing (git's tracked and untracked unignored paths) changes only
// when a path is made, removed or renamed in a folder git walks, which
// changes that folder's times, or when git's index or exclude file
// changes. So a run keeps the stats of those (the watch) and an unchanged
// watch says the listing is the last run's, without running git.
//
// A folder git walks is every folder of the tree but .git and the folders
// git ignores whole: a new path in any of them changes the times of the
// nearest folder that was there before.

// treeWatch is the watch of root: each folder git walks ("." the root),
// and git's index and info/exclude, with their stats.
func treeWatch(root string) (map[string]statKey, error) {
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "-o", "-i", "--exclude-standard", "--directory")
	ls.Dir = root
	out, err := ls.Output()
	if err != nil {
		return nil, err
	}
	// A folder git lists whole holds only ignored paths; git skips it only
	// when a pattern ignores the folder itself (check-ignore says which).
	var whole []string
	for name := range strings.SplitSeq(string(out), "\x00") {
		if strings.HasSuffix(name, "/") {
			whole = append(whole, name)
		}
	}
	ignored := map[string]bool{}
	if len(whole) > 0 {
		check := exec.Command("git", "--no-optional-locks", "check-ignore", "-z", "--stdin")
		check.Dir = root
		check.Stdin = strings.NewReader(strings.Join(whole, "\x00") + "\x00")
		out, err := check.Output()
		if err != nil {
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 { // 1: none is ignored
				return nil, err
			}
		}
		for name := range strings.SplitSeq(string(out), "\x00") {
			if dir, ok := strings.CutSuffix(name, "/"); ok {
				ignored[dir] = true
			}
		}
	}
	var paths []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == ".git" || ignored[rel] {
			return filepath.SkipDir
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if git := gitDir(root); git != "" {
		for _, f := range []string{"index", "info/exclude"} {
			if rel, err := filepath.Rel(root, filepath.Join(git, f)); err == nil {
				paths = append(paths, filepath.ToSlash(rel))
			}
		}
	}
	watch := make(map[string]statKey, len(paths))
	keys := make([]statKey, len(paths))
	missing := make([]bool, len(paths))
	source.StatAll(root, paths, func(i int, st statKey, err error) {
		keys[i], missing[i] = st, err != nil
	})
	for i, p := range paths {
		if missing[i] {
			keys[i] = statKey{Size: -1}
		}
		watch[p] = keys[i]
	}
	return watch, nil
}

// gitDir is root's git folder: .git, or the folder a .git file names.
func gitDir(root string) string {
	dot := filepath.Join(root, ".git")
	info, err := os.Stat(dot)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return dot
	}
	data, err := os.ReadFile(dot)
	if err != nil {
		return ""
	}
	dir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	return dir
}

// watchUnchanged reports whether every path of watch has its stat, and
// one older than written (a stat that recent is not trusted).
func watchUnchanged(root string, watch map[string]statKey, written time.Time) bool {
	trusted := written.Add(-2 * time.Second)
	paths := make([]string, 0, len(watch))
	for p := range watch {
		paths = append(paths, p)
	}
	var changed atomic.Bool
	source.StatAll(root, paths, func(i int, st statKey, err error) {
		kept := watch[paths[i]]
		if err != nil {
			st = statKey{Size: -1}
		}
		if st != kept || err == nil && !time.Unix(0, max(st.Mtime, st.Ctime)).Before(trusted) {
			changed.Store(true)
		}
	})
	return !changed.Load()
}
