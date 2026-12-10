package stage0front

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/check/snapshot"
	"github.com/cevr/ergo/internal/stage0/fingerprint"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// CheckCache holds the checked packages of a process's earlier checks, so
// a later check takes a package as it was instead of checking it again
// (compile-speed/cs5b.md §6; plan §5.3, the early cutoff). A package is
// taken when its files' bytes, its environment and the interface
// fingerprints of its imports are what they were: its check would be the
// same. Its export segment is then decoded against the current check of
// its imports, whose objects it names by object path (snapshot.UserExport),
// so an importer is reused while an import it reaches is checked again
// with an unchanged interface.
//
// The cache lives in one process (tests, and the coming ergo serve): the
// segments name std's objects as this process holds them. Persisting it
// across processes is the next step (the installed std snapshot's ids).
//
// Decided: the key holds the files' bytes, not their token text (the
// source fingerprint), by correctness: a decoded package's syntax trees
// carry their positions, so a comment edit checks its own package again,
// and its importers stop at its unchanged interface. Reverse when
// positions move to a side table (plan §5.3).
type CheckCache struct {
	mu      sync.Mutex
	u       *snapshot.UserExport
	entries map[string]cacheEntry // by key
	// legacy, when non-nil, is the old rule's pair recorder of a shared
	// session (CheckSession): each check's pairs are kept with its entry
	// and reported, as the check reported them, when the entry is reused
	// (ergo fix).
	legacy *legacyHook
	// live keeps checked packages as they are instead of writing
	// segments (CheckSession): the session's checks are in this process,
	// so a package is handed back, not exported and decoded.
	live bool
	// gobind holds one Go package set for each module the session checks
	// (goBindings): a reused package's signatures hold the Go types that
	// set made, and the loader checking the next folder must see the same
	// identities, or the checker refuses one type as another.
	gobind map[string]*goBindingSet
	// generation names the std the entries were checked against: an
	// entry made before std was checked again (a --std respell) is not
	// taken after (Reset).
	generation uint64
}

// parsedFile is what syntax.ParseFiles returned for one file's text: its
// tree, or the parse error.
type parsedFile struct {
	text string
	file *syntax.File
	err  error
}

// parsedFiles keeps each source file's decoded syntax, by absolute path
// and text, for the life of the process: every loader reads it, whether it
// is a check through a session's cache or a package discovery with no
// cache, so a file is parsed once while its text is unchanged (ergo fix:
// a folder's check, and each discovery the run makes, reads the trees the
// first parse left instead of parsing the same files again). A rewritten
// text is another text, so a check of an edited file parses it; an entry
// per path, so a long-lived process holds the tree of the text it last
// parsed, not one per version.
//
// The cache holds at most parsedSourceLimit bytes of source text and drops
// the trees kept earliest when a new text would exceed it: a process that
// reads many folders (a test suite, a server over time) does not keep every
// tree it ever parsed. A dropped file is parsed again, which is only work;
// the limit is above the whole repository's source (41 MB at this change),
// so a command there parses each file once.
var parsedFiles = struct {
	mu    sync.Mutex
	m     map[string]parsedFile
	order []string // the paths in the order kept; a re-inserted path repeats
	bytes int64    // the text bytes the entries hold
}{}

// parsedSourceLimit is the source text the parsed-file cache holds, in
// bytes.
const parsedSourceLimit = 64 << 20

// parsedSource returns the tree or parse error this process read for the
// file at abs when its text was what it is now.
func parsedSource(abs, text string) (parsedFile, bool) {
	parsedFiles.mu.Lock()
	defer parsedFiles.mu.Unlock()
	e, ok := parsedFiles.m[abs]
	if !ok || e.text != text {
		return parsedFile{}, false
	}
	return e, true
}

