package residue

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The tracked documents are a closed set: every tracked Markdown file is a
// row of testdata/docs.txt, and a spec item that source cites exists. Both
// rules read `git ls-files` and file text only.

// docRow is one row of testdata/docs.txt: path-or-glob, budget ("-" for a
// file not yet rewritten) and the file's one job.
type docRow struct {
	path, budget, job string
	glob              *regexp.Regexp // nil for an exact row
}

// docExempt reports whether a tracked path is outside the document set:
// the vendored corpus and every package's testdata, which are inputs.
func docExempt(path string) bool {
	return strings.HasPrefix(path, "conformance/upstream/") || strings.Contains(path, "/testdata/")
}

// docGlob compiles a ledger glob: "*" stays inside one path segment and
// "**/" is any number of segments.
func docGlob(g string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(g); {
		switch {
		case strings.HasPrefix(g[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case g[i] == '*':
			b.WriteString("[^/]*")
			i++
		default:
			b.WriteString(regexp.QuoteMeta(g[i : i+1]))
			i++
		}
	}
	b.WriteString("$")
	return regexp.MustCompile(b.String())
}

// parseDocLedger reads docs.txt; a malformed or repeated row is a problem.
func parseDocLedger(text string) ([]docRow, []string) {
	var rows []docRow
	var problems []string
	seen := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || f[0] == "" || strings.TrimSpace(f[2]) == "" {
			problems = append(problems, fmt.Sprintf("docs.txt:%d: want `path-or-glob<TAB>budget<TAB>job`, got %q", i+1, line))
			continue
		}
		if n, err := strconv.Atoi(f[1]); f[1] != "-" && (err != nil || n <= 0) {
			problems = append(problems, fmt.Sprintf("docs.txt:%d: budget %q is neither bytes nor -", i+1, f[1]))
			continue
		}
		if seen[f[0]] {
			problems = append(problems, fmt.Sprintf("docs.txt:%d: %s has a second row", i+1, f[0]))
			continue
		}
		seen[f[0]] = true
		row := docRow{path: f[0], budget: f[1], job: f[2]}
		if strings.Contains(f[0], "*") {
			row.glob = docGlob(f[0])
		}
		rows = append(rows, row)
	}
	return rows, problems
}

// docsListedProblems holds the tracked files to the ledger: each tracked
// Markdown file outside the exempt classes matches a row, and each exact
// row names a tracked Markdown file.
func docsListedProblems(tracked []string, rows []docRow) []string {
	var problems []string
	missing, stale := docsUnlisted(tracked, rows)
	for _, f := range missing {
		problems = append(problems, fmt.Sprintf("%s: a document with no row in testdata/docs.txt: run go run ./scripts/residue -fix to add it, then write its job", f))
	}
	for _, path := range stale {
		problems = append(problems, fmt.Sprintf("testdata/docs.txt: %s is not a tracked document: run go run ./scripts/residue -fix to drop its row", path))
	}
	return problems
}

// fixDocLedger is docs.txt with a row added for each unlisted document (its
// job is its first heading, budget "-", in path order) and each exact row
// of a document that is gone dropped (owner q393: a tool's fix is made,
// not reported).
func fixDocLedger(text string, tracked []string, rows []docRow, repo string) string {
	missing, stale := docsUnlisted(tracked, rows)
	gone := map[string]bool{}
	for _, path := range stale {
		gone[path] = true
	}
	var out []string
	for _, line := range strings.SplitAfter(text, "\n") {
		path, _, isRow := strings.Cut(line, "\t")
		if isRow && !strings.HasPrefix(line, "#") {
			if gone[path] {
				continue
			}
			for len(missing) > 0 && missing[0] < path {
				out = append(out, docRowFor(repo, missing[0]))
				missing = missing[1:]
			}
		}
		out = append(out, line)
	}
	for _, f := range missing {
		out = append(out, docRowFor(repo, f))
	}
	return strings.Join(out, "")
}

// docRowFor is the docs.txt row the fix adds for a document: its first
// heading is its job until a person writes one.
func docRowFor(repo, path string) string {
	job := "(no heading: write its one job)"
	if data, err := readFile(filepath.Join(repo, path)); err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			if h, ok := strings.CutPrefix(line, "# "); ok && strings.TrimSpace(h) != "" {
				job = strings.TrimSpace(h)
				break
			}
		}
	}
	return path + "\t-\t" + job + "\n"
}

