package residue

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// The repository's GitHub issues are not a home for anything the
// repository needs: a rule, an owner or a stage is named in words. Two
// shrinking allow lists hold the files that still carry a reference until
// the unit named in each row deletes or rewrites them.
const (
	issueLinksAllow = "testdata/issue-links-allow.txt"
	issueTagsAllow  = "testdata/issue-tags-allow.txt"
)

// issueLink matches a link to an issue of this repository, in URL or
// owner/repo#N form.
var issueLink = regexp.MustCompile(`github\.com/cevr/ergo/issues|\bcevr/ergo#[0-9]`)

// countTags is the number of item tags in text.
func countTags(text string) int {
	n := 0
	for i := 0; ; i++ {
		j := strings.Index(text[i:], "196")
		if j < 0 {
			return n
		}
		if i += j; tagAt(text, i) {
			n++
		}
	}
}

// codeTag reports whether a line of non-test Go names an item tag outside
// its comment: a message a user reads, which must say the rule in words.
func codeTag(line string) bool {
	code := line
	if i := strings.Index(line, "//"); i >= 0 {
		code = line[:i]
	}
	for i := 0; ; i++ {
		j := strings.Index(code[i:], "196")
		if j < 0 {
			return false
		}
		if i += j; tagAt(code, i) {
			return true
		}
	}
}

// tagAt reports whether the "196" at i of text is an item tag of the v1
// goal's issue: its number and one letter, as a rule's label once was. A
// word character, `;`, `#` or `[` before it is another token (an ANSI
// colour 38;5;196m, a hash), and so is a word character after the letter. It reads only the bytes
// around i, so a text is scanned for the literal, not by the pattern.
func tagAt(text string, i int) bool {
	if i > 0 {
		if c := text[i-1]; wordByte(c) || c == ';' || c == '#' || c == '[' {
			return false
		}
	}
	if i+3 >= len(text) || text[i+3] < 'a' || text[i+3] > 'z' {
		return false
	}
	return i+4 == len(text) || !wordByte(text[i+4])
}

func wordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

// linkRow is the allow row of a path: an exact file, or a directory when
// the row ends in "/".
func linkRow(allow map[string]string, name string) (string, bool) {
	if _, ok := allow[name]; ok {
		return name, true
	}
	for row := range allow {
		if strings.HasSuffix(row, "/") && strings.HasPrefix(name, row) {
			return row, true
		}
	}
	return "", false
}

// mirroredMessages starts the unit column of a tag row whose messages are
// copied into the generated std/gostd bindings: the message and the
// bindings change together when the std is regenerated, so until then its
// message tags are admitted, counted like comments.
const mirroredMessages = "STD-REGEN"

// issueFacts is what the rule reads of one file: the lines that link an
// issue, the lines of non-test Go whose code names an item tag, and the
// number of item tags; Skip marks a file it does not read (binary, gone).
type issueFacts struct {
	Skip  bool
	Links []string
	Code  []string
	Tags  int
}

// issueFactsOf reads one file's text.
func issueFactsOf(name, text string) issueFacts {
	var f issueFacts
	if strings.Contains(text, "cevr/ergo") && issueLink.MatchString(text) {
		for i, line := range strings.Split(text, "\n") {
			if issueLink.MatchString(line) {
				f.Links = append(f.Links, fmt.Sprintf("%s:%d links an issue; name what it stood for in words: %s", name, i+1, strings.TrimSpace(line)))
			}
		}
	}
	if strings.Contains("/"+name, "/testdata/") {
		return f
	}
	if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && strings.Contains(text, "196") {
		for i, line := range strings.Split(text, "\n") {
			if codeTag(line) {
				f.Code = append(f.Code, fmt.Sprintf("%s:%d: a message names an item tag of the v1 goal; say the rule in words: %s", name, i+1, strings.TrimSpace(line)))
			}
		}
	}
	f.Tags = countTags(text)
	return f
}

// judgeIssueRefs holds files (tracked path -> text) to the two allow
// lists: links admits paths, tags maps a path to its exact tag count, and
// mirrored names the tag rows whose messages may still carry a tag.
func judgeIssueRefs(files map[string]string, links map[string]string, tags map[string]int, mirrored map[string]bool) []string {
	facts := map[string]issueFacts{}
	for name, text := range files {
		facts[name] = issueFactsOf(name, text)
	}
	return judgeIssueFacts(facts, links, tags, mirrored)
}

