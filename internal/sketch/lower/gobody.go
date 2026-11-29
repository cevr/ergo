package lower

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"strings"
	"sync"

	"ergo.local/prototype/internal/sketch/check"
	v1 "ergo.local/prototype/runtime/v1"
)

// The result-alias summary of a reviewed Go body (OPT6; types.md,
// Bindings, Result aliasing). A std extern bound to a runtime/v1 function
// has no Ergo body for resultDeps to walk, but its Go body ships with the
// compiler. When every return statement of that body gives Go's make(…),
// or nil, the result is memory the call made: no parameter and no other
// binding reaches a Map or slice of it, so it is fresh (values.go,
// freshResult), as the result of an Ergo body is when every value it
// returns is fresh. make gives zero elements and zero entries, so the
// result holds no part of anything else. Any other return (a parameter, a
// field, a call, a composite literal whose elements may share) leaves the
// result shared. The fact reads the body's form only, never its name
// (internal/residue, TestLoweringKeysOnNoStdName).
//
// Prior art: Go's own escape analysis summarizes each function's results
// ("leaking param content", "make(...) escapes to heap" for a new
// result) and reads the summary at the call; GHC and MLton keep a demand
// and allocation summary per binding; Gleam, Elixir and ReScript need none,
// since their lists and maps are immutable.
// goBodies are runtime/v1's top-level functions by name, parsed once.
var goBodies = sync.OnceValue(func() map[string]*ast.FuncDecl {
	out := map[string]*ast.FuncDecl{}
	names, err := fs.Glob(v1.Source, "*.go")
	if err != nil {
		return out
	}
	fset := token.NewFileSet()
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := fs.ReadFile(v1.Source, name)
		if err != nil {
			continue
		}
		f, err := parser.ParseFile(fset, name, data, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Body != nil {
				out[fd.Name.Name] = fd
			}
		}
	}
	return out
})

// goBodyMakes reports whether the runtime/v1 function name makes its
// result (above): one result, not named, and every return gives make(…)
// or nil.
func goBodyMakes(name string) bool {
	fd := goBodies()[name]
	if fd == nil || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 || len(fd.Type.Results.List[0].Names) > 0 {
		return false
	}
	returns := 0
	ok := true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false // a literal's returns are its own
		case *ast.ReturnStmt:
			returns++
			if len(x.Results) != 1 || !madeValue(x.Results[0]) {
				ok = false
			}
		}
		return ok
	})
	return ok && returns > 0
}