// docsUnlisted is the tracked documents no row covers, sorted, and the
// exact rows that name no tracked document.
func docsUnlisted(tracked []string, rows []docRow) (missing, stale []string) {
	exact := map[string]bool{}
	for _, r := range rows {
		if r.glob == nil {
			exact[r.path] = true
		}
	}
	docs := map[string]bool{}
	for _, f := range tracked {
		if !strings.HasSuffix(f, ".md") || docExempt(f) {
			continue
		}
		docs[f] = true
		if exact[f] {
			continue
		}
		listed := false
		for _, r := range rows {
			if r.glob != nil && r.glob.MatchString(f) {
				listed = true
				break
			}
		}
		if !listed {
			missing = append(missing, f)
		}
	}
	for _, r := range rows {
		if r.glob == nil && !docs[r.path] {
			stale = append(stale, r.path)
		}
	}
	sort.Strings(missing)
	return missing, stale
}

// docRowOf is the row that governs a path: its exact row, else the first
// glob row that matches it, else nil.
func docRowOf(rows []docRow, f string) *docRow {
	var glob *docRow
	for i, r := range rows {
		if r.glob == nil && r.path == f {
			return &rows[i]
		}
		if glob == nil && r.glob != nil && r.glob.MatchString(f) {
			glob = &rows[i]
		}
	}
	return glob
}

// docsBudgetProblems holds each document to its row's budget: a numeric
// budget is a ceiling in bytes, "-" none. A document only shrinks under
// its budget; the number is never raised to fit it.
func docsBudgetProblems(tracked []string, rows []docRow, sizes map[string]int64) []string {
	var problems []string
	for _, f := range tracked {
		if !strings.HasSuffix(f, ".md") || docExempt(f) {
			continue
		}
		row := docRowOf(rows, f)
		if row == nil || row.budget == "-" {
			continue
		}
		budget, _ := strconv.ParseInt(row.budget, 10, 64)
		if size := sizes[f]; size > budget {
			problems = append(problems, fmt.Sprintf("%s: %d bytes, over its budget of %d bytes in testdata/docs.txt: move what a check can state into the check, then shrink the document", f, size, budget))
		}
	}
	sort.Strings(problems)
	return problems
}

// gitFiles lists the checkout's tracked files.
func gitFiles(t TB, repo string) []string {
	t.Helper()
	out, err := exec.Command("git", "--no-optional-locks", "-C", repo, "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files
}

// DocsAreListed: a document is added only with a ledger row, and a
// row goes with its file.
func DocsAreListed(t TB) {
	data, err := readFile("testdata/docs.txt")
	if err != nil {
		t.Fatal(err)
	}
	rows, problems := parseDocLedger(string(data))
	repo := specRoot(t)
	tracked := gitFiles(t, repo)
	if fixing && len(problems) == 0 {
		text := fixDocLedger(string(data), tracked, rows, repo)
		if err := writeChanged("testdata/docs.txt", text); err != nil {
			t.Fatal(err)
		}
		rows, problems = parseDocLedger(text)
	}
	problems = append(problems, docsListedProblems(tracked, rows)...)
	sizes := map[string]int64{}
	for _, f := range tracked {
		if row := docRowOf(rows, f); row != nil && row.budget != "-" && strings.HasSuffix(f, ".md") && !docExempt(f) {
			if info, err := os.Stat(filepath.Join(repo, f)); err == nil {
				sizes[f] = info.Size()
			}
		}
	}
	problems = append(problems, docsBudgetProblems(tracked, rows, sizes)...)
	for _, p := range problems {
		t.Error(p)
	}
}

// specCitation matches a citation of a numbered spec item in source:
// "(rows.md, Totality 1)".
var specCitation = regexp.MustCompile(`\b([a-z]+)\.md, ([A-Z][A-Za-z' -]*?) (\d+)\b`)

var specItemLine = regexp.MustCompile(`^(\d+)\. `)

// specRuleID matches the rule id a heading starts with ("G2. Fork-tree
// defects"): a citation names the section by its words.
var specRuleID = regexp.MustCompile(`^[a-z]+\d+[a-z]?\. `)

// specItems maps each heading of a spec text, lower-cased, to the numbers
// of the items under it, its subsections' included.
func specItems(text string) map[string]map[string]bool {
	type heading struct {
		level int
		title string
	}
	out := map[string]map[string]bool{}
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
		if m := specItemLine.FindStringSubmatch(line); m != nil {
			for _, h := range stack {
				if out[h.title] == nil {
					out[h.title] = map[string]bool{}
				}
				out[h.title][m[1]] = true
			}
		}
	}
	return out
}

