package main

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ergo.local/prototype/internal/sketch/stdlib"
	"ergo.local/prototype/internal/sketch/syntax"
)

// retiredTree renames, in each .ergo file under root, every use of a
// retired declaration to the one that replaces it: x.Old, where x names
// an import whose package declares a name with the doc line
// `// ergo:was Old` (the checker's S104 for x.Old names the same
// replacement; RSI-EMPTY-ROW-GENERICS). The import is a std package or a
// package of the file's own module (its ergo.mod).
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
		text, n, err := retired(string(data), func(path string) map[string]string { return packageOf(filepath.Dir(p), path) })
		if err != nil {
			return fmt.Errorf("%s: %v", p, err)
		}
		if n == 0 {
			return nil
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: renamed %d retired names\n", p, n)
		return nil
	})
}

// packageOf is the source of the package an import path names from the
// folder dir, by file name: std's, or one of dir's module; nil when it is
// neither.
func packageOf(dir, path string) map[string]string {
	if files, ok := stdlib.Package(path); ok {
		return files
	}
	for d := dir; ; d = filepath.Dir(d) {
		f, err := os.Open(filepath.Join(d, "ergo.mod"))
		if err == nil {
			mod := ""
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				if m, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
					mod = strings.TrimSpace(m)
				}
			}
			f.Close()
			rel, ok := strings.CutPrefix(path, mod+"/")
			if mod == "" || !ok {
				return nil
			}
			out := map[string]string{}
			ents, _ := os.ReadDir(filepath.Join(d, filepath.FromSlash(rel)))
			for _, e := range ents {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".ergo") {
					if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(rel), e.Name())); err == nil {
						out[e.Name()] = string(b)
					}
				}
			}
			return out
		}
		if filepath.Dir(d) == d {
			return nil
		}
	}
}

// replacements is, for the package of files, each name a declaration's
// doc retires with `// ergo:was Old`, mapped to that declaration's name.
func replacements(files map[string]string) map[string]string {
	out := map[string]string{}
	for _, src := range files {
		f, err := syntax.Parse(src)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			var doc *syntax.CommentGroup
			var name string
			switch d := d.(type) {
			case *syntax.TypeDecl:
				doc, name = d.Doc, d.Name.Name
			case *syntax.FuncDecl:
				doc, name = d.Doc, d.Name.Name
			default:
				continue
			}
			if doc == nil {
				continue
			}
			for _, cm := range doc.List {
				if old, ok := strings.CutPrefix(strings.TrimSpace(cm.Text), "// ergo:was "); ok {
					out[strings.TrimSpace(old)] = name
				}
			}
		}
	}
	return out
}

// retired is src with each retired name renamed, and the count; load
// gives the source of the package an import path names.
func retired(src string, load func(path string) map[string]string) (string, int, error) {
	f, err := syntax.Parse(src)
	if err != nil {
		return "", 0, err
	}
	table := map[string]map[string]string{} // the name a file uses for an import -> its retired names
	for _, d := range f.Decls {
		id, ok := d.(*syntax.ImportDecl)
		if !ok {
			continue
		}
		for _, s := range id.Specs {
			path := strings.Trim(s.Path.Value, "\"")
			var local string
			switch s.Kind {
			case syntax.ImportPlain:
				local = path[strings.LastIndex(path, "/")+1:]
			case syntax.ImportNamed:
				local = s.Name.Name
			default:
				continue
			}
			if r := replacements(load(path)); len(r) > 0 {
				table[local] = r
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
		if to, ok := table[x.Name][se.Sel.Name]; ok {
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
