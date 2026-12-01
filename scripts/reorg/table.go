package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// rename is one old -> new pair of a table row.
type rename struct{ old, new string }

// pkgRename renames a package's qualifier: dir is the package's import path
// after the move (a Go folder in the module, or an Ergo import path).
type pkgRename struct{ dir, old, new, alias string }

// regen is one command that writes derived files, run after the rewrite;
// tolerant says its exit status is not the verdict (a writing run whose
// plain rerun is).
type regen struct {
	args     []string
	tolerant bool
}

// table is what the table file says.
type table struct {
	module  rename
	paths   []rename // longest old first
	gopkgs  []pkgRename
	ergopkg []pkgRename
	keep    []string
	accept  []string
	regens  []regen
	list    string
	// root is the repository being moved (set by run).
	root string
	// modules are the folders of the tracked ergo.mod and go.mod files.
	modules []string
}

// parseTable reads the table: one row per line, # starts a comment.
//
//	module OLD NEW
//	path OLD NEW
//	gopackage DIR OLD NEW [ALIAS]   (ALIAS names the import where NEW is taken)
//	ergopackage IMPORTPATH OLD NEW
//	keep GLOB
//	accept GLOB
//	list FILE
//	regen CMD ARG...   (regen? tolerates a failing exit)
func parseTable(text string) (table, error) {
	var t table
	for i, line := range strings.Split(text, "\n") {
		if c := strings.Index(line, "#"); c >= 0 {
			line = line[:c]
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		bad := fmt.Errorf("table line %d: %q", i+1, line)
		switch f[0] {
		case "module":
			if len(f) != 3 || t.module.old != "" {
				return t, bad
			}
			t.module = rename{f[1], f[2]}
		case "path":
			if len(f) != 3 || path.Clean(f[1]) != f[1] || path.Clean(f[2]) != f[2] || strings.HasPrefix(f[1], "/") || strings.HasPrefix(f[2], "/") {
				return t, bad
			}
			t.paths = append(t.paths, rename{f[1], f[2]})
		case "gopackage":
			if len(f) != 4 && len(f) != 5 {
				return t, bad
			}
			p := pkgRename{f[1], f[2], f[3], ""}
			if len(f) == 5 {
				p.alias = f[4]
			}
			t.gopkgs = append(t.gopkgs, p)
		case "ergopackage":
			if len(f) != 4 {
				return t, bad
			}
			t.ergopkg = append(t.ergopkg, pkgRename{f[1], f[2], f[3], ""})
		case "keep":
			if len(f) != 2 {
				return t, bad
			}
			t.keep = append(t.keep, f[1])
		case "accept":
			if len(f) != 2 {
				return t, bad
			}
			t.accept = append(t.accept, f[1])
		case "list":
			if len(f) != 2 || t.list != "" {
				return t, bad
			}
			t.list = f[1]
		case "regen", "regen?":
			if len(f) < 2 {
				return t, bad
			}
			t.regens = append(t.regens, regen{args: f[1:], tolerant: f[0] == "regen?"})
		default:
			return t, bad
		}
	}
	slices.SortStableFunc(t.paths, func(a, b rename) int { return len(b.old) - len(a.old) })
	for i, p := range t.paths {
		for _, q := range t.paths[i+1:] {
			if p.old == q.old {
				return t, fmt.Errorf("table: path %s twice", p.old)
			}
		}
	}
	return t, nil
}

// mapPath is the path p (repo-relative, slash-separated) after the move.
func (t table) mapPath(p string) string { return t.mapModule(t.mapDirs(p)) }

// mapDirs is p after the path rows alone.
func (t table) mapDirs(p string) string {
	for _, r := range t.paths {
		if p == r.old {
			return r.new
		}
		if rest, ok := strings.CutPrefix(p, r.old+"/"); ok {
			return r.new + "/" + rest
		}
	}
	return p
}

// mapModule renames the old module path where it is whole segments of p: a
// folder named by an import path (a binding written under it), whose rest
// is a path in the module and moves with the path rows.
func (t table) mapModule(p string) string {
	if t.module.old == "" {
		return p
	}
	if rest, ok := strings.CutPrefix(p, t.module.old+"/"); ok {
		return t.module.new + "/" + t.mapDirs(rest)
	}
	if before, after, ok := strings.Cut(p, "/"+t.module.old+"/"); ok {
		return before + "/" + t.module.new + "/" + t.mapDirs(after)
	}
	return p
}

// rowOf is the old path of the row that moves p, "" for none.
func (t table) rowOf(p string) string {
	for _, r := range t.paths {
		if p == r.old || strings.HasPrefix(p, r.old+"/") {
			return r.old
		}
	}
	return ""
}

// oldPaths are the texts the move retires: the module and every old path.
func (t table) oldPaths() []string {
	var out []string
	if t.module.old != "" {
		out = append(out, t.module.old)
	}
	for _, r := range t.paths {
		out = append(out, r.old)
	}
	slices.Sort(out)
	return out
}

// matchGlob matches a slash path against a pattern of path.Match segments,
// where a trailing /** matches everything below.
func matchGlob(pattern, name string) bool {
	if base, ok := strings.CutSuffix(pattern, "/**"); ok {
		return name == base || strings.HasPrefix(name, base+"/")
	}
	ok, _ := path.Match(pattern, name)
	return ok
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if matchGlob(p, name) {
			return true
		}
	}
	return false
}