// keepParsedSource records what syntax.ParseFiles returned for the file at
// abs whose text it parsed. The tree is the checker's to rewrite (the
// harness and provider-Map rewrites of internal/stage0/check), and a later
// check meets the rewritten program as the checker would have made it:
// those rewrites are the checker's own second check, and it meets a tree
// they made again as it meets a cached tree (harness.go, mapprovider.go).
func keepParsedSource(abs, text string, file *syntax.File, err error) {
	parsedFiles.mu.Lock()
	defer parsedFiles.mu.Unlock()
	if parsedFiles.m == nil {
		parsedFiles.m = map[string]parsedFile{}
	}
	if old, ok := parsedFiles.m[abs]; ok {
		parsedFiles.bytes -= int64(len(old.text))
	}
	parsedFiles.m[abs] = parsedFile{text: text, file: file, err: err}
	parsedFiles.bytes += int64(len(text))
	parsedFiles.order = append(parsedFiles.order, abs)
	for parsedFiles.bytes > parsedSourceLimit && len(parsedFiles.order) > 0 {
		key := parsedFiles.order[0]
		parsedFiles.order = parsedFiles.order[1:]
		if e, ok := parsedFiles.m[key]; ok {
			parsedFiles.bytes -= int64(len(e.text))
			delete(parsedFiles.m, key)
		}
	}
	// A path re-inserted many times (an edited file checked again) leaves
	// stale entries in order: drop them when they outnumber the trees.
	if len(parsedFiles.order) > 4*len(parsedFiles.m)+1024 {
		parsedFiles.order = parsedFiles.order[:0]
		for path := range parsedFiles.m {
			parsedFiles.order = append(parsedFiles.order, path)
		}
	}
}

// resetParsedSourceForTest drops every parsed file, so the next check
// parses its sources: a test that compares a check of a cached tree with a
// check of a fresh parse (cachedtree_test.go) starts the second from no tree
// at all.
func resetParsedSourceForTest() {
	parsedFiles.mu.Lock()
	parsedFiles.m = nil
	parsedFiles.order = nil
	parsedFiles.bytes = 0
	parsedFiles.mu.Unlock()
}

// Reset drops every entry: the caller checked std again from other
// sources, so no earlier result holds. The parsed files stay: each is
// keyed by its path and text, and a rewritten text is not taken.
func (c *CheckCache) Reset() {
	c.mu.Lock()
	c.u, c.entries, c.gobind = nil, map[string]cacheEntry{}, nil
	c.generation++
	c.mu.Unlock()
}

// legacyHook holds the recorder of the old rule's pairs that one
// CheckSession reports to while it is set (ergo fix's implements pass).
type legacyHook struct {
	mu sync.Mutex
	fn func(p check.LegacyPair, sitePkg string)
}

// set replaces the hook, or clears it when f is nil.
func (h *legacyHook) set(f func(p check.LegacyPair, sitePkg string)) {
	h.mu.Lock()
	h.fn = f
	h.mu.Unlock()
}

// active reports whether a hook is set.
func (h *legacyHook) active() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.fn != nil
}

// legacyOn reports whether a check now runs with the old rule's recorder
// (ergo fix's implements pass): such a check is another mode
// (sessionMode, checkMode).
func (c *CheckCache) legacyOn() bool {
	return c.legacy != nil && c.legacy.active()
}

// goBindingSet is one module's Go packages in a session, with the
// binding texts the set read.
type goBindingSet struct {
	mu    sync.Mutex
	l     *loader
	stamp map[string]string
	set   *check.GoBindings
}

// goBindings is the session's Go package set for l's module: one load of
// each Go package for the session's life, so a host type has one identity
// in every loader the session runs, as it has within one check. A set is
// per module root, since a module's bindings live under its root.
//
// The caller holds the cache lock (checkDirSession), so a session's checks
// run one at a time and the set's reads go through the loader now being
// checked. A set is remade when a binding it read no longer has that text
// (the session premise is that a Go package does not change during a fix
// run; this keeps a changed one from mixing identities).
func (c *CheckCache) goBindings(l *loader) *check.GoBindings {
	if c.gobind == nil {
		c.gobind = map[string]*goBindingSet{}
	}
	key := l.module + "\x00" + l.root
	e := c.gobind[key]
	if e == nil || !e.unchanged(l) {
		e = &goBindingSet{stamp: map[string]string{}}
		e.set = check.NewGoBindings(func(path string) (string, bool) {
			e.mu.Lock()
			cur := e.l
			e.mu.Unlock()
			src, ok := cur.goBinding(path)
			if ok {
				e.mu.Lock()
				e.stamp[path] = src
				e.mu.Unlock()
			}
			return src, ok
		})
		c.gobind[key] = e
	}
	e.mu.Lock()
	e.l = l
	stamp := make(map[string]string, len(e.stamp))
	for path, src := range e.stamp {
		stamp[path] = src
	}
	e.mu.Unlock()
	for path := range stamp {
		l.claimStale(path)
	}
	e.set.Stale = func(path string) string { return l.stale[path] }
	return e.set
}

