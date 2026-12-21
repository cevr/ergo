package stage0front

// The loader (196b U3): how source on disk becomes a program of packages.
//
//   - A file named ergo.mod marks the module root. Its one line,
//     `module NAME`, names the module; NAME is an import path whose first
//     element is not a std package path or prelude (Q1).
//   - A package is a folder: every *.ergo file directly in it, in byte
//     order of the names; a name that starts with `.` or `_` is ignored.
//     Subfolders are other packages (Q2).
//   - A local package is imported by the module name and its folder path
//     from the module root (`import app/lib`). A std path always names std.
//     A program with no ergo.mod above it imports std only.
//   - An import cycle is S108 at the import that closes it, found before
//     anything is checked (Q4).
//   - Each package is checked once, in import dependency order, through
//     the loader's Importer; a package whose dependency has diagnostics is
//     not checked, as the go command does.
//   - Every diagnostic names its file relative to the module root (Q10).
//
// Prior art: Go's go.mod `module` path and its folder packages; Gleam's
// gleam.toml names the project and a module path is its file path under
// src/. Both refuse import cycles.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/cevr/ergo/internal/ergoversion"
	"github.com/cevr/ergo/internal/gobind"
	"github.com/cevr/ergo/internal/report"
	sourcefile "github.com/cevr/ergo/internal/source"
	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/fingerprint"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0/testplan"
	"github.com/cevr/ergo/std/gostd"
)

// ModFile is the file that marks a module root (196b Q1).
const ModFile = "ergo.mod"

// The shipped prelude has no importable directory for the in-place
// evaluator. Every other bundled test root can use the evaluator first.
var shippedNativeOnly = testplan.NativeRoot{Path: stdlib.PreludePath, Required: true}

// StdTestPlan supplies the bundled roots to the test driver, not its
// verdict policy. The driver runs the native-only roots unconditionally.
func StdTestPlan() (inPlace []string, nativeOnly []testplan.NativeRoot) {
	return stdlib.Packages(), []testplan.NativeRoot{shippedNativeOnly}
}

// stdTestSource resolves the bundled source selected by a native test.
// The prelude is a checked root even though no import may name it.
func stdTestSource(importPath string) (*check.Package, map[string]string, testplan.NativeRoot, error) {
	if importPath == shippedNativeOnly.Path {
		return check.PreludePackage(), stdlib.Prelude(), shippedNativeOnly, nil
	}
	sources, ok := stdlib.Package(importPath)
	if !ok {
		return nil, nil, testplan.NativeRoot{}, fmt.Errorf("sketchfront: %s is no std package", importPath)
	}
	pkg, err := check.Std.Import(importPath)
	return pkg, sources, testplan.NativeRoot{Path: importPath}, err
}

// FS is the file system the loader reads. Production reads the host's
// (CheckDir); a test can list a directory's entries in another order.
type FS interface {
	// ReadDir lists a directory's entries, in any order.
	ReadDir(dir string) ([]fs.DirEntry, error)
	// ReadFile reads a regular file.
	ReadFile(name string) ([]byte, error)
	// Stat describes a file, following links.
	Stat(name string) (fs.FileInfo, error)
	// Lstat describes a file, not following a link.
	Lstat(name string) (fs.FileInfo, error)
}

// hostFS is the host file system. A source is read only when it is a
// regular file, before and after it is opened (internal/source).
type hostFS struct{}

func (hostFS) ReadDir(dir string) ([]fs.DirEntry, error) { return os.ReadDir(dir) }
func (hostFS) ReadFile(name string) ([]byte, error) {
	data, err := sourcefile.ReadRegularFile(name, 0)
	if err == nil {
		stage.Add(stage.FilesRead, 1)
		stage.Add(stage.BytesRead, int64(len(data)))
	}
	return data, err
}
func (hostFS) Stat(name string) (fs.FileInfo, error)  { return os.Stat(name) }
func (hostFS) Lstat(name string) (fs.FileInfo, error) { return os.Lstat(name) }

// loadedFile is one source file of a loaded package.
type loadedFile struct {
	// rel is the slash-separated path relative to the module root: the
	// File of its diagnostics.
	rel string
	// abs is the admitted absolute path, which the build key names.
	abs  string
	text string
	// syntax is nil when the file does not parse.
	syntax *syntax.File
}

// localImport is the first import of a local package in a package, by
// file order then source order.
type localImport struct {
	path string
	file int
	spec *syntax.ImportSpec
}

// loadedPackage is one package folder of the program.
type loadedPackage struct {
	path    string // the import path
	dir     string // absolute
	files   []loadedFile
	imports []localImport
	pkg     *check.Package
	// mod is the required module that holds the package (modules.go); nil
	// for a package of the program's own module.
	mod    *depModule
	assets map[string][]byte // build-time embed inputs, by package-relative path
	// goUses are the package's uses of Go, in source order: `import go
	// "P"` and `extern go T` (modules.go, trustGo); read for a required
	// module's package only.
	goUses []string
	// broken is a package with diagnostics, or one that imports such a
	// package: it is not checked, and nothing it reaches is built.
	broken          bool
	isAsset         bool
	importOwner     *loadedPackage
	resolvedImports map[string]string
	assetMeta       *assetMeta
	assetRecord     *check.MapperRecord
}

// program is the loaded program of a directory: the root package and the
// local packages it reaches, in import dependency order.
type program struct {
	root    *loadedPackage
	imports []*loadedPackage
	// texts holds the text of every file a diagnostic can name, by its
	// path relative to the module root, ergo.mod included.
	texts map[string]string
	// goModule is the Go requirements of go.mod and go.sum (gomod.go), and
	// bindings the module bindings the check read, by Go import path.
	goModule lower.GoModule
	bindings map[string]string
	// module and modRoot are the module's name and folder; module is ""
	// with no ergo.mod.
	module, modRoot string
	// dir is the module root, or the root package's folder with no
	// ergo.mod: the directory the emitted source names are relative to.
	dir string
	// platform is the GOOS/GOARCH the bindings were read for.
	platform gobind.Platform
	// trust are the modules whose Go the root's ergo.mod trusts.
	trust []string
	// rootCheck retains the checked loader so CheckRootOverlay can re-check
	// only the root package with an in-memory file edit without reloading
	// imports or module files.
	rootCheck *loader
	// stdOverrides holds overlaid stdlib file texts when checked through an overlayFS.
	stdOverrides map[string]map[string]string
	// checked is the folder the program was checked from: a mutant
	// schemata build checks it again with one file replaced (schemata.go).
	checked string
}