// goBodySliceCapacity recognizes exactly return make([]T, 0, n), with
// n the only parameter and []T the result. There is no other evaluation,
// and []T in a value-argument position identifies the builtin, not a
// function shadowing make. The selected runtime body, not its name,
// authorizes the IR to spell the allocation directly.
func goBodySliceCapacity(name string) bool {
	fd := goBodies()[name]
	if fd == nil || fd.Type.Params == nil || len(fd.Type.Params.List) != 1 ||
		fd.Type.Results == nil || len(fd.Type.Results.List) != 1 || len(fd.Body.List) != 1 {
		return false
	}
	p, r := fd.Type.Params.List[0], fd.Type.Results.List[0]
	if len(p.Names) != 1 || len(r.Names) != 0 {
		return false
	}
	ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 || !madeValue(ret.Results[0]) {
		return false
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok || len(call.Args) != 3 || call.Ellipsis.IsValid() {
		return false
	}
	made, mok := call.Args[0].(*ast.ArrayType)
	res, rok := r.Type.(*ast.ArrayType)
	if !mok || !rok || made.Len != nil || res.Len != nil {
		return false
	}
	a, aok := made.Elt.(*ast.Ident)
	b, bok := res.Elt.(*ast.Ident)
	n, nok := call.Args[2].(*ast.Ident)
	z, zok := call.Args[1].(*ast.BasicLit)
	return aok && bok && a.Name == b.Name && nok && n.Name == p.Names[0].Name &&
		zok && z.Kind == token.INT && z.Value == "0"
}

// madeValue reports a Go expression whose value is new memory with no
// part of anything else: make(…) or nil.
func madeValue(x ast.Expr) bool {
	for {
		p, ok := x.(*ast.ParenExpr)
		if !ok {
			break
		}
		x = p.X
	}
	switch x := x.(type) {
	case *ast.Ident:
		return x.Name == "nil"
	case *ast.CallExpr:
		id, ok := x.Fun.(*ast.Ident)
		return ok && id.Name == "make"
	case *ast.SliceExpr:
		// A pooled array, empty: p.Get().(*[N]T)[:0], a package
		// variable's method with no argument handing over an array by
		// pointer. The pool holds an array only after the one use it was
		// taken for has ended (the body that puts it back says so), so no
		// binding reaches it. The form is read, not the method's name: in
		// runtime/v1 (reviewed code) only a sync.Pool's Get takes it
		// (StringsBorrow).
		lit, ok := x.High.(*ast.BasicLit)
		if x.Low != nil || x.Max != nil || !ok || lit.Value != "0" {
			return false
		}
		ta, ok := x.X.(*ast.TypeAssertExpr)
		if !ok {
			return false
		}
		if star, ok := ta.Type.(*ast.StarExpr); !ok {
			return false
		} else if _, ok := star.X.(*ast.ArrayType); !ok {
			return false
		}
		call, ok := ta.X.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		_, ok = sel.X.(*ast.Ident)
		return ok
	}
	return false
}

// goBodyAppends reports whether the runtime/v1 function name is an
// appender: its first parameter is a slice, its one result is that
// slice's type, and every return gives the first parameter or a call whose
// first argument is it (append(b, …), strconv.AppendInt(b, …)), so the
// result is the operand with elements added at its end, as Go's append
// gives. The value rule treats a call of one as the prelude's Append
// (values.go, appendsSource): in place on `x = f(x, …)`, else on its
// operand clipped. The body may write only past its operand's length.
func goBodyAppends(name string) bool {
	fd := goBodies()[name]
	if fd == nil || fd.Type.Params == nil || len(fd.Type.Params.List) == 0 || len(fd.Type.Params.List[0].Names) == 0 {
		return false
	}
	first := fd.Type.Params.List[0]
	if _, ok := first.Type.(*ast.ArrayType); !ok || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 || len(fd.Type.Results.List[0].Names) > 0 {
		return false
	}
	if types := fd.Type.Results.List[0].Type; !sameExpr(types, first.Type) {
		return false
	}
	b := first.Names[0].Name
	isB := func(x ast.Expr) bool {
		id, ok := x.(*ast.Ident)
		return ok && id.Name == b
	}
	appends := func(x ast.Expr) bool {
		if isB(x) {
			return true
		}
		call, ok := x.(*ast.CallExpr)
		return ok && len(call.Args) > 0 && isB(call.Args[0])
	}
	returns := 0
	ok := true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			ok = false
		case *ast.ReturnStmt:
			returns++
			if len(x.Results) != 1 || !appends(x.Results[0]) {
				ok = false
			}
		}
		return ok
	})
	return ok && returns > 0
}

// goBodyView reports whether the runtime/v1 function name is a view: its
// body is one return of a slice expression of its first parameter, which
// is a slice, whose bounds read only its other parameters
// (`return xs[i:j:j]`, SlicesSlice). A view writes nothing and keeps
// nothing: its result is a window of its operand's array. So the value
// rule copies the window, its result, where it would copy the whole
// operand (values.go, classify; wf10 DF1).
func goBodyView(name string) bool {
	fd := goBodies()[name]
	if fd == nil || fd.Type.Params == nil || len(fd.Type.Params.List) == 0 || len(fd.Type.Params.List[0].Names) == 0 || fd.Body == nil || len(fd.Body.List) != 1 {
		return false
	}
	first := fd.Type.Params.List[0]
	if _, ok := first.Type.(*ast.ArrayType); !ok || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 || !sameExpr(fd.Type.Results.List[0].Type, first.Type) {
		return false
	}
	params := map[string]bool{}
	for _, f := range fd.Type.Params.List[1:] {
		for _, n := range f.Names {
			params[n.Name] = true
		}
	}
	ret, ok := fd.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	s, ok := ret.Results[0].(*ast.SliceExpr)
	if !ok {
		return false
	}
	if id, ok := s.X.(*ast.Ident); !ok || id.Name != first.Names[0].Name {
		return false
	}
	for _, b := range []ast.Expr{s.Low, s.High, s.Max} {
		if b == nil {
			continue
		}
		if id, ok := b.(*ast.Ident); !ok || !params[id.Name] {
			return false
		}
	}
	return true
}

