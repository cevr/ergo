package syntax

import (
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Generated reports a file that a tool wrote: a // comment that is the
// whole line `// Code generated … DO NOT EDIT.` (Go's convention, go help
// generate; Go's ast.IsGenerated) among the comments before the first
// declaration, which `ergo bind go` puts first. Such a
// comment after code, or one that only holds the words, is not the mark.
func (f *File) Generated() bool {
	for _, g := range f.Comments {
		for _, c := range g.List {
			if len(f.Decls) > 0 && c.End() > f.Decls[0].Pos() {
				return false
			}
			if generatedLine().MatchString(c.Text) {
				return true
			}
		}
	}
	return false
}

// generatedLine is Go's generated-file mark, matched against a whole
// comment.
var generatedLine = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`) })

// MachineWords are the words of the machine lines a declaration may
// carry: a comment `// ergo:WORD` alone on its line, in the group directly
// above the declaration. Ergo source has no other comment (owner,
// 2026-11-24: "lets just ban comments, even docstrings"); these remain
// because a reader on main decides by them until a declaration form
// replaces each: aswritten (check.AsWritten, types.md Laws 14.2),
// unbounded (lint unbounded-collect: the Seq the declaration gives ends
// only when another task closes its source) and scans (lint
// quadratic-scan: the function walks its first parameter element by
// element).
var MachineWords = []string{"aswritten", "unbounded", "scans"}

// MachineLine reports whether text, a comment's text, is a machine line.
func MachineLine(text string) bool {
	word, ok := strings.CutPrefix(text, "// ergo:")
	return ok && slices.Contains(MachineWords, word)
}

// Marked reports whether g holds the machine line `// ergo:word`.
func (g *CommentGroup) Marked(word string) bool {
	if g == nil {
		return false
	}
	for _, c := range g.List {
		if c.Text == "// ergo:"+word {
			return true
		}
	}
	return false
}
