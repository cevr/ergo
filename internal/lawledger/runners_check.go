package lawledger

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// repoRunnerDirs are the packages whose Go tests run std laws (the
// runnerPackages of internal/stage0/stdlib/laws_test.go). Test
// TestRepoRunnersRestateCurrentStdSources parses their test files and
// holds every runner's Law.Statement to StdStatement in the fast tier,
// without building Go.
var repoRunnerDirs = []string{
	"internal/stage0/lower",
	"internal/stage0/stdlib",
	"internal/stage0/stdlib/pkgs",
	"runtime/v1",
	"runtime/v1/digest",
	"runtime/v1/exec",
	"runtime/v1/rand",
}

type goFile struct {
	path string
	src  []byte
	ast  *ast.File
	pkg  *goPkg
}

type declInfo struct {
	expr ast.Expr
	file *goFile
}

type funcInfo struct {
	decl *ast.FuncDecl
	file *goFile
}

type goPkg struct {
	dir       string
	name      string
	fset      *token.FileSet
	files     []*goFile
	decls     map[string]declInfo
	funcs     map[string]funcInfo
	cache     map[string]val
	resolving map[string]bool
}

type repoFiles struct {
	fset *token.FileSet
	pkgs []*goPkg
}

type litRef struct {
	file  *goFile
	start int
	end   int
	value string
}

type strVal struct {
	s       string
	ok      bool
	derived bool
	lit     *litRef
	reason  string
}

type lawSpec struct {
	stmt     strVal
	hasCheck bool
}

type lawsMap struct {
	entries map[string]lawSpec
	order   []string
	derived bool
	dynamic bool
	reason  string
}

type valMap struct {
	entries map[string]val
	order   []string
	derived bool
	dynamic bool
	reason  string
}

type stringsMap struct {
	entries map[string]strVal
	order   []string
	derived bool
	dynamic bool
	reason  string
}

type valKind int

const (
	vUnknown valKind = iota
	vString
	vInt
	vBool
	vStrMap
	vLawsMap
	vStrSlice
	vValMap
	vRows
	vFunc
)

type val struct {
	kind   valKind
	str    strVal
	n      int64
	b      bool
	strmap *stringsMap
	laws   *lawsMap
	vmap   *valMap
	slice  []strVal
	fn     *ast.FuncLit
	env    *scope
}

type scope struct {
	vars   map[string]val
	parent *scope
}

func newScope(parent *scope) *scope {
	return &scope{vars: map[string]val{}, parent: parent}
}

func (s *scope) lookup(name string) (val, bool) {
	for cur := s; cur != nil; cur = cur.parent {
		if v, ok := cur.vars[name]; ok {
			return v, true
		}
	}
	return val{}, false
}

func (s *scope) define(name string, v val) {
	if name == "" || name == "_" {
		return
	}
	s.vars[name] = v
}

func (s *scope) assign(name string, v val) {
	if name == "" || name == "_" {
		return
	}
	for cur := s; cur != nil; cur = cur.parent {
		if _, ok := cur.vars[name]; ok {
			cur.vars[name] = v
			return
		}
	}
	s.vars[name] = v
}

type runCall struct {
	runner string
	parsed bool
	laws   val
	pos    token.Pos
}

type analyzer struct {
	pkg             *goPkg
	file            *goFile
	runner          string
	tParam          string
	usesSyntaxParse bool
	calls           []runCall
	depth           int
}

// loadRepoFiles parses the Go test files of repoRunnerDirs under root.
func loadRepoFiles(root string) (*repoFiles, []string) {
	r := &repoFiles{fset: token.NewFileSet()}
	byKey := map[string]*goPkg{}
	var problems []string
	for _, dir := range repoRunnerDirs {
		pattern := filepath.Join(root, filepath.FromSlash(dir), "*_test.go")
		paths, err := filepath.Glob(pattern)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", dir, err))
			continue
		}
		slices.Sort(paths)
		for _, path := range paths {
			src, err := os.ReadFile(path)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", path, err))
				continue
			}
			af, err := parser.ParseFile(r.fset, path, src, parser.ParseComments)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", path, err))
				continue
			}
			key := dir + "\x00" + af.Name.Name
			pkg := byKey[key]
			if pkg == nil {
				pkg = &goPkg{
					dir:       dir,
					name:      af.Name.Name,
					fset:      r.fset,
					decls:     map[string]declInfo{},
					funcs:     map[string]funcInfo{},
					cache:     map[string]val{},
					resolving: map[string]bool{},
				}
				byKey[key] = pkg
				r.pkgs = append(r.pkgs, pkg)
			}
			gf := &goFile{path: path, src: src, ast: af, pkg: pkg}
			pkg.files = append(pkg.files, gf)
		}
	}
	for _, pkg := range r.pkgs {
		for _, gf := range pkg.files {
			for _, d := range gf.ast.Decls {
				switch d := d.(type) {
				case *ast.GenDecl:
					if d.Tok != token.CONST && d.Tok != token.VAR {
						continue
					}
					var last []ast.Expr
					for _, spec := range d.Specs {
						vs, ok := spec.(*ast.ValueSpec)
						if !ok {
							continue
						}
						exprs := vs.Values
						if d.Tok == token.CONST && len(exprs) == 0 {
							exprs = last
						}
						if len(exprs) > 0 {
							last = exprs
						}
						for i, name := range vs.Names {
							if i < len(exprs) {
								pkg.decls[name.Name] = declInfo{expr: exprs[i], file: gf}
							}
						}
					}
				case *ast.FuncDecl:
					if d.Recv == nil {
						pkg.funcs[d.Name.Name] = funcInfo{decl: d, file: gf}
					}
				}
			}
		}
	}
	return r, problems
}

func hasLedgerRunCall(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(node ast.Node) bool {
		if found {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Run" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if ok && (id.Name == "lawledger" || id.Name == "parsed") {
			found = true
			return false
		}
		return true
	})
	return found
}

func usesSyntaxParse(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Parse" {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if ok && id.Name == "syntax" {
			found = true
			return false
		}
		return true
	})
	return found
}

type extractedRunner struct {
	name   string
	pkg    *goPkg
	file   *goFile
	calls  []runCall
	parsed bool
}

