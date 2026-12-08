package residue

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// specUncitedList is the spec items that no source cites, one
// `file<TAB>heading<TAB>number` row each: the spec text is prose today and
// a row records the debt. The list is exact: an uncited item that no row
// names fails, and so does a row whose item a source now cites (or the
// spec no longer holds), so the number only falls, and a new spec item
// must bring its citation.
const specUncitedList = "testdata/spec-uncited.txt"

// specItem is one numbered item of a spec text: its number, the heading
// path it sits under (its sections' titles, outermost first), and every
// heading a citation may name it by, as specItems reads them.
type specItem struct {
	number  string
	heading string
	names   map[string]bool
}

// specItemKey names an item as a row does: the spec file (its base name
// without ".md", as a citation names it), the heading path it sits under,
// and its number.
type specItemKey struct{ spec, heading, number string }

// row is the item's row in specUncitedList.
func (k specItemKey) row() string { return k.spec + "\t" + k.heading + "\t" + k.number }

// specTextItems reads text's numbered items. It reads an item as specItems
// does (its heading titles and its fenced-block rule), and keeps the
// headings a citation may name it by: danglingCites resolves a citation
// against every heading above a number, so an item cited by its section's
// parent is cited.
func specTextItems(text string) []specItem {
	type heading struct {
		level int
		title string
	}
	var out []specItem
	var stack []heading
	fence := false
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if level := len(line) - len(strings.TrimLeft(line, "#")); level > 0 && level <= 6 && strings.HasPrefix(line[level:], " ") {
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				stack = stack[:len(stack)-1]
			}
			title := strings.ToLower(strings.NewReplacer("`", "", "*", "").Replace(strings.TrimSpace(line[level:])))
			title = specRuleID.ReplaceAllString(title, "")
			stack = append(stack, heading{level, title})
			continue
		}
		if m := specItemLine.FindStringSubmatch(line); m != nil && len(stack) > 0 {
			names, parts := map[string]bool{}, make([]string, len(stack))
			for i, h := range stack {
				names[h.title] = true
				parts[i] = h.title
			}
			out = append(out, specItem{number: m[1], heading: strings.Join(parts, " / "), names: names})
		}
	}
	return out
}

// specItemsOf reads every rule spec text's items, keyed as its row is.
// Two numbered lines with one heading path and number are one item: a
// citation names that pair, so it cites both or neither.
func specItemsOf(specs map[string]string) map[specItemKey]map[string]bool {
	items := map[specItemKey]map[string]bool{}
	for spec, text := range specs {
		for _, it := range specTextItems(text) {
			items[specItemKey{spec, it.heading, it.number}] = it.names
		}
	}
	return items
}

// specCite is a citation: the spec file it names, its heading words and
// its number.
type specCite struct{ spec, title, number string }

// specSourceCitationLines is the citations SpecCitationsResolve reads from
// one source text: specCitation's submatches, over each line that holds
// ".md, " (a citation lies inside one line, and the pattern takes no
// newline).
func specSourceCitationLines(text string) [][]string {
	if !strings.Contains(text, ".md, ") {
		return nil
	}
	var out [][]string
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, ".md, ") {
			out = append(out, specCitation.FindAllStringSubmatch(line, -1)...)
		}
	}
	return out
}

// specSourceCites is one tracked file's citations of spec items. A
// document or an input cites none: only Go and Ergo text cites an item.
func specSourceCites(path, text string) []specCite {
	if !specCitationSource(path) {
		return nil
	}
	ms := specSourceCitationLines(text)
	out := make([]specCite, 0, len(ms))
	for _, m := range ms {
		out = append(out, specCite{m[1], m[2], m[3]})
	}
	return out
}

// specItemCited reports whether a citation names the item, by the same
// test danglingCites makes: the heading words match a heading above the
// item in whole words (with an optional trailing "rule" or "rules") and
// the number is the item's.
func specItemCited(it specItem, cites []specCite) bool {
	for _, c := range cites {
		want := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(c.title), " rules"), " rule")
		if c.number != it.number {
			continue
		}
		for name := range it.names {
			if name == want || strings.HasPrefix(name, want+" ") || strings.HasPrefix(name, want+",") {
				return true
			}
		}
	}
	return false
}

