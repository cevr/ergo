package stage0front

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/gobind"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// The Go route builds no C call and never will (docs/spec/interop.md, The
// Go route): a package that declares extern c is native only there. Named,
// check refuses it with S109 (check.ExternC). A load of a module's
// packages, a walk (DIR/...) of check, test, lint or build or the examples
// runner's layout load, leaves it out, and every package that imports it,
// directly or through others, of its own module or of another
// (NativeOnlyWalk).

// NativeOnlyPackage is a package a walk leaves out, and why: "extern c at
// FILE:LINE" (FILE relative to its module) or "imports PATH".
type NativeOnlyPackage struct {
	Path, Dir, Why string
}

// Line is the one line a walk prints for a package it leaves out.
func (n NativeOnlyPackage) Line() string {
	return fmt.Sprintf("native only: %s (%s)", n.Path, n.Why)
}

// nativeOnlyNode is a package the walk reads: one it was given, or one
// that such a package reaches by imports, in its module or a required one.
type nativeOnlyNode struct {
	path string
	srcs []nativeOnlySource
	// l resolves the node's imports: the loader of the program that
	// reaches it, whose go.mod selects every module of the program.
	l *loader
	// partial says that the walk was not given l's whole module, so an
	// import of that module may reach a package outside the walk.
	partial bool
	why     string
	parsed  bool
	imports []nativeOnlyImport
}

// nativeOnlyImport is an import that names a node.
type nativeOnlyImport struct {
	path string
	node int
}

// NativeOnlyWalk is the one answer to "is this package native only, and
// why" over the packages of a load: left is each one that declares extern
// c or imports a left package, whatever module holds the imported one;
// kept is the others. Both are in the order given. A file it cannot read
// or parse, or an import it cannot find, keeps its package in: the command
// reports it. fsys nil reads the host.
func NativeOnlyWalk(fsys FS, packages []PackageTarget) (kept []PackageTarget, left []NativeOnlyPackage) {
	if fsys == nil {
		fsys = hostFS{}
	}
	w := nativeOnlyWalker{fsys: fsys, byDir: map[string]int{}, byPath: map[string]int{}}
	programs := map[string]*loader{}
	for _, pkg := range packages {
		l := programs[pkg.Root]
		if l == nil {
			l = newLoader(fsys, gobind.Platform{}, pkg.Root, moduleCache())
			if found, err := l.findModule(pkg.Root); err != nil || !found {
				l.module = ""
			}
			programs[pkg.Root] = l
		}
		w.byPath[pkg.Path] = w.add(pkg.Path, pkg.Dir, pkg.Root, l)
	}
	for root := range programs {
		if !nativeOnlyCovers(root, packages) {
			for i := range w.nodes {
				w.nodes[i].partial = w.nodes[i].partial || w.nodes[i].l == programs[root]
			}
		}
	}
	// Read what the packages reach outside the walk. A walk parses only
	// the files whose text names such a module, so one that reaches none
	// and declares nothing parses nothing.
	for i := 0; i < len(w.nodes); i++ {
		if w.nodes[i].why == "" && w.nodes[i].reachesOut() {
			w.resolve(i)
		}
	}
	if !slices.ContainsFunc(w.nodes, func(n nativeOnlyNode) bool { return n.why != "" }) {
		return packages, nil
	}
	for i := range w.nodes {
		if w.nodes[i].why == "" && !w.nodes[i].parsed {
			w.resolve(i)
		}
	}
	for changed := true; changed; {
		changed = false
		for i := range w.nodes {
			n := &w.nodes[i]
			if n.why != "" {
				continue
			}
			for _, imp := range n.imports {
				if w.nodes[imp.node].why != "" {
					n.why, changed = "imports "+imp.path, true
					break
				}
			}
		}
	}
	for _, pkg := range packages {
		if why := w.nodes[w.byDir[pkg.Dir]].why; why != "" {
			left = append(left, NativeOnlyPackage{Path: pkg.Path, Dir: pkg.Dir, Why: why})
		} else {
			kept = append(kept, pkg)
		}
	}
	return kept, left
}

type nativeOnlyWalker struct {
	fsys          FS
	nodes         []nativeOnlyNode
	byDir, byPath map[string]int
}

