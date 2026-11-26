package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"ergo.local/prototype/scripts/mutants/anchor"
	"ergo.local/prototype/scripts/mutants/rebase"
)

// selectedLedgers resolves args into ledger paths, or walks every
// testdata/mutants.json below root when args is empty.
func selectedLedgers(root string, args []string) ([]string, error) {
	if len(args) > 0 {
		out := make([]string, 0, len(args))
		for _, arg := range args {
			out = append(out, ledgerPath(root, arg))
		}
		return out, nil
	}
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "tmp") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "mutants.json" && filepath.Base(filepath.Dir(p)) == "testdata" {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

// reanchorDepth is how many commits of a row's file -reanchor looks back
// for the text the row last applied to.
const reanchorDepth = 400

type fileCommit struct {
	commit string
	path   string
}

type reanchorCache struct {
	root string
	logs map[string][]fileCommit
	blob map[fileCommit][]byte
	cur  map[string][]byte
}

func newReanchorCache(root string) *reanchorCache {
	return &reanchorCache{
		root: root,
		logs: map[string][]fileCommit{},
		blob: map[fileCommit][]byte{},
		cur:  map[string][]byte{},
	}
}

func (c *reanchorCache) current(file string) ([]byte, error) {
	if b, ok := c.cur[file]; ok {
		return b, nil
	}
	b, err := os.ReadFile(filepath.Join(c.root, filepath.FromSlash(file)))
	if err != nil {
		return nil, err
	}
	c.cur[file] = b
	return b, nil
}

func (c *reanchorCache) history(file string) ([]fileCommit, error) {
	if commits, ok := c.logs[file]; ok {
		return commits, nil
	}
	out, err := exec.Command("git", "--no-optional-locks", "-C", c.root, "log", "--follow", "--name-only", "--format=commit:%H", "-n", fmt.Sprint(reanchorDepth), "--", file).Output()
	if err != nil {
		return nil, err
	}
	var commits []fileCommit
	curCommit := ""
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if hash, ok := strings.CutPrefix(line, "commit:"); ok {
			curCommit = hash
			continue
		}
		if curCommit != "" {
			commits = append(commits, fileCommit{commit: curCommit, path: line})
			curCommit = ""
		}
	}
	c.logs[file] = commits
	return commits, nil
}

func (c *reanchorCache) show(fc fileCommit) ([]byte, bool) {
	if b, ok := c.blob[fc]; ok {
		return b, b != nil
	}
	b, err := exec.Command("git", "--no-optional-locks", "-C", c.root, "show", fc.commit+":"+fc.path).Output()
	if err != nil {
		c.blob[fc] = nil
		return nil, false
	}
	c.blob[fc] = b
	return b, true
}

