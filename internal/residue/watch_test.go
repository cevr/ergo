package residue

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestWatchSeesEveryNewPath: a run that sees its watch unchanged answers
// from the last listing without running git, so every change git's
// listing would show must change the watch: a new file in a folder with
// listed files, a new file in a folder that holds only ignored files, a
// new folder, and a file git starts to track. A change only to an ignored
// folder leaves it. Mutants: residue-watch-no-index (the watch leaves out
// git's index), residue-watch-skips-whole-folders (the watch skips each
// folder git lists whole, ignored by a pattern or not).
func TestWatchSeesEveryNewPath(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(rel, text string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q")
	write(".gitignore", "*.log\nout/\n")
	write("a/kept.txt", "a")
	write("logs/run.log", "ignored")
	write("out/x", "ignored")
	write("untracked.txt", "u")
	git("add", ".gitignore", "a/kept.txt")
	later := time.Now().Add(time.Hour) // every stat is trusted
	for _, step := range []struct {
		what    string
		change  func()
		changed bool
	}{
		{"nothing", func() {}, false},
		{"a file in an ignored folder", func() { write("out/y", "ignored") }, false},
		{"a new file beside a listed one", func() { write("a/new.txt", "n") }, true},
		{"a new file in a folder of ignored files", func() { write("logs/new.txt", "n") }, true},
		{"a new folder", func() { write("b/c/new.txt", "n") }, true},
		{"git tracks an untracked file", func() { git("add", "untracked.txt") }, true},
	} {
		watch, err := treeWatch(root)
		if err != nil {
			t.Fatal(err)
		}
		step.change()
		if got := !watchUnchanged(root, watch, later); got != step.changed {
			t.Errorf("%s: the watch changed = %v, want %v", step.what, got, step.changed)
		}
	}
}