// add reads the package folder dir of the module at root as a node, once.
func (w *nativeOnlyWalker) add(path, dir, root string, l *loader) int {
	if i, ok := w.byDir[dir]; ok {
		return i
	}
	n := nativeOnlyNode{path: path, srcs: nativeOnlySources(w.fsys, dir), l: l}
	n.why = nativeOnlyDeclared(n.srcs, dir, root)
	w.byDir[dir] = len(w.nodes)
	w.nodes = append(w.nodes, n)
	return len(w.nodes) - 1
}

// reachesOut reports that a source of n may import a package the walk was
// not given: its text names a module the program requires, or the
// program's own when the walk is of a part of it.
func (n nativeOnlyNode) reachesOut() bool {
	if n.l.module == "" {
		return false
	}
	var modules []string
	if n.partial {
		modules = append(modules, n.l.module)
	}
	if n.l.goMod != nil {
		for _, r := range n.l.goMod.require {
			modules = append(modules, r.path)
		}
	}
	return slices.ContainsFunc(n.srcs, func(s nativeOnlySource) bool {
		return slices.ContainsFunc(modules, func(m string) bool { return strings.Contains(s.text, m) })
	})
}

// resolve reads the imports of node i, adding each package they name
// outside the walk as a node.
func (w *nativeOnlyWalker) resolve(i int) {
	l, partial := w.nodes[i].l, w.nodes[i].partial
	var imports []nativeOnlyImport
	for _, p := range nativeOnlyImports(w.nodes[i].srcs) {
		if j, ok := w.byPath[p]; ok {
			imports = append(imports, nativeOnlyImport{path: p, node: j})
			continue
		}
		if l.module == "" {
			continue
		}
		if _, own := l.local(p); own && !partial {
			continue
		}
		dir, mod, reason := l.locate(p)
		if reason == "" {
			reason = l.nestedModule(dir, mod)
		}
		if reason != "" {
			continue
		}
		root := l.root
		if mod != nil {
			root = mod.dir
		}
		j := w.add(p, dir, root, l)
		w.nodes[j].partial = w.nodes[j].partial || partial
		imports = append(imports, nativeOnlyImport{path: p, node: j})
	}
	w.nodes[i].imports, w.nodes[i].parsed = imports, true
}

// nativeOnlyCovers reports that the packages of the module at root span
// it: no folder below root holds them all. A walk of DIR/... is then a
// walk of the module, and names each of its packages.
func nativeOnlyCovers(root string, packages []PackageTarget) bool {
	first := ""
	for _, pkg := range packages {
		if pkg.Root != root {
			continue
		}
		rel, err := filepath.Rel(root, pkg.Dir)
		if err != nil || rel == "." {
			return true
		}
		top, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		if first != "" && top != first {
			return true
		}
		first = top
	}
	return false
}

// nativeOnlyDeclared is "extern c at FILE:LINE" of the first extern c
// declaration of srcs, the sources of dir in the module at root, or "".
func nativeOnlyDeclared(srcs []nativeOnlySource, dir, root string) string {
	var files []*syntax.File
	var names []string
	for _, s := range srcs {
		if !strings.Contains(s.text, "extern c") {
			continue
		}
		if f, err := syntax.Parse(s.text); err == nil {
			files, names = append(files, f), append(names, s.name)
		}
	}
	k, spec := check.ExternC(files)
	if spec == nil {
		return ""
	}
	rel, err := filepath.Rel(root, filepath.Join(dir, names[k]))
	if err != nil {
		rel = names[k]
	}
	return fmt.Sprintf("extern c at %s:%d", filepath.ToSlash(rel), files[k].Line(spec.Pos()))
}

// nativeOnlySource is one source file of a package folder.
type nativeOnlySource struct {
	name, text string
}

