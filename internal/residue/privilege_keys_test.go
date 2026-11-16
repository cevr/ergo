package residue_test

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestNoNewPrivilegeKeys holds the rule "the standard library has no
// privileges over user space" (NORTH_STAR.md, Owner rules; owner,
// 2026-11-12 and 2026-11-16) for the compiler's source. A privilege key is
// a place where the compiler can tell one package or declaration from
// another by something other than what its source declares. The test
// reads the non-test Go files of privilegeScanDirs and reports each key
// as `file:function kind key` (a method as Recv.Name; a package-level var
// by its name). Kinds:
//
//   - mark: a call of Std(), Trusted() or Host(); in the checker, a read
//     of the field std or trusted; a use of internal/sketch/std's Go API
//     (std.Packages, std.PreludePath, …). The key is the mark.
//   - flag: a read of a derived flag, a bool function, field or variable
//     whose value depends on a mark. The set is computed to a fixed point
//     over the scan (a bool function that returns a mark or a flag; a bool
//     field or variable assigned from one, directly or through a local)
//     and printed. The key is the flag's name, so a new flag is a new key.
//   - name: a comparison (==, !=, a switch case, strings.HasPrefix,
//     HasSuffix, TrimPrefix, TrimSuffix, Cut, CutPrefix, CutSuffix,
//     EqualFold, slices.Contains over a literal list) of a name text with a
//     string constant; and a "pkg.Name" constant of a std package compared
//     with anything. A name text is a .Name or .Path selector (not of a
//     call's result), an Extern.Target.Value, a result of Split(), or a
//     local or concatenation that holds one. Constants are followed through
//     package and imported constants. The key is the constant. "", "_",
//     "main" and Go's predeclared names are no keys: the language defines
//     them.
//   - built: a concatenation of a name text with a string constant that
//     reaches, directly or through a local, an argument of runtimeBody,
//     runtimeCall, opBody or a function of runtime/v1 or runtime/rt: a body
//     name built from a convention. The key is the constant.
//   - runtime: any selector on runtime/v1 or runtime/rt outside the two
//     body-contract files. The key is the member.
//   - table: a map or slice literal whose keys (or elements) are all
//     string constants that name something: "pkg.Name" (a std or a Go
//     library name), a runtime/v1 body name or a std package path. Tables
//     in runtime/v1 count too. One key per entry.
//
// Each key is a row of testdata/privilege-keys.txt,
// `class<TAB>file:function<TAB>kind<TAB>key<TAB>reason<TAB>until`, with a
// class the test checks (privilegeClassProblems): language (a reader of a
// predeclared name on the list of docs/spec/stdlib.md, Std is ordinary),
// seam (a file on that section's seam list, and no differs row of
// internal/sketch/std/testdata/std-copy.txt names the function),
// contract (a body-contract file), provider (a file on the section's
// provider list, reading runtime/v1), go-boundary (a reviewed fact about a
// Go library function; until is LF0 or LF2), debt (anything else; until
// names a unit, and its reason is its own). A hit with no row fails; a row
// with no hit fails (stale). A debt or go-boundary row the inventory did
// not hold when the file was first committed fails unless docs/decisions.md
// holds `Privilege admitted: <file:function> <key>, <date>, <who>: <reason>`:
// no row joins by an edit of the test.
//
// It reads source, so a decision through a non-bool value derived from a
// mark, or a name passed through a parameter, passes it. The copy
// property (TestStdCopyAgrees) is the proof; this rule is the early
// warning.
func TestNoNewPrivilegeKeys(t *testing.T) {
	repo := specRoot(t)
	scan, err := scanPrivilegeKeys(repo, privilegeScanDirs)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range scan.outside {
		t.Errorf("%s imports internal/sketch/check and is not on privilegeScanDirs: a compiler package joins the scan", d)
	}
	t.Logf("derived flags: %s", strings.Join(scan.flags, " "))
	rows := readPrivilegeKeys(t, filepath.Join(repo, privilegeKeysFile))
	lists := readStdOrdinary(t, repo)
	differs := copyDiffers(t, repo)
	base, ok := privilegeBaseline(t, repo)
	if !ok {
		t.Logf("%s is not committed yet: every row is the baseline", privilegeKeysFile)
	}
	admitted := readAdmissions(t, repo)
	for _, p := range privilegeProblems(scan.hits, rows, lists, differs, base, admitted) {
		t.Error(p)
	}
}

const (
	privilegeKeysFile = "internal/residue/testdata/privilege-keys.txt"
	modulePath        = "ergo.local/prototype/"
	checkImportPath   = modulePath + "internal/sketch/check"
	stdImportPath     = modulePath + "internal/sketch/std"
	v1ImportPath      = modulePath + "runtime/v1"
	rtImportPath      = modulePath + "runtime/rt"
	// bodyContractFile reads the facts of the body an extern names, for an
	// extern of any package (check.BodyOf); lowerContractFile is the
	// lowering's read of the same facts. Their runtime/v1 reads key on the
	// declaration's target, not on std.
	bodyContractFile  = "internal/sketch/check/body.go"
	lowerContractFile = "internal/sketch/lower/bodycontract.go"
)

// privilegeScanDirs are the packages the rule reads, with their
// subpackages: every directory that imports internal/sketch/check.
var privilegeScanDirs = []string{
	"cmd/ergo", "docs/research/pattern-bench/gen", "internal/bindc",
	"internal/cligen", "internal/experimental/irspike", "internal/gobind",
	"internal/mcpgen", "internal/rpcgen", "internal/sketch/api",
	"internal/sketch/build", "internal/sketch/check", "internal/sketch/derive",
	"internal/sketch/eval", "internal/sketch/exportgen", "internal/sketch/facts",
	"internal/sketch/fix", "internal/sketch/format", "internal/sketch/lint",
	"internal/sketch/lower", "internal/sketch/machinegraph",
	"internal/sketch/testplan", "internal/sketchfront", "internal/tsproj",
	"scripts/examples",
}