// unchanged reports whether every binding the set read still has its text
// under the module root.
func (e *goBindingSet) unchanged(l *loader) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for path, src := range e.stamp {
		if now, ok := l.peekBinding(path); !ok || now != src {
			return false
		}
	}
	return true
}

// record reports a pair to the hook, when one is set.
func (h *legacyHook) record(p check.LegacyPair, sitePkg string) {
	h.mu.Lock()
	f := h.fn
	h.mu.Unlock()
	if f != nil {
		f(p, sitePkg)
	}
}

// legacyPair is one pair the old rule admitted, with the import path of
// the package whose text held its site, as the check that recorded it
// passed them to check.RecordLegacyWithSite.
type legacyPair struct {
	p       check.LegacyPair
	sitePkg string
}

// cacheEntry is one package's last clean check.
type cacheEntry struct {
	seg int // its segment in u
	// bindings are the module bindings the program had read when the
	// package was checked, by Go import path, with their text: a superset
	// of the ones the check read, so an edit of one checks it again.
	bindings map[string]string
	// goBodies are the module Go packages the program had read, by
	// import path, with the digest of their built files (loader.goBodies),
	// a superset as bindings are: an edit of a body checks it again.
	goBodies map[string]string
	files    int
	// pairs are the old rule's pairs this check recorded, in order, with
	// the package whose text held each site (legacy, CheckSession).
	pairs []legacyPair
	// pkg is the checked package itself, kept by a live cache
	// (CheckSession): a session checks in this process and hands the
	// package back whole, where a segment cache decodes it.
	pkg *check.Package
}

// NewCheckCache returns an empty cache.
func NewCheckCache() *CheckCache { return &CheckCache{entries: map[string]cacheEntry{}} }

// CheckSession is one command's shared check (ergo fix): every package a
// pass checks is kept in one CheckCache, so a later pass that checks the
// same folder with the same texts and the same check options takes it
// instead of checking again, and the old rule's pairs each check
// recorded are reported as it reported them when the result is taken.
// A package is identified by its folder, its files' bytes, the
// environment, its imports' interfaces, the check options and the role
// it is checked in (a program root is checked as main, an import under
// its path): a result is reused while those are equal.
type CheckSession struct {
	c  *CheckCache
	mu sync.Mutex
	// dirs are whole results by folder and mode: a pass that checks the
	// same folder again with the same texts reads this instead of
	// loading and parsing the program again.
	dirs map[string]sessionResult
}

// sessionResult is one folder's whole check.
type sessionResult struct {
	a     Analysis
	texts map[string]string // absolute file → the text its check read
	clean bool              // it has no diagnostics
}

// NewCheckSession returns an empty session.
func NewCheckSession() *CheckSession {
	return &CheckSession{
		c:    &CheckCache{entries: map[string]cacheEntry{}, legacy: &legacyHook{}, live: true},
		dirs: map[string]sessionResult{},
	}
}

// sessionMode is the part of a folder's identity the check options
// decide: the clause writer changes a check's diagnostics and clauses.
// probe is set while the old rule's recorder is installed (ergo fix's
// implements pass): recording a pair runs the old rule's probe, which
// does type work a check without it does not, so a package at its type
// budget can be refused only with the recorder on (type budget, D16).
// The two are different checks, and only a clean probe check answers a
// plain one.
func sessionMode(opts check.Options, probe bool) string {
	return fmt.Sprintf("infer=%t place=%t probe=%t", opts.Infer, opts.PlaceLaws, probe)
}

// sessionKey names one folder's result.
func sessionKey(dir, mode string) string { return dir + "\x00" + mode }

// analysisTexts is the text of every file an Analysis read, by absolute
// path.
func analysisTexts(a Analysis) map[string]string {
	if a.program == nil {
		return nil
	}
	paths := a.SourcePaths()
	out := make(map[string]string, len(paths))
	for rel, abs := range paths {
		if text, ok := a.program.texts[rel]; ok {
			out[abs] = text
		}
	}
	return out
}

