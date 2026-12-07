package main

// The corpus cell counter: which shapes of the Stage-0 syntax tree appear
// in production Ergo, and which of them the oracle corpora never write.
//
// A cell is a triple:
//
//	Kind    the production family the observation belongs to;
//	Context the kind of top-level declaration the observation sits in
//	        (Func, Test, Law, or Top for a type or global declaration);
//	Shape   the concrete form of the observation inside that family.
//
// The families are the ones a native backend has to lower and an oracle
// blind spot can hide: how an assignment names its target, how a bit mask
// is written, and how a loop is left. The shapes are read from the Stage-0
// syntax tree alone; no name resolution and no type checking runs. Where a
// shape cannot be decided syntactically the classifier falls back to the
// wider form and says so in its comment.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Cell is one observed production shape.
type Cell struct {
	Kind    string
	Context string
	Shape   string
}

// Key is the cell's table key, "Kind/Context/Shape".
func (c Cell) Key() string { return c.Kind + "/" + c.Context + "/" + c.Shape }

// Row is a cell and its counts in the production and oracle corpora.
type Row struct {
	Cell
	Prod   int
	Oracle int
}

// Uncovered reports whether production writes the shape and the oracle
// never does: the blind spot this table exists to name.
func (r Row) Uncovered() bool { return r.Prod > 0 && r.Oracle == 0 }

// Status is COVERED, or UNCOVERED for a production cell the oracle never
// writes.
func (r Row) Status() string {
	if r.Uncovered() {
		return "UNCOVERED"
	}
	return "COVERED"
}

// Build tallies every cell of both corpora and returns the rows sorted by
// key. The production and oracle counts of a shape are independent of the
// order the files arrive in and of Go's map order, so the table is
// deterministic.
func Build(prod, oracle []*syntax.File) []Row {
	counts := map[string]*Row{}
	tally := func(files []*syntax.File, isOracle bool) {
		for _, f := range files {
			classifyFile(f, func(c Cell) {
				r := counts[c.Key()]
				if r == nil {
					r = &Row{Cell: c}
					counts[c.Key()] = r
				}
				if isOracle {
					r.Oracle++
				} else {
					r.Prod++
				}
			})
		}
	}
	tally(prod, false)
	tally(oracle, true)
	rows := make([]Row, 0, len(counts))
	for _, r := range counts {
		rows = append(rows, *r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Key() < rows[j].Key() })
	return rows
}

// span is a declaration, function or loop range in one file, the range
// its Pos and End delimit.
type span struct {
	start, end syntax.Pos
	kind       string
}

func (s span) holds(p syntax.Pos) bool { return s.start <= p && p <= s.end }

// classifyFile emits the cells of one parsed file.
func classifyFile(f *syntax.File, emit func(Cell)) {
	var decls, funcs, loops []span
	syntax.Inspect(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncDecl:
			if n.Body != nil {
				s := span{n.Pos(), n.End(), "Func"}
				decls = append(decls, s)
				funcs = append(funcs, s)
			}
		case *syntax.FuncLit:
			s := span{n.Pos(), n.End(), "Func"}
			decls = append(decls, s)
			funcs = append(funcs, s)
		case *syntax.TestDecl:
			s := span{n.Pos(), n.End(), "Test"}
			decls = append(decls, s)
			funcs = append(funcs, s)
		case *syntax.LawDecl:
			if n.Body != nil {
				s := span{n.Pos(), n.End(), "Law"}
				decls = append(decls, s)
				funcs = append(funcs, s)
			}
		case *syntax.ForStmt:
			loops = append(loops, span{n.Pos(), n.End(), ""})
		case *syntax.RangeStmt:
			loops = append(loops, span{n.Pos(), n.End(), ""})
		}
		return true
	})

	maps := mapNames(f)
	narrow := narrowLocals(f, decls)
	syntax.Inspect(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.AssignStmt:
			ctx := contextAt(decls, n.Pos())
			for _, lhs := range n.Lhs {
				emit(Cell{"AssignTarget", ctx, classifyAssignTarget(lhs, maps)})
			}
		case *syntax.BinaryExpr:
			if n.Op == syntax.AND || n.Op == syntax.AND_NOT {
				emit(Cell{"BitwiseMask", contextAt(decls, n.Pos()), classifyMask(n, narrow(n.Pos()))})
			}
		case *syntax.BranchStmt:
			if n.Tok == syntax.BREAK || n.Tok == syntax.CONTINUE {
				emitLoopExit(loops, funcs, decls, n.Pos(), false, emit)
			}
		case *syntax.ReturnStmt:
			emitLoopExit(loops, funcs, decls, n.Pos(), true, emit)
		case *syntax.TryExpr:
			emitLoopExit(loops, funcs, decls, n.Pos(), true, emit)
		}
		return true
	})
}

