package check

import (
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// wasMarker starts a doc line `// ergo:was Old` on a declaration that
// replaces the package's former declaration Old with the same meaning
// (RSI-EMPTY-ROW-GENERICS: std actor's ChildSpec[R] carries
// `// ergo:was ScopedChildSpec`). A use of pkg.Old is then one S104 that
// names the replacement, and `go run ./scripts/langmigrate retired DIR`
// renames the uses. Any package may write the line; the checker reads no
// table of names.
const wasMarker = "// ergo:was "

// Replacement is the exported declaration of pkg whose doc says
// `// ergo:was old`, or "" when none does.
func Replacement(pkg *Package, old string) string {
	if pkg == nil {
		return ""
	}
	for _, tn := range pkg.Types {
		if tn.Decl != nil && wasNamed(tn.Decl.Doc, old) {
			return tn.Name
		}
	}
	for _, f := range pkg.Funcs {
		if f.Decl != nil && wasNamed(f.Decl.Doc, old) {
			return f.Name
		}
	}
	return ""
}

// movedMarker starts a line `// ergo:moved Name path` in a package's
// file: its former exported declaration Name now lives in the package at
// path, under the same name (std fstest's test grants, now in os). A use
// of pkg.Name is then one S104 that names path.Name and `ergo fix`. Any
// package may write the line; the checker reads no table of names.
const movedMarker = "// ergo:moved "

// MovedTo is the import path a line `// ergo:moved name path` of pkg's
// files gives for name, or "" when none does.
func MovedTo(pkg *Package, name string) string {
	if pkg == nil {
		return ""
	}
	for _, f := range pkg.Files() {
		for _, g := range f.Comments {
			for _, cm := range g.List {
				rest, ok := strings.CutPrefix(strings.TrimSpace(cm.Text), movedMarker)
				if !ok {
					continue
				}
				if fields := strings.Fields(rest); len(fields) == 2 && fields[0] == name {
					return fields[1]
				}
			}
		}
	}
	return ""
}

// wasNamed reports whether doc holds the line `// ergo:was old`.
func wasNamed(doc *syntax.CommentGroup, old string) bool {
	if doc == nil {
		return false
	}
	for _, cm := range doc.List {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(cm.Text), wasMarker); ok && strings.TrimSpace(rest) == old {
			return true
		}
	}
	return false
}