// reanchor is -reanchor (MAIN-REDS): each selected row whose edit does not
// apply is carried, by package rebase, from the newest committed text of
// its file that it applied to onto the file's text today, and its from is
// widened (to whole lines, then a line at a time) until it occurs once in
// its declaration, or in the file for a row with none. A row whose
// declaration no longer holds the edit takes the one that does. It prints
// each row it carries (old and new from and to) and each it cannot, with
// why; with write it rewrites the carried rows' from, to and decl in the
// ledgers, field by field. It exits 1 when a row cannot be carried.
func reanchor(root string, ledgers []string, sel func(string) bool, write bool, stdout, stderr io.Writer) int {
	carried, left := 0, 0
	cache := newReanchorCache(root)
	for _, path := range ledgers {
		l, err := readLedger(root, path, nil)
		if err != nil {
			fmt.Fprintf(stderr, "mutants: %v\n", err)
			return 2
		}
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "mutants: %v\n", err)
			return 2
		}
		text := string(data)
		rel, _ := filepath.Rel(root, path)
		changed := false
		for _, m := range l.Mutants {
			if !sel(m.Name) {
				continue
			}
			cur, err := cache.current(m.File)
			if err != nil {
				left++
				fmt.Fprintf(stdout, "left\t%s\t%s\t%v\n", rel, m.Name, err)
				continue
			}
			if _, err := anchor.Locate(m.File, cur, m.Decl, m.From); err == nil {
				continue
			}
			row, why := carryRow(cache, m, cur)
			if row == nil {
				left++
				fmt.Fprintf(stdout, "left\t%s\t%s\t%s\n", rel, m.Name, why)
				continue
			}
			carried++
			fmt.Fprintf(stdout, "carried\t%s\t%s\t%s\n\tdecl %q -> %q\n\tfrom %q -> %q\n\tto   %q -> %q\n", rel, m.Name, why, m.Decl, row.Decl, m.From, row.From, m.To, row.To)
			next, ok := rewriteRow(text, m, row)
			if ok {
				ok = rowReads(next, m.Name, row)
			}
			if !ok {
				left++
				carried--
				fmt.Fprintf(stdout, "left\t%s\t%s\tthe ledger's text of the row was not found\n", rel, m.Name)
				continue
			}
			text, changed = next, true
		}
		if write && changed {
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				fmt.Fprintf(stderr, "mutants: %v\n", err)
				return 2
			}
			if _, err := readLedger(root, path, nil); err != nil {
				fmt.Fprintf(stderr, "mutants: the rewritten ledger does not read back: %v\n", err)
				return 2
			}
		}
	}
	fmt.Fprintf(stdout, "reanchor: %d rows carried, %d left (write %v)\n", carried, left, write)
	if left > 0 {
		return 1
	}
	return 0
}

// carriedRow is a row's new edit.
type carriedRow struct{ Decl, From, To string }

// carryRow carries m onto cur, the file's text today: nil and why when it
// cannot; else the row and the commit whose text it applied to.
func carryRow(cache *reanchorCache, m *Mutant, cur []byte) (*carriedRow, string) {
	if m.Decl != "" {
		if at, err := anchor.Locate(m.File, cur, "", m.From); err == nil {
			if decl, ok := anchor.Enclosing(m.File, cur, at, len(m.From)); ok && decl != m.Decl {
				return &carriedRow{Decl: decl, From: m.From, To: m.To}, "relocated decl"
			}
		}
	}
	commits, err := cache.history(m.File)
	if err != nil {
		return nil, "git log: " + err.Error()
	}
	tryDecls := []string{m.Decl}
	if m.Decl != "" {
		tryDecls = append(tryDecls, "")
	}
	for _, wantDecl := range tryDecls {
		located := false
		for _, fc := range commits {
			old, ok := cache.show(fc)
			if !ok {
				continue
			}
			at, err := anchor.Locate(fc.path, old, wantDecl, m.From)
			if err != nil {
				continue
			}
			located = true
			e, err := rebase.Carry(string(old), string(cur), at, m.From, m.To)
			if err != nil {
				return nil, fmt.Sprintf("from %.10s: %v", fc.commit, err)
			}
			row, ok := widen(m.File, cur, m.Decl, e)
			if !ok {
				return nil, fmt.Sprintf("from %.10s: the carried from occurs more than once however far it is widened", fc.commit)
			}
			return row, "from " + fc.commit[:10]
		}
		if located {
			break
		}
	}
	return nil, fmt.Sprintf("it applies to none of the last %d commits of %s", reanchorDepth, m.File)
}

