package residue

import (
	"testing"
)

// TestGitCallRule pins the rule on fixed sources.
func TestGitCallRule(t *testing.T) {
	for _, c := range []struct {
		src  string
		bad  int
		name string
	}{
		{`exec.Command("git", "status")`, 1, "a bare call"},
		{`exec.Command("git", args...)`, 1, "arguments built elsewhere"},
		{`exec.CommandContext(ctx, "git", "-C", dir, "ls-files")`, 1, "a context call"},
		{`run(t, dir, "git", append(identity, "add", ".")...)`, 1, "a helper that takes the program"},
		{`exec.Command("git", append([]string{"-C", dir}, args...)...)`, 1, "the switch not first"},
		{`exec.Command("git", "--no-optional-locks", "status")`, 0, "the switch first"},
		{`exec.Command("git", append([]string{"--no-optional-locks", "-C", dir}, args...)...)`, 0, "the switch first in an append"},
		{`exec.Command("git", []string{"--no-optional-locks", "status"}...)`, 0, "the switch first in a literal"},
		{`command("git", "rev-parse", "HEAD")`, 1, "a helper with literal arguments"},
		{`run("git", args...)`, 1, "a helper with arguments spread"},
		{`exec.Command("git", sub)`, 1, "exec.Command with any argument"},
		{`link(t, bin, "git", realTools["git"])`, 0, "git named as a tool"},
		{`exec.LookPath("git")`, 0, "no arguments after git"},
		{`filepath.Join(dir, "git")`, 0, "git as the last argument"},
		{`f([]string{"git", "sh"})`, 0, "git in a list"},
	} {
		src := "package p\n\nfunc f() {\n\t" + c.src + "\n}\n"
		if got := gitCallsTakingLocks(t, "p.go", []byte(src)); len(got) != c.bad {
			t.Errorf("%s: %s: %d calls flagged, want %d", c.name, c.src, len(got), c.bad)
		}
	}
}
