package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0front"
)

// The Go route builds no C call and never will (docs/spec/interop.md, The
// Go route): a package that declares extern c is native only there. Named,
// check refuses it with S109 (check.ExternC). In a walk (DIR/...) of check,
// test, lint or build, nativeOnlyWalk leaves it out, and every package that
// imports it, directly or through others; each is one line on standard
// output (nativeOnlyNotice), and the walk's exit is that of the packages
// it ran.

// nativeOnlyPackage is a package a walk leaves out, and why: "extern c at
// FILE:LINE" (FILE relative to its module) or "imports PATH".
type nativeOnlyPackage struct {
	path, why string
}

func (n nativeOnlyPackage) line() string {
	return fmt.Sprintf("native only: %s (%s)", n.path, n.why)
}

// nativeOnlyWalk is the one answer to "is this package native only, and
// why" over the packages a walk discovered: kept are the others, in the
// order given, and left the native-only ones, in the order given. A file
// it cannot read or parse keeps its package in: the command reports it.
// fsys nil reads the host.
func nativeOnlyWalk(fsys stage0front.FS, packages []stage0front.PackageTarget) (kept []stage0front.PackageTarget, left []nativeOnlyPackage) {
	srcs := make([][]nativeOnlySource, len(packages))
	why := make(map[string]string)
	for i, pkg := range packages {
		srcs[i] = nativeOnlySources(fsys, pkg.Dir)
		var files []*syntax.File
		var names []string
		for _, s := range srcs[i] {
			if !strings.Contains(s.text, "extern c") {
				continue
			}
			if f, err := syntax.Parse(s.text); err == nil {
				files, names = append(files, f), append(names, s.name)
			}
		}
		if k, spec := check.ExternC(files); spec != nil {
			rel, err := filepath.Rel(pkg.Root, filepath.Join(pkg.Dir, names[k]))
			if err != nil {
				rel = names[k]
			}
			why[pkg.Path] = fmt.Sprintf("extern c at %s:%d", filepath.ToSlash(rel), files[k].Line(spec.Pos()))
		}
	}
	if len(why) > 0 {
		imports := make([][]string, len(packages))
		for i, pkg := range packages {
			if why[pkg.Path] == "" {
				imports[i] = nativeOnlyImports(srcs[i])
			}
		}
		for changed := true; changed; {
			changed = false
			for i, pkg := range packages {
				if why[pkg.Path] != "" {
					continue
				}
				for _, p := range imports[i] {
					if why[p] != "" {
						why[pkg.Path], changed = "imports "+p, true
						break
					}
				}
			}
		}
	}
	for _, pkg := range packages {
		if w := why[pkg.Path]; w != "" {
			left = append(left, nativeOnlyPackage{path: pkg.Path, why: w})
		} else {
			kept = append(kept, pkg)
		}
	}
	return kept, left
}

// nativeOnlyMentioned reports that a source file below dir says
// "extern c", the only files nativeOnlyWalk parses for a declaration.
func nativeOnlyMentioned(dir string) bool {
	found := false
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if n := e.Name(); p != dir && (strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") || n == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type().IsRegular() && filepath.Ext(p) == sourceExtension {
			if data, err := os.ReadFile(p); err == nil && strings.Contains(string(data), "extern c") {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	return found
}

// nativeOnlySource is one source file of a package folder.
type nativeOnlySource struct {
	name, text string
}

// nativeOnlySources is the source files of the package folder dir, by
// name: regular .ergo files whose name starts with neither "." nor "_".
func nativeOnlySources(fsys stage0front.FS, dir string) []nativeOnlySource {
	var entries []fs.DirEntry
	var err error
	if fsys == nil {
		entries, err = os.ReadDir(dir)
	} else {
		entries, err = fsys.ReadDir(dir)
	}
	if err != nil {
		return nil
	}
	var out []nativeOnlySource
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || filepath.Ext(name) != sourceExtension || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		var data []byte
		if fsys == nil {
			data, err = os.ReadFile(filepath.Join(dir, name))
		} else {
			data, err = fsys.ReadFile(filepath.Join(dir, name))
		}
		if err == nil {
			out = append(out, nativeOnlySource{name: name, text: string(data)})
		}
	}
	slices.SortFunc(out, func(a, b nativeOnlySource) int { return strings.Compare(a.name, b.name) })
	return out
}

// nativeOnlyImports is the Ergo import paths of srcs, in file and source
// order; a file that does not parse adds none.
func nativeOnlyImports(srcs []nativeOnlySource) []string {
	var out []string
	for _, s := range srcs {
		f, err := syntax.Parse(s.text)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			imp, ok := d.(*syntax.ImportDecl)
			if !ok {
				continue
			}
			for _, spec := range imp.Specs {
				if spec.Kind == syntax.ImportGo || spec.Path == nil {
					continue
				}
				p := spec.Path.Value
				if u, err := strconv.Unquote(p); err == nil {
					p = u
				}
				out = append(out, p)
			}
		}
	}
	return out
}

// discoverWalk is stage0front.DiscoverPackagesThrough for a walk of
// check, test, lint or build: the packages nativeOnlyWalk keeps.
func discoverWalk(fsys stage0front.FS, dir string) ([]stage0front.PackageTarget, error) {
	packages, err := stage0front.DiscoverPackagesThrough(fsys, dir)
	if err != nil {
		return nil, err
	}
	kept, _ := nativeOnlyWalk(fsys, packages)
	return kept, nil
}

// nativeOnlyNotice prints the line of each package a walk of check, test,
// lint or build leaves out (nativeOnlyWalk), once per command, for each
// DIR/... among its targets, before the packages run. A discovery that
// fails prints nothing: the walk reports it. A tree with no source that
// says extern c is not discovered here, so a warm answer parses nothing.
func nativeOnlyNotice(opts fileOptions) {
	for _, t := range append([]string{opts.file}, opts.more...) {
		dir := filepath.Dir(filepath.Clean(t))
		if !recursivePattern(t) || !nativeOnlyMentioned(dir) {
			continue
		}
		packages, err := stage0front.DiscoverPackages(dir)
		if err != nil {
			continue
		}
		_, left := nativeOnlyWalk(nil, packages)
		for _, n := range left {
			fmt.Fprintln(os.Stdout, n.line())
		}
	}
}