// lookup returns the folder's whole result kept under dir and mode.
func (s *CheckSession) lookup(dir, mode string) (sessionResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.dirs[sessionKey(dir, mode)]
	return e, ok
}

// matches reports whether e was made from contents (an overlay), or,
// when contents is nil, from the files now on disk.
func (e sessionResult) matches(contents map[string]string) bool {
	if e.texts == nil {
		return false
	}
	if contents == nil {
		return sameDiskFiles(e.texts)
	}
	if len(contents) < len(e.texts) {
		return false
	}
	for abs, text := range e.texts {
		if contents[abs] != text {
			return false
		}
	}
	return true
}

// take returns the folder's whole result when it was made from the same
// texts.
func (s *CheckSession) take(dir, mode string, contents map[string]string) (Analysis, bool) {
	e, ok := s.lookup(dir, mode)
	if !ok {
		return Analysis{}, false
	}
	if !e.matches(contents) {
		return Analysis{}, false
	}
	return e.a, true
}

// takeCleanPlain returns the folder's clean result in the plain mode: a
// clean check is the clause writer's too (plainMode), and a clean probe
// check is a plain check's result too, since probing only adds work.
func (s *CheckSession) takeCleanPlain(dir string, opts check.Options, contents map[string]string) (Analysis, bool) {
	opts.Infer = false
	for _, probe := range []bool{false, true} {
		mode := sessionMode(opts, probe)
		e, ok := s.lookup(dir, mode)
		if !ok {
			continue
		}
		if !e.clean {
			continue
		}
		if !e.matches(contents) {
			continue
		}
		return e.a, true
	}
	return Analysis{}, false
}

// sameDiskFiles reports whether the files a check read are still the
// files on disk, with the folders' file lists unchanged.
func sameDiskFiles(texts map[string]string) bool {
	for abs, text := range texts {
		data, err := os.ReadFile(abs)
		if err != nil || string(data) != text {
			return false
		}
	}
	byDir := map[string][]string{}
	for abs := range texts {
		dir := filepath.Dir(abs)
		byDir[dir] = append(byDir[dir], filepath.Base(abs))
	}
	for dir, names := range byDir {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		var now []string
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".ergo") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			now = append(now, name)
		}
		slices.Sort(names)
		slices.Sort(now)
		if !slices.Equal(names, now) {
			return false
		}
	}
	return true
}

// put keeps the folder's whole result.
func (s *CheckSession) put(dir, mode string, a Analysis) {
	texts := analysisTexts(a)
	if texts == nil {
		return
	}
	s.mu.Lock()
	s.dirs[sessionKey(dir, mode)] = sessionResult{a: a, texts: texts, clean: len(a.Diagnostics) == 0}
	s.mu.Unlock()
}

// RecordLegacy sets the recorder of the old rule's pairs for the checks
// this session runs and the results it takes, until restore is called.
// A taken result reports the pairs its check recorded. It is for ergo
// fix only, and not safe for concurrent checks.
func (s *CheckSession) RecordLegacy(f func(p check.LegacyPair, sitePkg string)) (restore func()) {
	s.c.legacy.set(f)
	return func() { s.c.legacy.set(nil) }
}

// Reset drops every result the session holds: the caller checked std again
// from other sources (ergo fix --std rewrote it), so no earlier result
// holds.
func (s *CheckSession) Reset() {
	s.c.Reset()
	s.mu.Lock()
	s.dirs = map[string]sessionResult{}
	s.mu.Unlock()
}

// CheckDir checks the package in the folder dir, and the local packages
// it imports, through the session: a folder whose files are what its
// earlier check read is taken, not loaded again.
func (s *CheckSession) CheckDir(dir string) (Analysis, error) {
	return s.CheckDirOptions(dir, nil, check.Options{})
}

// CheckDirOptions checks the package in the folder dir in the checker
// modes opts selects, with contents replacing the text of existing files
// (absolute, clean keys), through the session; it is CheckDirOptions with
// the session's shared result. A folder whose check read the same texts is
// taken, not loaded again; a clean check in the plain mode answers the
// clause writer's (plainMode).
func (s *CheckSession) CheckDirOptions(dir string, contents map[string]string, opts check.Options) (Analysis, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Analysis{}, err
	}
	mode := sessionMode(opts, s.c.legacyOn())
	if a, ok := s.take(abs, mode, contents); ok {
		return a, nil
	}
	if opts.Infer {
		if a, ok := s.takeCleanPlain(abs, opts, contents); ok {
			return a, nil
		}
	}
	a, err := checkDirSession(overlayFS{contents: contents}, abs, hostPlatform(), opts, s.c)
	if err != nil {
		return a, err
	}
	s.put(abs, mode, a)
	return a, nil
}