// judgeIssueFacts is judgeIssueRefs on what the rule read of each file.
func judgeIssueFacts(files map[string]issueFacts, links map[string]string, tags map[string]int, mirrored map[string]bool) []string {
	var problems []string
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	usedLinks := map[string]bool{}
	seenTags := map[string]bool{}
	for _, name := range names {
		f := files[name]
		if len(f.Links) > 0 {
			if row, ok := linkRow(links, name); ok {
				usedLinks[row] = true
			} else {
				problems = append(problems, f.Links...)
			}
		}
		if strings.Contains("/"+name, "/testdata/") {
			continue
		}
		if !mirrored[name] {
			problems = append(problems, f.Code...)
		}
		n := f.Tags
		want, listed := tags[name]
		switch {
		case listed:
			seenTags[name] = true
			if n != want {
				problems = append(problems, fmt.Sprintf("%s: %s has %d item tags, its row says %d; set the row to %d (0: remove it)", issueTagsAllow, name, n, want, n))
			}
		case n > 0:
			problems = append(problems, fmt.Sprintf("%s has %d item tags of the v1 goal (its number and a letter); name the rule in words", name, n))
		}
	}
	for row := range links {
		if !usedLinks[row] {
			problems = append(problems, fmt.Sprintf("%s: row %s admits no issue link; remove it", issueLinksAllow, row))
		}
	}
	for row := range tags {
		if !seenTags[row] {
			problems = append(problems, fmt.Sprintf("%s: row %s names no tracked file; remove it", issueTagsAllow, row))
		}
	}
	sort.Strings(problems)
	return problems
}

// fixture spells the cases' references, so this file names none itself:
// @L is an issue URL's prefix, @R the owner/repo# form, @T the v1 goal's
// number before an item letter.
var fixture = strings.NewReplacer("@L", "https://github.com/cevr/"+"ergo/issues/", "@R", "cevr/"+"ergo#", "@T", "19"+"6")

// NoIssueRefs reads every tracked text file outside the vendored
// corpora: no file links an issue of this repository, no message of
// non-test Go names an item tag of the v1 goal, and the files that still
// carry a reference are exactly the allow lists' rows, each with the unit
// that removes it.
func NoIssueRefs(t TB) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	files := map[string]issueFacts{}
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if name == "" || strings.HasPrefix(name, "conformance/upstream/") {
			continue
		}
		facts := memoFile("issue-refs", name, func() issueFacts {
			data, err := readFile(filepath.Join(repo, name))
			if os.IsNotExist(err) {
				return issueFacts{Skip: true}
			}
			if err != nil {
				t.Fatal(err)
			}
			if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
				return issueFacts{Skip: true}
			}
			return issueFactsOf(name, string(data))
		})
		if !facts.Skip {
			files[name] = facts
		}
	}
	if len(files) < 1000 {
		t.Fatalf("read %d tracked files; the listing is broken", len(files))
	}
	links := readIssueAllow(t, issueLinksAllow, 2)
	if fixing {
		lowerIssueTags(t, files)
	}
	tagRows := readIssueAllow(t, issueTagsAllow, 3)
	tags := map[string]int{}
	mirrored := map[string]bool{}
	for name, rest := range tagRows {
		cols := strings.SplitN(rest, "\t", 2)
		n, err := strconv.Atoi(cols[0])
		if err != nil || n <= 0 {
			t.Errorf("%s: row %s: the count %q is not a positive number", issueTagsAllow, name, rest)
		}
		tags[name] = n
		mirrored[name] = len(cols) == 2 && strings.HasPrefix(cols[1], mirroredMessages)
	}
	for _, p := range judgeIssueFacts(files, links, tags, mirrored) {
		t.Error(p)
	}
}

// lowerIssueTags rewrites the tag allow list as the tags go: a row whose
// file has fewer tags than it says is set to the count, and one whose
// file has none or is gone is removed. A row never rises: a new tag is a
// person's to word away.
func lowerIssueTags(t TB, files map[string]issueFacts) {
	data, err := readFile(issueTagsAllow)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		cols := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(cols) == 3 && !strings.HasPrefix(line, "#") {
			if want, err := strconv.Atoi(cols[1]); err == nil {
				switch n := files[cols[0]].Tags; {
				case n == 0:
					continue
				case n < want:
					cols[1] = strconv.Itoa(n)
					line = strings.Join(cols, "\t") + "\n"
				}
			}
		}
		out = append(out, line)
	}
	if err := writeChanged(issueTagsAllow, strings.Join(out, "")); err != nil {
		t.Fatal(err)
	}
}

// readIssueAllow reads a tab-separated allow list of fields columns: the first
// column to the rest of the row.
func readIssueAllow(t TB, path string, fields int) map[string]string {
	t.Helper()
	data, err := readFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for i, text := range strings.Split(string(data), "\n") {
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		cols := strings.Split(text, "\t")
		if len(cols) != fields || cols[0] == "" || strings.TrimSpace(cols[fields-1]) == "" {
			t.Errorf("%s:%d: want %d tab-separated columns, got %q", path, i+1, fields, text)
			continue
		}
		if _, dup := rows[cols[0]]; dup {
			t.Errorf("%s:%d: a second row for %s", path, i+1, cols[0])
		}
		rows[cols[0]] = strings.Join(cols[1:], "\t")
	}
	return rows
}
