package residue

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// statusLedger is docs/spec/status.json: the one source of the status of
// each part of the specification. A rule's status is never written by
// hand: SpecStatusIsGenerated writes it from here, and checks every
// construct's status against the tests that witness it.
type statusLedger struct {
	// Paragraphs are the Status paragraphs of the spec files, each keyed
	// by its file and the heading it stands under.
	Paragraphs []statusParagraph `json:"paragraphs"`
	// Constructs are the parts whose status this page states, each with
	// the tests that witness it. They are not rendered: the spec writes
	// its status per construct here, and the tables that restated them
	// are gone.
	Constructs []statusConstruct `json:"constructs"`
}

type statusParagraph struct {
	File      string   `json:"file"`
	Heading   string   `json:"heading"`
	Status    string   `json:"status"`
	Text      string   `json:"text"`
	Witnesses []string `json:"witnesses"`
}

type statusConstruct struct {
	Construct string   `json:"construct"`
	Status    string   `json:"status"`
	Cell      string   `json:"cell"`
	Section   string   `json:"section"`
	Witnesses []string `json:"witnesses"`
}

// statusWords are the statuses a ledger entry may have.
var statusWords = map[string]bool{"implemented": true, "partly implemented": true, "designed": true}

// render is the Status paragraph a ledger entry writes.
func (p statusParagraph) render() string {
	return "Status: **" + p.Status + "**" + p.Text
}

// witnessProblems checks an entry's status against its witnesses: a
// designed part names no witness test (one that exists says it is
// built), and any other part names at least one test that exists.
func witnessProblems(where, status string, witnesses []string, exists func(dir, name string) bool) []string {
	var out []string
	if !statusWords[status] {
		out = append(out, fmt.Sprintf("%s: status %q is none of implemented, partly implemented, designed", where, status))
	}
	if status == "designed" && len(witnesses) > 0 {
		out = append(out, fmt.Sprintf("%s: designed, yet it names the witness %v: say what is built", where, witnesses))
	}
	if status != "designed" && len(witnesses) == 0 {
		out = append(out, fmt.Sprintf("%s: %s, yet it names no witness test", where, status))
	}
	for _, w := range witnesses {
		dir, name, ok := strings.Cut(w, ":")
		if !ok || !exists(dir, name) {
			out = append(out, fmt.Sprintf("%s: witness %q is no test (want dir:TestName)", where, w))
		}
	}
	return out
}

// generateStatus writes a spec file's Status paragraphs from the ledger.
// A paragraph is generated when its file is not on the allowlist, or when
// it stands before the file's first section. It returns the generated text
// and the problems found.
func generateStatus(name, text string, ledger statusLedger, handWritten bool) (string, []string) {
	var problems []string
	byHeading := map[string]statusParagraph{}
	for _, p := range ledger.Paragraphs {
		if p.File == name {
			byHeading[p.Heading] = p
		}
	}
	used := map[string]bool{}
	lines := strings.Split(text, "\n")
	var out []string
	heading, section, fence := "", false, false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(line, "#") {
			heading = strings.TrimSpace(strings.TrimLeft(line, "#"))
			section = section || strings.HasPrefix(line, "## ")
		}
		if fence || !strings.HasPrefix(line, "Status") || (handWritten && section) {
			out = append(out, line)
			continue
		}
		end := i
		for end+1 < len(lines) && strings.TrimSpace(lines[end+1]) != "" {
			end++
		}
		p, ok := byHeading[heading]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("docs/spec/%s:%d: a Status paragraph under %q written by hand: give it an entry in status.json", name, i+1, heading))
			out = append(out, lines[i:end+1]...)
		case used[heading]:
			problems = append(problems, fmt.Sprintf("docs/spec/%s:%d: a second Status paragraph under %q", name, i+1, heading))
			out = append(out, lines[i:end+1]...)
		default:
			used[heading] = true
			out = append(out, p.render())
		}
		i = end
	}
	for h := range byHeading {
		if !used[h] {
			problems = append(problems, fmt.Sprintf("status.json: no Status paragraph in docs/spec/%s under %q", name, h))
		}
	}
	got := strings.Join(out, "\n")
	return got, problems
}

// testExists reports whether dir (from the root) declares the test name.
func testExists(repo string) func(dir, name string) bool {
	cache := map[string]map[string]bool{}
	return func(dir, name string) bool {
		funcs, ok := cache[dir]
		if !ok {
			funcs = map[string]bool{}
			paths, _ := filepath.Glob(filepath.Join(repo, filepath.FromSlash(dir), "*_test.go"))
			for _, p := range paths {
				if data, err := readFile(p); err == nil {
					for _, f := range lineFuncs(data) {
						funcs[f] = true
					}
				}
			}
			cache[dir] = funcs
		}
		return funcs[name]
	}
}

// statusProblems checks the ledger and every spec file's generated text.
func statusProblems(ledger statusLedger, files map[string]string, allow map[string]string, exists func(dir, name string) bool) (map[string]string, []string) {
	var problems []string
	for _, p := range ledger.Paragraphs {
		problems = append(problems, witnessProblems(fmt.Sprintf("status.json %s %q", p.File, p.Heading), p.Status, p.Witnesses, exists)...)
		if _, ok := files[p.File]; !ok {
			problems = append(problems, fmt.Sprintf("status.json: %s is not a spec file", p.File))
		}
	}
	for _, c := range ledger.Constructs {
		where := fmt.Sprintf("status.json construct %q", c.Construct)
		problems = append(problems, witnessProblems(where, c.Status, c.Witnesses, exists)...)
		if designed := strings.HasPrefix(c.Cell, "Designed"); designed != (c.Status == "designed") {
			problems = append(problems, fmt.Sprintf("%s: status %s, cell %q", where, c.Status, c.Cell))
		}
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	want := map[string]string{}
	for _, name := range names {
		_, listed := allow[name]
		got, ps := generateStatus(name, files[name], ledger, listed)
		problems = append(problems, ps...)
		if got != files[name] {
			want[name] = got
		}
		if listed {
			if _, all := generateStatus(name, files[name], ledger, false); len(all) == 0 {
				problems = append(problems, fmt.Sprintf("docs/spec/%s: every Status paragraph is generated: delete its row from the status allowlist", name))
			}
		}
	}
	return want, problems
}

// SpecStatusIsGenerated: the Status paragraphs of docs/spec and the
// README's status table are written from docs/spec/status.json, and each
// status agrees with its witness tests. A file on the allowlist keeps its
// sections' paragraphs by hand until its unit converts it; its opening
// Status paragraph is generated already.
func SpecStatusIsGenerated(t TB) {
	repo := specRoot(t)
	data, err := readFile(filepath.Join(repo, "docs/spec/status.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ledger statusLedger
	if err := json.Unmarshal(data, &ledger); err != nil {
		t.Fatalf("docs/spec/status.json: %v", err)
	}
	files := specFiles(t, repo)
	allow := readSpecAllow(t, "testdata/spec-status-allow.txt")
	want, problems := statusProblems(ledger, files, allow, testExists(repo))
	for _, p := range problems {
		t.Error(p)
	}
	for name, text := range want {
		if fixing {
			if err := writeChanged(filepath.Join(repo, "docs/spec", name), text); err != nil {
				t.Fatal(err)
			}
			continue
		}
		t.Errorf("docs/spec/%s differs from status.json at line %d: run go run ./scripts/residue -fix", name, firstDiff(files[name], text))
	}
}

func firstDiff(a, b string) int {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(al), len(bl)) {
		if al[i] != bl[i] {
			return i + 1
		}
	}
	return min(len(al), len(bl)) + 1
}
