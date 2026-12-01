// Command reorg moves the repository's layout by one table: it moves the
// table's folders with git mv, rewrites every file that names an old path
// or the old module path (Go by its syntax tree, the rest as anchored
// text), runs the table's regeneration commands, writes the list of
// retired paths the residue holds, and commits the result. A second run
// with the same table changes nothing.
//
//	go run ./scripts/reorg -table scripts/reorg/layout.table [-root DIR] [-no-commit] [-no-regen]
//
// It refuses a tree with uncommitted changes, a target folder that
// exists, and a quoted suffix match ("/old/...) in a file the table does
// not accept, whose new text could name folders the old did not.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// counts tallies changes by kind.
type counts map[string]int

func (c counts) add(kind string, n int) {
	if n > 0 {
		c[kind] += n
	}
}

func main() {
	tablePath := flag.String("table", "scripts/reorg/layout.table", "the table file")
	root := flag.String("root", ".", "the repository to move")
	noCommit := flag.Bool("no-commit", false, "leave the result uncommitted")
	noRegen := flag.Bool("no-regen", false, "skip the regeneration commands")
	message := flag.String("m", "refactor!: move the repository layout (scripts/reorg)", "the commit message")
	flag.Parse()
	start := time.Now()
	n, err := run(*root, *tablePath, !*noRegen, !*noCommit, *message, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "reorg:", err)
		os.Exit(1)
	}
	fmt.Printf("changes: %d (%s)\n", n, time.Since(start).Round(time.Millisecond))
}

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", root}, args...)...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}

