// Package fix is ergo fix: it rewrites source that an older rule of the
// language accepted into the spelling the language now requires, so a
// migration changes no verdict.
//
// It writes the declared implementations (audit CSX §4.10; types.md,
// Interface assignability 1): for every pair the old method-set rule
// admitted (a conversion, a constraint, a law provider, a release by the
// name Close), the clause `implements I` on the type, or the include
// `..I` in the operation type. The checker reports the pairs
// (check.RecordLegacy); this package locates each declaration in its
// source, spells the operation type as the declaring file sees it, and
// edits the text. A pair whose operation type the declaring package does
// not import is not written: it is reported, with its repair (import the
// operation type's package, or wrap the value in a record that implements
// it). The fix is idempotent: a declared pair is never reported again.
package fix

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0front"
)

// Options select what Run reads and writes.
type Options struct {
	// Paths are files and folders. A folder is walked: each module (a
	// folder with ergo.mod) is read package by package, and each other
	// .ergo file is read as a program of its own. Files under a gostd
	// folder (generated Go bindings) are never edited.
	Paths []string
	// StdRoot, when set, is the source folder of the embedded standard
	// library (std): every std package is checked, and
	// its pairs are written into its files there when StdRoot is under
	// one of Paths.
	StdRoot string
	// Write writes the edited files; else Run only reports (a dry run).
	Write bool
	// Go also reads the Ergo programs that Go files under Paths hold in
	// string literals (the compiler's tests and generators), each as a
	// program of its own, and edits the literals in place.
	Go bool
	// Session, when set, is the run's shared check (stage0front.
	// CheckSession): a package the run already checked with the same
	// texts and options is taken, not checked again. nil checks each
	// call alone.
	Session *stage0front.CheckSession
}

// Written is one clause or include the fix writes.
type Written struct {
	File string // the edited file
	Type string // the declaring type
	Text string // `implements I` or `..I`
	Site string // the old rule's readers that used the pair
}

// Unwritten is a pair the fix could not write, with why.
type Unwritten struct {
	Pair string `json:"pair"`
	Why  string `json:"why"`
}

// Report is what Run found and did.
type Report struct {
	Written   []Written
	Unwritten []Unwritten
	// Files are the edited files' new texts.
	Files map[string]string
}

type pairKey struct {
	pkg, typ, op string
	include      bool
	file         string // the program's file, for a program read alone
}

// ownKey is a type parameter the fix marks own: its package, its
// declaration's name, its name and offset, and the program's file or
// folder for a package main.
type ownKey struct {
	pkg, decl, name string
	at              int
	where           string
}

type pairRec struct {
	pair  check.LegacyPair
	sites []string
	// where is the folder of the type's package, or the one file of a
	// program read alone.
	where string
	alone bool
}