// widen grows e's from until it occurs once, at e.At: as carried, then as
// its whole lines, then a line more below and above in turn. The row keeps
// its declaration when that holds the from; else it takes the one that
// does, or none.
func widen(file string, cur []byte, decl string, e rebase.Edit) (*carriedRow, bool) {
	src := string(cur)
	lineStart := func(i int) int { return strings.LastIndexByte(src[:i], '\n') + 1 }
	lineEnd := func(i int) int {
		if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
			return i + j
		}
		return len(src)
	}
	try := func(s, e2 int) (*carriedRow, bool) {
		if s > e.At || e2 < e.At+len(e.From) || s == e2 {
			return nil, false
		}
		from := src[s:e2]
		to := src[s:e.At] + e.To + src[e.At+len(e.From):e2]
		for _, d := range declsFor(file, cur, decl, s, e2-s) {
			if at, err := anchor.Locate(file, cur, d, from); err == nil && at == s {
				return &carriedRow{Decl: d, From: from, To: to}, true
			}
		}
		return nil, false
	}
	if r, ok := try(e.At, e.At+len(e.From)); ok {
		return r, true
	}
	s, t := lineStart(e.At), lineEnd(e.At+len(e.From))
	for i := 0; i < 40; i++ {
		if r, ok := try(s, t); ok {
			return r, true
		}
		if i%2 == 0 && t < len(src) {
			t = lineEnd(t + 1)
		} else if s > 0 {
			s = lineStart(s - 1)
		} else if t < len(src) {
			t = lineEnd(t + 1)
		} else {
			break
		}
	}
	return nil, false
}

// declsFor is the declarations a row may keep: its own, then the one that
// holds [at, at+n) today, then none.
func declsFor(file string, cur []byte, decl string, at, n int) []string {
	var out []string
	if decl != "" {
		out = append(out, decl)
		if name, ok := anchor.Enclosing(file, cur, at, n); ok && name != decl {
			out = append(out, name)
		}
	}
	return append(out, "")
}

// rewriteRow replaces the row's from and to (and its decl) in the
// ledger's text, keeping every other byte.
func rewriteRow(text string, m *Mutant, row *carriedRow) (string, bool) {
	loc := regexp.MustCompile(`"name":\s*` + regexp.QuoteMeta(quote(m.Name))).FindStringIndex(text)
	if loc == nil {
		return text, false
	}
	start := loc[1]
	end := len(text)
	if next := regexp.MustCompile(`"name":`).FindStringIndex(text[start:]); next != nil {
		end = start + next[0]
	}
	obj := text[start:end]
	var ok bool
	if obj, ok = setString(obj, "from", row.From); !ok {
		return text, false
	}
	if obj, ok = setString(obj, "to", row.To); !ok {
		return text, false
	}
	switch {
	case row.Decl == m.Decl:
	case m.Decl == "":
		fileLoc := regexp.MustCompile(`"file":\s*"(?:[^"\\]|\\.)*"`).FindStringIndex(obj)
		if fileLoc == nil {
			return text, false
		}
		obj = obj[:fileLoc[1]] + `, "decl": ` + quote(row.Decl) + obj[fileLoc[1]:]
	case row.Decl == "":
		declLoc := regexp.MustCompile(`,\s*"decl":\s*"(?:[^"\\]|\\.)*"`).FindStringIndex(obj)
		if declLoc == nil {
			return text, false
		}
		obj = obj[:declLoc[0]] + obj[declLoc[1]:]
	default:
		if obj, ok = setString(obj, "decl", row.Decl); !ok {
			return text, false
		}
	}
	return text[:start] + obj + text[end:], true
}

// rowReads is whether the ledger text reads back with the row named name
// holding row's edit.
func rowReads(text, name string, row *carriedRow) bool {
	var l Ledger
	if err := json.Unmarshal([]byte(text), &l); err != nil {
		return false
	}
	for _, m := range l.Mutants {
		if m.Name == name {
			return m.From == row.From && m.To == row.To && m.Decl == row.Decl
		}
	}
	return false
}

// setString replaces the JSON string value of key in a row's text.
func setString(obj, key, value string) (string, bool) {
	loc := regexp.MustCompile(`"` + key + `":\s*`).FindStringIndex(obj)
	if loc == nil {
		return obj, false
	}
	dec := json.NewDecoder(strings.NewReader(obj[loc[1]:]))
	var old string
	if err := dec.Decode(&old); err != nil {
		return obj, false
	}
	return obj[:loc[1]] + quote(value) + obj[loc[1]+int(dec.InputOffset()):], true
}

func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}