// privHit is one key: `file:function`, its kind and the key.
type privHit struct{ fn, kind, key string }

func (h privHit) String() string { return h.fn + " " + h.kind + " " + strconv.Quote(h.key) }

type privScan struct {
	hits    map[privHit]bool
	flags   []string
	outside []string
}

// goPkg is a directory's parsed non-test files and its string constants.
type goPkg struct {
	files  map[string]*ast.File
	consts map[string]constDecl
}

type constDecl struct {
	x       ast.Expr
	imports map[string]string
}

type privScanner struct {
	repo     string
	fset     *token.FileSet
	pkgs     map[string]*goPkg
	stdPaths map[string]bool
	bodies   map[string]bool
	flags    map[string]string
	hits     map[privHit]bool
}

// scanPrivilegeKeys scans the tracked non-test Go files under dirs of the
// checkout at repo, and runtime/v1's tables.
func scanPrivilegeKeys(repo string, dirs []string) (privScan, error) {
	all, err := gitFiles(repo, "*.go")
	if err != nil {
		return privScan{}, err
	}
	s := &privScanner{repo: repo, fset: token.NewFileSet(), pkgs: map[string]*goPkg{}, flags: map[string]string{}, hits: map[privHit]bool{}}
	if s.stdPaths, err = stdPackagePaths(repo); err != nil {
		return privScan{}, err
	}
	if s.bodies, err = runtimeBodyNames(repo); err != nil {
		return privScan{}, err
	}
	outside := map[string]bool{}
	var scanned []string
	for _, name := range all {
		if strings.HasSuffix(name, "_test.go") || slices.Contains(strings.Split(name, "/"), "testdata") {
			continue
		}
		in := slices.ContainsFunc(dirs, func(d string) bool { return name == d || strings.HasPrefix(name, d+"/") })
		if !in {
			f, err := parser.ParseFile(s.fset, name, s.read(name), parser.ImportsOnly)
			if err != nil {
				return privScan{}, err
			}
			if slices.Contains(slices.Collect(mapValues(fileImports(f))), checkImportPath) {
				outside[path.Dir(name)] = true
			}
			continue
		}
		scanned = append(scanned, name)
	}
	for _, name := range scanned {
		f, err := parser.ParseFile(s.fset, name, s.read(name), parser.SkipObjectResolution)
		if err != nil {
			return privScan{}, err
		}
		s.pkg(path.Dir(name)).files[name] = f
	}
	s.deriveFlags(scanned)
	for _, name := range scanned {
		f := s.pkgs[path.Dir(name)].files[name]
		s.file(name, f, true)
	}
	v1, err := gitFiles(repo, "runtime/v1/*.go")
	if err != nil {
		return privScan{}, err
	}
	for _, name := range v1 {
		if strings.HasSuffix(name, "_test.go") || strings.Contains(strings.TrimPrefix(name, "runtime/v1/"), "/") {
			continue
		}
		f, err := parser.ParseFile(s.fset, name, s.read(name), parser.SkipObjectResolution)
		if err != nil {
			return privScan{}, err
		}
		s.pkg(path.Dir(name)).files[name] = f
		s.file(name, f, false)
	}
	return privScan{hits: s.hits, flags: sortedKeys(s.flags), outside: sortedKeys(outside)}, nil
}

func mapValues(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for _, v := range m {
			if !yield(v) {
				return
			}
		}
	}
}

func gitFiles(repo, pattern string) ([]string, error) {
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", pattern)
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files %s: %v", pattern, err)
	}
	var out []string
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if name != "" {
			out = append(out, name)
		}
	}
	return out, nil
}

func (s *privScanner) read(name string) []byte {
	src, _ := os.ReadFile(filepath.Join(s.repo, name))
	return src
}

// pkg is the package of dir, its constants read on first use (an
// imported package of the module is read for its constants only).
func (s *privScanner) pkg(dir string) *goPkg {
	if p := s.pkgs[dir]; p != nil {
		return p
	}
	p := &goPkg{files: map[string]*ast.File{}, consts: map[string]constDecl{}}
	s.pkgs[dir] = p
	entries, _ := os.ReadDir(filepath.Join(s.repo, dir))
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(s.fset, dir+"/"+n, s.read(dir+"/"+n), parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		imports := fileImports(f)
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, id := range vs.Names {
					if i < len(vs.Values) {
						p.consts[id.Name] = constDecl{x: vs.Values[i], imports: imports}
					}
				}
			}
		}
	}
	return p
}

// str is the value of a string constant expression of dir: a literal, a
// constant of dir or of an imported package of the module, or a sum.
func (s *privScanner) str(dir string, imports map[string]string, x ast.Expr) (string, bool) {
	return s.strDepth(dir, imports, x, 0)
}