// emitLoopExit counts a loop exit only when the node is in a loop inside
// the innermost function, test or law: a nested function's return or try
// leaves the nested function, not the loop. An early return or try names
// the number of loops it leaves, SingleForEarlyReturnOrTry for one and
// NestedDepth2ForEarlyReturnOrTry for two or more; a break or continue is
// TopLevelBreakContinue wherever it sits.
func emitLoopExit(loops, funcs, decls []span, p syntax.Pos, early bool, emit func(Cell)) {
	f, ok := innermost(funcs, p)
	if !ok {
		return
	}
	depth := 0
	for _, l := range loops {
		if l.holds(p) && f.start <= l.start && l.end <= f.end {
			depth++
		}
	}
	if depth == 0 {
		return
	}
	shape := "TopLevelBreakContinue"
	if early {
		if depth == 1 {
			shape = "SingleForEarlyReturnOrTry"
		} else {
			shape = "NestedDepth2ForEarlyReturnOrTry"
		}
	}
	emit(Cell{"LoopExit", contextAt(decls, p), shape})
}

// innermost returns the narrowest span holding p.
func innermost(spans []span, p syntax.Pos) (span, bool) {
	if i := innermostIndex(spans, p); i >= 0 {
		return spans[i], true
	}
	return span{}, false
}

// innermostIndex is the index in spans of the innermost span holding p, or
// -1 when no span holds p.
func innermostIndex(spans []span, p syntax.Pos) int {
	best := -1
	for i, s := range spans {
		if !s.holds(p) {
			continue
		}
		if best < 0 || s.start > spans[best].start || s.start == spans[best].start && s.end < spans[best].end {
			best = i
		}
	}
	return best
}

// contextAt names the kind of the innermost declaration holding p, or Top
// when p is in no function, test or law (a type or global declaration).
func contextAt(decls []span, p syntax.Pos) string {
	if s, ok := innermost(decls, p); ok {
		return s.kind
	}
	return "Top"
}

// mapNames collects the names a file declares with a Map type, by a type
// annotation or by a Map literal. The classifier uses the set as evidence
// that an index target is a map; syntax alone cannot prove the type of an
// expression, so a name declared elsewhere (a function result, a field of a
// local record) reads as a slice index, the wider form.
func mapNames(f *syntax.File) map[string]bool {
	names := map[string]bool{}
	add := func(id *syntax.Ident) { names[id.Name] = true }
	syntax.Inspect(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Field:
			if n.Type == nil {
				return true
			}
			if _, ok := unparen(n.Type).(*syntax.MapType); ok {
				for _, id := range n.Names {
					add(id)
				}
			}
		case *syntax.VarSpec:
			if n.Type != nil {
				if _, ok := unparen(n.Type).(*syntax.MapType); ok {
					for _, id := range n.Names {
						add(id)
					}
				}
			}
			for _, v := range n.Values {
				lit, ok := unparen(v).(*syntax.CompositeLit)
				if !ok || lit.Type == nil {
					continue
				}
				if _, ok := unparen(lit.Type).(*syntax.MapType); ok {
					for _, id := range n.Names {
						add(id)
					}
				}
			}
		}
		return true
	})
	return names
}

// classifyAssignTarget names how an assignment writes its left side:
//
//	Local                 x = v
//	Deref                 *p = v
//	SliceIndex            xs[i] = v      (an index target not known to be a map)
//	MapIndex              m[k] = v       (m is declared Map[...] in this file)
//	RecordFieldMapIndex   r.m[k] = v
//	NestedField           r.a.b = v
//	Field                 r.a = v
//	Other                 any target the forms above do not name
func classifyAssignTarget(x syntax.Expr, maps map[string]bool) string {
	switch x := unparen(x).(type) {
	case *syntax.Ident:
		return "Local"
	case *syntax.StarExpr:
		return "Deref"
	case *syntax.SliceExpr:
		return "SliceIndex"
	case *syntax.IndexExpr:
		switch base := unparen(x.X).(type) {
		case *syntax.SelectorExpr:
			return "RecordFieldMapIndex"
		case *syntax.Ident:
			if maps[base.Name] {
				return "MapIndex"
			}
			return "SliceIndex"
		default:
			return "SliceIndex"
		}
	case *syntax.SelectorExpr:
		if selectorDepth(x) >= 2 {
			return "NestedField"
		}
		return "Field"
	default:
		return "Other"
	}
}

