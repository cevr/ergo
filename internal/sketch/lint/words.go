package lint

import (
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// The naming and layout rules' readers. A naming rule is about spelling by
// definition: banned-words reads declared names, concept-file-names reads
// file names and with-at-entry reads file paths and the functions its
// options list. Each compares with words the configuration gives, never
// with a word written in a rule, and matches names that the checker
// resolved as declarations (Info.Defs) or functions.

// nameWords splits an identifier into lower-case words at underscores,
// digits and case changes: HTTPServerShape is http, server, shape.
func nameWords(name string) []string {
	var wordsBuf [8]string
	words := wordsBuf[:0]
	var runesBuf [64]rune
	ascii := true
	runes := runesBuf[:0]
	for i := 0; i < len(name); i++ {
		if name[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
		runes = append(runes, rune(name[i]))
	}
	if !ascii {
		runes = []rune(name)
	}
	start := 0
	flush := func(end int) {
		if end > start {
			if ascii {
				lower := true
				for j := start; j < end; j++ {
					if name[j] >= 'A' && name[j] <= 'Z' {
						lower = false
						break
					}
				}
				if lower {
					words = append(words, name[start:end])
				} else {
					var buf [64]byte
					b := buf[:0]
					for j := start; j < end; j++ {
						c := name[j]
						if c >= 'A' && c <= 'Z' {
							c += 'a' - 'A'
						}
						b = append(b, c)
					}
					words = append(words, string(b))
				}
			} else {
				words = append(words, strings.ToLower(string(runes[start:end])))
			}
		}
		start = end
	}
	for i, r := range runes {
		switch {
		case r == '_' || unicode.IsDigit(r):
			flush(i)
			start = i + 1
		case i > start && unicode.IsUpper(r) && (unicode.IsLower(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1]) && unicode.IsUpper(runes[i-1])):
			flush(i)
		}
	}
	flush(len(runes))
	return words
}

// bannedWord is the first word of name that words lists, compared without
// case.
func bannedWord(name string, words []string) (string, bool) {
	for _, w := range nameWords(name) {
		for _, b := range words {
			if strings.EqualFold(w, b) {
				return b, true
			}
		}
	}
	return "", false
}

// bareVerb reports a name that is one word, and that word one of verbs.
func bareVerb(name string, verbs []string) bool {
	words := nameWords(name)
	return len(words) == 1 && slices.ContainsFunc(verbs, func(v string) bool { return strings.EqualFold(words[0], v) })
}

// kindSuffix is the kind word a file name ends with, as _kind or .kind
// before .ergo, when suffixes lists it and the name has a concept before
// it.
func kindSuffix(rel string, suffixes []string) (string, bool) {
	stem := strings.TrimSuffix(path.Base(rel), ".ergo")
	cut := strings.LastIndexAny(stem, "_.")
	if cut <= 0 {
		return "", false
	}
	kind := stem[cut+1:]
	for _, s := range suffixes {
		if strings.EqualFold(kind, s) {
			return s, true
		}
	}
	return "", false
}

// entryFile reports a file of a binary's package: a file directly in
// cmd/NAME under the module root (main.ergo and its siblings, as Go's
// package main spans its files; not a package below it), or a program of
// one source text (rel empty).
func entryFile(rel string) bool {
	if rel == "" {
		return true
	}
	ok, _ := path.Match("cmd/*/*.ergo", path.Clean(rel))
	return ok
}

// listedFunction reports a function declared in the file at rel that list
// names as DIR.Name, DIR its package's folder relative to the module root
// (the root package of a check is named main, so its import path cannot
// name it).
func listedFunction(rel string, f *check.Func, list []string) bool {
	return f != nil && slices.Contains(list, path.Dir(rel)+"."+f.Name)
}

// ownersOf is the folders the owners option lists for the capability t,
// and whether it lists t.
func ownersOf(owners map[string][]string, t check.Type) ([]string, bool) {
	dirs, ok := owners[t.String()]
	return dirs, ok
}

// ownedHere reports whether the file at rel is in one of the folders.
func ownedHere(rel string, dirs []string) bool {
	return slices.Contains(dirs, path.Dir(rel))
}

// exportedName reports a declared name other packages can use: it starts
// with an upper-case letter (grammar.md, Visibility).
func exportedName(id *syntax.Ident) bool {
	r, _ := utf8.DecodeRuneInString(id.Name)
	return unicode.IsUpper(r)
}