// loader reads and checks one program.
type loader struct {
	// sharedDiags are the diagnostics a shared load keeps (checkShared,
	// CheckTree), by package; nil refuses the load at the first one.
	sharedDiags map[*loadedPackage][]report.Diagnostic
	fsys        FS
	platform    gobind.Platform
	// experiments are the Go experiments of the target (goExperiments):
	// with platform, they choose the module Go files go build compiles
	// (buildsFor). The check cache sees a flip through the digest of
	// those files (goBodies); the warm key holds them (WarmKey).
	experiments []string
	root        string // the module root, or the root package's folder
	module      string // the module name; empty with no ergo.mod
	// trust are the required modules whose Go the root's ergo.mod trusts.
	trust []string
	maps  []mapRule
	pkgs  map[string]*loadedPackage
	// missing holds the reason of each local import path with no package.
	missing map[string]string
	state   map[*loadedPackage]int
	order   []*loadedPackage
	diags   []report.Diagnostic
	texts   map[string]string
	gobind  *check.GoBindings
	// parsed, when set, is the session whose parsed files a loader with
	// no cache of its own reads and keeps (CheckSession.DiscoverPackages).
	parsed *CheckCache
	// goMod is the go.mod beside ergo.mod, nil with none; goSum its go.sum.
	goMod *goMod
	goSum string
	// goModule is go.mod merged with the runtime's directives (gomod.go).
	goModule lower.GoModule
	// bindings are the module bindings read, by Go import path, and stale
	// the reason each one does not match go.mod (gomod.go).
	bindings map[string]string
	stale    map[string]string
	// goBodies are the module Go packages read (GoPackage), by import
	// path: a digest of the names and bytes of the files go build
	// compiles for the target, "" when there are none. The check cache
	// keeps them with a checked package, so an edit of a body checks it
	// again.
	goBodies map[string]string
	// modCache is Go's module cache folder, "" when none is known;
	// modules is the build list, read on the first import of another
	// module; deps the required modules read, by path (modules.go).
	modCache string
	modules  *moduleGraph
	deps     map[string]*depModule
	// localOnly reads the program's own module and no other: a recursive
	// command orders the module's packages and reads no dependency.
	localOnly bool
	// segments are the packages of required modules the check may take
	// from the snapshot, or write to it, by segment key (moduleSegments).
	segments map[*loadedPackage]string
	// opts are the checker modes of every local package (clauses.go).
	opts check.Options
	// cache, when set, holds earlier checks to take packages from, and fps
	// the fingerprints of the packages checked or taken so far (CheckCache).
	cache *CheckCache
	fps   map[string]fingerprint.Package
	// noMain checks every package by its import path: no package is the
	// program's main (CheckGoModule: Go imports each).
	noMain bool
	// stdImp overrides stdlib imports when fsys is an overlayFS mutating a
	// file under std/.
	stdImp       *check.StdOverlay
	stdOverrides map[string]map[string]string
	checking     *loadedPackage
}

// StdOverride exposes the loader's stdlib overlay importer to the checker.
func (l *loader) StdOverride() *check.StdOverlay { return l.stdImp }

// newLoader is a loader of the package folder dir, an absolute path, that
// reads required modules from the module cache folder modCache.
func newLoader(fsys FS, platform gobind.Platform, dir, modCache string) *loader {
	var stdImp *check.StdOverlay
	var stdOverrides map[string]map[string]string
	if ov, ok := fsys.(overlayFS); ok {
		if mods := ov.stdOverrides(); len(mods) > 0 {
			stdImp = check.StdOverlayImporter(mods)
			stdOverrides = mods
		}
	}
	return &loader{fsys: fsys, platform: platform, experiments: goExperiments(), root: dir, modCache: modCache, pkgs: map[string]*loadedPackage{}, missing: map[string]string{},
		state: map[*loadedPackage]int{}, texts: map[string]string{}, deps: map[string]*depModule{}, stdImp: stdImp, stdOverrides: stdOverrides}
}

// GoBindings makes the loader a check.GoImporter: the program's packages
// share one set of Go packages, so a host type has one identity.
func (l *loader) GoBindings() *check.GoBindings {
	if l.cache != nil && l.cache.live {
		// A session's checks share one set per module: a package the
		// session reuses holds the Go type identities the set made, and
		// the loader checking the next folder must see the same ones.
		return l.cache.goBindings(l)
	}
	if l.gobind == nil {
		l.gobind = check.NewGoBindings(l.goBinding)
		l.gobind.Stale = func(path string) string { return l.stale[path] }
	}
	return l.gobind
}

// goBinding is the binding of the Go package path: Go's standard library's
// (embedded; a std path always names std), else the module's own,
// committed at ergo.bind/<path>/<last element>.ergo under the module root
// (owner q37; docs/spec/interop.md). A binding read is an input of the
// analysis, so it is part of Text and of the build key. A module binding
// whose stamp does not match go.mod is stale (gomod.go): the checker
// reports it at the import.
func (l *loader) goBinding(path string) (string, bool) {
	src, rel, ok := l.readBinding(path)
	if !ok {
		return "", false
	}
	if rel == "" {
		// Std's bindings are embedded: no file of the program.
		return src, true
	}
	l.texts[rel] = src
	if l.bindings == nil {
		l.bindings, l.stale = map[string]string{}, map[string]string{}
	}
	l.bindings[path] = src
	l.noteStale(path, src)
	return src, true
}

// noteStale records why the binding src of path does not match this
// loader's go.mod, if it does not: the checker reports a stale import at
// the import.
func (l *loader) noteStale(path, src string) {
	if l.stale == nil {
		l.stale = map[string]string{}
	}
	if why := staleBinding(l.goMod, path, src); why != "" {
		l.stale[path] = why
	} else if why := bindingPlatform(path, src, l.platform); why != "" {
		l.stale[path] = why
	}
}

// readBinding is goBinding without the recording: the binding source of a
// Go import path, and the binding's file when it is the module's ("" for
// std's embedded bindings). peekBinding asks whether it changed.
func (l *loader) readBinding(path string) (src, rel string, ok bool) {
	if src, ok := gostd.Binding(path); ok {
		return src, "", true
	}
	if l.module == "" || check.GoImportPathError(path) != "" || strings.Contains(path, "..") {
		return "", "", false
	}
	rel = bindingFile(path)
	data, err := l.fsys.ReadFile(filepath.Join(l.root, filepath.FromSlash(rel)))
	if err != nil {
		return "", "", false
	}
	return string(data), rel, true
}

// peekBinding is the binding source of path, read without recording it as
// an input of this loader: the session's Go binding set asks whether a
// binding it already read still has the text it read.
func (l *loader) peekBinding(path string) (string, bool) {
	src, _, ok := l.readBinding(path)
	return src, ok
}

// claimStale records why a binding the session's set already read does not
// match this loader's go.mod, without adding the binding to the program's
// texts or inputs: the checker reports a stale import at the import, in
// every folder, as a fresh check does.
func (l *loader) claimStale(path string) {
	src, rel, ok := l.readBinding(path)
	if !ok || rel == "" {
		return
	}
	l.noteStale(path, src)
}

const (
	unvisited = iota
	visiting
	visited
)

