package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// retiredTree renames, in each .ergo file under root, every use of a std
// declaration that check.RetiredStd lists to the name that replaces it:
// x.Old where x names an import of Old's package (RSI-EMPTY-ROW-GENERICS).
// A rename keeps the meaning, since the table lists only names whose
// replacement is the same declaration under its other name.
func retiredTree(root string, out io.Writer) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir // fixtures keep the forms they test
			}
			return nil
		}
		if !strings.HasSuffix(p, ".ergo") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text, n, err := retired(string(data))
		if err != nil {
			return fmt.Errorf("%s: %v", p, err)
		}
		if n == 0 {
			return nil
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: renamed %d retired std names\n", p, n)
		return nil
	})
}

// retired is src with each retired std name renamed, and the count.
func retired(src string) (string, int, error) {
	f, err := syntax.Parse(src)
	if err != nil {
		return "", 0, err
	}
	local := map[string]string{} // the name a file uses for an import -> its path
	for _, d := range f.Decls {
		id, ok := d.(*syntax.ImportDecl)
		if !ok {
			continue
		}
		for _, s := range id.Specs {
			path := strings.Trim(s.Path.Value, "\"")
			switch s.Kind {
			case syntax.ImportPlain:
				local[path[strings.LastIndex(path, "/")+1:]] = path
			case syntax.ImportNamed:
				local[s.Name.Name] = path
			}
		}
	}
	type edit struct {
		at, end int
		to      string
	}
	var edits []edit
	syntax.Inspect(f, func(n syntax.Node) bool {
		se, ok := n.(*syntax.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := se.X.(*syntax.Ident)
		if !ok {
			return true
		}
		path, ok := local[x.Name]
		if !ok {
			return true
		}
		if to, ok := check.RetiredStd[path+"."+se.Sel.Name]; ok {
			edits = append(edits, edit{int(se.Sel.Pos()), int(se.Sel.End()), to})
		}
		return true
	})
	sort.Slice(edits, func(i, j int) bool { return edits[i].at > edits[j].at })
	for _, e := range edits {
		src = src[:e.at] + e.to + src[e.end:]
	}
	return src, len(edits), nil
}
