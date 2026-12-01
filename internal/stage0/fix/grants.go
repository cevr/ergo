package fix

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// movedGrants are the test grants that left fstest for os, beside
// os.Ambient (SKETCH-CHECK-REDS, 2026-12-01): fstest holds the providers,
// os the grants, so a production package that names a grant links no test
// provider. Longest first, so TestFolderHandle is never read as TestFolder.
var movedGrants = []string{"TestFolderHandle", "TestDirectory", "TestLoopback", "TestAmbient", "TestFolder"}

// Grants rewrites each fstest.X of a moved grant X to os.X, in code and in
// comments, adds `import os` in its sorted place among the plain imports
// when the file has none, and drops `import fstest` when no fstest. is
// left. A file without `import fstest`, or one that names os otherwise
// (`import go os`, an alias), is returned as it was. Its output names no
// fstest grant, so a second run changes nothing. compiler/fix/grants.ergo
// is the same pass.
func Grants(src string) (out string, n int) {
	lines := strings.Split(src, "\n")
	if !slices.Contains(lines, "import fstest") {
		return src, 0
	}
	for _, l := range lines {
		if f := strings.Fields(l); len(f) >= 3 && f[0] == "import" && (f[1] == "os" || f[2] == "os") {
			return src, 0 // os is named another way: leave the file to its author
		}
	}
	var b strings.Builder
	for i := 0; i < len(src); {
		j := strings.Index(src[i:], "fstest.")
		if j < 0 {
			b.WriteString(src[i:])
			break
		}
		at := i + j
		b.WriteString(src[i:at])
		name := grantAt(src, at)
		if name == "" {
			b.WriteString("fstest.")
			i = at + len("fstest.")
			continue
		}
		b.WriteString("os." + name)
		i = at + len("fstest.") + len(name)
		n++
	}
	if n == 0 {
		return src, 0
	}
	out = b.String()
	lines = strings.Split(out, "\n")
	if !strings.Contains(out, "fstest.") {
		lines = slices.DeleteFunc(lines, func(l string) bool { return l == "import fstest" })
	}
	if !slices.Contains(lines, "import os") {
		at, last := -1, -1
		for i, l := range lines {
			if name, ok := plainImport(l); ok {
				last = i
				if at < 0 && name > "os" {
					at = i
				}
			}
		}
		if at < 0 {
			at = last + 1
		}
		if last < 0 {
			at = firstImport(lines)
		}
		lines = slices.Insert(lines, at, "import os")
	}
	return strings.Join(lines, "\n"), n
}

// grantAt is the moved grant named at src[at:] after "fstest.", or "" when
// the text there is not one: a longer identifier, or fstest the tail of
// another name.
func grantAt(src string, at int) string {
	if at > 0 && identByte(src[at-1]) {
		return ""
	}
	rest := src[at+len("fstest."):]
	for _, g := range movedGrants {
		if strings.HasPrefix(rest, g) && (len(rest) == len(g) || !identByte(rest[len(g)])) {
			return g
		}
	}
	return ""
}

func identByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// plainImport is the path of an `import P` line, P not a Go package.
func plainImport(l string) (string, bool) {
	f := strings.Fields(l)
	if len(f) != 2 || f[0] != "import" || f[1] == "go" || !strings.HasPrefix(l, "import ") {
		return "", false
	}
	return f[1], true
}

// firstImport is the index of the file's first import line, or 0.
func firstImport(lines []string) int {
	for i, l := range lines {
		if strings.HasPrefix(l, "import ") {
			return i
		}
	}
	return 0
}

// GrantReport is what RunGrants did.
type GrantReport struct {
	Files map[string]string // the edited files' new texts
	Edits map[string]int    // per edited file, the rewrites
}

// Text is the report's summary, empty when nothing was rewritten.
func (r GrantReport) Text() string {
	n := 0
	for _, k := range r.Edits {
		n += k
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("grants: %d fstest grants now os in %d files\n", n, len(r.Edits))
}

// RunGrants applies Grants to every .ergo file under opts.Paths and
// writes the files when opts.Write. It reads no checked fact: a file that
// names a moved grant does not check until it runs.
func RunGrants(opts Options) (GrantReport, error) {
	rep := GrantReport{Files: map[string]string{}, Edits: map[string]int{}}
	for _, p := range opts.Paths {
		err := filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".ergo") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if out, n := Grants(string(src)); n > 0 {
				rep.Files[path], rep.Edits[path] = out, n
			}
			return nil
		})
		if err != nil {
			return rep, err
		}
	}
	if opts.Write {
		for file, text := range rep.Files {
			info, err := os.Stat(file)
			if err != nil {
				return rep, err
			}
			if err := os.WriteFile(file, []byte(text), info.Mode().Perm()); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}