func extractRepoRunners(r *repoFiles) (map[string][]*extractedRunner, []string) {
	out := map[string][]*extractedRunner{}
	var problems []string
	for _, pkg := range r.pkgs {
		for _, gf := range pkg.files {
			for _, decl := range gf.ast.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Body == nil {
					continue
				}
				if !strings.HasPrefix(fn.Name.Name, "Test") || !hasLedgerRunCall(fn.Body) {
					continue
				}
				tParam := ""
				if fn.Type.Params != nil {
					for _, field := range fn.Type.Params.List {
						if len(field.Names) > 0 {
							tParam = field.Names[0].Name
							break
						}
					}
				}
				a := &analyzer{
					pkg:             pkg,
					file:            gf,
					runner:          fn.Name.Name,
					tParam:          tParam,
					usesSyntaxParse: usesSyntaxParse(fn),
				}
				sc := newScope(nil)
				a.walkStmt(fn.Body, sc)
				if len(a.calls) == 0 {
					problems = append(problems, fmt.Sprintf("%s: %s calls lawledger.Run without its t", filepath.ToSlash(filepath.Join(pkg.dir, filepath.Base(gf.path))), fn.Name.Name))
					continue
				}
				er := &extractedRunner{name: fn.Name.Name, pkg: pkg, file: gf, calls: a.calls}
				for _, c := range a.calls {
					if c.parsed {
						er.parsed = true
					}
				}
				out[fn.Name.Name] = append(out[fn.Name.Name], er)
			}
		}
	}
	return out, problems
}

func (a *analyzer) pkgValue(name string) (val, bool) {
	if a.pkg == nil {
		return val{}, false
	}
	if v, ok := a.pkg.cache[name]; ok {
		return v, true
	}
	d, ok := a.pkg.decls[name]
	if !ok {
		return val{}, false
	}
	if a.pkg.resolving[name] {
		return val{}, false
	}
	a.pkg.resolving[name] = true
	oldFile := a.file
	a.file = d.file
	v := a.evalExpr(d.expr, newScope(nil))
	a.file = oldFile
	delete(a.pkg.resolving, name)
	// Do not cache mutable maps: callers may copy or mutate them.
	if v.kind != vStrMap && v.kind != vLawsMap && v.kind != vFunc {
		a.pkg.cache[name] = v
	}
	return v, true
}

func (a *analyzer) lookup(name string, sc *scope) (val, bool) {
	if v, ok := sc.lookup(name); ok {
		return v, true
	}
	return a.pkgValue(name)
}

func (a *analyzer) litRef(lit *ast.BasicLit) *litRef {
	if lit == nil || a.file == nil || a.file.pkg == nil || a.file.pkg.fset == nil {
		return nil
	}
	pos := a.file.pkg.fset.Position(lit.Pos())
	end := a.file.pkg.fset.Position(lit.End())
	return &litRef{file: a.file, start: pos.Offset, end: end.Offset}
}

func literalString(lit *ast.BasicLit) (strVal, bool) {
	if lit.Kind != token.STRING {
		return strVal{}, false
	}
	c := constant.MakeFromLiteral(lit.Value, token.STRING, 0)
	if c.Kind() != constant.String {
		return strVal{}, false
	}
	return strVal{s: constant.StringVal(c), ok: true}, true
}

func (a *analyzer) evalExpr(e ast.Expr, sc *scope) val {
	if e == nil || a.depth > 32 {
		return val{}
	}
	switch e := e.(type) {
	case *ast.BasicLit:
		switch e.Kind {
		case token.STRING:
			sv, ok := literalString(e)
			if !ok {
				return val{}
			}
			sv.lit = a.litRef(e)
			return val{kind: vString, str: sv}
		case token.INT:
			c := constant.MakeFromLiteral(e.Value, token.INT, 0)
			if c.Kind() == constant.Int {
				if n, ok := constant.Int64Val(c); ok {
					return val{kind: vInt, n: n}
				}
			}
		}
		return val{}
	case *ast.ParenExpr:
		return a.evalExpr(e.X, sc)
	case *ast.Ident:
		if e.Name == "true" {
			return val{kind: vBool, b: true}
		}
		if e.Name == "false" {
			return val{kind: vBool, b: false}
		}
		if e.Name == "nil" {
			return val{}
		}
		if v, ok := a.lookup(e.Name, sc); ok {
			return v
		}
		return val{}
	case *ast.UnaryExpr:
		x := a.evalExpr(e.X, sc)
		switch e.Op {
		case token.NOT:
			if x.kind == vBool {
				x.b = !x.b
				return x
			}
		case token.SUB, token.ADD:
			if x.kind == vInt {
				if e.Op == token.SUB {
					x.n = -x.n
				}
				return x
			}
		}
		return val{}
	case *ast.BinaryExpr:
		x := a.evalExpr(e.X, sc)
		y := a.evalExpr(e.Y, sc)
		return combineBinary(e.Op, x, y)
	case *ast.SelectorExpr:
		x := a.evalExpr(e.X, sc)
		if x.kind == vString && x.str.derived {
			return val{kind: vString, str: strVal{derived: true, reason: x.str.reason}}
		}
		return val{}
	case *ast.FuncLit:
		return val{kind: vFunc, fn: e, env: sc}
	case *ast.CompositeLit:
		return a.evalCompositeLit(e, sc)
	case *ast.IndexExpr:
		x := a.evalExpr(e.X, sc)
		key := a.evalExpr(e.Index, sc)
		switch x.kind {
		case vValMap:
			if x.vmap == nil {
				return val{}
			}
			if key.kind == vString && key.str.ok {
				if v, ok := x.vmap.entries[key.str.s]; ok {
					return v
				}
				return val{}
			}
			if x.vmap.derived {
				return val{kind: vString, str: strVal{derived: true, reason: x.vmap.reason}}
			}
			return val{}
		case vStrMap:
			if x.strmap == nil {
				return val{}
			}
			if key.kind == vString && key.str.ok {
				if v, ok := x.strmap.entries[key.str.s]; ok {
					return val{kind: vString, str: v}
				}
				if x.strmap.derived {
					return val{kind: vString, str: strVal{derived: true, reason: x.strmap.reason}}
				}
				// A missing key reads the zero value of string.
				return val{kind: vString, str: strVal{ok: true}}
			}
			if x.strmap.derived || (key.kind == vString && key.str.derived) {
				return val{kind: vString, str: strVal{derived: true, reason: x.strmap.reason}}
			}
			if x.strmap.dynamic {
				return val{kind: vString, str: strVal{reason: x.strmap.reason}}
			}
			return val{}
		case vString:
			if e.Index != nil && x.str.ok && key.kind == vInt {
				if key.n >= 0 && int(key.n) < len(x.str.s) {
					return val{kind: vInt, n: int64(x.str.s[key.n])}
				}
			}
			return val{}
		}
		return val{}
	case *ast.SliceExpr:
		x := a.evalExpr(e.X, sc)
		if x.kind == vString {
			low, high := int64(0), int64(len(x.str.s))
			haveLow, haveHigh := true, true
			if e.Low != nil {
				lv := a.evalExpr(e.Low, sc)
				if lv.kind == vInt {
					low = lv.n
				} else {
					haveLow = false
				}
			}
			if e.High != nil {
				hv := a.evalExpr(e.High, sc)
				if hv.kind == vInt {
					high = hv.n
				} else {
					haveHigh = false
				}
			}
			if x.str.ok && haveLow && haveHigh {
				if low < 0 {
					low = 0
				}
				if high > int64(len(x.str.s)) {
					high = int64(len(x.str.s))
				}
				if low <= high {
					return val{kind: vString, str: strVal{ok: true, s: x.str.s[low:high]}}
				}
			}
			if a.usesSyntaxParse && x.str.ok {
				return val{kind: vString, str: strVal{derived: true, reason: "slice of source text"}}
			}
			if x.str.derived {
				return val{kind: vString, str: x.str}
			}
		}
		return val{}
	case *ast.CallExpr:
		return a.evalCall(e, sc)
	case *ast.TypeAssertExpr:
		// A type assertion on a derived/symbolic value is symbolic.
		x := a.evalExpr(e.X, sc)
		if x.kind == vString && x.str.derived {
			return x
		}
		return val{}
	}
	return val{}
}