// nativeOnlySources is the source files of the package folder dir, by
// name, as the loader reads them; one it cannot read is left out.
func nativeOnlySources(fsys FS, dir string) []nativeOnlySource {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []nativeOnlySource
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || filepath.Ext(name) != ".ergo" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if data, err := fsys.ReadFile(filepath.Join(dir, name)); err == nil {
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

// NativeOnlyMentioned reports that NativeOnlyWalk may leave out a package
// below dir: by their text alone, one says "extern c", or names the import
// path of a package that does, directly or through others, in the module
// that holds dir, in one below it, or in an Ergo module these name and
// require. An import writes its path, so no package the walk leaves out is
// missed. No source is parsed: a walk that leaves nothing out does not pay
// a second discovery to learn it. An ergo.mod is read only for a module's
// path, once an extern c outside dir or a go.mod asks for one: a warm
// answer reads each of its inputs once.
func NativeOnlyMentioned(dir string) bool {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	type folder struct {
		dir, text string
		native    bool
	}
	var folders []*folder
	byDir := map[string]*folder{}
	modules := map[string]string{} // the import path of each module, by its root
	var programs []*loader
	holds := func(dir, name string) bool {
		info, err := os.Stat(filepath.Join(dir, name))
		return err == nil && info.Mode().IsRegular()
	}
	below := func(dir, root string) bool {
		return dir == root || strings.HasPrefix(dir, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
	}
	var roots []string // the program's own modules, that of dir first
	scan := func(root string, own bool) {
		_ = filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if e.IsDir() {
				if n := e.Name(); p != root && (strings.HasPrefix(n, ".") || strings.HasPrefix(n, "_") || n == "testdata") {
					return filepath.SkipDir
				}
				return nil
			}
			at := filepath.Dir(p)
			if own && e.Name() == ModFile {
				roots = append(roots, at)
			}
			if !e.Type().IsRegular() || filepath.Ext(p) != ".ergo" {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			f := byDir[at]
			if f == nil {
				f = &folder{dir: at}
				byDir[at], folders = f, append(folders, f)
			}
			f.text += string(data)
			f.native = f.native || strings.Contains(string(data), "extern c")
			return nil
		})
	}
	names := func(text string) bool {
		return slices.ContainsFunc(folders, func(f *folder) bool { return strings.Contains(f.text, text) })
	}
	top := abs
	for d := abs; ; d = filepath.Dir(d) {
		if holds(d, ModFile) {
			top = d
			break
		}
		if d == filepath.Dir(d) {
			break
		}
	}
	scan(top, true)
	asks := slices.ContainsFunc(roots, func(root string) bool { return holds(root, GoModFile) })
	for _, f := range folders {
		if f.native && below(f.dir, abs) {
			return true
		}
		asks = asks || f.native
	}
	if !asks {
		return false
	}
	for _, root := range roots {
		l := newLoader(hostFS{}, gobind.Platform{}, root, moduleCache())
		if found, err := l.findModule(root); err != nil || !found {
			continue
		}
		modules[l.root] = l.module
		if l.goMod != nil {
			programs = append(programs, l)
		}
	}
	for changed := true; changed; {
		changed = false
		for _, l := range programs {
			for _, r := range l.goMod.require {
				if !names(r.path) {
					continue
				}
				if root := l.nativeOnlyModuleDir(r); root != "" && modules[root] == "" {
					modules[root], changed = r.path, true
					scan(root, false)
				}
			}
		}
	}
	// Name each native folder once: those whose text holds the name join.
	for i := slices.IndexFunc(folders, func(f *folder) bool { return f.native }); i >= 0; i = slices.IndexFunc(folders, func(f *folder) bool { return f.native }) {
		n := folders[i]
		if below(n.dir, abs) {
			return true
		}
		folders = slices.Delete(folders, i, i+1)
		root := ""
		for r := range modules {
			if below(n.dir, r) && len(r) > len(root) {
				root = r
			}
		}
		if root == "" {
			continue
		}
		path := modules[root]
		if rel, err := filepath.Rel(root, n.dir); err == nil && rel != "." {
			path += "/" + filepath.ToSlash(rel)
		}
		for _, f := range folders {
			f.native = f.native || strings.Contains(f.text, path)
		}
	}
	return false
}

// nativeOnlyModuleDir is the folder of the Ergo module r requires, "" for
// one that is not there or holds no ergo.mod. The copy is not checked
// against go.sum: its text decides only whether the walk is asked.
func (l *loader) nativeOnlyModuleDir(r goRequire) string {
	ergo := func(dir string) string {
		if _, err := l.fsys.Stat(filepath.Join(dir, ModFile)); err != nil {
			return ""
		}
		return dir
	}
	dir, path, version, replaced := l.replacement(r.path, r.version)
	if dir != "" {
		return ergo(dir)
	}
	if l.modCache == "" {
		return ""
	}
	cached := func(path, version string) string {
		return ergo(filepath.Join(l.modCache, escapeModulePath(path)+"@"+escapeModulePath(version)))
	}
	if replaced {
		return cached(path, version)
	}
	// A Go module ends here: the module graph is read for an Ergo one only.
	at := cached(r.path, r.version)
	if at == "" {
		return ""
	}
	if g := l.graph(); g.err == "" && g.selected[r.path] != r.version {
		return cached(r.path, g.selected[r.path])
	}
	return at
}