// Run checks every program of opts.Paths under the old rule, and writes or
// reports each pair it admitted that no clause declares.
func Run(opts Options) (Report, error) {
	rep := Report{Files: map[string]string{}}
	pairs := map[pairKey]*pairRec{}
	var order []pairKey
	var roots []string
	for _, p := range opts.Paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return rep, err
		}
		roots = append(roots, abs)
	}
	stdRoot := ""
	if opts.StdRoot != "" {
		abs, err := filepath.Abs(opts.StdRoot)
		if err != nil {
			return rep, err
		}
		stdRoot = abs
	}
	under := func(file string) bool {
		if strings.Contains(filepath.ToSlash(file), "/gostd/") {
			return false
		}
		for _, r := range roots {
			if file == r || strings.HasPrefix(file, r+string(filepath.Separator)) || strings.HasPrefix(file, r+"#") {
				return true
			}
		}
		return false
	}
	underEval := func(dir string) bool {
		if under(dir) {
			return true
		}
		for _, r := range roots {
			er := evalDir(r)
			if dir == er || strings.HasPrefix(dir, er+string(filepath.Separator)) {
				return true
			}
		}
		return false
	}
	where, alone := "", false
	fixedPkgDirs := map[string]string{}
	siteUnder := func(sitePkg string) bool {
		if alone {
			return sitePkg == "main" && under(where)
		}
		if sitePkg == "main" {
			return where != "" && underEval(where)
		}
		if fixedPkgDirs[sitePkg] != "" {
			return true
		}
		if stdRoot != "" {
			if sitePkg == stdlib.PreludePath {
				return under(stdRoot)
			}
			if slices.Contains(stdlib.Packages(), sitePkg) {
				return under(filepath.Join(stdRoot, filepath.FromSlash(sitePkg)))
			}
		}
		return false
	}
	pkgDirs := map[string]string{}
	pkgMods := map[string]string{}
	owns := map[ownKey]bool{}
	var ownOrder []ownKey
	record := func(p check.LegacyPair, sitePkg string) {
		if !siteUnder(sitePkg) {
			return
		}
		if p.Own != "" {
			// [T own]: a resource bound T, which the old inference
			// admitted (MODES-5).
			w := where
			if p.Pkg != "main" {
				w = ""
			}
			k := ownKey{p.Pkg, p.Decl, p.Own, p.At, w}
			if !owns[k] {
				owns[k] = true
				ownOrder = append(ownOrder, k)
			}
			return
		}
		op := "?"
		if p.Op != nil {
			op = p.Op.String()
		}
		if p.MutOp != "" {
			op = "mut " + p.MutOp
		}
		// A package main is the program's own: the one file read alone,
		// or the package folder being checked.
		w, a := where, alone
		if p.Pkg != "main" {
			w, a = "", false
		}
		k := pairKey{p.Pkg, p.Type.Name, op, p.Include, w}
		r := pairs[k]
		if r == nil {
			r = &pairRec{pair: p, where: w, alone: a}
			pairs[k] = r
			order = append(order, k)
		}
		if !slices.Contains(r.sites, p.Site) {
			r.sites = append(r.sites, p.Site)
		}
	}
	restore := check.RecordLegacyWithSite(record)
	defer restore()
	if s := opts.Session; s != nil {
		// A package the session takes reports the pairs its check
		// recorded, as that check reported them.
		defer s.RecordLegacy(record)()
	}
	if stdRoot != "" {
		for _, path := range stdlib.Packages() {
			if _, err := check.Std.Import(path); err != nil {
				return rep, fmt.Errorf("std %s: %w", path, err)
			}
		}
	}
	lits := map[string]goLit{}
	litTexts := map[string]string{}
	checkLit := func(name, text string) {
		defer func() {
			// A literal the checker cannot read (a crash row of a
			// test) is not a program the fix edits.
			_ = recover()
			where, alone = "", false
		}()
		where, alone = name, true
		stage0front.Check(text)
	}
	for _, root := range roots {
		if opts.Go {
			if err := walkGo(root, func(file string) error {
				ls, texts, err := goLits(file)
				if err != nil {
					return err
				}
				for i, l := range ls {
					lits[l.name()] = l
					litTexts[l.name()] = texts[i]
					checkLit(l.name(), texts[i])
				}
				return nil
			}); err != nil {
				return rep, err
			}
		}
		if err := walk(opts.Session, root, func(file string) {
			if stdRoot != "" && stdFile(stdRoot, file) {
				// A std package's file is checked with its package
				// (check.Std above), never as a program of its own.
				return
			}
			src, err := os.ReadFile(file)
			if err != nil {
				return
			}
			where, alone = file, true
			stage0front.Check(string(src))
			where, alone = "", false
		}, func(module string) {
			targets, err := discoverPackages(opts.Session, module)
			if err != nil {
				return
			}
			for _, t := range targets {
				if underEval(t.Dir) {
					fixedPkgDirs[t.Path] = t.Dir
				}
			}
			for _, t := range targets {
				where, alone = t.Dir, false
				a, err := checkDir(opts.Session, t.Dir)
				where = ""
				if err != nil {
					continue
				}
				for _, p := range a.Packages() {
					pkgDirs[p.Path] = p.Dir
					pkgMods[p.Path] = p.Module
				}
			}
		}); err != nil {
			return rep, err
		}
	}
	restore()
	ed := &editor{texts: map[string]string{}, parsed: map[string]*syntax.File{}}
	for name, text := range litTexts {
		f, _ := syntax.Parse(text)
		ed.texts[name], ed.parsed[name] = text, f
	}
	done := map[string]bool{}
	for _, k := range order {
		r := pairs[k]
		p := r.pair
		desc := p.String()
		if r.where != "" {
			desc += " in " + r.where
		}
		if p.Op == nil && p.MutOp == "" {
			rep.Unwritten = append(rep.Unwritten, Unwritten{desc, "no instance of the operation type at the type's own parameters (generic), or an include whose operations differ: write it by hand"})
			continue
		}
		if n, ok := p.Op.(*check.Named); ok && emptyOps(n) {
			// An operation type with no operations (laws alone, S108)
			// is met by every type: no clause names it.
			continue
		}
		if p.Type.Pkg != nil && p.Type.Pkg.Host() {
			rep.Unwritten = append(rep.Unwritten, Unwritten{desc, "a Go-bound type: wrap it in a record that implements the operation type"})
			continue
		}
		isStd := p.Pkg == stdlib.PreludePath || slices.Contains(stdlib.Packages(), p.Pkg)
		var files []string
		switch {
		case r.alone:
			files = []string{r.where}
		case r.where != "":
			files = ergoFiles(r.where)
		case p.Pkg == stdlib.PreludePath && stdRoot != "":
			files = []string{filepath.Join(stdRoot, "prelude.ergo")}
		case pkgDirs[p.Pkg] != "":
			files = ergoFiles(pkgDirs[p.Pkg])
		case stdRoot != "" && isStd:
			files = ergoFiles(filepath.Join(stdRoot, filepath.FromSlash(p.Pkg)))
		}
		file, decl := ed.find(files, p.Type.Name)
		if decl == nil {
			if why := outsideOwnerReason(p.Pkg, p.Type.Name, isStd, pkgMods[p.Pkg], pkgDirs[p.Pkg], under); why != "" {
				rep.Unwritten = append(rep.Unwritten, Unwritten{desc, why})
				continue
			}
			rep.Unwritten = append(rep.Unwritten, Unwritten{desc, "its declaration was not found under the fixed paths"})
			continue
		}
		if !under(file) {
			if why := outsideOwnerReason(p.Pkg, p.Type.Name, isStd, pkgMods[p.Pkg], filepath.Dir(file), under); why != "" {
				rep.Unwritten = append(rep.Unwritten, Unwritten{desc, why})
			}
			continue
		}
		if p.MutOp != "" {
			// mut Bump(): a function on mut T implements it at a
			// constraint (MODES-4).
			if err := ed.mutOp(file, decl, p.MutOp); err != nil {
				rep.Unwritten = append(rep.Unwritten, Unwritten{desc, err.Error()})
				continue
			}
			rep.Written = append(rep.Written, Written{file, p.Type.Name, "mut " + p.MutOp, strings.Join(r.sites, ", ")})
			continue
		}
		pkgFiles := files
		if r.alone {
			pkgFiles = []string{file}
		}
		// A clause names the prelude type its own type's name hides
		// (implementsClause); an include has no such reading.
		self := p.Type.Name
		if p.Include {
			self = ""
		}
		text, imp, why := ed.spell(file, pkgFiles, p.Pkg, self, p.Op)
		if why != "" {
			rep.Unwritten = append(rep.Unwritten, Unwritten{desc, why})
			continue
		}
		once := fmt.Sprintf("%s\x00%s\x00%t\x00%s", file, p.Type.Name, p.Include, text)
		if done[once] {
			// Two pairs that spell alike (an instance and its origin's
			// spelling) write once.
			continue
		}
		done[once] = true
		if p.Include {
			if err := ed.include(file, decl, text, p.Op); err != nil {
				rep.Unwritten = append(rep.Unwritten, Unwritten{desc, err.Error()})
				continue
			}
			rep.Written = append(rep.Written, Written{file, p.Type.Name, ".." + text, strings.Join(r.sites, ", ")})
		} else {
			ed.clause(file, decl, text)
			rep.Written = append(rep.Written, Written{file, p.Type.Name, "implements " + text, strings.Join(r.sites, ", ")})
		}
		if imp != "" {
			ed.addImport(file, imp)
		}
	}
	// A type parameter is recorded once per program that binds it, and the
	// prelude's at the offsets of each text it is checked from: one mark
	// per declaration and name.
	marked := map[string]bool{}
	for _, k := range ownOrder {
		desc := fmt.Sprintf("%s.%s marks %s own", k.pkg, k.decl, k.name)
		if marked[desc+"\x00"+k.where] {
			continue
		}
		var files []string
		switch {
		case k.where != "" && strings.HasSuffix(k.where, ".ergo") || lits[k.where].file != "":
			files = []string{k.where}
		case k.where != "":
			files = ergoFiles(k.where)
		case k.pkg == stdlib.PreludePath && stdRoot != "":
			files = []string{filepath.Join(stdRoot, "prelude.ergo")}
		case pkgDirs[k.pkg] != "":
			files = ergoFiles(pkgDirs[k.pkg])
		case stdRoot != "" && slices.Contains(stdlib.Packages(), k.pkg):
			files = ergoFiles(filepath.Join(stdRoot, filepath.FromSlash(k.pkg)))
		}
		if len(files) > 0 && !under(files[0]) {
			continue
		}
		file, err := ed.ownMark(files, k.decl, k.name, k.at)
		if err != nil {
			rep.Unwritten = append(rep.Unwritten, Unwritten{desc, err.Error()})
			continue
		}
		marked[desc+"\x00"+k.where] = true
		rep.Written = append(rep.Written, Written{file, k.decl, "[" + k.name + " own]", "own"})
	}
	litOut := map[string]string{}
	for file := range ed.edits {
		out, err := ed.apply(file)
		if err != nil {
			return rep, fmt.Errorf("%s: %w", file, err)
		}
		if _, ok := lits[file]; ok {
			litOut[file] = out
			continue
		}
		rep.Files[file] = out
	}
	goFiles, err := spliceGo(lits, litOut)
	if err != nil {
		return rep, err
	}
	for file, out := range goFiles {
		rep.Files[file] = out
	}
	if opts.Write {
		for file, out := range rep.Files {
			if err := os.WriteFile(file, []byte(out), 0o644); err != nil {
				return rep, err
			}
		}
	}
	sort.Slice(rep.Written, func(i, j int) bool {
		if rep.Written[i].File != rep.Written[j].File {
			return rep.Written[i].File < rep.Written[j].File
		}
		return rep.Written[i].Type < rep.Written[j].Type
	})
	return rep, nil
}