func (s *privScanner) strDepth(dir string, imports map[string]string, x ast.Expr, depth int) (string, bool) {
	if depth > 12 {
		return "", false
	}
	switch x := x.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(x.Value)
		return v, err == nil
	case *ast.ParenExpr:
		return s.strDepth(dir, imports, x.X, depth+1)
	case *ast.Ident:
		if c, ok := s.pkg(dir).consts[x.Name]; ok {
			return s.strDepth(dir, c.imports, c.x, depth+1)
		}
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		p, ok := imports[id.Name]
		if !ok || !strings.HasPrefix(p, modulePath) {
			return "", false
		}
		d := strings.TrimPrefix(p, modulePath)
		if c, ok := s.pkg(d).consts[x.Sel.Name]; ok {
			return s.strDepth(d, c.imports, c.x, depth+1)
		}
	case *ast.BinaryExpr:
		if x.Op != token.ADD {
			return "", false
		}
		a, ok := s.strDepth(dir, imports, x.X, depth+1)
		if !ok {
			return "", false
		}
		b, ok := s.strDepth(dir, imports, x.Y, depth+1)
		return a + b, ok
	}
	return "", false
}

// funcs calls visit for each function body of f (a method as Recv.Name)
// and each package-level var's value (by the var's name).
func funcs(f *ast.File, visit func(fn string, body ast.Node)) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Body == nil {
				continue
			}
			fn := d.Name.Name
			if r := methodRecv(d); r != "" {
				fn = r + "." + fn
			}
			visit(fn, d.Body)
		case *ast.GenDecl:
			if d.Tok != token.VAR {
				continue
			}
			for _, spec := range d.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, n := range vs.Names {
					if i < len(vs.Values) {
						visit(n.Name, vs.Values[i])
					}
				}
			}
		}
	}
}

// markCalls are the methods of check.Package that read a mark. Host is
// not one: it tells a Go package (import go) from an Ergo one, which any
// module reaches alike.
var markCalls = []string{"Std", "Trusted"}

// markOf is the mark x reads, or "".
func (s *privScanner) markOf(dir string, imports map[string]string, x ast.Node) string {
	switch x := x.(type) {
	case *ast.CallExpr:
		if sel, ok := x.Fun.(*ast.SelectorExpr); ok && len(x.Args) == 0 && slices.Contains(markCalls, sel.Sel.Name) {
			if id, ok := sel.X.(*ast.Ident); !ok || imports[id.Name] == "" {
				return sel.Sel.Name + "()"
			}
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && imports[id.Name] != "" {
			if imports[id.Name] == stdImportPath {
				return "std." + x.Sel.Name
			}
			return ""
		}
		if strings.HasPrefix(dir, "internal/sketch/check") && (x.Sel.Name == "std" || x.Sel.Name == "trusted") {
			return "." + x.Sel.Name
		}
	}
	return ""
}

// flagOf is the derived flag x reads, or "".
// A flag is a function or method (read by a call), a struct field (read
// by a selector) or a package-level variable (read by its name).
func (s *privScanner) flagOf(dir string, imports map[string]string, x ast.Node) string {
	switch x := x.(type) {
	case *ast.CallExpr:
		switch f := x.Fun.(type) {
		case *ast.Ident:
			if s.flags[flagKey(dir, f.Name)] == flagFunc {
				return f.Name
			}
		case *ast.SelectorExpr:
			if id, ok := f.X.(*ast.Ident); ok && imports[id.Name] != "" && imports[id.Name] != checkImportPath {
				return ""
			}
			if s.flags[flagKey(dir, f.Sel.Name)] == flagFunc {
				return f.Sel.Name
			}
		}
	case *ast.Ident:
		if s.flags[flagKey(dir, x.Name)] == flagVar {
			return x.Name
		}
	case *ast.SelectorExpr:
		if _, ok := x.X.(*ast.Ident); ok && imports[x.X.(*ast.Ident).Name] != "" {
			return ""
		}
		if s.flags[flagKey(dir, x.Sel.Name)] == flagField {
			return x.Sel.Name
		}
	}
	return ""
}

// flagKey names a flag: an exported name across the scan, an unexported
// one in its directory.
func flagKey(dir, name string) string {
	if ast.IsExported(name) {
		return name
	}
	return dir + ":" + name
}

// declaredFlags are the flags whose tie to std the source does not show:
// each says "this package has no source in the unit", which only a
// package the compiler ships has (lower/canon.go, sources). The closure
// starts from them and the marks. funcDecl.library is no flag: it is
// "declared in another package" (f.Pkg != l.pkg), a user library's too.
var declaredFlags = map[string]string{
	"internal/sketch/lower:isSourced": flagFunc,
	"internal/sketch/lower:sourced":   flagField,
	"internal/sketch/lower:stdLets":   flagField,
}

const (
	flagFunc  = "func"
	flagField = "field"
	flagVar   = "var"
)

// deriveFlags computes the derived flags to a fixed point.
func (s *privScanner) deriveFlags(files []string) {
	// A field is read by its name alone, with no type, so only a name that
	// every struct of its scope declares bool can be a flag.
	fieldKinds := map[string]int{}
	boolFields := map[string]bool{}
	type boolFunc struct {
		name, dir string
		imports   map[string]string
		body      *ast.BlockStmt
	}
	var boolFuncs []boolFunc
	for _, name := range files {
		f := s.pkgs[path.Dir(name)].files[name]
		imports := fileImports(f)
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.StructType:
				for _, fl := range n.Fields.List {
					kind := 2
					if id, ok := fl.Type.(*ast.Ident); ok && id.Name == "bool" {
						kind = 1
					}
					for _, nm := range fl.Names {
						fieldKinds[flagKey(path.Dir(name), nm.Name)] |= kind
					}
				}
			case *ast.FuncDecl:
				r := n.Type.Results
				if n.Body != nil && r != nil && len(r.List) == 1 && len(r.List[0].Names) <= 1 {
					if id, ok := r.List[0].Type.(*ast.Ident); ok && id.Name == "bool" && !slices.Contains(markCalls, n.Name.Name) {
						boolFuncs = append(boolFuncs, boolFunc{n.Name.Name, path.Dir(name), imports, n.Body})
					}
				}
			}
			return true
		})
	}
	for k, kind := range fieldKinds {
		boolFields[k] = kind == 1
	}
	for k, kind := range declaredFlags {
		s.flags[k] = kind
	}
	for changed := true; changed; {
		changed = false
		add := func(dir, n, kind string) {
			if slices.Contains(markCalls, n) || strings.HasPrefix(dir, "internal/sketch/check") && (n == "std" || n == "trusted") {
				return // a mark, not a flag
			}
			n = flagKey(dir, n)
			if s.flags[n] == "" {
				s.flags[n] = kind
				changed = true
			}
		}
		for _, bf := range boolFuncs {
			if s.flags[flagKey(bf.dir, bf.name)] != "" {
				continue
			}
			tainted := s.taintedLocals(bf.dir, bf.imports, bf.body)
			ast.Inspect(bf.body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					return false
				}
				if r, ok := n.(*ast.ReturnStmt); ok {
					for _, x := range r.Results {
						if s.derives(bf.dir, bf.imports, tainted, x) {
							add(bf.dir, bf.name, flagFunc)
						}
					}
				}
				return true
			})
		}
		for _, name := range files {
			dir := path.Dir(name)
			f := s.pkgs[dir].files[name]
			imports := fileImports(f)
			funcs(f, func(fn string, body ast.Node) {
				tainted := s.taintedLocals(dir, imports, body)
				ast.Inspect(body, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.AssignStmt:
						if len(n.Lhs) != len(n.Rhs) {
							return true
						}
						for i, l := range n.Lhs {
							if sel, ok := l.(*ast.SelectorExpr); ok && boolFields[flagKey(dir, sel.Sel.Name)] && s.derives(dir, imports, tainted, n.Rhs[i]) {
								add(dir, sel.Sel.Name, flagField)
							}
						}
					case *ast.KeyValueExpr:
						if id, ok := n.Key.(*ast.Ident); ok && boolFields[flagKey(dir, id.Name)] && s.derives(dir, imports, tainted, n.Value) {
							add(dir, id.Name, flagField)
						}
					}
					return true
				})
			})
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, spec := range gd.Specs {
					vs := spec.(*ast.ValueSpec)
					for i, nm := range vs.Names {
						if i < len(vs.Values) && s.derives(dir, imports, nil, vs.Values[i]) {
							if id, ok := vs.Type.(*ast.Ident); ok && id.Name == "bool" || vs.Type == nil && boolExpr(vs.Values[i]) {
								add(dir, nm.Name, flagVar)
							}
						}
					}
				}
			}
		}
	}
}