// CheckDir reads the package in the folder dir, an absolute path, and the
// local packages it imports, and checks them. An error is a failure to
// read the program, not a diagnostic: a folder with no .ergo file, or an
// unreadable file.
func CheckDir(dir string) (Analysis, error) {
	return checkDir(hostFS{}, dir)
}

// CheckDirForPlatform checks the package and its imports against the stated
// GOOS/GOARCH. A module binding must name that exact platform in its header;
// the check reads committed source only and runs no Go tool.
func CheckDirForPlatform(dir string, platform gobind.Platform) (Analysis, error) {
	return checkDirForPlatform(hostFS{}, dir, platform)
}

// CheckDirFS is CheckDirForPlatform reading through fsys, such as a warm
// request's Recorder.
func CheckDirFS(fsys FS, dir string, platform gobind.Platform) (Analysis, error) {
	return checkDirForPlatform(fsys, dir, platform)
}

func checkDir(fsys FS, dir string) (Analysis, error) {
	return checkDirForPlatform(fsys, dir, gobind.Platform{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH})
}

func checkDirForPlatform(fsys FS, dir string, platform gobind.Platform) (Analysis, error) {
	return checkDirIn(fsys, dir, platform, moduleCache())
}

// checkDirIn checks the package in dir with required modules read from the
// module cache folder modCache.
func checkDirIn(fsys FS, dir string, platform gobind.Platform, modCache string) (Analysis, error) {
	return checkDirFull(fsys, dir, platform, modCache, check.Options{}, nil)
}

// checkDirWith checks the package in dir in the checker modes opts
// (clauses.go).
func checkDirWith(fsys FS, dir string, platform gobind.Platform, opts check.Options) (Analysis, error) {
	return checkDirFull(fsys, dir, platform, moduleCache(), opts, nil)
}

