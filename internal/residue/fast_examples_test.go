package residue

import (
	"slices"
	"testing"
)

// The fix's law: what -fix writes leaves the check nothing to report, and
// a list with nothing to fix is left byte for byte. Killer of
// residue-fast-fix-keeps-unnamed and residue-fast-fix-adds-nothing: the
// command runs the check, not the fix, so only this reaches its code.
func TestFastTierFixLeavesNothing(t *testing.T) {
	defaults := []string{"a", "b", "c"}
	isDefault := func(p string) bool { return slices.Contains(defaults, p) }
	named := map[string][]string{"a": {"row-a"}, "c": {"row-c"}, "z": {"row-z"}}
	for _, c := range []struct {
		text string
		name string
	}{
		{"# header\na\nc\n", "clean"},
		{"# header\nc\na\n", "clean in another order"},
		{"# header\na\nb\nc\n", "a default no row names"},
		{"# header\na\nz\nc\n", "a program that is not a default"},
		{"# header\na\n", "a named default missing"},
		{"# header\n", "an empty list"},
	} {
		fixed := fixFastTier(c.text, named, isDefault)
		if got := fastTierProblems(fastTierListed(fixed), named, isDefault); len(got) != 0 {
			t.Errorf("%s: after the fix %q: %v", c.name, fixed, got)
		}
		if len(fastTierProblems(fastTierListed(c.text), named, isDefault)) == 0 && fixed != c.text {
			t.Errorf("%s: a clean list was rewritten to %q", c.name, fixed)
		}
	}
}