// boolExpr reports an expression whose value is a bool by its form.
func boolExpr(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.ParenExpr:
		return boolExpr(x.X)
	case *ast.UnaryExpr:
		return x.Op == token.NOT
	case *ast.BinaryExpr:
		switch x.Op {
		case token.LAND, token.LOR, token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
			return true
		}
	}
	return false
}

// taintedLocals are the locals of body assigned from a mark or a flag.
// A local any assignment of which is not derived is not tainted: a name
// such as ok is reused.
func (s *privScanner) taintedLocals(dir string, imports map[string]string, body ast.Node) map[string]bool {
	out, clean := map[string]bool{}, map[string]bool{}
	for changed := true; changed; {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			a, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for i, l := range a.Lhs {
				id, ok := l.(*ast.Ident)
				if !ok || clean[id.Name] {
					continue
				}
				if len(a.Lhs) == len(a.Rhs) && s.derives(dir, imports, out, a.Rhs[i]) {
					if !out[id.Name] {
						out[id.Name], changed = true, true
					}
				} else {
					clean[id.Name], changed = true, true
					delete(out, id.Name)
				}
			}
			return true
		})
	}
	return out
}

// derives reports that x reads a mark, a flag or a tainted local.
func (s *privScanner) derives(dir string, imports map[string]string, tainted map[string]bool, x ast.Node) bool {
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if found {
			return false
		}
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if s.markOf(dir, imports, n) != "" || s.flagOf(dir, imports, n) != "" {
			found = true
		}
		if id, ok := n.(*ast.Ident); ok && tainted[id.Name] {
			found = true
		}
		return !found
	})
	return found
}

// file adds the keys of f. compiler is false for runtime/v1, whose
// tables alone are read.
func (s *privScanner) file(name string, f *ast.File, compiler bool) {
	dir := path.Dir(name)
	imports := fileImports(f)
	funcs(f, func(fn string, body ast.Node) {
		w := &fnWalk{s: s, dir: dir, imports: imports, fn: name + ":" + fn, names: map[string]bool{}, built: map[string][]string{}, top: body, consts: map[string]string{}}
		w.contract = name == bodyContractFile || name == lowerContractFile
		if !compiler {
			ast.Inspect(body, func(n ast.Node) bool {
				w.table(n)
				return true
			})
			return
		}
		ast.Inspect(body, w.visit)
	})
}

// fnWalk scans one function, in source order.
type fnWalk struct {
	s        *privScanner
	dir      string
	imports  map[string]string
	fn       string
	contract bool
	// top is the function body, or a package-level variable's value.
	top ast.Node
	// names are the locals that hold a name text; built, the locals that
	// hold a built name, with its constants.
	names map[string]bool
	built map[string][]string
	// consts are the function's own string constants.
	consts map[string]string
}

func (w *fnWalk) hit(kind, key string) { w.s.hits[privHit{w.fn, kind, key}] = true }