func hostPlatform() gobind.Platform {
	return gobind.Platform{GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

// checkDirCached checks the program at dir, taking packages from cache when
// it is not nil (CheckCache). It checks in the default modes only: the
// cache's key does not hold check.Options. A shared session that checks in
// other modes uses checkDirSession.
func checkDirCached(fsys FS, dir string, platform gobind.Platform, cache *CheckCache) (Analysis, error) {
	return checkDirFull(fsys, dir, platform, moduleCache(), check.Options{}, cache)
}

// checkDirSession checks the program at dir in the checker modes opts,
// taking packages from the shared session's cache when it is not nil
// (CheckSession). The session holds its lock for the whole load, so one
// check never runs beside another.
func checkDirSession(fsys FS, dir string, platform gobind.Platform, opts check.Options, cache *CheckCache) (Analysis, error) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	return checkDirFull(fsys, dir, platform, moduleCache(), opts, cache)
}

func checkDirFull(fsys FS, dir string, platform gobind.Platform, modCache string, opts check.Options, cache *CheckCache) (Analysis, error) {
	if !filepath.IsAbs(dir) {
		return Analysis{}, fmt.Errorf("sketchfront: the package folder %s is not absolute", dir)
	}
	dir = filepath.Clean(dir)
	l := newLoader(fsys, platform, dir, modCache)
	if opts.MapperCache == nil {
		opts.MapperCache, opts.MapperBuildID = defaultMapperCache()
	}
	l.opts = opts
	l.cache = cache
	l.fps = map[string]fingerprint.Package{}
	work.loads.Add(1)
	found, err := l.findModule(dir)
	if err != nil {
		return Analysis{}, err
	}
	rootPath := "main"
	if found && l.module != "" {
		rootPath = l.module
		if rel, _ := filepath.Rel(l.root, dir); rel != "." {
			rootPath += "/" + filepath.ToSlash(rel)
		}
	}
	if !found || l.module != "" {
		root, err := l.read(rootPath, dir, nil)
		if err != nil {
			return Analysis{}, err
		}
		if root == nil {
			return Analysis{}, fmt.Errorf("%s: %s", dir, l.missing[rootPath])
		}
		if err := l.visit(root, nil); err != nil {
			return Analysis{}, err
		}
		if d := l.dependencyPin(); d != nil {
			l.diags = []report.Diagnostic{*d}
		}
		if len(l.diags) == 0 {
			l.segments = l.moduleSegments()
			prepareStd(slices.Collect(maps.Values(l.segments)))
			l.checkAll()
		}
	}
	prepareStd(nil)
	p := &program{texts: l.texts, bindings: l.bindings, dir: l.root, platform: platform, rootCheck: l, stdOverrides: l.stdOverrides, checked: dir}
	if found {
		p.module, p.modRoot, p.trust = l.module, l.root, l.trust
	}
	if l.goMod != nil {
		// An Ergo module's requirement stays in the emitted go.mod: go
		// build keeps a requirement no Go import names, as go.mod does.
		p.goModule = l.goModule
	}
	if len(l.order) > 0 {
		p.root = l.order[len(l.order)-1]
		p.imports = l.order[:len(l.order)-1]
	}
	a := Analysis{Diagnostics: l.diags, program: p}
	if p.root != nil && !p.root.broken && len(l.diags) == 0 {
		a.pkg = p.root.pkg
	}
	return a, nil
}

// findModule finds the nearest ergo.mod at or above dir and reads the
// module name. A malformed ergo.mod is a diagnostic in it, and the module
// name stays empty.
func (l *loader) findModule(dir string) (bool, error) {
	for d := dir; ; {
		name := filepath.Join(d, ModFile)
		info, err := l.fsys.Stat(name)
		switch {
		case err == nil && info.Mode().IsRegular():
			data, err := l.fsys.ReadFile(name)
			if err != nil {
				return false, err
			}
			l.root = d
			text := string(data)
			l.texts[ModFile] = text
			mf, diagnostic := parseModule(text)
			if diagnostic == nil {
				// A refused ergo line is read as a malformed ergo.mod: the
				// module is not read at all.
				diagnostic = pinProblem(binaryVersion(), ModFile, text, mf)
			}
			if diagnostic != nil {
				diagnostic.File = ModFile
				l.diags = append(l.diags, *diagnostic)
				return true, nil
			}
			l.module, l.trust, l.maps = mf.module, mf.trust, mf.maps
			l.readGoModule()
			return true, nil
		case err == nil:
			return false, fmt.Errorf("%s is not a regular file", name)
		case !errors.Is(err, fs.ErrNotExist):
			return false, err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return false, nil
		}
		d = parent
	}
}

// modFile is what an ergo.mod says.
type modFile struct {
	// module is the module name; trust the trusted module paths in their
	// order.
	module string
	trust  []string
	maps   []mapRule
	// ergo is the version of the `ergo VERSION` line, "" with none, and
	// ergoAt its line and ergoCol the column of VERSION.
	ergo            string
	ergoAt, ergoCol int
}

// parseModule reads an ergo.mod: blank lines, one line `module NAME`, at
// most one line `ergo VERSION`, the lowest ergo that may build the module
// (grammar.md, Source files 1, Which ergo), and lines `trust go MODULE`,
// each naming a required module whose Go code (import go, extern go) the
// module's programs admit (grammar.md, Source files 1, Trusted Go), and
// lines `link c LIB static PATH` and `link c LIB shared SONAME [darwin
// INSTALLNAME]` (interop.md, Linking), which only the native route reads:
// stage 0 refuses a malformed one as the self-hosted driver does
// (loadCLinkLineProblem) and keeps none.
func parseModule(text string) (modFile, *report.Diagnostic) {
	const shape = "ergo.mod holds the line module NAME, at most one line ergo VERSION and lines trust go MODULE, and nothing else"
	lines := lineStarts(text)
	module, at := "", -1
	var trust []string
	var mf modFile
	for i, start := range lines {
		end := len(text)
		if i+1 < len(lines) {
			end = lines[i+1] - 1
		}
		line := text[start:end]
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		switch {
		case len(fields) == 2 && fields[0] == "module" && at < 0:
			module, at = fields[1], i
		case len(fields) == 3 && fields[0] == "trust" && fields[1] == "go":
			col := strings.LastIndex(line, fields[2]) + 1
			if slices.Contains(trust, fields[2]) {
				return modFile{}, modDiagnostic(text, lines, i+1, col, fmt.Sprintf("ergo.mod trusts the Go of module %s twice", fields[2]))
			}
			if reason := modulePathProblem(fields[2]); reason != "" {
				return modFile{}, modDiagnostic(text, lines, i+1, col, reason)
			}
			trust = append(trust, fields[2])
			continue
		case len(fields) == 2 && fields[0] == "ergo":
			col := strings.LastIndex(line, fields[1]) + 1
			if mf.ergo != "" {
				return modFile{}, modDiagnostic(text, lines, i+1, 1, fmt.Sprintf("ergo.mod names the ergo it needs twice (line %d and line %d); keep one ergo line", mf.ergoAt, i+1))
			}
			if reason := ergoversion.Valid(fields[1]); reason != "" || strings.Contains(fields[1], "+") {
				if reason == "" {
					reason = "it carries build metadata, which names no version of its own"
				}
				return modFile{}, modDiagnostic(text, lines, i+1, col, fmt.Sprintf("the ergo line's %s is not a version of ergo: %s; write a tag (v1.2.3) or a pseudo-version (v0.0.0-20261117152120-c501620891c0), as ergo version prints it", fields[1], reason))
			}
			mf.ergo, mf.ergoAt, mf.ergoCol = fields[1], i+1, col
			continue
		case fields[0] == "link":
			// The native route's line; the Go route links no C, so the line
			// is checked as the self-hosted driver checks it and dropped.
			if message := loadCLinkLineProblem(fields); message != "" {
				return modFile{}, modDiagnostic(text, lines, i+1, 1, message)
			}
			continue
		case len(fields) >= 1 && fields[0] == "map":
			rule, diag := parseMapRule(line, text, lines, i+1, fields)
			if diag != nil {
				return modFile{}, diag
			}
			for _, existing := range mf.maps {
				if existing.pattern == rule.pattern {
					return modFile{}, modDiagnostic(text, lines, i+1, rule.col, fmt.Sprintf("ergo.mod maps pattern %s twice", rule.pattern))
				}
			}
			mf.maps = append(mf.maps, rule)
			continue
		default:
			return modFile{}, modDiagnostic(text, lines, i+1, 1, shape)
		}
		col := strings.Index(line, module) + 1
		if reason := modulePathProblem(module); reason != "" {
			return modFile{}, modDiagnostic(text, lines, i+1, col, reason)
		}
	}
	if at < 0 {
		return modFile{}, modDiagnostic(text, lines, 1, 1, "ergo.mod names no module: it holds the line module NAME")
	}
	mf.module, mf.trust = module, trust
	return mf, nil
}

// binaryVersion is the version of this ergo; a test sets it.
var binaryVersion = ergoversion.Current

// develNotice says once per process that a devel ergo does not compare
// ergo lines.
var develNotice = sync.OnceFunc(func() {
	fmt.Fprintf(os.Stderr, "ergo: this ergo is a %s build, which has no version, so it does not compare the ergo lines of ergo.mod files\n", ergoversion.Devel)
})

// pinProblem is the diagnostic that refuses a module whose ergo line asks
// for an ergo newer than binary, in the file file whose text is text, or
// nil when binary may build it: binary is at least the line by semantic
// version order (Go's go line and Gleam's gleam key are minimums too). A
// devel binary accepts every line and says so once on stderr.
func pinProblem(binary, file, text string, mf modFile) *report.Diagnostic {
	if mf.ergo == "" {
		return nil
	}
	if binary == ergoversion.Devel {
		develNotice()
		return nil
	}
	if compareVersions(binary, mf.ergo) >= 0 {
		return nil
	}
	d := modDiagnostic(text, lineStarts(text), mf.ergoAt, mf.ergoCol, fmt.Sprintf("%s needs ergo %s or newer, and this ergo is %s; install it: %s", file, mf.ergo, binary, ergoversion.InstallCommand(mf.ergo)))
	d.File = file
	return d
}

// loadCLinkLineProblem is why the words of an ergo.mod line starting
// `link` are not a link c line, "" when they are one: the message of
// compiler/driver's ParseCLinkLine for the same words, word for word.
func loadCLinkLineProblem(words []string) string {
	const shape = "link expects: link c LIB static PATH or link c LIB shared SONAME [darwin INSTALLNAME]"
	if len(words) < 5 || words[1] != "c" {
		return shape
	}
	name := words[2]
	for i, r := range name {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
			return "invalid link c library name: " + name
		}
	}
	switch kind := words[3]; kind {
	case "static":
		if len(words) != 5 {
			return shape
		}
		raw := words[4]
		cleaned := filepath.ToSlash(filepath.Clean(raw))
		if strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
			return "invalid link c static path \"" + raw + "\": must be a relative path inside the module"
		}
	case "shared":
		if len(words) != 5 && !(len(words) == 7 && words[5] == "darwin") {
			return shape
		}
		if soname := words[4]; strings.Contains(soname, "\\") {
			return "invalid link c shared soname \"" + soname + "\""
		}
	default:
		return "link c expects static or shared, found \"" + kind + "\""
	}
	return ""
}

func modDiagnostic(text string, lines []int, line, col int, message string) *report.Diagnostic {
	return &report.Diagnostic{Code: check.CodeType, Message: message, Span: span(text, lines, line, col)}
}

