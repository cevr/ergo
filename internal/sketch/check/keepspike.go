package check

// SPIKE (STORED-MEASURE, design B): a parameter mode "keep": the call's
// result holds on to this argument. Throwaway: never landed. The mode is
// read from a doc line `keep: name, name` on the function (the parser has
// no word for it; see the report's syntax-cost row), or, for a std
// function whose source this spike does not edit, from keepStd.
//
// Rules the spike adds:
//  1. A resource passed to a keep parameter is lent, not converted: R22
//     does not apply there (call.go), nor at the instantiation of a type
//     parameter that types a keep parameter (checkOwnershipSites).
//  2. The call's result holds a lend of the argument's owner (keepLoans,
//     lend.go's valueLoans and checkKept): the structured-lend machinery
//     of the Go keeps rule then refuses a release or hand-off of the owner
//     while the keeper lives, and a keeper that leaves the owner's scope.
//  3. In a body, a keep parameter (and every local made from it) flows only
//     into the result (checkKeepBodies).

import (
	"fmt"
	"os"
	"strings"

	"ergo.local/prototype/internal/sketch/syntax"
)

// keepStd are std functions the spike treats as keep, by "path.Name":
// parameter indexes.
var keepStd = map[string][]int{
	"ui.NewTestHost": {1}, // view
	"mcp.Serve":      {0}, // s: Serve keeps nothing past the call, but a record param is escaping
}

const (
	keepEscapeText = "this value comes from %s and keeps %s (keep), so it cannot be returned, stored, passed to a parameter that is not keep, or captured past %s's scope (design B spike)"
	keepTakeText   = "%s cannot be released or handed off here: %s, the result of %s, keeps it (keep; design B spike); end %s's scope first"
	keepBodyText   = "%s is a keep parameter (or made from one) and this use may outlive the call: only the result may keep it (design B spike)"
)