// citationKey is a dangling citation's allowlist key: the citing file and
// the citation, so a moved line keeps its row.
func citationKey(file, cite string) string { return file + "\t" + cite }

// danglingCitations lists, by key, the citations in sources (path to text)
// of an item that specs (name without ".md" to text) does not hold. A
// citation names its section by the heading or by the heading's first
// words ("Zero values" for "Zero values and definite initialisation"),
// with an optional trailing "rule" or "rules".
func danglingCitations(sources, specs map[string]string) map[string]bool {
	cites := map[string][][]string{}
	for file, text := range sources {
		cites[file] = specCitation.FindAllStringSubmatch(text, -1)
	}
	return danglingCites(cites, specs)
}

// danglingCites is danglingCitations on the citations of each source
// (specCitation's submatches).
func danglingCites(cites map[string][][]string, specs map[string]string) map[string]bool {
	items := map[string]map[string]map[string]bool{}
	out := map[string]bool{}
	for file, ms := range cites {
		for _, m := range ms {
			spec, ok := specs[m[1]]
			if !ok {
				continue
			}
			if items[m[1]] == nil {
				items[m[1]] = specItems(spec)
			}
			want := strings.TrimSuffix(strings.TrimSuffix(strings.ToLower(m[2]), " rules"), " rule")
			found := false
			for title, nums := range items[m[1]] {
				if (title == want || strings.HasPrefix(title, want+" ") || strings.HasPrefix(title, want+",")) && nums[m[3]] {
					found = true
					break
				}
			}
			if !found {
				out[citationKey(file, m[0])] = true
			}
		}
	}
	return out
}

// citationProblems holds the dangling citations to an exact allowlist
// (key to owner): an unlisted dangling citation and a listed one that
// resolves (or is gone) are both problems, so the list only shrinks.
func citationProblems(dangling map[string]bool, allow map[string]string) []string {
	var problems []string
	for key := range dangling {
		if _, ok := allow[key]; !ok {
			file, cite, _ := strings.Cut(key, "\t")
			problems = append(problems, fmt.Sprintf("%s: %q names no item of docs/spec: cite the item that states the rule", file, cite))
		}
	}
	for key, owner := range allow {
		if !dangling[key] {
			problems = append(problems, fmt.Sprintf("testdata/spec-citations-allow.txt: %q resolves or is gone: delete its row (owner %s)", key, owner))
		}
	}
	sort.Strings(problems)
	return problems
}

// SpecCitationsResolve: a spec item that a diagnostic or a comment
// cites exists, so a spec rewrite that drops a cited item, and a new
// citation of no item, are red.
func SpecCitationsResolve(t TB) {
	repo := specRoot(t)
	cites, specs := map[string][][]string{}, map[string]string{}
	for _, f := range gitFiles(t, repo) {
		isSpec := strings.HasPrefix(f, "docs/spec/") && strings.HasSuffix(f, ".md") && !strings.Contains(f[len("docs/spec/"):], "/")
		isSource := (strings.HasSuffix(f, ".go") || strings.HasSuffix(f, ".ergo")) && !docExempt(f)
		if !isSpec && !isSource {
			continue
		}
		if !isSpec {
			if c := memoFile("cites", f, func() [][]string {
				data, err := readFile(filepath.Join(repo, f))
				if err != nil || !strings.Contains(string(data), ".md, ") {
					return nil
				}
				// A citation lies inside one line (the pattern takes no
				// newline), so only the lines that hold ".md, " are matched.
				var out [][]string
				for line := range strings.SplitSeq(string(data), "\n") {
					if strings.Contains(line, ".md, ") {
						out = append(out, specCitation.FindAllStringSubmatch(line, -1)...)
					}
				}
				return out
			}); len(c) > 0 {
				cites[f] = c
			}
			continue
		}
		data, err := readFile(filepath.Join(repo, f))
		if err != nil {
			t.Fatal(err)
		}
		specs[strings.TrimSuffix(f[len("docs/spec/"):], ".md")] = string(data)
	}
	allow := map[string]string{}
	data, err := readFile("testdata/spec-citations-allow.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || strings.TrimSpace(f[2]) == "" {
			t.Errorf("spec-citations-allow.txt:%d: want `file<TAB>citation<TAB>owner`, got %q", i+1, line)
			continue
		}
		allow[citationKey(f[0], f[1])] = f[2]
	}
	for _, p := range citationProblems(danglingCites(cites, specs), allow) {
		t.Error(p)
	}
}
