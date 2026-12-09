package residue

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// TestResidueReadsUncommittedWorkingTree: a rule reads the working tree a
// commit would take, not the index's last recorded state. A violation in
// an untracked file fails before `git add`, and a tracked file deleted in
// the working tree is gone from the listing, so no rule reads the deleted
// file. Mutants: residue-worktree-untracked (the listing leaves out the
// untracked files), residue-worktree-deleted (a path deleted in the
// working tree is still listed).
func TestResidueReadsUncommittedWorkingTree(t *testing.T) {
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
	write("scripts/ok.sh", "HOME=\"$d\" XDG_DATA_HOME=\"$d\" \"$WORK\" new lane\n")
	write("scripts/gone.sh", "\"$WORK\" new lane\n")
	git("add", "scripts/ok.sh", "scripts/gone.sh")
	git("-c", "user.name=residue", "-c", "user.email=residue@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
	// Added but not staged: a rule run now must already report it.
	write("scripts/added.sh", "\"$WORK\" new lane\n")
	// Deleted but not staged: a rule run now must not read it.
	if err := os.Remove(filepath.Join(root, "scripts", "gone.sh")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	rec := &T{name: "WorkScriptsKeepTheirRegistry"}
	done := make(chan struct{})
	go func() {
		defer close(done)
		WorkScriptsKeepTheirRegistry(rec)
	}()
	<-done
	want := []string{
		"scripts/added.sh runs work init, new or adopt but sets no HOME: its scratch base lands in the user's list of bases",
		"scripts/added.sh runs work init, new or adopt but sets no XDG_DATA_HOME: its scratch base lands in the user's list of bases",
	}
	if !rec.Failed || !slices.Equal(rec.Lines, want) {
		t.Errorf("an untracked violation beside an unstaged deletion: failed=%v, lines=%q, want %q", rec.Failed, rec.Lines, want)
	}
}
