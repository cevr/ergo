package residue

import (
	"testing"
)

// TestSpecStatusRules pins the generator on fixed text.
func TestSpecStatusRules(t *testing.T) {
	ledger := statusLedger{
		Paragraphs: []statusParagraph{{File: "a.md", Heading: "A", Status: "implemented", Text: ": the rule runs.", Witnesses: []string{"p:TestA"}}},
		Constructs: []statusConstruct{{Construct: "X", Status: "designed", Cell: "Designed", Section: "[a](a.md)"}},
	}
	exists := func(dir, name string) bool { return dir == "p" && name == "TestA" }
	for _, c := range []struct {
		name, text string
		listed     bool
		problems   int
		changed    bool
	}{
		{"generated", "# A\n\nStatus: **implemented**: the rule runs.\n", false, 0, false},
		{"edited by hand", "# A\n\nStatus: **implemented**: the rule runs, and more.\n", false, 0, true},
		{"a paragraph of two lines", "# A\n\nStatus: **implemented**: the rule\nruns.\n", false, 0, true},
		{"a section paragraph with no entry", "# A\n\nStatus: **implemented**: the rule runs.\n\n## B\n\nStatus: built.\n", false, 1, false},
		{"the same on the allowlist", "# A\n\nStatus: **implemented**: the rule runs.\n\n## B\n\nStatus: built.\n", true, 0, false},
		{"an opening paragraph by hand on the allowlist", "# A\n\nStatus: built.\n", true, 0, true},
		{"a paragraph in a fence", "# A\n\nStatus: **implemented**: the rule runs.\n\n## B\n\n```\nStatus: built.\n```\n", false, 0, false},
	} {
		got, ps := generateStatus("a.md", c.text, ledger, c.listed)
		if len(ps) != c.problems {
			t.Errorf("%s: problems %v, want %d", c.name, ps, c.problems)
		}
		if (got != c.text) != c.changed {
			t.Errorf("%s: generated %q", c.name, got)
		}
	}
	for _, c := range []struct {
		status    string
		witnesses []string
		problems  int
	}{
		{"designed", nil, 0},
		{"designed", []string{"p:TestA"}, 1},
		{"implemented", nil, 1},
		{"implemented", []string{"p:TestB"}, 1},
		{"partly implemented", []string{"p:TestA"}, 0},
		{"checked", []string{"p:TestA"}, 1},
	} {
		if got := witnessProblems("w", c.status, c.witnesses, exists); len(got) != c.problems {
			t.Errorf("%s %v: %v, want %d problems", c.status, c.witnesses, got, c.problems)
		}
	}
	readme := "# R\n\n" + statusTableHead + "\n| X | Implemented | [a](a.md) |\n\nAfter.\n"
	got, _ := generateStatus("README.md", readme, ledger, false)
	if want := "# R\n\n" + statusTableMark + "\n\n" + statusTableHead + "\n| X | Designed | [a](a.md) |\n\nAfter.\n"; got != want {
		t.Errorf("README table:\n%s\nwant\n%s", got, want)
	}
	if again, _ := generateStatus("README.md", got, ledger, false); again != got {
		t.Errorf("README table is not stable:\n%s", again)
	}
}