func combineBinary(op token.Token, x, y val) val {
	switch op {
	case token.ADD:
		if x.kind == vString && y.kind == vString {
			if x.str.ok && y.str.ok {
				return val{kind: vString, str: strVal{ok: true, s: x.str.s + y.str.s}}
			}
			if x.str.derived || y.str.derived {
				reason := x.str.reason
				if reason == "" {
					reason = y.str.reason
				}
				return val{kind: vString, str: strVal{derived: true, reason: reason}}
			}
			return val{}
		}
		if x.kind == vInt && y.kind == vInt {
			return val{kind: vInt, n: x.n + y.n}
		}
	case token.SUB:
		if x.kind == vInt && y.kind == vInt {
			return val{kind: vInt, n: x.n - y.n}
		}
	case token.MUL:
		if x.kind == vInt && y.kind == vInt {
			return val{kind: vInt, n: x.n * y.n}
		}
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		var eq int
		known := false
		switch {
		case x.kind == vString && y.kind == vString && x.str.ok && y.str.ok:
			eq = strings.Compare(x.str.s, y.str.s)
			known = true
		case x.kind == vInt && y.kind == vInt:
			switch {
			case x.n < y.n:
				eq = -1
			case x.n > y.n:
				eq = 1
			}
			known = true
		case x.kind == vBool && y.kind == vBool:
			if x.b == y.b {
				eq = 0
			} else {
				eq = 1
			}
			known = true
		}
		if known {
			var b bool
			switch op {
			case token.EQL:
				b = eq == 0
			case token.NEQ:
				b = eq != 0
			case token.LSS:
				b = eq < 0
			case token.LEQ:
				b = eq <= 0
			case token.GTR:
				b = eq > 0
			case token.GEQ:
				b = eq >= 0
			}
			return val{kind: vBool, b: b}
		}
	case token.LAND:
		if x.kind == vBool && y.kind == vBool {
			return val{kind: vBool, b: x.b && y.b}
		}
	case token.LOR:
		if x.kind == vBool && y.kind == vBool {
			return val{kind: vBool, b: x.b || y.b}
		}
	}
	return val{}
}

func isStringType(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "string"
}

func isLawType(e ast.Expr) bool {
	switch t := e.(type) {
	case *ast.SelectorExpr:
		return t.Sel.Name == "Law"
	case *ast.Ident:
		return t.Name == "Law"
	}
	return false
}

func (a *analyzer) evalSliceLit(elts []ast.Expr, sc *scope) val {
	var out []strVal
	for _, elt := range elts {
		v := a.evalExpr(elt, sc)
		if v.kind != vString {
			return val{}
		}
		out = append(out, v.str)
	}
	return val{kind: vStrSlice, slice: out}
}

func (a *analyzer) evalCompositeLit(e *ast.CompositeLit, sc *scope) val {
	if at, ok := e.Type.(*ast.ArrayType); ok && at.Elt != nil {
		return a.evalSliceLit(e.Elts, sc)
	}
	if mt, ok := e.Type.(*ast.MapType); ok {
		switch {
		case isStringType(mt.Value):
			sm := &stringsMap{entries: map[string]strVal{}}
			for _, elt := range e.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				k := a.evalExpr(kv.Key, sc)
				v := a.evalExpr(kv.Value, sc)
				if k.kind != vString || !k.str.ok {
					sm.dynamic = true
					if k.kind == vString && k.str.derived {
						sm.derived = true
					}
					if sm.reason == "" {
						sm.reason = "a map key is not a constant string"
					}
					continue
				}
				key := k.str.s
				var sv strVal
				if v.kind == vString {
					sv = v.str
				} else if v.kind == vString && v.str.derived {
					sv = v.str
				} else {
					sm.dynamic = true
					if sm.reason == "" {
						sm.reason = fmt.Sprintf("the value of %q is not a string expression", key)
					}
				}
				if _, exists := sm.entries[key]; !exists {
					sm.order = append(sm.order, key)
				}
				sm.entries[key] = sv
				if sv.derived {
					sm.derived = true
				}
				if !sv.ok && !sv.derived {
					sm.dynamic = true
					if sm.reason == "" {
						sm.reason = fmt.Sprintf("the value of %q is not statically known", key)
					}
				}
			}
			return val{kind: vStrMap, strmap: sm}
		case isLawType(mt.Value):
			lm := &lawsMap{entries: map[string]lawSpec{}}
			a.fillLawMapLit(lm, e.Elts, sc)
			return val{kind: vLawsMap, laws: lm}
		default:
			if !isStringType(mt.Key) {
				return val{}
			}
			vm := &valMap{entries: map[string]val{}}
			_, valueIsSlice := mt.Value.(*ast.ArrayType)
			for _, elt := range e.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				k := a.evalExpr(kv.Key, sc)
				if k.kind != vString || !k.str.ok {
					vm.dynamic = true
					if k.kind == vString && k.str.derived {
						vm.derived = true
					}
					continue
				}
				var v val
				if cl, ok := kv.Value.(*ast.CompositeLit); ok && cl.Type == nil && valueIsSlice {
					v = a.evalSliceLit(cl.Elts, sc)
				} else {
					v = a.evalExpr(kv.Value, sc)
				}
				if _, exists := vm.entries[k.str.s]; !exists {
					vm.order = append(vm.order, k.str.s)
				}
				vm.entries[k.str.s] = v
			}
			return val{kind: vValMap, vmap: vm}
		}
	}
	// Maybe an elided law composite literal value handled elsewhere.
	return val{}
}

