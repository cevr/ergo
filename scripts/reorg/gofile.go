package main

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"
)

// edit replaces src[at:end] with text.
type edit struct {
	at, end int
	text    string
}

func applyEdits(src string, edits []edit) string {
	slices.SortFunc(edits, func(a, b edit) int { return a.at - b.at })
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

// rewriteGo rewrites a Go file by its syntax tree: import paths, string
// literals, comments, runs of literal elements of filepath.Join and
// path.Join, climbing literals of a file whose depth changes, and the
// package rows' clauses and qualifiers. A file that does not parse (a
// fixture) is rewritten as text.
func (t table) rewriteGo(j fileJob, src string, exists func(string) bool, c *counts) (string, []int, []pkgRename) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, j.old, src, parser.ParseComments)
	if err != nil {
		out, n, hz := t.rewriteText(src)
		c.add("go (unparsed, as text)", n)
		return out, hz, nil
	}
	off := func(p token.Pos) int { return fset.Position(p).Offset }
	var edits []edit
	var hazards []int
	var qualified []pkgRename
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
				if n > 0 {
					var quoted []string
					for _, p := range strings.Split(out, "/") {
						quoted = append(quoted, strconv.Quote(p))
					}
					edits = append(edits, edit{off(call.Args[i].Pos()), off(call.Args[k-1].End()), strings.Join(quoted, ", ")})
					c.add("go Join run", n)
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
		if j.climbs && !imports[lit] {
			if v, err := strconv.Unquote(lit.Value); err == nil {
				if out, ok := t.climb(j, v, exists); ok {
					edits = append(edits, edit{at, end, strconv.Quote(out)})
					c.add("go climbing path", 1)
					return true
				}
			}
		}
		if imports[lit] {
			text(at, end, "go import", false)
		} else {
			text(at, end, "go string", appended[lit])
		}
		return true
	})
	for _, g := range f.Comments {
		for _, cm := range g.List {
			text(off(cm.Pos()), off(cm.End()), "go comment", false)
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
		imported := false
		for _, s := range f.Imports {
			v, _ := strconv.Unquote(s.Path.Value)
			if after, _, _ := t.rewriteText(v); after == want && s.Name == nil {
				imported = true
			}
		}
		if !imported {
			continue
		}
		qualified = append(qualified, p)
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == p.old && x.Obj == nil {
				edits = append(edits, edit{off(x.Pos()), off(x.End()), p.new})
				c.add("go qualifier", 1)
			}
			return true
		})
	}
	if len(edits) == 0 {
		return src, hazards, nil
	}
	out := applyEdits(src, edits)
	if clean, err := format.Source([]byte(src)); err == nil && string(clean) == src {
		if formatted, err := format.Source([]byte(out)); err == nil {
			out = string(formatted)
		}
	}
	return out, hazards, qualified
}