// run moves root by the table and says how many changes it made.
func run(root, tablePath string, regenerate, commit bool, message string, out io.Writer) (int, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return 0, err
	}
	tableAbs, err := filepath.Abs(tablePath)
	if err != nil {
		return 0, err
	}
	data, err := os.ReadFile(tableAbs)
	if err != nil {
		return 0, err
	}
	t, err := parseTable(string(data))
	if err != nil {
		return 0, err
	}
	t.root = root
	if dirty, err := git(root, "status", "--porcelain", "--untracked-files=no"); err != nil {
		return 0, err
	} else if dirty != "" {
		return 0, errors.New("the tree has uncommitted changes; commit or drop them first")
	}
	listed, err := git(root, "ls-files", "-z")
	if err != nil {
		return 0, err
	}
	files := strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00")
	if len(files) == 1 && files[0] == "" {
		files = nil
	}
	tracked := map[string]bool{}
	for _, f := range files {
		if b := path.Base(f); b == "ergo.mod" || b == "go.mod" {
			t.modules = append(t.modules, path.Dir(f))
		}
		tracked[f] = true
		for d := path.Dir(f); d != "."; d = path.Dir(d) {
			tracked[d] = true
		}
	}
	exists := func(p string) bool { return p == "." || tracked[p] }
	tableRel := ""
	if rel, err := filepath.Rel(root, tableAbs); err == nil && !strings.HasPrefix(rel, "..") {
		tableRel = filepath.ToSlash(rel)
	}

	c := counts{}
	var moves []rename
	for _, r := range t.paths {
		if !tracked[r.old] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, r.new)); err == nil {
			return 0, fmt.Errorf("%s exists: the move of %s would merge into it", r.new, r.old)
		}
		moves = append(moves, r)
	}
	for _, f := range files {
		if to := t.mapPath(f); to != t.mapDirs(f) && tracked[to] {
			return 0, fmt.Errorf("%s exists: the move of %s would replace it", to, f)
		}
	}

	// Every rewrite is made in memory, from the tree as it is, before
	// anything moves: a refusal leaves the tree untouched.
	tokens := t.oldPaths()
	for _, p := range t.gopkgs {
		tokens = append(tokens, "package "+p.old)
	}
	// A path spelled as a run of quoted segments names its last one quoted.
	for _, old := range t.oldPaths() {
		if i := strings.LastIndex(old, "/"); i >= 0 {
			last := old[i+1:]
			tokens = append(tokens, `"`+last+`"`, last+`\"`, "/"+last+`"`)
		}
	}
	for _, rows := range [][]pkgRename{t.gopkgs, t.ergopkg} {
		for _, p := range rows {
			tokens = append(tokens, p.old+".")
		}
	}
	written := map[string]string{}
	qualified := map[string][]sub{}
	ledgers := map[string]string{} // new path -> old path
	var hazards []string
	for _, f := range files {
		j := fileJob{old: f, new: t.mapPath(f)}
		j.climbs = j.new != j.old && strings.Count(path.Dir(j.old), "/") != strings.Count(path.Dir(j.new), "/")
		if f == tableRel || f == t.list || matchAny(t.keep, f) {
			continue
		}
		if strings.HasSuffix(f, "mutants.json") {
			ledgers[j.new] = f
		}
		info, err := os.Lstat(filepath.Join(root, f))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return 0, err
		}
		if bytes.IndexByte(raw[:min(len(raw), 8000)], 0) >= 0 {
			continue
		}
		src := string(raw)
		relevant := j.climbs || strings.HasSuffix(f, ".go") && strings.Contains(src, "\"..")
		for _, tok := range tokens {
			if !relevant && strings.Contains(src, tok) {
				relevant = true
			}
		}
		if !relevant {
			continue
		}
		var next string
		var hz []int
		switch {
		case strings.HasSuffix(f, ".go"):
			var q []sub
			next, hz, q, err = t.rewriteGo(j, src, exists, &c)
			if err != nil {
				return 0, err
			}
			if len(q) > 0 {
				qualified[j.new] = q
			}
		case path.Base(f) == "ergo.mod" || path.Base(f) == "ergo.work" || path.Base(f) == "go.mod":
			var n int
			next, n, hz = t.rewriteText(src)
			c.add(path.Base(f)+" line", n)
		default:
			var n, r, d int
			next, r = t.rewriteRuns(src)
			c.add(textKind(f)+" segment run", r)
			next, d = t.rewriteDotSlash(next)
			c.add(textKind(f)+" module-relative path", d)
			next, n, hz = t.rewriteText(next)
			c.add(textKind(f), n)
			if strings.HasSuffix(f, ".md") {
				var q int
				next, q = t.renameQualifiers(next)
				c.add(textKind(f)+" qualifier", q)
				n += q
			}
			n += r + d
			if strings.HasSuffix(f, "mutants.json") && n > 0 {
				var q int
				next, q = t.unambiguousKillers(next)
				c.add("mutant killer made unambiguous", q)
			}
			if strings.HasSuffix(f, ".ergo") {
				for _, p := range t.ergopkg {
					if strings.Contains(next, "import "+p.dir+"\n") {
						var q int
						next, q = rewriteQualifier(next, p.old, p.new)
						c.add("ergo qualifier", q)
					}
				}
			}
			if j.climbs && strings.HasSuffix(f, ".md") {
				next = t.climbLinks(j, next, exists, &c)
			}
		}
		if len(hz) > 0 && !matchAny(t.accept, f) {
			for _, h := range hz {
				hazards = append(hazards, fmt.Sprintf("%s:%d", f, 1+strings.Count(src[:h], "\n")))
			}
		}
		if next != src {
			written[j.new] = next
		}
	}
	// A ledger row anchored in a Go file whose qualifiers changed takes the
	// same change in its from and to, so it still applies once.
	for name, old := range ledgers {
		src, ok := written[name]
		if !ok {
			raw, err := os.ReadFile(filepath.Join(root, old))
			if err != nil {
				return 0, err
			}
			src = string(raw)
		}
		if next, n := requalifyLedger(src, qualified); n > 0 {
			written[name] = next
			c.add("mutant ledger qualifier", n)
		}
	}
	if len(hazards) > 0 {
		return 0, fmt.Errorf("a quoted path opened by a slash is a suffix match, which the new path can widen; root-anchor these first, or accept the file in the table:\n  %s", strings.Join(hazards, "\n  "))
	}

	// An outer folder moves before the folders inside it, which then move
	// from where it put them.
	slices.SortStableFunc(moves, func(a, b rename) int { return len(a.old) - len(b.old) })
	var done []rename
	for _, r := range moves {
		from := r.old
		for _, d := range done {
			if rest, ok := strings.CutPrefix(from, d.old+"/"); ok {
				from = d.new + "/" + rest
			}
		}
		if err := os.MkdirAll(filepath.Join(root, path.Dir(r.new)), 0o755); err != nil {
			return 0, err
		}
		if _, err := git(root, "mv", from, r.new); err != nil {
			return 0, err
		}
		done = append(done, r)
		n := 0
		for _, f := range files {
			if t.rowOf(f) == r.old {
				n++
			}
		}
		fmt.Fprintf(out, "moved %s -> %s (%d files)\n", r.old, r.new, n)
		c.add("moved file", n)
	}
	for _, f := range files {
		at, to := t.mapDirs(f), t.mapPath(f)
		if at == to {
			continue
		}
		if err := os.MkdirAll(filepath.Join(root, path.Dir(to)), 0o755); err != nil {
			return 0, err
		}
		if _, err := git(root, "mv", at, to); err != nil {
			return 0, err
		}
		for d := path.Dir(at); d != "."; d = path.Dir(d) {
			if os.Remove(filepath.Join(root, d)) != nil {
				break // not empty
			}
		}
		fmt.Fprintf(out, "moved %s -> %s\n", at, to)
		c.add("moved file", 1)
	}
	names := make([]string, 0, len(written))
	for name := range written {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(root, name), []byte(written[name]), 0o644); err != nil {
			return 0, err
		}
	}
	c.add("file rewritten", len(names))
	listChanged := false
	if t.list != "" {
		listChanged, err = writeList(filepath.Join(root, t.list), t)
		if err != nil {
			return 0, err
		}
		if listChanged {
			c.add("retired-path list", 1)
		}
	}
	changes := c["moved file"] + c["file rewritten"] + c["retired-path list"]
	if changes == 0 {
		printCounts(out, c)
		return 0, nil
	}
	if regenerate {
		for _, g := range t.regens {
			cmd := exec.Command(g.args[0], g.args[1:]...)
			cmd.Dir, cmd.Stdout, cmd.Stderr = root, os.Stderr, os.Stderr
			start := time.Now()
			err := cmd.Run()
			fmt.Fprintf(out, "regen %s: %v (%s)\n", strings.Join(g.args, " "), errText(err), time.Since(start).Round(time.Second))
			if err != nil && !g.tolerant {
				return 0, fmt.Errorf("regen %s: %v", strings.Join(g.args, " "), err)
			}
			c.add("regen command", 1)
		}
	}
	printCounts(out, c)
	if commit {
		if _, err := git(root, "add", "-A", "--", "."); err != nil {
			return 0, err
		}
		if _, err := git(root, "commit", "-q", "-m", message); err != nil {
			return 0, err
		}
	}
	return changes, nil
}

