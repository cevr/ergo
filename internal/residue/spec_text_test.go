package residue

import (
	"testing"
)

// TestSpecTextRules pins the two text rules on fixed text.
func TestSpecTextRules(t *testing.T) {
	for _, c := range []struct {
		text             string
		history, retired int
		name             string
	}{
		{"1. **R5.** A scope closes what it owns (q54).", 1, 0, "a question number"},
		{"Checked (check-v1 stage C, 196r; review 9).", 3, 0, "stage, unit and round"},
		{"1. **R5.** See [decisions](../decisions.md#q54-owner).", 0, 0, "a link target"},
		{"A record field; G1 holds; R3 and Gap 25 apply.", 0, 0, "rule ids"},
		{"A struct literal names every field.", 0, 1, "struct in prose"},
		{"A `struct` is refused; a Go struct maps to a record.", 0, 0, "code and Go's construct"},
		{"```go\ntype T struct { x int }\nvar v = T{}\n```\nA record.", 0, 0, "a fenced block"},
		{"## Prior art\n\nGleam's records (q12) and Go's interface.\n## Rules\n\nA service.", 0, 1, "a prior art section"},
		{"1. A rule. *Prior art:* Rust's `Drop` (round 3).", 0, 0, "inline prior art"},
		{"Status: **implemented** (L8 B2).", 0, 0, "a generated status line"},
	} {
		if got := historyHits(c.text); len(got) != c.history {
			t.Errorf("%s: history %v, want %d", c.name, got, c.history)
		}
		if got := retiredHits(c.text); len(got) != c.retired {
			t.Errorf("%s: retired %v, want %d", c.name, got, c.retired)
		}
	}
	// The allowlist is exact over every file: a listed file that holds the
	// rule, and an unlisted one that breaks it, are both problems.
	files := map[string]string{"a.md": "A rule (q1).", "b.md": "A rule.", "c.md": "A rule (q2)."}
	for _, c := range []struct {
		allow    map[string]string
		problems int
		name     string
	}{
		{map[string]string{"a.md": "U", "c.md": "U"}, 0, "the breaking files listed"},
		{map[string]string{"a.md": "U"}, 1, "the last file unlisted"},
		{map[string]string{"a.md": "U", "b.md": "U", "c.md": "U"}, 1, "a clean file listed"},
		{map[string]string{"a.md": "U", "c.md": "U", "d.md": "U"}, 1, "no such file"},
	} {
		if got := specRuleProblems(files, c.allow, "allow.txt", "history", historyHits); len(got) != c.problems {
			t.Errorf("%s: %v, want %d problems", c.name, got, c.problems)
		}
	}
}