// modulePathProblem is why a module name is not a module path: an import
// path (grammar.md, Literals: nonempty elements of letters, digits, `_`
// and `-`, each starting with a letter or `_`, separated by `/` or `.`)
// whose first element is not a std package path or prelude, so a local
// package never shadows std.
func modulePathProblem(module string) string {
	for _, element := range strings.FieldsFunc(module, func(r rune) bool { return r == '/' || r == '.' }) {
		for i, r := range element {
			if !(r == '_' || unicode.IsLetter(r) || i > 0 && (unicode.IsDigit(r) || r == '-')) {
				return fmt.Sprintf("the module path %s is not an import path: each element starts with a letter or _ and holds letters, digits, _ and -", module)
			}
		}
	}
	if strings.HasPrefix(module, "/") || strings.HasSuffix(module, "/") || strings.HasPrefix(module, ".") || strings.HasSuffix(module, ".") ||
		strings.Contains(module, "//") || strings.Contains(module, "..") || strings.Contains(module, "./") || strings.Contains(module, "/.") {
		return fmt.Sprintf("the module path %s is not an import path: its elements are not empty", module)
	}
	first, _, _ := strings.Cut(module, "/")
	if _, isStd := stdlib.Package(first); isStd || first == stdlib.PreludePath {
		return fmt.Sprintf("the module path %s starts with the std package %s, which a std import always names; choose another module name", module, first)
	}
	return ""
}

// stdModule is the module path std/ergo.mod names.
const stdModule = "github.com/cevr/ergo/std"

// stdFolder is the std import path ("maps", "ui/kit") of path, a package
// of the std module, so a std folder checks under the one identity it has
// when it is imported; ok is false outside the std module.
func (l *loader) stdFolder(path string) (string, bool) {
	if l.module != stdModule {
		return "", false
	}
	rel, ok := strings.CutPrefix(path, stdModule+"/")
	return rel, ok && rel != ""
}

