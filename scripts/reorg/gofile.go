package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// edit replaces src[at:end] with text; an insertion has end == at.
type edit struct {
	at, end int
	text    string
}

func applyEdits(src string, edits []edit) string {
	slices.SortStableFunc(edits, func(a, b edit) int {
		if a.at != b.at {
			return a.at - b.at
		}
		return a.end - b.end
	})
	var b strings.Builder
	last := 0
	for _, e := range edits {
		if e.at < last {
			continue // inside an edit already made (a Join run)
		}
		b.WriteString(src[last:e.at])
		b.WriteString(e.text)
		last = e.end
	}
	b.WriteString(src[last:])
	return b.String()
}

// fileJob is one file's rewrite: where it was, where it goes.
type fileJob struct {
	old, new string
	// climbs says its folder's depth changes, so its relative paths that
	// climb out of it are recomputed.
	climbs bool
}

// climb recomputes a relative path rel that climbs out of the file's old
// folder: the path it names in the tree before the move, mapped, relative
// to the new folder. It leaves alone a path that does not climb, leaves the
// repository, or names nothing tracked.
func (t table) climb(j fileJob, rel string, exists func(string) bool) (string, bool) {
	if rel != ".." && !strings.HasPrefix(rel, "../") {
		return "", false
	}
	target := path.Join(path.Dir(j.old), rel)
	if target == ".." || strings.HasPrefix(target, "../") {
		return "", false
	}
	probe := target
	if i := strings.IndexAny(probe, "*?["); i >= 0 {
		probe = path.Dir(probe[:i+1])
	}
	if !exists(probe) {
		return "", false
	}
	out := relPath(path.Dir(j.new), t.mapPath(target))
	if strings.HasSuffix(rel, "/") && !strings.HasSuffix(out, "/") {
		out += "/"
	}
	return out, out != rel
}

// relPath is target relative to dir, both repo-relative and clean.
func relPath(dir, target string) string {
	split := func(p string) []string {
		if p == "." || p == "" {
			return nil
		}
		return strings.Split(p, "/")
	}
	d, g := split(dir), split(target)
	i := 0
	for i < len(d) && i < len(g) && d[i] == g[i] {
		i++
	}
	parts := slices.Repeat([]string{".."}, len(d)-i)
	parts = append(parts, g[i:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

// topNames caches the top-level declared names of each Go folder, by
// repo-relative folder before the move.
var topNames = map[string]map[string]bool{}

func (t table) declaredIn(dir string) map[string]bool {
	if names, ok := topNames[dir]; ok {
		return names
	}
	names := map[string]bool{}
	entries, _ := os.ReadDir(filepath.Join(t.root, dir))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(t.root, dir, e.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					names[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							names[n.Name] = true
						}
					case *ast.TypeSpec:
						names[s.Name.Name] = true
					}
				}
			}
		}
	}
	topNames[dir] = names
	return names
}

