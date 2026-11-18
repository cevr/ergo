package fix

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/std"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
)

// Spelling writes the one spelling of a generic record or variant
// (LANG-HEALTH S-1 and S-2, unit OPTION-ONE-SPELLING): the type arguments
// its context fixes are not written. It changes three forms:
//
//   - a literal: `Some[int]{Value: 1}` where an Option[int] is expected
//     becomes `Some{Value: 1}`;
//   - an arm: `case Some[int] as s:`, `case Enter[B], Stay[B]:` and a
//     record pattern `Full[B]{…}` lose their type arguments;
//   - an Option arm whose binder is read only as its payload, `case
//     Some[T] as s:` with every use `s.Value`, becomes the field pattern
//     `case Some{Value: s}:` with every use `s` (S-2: field patterns are
//     taught, not deleted; a fresh owned payload has no other spelling,
//     interop.md Foreign facts R39).
//
// It is checked, never guessed: the program is checked as written, every
// change is made, and the program is checked again. A change is kept only
// when the program still checks and every rewritten site has the type it
// had: the literal, the pattern and each payload read. A change whose
// short form checks otherwise (no expected type, or another type
// inferred) is undone and counted as kept long; so is every change in a
// declaration the rewritten program reports a diagnostic in. A program
// that does not check as written is not changed. The fix is idempotent:
// its output holds no change that it would make again.
type SpellSite struct {
	File      string
	Line, Col int
	From, To  string // the text before and after
	Field     bool   // a field pattern written for an `as` binder
}

// SpellReport is what RunSpelling found and did.
type SpellReport struct {
	Files map[string]string // the edited files' new texts
	Sites []SpellSite       // the changes made, in file and position order
	Kept  int               // long forms whose short form checks otherwise
	// Unchecked are the programs not changed because they do not check
	// as written.
	Unchecked []string
}

// Text is the report: each change, then the totals.
func (r SpellReport) Text() string {
	if len(r.Sites) == 0 && r.Kept == 0 && len(r.Unchecked) == 0 {
		return ""
	}
	var b strings.Builder
	fields := 0
	for _, s := range r.Sites {
		fmt.Fprintf(&b, "%s:%d:%d: %s -> %s\n", displayRel(s.File), s.Line, s.Col, s.From, s.To)
		if s.Field {
			fields++
		}
	}
	for _, u := range r.Unchecked {
		fmt.Fprintf(&b, "spelling not changed in %s: it does not check as written\n", displayRel(u))
	}
	fmt.Fprintf(&b, "spelling: %d changes in %d files (%d of them field patterns); %d kept as written: the short form checks to another type or not at all\n", len(r.Sites), len(r.Files), fields, r.Kept)
	return b.String()
}

func displayRel(path string) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return path
}