// selectorDepth is the number of ".name" links in x's base chain: 1 for
// r.a, 2 for r.a.b.
func selectorDepth(x *syntax.SelectorExpr) int {
	depth := 1
	for {
		next, ok := unparen(x.X).(*syntax.SelectorExpr)
		if !ok {
			return depth
		}
		depth++
		x = next
	}
}

// classifyMask names a "&" or "&^" operand shape:
//
//	NarrowedLocalChain  one side is a value narrowed before it widens: an
//	                    inline unsigned conversion of width at most 32
//	                    (uint8(x), byte(x), uint16(x), uint32(x)) or its
//	                    widening (uint64(uint32(x))), or a local the file
//	                    binds exactly once to one (let k = uint8(x); y & k);
//	PlainUnsigned       every other mask, the plain form.
//
// A perceus record-field map write and a mask-fold bug both landed in a
// mask over a narrowed value, so it is named apart from the plain form.
func classifyMask(x *syntax.BinaryExpr, narrow map[string]bool) string {
	if narrowedSide(x.X, narrow) || narrowedSide(x.Y, narrow) {
		return "NarrowedLocalChain"
	}
	return "PlainUnsigned"
}

// narrowWidth is the width in bits of each unsigned builtin a narrowed
// mask names on its own: a value of at most 32 bits is narrowed before it
// widens. A wider conversion (uint64, uint, uintptr) is narrowed only when
// its argument already is.
var narrowWidth = map[string]int{
	"uint8": 8, "byte": 8,
	"uint16": 16,
	"uint32": 32,
}

// unsignedWidth is the width in bits of each unsigned builtin a conversion
// can name. A name outside the set is not an unsigned conversion.
var unsignedWidth = map[string]int{
	"uint8": 8, "byte": 8,
	"uint16": 16,
	"uint32": 32,
	"uint64": 64, "uint": 64, "uintptr": 64,
}

// narrowedSide reports whether one side of a mask is a narrowed value: an
// inline narrow conversion, or a local bound once to one.
func narrowedSide(e syntax.Expr, narrow map[string]bool) bool {
	if id, ok := unparen(e).(*syntax.Ident); ok {
		return narrow[id.Name]
	}
	return narrowValue(e)
}

// narrowValue reports whether e is an unsigned conversion of width at most
// 32, or a conversion of such a value (uint64(uint32(x))): a value
// narrowed before it widens.
func narrowValue(e syntax.Expr) bool {
	call, ok := unparen(e).(*syntax.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	name, ok := unparen(call.Fun).(*syntax.Ident)
	if !ok {
		return false
	}
	if _, ok := narrowWidth[name.Name]; ok {
		return true
	}
	if _, ok := unsignedWidth[name.Name]; ok {
		return narrowValue(call.Args[0])
	}
	return false
}

// narrowLocals is, per declaration in decls, the set of names that
// declaration binds exactly once to a value narrowValue names: a mask over
// such a local is a narrowed mask. The set is looked up by the mask's
// position, so a local of one declaration stays apart from a same-named
// local of another (a law and a test may both write let k = uint8(x)).
// Syntax alone cannot see through a second assignment or a shadow inside
// the declaration, so such a name is not in the set and its mask reads as
// the plain unsigned form.
func narrowLocals(f *syntax.File, decls []span) func(syntax.Pos) map[string]bool {
	count := make([]map[string]int, len(decls))
	narrow := make([]map[string]bool, len(decls))
	for i := range decls {
		count[i] = map[string]int{}
		narrow[i] = map[string]bool{}
	}
	note := func(pos syntax.Pos, names []*syntax.Ident, values []syntax.Expr) {
		d := innermostIndex(decls, pos)
		if d < 0 || len(names) != 1 || len(values) != 1 {
			return
		}
		name := names[0].Name
		count[d][name]++
		narrow[d][name] = narrowValue(values[0])
	}
	syntax.Inspect(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.VarDecl:
			for _, spec := range n.Specs {
				if len(spec.Values) == 0 {
					continue
				}
				note(n.Pos(), spec.Names, spec.Values)
			}
		case *syntax.AssignStmt:
			if len(n.Lhs) != len(n.Rhs) || len(n.Rhs) == 0 {
				return true
			}
			ids := make([]*syntax.Ident, len(n.Lhs))
			for i, lhs := range n.Lhs {
				id, ok := unparen(lhs).(*syntax.Ident)
				if !ok {
					return true
				}
				ids[i] = id
			}
			for i, id := range ids {
				note(n.Pos(), []*syntax.Ident{id}, []syntax.Expr{n.Rhs[i]})
			}
		}
		return true
	})
	sets := make([]map[string]bool, len(decls))
	for d := range decls {
		set := map[string]bool{}
		for name, n := range count[d] {
			if n == 1 && narrow[d][name] {
				set[name] = true
			}
		}
		sets[d] = set
	}
	return func(p syntax.Pos) map[string]bool {
		if d := innermostIndex(decls, p); d >= 0 {
			return sets[d]
		}
		return nil
	}
}

