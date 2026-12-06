package residue

import (
	"fmt"
	"strings"
	"testing"
)

// TestDocsListedRules pins the ledger rule on fixed text, so the mutant
// runner's copy of the checkout (no .git) judges it.
func TestDocsListedRules(t *testing.T) {
	ledger := "# a comment\n" +
		"README.md\t-\twhat it is\n" +
		"docs/spec/rows.md\t40000\trows\n" +
		"examples/**/README.md\t-\tone example\n" +
		"hosts/*/README.md\t-\tone host\n"
	rows, problems := parseDocLedger(ledger)
	if len(problems) != 0 || len(rows) != 4 {
		t.Fatalf("parse: %d rows, problems %v", len(rows), problems)
	}
	for _, c := range []struct {
		tracked  []string
		problems int
		name     string
	}{
		{[]string{"README.md", "docs/spec/rows.md", "go.mod"}, 0, "every document listed"},
		{[]string{"README.md", "docs/spec/rows.md", "docs/notes.md"}, 1, "a new document"},
		{[]string{"README.md"}, 1, "an exact row with no file"},
		{[]string{"README.md", "docs/spec/rows.md", "examples/README.md", "examples/a/b/README.md"}, 0, "a ** glob at any depth"},
		{[]string{"README.md", "docs/spec/rows.md", "hosts/go/README.md", "hosts/go/x/README.md"}, 1, "a * glob stays in one segment"},
		{[]string{"README.md", "docs/spec/rows.md", "x/testdata/a.md", "conformance/upstream/k/README.md"}, 0, "exempt inputs"},
		{[]string{"README.md", "docs/spec/rows.md", "docs/specx/rows.md"}, 1, "a glob's literal text is literal"},
	} {
		if got := docsListedProblems(c.tracked, rows); len(got) != c.problems {
			t.Errorf("%s: %v, want %d problems", c.name, got, c.problems)
		}
		// The fix's law: what -fix writes leaves the check nothing to report.
		fixed, problems := parseDocLedger(fixDocLedger(ledger, c.tracked, rows, "/nonexistent/residue-docs"))
		if got := append(problems, docsListedProblems(c.tracked, fixed)...); len(got) != 0 {
			t.Errorf("%s: after the fix: %v", c.name, got)
		}
	}
	for _, c := range []struct {
		ledger string
		name   string
	}{
		{"README.md\twhat it is\n", "two fields"},
		{"README.md\tlots\twhat it is\n", "a budget that is not bytes"},
		{"README.md\t-\tit\nREADME.md\t-\tagain\n", "a second row"},
		{"README.md\t-\t \n", "no job"},
	} {
		if _, problems := parseDocLedger(c.ledger); len(problems) != 1 {
			t.Errorf("%s: problems %v, want 1", c.name, problems)
		}
	}
}