// local is the folder of an import path inside the module, if it names
// one.
func (l *loader) local(path string) (string, bool) {
	if l.module == "" {
		return "", false
	}
	if path == l.module {
		return l.root, true
	}
	rel, ok := strings.CutPrefix(path, l.module+"/")
	if !ok {
		return "", false
	}
	for _, element := range strings.Split(rel, "/") {
		if element == "" || element == "." || element == ".." || strings.ContainsAny(element, `\`) {
			return "", false
		}
	}
	return filepath.Join(l.root, filepath.FromSlash(rel)), true
}

// nestedModule is why the folder dir is not in the module mod (nil for the
// program's own): a folder below the module root, dir itself or one above
// it, that holds its own ergo.mod ends the module there, as a nested go.mod
// ends a Go module (go.dev/ref/mod). Its packages are imported by that
// module's path, through a requirement (modules.go). It is empty for a
// folder of the module.
func (l *loader) nestedModule(dir string, mod *depModule) string {
	root, name := l.root, l.module
	if mod != nil {
		root, name = mod.dir, mod.name
	}
	for d := dir; d != root && strings.HasPrefix(d, root+string(filepath.Separator)); d = filepath.Dir(d) {
		file := filepath.Join(d, ModFile)
		info, err := l.fsys.Stat(file)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		rel := l.relIn(mod, d)
		if data, err := l.fsys.ReadFile(file); err == nil {
			if mf, problem := parseModule(string(data)); problem == nil {
				return fmt.Sprintf("the folder %s is module %s (%s/%s); import its packages by that module's path, which %s requires", rel, mf.module, rel, ModFile, GoModFile)
			}
		}
		return fmt.Sprintf("the folder %s holds its own %s, so it is not in module %s", rel, ModFile, name)
	}
	return ""
}

// read reads the package folder dir as the package path: its .ergo files
// in byte order of their names, each parsed and named, and its local
// imports. A folder with no .ergo file is no package: nil, and the reason
// is recorded for the importer.
func (l *loader) read(path, dir string, mod *depModule) (*loadedPackage, error) {
	if p, ok := l.pkgs[path]; ok {
		return p, nil
	}
	relDir := l.relIn(mod, dir)
	entries, err := l.fsys.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		module := l.module
		if mod != nil {
			module = mod.name
			relDir = strings.TrimPrefix(relDir, mod.name+"/")
		}
		l.missing[path] = fmt.Sprintf("no folder %s in module %s", relDir, module)
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".ergo") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		l.missing[path] = fmt.Sprintf("the folder %s holds no .ergo file", relDir)
		return nil, nil
	}
	// The listing's order is the host's; the package's is the names'.
	slices.Sort(names)
	p := &loadedPackage{path: path, dir: dir, mod: mod}
	l.pkgs[path] = p
	seen := map[string]bool{}
	// The files are read first, then parsed together, each on a task of
	// its own (syntax.ParseFiles); the results are taken in name order.
	// A file this run's session already parsed at this text is not parsed
	// again: a later folder's check that reaches it reads the tree the
	// first parse left (CheckCache.parsed). Only a live session shares its
	// trees: a cache's segment form (CheckCache without live) names each
	// package's syntax nodes by identity across segments and releases a
	// replaced segment, so its packages keep their own trees (adopt); a
	// check with no session parses its files. A session's package
	// discovery reads them too (loader.parsed).
	shared := l.parsed
	if c := l.cache; c != nil && c.live {
		shared = c
	}
	files := make([]loadedFile, len(names))
	parsed := make([]*syntax.File, len(names))
	errs := make([]error, len(names))
	var missAt []int
	var missTexts []string
	for i, name := range names {
		abs := filepath.Join(dir, name)
		data, err := l.fsys.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		files[i] = loadedFile{rel: l.relIn(mod, abs), abs: abs, text: string(data)}
		if shared != nil {
			if e, ok := shared.parsedSource(files[i].abs, files[i].text); ok {
				parsed[i], errs[i] = e.file, e.err
				continue
			}
		}
		missAt = append(missAt, i)
		missTexts = append(missTexts, files[i].text)
	}
	if len(missTexts) > 0 {
		missParsed, missErrs := syntax.ParseFiles(missTexts)
		for j, i := range missAt {
			parsed[i], errs[i] = missParsed[j], missErrs[j]
			stage.Add(stage.FilesParsed, 1)
			stage.Add(stage.BytesParsed, int64(len(files[i].text)))
			if shared != nil {
				shared.keepParsedSource(files[i].abs, files[i].text, parsed[i], errs[i])
			}
		}
	}
	for i, name := range names {
		f := files[i]
		l.texts[f.rel] = f.text
		tree, err := parsed[i], errs[i]
		if err != nil {
			d := syntaxDiagnostic(err)
			d.File = f.rel
			l.diags = append(l.diags, d)
			p.broken = true
		} else {
			tree.Name = name
			f.syntax = tree
			if mod != nil {
				l.trustGo(p, f, tree)
			}
			for _, spec := range importSpecs(tree) {
				// Every import of a module's package but std's is the
				// loader's: its own module's, or a required module's.
				target := importPath(spec)
				if target != "" && (l.module != "" || syntax.IsRelativeAssetPath(target)) && !isStdPath(target) && !seen[target] {
					seen[target] = true
					p.imports = append(p.imports, localImport{path: target, file: i, spec: spec})
				}
			}
		}
		p.files = append(p.files, f)
	}
	return p, nil
}

// relIn is a path of module mod as diagnostics name it, slash-separated:
// relative to the program's module root for nil, else mod's name
// (path@version) and the path below its root.
func (l *loader) relIn(mod *depModule, name string) string {
	root := l.root
	if mod != nil {
		root = mod.dir
	}
	rel, err := filepath.Rel(root, name)
	if err != nil {
		return filepath.ToSlash(name)
	}
	if mod == nil {
		return filepath.ToSlash(rel)
	}
	if rel == "." {
		return mod.name
	}
	return mod.name + "/" + filepath.ToSlash(rel)
}

// importSpecs are a file's import specs, in source order.
func importSpecs(f *syntax.File) []*syntax.ImportSpec {
	var out []*syntax.ImportSpec
	for _, d := range f.Decls {
		if d, ok := d.(*syntax.ImportDecl); ok {
			for _, s := range d.Specs {
				if s.Path != nil && s.Kind != syntax.ImportGo {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// importPath is the path an import spec names; "" for a malformed one,
// which the checker reports.
func importPath(s *syntax.ImportSpec) string {
	if s.Path.Kind == syntax.PATH {
		return s.Path.Value
	}
	p, err := strconv.Unquote(s.Path.Value)
	if err != nil {
		return ""
	}
	return p
}

// visit reads the local packages p imports, depth first, and appends p to
// the dependency order after them. An import of a package on the stack
// closes a cycle: S108 at that import.
func (l *loader) visit(p *loadedPackage, stack []*loadedPackage) error {
	l.state[p] = visiting
	stack = append(stack, p)
	for _, imp := range p.imports {
		if handled, err := l.visitAssetImport(p, imp, stack); err != nil {
			return err
		} else if handled {
			continue
		}
		if _, done := l.pkgs[imp.path]; !done {
			if _, failed := l.missing[imp.path]; failed {
				continue
			}
		}
		dir, mod, reason := l.locate(imp.path)
		if reason == "" {
			reason = l.nestedModule(dir, mod)
		}
		if reason != "" {
			l.missing[imp.path] = reason
			continue
		}
		q, err := l.read(imp.path, dir, mod)
		if err != nil {
			return err
		}
		if q == nil {
			continue
		}
		switch l.state[q] {
		case visiting:
			l.cycle(p, imp, q, stack)
		case unvisited:
			if err := l.visit(q, stack); err != nil {
				return err
			}
		}
	}
	l.state[p] = visited
	l.order = append(l.order, p)
	return nil
}

// cycle reports the import imp of p that closes a cycle back to q.
func (l *loader) cycle(p *loadedPackage, imp localImport, q *loadedPackage, stack []*loadedPackage) {
	start := slices.Index(stack, q)
	var names []string
	for _, s := range stack[start:] {
		names = append(names, s.path)
	}
	names = append(names, q.path)
	owner := p
	if owner.importOwner != nil && len(owner.files) == 0 {
		owner = owner.importOwner
	}
	f := owner.files[imp.file]
	line, col := f.syntax.Position(imp.spec.Path.Pos())
	l.diags = append(l.diags, report.Diagnostic{
		Code:    check.CodeType,
		File:    f.rel,
		Message: "import cycle: " + strings.Join(names, " imports "),
		Span:    span(f.text, lineStarts(f.text), line, col),
	})
	p.broken = true
}

// checkedHook, when set (tests only: import_mutation_test.go,
// cross_refs_test.go), sees each package right after its check, before
// the next package is checked, and the importer its check used.
var checkedHook func(imp check.Importer, path string, pkg *check.Package)

// checkAll checks each package once, in dependency order. A package that
// imports a broken package is broken and not checked.
//
// The packages of required modules that a snapshot may hold (segments) go
// first: each is decoded from the installed snapshot, or checked from
// source, and those checked from source are written to the snapshot before
// any package of the program's own module is checked, so the snapshot
// holds std and module packages only (stdcache.go). They import no package
// of the program's module, so dependency order holds; diagnostics keep
// the order of l.order.
func (l *loader) checkAll() {
	ds := map[*loadedPackage][]check.Diagnostic{}
	var written []*loadedPackage
	for _, p := range l.order {
		if _, ok := l.segments[p]; ok && l.checkPackage(p, false, ds) {
			written = append(written, p)
		}
	}
	l.writeSegments(written, ds)
	for i, p := range l.order {
		if p.isAsset {
			l.checkAssetPackage(p)
			if !p.broken && p.pkg != nil && l.cache != nil {
				l.fingerprintAfter(p, p.path, p.pkg.Files())
				if ckey, cacheable := l.cache.key(l, p, p.path, checkMode(l.opts, l.cache.legacyOn())); cacheable {
					l.cache.store(l, p, ckey, p.pkg, nil)
				}
			}
			continue
		}
		if _, ok := l.segments[p]; !ok {
			l.checkPackage(p, i == len(l.order)-1 && !l.noMain, ds)
		}
		for _, d := range ds[p] {
			l.diags = append(l.diags, report.Diagnostic{
				Code:    d.Code,
				File:    p.files[d.File].rel,
				Message: d.Message,
				Span:    report.Span{Offset: d.Offset, Length: d.Length, Line: d.Line, Column: d.Column},
				Fix:     reportFix(d.Fix),
			})
		}
	}
}

// checkPackage checks p, the program's main package when main is set, or
// takes it from the installed snapshot, and records its diagnostics in ds.
// It reports whether p was checked from source with the module importer,
// which a snapshot may then hold.
func (l *loader) checkPackage(p *loadedPackage, main bool, ds map[*loadedPackage][]check.Diagnostic) bool {
	prevChecking := l.checking
	l.checking = p
	defer func() { l.checking = prevChecking }()
	for _, imp := range p.imports {
		if q := l.pkgs[l.resolvedImportPath(p, imp.path)]; q != nil && q.broken {
			p.broken = true
		}
	}
	if p.broken {
		return false
	}
	var imp check.Importer = l
	key, segment := l.segments[p]
	if segment {
		if pkg, ok := check.InstalledPackage(key); ok && adopt(p, pkg) {
			stdCache.mu.Lock()
			stdCache.taken++
			stdCache.mu.Unlock()
			return false
		}
		imp = check.ModuleImporter(l)
	}
	files := make([]*syntax.File, len(p.files))
	for k, f := range p.files {
		files[k] = f.syntax
	}
	path := p.path
	if main {
		path = "main" // the root package is the program's main package
		if std, ok := l.stdFolder(p.path); ok {
			path = std // a folder of the std module is its std package
		}
	}
	probe := l.cache != nil && l.cache.legacyOn()
	var ckey, probeKey, plainKey, plainProbeKey string
	cacheable := false
	if l.cache != nil && !segment {
		ckey, cacheable = l.cache.key(l, p, path, checkMode(l.opts, probe))
		if cacheable && !probe {
			// A clean probe check (the implements pass, with the old
			// rule's recorder) is a check without it too: probing only
			// adds work.
			probeKey, _ = l.cache.key(l, p, path, checkMode(l.opts, true))
		}
		if cacheable && l.opts.Infer {
			// A clean check in the plain mode is the clause writer's:
			// a clean package has no site a clause would write
			// (plainMode), so its inferred clauses are empty.
			plainKey, _ = l.cache.key(l, p, path, plainMode(l.opts, probe))
			if !probe {
				plainProbeKey, _ = l.cache.key(l, p, path, plainMode(l.opts, true))
			}
		}
	}
	take := func(pkg *check.Package, pairs []legacyPair) bool {
		// The checked package holds its own syntax trees: the lowering
		// and the evaluator read those. A package whose files are not
		// these files, by name, is checked from source instead.
		if !adopt(p, pkg) {
			return false
		}
		stage.Add(stage.PackagesReused, 1)
		l.fingerprintAfter(p, path, pkg.Files())
		if l.cache.legacy != nil && l.cache.legacy.active() {
			for _, rec := range pairs {
				l.cache.legacy.record(rec.p, rec.sitePkg)
			}
		}
		if hook := checkedHook; hook != nil {
			hook(l, path, pkg) // the census sees a reused package too
		}
		return true
	}
	if cacheable {
		if pkg, pairs, ok := l.cache.reuse(l, p, ckey); ok && take(pkg, pairs) {
			l.cache.store(l, p, ckey, pkg, pairs)
			return false
		}
		if probeKey != "" {
			// A probe check records the old rule's pairs, so only it
			// answers a probe request; a plain request takes a clean
			// probe result.
			if pkg, pairs, ok := l.cache.reuse(l, p, probeKey); ok && take(pkg, pairs) {
				l.cache.store(l, p, ckey, pkg, pairs)
				return false
			}
		}
		if plainKey != "" {
			if pkg, pairs, ok := l.cache.reuse(l, p, plainKey); ok && take(pkg, pairs) {
				return false
			}
		}
		if plainProbeKey != "" {
			if pkg, pairs, ok := l.cache.reuse(l, p, plainProbeKey); ok && take(pkg, pairs) {
				return false
			}
		}
	}
	var pairs []legacyPair
	restore := func() {}
	if probe {
		// The session keeps the pairs this check records, so a later
		// pass that takes the result reports them as this check did.
		// Recording only runs while a hook is set (ergo fix's implements
		// pass): a later pass would pay the old rule's probes for pairs
		// no one reads.
		restore = check.RecordLegacyWithSite(func(pr check.LegacyPair, sitePkg string) {
			pairs = append(pairs, legacyPair{pr, sitePkg})
			l.cache.legacy.record(pr, sitePkg)
		})
	}
	pkg, found := check.CheckTestOptions(path, files, imp, l.testOf(p), l.opts)
	restore()
	stage.Add(stage.PackagesChecked, 1)
	for _, f := range files {
		stage.Add(stage.DeclsChecked, int64(len(f.Decls)))
	}
	p.pkg = pkg
	if checkedHook != nil {
		checkedHook(l, path, pkg)
	}
	ds[p] = found
	if len(found) > 0 {
		p.broken = true
	}
	if l.cache != nil {
		l.fingerprintAfter(p, path, files)
		if cacheable && !p.broken {
			l.cache.store(l, p, ckey, pkg, pairs)
		}
	}
	return segment
}

// adopt makes the decoded package pkg p's checked package, and p's syntax
// pkg's, file by file name: the checker's result names the nodes of the
// files it checked. A package whose files do not match is checked from
// source.
func adopt(p *loadedPackage, pkg *check.Package) bool {
	decoded := map[string]*syntax.File{}
	for _, f := range pkg.SourceFiles() {
		decoded[f.Name] = f
	}
	if len(decoded) != len(p.files) {
		return false
	}
	for _, f := range p.files {
		if f.syntax == nil || decoded[f.syntax.Name] == nil {
			return false
		}
	}
	for k := range p.files {
		p.files[k].syntax = decoded[p.files[k].syntax.Name]
	}
	p.pkg = pkg
	return true
}

// moduleSegments are the packages of required modules whose checked
// package a snapshot may hold, each by its segment key (NP5): a package of
// a module read from the module cache, whose copy matched go.sum's hash,
// that uses no Go (a use reads the root's ergo.bind and trust lines) and
// is no test package, and whose imports of other packages are segments
// too. The key names the package and its module's version and hash. The
// snapshot is named by every key of the program (moduleSnapshotKey), so a
// package's imports are those of the program that wrote it.
func (l *loader) moduleSegments() map[*loadedPackage]string {
	out := map[*loadedPackage]string{}
	for _, p := range l.order {
		if p.mod == nil || p.mod.sum == "" || len(p.goUses) > 0 || p.broken {
			continue
		}
		if _, test := check.TestedPath(p.path); test {
			continue
		}
		ok := true
		for _, imp := range p.imports {
			_, isSegment := out[l.pkgs[imp.path]]
			ok = ok && isSegment
		}
		if ok {
			out[p] = check.ModuleSegment(p.path, p.mod.name+" "+p.mod.sum)
		}
	}
	return out
}

// writeSegments writes the snapshot of std and the module packages the
// check took from source (checked), when every one checked clean, embeds
// no file and declares no derive, as do the segments it imports; one that
// does not is left out with every package that imports it.
func (l *loader) writeSegments(checked []*loadedPackage, ds map[*loadedPackage][]check.Diagnostic) {
	if len(checked) == 0 {
		return
	}
	held := map[*loadedPackage]bool{}
	var pkgs []*check.Package
	var keys []string
	for _, p := range l.order {
		key, segment := l.segments[p]
		if !segment || p.broken || p.pkg == nil || len(ds[p]) > 0 || len(p.assets) > 0 || !p.pkg.Derive.Empty() {
			continue
		}
		ok := true
		for _, imp := range p.imports {
			ok = ok && held[l.pkgs[imp.path]]
		}
		if ok {
			held[p] = true
			pkgs = append(pkgs, p.pkg)
			keys = append(keys, key)
		}
	}
	if slices.ContainsFunc(checked, func(p *loadedPackage) bool { return held[p] }) {
		writeModuleSnapshot(slices.Collect(maps.Values(l.segments)), pkgs, keys)
	}
}

// testOf is the checked package p tests (check.TestedPath of p's import
// path, read the same whether p is the root or an import), or nil.
func (l *loader) testOf(p *loadedPackage) *check.Package {
	base, ok := check.TestedPath(p.path)
	if !ok {
		return nil
	}
	under, err := l.Import(base)
	if err != nil {
		return nil
	}
	return under
}

// shippedImport is the package at path when the compiler ships it (std),
// and whether it does: a shipped path resolves to the embedded package
// first, so no module package shadows it. The loader and the law ledger's
// pruning (ledgerSource) find a package by its path through it.
func shippedImport(path string) (*check.Package, bool, error) {
	if _, isStd := stdlib.Package(path); !isStd {
		return nil, false, nil
	}
	p, err := check.Std.Import(path)
	return p, true, err
}

// isStdPath reports whether path names std, which every module imports
// and no module may shadow.
func isStdPath(path string) bool {
	_, ok := stdlib.Package(path)
	return ok || path == stdlib.PreludePath
}

// TrustsGo is the loader's check.GoTrust for the packages it checks with
// itself as the importer, the root module's (a required module's package
// is checked through check.ModuleImporter, which trusts no runtime
// binding): the root trusts its own module's Go when ergo.mod has the line
// `trust go NAME` for its own name, the one trust line (orchestrator
// ruling 2026-11-14; docs/spec/interop.md, Trusted Go).
func (l *loader) TrustsGo() (string, bool) {
	return l.module, l.module != "" && slices.Contains(l.trust, l.module)
}

// Import is the loader's check.Importer: std, then the checked local
// packages; any other path is refused with its reason.
func (l *loader) Import(path string) (*check.Package, error) {
	if l.checking != nil {
		path = l.resolvedImportPath(l.checking, path)
	}
	if l.stdImp != nil && isStdPath(path) {
		return l.stdImp.Import(path)
	}
	if p, shipped, err := shippedImport(path); shipped {
		return p, err
	}
	if p := l.pkgs[path]; p != nil && p.pkg != nil {
		return p.pkg, nil
	}
	if reason, ok := l.missing[path]; ok {
		return nil, &check.ImportError{Path: path, Reason: reason}
	}
	if l.module == "" {
		return nil, &check.ImportError{Path: path, Reason: "no " + ModFile + " above the program's folder declares a module, so the program imports std only"}
	}
	return nil, &check.ImportError{Path: path, Reason: fmt.Sprintf("it is not std and not in module %s, and the program reads no package of that path", l.module)}
}

// Text is the analysed text: the source of a program of one file, or for
// a program read from a folder a canonical encoding of every file it read
// (each relative path and text, length-prefixed, by path), so its revision
// identifies the program's sources.
func (a Analysis) Text() string {
	if a.program == nil {
		return a.source
	}
	return ProgramText(a.program.texts)
}

// ProgramText is the text of a program read from a folder whose files
// (Files) are texts: its revision is report.Revision of it.
func ProgramText(texts map[string]string) string {
	var b strings.Builder
	for _, name := range sortedNames(texts) {
		fmt.Fprintf(&b, "%d:%s%d:", len(name), name, len(texts[name]))
		b.WriteString(texts[name])
	}
	return b.String()
}

// Files is the text of every file a diagnostic of a program read from a
// folder can name, by its path relative to the module root; nil for a
// program of one file.
func (a Analysis) Files() map[string]string {
	if a.program == nil {
		return nil
	}
	return a.program.texts
}

// RootPackage is the checked root package of a program read from a folder: its
// absolute folder, its package and its parsed files (each with its Name
// and Src). ok is false for a program of one file, and for a root that was
// not checked (a file that does not parse, or a broken import).
func (a Analysis) RootPackage() (dir string, pkg *check.Package, files []*syntax.File, ok bool) {
	if a.program == nil || a.program.root == nil || a.program.root.pkg == nil {
		return "", nil, nil, false
	}
	r := a.program.root
	for _, f := range r.files {
		files = append(files, f.syntax)
	}
	return r.dir, r.pkg, files, true
}

func sortedNames(m map[string]string) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// unit is the lowering's input of a program read from a folder: the root
// package and every local package it reaches.
func (p *program) unit() lower.Unit {
	u := packageUnit(p.root)
	for _, q := range p.imports {
		u.Imports = append(u.Imports, packageUnit(q))
	}
	u.Go = p.goModule
	u.Root = p.dir
	return u
}

func packageUnit(p *loadedPackage) lower.Unit {
	u := lower.Unit{Package: p.pkg}
	if p.pkg != nil && len(p.pkg.Files()) > len(p.files) {
		bySyntax := make(map[*syntax.File]loadedFile, len(p.files))
		for _, f := range p.files {
			bySyntax[f.syntax] = f
		}
		dir := p.dir
		if dir == "" {
			dir = "/ergo-derive"
		}
		pkgFiles := p.pkg.Files()
		u.Files = append(u.Files, pkgFiles...)
		for _, gf := range pkgFiles {
			if lf, ok := bySyntax[gf]; ok {
				u.Sources = append(u.Sources, lower.Source{Path: lf.abs, Text: lf.text})
			} else {
				u.Sources = append(u.Sources, lower.Source{Path: filepath.Join(dir, gf.Name), Text: gf.Src})
			}
		}
		return u
	}
	for _, f := range p.files {
		u.Files = append(u.Files, f.syntax)
		u.Sources = append(u.Sources, lower.Source{Path: f.abs, Text: f.text})
	}
	return u
}

// dependencies summarise the local packages of the program for the build
// key, each by the digest of its files' admitted paths and bytes, as std
// packages are summarised.
func (p *program) dependencies() []build.Dependency {
	var out []build.Dependency
	if len(p.root.assets) > 0 {
		files := map[string]string{}
		for name, data := range p.root.assets {
			files[filepath.Join(p.root.dir, filepath.FromSlash(name))] = string(data)
		}
		out = append(out, sourceDependency(p.root.path+" assets", files))
	}
	for _, q := range p.imports {
		files := map[string]string{}
		for _, f := range q.files {
			files[f.abs] = f.text
		}
		for name, data := range q.assets {
			files[filepath.Join(q.dir, filepath.FromSlash(name))] = string(data)
		}
		if q.isAsset && q.assetMeta != nil {
			files[q.assetMeta.absPath] = string(q.assetMeta.bytes)
			for _, comp := range q.assetMeta.companions {
				files["companion:"+comp.Path] = string(comp.Bytes)
			}
		}
		out = append(out, sourceDependency(q.path, files))
	}
	// The emitted go.mod and go.sum come from go.mod and go.sum, and the
	// lowering of a Go call from its module binding: an edit of either
	// builds again (IG7).
	m := p.goModule
	if len(m.Require)+len(m.Replace) > 0 || m.Sum != "" {
		out = append(out, sourceDependency("go module", map[string]string{
			GoModFile: string(m.GoModFile()),
			GoSumFile: m.Sum,
		}))
	}
	for path, src := range p.bindings {
		out = append(out, sourceDependency("go "+path, map[string]string{bindingFile(path): src}))
	}
	// A required module's packages are among the imports above, keyed by
	// their admitted paths (the copy's folder names the module and its
	// version) and bytes, which are what its go.sum hash is a hash of.
	return out
}

// file is the loaded file at an admitted path.
func (p *program) file(abs string) (loadedFile, bool) {
	for _, q := range append([]*loadedPackage{p.root}, p.imports...) {
		for _, f := range q.files {
			if f.abs == abs {
				return f, true
			}
		}
	}
	return loadedFile{}, false
}