func (a *analyzer) fillLawMapLit(lm *lawsMap, elts []ast.Expr, sc *scope) {
	for _, elt := range elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k := a.evalExpr(kv.Key, sc)
		spec := a.evalLawSpec(kv.Value, sc)
		if k.kind != vString || !k.str.ok {
			if k.kind == vString && k.str.derived {
				lm.derived = true
			} else {
				lm.dynamic = true
				if lm.reason == "" {
					lm.reason = "a law key is not a constant string"
				}
			}
			if spec.stmt.derived {
				lm.derived = true
			}
			continue
		}
		key := k.str.s
		if _, exists := lm.entries[key]; !exists {
			lm.order = append(lm.order, key)
		}
		lm.entries[key] = spec
		if spec.stmt.derived {
			lm.derived = true
		}
		if !spec.stmt.ok && !spec.stmt.derived {
			lm.dynamic = true
			if lm.reason == "" {
				lm.reason = fmt.Sprintf("the statement of %q is not statically known", key)
			}
		}
	}
}

func (a *analyzer) evalLawSpec(e ast.Expr, sc *scope) lawSpec {
	var spec lawSpec
	switch x := e.(type) {
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			id, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch id.Name {
			case "Statement":
				v := a.evalExpr(kv.Value, sc)
				if v.kind == vString {
					spec.stmt = v.str
				}
			case "Check":
				spec.hasCheck = true
			}
		}
	case *ast.Ident:
		v, ok := a.lookup(x.Name, sc)
		if ok && v.kind == vLawsMap && v.laws != nil {
			// not a single law
		}
	}
	return spec
}

func (a *analyzer) evalCall(e *ast.CallExpr, sc *scope) val {
	if a.depth > 32 {
		return val{}
	}
	a.depth++
	defer func() { a.depth-- }()
	switch fun := e.Fun.(type) {
	case *ast.Ident:
		switch fun.Name {
		case "lawsPassed":
			if len(e.Args) >= 2 {
				return a.mapToStringLaws(e.Args[1], sc)
			}
			return val{}
		case "lawProbe":
			if len(e.Args) >= 4 {
				return a.mapToStringLaws(e.Args[3], sc)
			}
			return val{}
		case "collectPureStdLaws":
			return val{kind: vLawsMap, laws: &lawsMap{entries: map[string]lawSpec{}, derived: true}}
		case "sourceLaws":
			return val{kind: vStrMap, strmap: &stringsMap{entries: map[string]strVal{}, derived: true, reason: "sourceLaws"}}
		}
		if v, ok := sc.lookup(fun.Name); ok && v.kind == vFunc && v.fn != nil {
			a.callFuncLit(v, e.Args, sc)
			return val{}
		}
		if a.pkg != nil {
			if fi, ok := a.pkg.funcs[fun.Name]; ok {
				if rv, ok := a.evalSimpleFunc(fi, e.Args, sc); ok {
					return rv
				}
			}
		}
		return val{}
	case *ast.SelectorExpr:
		xid, isIdent := fun.X.(*ast.Ident)
		if !isIdent {
			x := a.evalExpr(fun.X, sc)
			if x.kind == vString && x.str.derived {
				return val{kind: vString, str: x.str}
			}
			return val{}
		}
		pkg := xid.Name
		switch pkg + "." + fun.Sel.Name {
		case "lawledger.Read":
			return val{kind: vRows}
		case "lawledger.StdStatement":
			return val{kind: vString, str: strVal{derived: true, reason: "lawledger.StdStatement"}}
		case "maps.Clone":
			if len(e.Args) != 1 {
				return val{}
			}
			v := a.evalExpr(e.Args[0], sc)
			switch v.kind {
			case vStrMap:
				if v.strmap == nil {
					return val{}
				}
				cp := &stringsMap{entries: map[string]strVal{}, order: slices.Clone(v.strmap.order), derived: v.strmap.derived, dynamic: v.strmap.dynamic, reason: v.strmap.reason}
				for k, sv := range v.strmap.entries {
					cp.entries[k] = sv
				}
				return val{kind: vStrMap, strmap: cp}
			case vLawsMap:
				if v.laws == nil {
					return val{}
				}
				cp := &lawsMap{entries: map[string]lawSpec{}, order: slices.Clone(v.laws.order), derived: v.laws.derived, dynamic: v.laws.dynamic, reason: v.laws.reason}
				for k, ls := range v.laws.entries {
					cp.entries[k] = ls
				}
				return val{kind: vLawsMap, laws: cp}
			}
			return val{}
		case "maps.Keys":
			if len(e.Args) != 1 {
				return val{}
			}
			v := a.evalExpr(e.Args[0], sc)
			if v.kind == vLawsMap && v.laws != nil {
			}
			var keys []strVal
			switch v.kind {
			case vStrMap:
				if v.strmap != nil {
					for _, k := range v.strmap.order {
						keys = append(keys, strVal{ok: true, s: k})
					}
				}
			case vLawsMap:
				if v.laws != nil {
					for _, k := range v.laws.order {
						keys = append(keys, strVal{ok: true, s: k})
					}
				}
			case vValMap:
				if v.vmap != nil {
					for _, k := range v.vmap.order {
						keys = append(keys, strVal{ok: true, s: k})
					}
				}
			default:
				return val{}
			}
			return val{kind: vStrSlice, slice: keys}
		case "slices.Sorted":
			if len(e.Args) != 1 {
				return val{}
			}
			v := a.evalExpr(e.Args[0], sc)
			if v.kind != vStrSlice {
				return val{}
			}
			out := slices.Clone(v.slice)
			slices.SortFunc(out, func(a, b strVal) int { return strings.Compare(a.s, b.s) })
			return val{kind: vStrSlice, slice: out}
		case "strings.HasPrefix", "strings.HasSuffix", "strings.Contains":
			if len(e.Args) != 2 {
				return val{}
			}
			x := a.evalExpr(e.Args[0], sc)
			y := a.evalExpr(e.Args[1], sc)
			if x.kind == vString && y.kind == vString && x.str.ok && y.str.ok {
				var b bool
				switch fun.Sel.Name {
				case "HasPrefix":
					b = strings.HasPrefix(x.str.s, y.str.s)
				case "HasSuffix":
					b = strings.HasSuffix(x.str.s, y.str.s)
				case "Contains":
					b = strings.Contains(x.str.s, y.str.s)
				}
				return val{kind: vBool, b: b}
			}
			return val{}
		case "strings.TrimPrefix", "strings.TrimSuffix", "strings.ReplaceAll":
			if len(e.Args) < 2 {
				return val{}
			}
			x := a.evalExpr(e.Args[0], sc)
			y := a.evalExpr(e.Args[1], sc)
			if x.kind == vString && x.str.ok && y.kind == vString && y.str.ok {
				var s string
				switch fun.Sel.Name {
				case "TrimPrefix":
					s = strings.TrimPrefix(x.str.s, y.str.s)
				case "TrimSuffix":
					s = strings.TrimSuffix(x.str.s, y.str.s)
				case "ReplaceAll":
					if len(e.Args) == 3 {
						z := a.evalExpr(e.Args[2], sc)
						if z.kind == vString && z.str.ok {
							s = strings.ReplaceAll(x.str.s, y.str.s, z.str.s)
							return val{kind: vString, str: strVal{ok: true, s: s}}
						}
					}
				}
				return val{kind: vString, str: strVal{ok: true, s: s}}
			}
			if x.kind == vString && (x.str.derived || (y.kind == vString && y.str.derived)) {
				return val{kind: vString, str: strVal{derived: true}}
			}
			return val{}
		case "syntax.Parse":
			return val{kind: vString, str: strVal{derived: true, reason: "syntax.Parse"}}
		}
	}
	return val{}
}