// specItemText reports whether a spec file is read for items: the rule
// specs, never README.md (an index: its numbered reading list is no rule,
// and its upper-case name is no citation target) or support.md (a label
// index with no item).
func specItemText(spec string) bool { return spec != "README" && spec != "support" }

// specCitationSource reports whether path is a file whose text cites a
// spec item: Go and Ergo source (a comment, a diagnostic or a law), never
// a document or an input (SpecCitationsResolve reads the same set).
func specCitationSource(path string) bool {
	return (strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".ergo")) && !docExempt(path)
}

// specCitedProblems holds the spec items to the citation list: an uncited
// item must be a row, and a row whose item a source cites, or that the
// spec no longer holds, must go (the list only shrinks).
func specCitedProblems(items map[specItemKey]map[string]bool, cites map[string][]specCite, listed map[string]bool) []string {
	var problems []string
	held := map[string]bool{}
	for k, names := range items {
		row := k.row()
		held[row] = true
		if specItemCited(specItem{k.number, k.heading, names}, cites[k.spec]) {
			if listed[row] {
				problems = append(problems, fmt.Sprintf("%s: %q is cited now: delete its row", specUncitedList, row))
			}
			continue
		}
		if !listed[row] {
			problems = append(problems, fmt.Sprintf("docs/spec/%s.md: item %s under %q is cited by no source: cite it from a comment, a diagnostic or a law, or add its row to %s", k.spec, k.number, k.heading, specUncitedList))
		}
	}
	for row := range listed {
		if !held[row] {
			problems = append(problems, fmt.Sprintf("%s: %q names no item of docs/spec: delete its row", specUncitedList, row))
		}
	}
	sort.Strings(problems)
	return problems
}

// SpecItemsCited: a spec item is prose until a source cites it, so every
// numbered item of a rule spec (docs/spec/*.md but README.md, an index,
// and support.md, a label index) is cited by Go or Ergo source, or is a row
// of testdata/spec-uncited.txt. The list is exact in both directions, so
// the prose-only count only falls. Mutants:
// residue-spec-items-cited-uncited-passes (an unlisted uncited item
// passes), residue-spec-items-cited-stale-row-passes (a cited item's row
// passes), residue-spec-items-cited-prefix-cites (a citation's heading
// matches as a bare prefix), residue-spec-items-cited-markdown-cites (a
// document cites an item).
func SpecItemsCited(t TB) {
	repo := specRoot(t)
	specs, cites := map[string]string{}, map[string][]specCite{}
	for _, f := range gitFiles(t, repo) {
		isSpec := strings.HasPrefix(f, "docs/spec/") && strings.HasSuffix(f, ".md") && !strings.Contains(f[len("docs/spec/"):], "/")
		spec := ""
		if isSpec {
			spec = strings.TrimSuffix(f[len("docs/spec/"):], ".md")
		}
		if isSpec && !specItemText(spec) {
			continue
		}
		if !isSpec && !specCitationSource(f) {
			continue
		}
		if !isSpec {
			// The same read SpecCitationsResolve keeps (id "cites"), so a
			// file's citations are matched once per run, by one reader.
			if ms := memoFile("cites", f, func() [][]string {
				data, err := readFile(filepath.Join(repo, f))
				if err != nil {
					return nil
				}
				return specSourceCitationLines(string(data))
			}); len(ms) > 0 {
				for _, m := range ms {
					cites[m[1]] = append(cites[m[1]], specCite{m[1], m[2], m[3]})
				}
			}
			continue
		}
		data, err := readFile(filepath.Join(repo, f))
		if err != nil {
			t.Fatal(err)
		}
		specs[spec] = string(data)
	}
	listed := map[string]bool{}
	data, err := readFile(specUncitedList)
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || f[0] == "" || f[1] == "" || f[2] == "" {
			t.Errorf("%s:%d: want `file<TAB>heading<TAB>number`, got %q", specUncitedList, i+1, line)
			continue
		}
		if listed[line] {
			t.Errorf("%s:%d: %q has a second row", specUncitedList, i+1, line)
			continue
		}
		listed[line] = true
	}
	for _, p := range specCitedProblems(specItemsOf(specs), cites, listed) {
		t.Error(p)
	}
}
