package residue

import (
	"os/exec"
	"path/filepath"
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

// TestSpecCitationExpandsHyphensListsAndRanges pins the one shared
// citation reader on fixed text: a hyphenated spec name, a comma/and
// list and a "to"/"-" range each widen to every item they name, a
// Markdown link is no citation, and a range wider than the bound names
// only its ends. Mutants: residue-speccite-hyphen-spec-skipped (a
// hyphenated spec name is skipped), residue-speccite-list-as-range (a
// comma/and list reads as a range), residue-speccite-dash-range-dropped
// (a "-" range reads as two items), residue-speccite-to-range-dropped
// (a "to" range reads as two items), residue-speccite-range-unbounded (a
// huge range expands without bound) and residue-speccite-markdown-link-read
// (a Markdown link counts as a citation).
func TestSpecCitationExpandsHyphensListsAndRanges(t *testing.T) {
	cite := func(spec, heading string, nums ...string) [][]string {
		var out [][]string
		for _, n := range nums {
			out = append(out, []string{spec + ".md, " + heading + " " + n, spec, heading, n})
		}
		return out
	}
	for _, c := range []struct {
		line string
		want [][]string
		name string
	}{
		{"// (rows.md, Totality 1)", cite("rows", "Totality", "1"), "a single item"},
		{"// (docs/spec/content-mappers.md, Core contract 2)", cite("content-mappers", "Core contract", "2"), "a hyphenated spec name"},
		{"// (docs/spec/zrows-extra.md, The hierarchy of checks 3)", cite("zrows-extra", "The hierarchy of checks", "3"), "another hyphenated spec name"},
		{"// (runtime.md, Machines and actors 1 and 5)", cite("runtime", "Machines and actors", "1", "5"), "an and list"},
		{"// (types.md, Unions 1, 2 and 4)", cite("types", "Unions", "1", "2", "4"), "a comma and list"},
		{"// (types.md, Codecs 1, 6 and 7)", cite("types", "Codecs", "1", "6", "7"), "a comma list with a gap"},
		{"// (runtime.md, Timeouts 10-11)", cite("runtime", "Timeouts", "10", "11"), "a dash range"},
		{"// (zrows.md, Timeouts 10-13)", cite("zrows", "Timeouts", "10", "11", "12", "13"), "a dash range past its ends"},
		{"// (stdlib.md, Testing 7 to 12)", cite("stdlib", "Testing", "7", "8", "9", "10", "11", "12"), "a to range"},
		{"// (runtime.md, Machines and actors 6, 7, 11 to 18)", cite("runtime", "Machines and actors", "6", "7", "11", "12", "13", "14", "15", "16", "17", "18"), "a list ending in a range"},
		{"// (zrows.md, Totality 1 to 100)", cite("zrows", "Totality", "1", "100"), "a range past the bound names only its ends"},
		{"// [zrows.md, Totality 1](zrows.md)", nil, "a Markdown link is no citation"},
		{"// [see](zrows.md, Totality 1)", nil, "a Markdown link target is no citation"},
	} {
		got := extractSpecCitations(c.line)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
			continue
		}
		for i := range got {
			if strings.Join(got[i], "\x00") != strings.Join(c.want[i], "\x00") {
				t.Errorf("%s: %v, want %v", c.name, got, c.want)
				break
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

// TestTopLevelDocLinksResolve pins the top-level document link rule on
// fixed text, so the mutant runner's copy of the checkout (no .git)
// judges it, and then runs the rule on the tree when there is a checkout
// to run it on. Mutants: residue-doclinks-missing-allowed (a missing
// target passes), residue-doclinks-fence-read (a fenced link counts),
// residue-doclinks-inline-read (a link spelled in inline code counts),
// residue-doclinks-external-checked (a web target is checked as a file)
// residue-doclinks-slice-read (slice notation counts as a link) and
// residue-doclinks-skips-spec-subdirs (docs/spec/ and docs/specs/ are
// not checked).
func TestTopLevelDocLinksResolve(t *testing.T) {
	present := map[string]bool{
		"docs/spec/lsp.md": true, "docs/spec/runtime.md": true,
		"docs/tooling.md": true, "examples/lintpack": true,
	}
	exists := func(p string) bool { return present[p] }
	for _, c := range []struct {
		text     string
		problems int
		name     string
	}{
		{"[ok](spec/lsp.md)", 0, "a link that resolves"},
		{"[missing](spec/nope.md)", 1, "a link that does not resolve"},
		{"[anchored](spec/lsp.md#lint)", 0, "an anchor cuts before the check"},
		{"[local](#lint)", 0, "an anchor alone names no file"},
		{"[web](https://example.invalid/x.md)", 0, "a web target is not a file"},
		{"[mail](mailto:a@example.invalid)", 0, "a mailto target is not a file"},
		{"`[code](spec/nope.md)`", 0, "a link spelled in inline code"},
		{"```\n[x](spec/nope.md)\n```", 0, "a link in a fenced block"},
		{"prose [x](spec/nope.md) more", 1, "a missing link in prose"},
		{"[dir](../examples/lintpack)", 0, "a folder target resolves"},
		{"[`label`](spec/runtime.md)", 0, "a link whose label is code"},
		{"func NewSome[T any](v T) Option[T]", 0, "slice notation after a name"},
		{"a[0](missing.md)", 0, "an index after a name"},
	} {
		if got := docLinkProblems("docs/design.md", c.text, exists); len(got) != c.problems {
			t.Errorf("%s: %v, want %d problems", c.name, got, c.problems)
		}
	}
	checked := checkedDocLinkFiles([]string{
		"README.md", "docs/tooling.md", "docs/spec/types.md",
		"docs/specs/native-backend/architecture.md", "docs/receipts/check-speed.md",
		"docs/research/traceability.md", "docs/research/actor-library.md",
		"docs/spec/notes.txt",
	})
	wantChecked := "docs/tooling.md,docs/spec/types.md,docs/specs/native-backend/architecture.md,docs/receipts/check-speed.md,docs/research/traceability.md"
	if got := strings.Join(checked, ","); got != wantChecked {
		t.Errorf("checkedDocLinkFiles: %s, want %s", got, wantChecked)
	}
	if problems := docLinkProblems("docs/spec/types.md", "[broken](nope.md)", exists); len(problems) != 1 {
		t.Errorf("a broken link in docs/spec/types.md: %v, want 1 problem", problems)
	}
	if _, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output(); err == nil {
		TopLevelDocLinksResolve(t)
	}
}

// TestResidue runs every rule over the tree, as go run ./scripts/residue
// does without -fix, and fails on any finding: the rules are the tree's
// invariants, and a green run here is the command's green run.
func TestResidue(t *testing.T) {
	out, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skip("no git checkout to run the rules on")
	}
	var findings strings.Builder
	res, err := Run(strings.TrimSpace(string(out)), &findings, Options{Store: filepath.Join(t.TempDir(), "answers")})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed > 0 || findings.Len() > 0 {
		t.Errorf("residue rules found %d failures:\n%s", res.Failed, findings.String())
	}
}
