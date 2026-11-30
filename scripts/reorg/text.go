package main

import (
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
			if at > 0 && pathByte(s[at-1]) || end < len(s) && (identByte(s[end]) || s[end] == '-') {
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

var ledgerFile = regexp.MustCompile(`"file":\s*"([^"]+)"`)

// requalifyLedger applies the qualifier renames of each Go file to the rows
// of a mutant ledger anchored in it: a row's lines from its "file" field
// on, until the next row's. Paths in s are already the new ones.
func requalifyLedger(s string, qualified map[string][]pkgRename) (string, int) {
	if len(qualified) == 0 {
		return s, 0
	}
	lines := strings.SplitAfter(s, "\n")
	var current []pkgRename
	total := 0
	for i, l := range lines {
		if m := ledgerFile.FindStringSubmatch(l); m != nil {
			current = qualified[m[1]]
		}
		for _, p := range current {
			var n int
			l, n = rewriteQualifier(l, p.old, p.new)
			total += n
		}
		lines[i] = l
	}
	return strings.Join(lines, ""), total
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
		if at > 0 && (identByte(s[at-1]) || s[at-1] == '.') {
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