// unparen strips parenthesised expressions, and returns nil for nil.
func unparen(x syntax.Expr) syntax.Expr {
	for {
		switch p := x.(type) {
		case nil:
			return nil
		case *syntax.ParenExpr:
			x = p.X
		default:
			return x
		}
	}
}

// ---------------------------------------------------------------- corpora

// Corpus is the parsed production and oracle programs.
type Corpus struct {
	Prod        []*syntax.File
	Oracle      []*syntax.File
	ProdFiles   []string
	OracleFiles []string
}

// prodDirs are the directories whose .ergo files are production: the
// compiler, the standard library, the modules and the example programs.
// Any testdata directory below them is a fixture, not production.
var prodDirs = []string{"compiler", "std", "modules", "examples"}

// Load parses the production corpus from the repository at root and the
// oracle corpus from the agree-programs list, every *_agree_test.go string
// under internal/selfhostcheck, and each of extras (generated programs such
// as srcgen's, the shape counter's missing half).
func Load(root string, extras []string) (*Corpus, error) {
	c := &Corpus{}
	var prod []string
	for _, dir := range prodDirs {
		files, err := walkErgo(filepath.Join(root, dir), true)
		if err != nil {
			return nil, err
		}
		prod = append(prod, files...)
	}
	c.ProdFiles = prod
	files, err := parsePaths(prod)
	if err != nil {
		return nil, err
	}
	c.Prod = files

	var oracle []string
	agreed, err := agreePaths(root)
	if err != nil {
		return nil, err
	}
	oracle = append(oracle, agreed...)
	for _, dir := range extras {
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		more, err := walkErgo(dir, false)
		if err != nil {
			return nil, err
		}
		oracle = append(oracle, more...)
	}
	c.OracleFiles = oracle
	files, err = parsePaths(oracle)
	if err != nil {
		return nil, err
	}
	c.Oracle = files

	embedded, err := embeddedSources(root)
	if err != nil {
		return nil, err
	}
	for _, src := range embedded {
		f, err := syntax.Parse(src)
		if err != nil || len(f.Decls) == 0 {
			continue
		}
		c.Oracle = append(c.Oracle, f)
		c.OracleFiles = append(c.OracleFiles, "<embedded>")
	}
	return c, nil
}

// parsePaths parses the sources at paths and returns the files, or the
// first file's parse error.
func parsePaths(paths []string) ([]*syntax.File, error) {
	srcs := make([]string, len(paths))
	for i, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		srcs[i] = string(data)
	}
	files, errs := syntax.ParseFiles(srcs)
	for i, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("%s: %w", paths[i], err)
		}
	}
	return files, nil
}

// walkErgo lists the .ergo files under dir in lexical order. With
// skipTestdata, a directory named testdata is not entered.
func walkErgo(dir string, skipTestdata bool) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir && (d.Name() == ".git" || d.Name() == "node_modules" || skipTestdata && d.Name() == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".ergo") {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// agreePaths reads compiler/nb2/testdata/agree-programs.txt: one NAME=PATH
// per line, the path from the repository root, comments and blank lines
// skipped.
func agreePaths(root string) ([]string, error) {
	name := filepath.Join(root, "compiler", "nb2", "testdata", "agree-programs.txt")
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		_, path, ok := strings.Cut(line, "=")
		if !ok || path == "" {
			return nil, fmt.Errorf("%s:%d: want NAME=PATH, got %q", name, i+1, line)
		}
		out = append(out, filepath.Join(root, filepath.FromSlash(path)))
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no programs", name)
	}
	return out, nil
}

// embeddedSources reads the Ergo programs written as raw strings in the
// oracle tests under internal/selfhostcheck. Only multi-line strings are
// candidates; Load parses each and counts the ones that are a program.
func embeddedSources(root string) ([]string, error) {
	globs, err := filepath.Glob(filepath.Join(root, "internal", "selfhostcheck", "*_agree_test.go"))
	if err != nil {
		return nil, err
	}
	sort.Strings(globs)
	var out []string
	for _, name := range globs {
		src, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
		if err != nil {
			return nil, err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil || !strings.Contains(s, "\n") {
				return true
			}
			out = append(out, s)
			return true
		})
	}
	return out, nil
}