func (a *analyzer) mapToStringLaws(arg ast.Expr, sc *scope) val {
	v := a.evalExpr(arg, sc)
	switch v.kind {
	case vStrMap:
		if v.strmap == nil {
			return val{}
		}
		lm := &lawsMap{entries: map[string]lawSpec{}, derived: v.strmap.derived, dynamic: v.strmap.dynamic, reason: v.strmap.reason}
		for _, k := range v.strmap.order {
			sv := v.strmap.entries[k]
			lm.order = append(lm.order, k)
			lm.entries[k] = lawSpec{stmt: sv, hasCheck: true}
		}
		return val{kind: vLawsMap, laws: lm}
	case vLawsMap:
		return v
	default:
		if v.kind == vString && v.str.derived {
			return val{kind: vLawsMap, laws: &lawsMap{entries: map[string]lawSpec{}, derived: true, reason: v.str.reason}}
		}
		return val{}
	}
}

func (a *analyzer) callFuncLit(v val, argExprs []ast.Expr, sc *scope) {
	if v.fn == nil || v.fn.Body == nil {
		return
	}
	child := newScope(v.env)
	var names []string
	if v.fn.Type != nil && v.fn.Type.Params != nil {
		for _, f := range v.fn.Type.Params.List {
			for _, n := range f.Names {
				names = append(names, n.Name)
			}
		}
	}
	for i, name := range names {
		if i < len(argExprs) {
			child.define(name, a.evalExpr(argExprs[i], sc))
		}
	}
	a.walkStmt(v.fn.Body, child)
}

func (a *analyzer) evalSimpleFunc(fi funcInfo, argExprs []ast.Expr, sc *scope) (val, bool) {
	if fi.decl == nil || fi.decl.Body == nil {
		return val{}, false
	}
	// Only evaluate straight-line helper functions with one return.
	if len(fi.decl.Body.List) != 1 {
		return val{}, false
	}
	ret, ok := fi.decl.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return val{}, false
	}
	oldFile := a.file
	a.file = fi.file
	defer func() { a.file = oldFile }()
	child := newScope(nil)
	if fi.decl.Type.Params != nil {
		i := 0
		for _, f := range fi.decl.Type.Params.List {
			for _, n := range f.Names {
				if i < len(argExprs) {
					child.define(n.Name, a.evalExpr(argExprs[i], sc))
				}
				i++
			}
		}
	}
	return a.evalExpr(ret.Results[0], child), true
}

func assignTarget(lhs ast.Expr) string {
	if id, ok := lhs.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func (a *analyzer) walkStmt(stmt ast.Stmt, sc *scope) {
	if stmt == nil {
		return
	}
	switch s := stmt.(type) {
	case *ast.BlockStmt:
		for _, st := range s.List {
			a.walkStmt(st, sc)
		}
	case *ast.ExprStmt:
		a.walkExprStmt(s.X, sc)
	case *ast.AssignStmt:
		a.walkAssign(s, sc)
	case *ast.DeclStmt:
		if gd, ok := s.Decl.(*ast.GenDecl); ok && (gd.Tok == token.VAR || gd.Tok == token.CONST) {
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					v := a.evalExpr(vs.Values[i], sc)
					if gd.Tok == token.CONST {
						sc.define(name.Name, v)
					} else {
						sc.define(name.Name, v)
					}
				}
			}
		}
	case *ast.IfStmt:
		if s.Init != nil {
			a.walkStmt(s.Init, sc)
		}
		cond, known := a.evalCond(s.Cond, sc)
		if !known || cond {
			a.walkStmt(s.Body, newScope(sc))
		}
		if s.Else != nil && (!known || !cond) {
			a.walkStmt(s.Else, newScope(sc))
		}
	case *ast.RangeStmt:
		a.walkRange(s, sc)
	case *ast.ForStmt:
		if s.Init != nil {
			a.walkStmt(s.Init, sc)
		}
		a.walkStmt(s.Body, newScope(sc))
	case *ast.SwitchStmt:
		if s.Init != nil {
			a.walkStmt(s.Init, sc)
		}
		if s.Body != nil {
			for _, st := range s.Body.List {
				if cc, ok := st.(*ast.CaseClause); ok {
					for _, b := range cc.Body {
						a.walkStmt(b, newScope(sc))
					}
				}
			}
		}
	case *ast.TypeSwitchStmt:
		if s.Init != nil {
			a.walkStmt(s.Init, sc)
		}
		name := ""
		if as, ok := s.Assign.(*ast.AssignStmt); ok && len(as.Lhs) == 1 {
			if id, ok := as.Lhs[0].(*ast.Ident); ok {
				name = id.Name
			}
		}
		if name != "" {
			sc = newScope(sc)
			sc.define(name, val{kind: vString, str: strVal{derived: true, reason: "type switch on source"}})
		}
		if s.Body != nil {
			for _, st := range s.Body.List {
				if cc, ok := st.(*ast.CaseClause); ok {
					for _, b := range cc.Body {
						a.walkStmt(b, newScope(sc))
					}
				}
			}
		}
	case *ast.SelectStmt:
		if s.Body != nil {
			for _, st := range s.Body.List {
				if cc, ok := st.(*ast.CommClause); ok {
					for _, b := range cc.Body {
						a.walkStmt(b, newScope(sc))
					}
				}
			}
		}
	case *ast.LabeledStmt:
		a.walkStmt(s.Stmt, sc)
	case *ast.ReturnStmt:
		// Helper returns are evaluated in evalSimpleFunc.
	}
}