// skipDir reports whether a walk of root skips the folder at path named
// name: a folder named testdata or gostd, or starting with a dot, below the
// root. The root itself is never skipped, so a folder the user names is
// read even when it is a testdata folder.
func skipDir(root, path, name string) bool {
	return path != root && (strings.HasPrefix(name, ".") || name == "gostd" || name == "testdata")
}

// walk calls file for each .ergo file under root that no module holds, and
// module for each module folder. A folder named testdata or gostd, or
// starting with a dot, is skipped (skipDir).
func walk(s *stage0front.CheckSession, root string, file func(string), module func(string)) error {
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if strings.HasSuffix(root, ".ergo") {
			file(root)
		}
		return nil
	}
	packaged := map[string]bool{}
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDir(root, path, d.Name()) {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(path, stage0front.ModFile)); err == nil {
				module(path)
				if targets, err := discoverPackages(s, path); err == nil {
					for _, t := range targets {
						packaged[t.Dir] = true
					}
				}
			}
			return nil
		}
		if strings.HasSuffix(path, ".ergo") && !packaged[filepath.Dir(path)] && !packaged[evalDir(filepath.Dir(path))] {
			file(path)
		}
		return nil
	})
}

// outsideOwnerReason returns the owner-naming reason when pkg.name is
// declared outside the fixed paths (std, another module, or an unfixed
// package), or "" when the declaration belongs under the fixed paths.
func outsideOwnerReason(pkg, name string, isStd bool, mod, dir string, under func(string) bool) string {
	switch {
	case isStd:
		return fmt.Sprintf("%s.%s is declared in std, which fix does not edit: wrap it in a record that implements the operation type", pkg, name)
	case mod != "":
		return fmt.Sprintf("%s.%s is declared in module %s, which fix does not edit: wrap it in a record that implements the operation type", pkg, name, mod)
	case dir != "" && !under(dir):
		return fmt.Sprintf("%s.%s is declared in package %s (outside the fixed paths), which fix does not edit: wrap it in a record that implements the operation type", pkg, name, pkg)
	default:
		return ""
	}
}