func (w *fnWalk) str(x ast.Expr) (string, bool) {
	if id, ok := x.(*ast.Ident); ok {
		if v, ok := w.consts[id.Name]; ok {
			return v, true
		}
	}
	return w.s.str(w.dir, w.imports, x)
}

var stringsCompare = []string{"HasPrefix", "HasSuffix", "TrimPrefix", "TrimSuffix", "Cut", "CutPrefix", "CutSuffix", "EqualFold"}

func (w *fnWalk) pkgCall(x ast.Expr, importPath string, names ...string) (string, bool) {
	sel, ok := x.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || w.imports[id.Name] != importPath {
		return "", false
	}
	return sel.Sel.Name, len(names) == 0 || slices.Contains(names, sel.Sel.Name)
}

func (w *fnWalk) visit(n ast.Node) bool {
	if n == nil {
		return false
	}
	if m := w.s.markOf(w.dir, w.imports, n); m != "" {
		w.hit("mark", m)
	}
	if fl := w.s.flagOf(w.dir, w.imports, n); fl != "" {
		w.hit("flag", fl)
	}
	w.table(n)
	switch n := n.(type) {
	case *ast.GenDecl:
		if n.Tok == token.CONST {
			for _, spec := range n.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, id := range vs.Names {
					if i < len(vs.Values) {
						if v, ok := w.str(vs.Values[i]); ok {
							w.consts[id.Name] = v
						}
					}
				}
			}
			return false
		}
	case *ast.AssignStmt:
		w.assign(n.Lhs, n.Rhs)
	case *ast.ValueSpec:
		lhs := make([]ast.Expr, len(n.Names))
		for i, id := range n.Names {
			lhs[i] = id
		}
		w.assign(lhs, n.Values)
	case *ast.SelectorExpr:
		if id, ok := n.X.(*ast.Ident); ok && !w.contract {
			if p := w.imports[id.Name]; p == v1ImportPath || p == rtImportPath {
				w.hit("runtime", path.Base(p)+"."+n.Sel.Name)
			}
		}
	case *ast.BinaryExpr:
		if n.Op == token.EQL || n.Op == token.NEQ {
			w.compare(n.X, n.Y)
			w.compare(n.Y, n.X)
		}
	case *ast.SwitchStmt:
		for _, c := range n.Body.List {
			for _, e := range c.(*ast.CaseClause).List {
				if n.Tag != nil {
					w.compare(e, n.Tag)
				} else if v, ok := w.str(e); ok && w.s.stdQualified(v) {
					w.hit("name", v)
				}
			}
		}
	case *ast.CallExpr:
		w.call(n)
	}
	return true
}

// compare reports c, a constant, compared with other.
func (w *fnWalk) compare(c, other ast.Expr) {
	v, ok := w.str(c)
	if !ok {
		return
	}
	if w.s.stdQualified(v) || w.nameText(other) && !nameExempt(v) {
		w.hit("name", v)
	}
}

// nameExempt are the constants that are no keys: those the language
// defines ("_", "main", Go's predeclared names), and those that cannot
// name a declaration or a package (a separator, a file name).
func nameExempt(v string) bool {
	return v == "_" || v == "main" || v == "init" || types.Universe.Lookup(v) != nil || !nameConstRE.MatchString(v) && !strings.Contains(v, "ergo.local")
}