func (a *analyzer) walkExprStmt(e ast.Expr, sc *scope) {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if ok {
		if xid, ok := sel.X.(*ast.Ident); ok {
			switch xid.Name + "." + sel.Sel.Name {
			case "lawledger.Run", "parsed.Run":
				if len(call.Args) != 2 {
					return
				}
				arg, ok := call.Args[0].(*ast.Ident)
				if !ok || (a.tParam != "" && arg.Name != a.tParam) {
					return
				}
				var lv val
				lv = a.evalExpr(call.Args[1], sc)
				a.calls = append(a.calls, runCall{
					runner: a.runner,
					parsed: xid.Name == "parsed",
					laws:   lv,
					pos:    call.Pos(),
				})
				return
			case "maps.Copy":
				if len(call.Args) != 2 {
					return
				}
				dst := a.evalExpr(call.Args[0], sc)
				src := a.evalExpr(call.Args[1], sc)
				if dst.kind == vLawsMap && src.kind == vLawsMap && dst.laws != nil && src.laws != nil {
					a.copyLaws(dst.laws, src.laws)
				} else if dst.kind == vStrMap && src.kind == vStrMap && dst.strmap != nil && src.strmap != nil {
					a.copyStrings(dst.strmap, src.strmap)
				}
				return
			case "builtin.delete":
				// Unreachable (delete is an ident), kept for clarity.
			}
			if xid.Name == "delete" {
				return
			}
		}
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		if id.Name == "delete" && len(call.Args) == 2 {
			base, ok := call.Args[0].(*ast.Ident)
			if !ok {
				return
			}
			v, ok := a.lookup(base.Name, sc)
			if !ok {
				return
			}
			k := a.evalExpr(call.Args[1], sc)
			if k.kind != vString || !k.str.ok {
				return
			}
			switch v.kind {
			case vLawsMap:
				if v.laws != nil {
					delete(v.laws.entries, k.str.s)
					v.laws.order = slices.DeleteFunc(v.laws.order, func(s string) bool { return s == k.str.s })
				}
			case vStrMap:
				if v.strmap != nil {
					delete(v.strmap.entries, k.str.s)
					v.strmap.order = slices.DeleteFunc(v.strmap.order, func(s string) bool { return s == k.str.s })
				}
			}
			return
		}
		if v, ok := sc.lookup(id.Name); ok && v.kind == vFunc && v.fn != nil {
			a.callFuncLit(v, call.Args, sc)
			return
		}
	}
}

func (a *analyzer) copyLaws(dst, src *lawsMap) {
	for _, k := range src.order {
		spec := src.entries[k]
		if _, exists := dst.entries[k]; !exists {
			dst.order = append(dst.order, k)
		}
		dst.entries[k] = spec
		if spec.stmt.derived {
			dst.derived = true
		}
		if !spec.stmt.ok && !spec.stmt.derived {
			dst.dynamic = true
			if dst.reason == "" {
				dst.reason = src.reason
			}
		}
	}
	if src.derived {
		dst.derived = true
	}
	if src.dynamic {
		dst.dynamic = true
		if dst.reason == "" {
			dst.reason = src.reason
		}
	}
}

func (a *analyzer) copyStrings(dst, src *stringsMap) {
	for _, k := range src.order {
		sv := src.entries[k]
		if _, exists := dst.entries[k]; !exists {
			dst.order = append(dst.order, k)
		}
		dst.entries[k] = sv
		if sv.derived {
			dst.derived = true
		}
		if !sv.ok && !sv.derived {
			dst.dynamic = true
			if dst.reason == "" {
				dst.reason = src.reason
			}
		}
	}
	if src.derived {
		dst.derived = true
	}
	if src.dynamic {
		dst.dynamic = true
		if dst.reason == "" {
			dst.reason = src.reason
		}
	}
}

func (a *analyzer) walkAssign(s *ast.AssignStmt, sc *scope) {
	if len(s.Rhs) == 1 && len(s.Lhs) > 1 {
		// Multi-value call assignment.
		var vals []val
		if call, ok := s.Rhs[0].(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if xid, ok := sel.X.(*ast.Ident); ok && xid.Name+"."+sel.Sel.Name == "lawledger.Read" {
					vals = append(vals, val{kind: vRows})
				}
				if xid, ok := sel.X.(*ast.Ident); ok && xid.Name+"."+sel.Sel.Name == "lawledger.StdStatement" {
					vals = append(vals, val{kind: vString, str: strVal{derived: true, reason: "lawledger.StdStatement"}})
				}
				if xid, ok := sel.X.(*ast.Ident); ok && xid.Name+"."+sel.Sel.Name == "syntax.Parse" {
					vals = append(vals, val{kind: vString, str: strVal{derived: true, reason: "syntax.Parse"}})
				}
			}
		}
		if len(vals) == 0 {
			v := a.evalExpr(s.Rhs[0], sc)
			vals = append(vals, v)
		}
		for len(vals) < len(s.Lhs) {
			vals = append(vals, val{})
		}
		for i, lhs := range s.Lhs {
			a.assignOne(lhs, vals[i], s.Tok, sc)
		}
		return
	}
	if len(s.Lhs) != len(s.Rhs) {
		for _, lhs := range s.Lhs {
			a.assignOne(lhs, a.evalExpr(s.Rhs[0], sc), s.Tok, sc)
		}
		return
	}
	for i, lhs := range s.Lhs {
		if idx, ok := lhs.(*ast.IndexExpr); ok {
			a.assignIndex(idx, s.Rhs[i], sc)
			continue
		}
		v := a.evalExpr(s.Rhs[i], sc)
		a.assignOne(lhs, v, s.Tok, sc)
	}
}

func (a *analyzer) assignOne(lhs ast.Expr, v val, tok token.Token, sc *scope) {
	switch lhs := lhs.(type) {
	case *ast.Ident:
		if tok == token.DEFINE {
			sc.vars[lhs.Name] = v
		} else {
			sc.assign(lhs.Name, v)
		}
	}
}

func (a *analyzer) assignIndex(lhs *ast.IndexExpr, rhs ast.Expr, sc *scope) {
	base, ok := lhs.X.(*ast.Ident)
	if !ok {
		return
	}
	bv, ok := a.lookup(base.Name, sc)
	if !ok {
		return
	}
	k := a.evalExpr(lhs.Index, sc)
	switch bv.kind {
	case vLawsMap:
		if bv.laws == nil {
			return
		}
		spec := a.evalLawSpec(rhs, sc)
		if k.kind != vString || !k.str.ok {
			if k.kind == vString && k.str.derived {
				bv.laws.derived = true
			} else {
				bv.laws.dynamic = true
				if bv.laws.reason == "" {
					bv.laws.reason = "a law key is not statically known"
				}
			}
			if spec.stmt.derived {
				bv.laws.derived = true
			}
			if !spec.stmt.ok && !spec.stmt.derived {
				bv.laws.dynamic = true
				if bv.laws.reason == "" {
					bv.laws.reason = "a law statement is not statically known"
				}
			}
			return
		}
		key := k.str.s
		if _, exists := bv.laws.entries[key]; !exists {
			bv.laws.order = append(bv.laws.order, key)
		}
		bv.laws.entries[key] = spec
		if spec.stmt.derived {
			bv.laws.derived = true
		}
		if !spec.stmt.ok && !spec.stmt.derived {
			bv.laws.dynamic = true
			if bv.laws.reason == "" {
				bv.laws.reason = fmt.Sprintf("the statement of %q is not statically known", key)
			}
		}
	case vStrMap:
		if bv.strmap == nil {
			return
		}
		v := a.evalExpr(rhs, sc)
		if k.kind != vString || !k.str.ok {
			if k.kind == vString && k.str.derived {
				bv.strmap.derived = true
			} else {
				bv.strmap.dynamic = true
			}
			return
		}
		key := k.str.s
		var sv strVal
		if v.kind == vString {
			sv = v.str
		}
		if _, exists := bv.strmap.entries[key]; !exists {
			bv.strmap.order = append(bv.strmap.order, key)
		}
		bv.strmap.entries[key] = sv
		if sv.derived {
			bv.strmap.derived = true
		}
		if !sv.ok && !sv.derived {
			bv.strmap.dynamic = true
		}
	}
}