// emptyOps reports an operation type with no operations.
func emptyOps(n *check.Named) bool {
	it, ok := n.Underlying().(*check.Interface)
	return ok && len(it.Methods) == 0
}

// stdFile reports a file of a std package's folder under stdRoot, the
// prelude's included.
func stdFile(stdRoot, file string) bool {
	rel, err := filepath.Rel(stdRoot, filepath.Dir(file))
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	return rel == "." || slices.Contains(stdlib.Packages(), rel)
}

func evalDir(dir string) string {
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		return d
	}
	return dir
}

// ergoFiles are the .ergo files of a package folder, in name order.
func ergoFiles(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".ergo") {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// WroteOwn reports whether the run wrote a mark [T own] (MODES-5).
func (r Report) WroteOwn() bool {
	for _, w := range r.Written {
		if w.Site == "own" {
			return true
		}
	}
	return false
}

// Text prints the report: each written clause, then each pair not written
// with why. wrote says whether the run wrote them: a run that only reports
// (--check, --dry-run) writes nothing, so it says what it would write.
func (r Report) Text(wrote bool) string {
	verb, counted := "would write", "to write"
	if wrote {
		verb, counted = "wrote", "written"
	}
	var b strings.Builder
	for _, w := range r.Written {
		fmt.Fprintf(&b, "%s %s: %s %s (%s)\n", verb, w.File, w.Type, w.Text, w.Site)
	}
	for _, u := range r.Unwritten {
		fmt.Fprintf(&b, "not written %s: %s\n", u.Pair, u.Why)
	}
	fmt.Fprintf(&b, "%d %s in %d files, %d not written\n", len(r.Written), counted, len(r.Files), len(r.Unwritten))
	return b.String()
}
