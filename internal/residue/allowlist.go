package residue

import (
	"bufio"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// residue is one residue check: a pattern over every tracked text file
// but the skipped prefixes, and an allowlist that names each match outside
// history. Go's regexp reads each line, the same on every host (196n
// round 4: a host's grep read a pattern differently); a line that holds
// none of the literals is not read by the pattern.
type residue struct {
	allowlist string                             // the allowlist file, relative to this package
	literals  []string                           // a line the pattern can match holds one of them
	word      *regexp.Regexp                     // the matches within a line
	fix       string                             // what an uncovered match should become
	skip      func(text string, span []int) bool // a match that is no residue; nil skips none
}

// residueLine is a line of a file with the spans the pattern matches in
// it, the skipped ones left out.
type residueLine struct {
	Num   int
	Text  string
	Spans [][]int
}

// lines is every line of src the pattern matches in; a file with a line
// that holds a literal and no match has one empty line (Num 0), which only
// a `*` row reads.
func (r residue) lines(src []byte) []residueLine {
	if bytes.IndexByte(src[:min(len(src), 8000)], 0) >= 0 {
		return nil // binary: a NUL in its first 8000 bytes
	}
	var out []residueLine
	candidate := false
	for i, line := range strings.Split(string(src), "\n") {
		hit := false
		for _, l := range r.literals {
			hit = hit || strings.Contains(line, l)
		}
		if !hit {
			continue
		}
		candidate = true
		var spans [][]int
		for _, span := range r.word.FindAllStringIndex(line, -1) {
			if r.skip == nil || !r.skip(line, span) {
				spans = append(spans, span)
			}
		}
		if len(spans) > 0 {
			out = append(out, residueLine{Num: i + 1, Text: line, Spans: spans})
		}
	}
	if candidate && len(out) == 0 {
		out = append(out, residueLine{}) // a line holds a literal: a `*` row covers the file
	}
	return out
}

// run reads the tracked files and checks every match against the
// allowlist. A match no row covers fails; a row that covers no match is
// dropped from the list (fixing), or fails.
func (r residue) run(t TB) {
	t.Helper()
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	allow, order, skipped := r.read(t)
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	self := Dir + "/" + r.allowlist
	used := map[string]bool{}
	for _, path := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if path == "" || path == self || residueSkipped(path, skipped) {
			continue
		}
		lines := memoFile("residue\x00"+r.allowlist, path, func() []residueLine {
			if info, err := os.Lstat(filepath.Join(repo, path)); err == nil && info.Mode()&os.ModeSymlink != 0 {
				return nil // git holds a link as its target's name, no text of its own
			}
			src, err := readFile(filepath.Join(repo, path))
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				t.Fatal(err)
			}
			return r.lines(src)
		})
		if len(lines) > 0 && allow[path]["*"] {
			used[path+"\t*"] = true
			continue
		}
		for _, l := range lines {
			for _, span := range l.Spans {
				covered := false
				for excerpt := range allow[path] {
					if residueCovers(l.Text, excerpt, span) {
						used[path+"\t"+excerpt] = true
						covered = true
					}
				}
				if !covered {
					t.Errorf("%s:%d: %q is not covered by a row of %s; %s", path, l.Num, l.Text[span[0]:span[1]], r.allowlist, r.fix)
				}
			}
		}
	}
	var stale []string
	for _, row := range order {
		if !used[row] {
			stale = append(stale, row)
		}
	}
	dropRows(t, r.allowlist, stale, func(row string) string {
		return "the row " + strconv.Quote(row) + " covers no match; remove it"
	})
}

func residueSkipped(path string, skipped []string) bool {
	for _, h := range skipped {
		if strings.HasPrefix(path, h) {
			return true
		}
	}
	return false
}

// residueCovers reports whether an occurrence of excerpt in text contains
// the span.
func residueCovers(text, excerpt string, span []int) bool {
	for from := 0; from <= len(text); {
		i := strings.Index(text[from:], excerpt)
		if i < 0 {
			return false
		}
		at := from + i
		if at <= span[0] && span[1] <= at+len(excerpt) {
			return true
		}
		from = at + 1
	}
	return false
}

// read reads the rows (`path<TAB>excerpt` or `path<TAB>*`) in file order and
// the skipped prefixes (`!prefix`).
func (r residue) read(t TB) (map[string]map[string]bool, []string, []string) {
	t.Helper()
	f, err := openFile(r.allowlist)
	if err != nil {
		t.Fatal(err)
	}
	allow := map[string]map[string]bool{}
	var order, skipped []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if prefix, ok := strings.CutPrefix(line, "!"); ok {
			if prefix == "" || strings.ContainsAny(prefix, "\t ") {
				t.Fatalf("%s:%d: want !prefix: %q", r.allowlist, n, line)
			}
			skipped = append(skipped, prefix)
			continue
		}
		path, excerpt, ok := strings.Cut(line, "\t")
		if !ok || excerpt == "" || (excerpt != "*" && !r.word.MatchString(excerpt)) {
			t.Fatalf("%s:%d: want path<TAB>excerpt with a match, or path<TAB>*: %q", r.allowlist, n, line)
		}
		if allow[path] == nil {
			allow[path] = map[string]bool{}
		}
		if allow[path][excerpt] {
			t.Fatalf("%s:%d: duplicate row %q", r.allowlist, n, line)
		}
		allow[path][excerpt] = true
		order = append(order, path+"\t"+excerpt)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(skipped) == 0 {
		t.Fatalf("%s: no !prefix line; the history list is missing", r.allowlist)
	}
	return allow, order, skipped
}