func (a *analyzer) walkRange(s *ast.RangeStmt, sc *scope) {
	x := a.evalExpr(s.X, sc)
	bind := func(k, v val) {
		child := newScope(sc)
		if s.Key != nil {
			if id, ok := s.Key.(*ast.Ident); ok {
				child.define(id.Name, k)
			}
		}
		if s.Value != nil {
			if id, ok := s.Value.(*ast.Ident); ok {
				child.define(id.Name, v)
			}
		}
		a.walkStmt(s.Body, child)
	}
	switch x.kind {
	case vStrMap:
		if x.strmap != nil && !x.strmap.derived && !x.strmap.dynamic {
			keys := slices.Clone(x.strmap.order)
			for _, key := range keys {
				sv := x.strmap.entries[key]
				bind(val{kind: vString, str: strVal{ok: true, s: key}}, val{kind: vString, str: sv})
			}
			return
		}
		derived := x.strmap != nil && (x.strmap.derived || x.strmap.dynamic)
		if derived || a.usesSyntaxParse {
			bind(val{kind: vString, str: strVal{derived: true}}, val{kind: vString, str: strVal{derived: true}})
		}
	case vLawsMap:
		if x.laws != nil {
			keys := slices.Clone(x.laws.order)
			for _, key := range keys {
				spec := x.laws.entries[key]
				bind(val{kind: vString, str: strVal{ok: true, s: key}}, val{kind: vString, str: spec.stmt})
			}
		}
	case vStrSlice:
		for i, sv := range x.slice {
			bind(val{kind: vInt, n: int64(i)}, val{kind: vString, str: sv})
		}
	case vValMap:
		if x.vmap != nil && !x.vmap.derived && !x.vmap.dynamic && len(x.vmap.order) > 0 {
			keys := slices.Clone(x.vmap.order)
			for _, key := range keys {
				bind(val{kind: vString, str: strVal{ok: true, s: key}}, x.vmap.entries[key])
			}
			return
		}
		reason := "map range"
		if x.vmap != nil && x.vmap.reason != "" {
			reason = x.vmap.reason
		}
		bind(val{kind: vString, str: strVal{derived: true, reason: reason}}, val{kind: vString, str: strVal{derived: true, reason: reason}})
	case vRows:
		bind(val{kind: vString, str: strVal{derived: true, reason: "row"}}, val{kind: vString, str: strVal{derived: true, reason: "row"}})
	default:
		reason := "range"
		if x.kind == vString && x.str.derived {
			bind(val{kind: vString, str: x.str}, val{kind: vString, str: x.str})
			return
		}
		if a.usesSyntaxParse {
			reason = "source node"
		}
		bind(val{kind: vString, str: strVal{derived: true, reason: reason}}, val{kind: vString, str: strVal{derived: true, reason: reason}})
	}
}

func (a *analyzer) evalCond(e ast.Expr, sc *scope) (bool, bool) {
	if e == nil {
		return false, false
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return a.evalCond(e.X, sc)
	case *ast.Ident:
		if e.Name == "true" {
			return true, true
		}
		if e.Name == "false" {
			return false, true
		}
		v := a.evalExpr(e, sc)
		if v.kind == vBool {
			return v.b, true
		}
		return false, false
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			b, ok := a.evalCond(e.X, sc)
			if !ok {
				return false, false
			}
			return !b, true
		}
	case *ast.BinaryExpr:
		if e.Op == token.LAND || e.Op == token.LOR {
			xb, xok := a.evalCond(e.X, sc)
			yb, yok := a.evalCond(e.Y, sc)
			if e.Op == token.LAND {
				if xok && !xb {
					return false, true
				}
				if yok && !yb {
					return false, true
				}
				if xok && yok {
					return xb && yb, true
				}
				return false, false
			}
			if xok && xb {
				return true, true
			}
			if yok && yb {
				return true, true
			}
			if xok && yok {
				return xb || yb, true
			}
			return false, false
		}
		// x != nil / x == nil on a map.
		if e.Op == token.NEQ || e.Op == token.EQL {
			if id, ok := e.Y.(*ast.Ident); ok && id.Name == "nil" {
				v := a.evalExpr(e.X, sc)
				if v.kind == vLawsMap || v.kind == vStrMap || v.kind == vStrSlice || v.kind == vFunc {
					nonNil := true
					if v.laws == nil && v.strmap == nil && v.fn == nil && v.slice == nil {
						nonNil = false
					}
					if e.Op == token.NEQ {
						return nonNil, true
					}
					return !nonNil, true
				}
				return false, false
			}
			if id, ok := e.X.(*ast.Ident); ok && id.Name == "nil" {
				v := a.evalExpr(e.Y, sc)
				if v.kind == vLawsMap || v.kind == vStrMap || v.kind == vStrSlice || v.kind == vFunc {
					nonNil := true
					if v.laws == nil && v.strmap == nil && v.fn == nil && v.slice == nil {
						nonNil = false
					}
					if e.Op == token.NEQ {
						return nonNil, true
					}
					return !nonNil, true
				}
				return false, false
			}
		}
		v := combineBinary(e.Op, a.evalExpr(e.X, sc), a.evalExpr(e.Y, sc))
		if v.kind == vBool {
			return v.b, true
		}
	case *ast.CallExpr:
		v := a.evalCall(e, sc)
		if v.kind == vBool {
			return v.b, true
		}
	}
	return false, false
}

type fixEdit struct {
	path       string
	key        string
	start, end int
	old, new   string
	oldStr     string
	from       *litRef
}

type checkOutcome struct {
	problems []string
	fixes    []fixEdit
}