// CheckDir is the package CheckDir with the cache: each package whose
// check would be the one cached is taken from it (stage counter
// PackagesReused) and the others are checked (PackagesChecked) and
// cached. The analysis equals CheckDir's.
func (c *CheckCache) CheckDir(dir string) (Analysis, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return checkDirCached(hostFS{}, dir, hostPlatform(), c)
}

// checkMode is the part of the cache key the checker's options decide:
// a package checked in another mode is another check (Options.Infer
// writes the package's inferred clauses). The mapper cache itself is a
// cache, not an input: its build id names its contents. probe is the old
// rule's recorder (sessionMode): a probe check is another check.
func checkMode(opts check.Options, probe bool) string {
	return fmt.Sprintf("infer=%t place=%t probe=%t build=%q", opts.Infer, opts.PlaceLaws, probe, opts.MapperBuildID)
}

// plainMode is checkMode with the clause writer off. A clean check in the
// plain mode is the check a clause-writer request would make: a clean
// package has no site a clause would write (the checker reports each as
// S101 or S102, or a hand-off as S108, under the plain mode), so it has
// no inferred clause.
func plainMode(opts check.Options, probe bool) string {
	opts.Infer = false
	return checkMode(opts, probe)
}

// stdIdentity names the std a check of this loader reads: std's one
// checked graph, or the overlay a respell of std passes in.
func (l *loader) stdIdentity() string {
	if len(l.stdOverrides) == 0 {
		return "std"
	}
	var b strings.Builder
	paths := make([]string, 0, len(l.stdOverrides))
	for path := range l.stdOverrides {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		names := make([]string, 0, len(l.stdOverrides[path]))
		for name := range l.stdOverrides[path] {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			fmt.Fprintf(&b, "%q %q %q\n", path, name, l.stdOverrides[path][name])
		}
	}
	return "std-overlay:" + fingerprint.Of(b.String())
}

// key is the cache key of p checked as checkPath in mode: its files'
// names and bytes, the environment, and the interface fingerprints of its
// imports. ok is false when an import has no interface (it was not
// clean).
func (c *CheckCache) key(l *loader, p *loadedPackage, checkPath, mode string) (string, bool) {
	parts := []string{"ergo-checkcache-1", p.path, checkPath, mode, l.environment(p), l.stdIdentity(), fmt.Sprint(c.generation)}
	for _, f := range p.files {
		parts = append(parts, f.rel, f.text)
	}
	imports := slices.Clone(p.imports)
	slices.SortFunc(imports, func(a, b localImport) int {
		switch {
		case a.path < b.path:
			return -1
		case a.path > b.path:
			return 1
		}
		return 0
	})
	for _, imp := range imports {
		fp, ok := l.fps[l.resolvedImportPath(p, imp.path)]
		if ok && c.live && fp.Implementation != "" {
			parts = append(parts, imp.path, fp.Implementation)
			continue
		}
		if ok && !c.live && fp.Interface != "" {
			parts = append(parts, imp.path, fp.Interface)
			continue
		}
		return "", false
	}
	return fingerprint.Of(parts...), true
}

// reuse returns the cached check of p under key, decoded against the
// current check of its imports, with the old rule's pairs its check
// recorded, or false.
func (c *CheckCache) reuse(l *loader, p *loadedPackage, key string) (*check.Package, []legacyPair, bool) {
	e, ok := c.entries[key]
	if !ok || e.files != len(p.files) {
		return nil, nil, false
	}
	if !c.live && c.u == nil {
		return nil, nil, false
	}
	for path, text := range e.bindings {
		if now, ok := l.goBinding(path); !ok || now != text {
			return nil, nil, false
		}
	}
	for path, digest := range e.goBodies {
		l.GoPackage(path)
		if l.goBodies[path] != digest {
			return nil, nil, false
		}
	}
	if c.live {
		// The package was checked in this process: hand it back as it
		// was, with its files' own syntax trees.
		if e.pkg == nil || len(e.pkg.SourceFiles()) != len(p.files) {
			return nil, nil, false
		}
		return e.pkg, e.pairs, true
	}
	c.u.SetImporter(l)
	pkg, err := c.u.DecodeSegment(e.seg, func(path string) *check.Package {
		if q := l.pkgs[l.resolvedImportPath(p, path)]; q != nil {
			return q.pkg
		}
		return nil
	}, l)
	if err != nil || pkg == nil || len(pkg.SourceFiles()) != len(p.files) {
		return nil, nil, false
	}
	return pkg, e.pairs, true
}

