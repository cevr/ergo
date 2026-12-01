package residue

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMovedPathRule reads a fixture repository whose first commit is its
// F: an unchanged path passes, a gone path passes, and an edited one fails
// with the text that names its repository. It catches
// ds-moved-hash-unchecked (this package's ledger), which the checkout
// alone does not while downstream/moved is empty.
func TestMovedPathRule(t *testing.T) {
	repo := t.TempDir()
	gitIn := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"--no-optional-locks", "-C", repo, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(repo, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn("init", "-q")
	write("kept/a.txt", "a\n")
	write("edited/b.txt", "b\n")
	write("gone/c.txt", "c\n")
	gitIn("add", ".")
	gitIn("commit", "-q", "-m", "F")
	f := gitIn("rev-parse", "HEAD")
	var lines []movedLine
	for _, path := range []string{"kept", "edited", "gone"} {
		lines = append(lines, movedLine{path: path, tree: gitIn("rev-parse", "HEAD:"+path), repository: "example/" + path})
	}
	if problems := frozenProblems(repo, lines, f); len(problems) != 0 {
		t.Fatalf("at F: %q, want none", problems)
	}
	write("edited/b.txt", "b, edited after F\n")
	gitIn("rm", "-q", "-r", "gone")
	gitIn("add", ".")
	gitIn("commit", "-q", "-m", "after F")
	want := []string{"edited moved to example/edited at " + f + "; make this change there"}
	if problems := frozenProblems(repo, lines, f); strings.Join(problems, "\n") != strings.Join(want, "\n") {
		t.Fatalf("after F: %q, want %q", problems, want)
	}
}