func readRows(root string) ([]Row, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil {
		return nil, err
	}
	return Parse(string(data))
}

func lawMapFromVal(name string, lv val, rows []Row) (map[string]Law, *lawsMap, []string) {
	lm := lv.laws
	if lv.kind != vLawsMap {
		if lv.kind == vString && lv.str.derived {
			lm = &lawsMap{entries: map[string]lawSpec{}, derived: true, reason: lv.str.reason}
		} else {
			return nil, nil, []string{fmt.Sprintf("%s: cannot statically read its law map: it passes an unresolvable dynamic map", name)}
		}
	}
	if lm == nil {
		return nil, nil, []string{fmt.Sprintf("%s: cannot statically read its law map: it passes an unresolvable dynamic map", name)}
	}
	if lm.dynamic && !lm.derived {
		reason := lm.reason
		if reason == "" {
			reason = "an expression is not statically known"
		}
		return nil, lm, []string{fmt.Sprintf("%s: cannot statically read its law statements: %s", name, reason)}
	}
	dummyCheck := func(*testing.T) {}
	laws := map[string]Law{}
	for _, key := range lm.order {
		spec := lm.entries[key]
		if spec.stmt.ok {
			law := Law{Statement: spec.stmt.s}
			if spec.hasCheck {
				law.Check = dummyCheck
			}
			laws[key] = law
			continue
		}
		if spec.stmt.derived {
			law := Law{}
			if s, ok := StdStatement(key); ok {
				law.Statement = s
			}
			if spec.hasCheck {
				law.Check = dummyCheck
			}
			laws[key] = law
			continue
		}
		return nil, lm, []string{fmt.Sprintf("%s: cannot statically read the statement of %s", name, key)}
	}
	if lm.derived {
		// The runner builds its statements from StdStatement, sourceLaws or
		// the parsed source at run time; fill the rows it owns with the
		// current source statement so Compare still holds keys and checks.
		for _, r := range rows {
			if r.Runner != name {
				continue
			}
			key := r.Key()
			if _, exists := laws[key]; exists {
				continue
			}
			law := Law{Check: dummyCheck}
			if s, ok := StdStatement(key); ok {
				law.Statement = s
			}
			laws[key] = law
		}
	}
	return laws, lm, nil
}

func checkRepo(root string) checkOutcome {
	rows, err := readRows(root)
	if err != nil {
		return checkOutcome{problems: []string{err.Error()}}
	}
	rf, loadProblems := loadRepoFiles(root)
	out := checkOutcome{problems: append([]string{}, loadProblems...)}
	extracted, exProblems := extractRepoRunners(rf)
	out.problems = append(out.problems, exProblems...)

	found := map[string]bool{}
	names := make([]string, 0, len(extracted))
	for name := range extracted {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		ers := extracted[name]
		found[name] = true
		for _, er := range ers {
			for _, call := range er.calls {
				laws, lm, problems := lawMapFromVal(name, call.laws, rows)
				if len(problems) > 0 {
					out.problems = append(out.problems, problems...)
					continue
				}
				keys := make([]string, 0, len(laws))
				for key := range laws {
					keys = append(keys, key)
				}
				slices.Sort(keys)
				statements := map[string]string{}
				for _, key := range keys {
					if std, ok := StdStatement(key); ok {
						statements[key] = std
					} else if call.parsed && lm != nil {
						if spec, ok := lm.entries[key]; ok && spec.stmt.ok {
							statements[key] = spec.stmt.s
						}
					}
				}
				out.problems = append(out.problems, Compare(name, rows, statements, laws)...)
				if lm != nil {
					for _, key := range lm.order {
						spec := lm.entries[key]
						if spec.stmt.ok && spec.stmt.lit != nil {
							out.fixes = append(out.fixes, fixEdit{
								path:   spec.stmt.lit.file.path,
								key:    key,
								start:  spec.stmt.lit.start,
								end:    spec.stmt.lit.end,
								old:    spec.stmt.lit.value,
								oldStr: spec.stmt.s,
								from:   spec.stmt.lit,
							})
						}
					}
				}
			}
		}
	}
	for _, r := range rows {
		if !found[r.Runner] {
			out.problems = append(out.problems, fmt.Sprintf("runners.txt:%d: runner %s named for %s is missing from the runner packages", r.Line, r.Runner, r.Key()))
		}
	}
	return out
}

// CheckRepoRunners parses the Go test files of the runner packages under
// root and reports every disagreement between their lawledger.Run (or
// parsed.Run) restatements and runners.txt and the std sources, without
// building Go. It reports a runner listed in runners.txt that is missing,
// and a runner whose law map cannot be read statically, rather than
// skipping it.
func CheckRepoRunners(root string) []string {
	out := checkRepo(root)
	slices.Sort(out.problems)
	return out.problems
}

// FixRunnerFiles rewrites drifted Statement string literals in the runner
// packages under root from StdStatement, leaving other problems alone. It
// returns how many literals it rewrote.
func FixRunnerFiles(root string) (int, error) {
	out := checkRepo(root)
	type editKey struct {
		path       string
		start, end int
	}
	chosen := map[editKey]fixEdit{}
	for _, e := range out.fixes {
		if e.from == nil || e.key == "" {
			continue
		}
		std, ok := StdStatement(e.key)
		if !ok || Same(e.oldStr, std) {
			continue
		}
		quoted := strconv.Quote(std)
		k := editKey{e.path, e.start, e.end}
		if prev, exists := chosen[k]; exists {
			if prev.new != quoted {
				return 0, fmt.Errorf("%s: two laws share one literal at offset %d", e.path, e.start)
			}
			continue
		}
		e.new = quoted
		chosen[k] = e
	}
	byPath := map[string][]fixEdit{}
	for _, e := range chosen {
		byPath[e.path] = append(byPath[e.path], e)
	}
	paths := make([]string, 0, len(byPath))
	for p := range byPath {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	count := 0
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return count, err
		}
		edits := byPath[path]
		slices.SortFunc(edits, func(a, b fixEdit) int {
			if a.start != b.start {
				return b.start - a.start
			}
			return b.end - a.end
		})
		prevStart := len(data)
		for _, e := range edits {
			if e.start < 0 || e.end > len(data) || e.start > e.end || e.end > prevStart {
				return count, fmt.Errorf("%s: overlapping or out-of-range edit at offset %d", path, e.start)
			}
			out := make([]byte, 0, len(data)-(e.end-e.start)+len(e.new))
			out = append(out, data[:e.start]...)
			out = append(out, e.new...)
			out = append(out, data[e.end:]...)
			data = out
			prevStart = e.start
			count++
		}
		mode := os.FileMode(0o644)
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
		if err := os.WriteFile(path, data, mode); err != nil {
			return count, err
		}
	}
	return count, nil
}