func errText(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func textKind(f string) string {
	switch {
	case strings.HasSuffix(f, "mutants.json"):
		return "mutant ledger"
	case strings.HasSuffix(f, ".ergo"):
		return "ergo source"
	case strings.HasSuffix(f, ".md"):
		return "markdown"
	case strings.Contains(f, "/testdata/"):
		return "testdata"
	case strings.HasSuffix(f, ".sh"):
		return "script"
	}
	return "other text"
}

// climbLinks recomputes the relative Markdown link targets of a file whose
// depth changes.
func (t table) climbLinks(j fileJob, s string, exists func(string) bool, c *counts) string {
	var b strings.Builder
	last := 0
	for from := 0; ; {
		i := strings.Index(s[from:], "](")
		if i < 0 {
			break
		}
		at := from + i + 2
		end := strings.IndexAny(s[at:], ")# \n")
		if end < 0 {
			break
		}
		from = at
		target := s[at : at+end]
		if out, ok := t.climb(j, target, exists); ok {
			b.WriteString(s[last:at])
			b.WriteString(out)
			last = at + end
			c.add("markdown climbing link", 1)
		}
	}
	b.WriteString(s[last:])
	return b.String()
}

func printCounts(out io.Writer, c counts) {
	kinds := make([]string, 0, len(c))
	for k := range c {
		kinds = append(kinds, k)
	}
	slices.Sort(kinds)
	for _, k := range kinds {
		fmt.Fprintf(out, "%8d %s\n", c[k], k)
	}
}

// writeList writes the retired paths, one per line, and says whether the
// file changed.
func writeList(name string, t table) (bool, error) {
	var b strings.Builder
	b.WriteString("# Paths and module paths the layout move retired (scripts/reorg writes this\n# file; internal/residue TestNoRetiredPathIsNamed holds it).\n")
	for _, p := range t.oldPaths() {
		b.WriteString(p + "\n")
	}
	old, err := os.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	merged := mergeList(string(old), b.String())
	if merged == string(old) {
		return false, nil
	}
	return true, os.WriteFile(name, []byte(merged), 0o644)
}

// mergeList keeps an earlier move's lines: the union, header first, the
// paths sorted.
func mergeList(old, fresh string) string {
	var header, lines []string
	seen := map[string]bool{}
	for _, text := range []string{fresh, old} {
		for _, l := range strings.Split(text, "\n") {
			switch {
			case l == "":
			case strings.HasPrefix(l, "#"):
				if !seen[l] {
					header = append(header, l)
				}
				seen[l] = true
			case !seen[l]:
				seen[l] = true
				lines = append(lines, l)
			}
		}
	}
	slices.Sort(lines)
	return strings.Join(append(header, lines...), "\n") + "\n"
}
