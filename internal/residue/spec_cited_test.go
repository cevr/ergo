package residue

import (
	"testing"
)

// TestSpecItemsCited pins the prose-only rule on fixed text, so the mutant
// runner's copy of the checkout (no .git) judges it: an item no source
// cites must be listed, a listed item that is cited (or is gone) fails,
// and only Go and Ergo source cites (a Markdown file does not). The
// citation reads as SpecCitationsResolve reads one (one reader): an
// ancestor heading names the item, a heading's prefix is not whole words,
// and an item in a fenced block is no item.
// Mutants: residue-spec-items-cited-uncited-passes,
// residue-spec-items-cited-stale-row-passes,
// residue-spec-items-cited-prefix-cites,
// residue-spec-items-cited-markdown-cites.
func TestSpecItemsCited(t *testing.T) {
	specs := map[string]string{
		"zrows": "# Rows\n\n## Capability rows\n\n1. One.\n2. Two.\n\n" +
			"## Zero values and definite initialisation\n\n1. Zero.\n\n" +
			"```\n7. not an item\n```\n\n" +
			"## Totality\n\n### Tail results\n\n3. Tail.\n\n" +
			"## G2. Fork-tree defects\n\n4. Report.\n",
	}
	items := specItemsOf(specs)
	if got := len(specTextItems(specs["zrows"])); got != 5 {
		t.Errorf("the spec has %d items, want 5 (the fenced number is no item)", got)
	}
	// The uncited items of the fixed spec: the notes.md citation of
	// "Capability rows 2" is no citation, and the a.go one of
	// "Totality 3" reaches the item under its subsection.
	uncited := func() map[string]bool {
		return map[string]bool{
			"zrows\trows / zero values and definite initialisation\t1": true,
			"zrows\trows / capability rows\t2":                         true,
			"zrows\trows / fork-tree defects\t4":                       true,
		}
	}
	sources := map[string]string{
		"a.go":     "// (zrows.md, Capability rows 1)",
		"b.go":     "// (zrows.md, Totality 3)",
		"notes.md": "// (zrows.md, Capability rows 2)",
	}
	group := func(sources map[string]string, onlySources bool) map[string][]specCite {
		out := map[string][]specCite{}
		for path, text := range sources {
			var cs []specCite
			if onlySources {
				cs = specSourceCites(path, text)
			} else {
				for _, m := range specSourceCitationLines(text) {
					cs = append(cs, specCite{m[1], m[2], m[3]})
				}
			}
			for _, c := range cs {
				out[c.spec] = append(out[c.spec], c)
			}
		}
		return out
	}
	if !specCitationSource("a.go") || !specCitationSource("b.ergo") || specCitationSource("notes.md") || specCitationSource("conformance/upstream/k/a.go") {
		t.Error("a citation's sources are the tracked Go and Ergo files, not a document or an input")
	}
	for _, c := range []struct {
		name    string
		sources map[string]string
		list    map[string]bool
		want    int
	}{
		{"every uncited item listed", sources, uncited(), 0},
		{"an uncited item unlisted", sources, map[string]bool{
			"zrows\trows / zero values and definite initialisation\t1": true,
			"zrows\trows / fork-tree defects\t4":                       true,
		}, 1},
		{"a listed item that is cited", sources, add(uncited(), "zrows\trows / capability rows\t1"), 1},
		{"a row of no item", sources, add(uncited(), "zrows\trows / entry\t9"), 1},
		{"a Markdown file cites nothing", sources, uncited(), 1}, // see the cited-notes case below
		{"a heading prefix is not whole words", map[string]string{
			"a.go": "// (zrows.md, Capability row 2)",
		}, add(add(uncited(), "zrows\trows / totality / tail results\t3"), "zrows\trows / capability rows\t1"), 0},
	} {
		list := c.list
		if c.name == "a Markdown file cites nothing" {
			// Count the Markdown citation and the row it would resolve
			// goes stale: the filter is what keeps it uncited.
			if got := specCitedProblems(items, group(c.sources, false), list); len(got) != c.want {
				t.Errorf("%s: %v, want %d problems", c.name, got, c.want)
			}
			continue
		}
		if got := specCitedProblems(items, group(c.sources, true), list); len(got) != c.want {
			t.Errorf("%s: %v, want %d problems", c.name, got, c.want)
		}
	}
}

// add returns a copy of list with row.
func add(list map[string]bool, row string) map[string]bool {
	out := map[string]bool{row: true}
	for k := range list {
		out[k] = true
	}
	return out
}
