package main

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

// permalink ends a link pinned to one commit, whose path is right as it
// is: it names the tree of that commit.
var permalink = regexp.MustCompile(`/(blob|tree|raw)/[0-9a-f]{7,40}/$`)

func identByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// pathByte is a byte that continues a path element: a match must not be
// preceded or followed by one.
func pathByte(c byte) bool { return identByte(c) || c == '-' || c == '.' }

func quoteByte(c byte) bool { return c == '"' || c == '\'' || c == '`' }

// hit is one rewrite of a text: [at, at+len(old)) becomes new.
type hit struct {
	at       int
	old, new string
	hazard   bool
}

// textHits finds the module and path rows' occurrences in s, at path
// boundaries, longest old first, outside permalinks. A path that a quote
// and a slash open ("/internal/x/) is matched as a suffix of an absolute
// path: a hazard, because its new text can match folders the old did not.
func (t table) textHits(s string) []hit {
	rows := make([]rename, 0, len(t.paths)+1)
	if t.module.old != "" {
		rows = append(rows, t.module)
	}
	rows = append(rows, t.paths...)
	var hits []hit
	taken := func(at, end int) bool {
		for _, h := range hits {
			if at < h.at+len(h.old) && h.at < end {
				return true
			}
		}
		return false
	}
	for _, r := range rows {
		for from := 0; ; {
			i := strings.Index(s[from:], r.old)
			if i < 0 {
				break
			}
			at := from + i
			end := at + len(r.old)
			from = at + 1
			if at > 0 && pathByte(s[at-1]) && !escaped(s, at) || end < len(s) && (identByte(s[end]) || s[end] == '-') {
				continue
			}
			if permalink.MatchString(s[max(0, at-60):at]) || taken(at, end) {
				continue
			}
			hazard := r != t.module && at >= 2 && s[at-1] == '/' && quoteByte(s[at-2]) &&
				!strings.HasSuffix(strings.TrimRight(s[:at-2], " \t"), "+")
			hits = append(hits, hit{at: at, old: r.old, new: r.new, hazard: hazard})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int { return a.at - b.at })
	return hits
}

// applyHits writes s with every hit replaced.
func applyHits(s string, hits []hit) string {
	if len(hits) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, h := range hits {
		b.WriteString(s[last:h.at])
		b.WriteString(h.new)
		last = h.at + len(h.old)
	}
	b.WriteString(s[last:])
	return b.String()
}

// rewriteText is s with the module and path rows applied, how many it
// applied, and the offsets of hazards among them.
func (t table) rewriteText(s string) (string, int, []int) {
	hits := t.textHits(s)
	var hazards []int
	for _, h := range hits {
		if h.hazard {
			hazards = append(hazards, h.at)
		}
	}
	return applyHits(s, hits), len(hits), hazards
}

// unambiguousKillers writes a killer in a folder one segment long that a
// path row made ("std:Test", "std[tag]:Test") as "./std:Test": the ledger
// reads a bare segment as any folder ending in it.
func (t table) unambiguousKillers(s string) (string, int) {
	total := 0
	for _, r := range t.paths {
		if strings.Contains(r.new, "/") {
			continue
		}
		for _, sep := range []string{":", "["} {
			old := `"` + r.new + sep
			n := strings.Count(s, old)
			s = strings.ReplaceAll(s, old, `"./`+r.new+sep)
			total += n
		}
	}
	return s, total
}

// renameQualifiers renames each package row's qualifier (old. to new.) in
// prose: a Go comment or Markdown naming stage0front.ProofKey.
func (t table) renameQualifiers(s string) (string, int) {
	total := 0
	for _, rows := range [][]pkgRename{t.gopkgs, t.ergopkg} {
		for _, p := range rows {
			// Only an exported name: sketchfront.go is a file, not a qualifier.
			re := regexp.MustCompile(`(^|[^A-Za-z0-9_./-])` + regexp.QuoteMeta(p.old) + `\.([A-Z])`)
			s = re.ReplaceAllStringFunc(s, func(m string) string {
				total++
				return strings.Replace(m, p.old+".", p.new+".", 1)
			})
		}
	}
	return s, total
}

// moduleRelative rewrites "./REST", a path relative to the root of the
// module a command runs in (go build ./cmd/x in compiler/), when exactly
// one module folder M makes M/REST a moved path and its new place stays in
// M.
func (t table) moduleRelative(v string) (string, bool) {
	rest, ok := strings.CutPrefix(v, "./")
	if !ok || rest == "" {
		return "", false
	}
	var out string
	hits := 0
	for _, m := range t.modules {
		// The module folder may move too (std): REST is read against
		// its new place.
		newM, mapped := t.mapPath(m), t.mapPath(path.Join(m, rest))
		r := mapped
		if newM != "." {
			var ok bool
			if r, ok = strings.CutPrefix(mapped, newM+"/"); !ok {
				continue
			}
		}
		if r == rest {
			continue
		}
		hits++
		out = "./" + r
	}
	return out, hits == 1
}

var dotSlash = regexp.MustCompile(`"\./[A-Za-z0-9_./\-]+"`)

// rewriteDotSlash applies moduleRelative to every quoted "./REST" in text.
func (t table) rewriteDotSlash(s string) (string, int) {
	n := 0
	out := dotSlash.ReplaceAllStringFunc(s, func(q string) string {
		if next, ok := t.moduleRelative(q[1 : len(q)-1]); ok {
			n++
			return `"` + next + `"`
		}
		return q
	})
	return out, n
}

// segmentRun is a run of two or more quoted path segments separated by
// commas ("internal", "sketch", "std"), plain or JSON-escaped.
var segmentRun = regexp.MustCompile(`\\?"[A-Za-z0-9_.\-]+\\?"(?:\s*,\s*\\?"[A-Za-z0-9_.\-]+\\?")+`)

var segment = regexp.MustCompile(`[A-Za-z0-9_.\-]+`)

// rewriteRuns rewrites the path a run of quoted segments spells (an Ergo
// filepath.Join([]string{root, "internal", "sketch"}) or a list in any
// other text) as one path, and spells the new path back as segments in
// the run's own quoting.
func (t table) rewriteRuns(s string) (string, int) {
	total := 0
	out := segmentRun.ReplaceAllStringFunc(s, func(run string) string {
		q := `"`
		if strings.HasPrefix(run, `\`) {
			q = `\"`
		}
		var parts []string
		for _, quoted := range strings.Split(run, ",") {
			quoted = strings.TrimSpace(quoted)
			if !strings.HasPrefix(quoted, q) || !strings.HasSuffix(quoted, q) {
				return run // mixed quoting: not one list
			}
			parts = append(parts, segment.FindString(quoted))
		}
		joined := strings.Join(parts, "/")
		next, n, _ := t.rewriteText(joined)
		if n == 0 {
			return run
		}
		total += n
		var spelled []string
		for _, p := range strings.Split(next, "/") {
			spelled = append(spelled, q+p+q)
		}
		return strings.Join(spelled, ", ")
	})
	return out, total
}

var ledgerFile = regexp.MustCompile(`"file":\s*"([^"]+)"`)

// escaped says the byte before at ends a JSON or Go escape (\t, \n, \r):
// a ledger's "from" text that starts a line, at a path boundary.
func escaped(s string, at int) bool {
	return at >= 2 && s[at-2] == '\\' && strings.IndexByte("tnr", s[at-1]) >= 0
}

// sub is one change a Go file took that a mutant ledger row anchored in it
// takes too: word renames a qualifier (old. to new.), else old text
// becomes new exactly.
type sub struct {
	old, new string
	word     bool
}

// jsonText is s as it stands inside a JSON string.
func jsonText(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	out := strings.TrimSpace(b.String())
	return out[1 : len(out)-1]
}

// requalifyLedger applies each Go file's changes to the rows of a mutant
// ledger anchored in it: a row's lines from its "file" field on, until the
// next row's. Paths in s are already the new ones.
func requalifyLedger(s string, subs map[string][]sub) (string, int) {
	if len(subs) == 0 {
		return s, 0
	}
	lines := strings.SplitAfter(s, "\n")
	var current []sub
	total := 0
	for i, l := range lines {
		if m := ledgerFile.FindStringSubmatch(l); m != nil {
			current = subs[m[1]]
		}
		for _, p := range current {
			var n int
			if p.word {
				l, n = rewriteQualifier(l, p.old, p.new)
			} else if o := jsonText(p.old); strings.Contains(l, o) {
				n = strings.Count(l, o)
				l = strings.ReplaceAll(l, o, jsonText(p.new))
			}
			total += n
		}
		lines[i] = l
	}
	return strings.Join(lines, ""), total
}

// packageClauseIn renames "package old" (a whole word) in s.
func packageClauseIn(s, old, new string) (string, int) {
	word := "package " + old
	n := 0
	var b strings.Builder
	last := 0
	for from := 0; ; {
		i := strings.Index(s[from:], word)
		if i < 0 {
			break
		}
		at := from + i
		end := at + len(word)
		from = end
		if end < len(s) && identByte(s[end]) && !strings.HasPrefix(s[end:], "_test") {
			continue
		}
		b.WriteString(s[last:at])
		b.WriteString("package " + new)
		last = end
		n++
	}
	if n == 0 {
		return s, 0
	}
	b.WriteString(s[last:])
	return b.String(), n
}

// rewriteQualifier replaces the qualifier old. by new. where old is a whole
// identifier: not preceded by an identifier byte or a dot.
func rewriteQualifier(s, old, new string) (string, int) {
	var b strings.Builder
	n, last := 0, 0
	for from := 0; ; {
		i := strings.Index(s[from:], old+".")
		if i < 0 {
			break
		}
		at := from + i
		from = at + 1
		if at > 0 && (identByte(s[at-1]) || s[at-1] == '.' && !strings.HasSuffix(s[:at], "..")) {
			continue
		}
		end := at + len(old) + 1
		if end >= len(s) || !identByte(s[end]) {
			continue
		}
		b.WriteString(s[last:at])
		b.WriteString(new)
		last = at + len(old)
		n++
	}
	if n == 0 {
		return s, 0
	}
	b.WriteString(s[last:])
	return b.String(), n
}