// viewExtern reports a std extern bound to a runtime/v1 view
// (goBodyView).
func viewExtern(f *check.Func) bool {
	if f == nil || f.Decl == nil || f.Decl.Extern == nil || f.Pkg == nil || !f.Pkg.Std() {
		return false
	}
	path, name := f.Decl.Extern.Split()
	return path == runtimeImport && goBodyView(name)
}

// sameExpr reports two Go type expressions of one spelling.
func sameExpr(a, b ast.Expr) bool {
	var sa, sb strings.Builder
	if err := printer.Fprint(&sa, token.NewFileSet(), a); err != nil {
		return false
	}
	if err := printer.Fprint(&sb, token.NewFileSet(), b); err != nil {
		return false
	}
	return sa.String() == sb.String()
}

// appenderExtern reports an extern, of any package, bound to a runtime/v1
// appender (goBodyAppends).
func appenderExtern(f *check.Func) bool {
	name := check.BodyOf(f).Runtime
	return name != "" && goBodyAppends(name)
}

// goBodyWritesMap reports whether the runtime/v1 function name is a Map
// writer: its first parameter is a Map, its one result is that Map's type,
// and every return gives the first parameter itself, so the result is the
// operand with its entries written (`m[k] = v; return m`), as Go's delete
// leaves its Map. The value rule treats a call of one as it treats Go's
// delete (values.go, writesMapSource): in place on `m = f(m, …)` or a dead
// m, else on a copy of m.
func goBodyWritesMap(name string) bool {
	fd := goBodies()[name]
	if fd == nil || fd.Type.Params == nil || len(fd.Type.Params.List) == 0 || len(fd.Type.Params.List[0].Names) == 0 {
		return false
	}
	first := fd.Type.Params.List[0]
	if _, ok := first.Type.(*ast.MapType); !ok || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 || len(fd.Type.Results.List[0].Names) > 0 {
		return false
	}
	if !sameExpr(fd.Type.Results.List[0].Type, first.Type) {
		return false
	}
	m := first.Names[0].Name
	returns := 0
	ok := true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			ok = false
		case *ast.ReturnStmt:
			returns++
			if len(x.Results) != 1 {
				ok = false
			} else if id, isID := x.Results[0].(*ast.Ident); !isID || id.Name != m {
				ok = false
			}
		}
		return ok
	})
	return ok && returns > 0
}

// mapWriterExtern reports an extern, of any package, bound to a runtime/v1
// Map writer (goBodyWritesMap).
func mapWriterExtern(f *check.Func) bool {
	name := check.BodyOf(f).Runtime
	return name != "" && goBodyWritesMap(name)
}

// pureV1 reports a std extern bound to a pure runtime/v1 body (stdlib.md,
// Pure bodies), not a Go builtin or a host function.
func (l *lowerer) pureV1(f *check.Func) bool {
	if !pureStdBody(f) || f.Decl.Extern == nil {
		return false
	}
	path, _ := f.Decl.Extern.Split()
	return v1.Owns(path)
}

// madeResult reports a std extern whose runtime/v1 body makes its result
// (goBodyMakes), so a call's result is fresh. Only std binds runtime/v1
// (a user extern binds Go's standard library).
func (l *lowerer) madeResult(f *check.Func) bool {
	if f == nil || f.Decl == nil || f.Decl.Extern == nil {
		return false
	}
	path, name := f.Decl.Extern.Split()
	return v1.Owns(path) && goBodyMakes(name)
}