// RunSpelling applies Spelling to every program under opts.Paths: each
// package of a module, and each other .ergo file as a program of its own.
// Files under a gostd folder are never edited, nor a generated file (Go's
// `// Code generated … DO NOT EDIT.` line): its generator owns its text,
// and its staleness check compares the bytes. It writes the files when
// opts.Write.
func RunSpelling(opts Options) (SpellReport, error) {
	rep := SpellReport{Files: map[string]string{}}
	done := map[string]bool{}
	stdRoot := ""
	if opts.StdRoot != "" {
		abs, err := filepath.Abs(opts.StdRoot)
		if err != nil {
			return rep, err
		}
		stdRoot = abs
		if err := spellStd(&rep, stdRoot, opts.Paths, done); err != nil {
			return rep, err
		}
	}
	for _, p := range opts.Paths {
		root, err := filepath.Abs(p)
		if err != nil {
			return rep, err
		}
		err = walk(root, func(file string) {
			if done[file] || stdRoot != "" && stdFile(stdRoot, file) {
				// A std package's file is read with its package
				// (spellStd), never as a program of its own.
				return
			}
			done[file] = true
			src, err := os.ReadFile(file)
			if err != nil || generated(string(src)) {
				return
			}
			spellProgram(&rep, []string{file}, map[string]string{file: string(src)}, sourceChecker(file))
		}, func(module string) {
			targets, err := sketchfront.DiscoverPackages(module)
			if err != nil {
				return
			}
			for _, t := range targets {
				a, err := sketchfront.CheckDir(t.Dir)
				if err != nil {
					continue
				}
				ps := a.Packages()
				if len(ps) == 0 {
					continue
				}
				paths := a.SourcePaths()
				var files []string
				texts := map[string]string{}
				for _, f := range ps[len(ps)-1].Files {
					abs := paths[f.Rel]
					if abs == "" || done[abs] || strings.Contains(filepath.ToSlash(abs), "/gostd/") {
						continue
					}
					done[abs] = true
					src, err := os.ReadFile(abs)
					if err != nil || generated(string(src)) {
						continue
					}
					files = append(files, abs)
					texts[abs] = string(src)
				}
				if len(files) > 0 {
					spellProgram(&rep, files, texts, dirChecker(t.Dir))
				}
			}
		})
		if err != nil {
			return rep, err
		}
	}
	// With opts.Go, each Ergo program a Go file holds in a string literal
	// (goLits) is a program of its own, named file#offset; its new text
	// is spliced back into the literal.
	lits := map[string]goLit{}
	if opts.Go {
		for _, p := range opts.Paths {
			root, err := filepath.Abs(p)
			if err != nil {
				return rep, err
			}
			if err := walkGo(root, func(file string) error {
				src, err := os.ReadFile(file)
				if err != nil || generated(string(src)) {
					return err
				}
				ls, texts, err := goLits(file)
				if err != nil {
					return err
				}
				for i, l := range ls {
					name := l.name()
					if done[name] {
						continue
					}
					done[name] = true
					lits[name] = l
					spellLit(&rep, name, texts[i])
				}
				return nil
			}); err != nil {
				return rep, err
			}
		}
	}
	sort.Slice(rep.Sites, func(i, j int) bool {
		a, b := rep.Sites[i], rep.Sites[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Col < b.Col
	})
	sort.Strings(rep.Unchecked)
	if opts.Write {
		files := map[string]string{}
		litOut := map[string]string{}
		for name, text := range rep.Files {
			if _, ok := lits[name]; ok {
				litOut[name] = text
			} else {
				files[name] = text
			}
		}
		spliced, err := spliceGo(lits, litOut)
		if err != nil {
			return rep, err
		}
		for file, text := range spliced {
			files[file] = text
		}
		for file, text := range files {
			info, err := os.Stat(file)
			if err != nil {
				return rep, err
			}
			if err := os.WriteFile(file, []byte(text), info.Mode().Perm()); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

// spellStd applies Spelling to each package of the standard library whose
// folder under stdRoot is under one of paths, checked as the embedded
// library checks it (check.StdFixture: std, trusted, its imports from the
// embedded std). The prelude is not read: its scope is every package's,
// and no fixture checks it.
func spellStd(rep *SpellReport, stdRoot string, paths []string, done map[string]bool) error {
	var roots []string
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		roots = append(roots, abs)
	}
	under := func(dir string) bool {
		for _, r := range roots {
			if dir == r || strings.HasPrefix(dir, r+string(filepath.Separator)) {
				return true
			}
		}
		return false
	}
	for _, path := range std.Packages() {
		dir := filepath.Join(stdRoot, filepath.FromSlash(path))
		if !under(dir) {
			continue
		}
		var files []string
		texts := map[string]string{}
		for _, file := range ergoFiles(dir) {
			src, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			done[file] = true
			if generated(string(src)) {
				continue
			}
			files = append(files, file)
			texts[file] = string(src)
		}
		if len(files) > 0 {
			spellProgram(rep, files, texts, stdChecker(path, files))
		}
	}
	return nil
}

// spellLit applies Spelling to the program a Go string literal holds. A
// literal the checker cannot read (a crash row of a test) is left as it
// is, with any change already recorded for it dropped.
func spellLit(rep *SpellReport, name, text string) {
	sites, kept, unchecked := len(rep.Sites), rep.Kept, len(rep.Unchecked)
	defer func() {
		if recover() != nil {
			rep.Sites, rep.Kept, rep.Unchecked = rep.Sites[:sites], kept, rep.Unchecked[:unchecked]
			delete(rep.Files, name)
		}
	}()
	spellProgram(rep, []string{name}, map[string]string{name: text}, sourceChecker(name))
}

// stdChecker checks the files as the std package at path.
func stdChecker(path string, files []string) spellChecker {
	return func(texts map[string]string) spellCheck {
		out := spellCheck{files: map[string]*syntax.File{}}
		var parsed []*syntax.File
		for _, file := range files {
			f, err := syntax.Parse(texts[file])
			if err != nil {
				out.diags = append(out.diags, spellDiag{file, 0})
				return out
			}
			f.Name = filepath.Base(file)
			parsed = append(parsed, f)
			out.files[file] = f
		}
		pkg, diags := check.StdFixture(path, parsed)
		for _, d := range diags {
			file := ""
			if d.File >= 0 && d.File < len(files) {
				file = files[d.File]
			}
			out.diags = append(out.diags, spellDiag{file, d.Offset})
		}
		if pkg != nil {
			out.info = pkg.Info
		}
		return out
	}
}

// generatedLine is Go's mark of a generated file (go help generate).
var generatedLine = regexp.MustCompile(`(?m)^// Code generated .* DO NOT EDIT\.$`)

func generated(src string) bool {
	return generatedLine.MatchString(src)
}

// Spell is Spelling on one source text read as a program of its own: the
// new text and the changes.
func Spell(src string) (string, []SpellSite, int) {
	rep := SpellReport{Files: map[string]string{}}
	const key = "main.ergo"
	spellProgram(&rep, []string{key}, map[string]string{key: src}, sourceChecker(key))
	out, ok := rep.Files[key]
	if !ok {
		out = src
	}
	return out, rep.Sites, rep.Kept
}

// spellCheck is one check of a program: per edited file its tree, the
// root package's facts (nil when it does not check), and the
// diagnostics, each at a file and a byte offset.
type spellCheck struct {
	files map[string]*syntax.File
	info  *check.Info
	diags []spellDiag
}

type spellDiag struct {
	file string // "" when the file is not one the fix reads
	at   int
}

type spellChecker func(texts map[string]string) spellCheck

func sourceChecker(key string) spellChecker {
	return func(texts map[string]string) spellCheck {
		a := sketchfront.Check(texts[key])
		r := a.Root()
		out := spellCheck{files: map[string]*syntax.File{key: r.Files[0].Syntax}}
		if r.Package != nil {
			out.info = r.Package.Info
		}
		for _, d := range a.Diagnostics {
			out.diags = append(out.diags, spellDiag{key, d.Span.Offset})
		}
		return out
	}
}

func dirChecker(dir string) spellChecker {
	return func(texts map[string]string) spellCheck {
		a, err := sketchfront.CheckDirOverlay(dir, texts)
		out := spellCheck{files: map[string]*syntax.File{}}
		if err != nil {
			out.diags = []spellDiag{{}}
			return out
		}
		paths := a.SourcePaths()
		for _, d := range a.Diagnostics {
			out.diags = append(out.diags, spellDiag{paths[d.File], d.Span.Offset})
		}
		ps := a.Packages()
		if len(ps) == 0 {
			out.diags = append(out.diags, spellDiag{})
			return out
		}
		r := ps[len(ps)-1]
		for _, f := range r.Files {
			out.files[paths[f.Rel]] = f.Syntax
		}
		if r.Package != nil {
			out.info = r.Package.Info
		}
		return out
	}
}

// A spellFact is what a rewritten site must still be: the type at an
// offset of the text as written, read as a literal, a pattern or a name.
type spellFact struct {
	at   int
	kind int // factLit, factPat or factName
	want string
}

const (
	factLit = iota
	factPat
	factName
)

// A spellGroup is one change: its edits are made together, and its facts
// must all hold. When it is undone its alt, if any, is tried instead.
type spellGroup struct {
	file  string
	decl  int // the index of its top-level declaration
	eds   []edit
	facts []spellFact
	site  SpellSite
	alt   *spellGroup
}

// spellRounds bounds the re-checks of one program: past it, every change
// still unproven is undone.
const spellRounds = 8

func spellProgram(rep *SpellReport, files []string, texts map[string]string, chk spellChecker) {
	first := chk(texts)
	if len(first.diags) > 0 || first.info == nil {
		if hasLong(files, first) {
			rep.Unchecked = append(rep.Unchecked, strings.Join(files, ", "))
		}
		return
	}
	var groups []*spellGroup
	for _, file := range files {
		f := first.files[file]
		if f == nil {
			continue
		}
		groups = append(groups, spellGroups(file, texts[file], f, first.info)...)
	}
	if len(groups) == 0 {
		return
	}
	active := groups
	for round := 0; ; round++ {
		active = disjoint(active)
		if len(active) == 0 {
			break
		}
		out := map[string]string{}
		for file, text := range texts {
			out[file] = applyEdits(text, editsOf(active, file))
		}
		if round == spellRounds {
			active = nil
			break
		}
		next := chk(out)
		bad := map[*spellGroup]bool{}
		if len(next.diags) > 0 || next.info == nil {
			for _, d := range next.diags {
				f := next.files[d.file]
				i := declAt(f, d.at)
				for _, g := range active {
					if d.file == "" || f == nil || i < 0 || g.file == d.file && g.decl == i {
						bad[g] = true
					}
				}
			}
			if len(bad) == 0 {
				for _, g := range active {
					bad[g] = true
				}
			}
		} else {
			idx := map[string]*spellIndex{}
			for _, g := range active {
				x := idx[g.file]
				if x == nil {
					x = indexFile(next.files[g.file], next.info)
					idx[g.file] = x
				}
				for _, ft := range g.facts {
					if x.get(ft.kind, shift(active, g.file, ft.at)) != ft.want {
						bad[g] = true
					}
				}
			}
		}
		if len(bad) == 0 {
			break
		}
		var keep []*spellGroup
		for _, g := range active {
			switch {
			case !bad[g]:
				keep = append(keep, g)
			case g.alt != nil:
				keep = append(keep, g.alt)
			}
		}
		active = keep
	}
	made := map[*spellGroup]bool{}
	for _, g := range active {
		made[g] = true
		rep.Sites = append(rep.Sites, g.site)
	}
	for _, g := range groups {
		if !made[g] && (g.alt == nil || !made[g.alt]) {
			rep.Kept++
		}
	}
	for _, file := range files {
		if eds := editsOf(active, file); len(eds) > 0 {
			rep.Files[file] = applyEdits(texts[file], eds)
		}
	}
}

// hasLong reports whether a file of a program that does not check holds
// a literal or a pattern with type arguments, read syntactically: the
// report names it only then.
func hasLong(files []string, c spellCheck) bool {
	for _, file := range files {
		f := c.files[file]
		if f == nil {
			continue
		}
		found := false
		syntax.Inspect(f, func(n syntax.Node) bool {
			if l, ok := n.(*syntax.CompositeLit); ok {
				if _, ok := l.Type.(*syntax.IndexExpr); ok {
					found = true
				}
			}
			if cc, ok := n.(*syntax.CaseClause); ok {
				for _, e := range cc.List {
					if a, ok := e.(*syntax.AsPattern); ok {
						e = a.X
					}
					if _, ok := e.(*syntax.IndexExpr); ok {
						found = true
					}
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

// spellGroups are the changes a file of a checked program admits.
func spellGroups(file, src string, f *syntax.File, info *check.Info) []*spellGroup {
	var out []*spellGroup
	seen := map[int]bool{}
	for di, d := range f.Decls {
		// The selectors x.Value of the declaration, by their x.
		sels := map[*syntax.Ident][]*syntax.SelectorExpr{}
		uses := map[*check.Var][]*syntax.Ident{}
		syntax.Inspect(d, func(n syntax.Node) bool {
			switch x := n.(type) {
			case *syntax.SelectorExpr:
				if id, ok := x.X.(*syntax.Ident); ok {
					sels[id] = append(sels[id], x)
				}
			case *syntax.Ident:
				if v, ok := info.Uses[x].(*check.Var); ok {
					uses[v] = append(uses[v], x)
				}
			}
			return true
		})
		var drop func(ix *syntax.IndexExpr, at int, kind int, want check.Type, whole syntax.Expr) *spellGroup
		drop = func(ix *syntax.IndexExpr, at int, kind int, want check.Type, whole syntax.Expr) *spellGroup {
			from, to := int(ix.Lbrack), int(ix.Rbrack)+1
			return &spellGroup{
				file: file, decl: di,
				eds:   []edit{{from: from, to: to}},
				facts: []spellFact{{at: at, kind: kind, want: typeKey(want)}},
				site:  site(file, src, int(whole.Pos()), src[int(whole.Pos()):to], src[int(whole.Pos()):from]),
			}
		}
		syntax.Inspect(d, func(n syntax.Node) bool {
			switch x := n.(type) {
			case *syntax.CompositeLit:
				ix, ok := x.Type.(*syntax.IndexExpr)
				if !ok || seen[int(ix.Lbrack)] {
					return true
				}
				if p := info.Patterns[x]; p != nil {
					if genericRecord(p.Type) {
						seen[int(ix.Lbrack)] = true
						out = append(out, drop(ix, int(x.Pos()), factPat, p.Type, x.Type))
					}
				} else if t := info.Types[x]; genericRecord(t) {
					seen[int(ix.Lbrack)] = true
					out = append(out, drop(ix, int(x.Pos()), factLit, t, x.Type))
				}
			case *syntax.CaseClause:
				pats := x.List
				if x.Written != nil {
					pats = x.Written
				}
				for _, e := range pats {
					out = append(out, armGroups(file, src, di, e, info, sels, uses, seen, drop)...)
				}
			}
			return true
		})
	}
	return out
}

// armGroups are the changes of one written arm pattern and the patterns
// nested in it.
func armGroups(file, src string, di int, e syntax.Expr, info *check.Info, sels map[*syntax.Ident][]*syntax.SelectorExpr, uses map[*check.Var][]*syntax.Ident, seen map[int]bool, drop func(*syntax.IndexExpr, int, int, check.Type, syntax.Expr) *spellGroup) []*spellGroup {
	var out []*spellGroup
	syntax.Inspect(e, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.AsPattern:
			ix, long := x.X.(*syntax.IndexExpr)
			if long && seen[int(ix.Lbrack)] {
				return true
			}
			p := info.Patterns[x.X]
			if p == nil || !genericRecord(p.Type) {
				return true
			}
			var g *spellGroup
			if long {
				seen[int(ix.Lbrack)] = true
				g = drop(ix, int(x.Pos()), factPat, p.Type, x.X)
			}
			if f := fieldGroup(file, src, di, x, p.Type, info, sels, uses); f != nil {
				f.alt = g
				g = f
			}
			if g != nil {
				out = append(out, g)
			}
			return false
		case *syntax.IndexExpr:
			if seen[int(x.Lbrack)] {
				return false
			}
			if p := info.Patterns[x]; p != nil && genericRecord(p.Type) {
				seen[int(x.Lbrack)] = true
				out = append(out, drop(x, int(x.Pos()), factPat, p.Type, x))
			}
			return false
		}
		return true
	})
	return out
}

// fieldGroup is the field pattern `Some{Value: s}` for `Some[T] as s` (or
// `Some as s`) whose binder s is read only as s.Value; nil when another
// use reads it, or when no use does.
func fieldGroup(file, src string, di int, a *syntax.AsPattern, t check.Type, info *check.Info, sels map[*syntax.Ident][]*syntax.SelectorExpr, uses map[*check.Var][]*syntax.Ident) *spellGroup {
	n, ok := t.(*check.Named)
	if !ok || n.Obj == nil || n.Obj.Name != "Some" || n.Obj.Pkg == nil || n.Obj.Pkg.Path != std.PreludePath {
		return nil
	}
	if a.Name == nil || a.Name.Name == "_" {
		return nil
	}
	v, ok := info.Defs[a.Name].(*check.Var)
	if !ok {
		return nil
	}
	ids := uses[v]
	if len(ids) == 0 {
		return nil
	}
	head := a.X
	if ix, ok := a.X.(*syntax.IndexExpr); ok {
		head = ix.X
	}
	if _, ok := head.(*syntax.Ident); !ok {
		return nil // a qualified Some is not the prelude's spelling
	}
	g := &spellGroup{file: file, decl: di}
	text := "Some{Value: " + a.Name.Name + "}"
	g.eds = append(g.eds, edit{from: int(a.Pos()), to: int(a.End()), text: text})
	g.facts = append(g.facts, spellFact{at: int(a.Pos()), kind: factPat, want: typeKey(t)})
	for _, id := range ids {
		var sel *syntax.SelectorExpr
		for _, s := range sels[id] {
			if s.Sel != nil && s.Sel.Name == "Value" {
				sel = s
			}
		}
		if sel == nil {
			return nil
		}
		st := info.Types[sel]
		if st == nil {
			return nil
		}
		g.eds = append(g.eds, edit{from: int(sel.Pos()), to: int(sel.End()), text: a.Name.Name})
		g.facts = append(g.facts, spellFact{at: int(sel.Pos()), kind: factName, want: typeKey(st)})
	}
	g.site = site(file, src, int(a.Pos()), src[int(a.Pos()):int(a.End())], text)
	g.site.Field = true
	return g
}

// genericRecord reports a record or variant type with type arguments.
func genericRecord(t check.Type) bool {
	n, ok := t.(*check.Named)
	if !ok || len(n.TArgs) == 0 {
		return false
	}
	_, ok = n.Underlying().(*check.Struct)
	return ok
}

func typeKey(t check.Type) string {
	if t == nil {
		return "<nil>"
	}
	return t.String()
}

func site(file, src string, at int, from, to string) SpellSite {
	line := 1 + strings.Count(src[:at], "\n")
	col := at - strings.LastIndexByte(src[:at], '\n')
	return SpellSite{File: file, Line: line, Col: col, From: from, To: to}
}

// disjoint drops a group whose edits overlap an earlier group's.
func disjoint(gs []*spellGroup) []*spellGroup {
	var out []*spellGroup
	taken := map[string][][2]int{}
	for _, g := range gs {
		ok := true
		for _, e := range g.eds {
			for _, r := range taken[g.file] {
				if e.from < r[1] && r[0] < e.to || e.from == e.to && e.from == r[0] {
					ok = false
				}
			}
		}
		if !ok {
			continue
		}
		for _, e := range g.eds {
			taken[g.file] = append(taken[g.file], [2]int{e.from, e.to})
		}
		out = append(out, g)
	}
	return out
}

func editsOf(gs []*spellGroup, file string) []edit {
	var out []edit
	for _, g := range gs {
		if g.file == file {
			out = append(out, g.eds...)
		}
	}
	return out
}

// applyEdits makes disjoint edits, the last first.
func applyEdits(src string, eds []edit) string {
	eds = append([]edit(nil), eds...)
	sort.Slice(eds, func(i, j int) bool { return eds[i].from > eds[j].from })
	for _, e := range eds {
		src = src[:e.from] + e.text + src[e.to:]
	}
	return src
}

// shift is where the offset at of the text as written is in the edited
// text: at moves by every edit that ends at or before it.
func shift(gs []*spellGroup, file string, at int) int {
	d := 0
	for _, g := range gs {
		if g.file != file {
			continue
		}
		for _, e := range g.eds {
			if e.to <= at && !(e.from == at && e.to == at) {
				d += len(e.text) - (e.to - e.from)
			}
		}
	}
	return at + d
}

// declAt is the index of the top-level declaration of f that holds the
// offset at; -1 when none does.
func declAt(f *syntax.File, at int) int {
	if f == nil {
		return -1
	}
	for i, d := range f.Decls {
		if int(d.Pos()) <= at && at <= int(d.End()) {
			return i
		}
	}
	return -1
}

// spellIndex reads the types of a checked file by offset: a literal's, a
// pattern's (an `as` pattern's core, never the as itself) and a name's.
type spellIndex struct {
	lits, pats, names map[int]string
}

func indexFile(f *syntax.File, info *check.Info) *spellIndex {
	x := &spellIndex{lits: map[int]string{}, pats: map[int]string{}, names: map[int]string{}}
	if f == nil || info == nil {
		return x
	}
	syntax.Inspect(f, func(n syntax.Node) bool {
		e, ok := n.(syntax.Expr)
		if !ok {
			return true
		}
		at := int(e.Pos())
		if p := info.Patterns[e]; p != nil {
			if _, as := e.(*syntax.AsPattern); !as {
				if _, seen := x.pats[at]; !seen {
					x.pats[at] = typeKey(p.Type)
				}
			}
		}
		switch e := e.(type) {
		case *syntax.CompositeLit:
			if t := info.Types[e]; t != nil {
				x.lits[at] = typeKey(t)
			}
		case *syntax.Ident:
			if t := info.Types[e]; t != nil {
				x.names[at] = typeKey(t)
			} else if v, ok := info.Uses[e].(*check.Var); ok {
				x.names[at] = typeKey(v.Type)
			}
		}
		return true
	})
	return x
}

func (x *spellIndex) get(kind, at int) string {
	var m map[int]string
	switch kind {
	case factLit:
		m = x.lits
	case factPat:
		m = x.pats
	default:
		m = x.names
	}
	if s, ok := m[at]; ok {
		return s
	}
	return "<none>"
}