// rewriteGo rewrites a Go file by its syntax tree: import paths, string
// literals, comments, runs of literal elements of filepath.Join and
// path.Join, relative paths that climb to a moved folder or out of a moved
// file, and the package rows' clauses and qualifiers. It returns the
// changes a mutant ledger row anchored in the file must take too. A file
// that does not parse (a fixture) is rewritten as text.
func (t table) rewriteGo(j fileJob, src string, exists func(string) bool, c *counts) (string, []int, []sub, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, j.old, src, parser.ParseComments)
	if err != nil {
		out, n, hz := t.rewriteText(src)
		c.add("go (unparsed, as text)", n)
		return out, hz, nil, nil
	}
	off := func(p token.Pos) int { return fset.Position(p).Offset }
	var edits []edit
	var hazards []int
	var subs []sub
	text := func(at, end int, kind string, joined bool) {
		out, n, hz := t.rewriteText(src[at:end])
		if n == 0 {
			return
		}
		for _, h := range hz {
			if joined {
				break
			}
			hazards = append(hazards, at+h)
		}
		edits = append(edits, edit{at, end, out})
		c.add(kind, n)
	}
	imports := map[*ast.BasicLit]bool{}
	for _, s := range f.Imports {
		imports[s.Path] = true
	}
	inRun := map[*ast.BasicLit]bool{}
	// A literal appended to another string (module + "/internal/...") is
	// a path continued, not a suffix marker.
	appended := map[*ast.BasicLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if b, ok := n.(*ast.BinaryExpr); ok && b.Op == token.ADD {
			if lit, ok := b.Y.(*ast.BasicLit); ok {
				appended[lit] = true
			}
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Join" {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "filepath" && x.Name != "path" {
			return true
		}
		for i := 0; i < len(call.Args); {
			k := i
			var parts []string
			for k < len(call.Args) {
				lit, ok := call.Args[k].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					break
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil || strings.Contains(v, "/") {
					break
				}
				parts = append(parts, v)
				k++
			}
			if k-i >= 2 {
				joined := strings.Join(parts, "/")
				out, n, _ := t.rewriteText(joined)
				kind := "go Join run"
				if climbed, ok := t.climb(j, joined, exists); ok {
					out, n, kind = climbed, 1, "go Join run climbing"
				}
				if n > 0 {
					var quoted []string
					for _, p := range strings.Split(strings.TrimSuffix(out, "/"), "/") {
						quoted = append(quoted, strconv.Quote(p))
					}
					at, end := off(call.Args[i].Pos()), off(call.Args[k-1].End())
					edits = append(edits, edit{at, end, strings.Join(quoted, ", ")})
					subs = append(subs, sub{old: src[at:end], new: strings.Join(quoted, ", ")})
					c.add(kind, n)
					for _, a := range call.Args[i:k] {
						inRun[a.(*ast.BasicLit)] = true
					}
				}
			}
			i = max(k, i+1)
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || inRun[lit] {
			return true
		}
		at, end := off(lit.Pos()), off(lit.End())
		if !imports[lit] {
			if v, err := strconv.Unquote(lit.Value); err == nil {
				if out, ok := t.climb(j, v, exists); ok {
					edits = append(edits, edit{at, end, strconv.Quote(out)})
					subs = append(subs, sub{old: lit.Value, new: strconv.Quote(out)})
					c.add("go climbing path", 1)
					return true
				}
				if out, ok := t.moduleRelative(v); ok {
					edits = append(edits, edit{at, end, strconv.Quote(out)})
					subs = append(subs, sub{old: lit.Value, new: strconv.Quote(out)})
					c.add("go module-relative path", 1)
					return true
				}
			}
		}
		if imports[lit] {
			text(at, end, "go import", false)
			return true
		}
		// A renamed package's own generator writes its package clause
		// from a literal.
		for _, p := range t.gopkgs {
			if path.Dir(j.new) != p.dir {
				continue
			}
			if v, n := packageClauseIn(lit.Value, p.old, p.new); n > 0 {
				out, _, _ := t.rewriteText(v)
				edits = append(edits, edit{at, end, out})
				subs = append(subs, sub{old: lit.Value, new: out})
				c.add("go package clause in a literal", n)
				return true
			}
		}
		text(at, end, "go string", appended[lit])
		return true
	})
	for _, g := range f.Comments {
		for _, cm := range g.List {
			at, end := off(cm.Pos()), off(cm.End())
			out, n, hz := t.rewriteText(src[at:end])
			for _, h := range hz {
				hazards = append(hazards, at+h)
			}
			c.add("go comment", n)
			out, q := t.renameQualifiers(out)
			c.add("go comment qualifier", q)
			if n+q > 0 {
				edits = append(edits, edit{at, end, out})
			}
		}
	}
	for _, p := range t.gopkgs {
		if path.Dir(j.new) == p.dir && (f.Name.Name == p.old || f.Name.Name == p.old+"_test") {
			edits = append(edits, edit{off(f.Name.Pos()), off(f.Name.End()), p.new + strings.TrimPrefix(f.Name.Name, p.old)})
			c.add("go package clause", 1)
		}
		want := p.dir
		if t.module.new != "" {
			want = t.module.new + "/" + p.dir
		}
		var spec *ast.ImportSpec
		for _, s := range f.Imports {
			v, _ := strconv.Unquote(s.Path.Value)
			if after, _, _ := t.rewriteText(v); after == want && s.Name == nil {
				spec = s
			}
		}
		if spec == nil {
			continue
		}
		// A file that already names the package by its new name (a second
		// run) has nothing to rename.
		usesOld := false
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == p.old && x.Obj == nil {
					usesOld = true
				}
			}
			return true
		})
		if !usesOld {
			continue
		}
		// The new name must not meet a name the file or its package
		// declares; then the import takes the row's alias.
		name := p.new
		taken := t.declaredIn(path.Dir(j.old))[p.new]
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == p.new {
				taken = true
			}
			return true
		})
		if taken {
			if p.alias == "" {
				return "", nil, nil, fmt.Errorf("%s declares %s, the new name of package %s: give its gopackage row an alias", j.old, p.new, p.old)
			}
			name = p.alias
			edits = append(edits, edit{off(spec.Path.Pos()), off(spec.Path.Pos()), name + " "})
			c.add("go import aliased (name taken)", 1)
		}
		subs = append(subs, sub{old: p.old, new: name, word: true})
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == p.old && x.Obj == nil {
				edits = append(edits, edit{off(x.Pos()), off(x.End()), name})
				c.add("go qualifier", 1)
			}
			return true
		})
	}
	if len(edits) == 0 {
		return src, hazards, nil, nil
	}
	out := applyEdits(src, edits)
	if clean, err := format.Source([]byte(src)); err == nil && string(clean) == src {
		if formatted, err := format.Source([]byte(out)); err == nil {
			out = string(formatted)
		}
	}
	return out, hazards, subs, nil
}