// keepParamsOf is the keep parameter indexes of f.
func keepParamsOf(f *Func) []int {
	if f == nil {
		return nil
	}
	if f.Pkg != nil {
		if ks, ok := keepStd[f.Pkg.Path+"."+f.Name]; ok {
			return ks
		}
	}
	if f.Decl == nil || f.Decl.Doc == nil || f.Decl.Type == nil || f.Decl.Type.Params == nil {
		return nil
	}
	var names []string
	for _, c := range f.Decl.Doc.List {
		t := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
		if rest, ok := strings.CutPrefix(t, "keep:"); ok {
			for _, n := range strings.Split(rest, ",") {
				names = append(names, strings.TrimSpace(n))
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	var out []int
	i := 0
	for _, field := range f.Decl.Type.Params.List {
		for _, n := range field.Names {
			for _, k := range names {
				if n.Name == k {
					out = append(out, i)
				}
			}
			i++
		}
		if len(field.Names) == 0 {
			i++
		}
	}
	return out
}

func keepParamAt(f *Func, i int) bool {
	for _, k := range keepParamsOf(f) {
		if k == i {
			return true
		}
	}
	return false
}

// keepCallParam reports whether parameter i of the call k is keep.
func keepCallParam(k *Call, i int) bool {
	if k == nil || k.Kind != CallFunc {
		return false
	}
	return keepParamAt(k.Func, i)
}

// keepLoans are the lends the result of the call x holds: one of each
// keep argument's owner, and the lends a keep argument already holds.
func (w *ownWalk) keepLoans(x *syntax.CallExpr) []resourceLoan {
	call := w.info.Calls[x]
	if call == nil || call.Kind != CallFunc || w.lending == nil || !w.st.reached {
		return nil
	}
	var out []resourceLoan
	for _, k := range keepParamsOf(call.Func) {
		a := w.argument(x, k)
		if a == nil {
			continue
		}
		root, i, ok := w.placeRoot(a)
		if ok && root != nil && !w.vars[i].loanOnly && w.tracked(root.Type) {
			out = mergeLoans(out, []resourceLoan{{root: root, end: w.point(root, i), kept: "keep " + calleeText(x)}})
			continue
		}
		out = mergeLoans(out, w.valueLoans(a))
	}
	return out
}

// ---- census (ERGO_KEEP_CENSUS=1): the spread of B over a tree ----
//
// For every function with a body and every parameter whose type is an
// operation type (a provider value, which is what a resource converts to),
// classify the parameter by the body rule above, as if it said keep:
// 0 it is only lent (op calls, lent arguments, with entries): no keep;
// 1 it flows only into the result: B's keep expresses it;
// 2 it flows elsewhere (a mut argument, a task, a callee that keeps it
// elsewhere, a field write): B's result-only keep cannot express it.
// A callee's parameter class is the census's own (a fixpoint within the
// package, earlier packages' classes kept by key); an unknown callee
// parameter of an escaping type counts as 2. Each package prints one
// line per classified parameter to stderr: keep-census PKG FUNC PARAM CLASS.

var (
	keepCensusOn = os.Getenv("ERGO_KEEP_CENSUS") != ""
	keepCensus   = map[string]int{}
)

func censusKey(f *Func, i int) string {
	first := ""
	if f.Sig != nil && len(f.Sig.Params) > 0 {
		first = fmt.Sprint(f.Sig.Params[0].Type)
	}
	path := ""
	if f.Pkg != nil {
		path = f.Pkg.Path
	}
	return fmt.Sprintf("%s.%s(%s)#%d", path, f.Name, first, i)
}

// censusClass is the census class of parameter i of the call k.
func censusClass(k *Call, i int) (int, bool) {
	if k == nil || k.Kind != CallFunc || k.Func == nil {
		return 0, false
	}
	c, ok := keepCensus[censusKey(k.Func, i)]
	return c, ok
}

// censusKeeps reports whether the census found parameter i of k kept in
// its result only.
func censusKeeps(k *Call, i int) bool {
	class, ok := censusClass(k, i)
	return ok && class == 1
}

func (c *checker) censusParam(t Type) bool {
	if t == nil || isHostNamed(t) || c.holdsResource(t) {
		return false
	}
	if _, ok := t.(*TypeParam); ok {
		return false
	}
	_, ok := under(t).(*Interface)
	return ok
}

func (c *checker) keepCensusRun() {
	type site struct {
		fn *Func
		fd *syntax.FuncDecl
		f  *fileInfo
		i  int
	}
	var sites []site
	for _, f := range c.files {
		for _, d := range f.syntax.Decls {
			fd, ok := d.(*syntax.FuncDecl)
			if !ok || fd.Body == nil || fd.Name == nil {
				continue
			}
			fn, _ := c.pkg.Info.Defs[fd.Name].(*Func)
			if fn == nil || fn.Sig == nil {
				continue
			}
			for i, p := range fn.Sig.Params {
				if c.censusParam(p.Type) {
					sites = append(sites, site{fn, fd, f, i})
				}
			}
		}
	}
	for round := 0; round < 6; round++ {
		changed := false
		for _, s := range sites {
			c.cur = s.f
			kb := c.newKeepBody(s.fd, s.fn, []int{s.i})
			kb.census = true
			kb.run(false)
			class := 0
			switch {
			case kb.escapes > 0:
				class = 2
			case kb.toResult:
				class = 1
			}
			k := censusKey(s.fn, s.i)
			if old, ok := keepCensus[k]; !ok || old != class {
				keepCensus[k] = class
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	for _, s := range sites {
		fmt.Fprintf(os.Stderr, "keep-census\t%s\t%s\t%s\t%d\n", c.pkg.Path, s.fn.Name, s.fn.Sig.Params[s.i].Name, keepCensus[censusKey(s.fn, s.i)])
	}
}

func (c *checker) newKeepBody(fd *syntax.FuncDecl, fn *Func, ks []int) *keepBody {
	kb := &keepBody{c: c, body: fd.Body, parent: map[syntax.Node]syntax.Node{}, tainted: map[*Var]bool{}}
	var walk func(n, p syntax.Node)
	walk = func(n, p syntax.Node) {
		kb.parent[n] = p
		syntax.Inspect(n, func(ch syntax.Node) bool {
			if ch == n {
				return true
			}
			if ch != nil {
				walk(ch, n)
			}
			return false
		})
	}
	walk(fd.Body, nil)
	for _, k := range ks {
		if k < len(fn.Sig.Params) {
			kb.tainted[fn.Sig.Params[k]] = true
		}
	}
	for id, obj := range c.pkg.Info.Defs {
		if v, ok := obj.(*Var); ok && v.param && id.Pos() >= fd.Pos() && id.End() <= fd.Body.Pos() {
			for _, k := range ks {
				if k < len(fn.Sig.Params) && fn.Sig.Params[k].Name == v.Name {
					kb.tainted[v] = true
				}
			}
		}
	}
	return kb
}

func (kb *keepBody) run(report bool) {
	for range 4 { // a fixpoint over lets of tainted values
		kb.grew = false
		kb.scan(false)
		if !kb.grew {
			break
		}
	}
	kb.escapes, kb.toResult = 0, false
	kb.scan(report)
}

// checkKeepBodies applies rule 3 to every function of the package with a
// keep parameter and a body.
func (c *checker) checkKeepBodies() {
	saved := c.cur
	defer func() { c.cur = saved }()
	if keepCensusOn {
		c.keepCensusRun()
		return
	}
	for _, f := range c.files {
		c.cur = f
		for _, d := range f.syntax.Decls {
			fd, ok := d.(*syntax.FuncDecl)
			if !ok || fd.Body == nil || fd.Name == nil {
				continue
			}
			fn, _ := c.pkg.Info.Defs[fd.Name].(*Func)
			ks := keepParamsOf(fn)
			if len(ks) == 0 || fn.Sig == nil {
				continue
			}
			if fn.Pkg != nil && keepStd[fn.Pkg.Path+"."+fn.Name] != nil {
				continue // assumed: the spike edits no std source, so no body check
			}
			c.newKeepBody(fd, fn, ks).run(true)
		}
	}
}

type keepBody struct {
	c       *checker
	body    *syntax.BlockStmt
	parent  map[syntax.Node]syntax.Node
	tainted map[*Var]bool
	grew    bool
	report  bool
	seen    map[syntax.Node]bool
	// census: classify instead of report; escapes counts refused uses,
	// toResult whether a use reached the result.
	census   bool
	escapes  int
	toResult bool
}

// lentTo reports whether the census knows parameter i of k only lends.
func (kb *keepBody) lentTo(k *Call, i int, pt Type) bool {
	if !kb.census {
		return false
	}
	if class, ok := censusClass(k, i); ok {
		return class == 0
	}
	return nonEscaping(pt)
}

func (kb *keepBody) scan(report bool) {
	kb.report = report
	kb.seen = map[syntax.Node]bool{}
	syntax.Inspect(kb.body, func(n syntax.Node) bool {
		id, ok := n.(*syntax.Ident)
		if !ok {
			return true
		}
		v, _ := kb.c.pkg.Info.Uses[id].(*Var)
		if v == nil || !kb.tainted[v] {
			return true
		}
		kb.use(id, v.Name)
		// a capture: the literal holds it too
		for p := kb.parent[id]; p != nil; p = kb.parent[p] {
			if lit, ok := p.(*syntax.FuncLit); ok && !kb.seen[lit] {
				kb.seen[lit] = true
				kb.use(lit, v.Name)
			}
		}
		return true
	})
}

func (kb *keepBody) refuse(at syntax.Node, name string) {
	kb.escapes++
	if kb.report && !kb.census {
		kb.c.errorf(at, CodeType, keepBodyText, name)
	}
}

func (kb *keepBody) taint(id *syntax.Ident) {
	if v, ok := kb.c.pkg.Info.Defs[id].(*Var); ok && !kb.tainted[v] {
		kb.tainted[v] = true
		kb.grew = true
	}
	if v, ok := kb.c.pkg.Info.Uses[id].(*Var); ok && !kb.tainted[v] {
		kb.tainted[v] = true
		kb.grew = true
	}
}

// use checks one position a kept value e reaches.
func (kb *keepBody) use(e syntax.Node, name string) {
	info := kb.c.pkg.Info
	switch p := kb.parent[e].(type) {
	case *syntax.ParenExpr, *syntax.TryExpr, *syntax.TupleExpr, *syntax.CompositeLit:
		kb.use(p, name)
	case *syntax.KeyValueExpr:
		if p.Value == e {
			kb.use(p, name)
			return
		}
		kb.refuse(e, name)
	case *syntax.CatchExpr:
		if p.X == e {
			kb.use(p, name)
			return
		}
		kb.refuse(e, name)
	case *syntax.ContextEntry:
		// a provider: lent for the with's block
	case *syntax.SelectorExpr:
		call, ok := kb.parent[p].(*syntax.CallExpr)
		if p.X != e || !ok || call.Fun != p {
			kb.refuse(e, name)
			return
		}
		k := info.Calls[call]
		switch {
		case k == nil:
			kb.refuse(e, name)
		case k.Kind == CallFunc && k.Recv != nil:
			if keepCallParam(k, 0) || isAppend(k.Func) || kb.census && censusKeeps(k, 0) {
				kb.use(call, name)
				return
			}
			if k.Func != nil && k.Func.Sig != nil && len(k.Func.Sig.Params) > 0 && kb.lentTo(k, 0, k.Func.Sig.Params[0].Type) {
				return
			}
			kb.refuse(e, name)
		default:
			// an operation called on it: its result is data
		}
	case *syntax.CallExpr:
		if p.Fun == e {
			return // a kept function value called
		}
		k := info.Calls[p]
		for idx, a := range p.Args {
			if a != e {
				continue
			}
			param := idx
			if k != nil {
				param = idx + argParam(k, 0)
			}
			if keepCallParam(k, param) || k != nil && k.Kind == CallFunc && isAppend(k.Func) || kb.census && censusKeeps(k, param) {
				kb.use(p, name)
				return
			}
			var pt Type
			if k != nil && k.Kind == CallFunc && k.Func != nil && k.Func.Sig != nil && param < len(k.Func.Sig.Params) {
				pt = k.Func.Sig.Params[param].Type
			}
			if kb.lentTo(k, param, pt) {
				return
			}
		}
		if p.Trailing == e {
			if k != nil && k.Kind == CallWith {
				return // the with's block runs in place
			}
			if keepCallParam(k, len(p.Args)+argParam(k, 0)) {
				kb.use(p, name)
				return
			}
		}
		kb.refuse(e, name)
	case *syntax.VarSpec:
		for _, n := range p.Names {
			if syntax.Node(n) == e {
				return // the name bound, not a use
			}
		}
		for i, x := range p.Values {
			if x == e && i < len(p.Names) {
				kb.taint(p.Names[i])
				return
			}
		}
		kb.refuse(e, name)
	case *syntax.AssignStmt:
		for _, l := range p.Lhs {
			if l == e {
				return // the target written, not a use
			}
		}
		for i, x := range p.Rhs {
			if x == e && i < len(p.Lhs) {
				if id, ok := p.Lhs[i].(*syntax.Ident); ok {
					kb.taint(id)
					return
				}
			}
		}
		kb.refuse(e, name)
	case *syntax.ReturnStmt:
		if kb.inLit(p) {
			kb.refuse(e, name)
			return
		}
		kb.toResult = true
	case *syntax.ExprStmt:
		b, ok := kb.parent[p].(*syntax.BlockStmt)
		if !ok || len(b.List) == 0 || b.List[len(b.List)-1] != syntax.Stmt(p) {
			kb.refuse(e, name)
			return
		}
		if b == kb.body {
			kb.toResult = true
			return // the function's result
		}
		switch q := kb.parent[b].(type) {
		case *syntax.IfStmt:
			kb.use(q, name)
		case *syntax.CallExpr:
			if k := info.Calls[q]; k != nil && k.Kind == CallWith {
				kb.use(q, name)
				return
			}
			kb.refuse(e, name)
		default:
			kb.refuse(e, name)
		}
	case *syntax.CaseClause:
		kb.use(kb.parent[p], name)
	case *syntax.BlockStmt:
		kb.refuse(e, name)
	default:
		kb.refuse(e, name)
	}
}

func (kb *keepBody) inLit(n syntax.Node) bool {
	for p := kb.parent[n]; p != nil; p = kb.parent[p] {
		if _, ok := p.(*syntax.FuncLit); ok {
			return true
		}
	}
	return false
}

// isAppend is the slices Append extern (Go's append): its result holds
// its arguments, so a kept value appended keeps the slice.
func isAppend(f *Func) bool { return f != nil && f.Name == "Append" }