// TestDocsBudgetsHold pins the budget rule on fixed text: a numeric
// budget is a ceiling in bytes on each file its row governs, and an exact
// row's budget wins over a glob's. Mutants docs-budget-*.
func TestDocsBudgetsHold(t *testing.T) {
	ledger := "README.md\t-\twhat it is\n" +
		"docs/**/README.md\t100\tone folder\n" +
		"docs/big/README.md\t200\tthe big folder\n" +
		"docs/spec/rows.md\t40\trows\n"
	rows, problems := parseDocLedger(ledger)
	if len(problems) != 0 {
		t.Fatalf("parse: %v", problems)
	}
	tracked := []string{"README.md", "docs/README.md", "docs/a/README.md", "docs/big/README.md", "docs/spec/rows.md"}
	at := map[string]int64{"README.md": 1 << 20, "docs/README.md": 100, "docs/a/README.md": 100, "docs/big/README.md": 200, "docs/spec/rows.md": 40}
	over := func(f string, by int64) map[string]int64 {
		s := map[string]int64{}
		for k, v := range at {
			s[k] = v
		}
		s[f] += by
		return s
	}
	for _, c := range []struct {
		sizes map[string]int64
		over  []string
		name  string
	}{
		{at, nil, "every file at its budget; a - row holds nothing"},
		{over("docs/spec/rows.md", 1), []string{"docs/spec/rows.md"}, "an exact row one byte over"},
		{over("docs/a/README.md", 1), []string{"docs/a/README.md"}, "a glob row holds each of its files"},
		{over("docs/README.md", 1), []string{"docs/README.md"}, "a glob row at depth zero"},
		{over("docs/big/README.md", -50), nil, "the exact row's budget counts, not the glob's"},
		{over("docs/big/README.md", 1), []string{"docs/big/README.md"}, "the exact row's budget is a ceiling"},
	} {
		got := docsBudgetProblems(tracked, rows, c.sizes)
		if len(got) != len(c.over) {
			t.Errorf("%s: %v, want %v over", c.name, got, c.over)
			continue
		}
		for i, f := range c.over {
			want := fmt.Sprintf("%s: %d bytes, over its budget of %d bytes", f, c.sizes[f], c.sizes[f]-1)
			if !strings.HasPrefix(got[i], want) || !strings.Contains(got[i], "move what a check can state into the check, then shrink the document") {
				t.Errorf("%s: %q, want it to start %q and say how to shrink", c.name, got[i], want)
			}
		}
	}
}

// TestSpecCitationRules pins the citation rule on fixed text.
func TestSpecCitationRules(t *testing.T) {
	specs := map[string]string{
		"zrows": "# Rows\n\n## Capability rows\n\n1. One.\n2. Two.\n\n" +
			"## Zero values and definite initialisation\n\n1. Zero.\n\n```\n7. not an item\n```\n\n" +
			"## Totality\n\n### Tail results\n\n3. Tail.\n\n## G2. Fork-tree defects\n\n4. Report.\n",
	}
	for _, c := range []struct {
		source string
		dangle int
		name   string
	}{
		{"// (zrows.md, Capability rows 2)", 0, "an item of its section"},
		{"// (zrows.md, Capability rows 3)", 1, "an item past the section's end"},
		{"// (zrows.md, Zero values 1)", 0, "a heading's first words"},
		{"// (zrows.md, Zero val 1)", 1, "a prefix that is not whole words"},
		{"// (zrows.md, Zero values and definite initialisation 7)", 1, "a number in a fenced block"},
		{"// (zrows.md, Totality 3)", 0, "an item of a subsection"},
		{"// (zrows.md, Capability rows rule 1)", 0, "a trailing rule"},
		{"// (zrows.md, Entry 4)", 1, "no such section"},
		{"// (zrows.md, Fork-tree defects 4)", 0, "a heading after its rule id"},
		{"// (notes.md, Entry 4)", 0, "not a spec file"},
	} {
		if got := danglingCitations(map[string]string{"a.go": c.source}, specs); len(got) != c.dangle {
			t.Errorf("%s: %v, want %d dangling", c.name, got, c.dangle)
		}
	}
	dangling := map[string]bool{citationKey("a.go", "zrows.md, Entry 4"): true, citationKey("b.go", "zrows.md, Entry 4"): true}
	for _, c := range []struct {
		allow    map[string]string
		problems int
		name     string
	}{
		{map[string]string{citationKey("a.go", "zrows.md, Entry 4"): "U", citationKey("b.go", "zrows.md, Entry 4"): "U"}, 0, "every dangling citation listed"},
		{map[string]string{citationKey("a.go", "zrows.md, Entry 4"): "U"}, 1, "a new dangling citation"},
		{map[string]string{citationKey("a.go", "zrows.md, Entry 4"): "U", citationKey("b.go", "zrows.md, Entry 4"): "U", citationKey("c.go", "zrows.md, Entry 4"): "U"}, 1, "a row that no longer dangles"},
	} {
		if got := citationProblems(dangling, c.allow); len(got) != c.problems {
			t.Errorf("%s: %v, want %d problems", c.name, got, c.problems)
		}
	}
}