// store caches pkg, p's clean check, under key, and writes its segment so
// later packages of this check name its objects by path. A package the
// export cannot carry drops the export: the cache starts again empty.
func (c *CheckCache) store(l *loader, p *loadedPackage, key string, pkg *check.Package, pairs []legacyPair) {
	if c.live {
		c.entries[key] = cacheEntry{
			bindings: copyBindings(l.bindings),
			goBodies: copyBindings(l.goBodies),
			files:    len(p.files),
			pairs:    pairs,
			pkg:      pkg,
		}
		return
	}
	if c.u == nil {
		u, err := snapshot.NewUserExport(l)
		if err != nil {
			return
		}
		c.u = u
	}
	c.u.SetImporter(l)
	seg, err := c.u.Add(pkg)
	if err != nil {
		c.u, c.entries = nil, map[string]cacheEntry{}
		return
	}
	if old, ok := c.entries[key]; ok && old.seg != seg {
		c.u.Release(old.seg)
	}
	c.entries[key] = cacheEntry{seg: seg, bindings: copyBindings(l.bindings), goBodies: copyBindings(l.goBodies), files: len(p.files), pairs: pairs}
}

func copyBindings(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// environment is what the check of p reads besides its files and its
// imports: the module, the platform, go.mod and go.sum, and the assets p
// embeds (Analysis.Fingerprints without the bindings, which the cache
// compares by their text).
func (l *loader) environment(p *loadedPackage) string {
	s := fmt.Sprintf("module %q\nplatform %s/%s\ngo.mod %q\ngo.sum %q\n", l.module, l.platform.GOOS, l.platform.GOARCH, l.goModule.GoModFile(), l.goModule.Sum)
	names := make([]string, 0, len(p.assets))
	for name := range p.assets {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		s += fmt.Sprintf("asset %q %q\n", name, p.assets[name])
	}
	return s
}

// fingerprintAfter records p's fingerprints after its check or its reuse,
// for the keys of its importers.
func (l *loader) fingerprintAfter(p *loadedPackage, checkPath string, files []*syntax.File) {
	var imports []fingerprint.Package
	for _, imp := range p.imports {
		imports = append(imports, l.fps[l.resolvedImportPath(p, imp.path)])
	}
	if l.cache != nil && l.cache.live {
		// A live cache keys on the imports' implementation fingerprints:
		// an interface change is a source change, so a package whose
		// dependency changed is checked again. The type walk the
		// interface fingerprint needs is not done: it is only sound to
		// reuse a package whose dependency's interface did not change,
		// which the source implies.
		l.fps[p.path] = sourceFingerprint(p.path, checkPath, files, l.environment(p), imports)
		return
	}
	l.fps[p.path] = check.FingerprintOf(p.path, checkPath, files, p.pkg, p.pkg != nil && !p.broken, l.environment(p), imports)
}

// sourceFingerprint is the fingerprint of a package by its files' token
// text alone, with its imports' implementation fingerprints: the live
// cache's key input (fingerprintAfter).
func sourceFingerprint(path, checkPath string, files []*syntax.File, env string, imports []fingerprint.Package) fingerprint.Package {
	fp := fingerprint.Package{Path: path, Source: check.SourceFingerprint(checkPath, files, env)}
	if fp.Source == "" {
		return fp
	}
	parts := []string{"implementation", fp.Source}
	byPath := map[string]string{}
	for _, q := range imports {
		byPath[q.Path] = q.Implementation
	}
	names := make([]string, 0, len(byPath))
	for name := range byPath {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		parts = append(parts, name, byPath[name])
	}
	fp.Implementation = fingerprint.Of(parts...)
	return fp
}