// mapOpKind classifies a primitive Map operation from its Go body contract
// (check.BodyOf) and Ergo signature, never from a closed operation table.
type mapOpKind uint8

const (
	mapOpNone mapOpKind = iota
	mapOpGet
	mapOpPut
	mapOpDelete
	mapOpTake
)

// singleAppendExtern reports an extern whose runtime/v1 Go body is
// single-element slice append (`return append(xs, x)`).
func singleAppendExtern(f *check.Func) bool {
	b := check.BodyOf(f)
	return b.Runtime != "" && b.AppendsSlice
}

// mapPutExtern reports an extern whose Go body writes its Map operand and
// returns it, with signature [K, V](m Map[K, V], k K, v V) Map[K, V].
func mapPutExtern(f *check.Func) bool {
	if !check.BodyOf(f).WritesMap || f == nil || f.Sig == nil {
		return false
	}
	s := f.Sig
	return len(rowElems(s.Errors)) == 0 && len(rowElems(s.Uses)) == 0 &&
		len(s.TParams) == 2 && len(s.Params) == 3 && len(s.Results) == 1 &&
		isMapOf(s.Params[0].Type, s.TParams[0], s.TParams[1]) &&
		s.Params[1].Type == s.TParams[0] && s.Params[2].Type == s.TParams[1] &&
		isMapOf(s.Results[0], s.TParams[0], s.TParams[1])
}

// mapTakeExtern reports an extern whose Go body reads and deletes a Map entry,
// with Ergo signature [K, V](m Map[K, V], k K) (Option[V], Map[K, V]).
func mapTakeExtern(f *check.Func) bool {
	if !check.BodyOf(f).TakesMap || f == nil || f.Sig == nil {
		return false
	}
	s := f.Sig
	if len(rowElems(s.Errors)) != 0 || len(rowElems(s.Uses)) != 0 ||
		len(s.TParams) != 2 || len(s.Params) != 2 || len(s.Results) != 1 ||
		!isMapOf(s.Params[0].Type, s.TParams[0], s.TParams[1]) || s.Params[1].Type != s.TParams[0] {
		return false
	}
	tuple, ok := s.Results[0].(*check.Tuple)
	return ok && len(tuple.Types) == 2 && optionShaped(tuple.Types[0], s.TParams[1]) && isMapOf(tuple.Types[1], s.TParams[0], s.TParams[1])
}

func optionShaped(t check.Type, elem *check.TypeParam) bool {
	// The Go body's (V, bool) binds a union of exactly two records over
	// V, one holding a V and one holding nothing: decided by the type's
	// shape, not by its name (ADT-NOPRIV).
	n, ok := t.(*check.Named)
	if !ok || len(n.TArgs) != 1 || n.TArgs[0] != check.Type(elem) {
		return false
	}
	u, ok := n.Underlying().(*check.Union)
	if !ok || len(u.Variants) != 2 {
		return false
	}
	var held, empty int
	for _, v := range u.Variants {
		vn, ok := v.(*check.Named)
		if !ok {
			return false
		}
		st, ok := vn.Underlying().(*check.Struct)
		switch {
		case !ok:
			return false
		case len(st.Fields) == 0:
			empty++
		case len(st.Fields) == 1 && st.Fields[0].Type == check.Type(elem):
			held++
		}
	}
	return held == 1 && empty == 1
}

// mapOpOf returns the primitive Map operation kind for f, or mapOpNone.
func mapOpOf(f *check.Func) mapOpKind {
	switch {
	case preludeGet(f):
		return mapOpGet
	case mapPutExtern(f):
		return mapOpPut
	case check.BodyOf(f).DeletesMap:
		return mapOpDelete
	case mapTakeExtern(f):
		return mapOpTake
	}
	return mapOpNone
}