// nameConstRE matches a constant that can name something: an identifier,
// a package path (with a trailing slash for a prefix) or a qualified name.
var nameConstRE = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*|[a-z][a-z0-9_]*(?:/[a-z0-9_]+)*/?|[a-z][a-z0-9_]*(?:/[a-z0-9_]+)*\.[A-Z][A-Za-z0-9_]*(?:\.[A-Za-z0-9_]+)?)$`)

func (w *fnWalk) call(n *ast.CallExpr) {
	if name, ok := w.pkgCall(n.Fun, "strings", stringsCompare...); ok && len(n.Args) == 2 {
		_ = name
		if w.nameText(n.Args[0]) {
			if v, ok := w.str(n.Args[1]); ok && !nameExempt(v) {
				w.hit("name", v)
			}
		}
	}
	if _, ok := w.pkgCall(n.Fun, "slices", "Contains"); ok && len(n.Args) == 2 && w.nameText(n.Args[1]) {
		if lit, ok := n.Args[0].(*ast.CompositeLit); ok {
			for _, e := range lit.Elts {
				if v, ok := w.str(e); ok && !nameExempt(v) {
					w.hit("name", v)
				}
			}
		}
	}
	sink := false
	switch f := n.Fun.(type) {
	case *ast.Ident:
		sink = slices.Contains(bodySinks, f.Name)
	case *ast.SelectorExpr:
		sink = slices.Contains(bodySinks, f.Sel.Name)
		if id, ok := f.X.(*ast.Ident); ok && (w.imports[id.Name] == v1ImportPath || w.imports[id.Name] == rtImportPath) {
			sink = true
		}
	}
	if sink {
		for _, a := range n.Args {
			for _, k := range w.builtKeys(a) {
				w.hit("built", k)
			}
		}
	}
}

// bodySinks are the lowering's functions that find a runtime body by its
// name.
var bodySinks = []string{"runtimeBody", "runtimeCall", "opBody"}

// assign carries name texts and built names into locals.
func (w *fnWalk) assign(lhs, rhs []ast.Expr) {
	if len(rhs) == 1 && len(lhs) > 1 {
		if c, ok := rhs[0].(*ast.CallExpr); ok && len(c.Args) == 0 {
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Split" {
				for _, l := range lhs {
					if id, ok := l.(*ast.Ident); ok {
						w.names[id.Name] = true
					}
				}
			}
		}
		return
	}
	if len(lhs) != len(rhs) {
		return
	}
	for i, l := range lhs {
		id, ok := l.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		names, built := w.nameText(rhs[i]), w.builtKeys(rhs[i])
		w.names[id.Name] = names
		if len(built) > 0 {
			w.built[id.Name] = built
		} else {
			delete(w.built, id.Name)
		}
	}
}

// nameText reports an expression that holds a declaration's name text.
func (w *fnWalk) nameText(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.ParenExpr:
		return w.nameText(x.X)
	case *ast.Ident:
		return w.names[x.Name]
	case *ast.SelectorExpr:
		if x.Sel.Name == "Name" || x.Sel.Name == "Path" {
			_, call := x.X.(*ast.CallExpr)
			return !call
		}
		if inner, ok := x.X.(*ast.SelectorExpr); ok && x.Sel.Name == "Value" && inner.Sel.Name == "Target" {
			return true
		}
	case *ast.BinaryExpr:
		return x.Op == token.ADD && (w.nameText(x.X) || w.nameText(x.Y))
	case *ast.CallExpr:
		if _, ok := w.pkgCall(x.Fun, "strings", "TrimPrefix", "TrimSuffix", "ToLower", "ToUpper", "TrimSpace"); ok && len(x.Args) > 0 {
			return w.nameText(x.Args[0])
		}
	}
	return false
}

// builtKeys are the constants of a body name built from a name text, or
// nil.
func (w *fnWalk) builtKeys(x ast.Expr) []string {
	if id, ok := x.(*ast.Ident); ok {
		return w.built[id.Name]
	}
	var consts []string
	named := false
	var flat func(x ast.Expr)
	flat = func(x ast.Expr) {
		switch y := x.(type) {
		case *ast.ParenExpr:
			flat(y.X)
			return
		case *ast.BinaryExpr:
			if y.Op == token.ADD {
				if _, ok := w.str(y); ok {
					break
				}
				flat(y.X)
				flat(y.Y)
				return
			}
		case *ast.CallExpr:
			if _, ok := w.pkgCall(y.Fun, "strings", "TrimPrefix", "TrimSuffix"); ok && len(y.Args) == 2 {
				named = true
				if v, ok := w.str(y.Args[1]); ok {
					consts = append(consts, v)
				}
				return
			}
		}
		if v, ok := w.str(x); ok {
			consts = append(consts, v)
		} else if w.nameText(x) {
			named = true
		}
	}
	b, ok := x.(*ast.BinaryExpr)
	if !ok || b.Op != token.ADD {
		if c, ok := x.(*ast.CallExpr); !ok || len(c.Args) != 2 {
			return nil
		}
	}
	flat(x)
	if !named || len(consts) == 0 {
		return nil
	}
	return consts
}

// table adds the entries of a literal table keyed by names.
func (w *fnWalk) table(n ast.Node) {
	lit, ok := n.(*ast.CompositeLit)
	if !ok {
		return
	}
	// A map is a table; a list is one when it is a package-level variable
	// or holds qualified names only (an import list a generator writes is
	// not).
	_, isMap := lit.Type.(*ast.MapType)
	if _, isList := lit.Type.(*ast.ArrayType); !isMap && !isList {
		return
	}
	var keys []string
	qualified := true
	for _, e := range lit.Elts {
		k := e
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			k = kv.Key
		}
		v, ok := w.str(k)
		if !ok || !w.s.nameLike(v) {
			return
		}
		qualified = qualified && qualifiedRE.MatchString(v)
		keys = append(keys, v)
	}
	if !isMap && n != w.top && (!qualified || len(keys) < 2) {
		return
	}
	for _, k := range keys {
		w.hit("table", k)
	}
}

// qualifiedRE matches "pkg.Name" or "pkg.Type.Op": a std or Go library
// name.
var qualifiedRE = regexp.MustCompile(`^([a-z][a-z0-9_]*(?:/[a-z0-9_]+)*)\.([A-Z][A-Za-z0-9_]*)(\.[A-Za-z0-9_]+)?$`)

// nameLike reports a constant that names a declaration: a qualified name,
// a runtime/v1 body or a std package.
func (s *privScanner) nameLike(v string) bool {
	return qualifiedRE.MatchString(v) || s.bodies[v] || s.stdPaths[v]
}

// stdQualified reports "P.Name" (or "P.Type.Op") whose P is a std package.
func (s *privScanner) stdQualified(v string) bool {
	m := qualifiedRE.FindStringSubmatch(v)
	return m != nil && s.stdPaths[m[1]]
}

// stdPackagePaths are the import paths of the std packages: the
// directories under internal/sketch/std that hold .ergo files, and the
// prelude.
func stdPackagePaths(repo string) (map[string]bool, error) {
	list, err := gitFiles(repo, "internal/sketch/std/*.ergo")
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{"prelude": true}
	for _, name := range list {
		if strings.Contains(name, "/testdata/") {
			continue
		}
		if rel := strings.TrimPrefix(path.Dir(name), "internal/sketch/std"); rel != "" {
			paths[strings.TrimPrefix(rel, "/")] = true
		}
	}
	return paths, nil
}

// runtimeBodyNames are the names a runtime/v1 Go body is bound by: each
// exported function, and each exported method as Recv.Method.
func runtimeBodyNames(repo string) (map[string]bool, error) {
	list, err := gitFiles(repo, "runtime/v1/*.go")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	fset := token.NewFileSet()
	for _, name := range list {
		if strings.HasSuffix(name, "_test.go") || strings.Contains(strings.TrimPrefix(name, "runtime/v1/"), "/") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(repo, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || !fd.Name.IsExported() {
				continue
			}
			if recv := methodRecv(fd); recv != "" {
				out[recv+"."+fd.Name.Name] = true
			} else {
				out[fd.Name.Name] = true
			}
		}
	}
	return out, nil
}

// methodRecv is the receiver type's name of a method, or "".
func methodRecv(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) != 1 {
		return ""
	}
	typ := fd.Recv.List[0].Type
	if s, ok := typ.(*ast.StarExpr); ok {
		typ = s.X
	}
	if ix, ok := typ.(*ast.IndexExpr); ok {
		typ = ix.X
	}
	if ix, ok := typ.(*ast.IndexListExpr); ok {
		typ = ix.X
	}
	if id, ok := typ.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// fileImports maps each import's local name in f to its path.
func fileImports(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, s := range f.Imports {
		p, _ := strconv.Unquote(s.Path.Value)
		name := path.Base(p)
		if s.Name != nil {
			name = s.Name.Name
		}
		out[name] = p
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// privRow is one row of testdata/privilege-keys.txt.
type privRow struct {
	class, reason, until string
	line                 int
}

var privClasses = []string{"language", "seam", "contract", "provider", "go-boundary", "debt"}

// readPrivilegeKeys reads the inventory, by key.
func readPrivilegeKeys(t *testing.T, file string) map[privHit]privRow {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rows, problems := parsePrivilegeKeys(string(data))
	for _, p := range problems {
		t.Errorf("%s:%s", privilegeKeysFile, p)
	}
	return rows
}

func parsePrivilegeKeys(text string) (map[privHit]privRow, []string) {
	out := map[privHit]privRow{}
	var problems []string
	sc := bufio.NewScanner(strings.NewReader(text))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := strings.Split(line, "\t")
		if len(p) != 6 || !slices.Contains(privClasses, p[0]) || p[1] == "" || p[2] == "" || strings.TrimSpace(p[4]) == "" || strings.TrimSpace(p[5]) == "" {
			problems = append(problems, fmt.Sprintf("%d: want `class<TAB>file:function<TAB>kind<TAB>key<TAB>reason<TAB>until`, class one of %v, got %q", n, privClasses, line))
			continue
		}
		key, err := strconv.Unquote(p[3])
		if err != nil {
			problems = append(problems, fmt.Sprintf("%d: the key %s is not a quoted Go string", n, p[3]))
			continue
		}
		h := privHit{p[1], p[2], key}
		if _, dup := out[h]; dup {
			problems = append(problems, fmt.Sprintf("%d: %s is listed twice", n, h))
		}
		out[h] = privRow{class: p[0], reason: p[4], until: p[5], line: n}
	}
	return out, problems
}

// privilegeBaseline is the inventory as the commit that added the file
// held it, or false when the file is not committed.
func privilegeBaseline(t *testing.T, repo string) (map[privHit]privRow, bool) {
	t.Helper()
	log := exec.Command("git", "--no-optional-locks", "log", "--diff-filter=A", "--format=%H", "--", privilegeKeysFile)
	log.Dir = repo
	out, err := log.Output()
	if err != nil {
		t.Fatalf("git log %s: %v", privilegeKeysFile, err)
	}
	commits := strings.Fields(string(out))
	if len(commits) == 0 {
		return nil, false
	}
	show := exec.Command("git", "--no-optional-locks", "show", commits[len(commits)-1]+":"+privilegeKeysFile)
	show.Dir = repo
	data, err := show.Output()
	if err != nil {
		t.Fatalf("git show: %v", err)
	}
	rows, _ := parsePrivilegeKeys(string(data))
	return rows, true
}

// admissionRE matches a line of docs/decisions.md that admits a new debt
// or go-boundary row.
var admissionRE = regexp.MustCompile(`Privilege admitted: (\S+) (.+?), (\d{4}-\d{2}-\d{2}), ([^:]+): (\S.*)`)

// readAdmissions are the admitted keys, as `file:function key`.
func readAdmissions(t *testing.T, repo string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, "docs/decisions.md"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, m := range admissionRE.FindAllStringSubmatch(string(data), -1) {
		out[m[1]+" "+m[2]] = true
	}
	return out
}

// stdOrdinary are the lists of docs/spec/stdlib.md's section "Std is
// ordinary": the seam files (item 1), the readers of predeclared names
// (item 2) and the provider files (item 3).
type stdOrdinary struct{ seam, readers, provider map[string]bool }

const stdOrdinaryHeading = "## Std is ordinary"

// stdOrdinarySpan matches a code span of a Go file or of a Go file's
// function.
var stdOrdinarySpan = regexp.MustCompile("`([a-z0-9_/]+\\.go)(?::([A-Za-z0-9_.]+))?`")

func readStdOrdinary(t *testing.T, repo string) stdOrdinary {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, "docs/spec/stdlib.md"))
	if err != nil {
		t.Fatal(err)
	}
	l := parseStdOrdinary(string(data))
	if len(l.seam) == 0 || len(l.provider) == 0 {
		t.Fatalf("docs/spec/stdlib.md: no section %q with a seam list and a provider list", stdOrdinaryHeading)
	}
	return l
}

var stdOrdinaryItem = regexp.MustCompile(`^(\d)\. \*\*`)

func parseStdOrdinary(text string) stdOrdinary {
	l := stdOrdinary{seam: map[string]bool{}, readers: map[string]bool{}, provider: map[string]bool{}}
	in, item := false, ""
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			in = strings.TrimSpace(line) == stdOrdinaryHeading
			continue
		}
		if !in {
			continue
		}
		if m := stdOrdinaryItem.FindStringSubmatch(line); m != nil {
			item = m[1]
		}
		for _, m := range stdOrdinarySpan.FindAllStringSubmatch(line, -1) {
			switch {
			case m[2] != "" && item == "2":
				l.readers[m[1]+":"+m[2]] = true
			case m[2] == "" && item == "1":
				l.seam[m[1]] = true
			case m[2] == "" && item == "3":
				l.provider[m[1]] = true
			}
		}
	}
	return l
}

// copyDiffers are the reasons of the differs rows of std-copy.txt.
func copyDiffers(t *testing.T, repo string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repo, "internal/sketch/std/testdata/std-copy.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		p := strings.Split(line, "\t")
		if len(p) >= 3 && p[1] == "differs" {
			_, reason, _ := strings.Cut(p[2], ": ") // after the stage
			out = append(out, reason)
		}
	}
	return out
}

// privilegeProblems compares the hits with the inventory and checks each
// row's class.
func privilegeProblems(hits map[privHit]bool, rows map[privHit]privRow, lists stdOrdinary, differs []string, base map[privHit]privRow, admitted map[string]bool) []string {
	var out []string
	var keys []privHit
	for h := range hits {
		keys = append(keys, h)
	}
	for h := range rows {
		if !hits[h] {
			keys = append(keys, h)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
	usedSeam, usedReader, usedProvider := map[string]bool{}, map[string]bool{}, map[string]bool{}
	debtReasons := map[string]string{}
	for _, h := range keys {
		row, listed := rows[h]
		if !listed {
			out = append(out, fmt.Sprintf("%s: a privilege key with no row of %s: decide by a declaration any module can write (NORTH_STAR.md, std has no privileges), or admit the key by a dated line of docs/decisions.md", h, privilegeKeysFile))
			continue
		}
		if !hits[h] {
			out = append(out, fmt.Sprintf("%s:%d lists %s (%s), which the source no longer holds: drop the row", privilegeKeysFile, row.line, h, row.class))
			continue
		}
		file, fn, _ := strings.Cut(h.fn, ":")
		short := fn[strings.LastIndex(fn, ".")+1:]
		switch row.class {
		case "language":
			usedReader[h.fn] = true
			if !lists.readers[h.fn] {
				out = append(out, fmt.Sprintf("%s is a language row, and docs/spec/stdlib.md (%s) does not list %s as a reader of a predeclared name", h, stdOrdinaryHeading, h.fn))
			}
		case "seam":
			usedSeam[file] = true
			if !lists.seam[file] {
				out = append(out, fmt.Sprintf("%s is a seam row, and %s is not on the seam list of docs/spec/stdlib.md (%s)", h, file, stdOrdinaryHeading))
			}
			for _, r := range differs {
				if regexp.MustCompile(`\b` + regexp.QuoteMeta(short) + `\b`).MatchString(r) {
					out = append(out, fmt.Sprintf("%s is a seam row, and std-copy.txt says a std package differs from its copy by %s (%q): the seam changes a meaning, so the row is debt", h, short, r))
					break
				}
			}
		case "contract":
			if file != bodyContractFile && file != lowerContractFile {
				out = append(out, fmt.Sprintf("%s is a contract row outside %s and %s", h, bodyContractFile, lowerContractFile))
			}
		case "provider":
			usedProvider[file] = true
			if !lists.provider[file] || h.kind != "runtime" {
				out = append(out, fmt.Sprintf("%s is a provider row: it must read runtime/v1 in a file of the provider list of docs/spec/stdlib.md (%s)", h, stdOrdinaryHeading))
			}
		case "go-boundary":
			if row.until != "LF0" && row.until != "LF2" {
				out = append(out, fmt.Sprintf("%s is a go-boundary row, and its until %q is not LF0 or LF2, the LAWFFI unit that turns it into a fact row any module can write", h, row.until))
			}
		case "debt":
			if row.until == "-" || slices.Contains([]string{"B19-NP", "B20-NP", "B21-NP"}, row.until) {
				out = append(out, fmt.Sprintf("%s is a debt row whose until %q names no unit that removes it", h, row.until))
			}
			if other, ok := debtReasons[row.reason]; ok && other != h.fn {
				out = append(out, fmt.Sprintf("%s is a debt row whose reason is %s's too: each debt states its own reason", h, other))
			}
			debtReasons[row.reason] = h.fn
		}
		if base != nil && (row.class == "debt" || row.class == "go-boundary") {
			if b, ok := base[h]; (!ok || b.class != row.class) && !admitted[h.fn+" "+strconv.Quote(h.key)] {
				out = append(out, fmt.Sprintf("%s is a %s row the inventory did not hold when it was first committed: admit it by a line of docs/decisions.md, `Privilege admitted: %s %s, <date>, <who>: <reason>`", h, row.class, h.fn, strconv.Quote(h.key)))
			}
		}
	}
	for _, f := range sortedKeys(lists.seam) {
		if !usedSeam[f] {
			out = append(out, fmt.Sprintf("docs/spec/stdlib.md (%s) lists the seam file %s, which no seam row names: drop it", stdOrdinaryHeading, f))
		}
	}
	for _, r := range sortedKeys(lists.readers) {
		if !usedReader[r] {
			out = append(out, fmt.Sprintf("docs/spec/stdlib.md (%s) lists the reader %s, which no language row names: drop it", stdOrdinaryHeading, r))
		}
	}
	for _, f := range sortedKeys(lists.provider) {
		if !usedProvider[f] {
			out = append(out, fmt.Sprintf("docs/spec/stdlib.md (%s) lists the provider file %s, which no provider row names: drop it", stdOrdinaryHeading, f))
		}
	}
	return out
}
