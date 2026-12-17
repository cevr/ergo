package residue

import (
	"testing"
)

// TestSpecStatusRules pins the generator on fixed text: an edited Status
// paragraph is rewritten (spec1a-status-by-hand-passes), a designed entry
// that names a witness is a problem (spec1a-designed-with-witness), and a
// construct's witness is checked though no table renders it
// (spec1a-construct-witness-unchecked).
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
	readme := "# R\n\nThe constructs' status is in status.json.\n"
	got, ps := generateStatus("README.md", readme, ledger, false)
	if len(ps) != 0 || got != readme {
		t.Errorf("README with no status table: %q, problems %v", got, ps)
	}
	if _, ps := statusProblems(ledger, map[string]string{"a.md": "# A\n\nStatus: **implemented**: the rule runs.\n", "README.md": readme}, nil, exists); len(ps) != 0 {
		t.Errorf("README with no status table: %v", ps)
	}
	bad := statusLedger{Constructs: []statusConstruct{{Construct: "X", Status: "designed", Cell: "Designed", Section: "a", Witnesses: []string{"p:TestA"}}}}
	if _, ps := statusProblems(bad, map[string]string{}, nil, exists); len(ps) != 1 {
		t.Errorf("a designed construct naming a witness: %v, want one problem", ps)
	}
}
