package lower

// IR builder: generic calls of import go (GB-CALLBACK). See ir.go and
// ir_tuple.go.
//
// The IR names a generic function's type arguments, never left to Go's
// inference (ir_pkg.go), so a "pcall" of a generic Go function lists Go's
// own: its type parameters in Go's order, as the binding's `// ergo:go`
// line declares them (check.GoDecl). ergo bind keeps Go's names for the
// type parameters it keeps and writes a core type for the ones it drops
// (`S ~[]E` becomes the parameter type []E). So each Go type parameter is
//   - the call's type argument of the Ergo type parameter of its name, or
//   - its core type ~X, with the others substituted: S ~[]E is []E at E.
//
// Anything else (a constraint with no core type, a name the binding does
// not keep) stops the body: the source form calls Go with its inference.
//
// Prior art: Gleam and ReScript erase generics at the host boundary (an
// Erlang or JavaScript function is untyped); OCaml's externals are
// monomorphic at the C boundary. Go is the one host here that checks the
// instance, so the IR names it as go/types would infer it.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// hostTypeArgs is the type arguments of the call x of f, a generic Go
// function of import go, in Go's order and spelling. With fixed, each of
// the call's type arguments is int instead (keepImport's instance at
// package scope; int meets any, comparable and cmp.Ordered).
func (b *irBuilder) hostTypeArgs(f *check.Func, c *check.Call, x syntax.Node, fixed bool) string {
	decl := check.GoDecl(f)
	if decl == "" {
		irNo("generic Go function without its Go declaration")
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", "package p\n"+decl+" {}\n", parser.SkipObjectResolution)
	if err != nil || len(file.Decls) != 1 {
		irNo("generic Go function whose Go declaration does not parse")
	}
	fd, ok := file.Decls[0].(*ast.FuncDecl)
	if !ok || fd.Recv != nil || fd.Type.TypeParams == nil {
		irNo("generic Go function whose Go declaration does not parse")
	}
	known := map[string]string{}
	for i, tp := range f.Sig.TParams {
		if tp.Kind != check.KindType {
			continue // a row parameter (a callback's CR): no Go type
		}
		if i >= len(c.TypeArgs) {
			irNo("generic call without its type arguments")
		}
		known[tp.Name] = "int"
		if !fixed {
			known[tp.Name] = b.goType(c.TypeArgs[i], x)
		}
	}
	var out []string
	for _, field := range fd.Type.TypeParams.List {
		for _, name := range field.Names {
			if s, ok := known[name.Name]; ok {
				out = append(out, s)
				continue
			}
			u, ok := field.Type.(*ast.UnaryExpr)
			if !ok || u.Op != token.TILDE {
				irNo("Go type parameter %s with no core type", name.Name)
			}
			out = append(out, hostTypeText(u.X, known))
		}
	}
	return strings.Join(out, ", ")
}

// hostOperandType reports a parameter type of a generic Go call the IR
// passes with no conversion: a basic type, a type parameter, or a slice
// of either (Go's S ~[]E at the call's instance).
func hostOperandType(t check.Type) bool {
	if s, ok := t.(*check.Slice); ok {
		return plainGoType(s.Elem)
	}
	return plainGoType(t)
}

// hostTypeText is the Go type t of a binding's Go declaration with the
// type parameters in known substituted: names, []T and map[K]V.
func hostTypeText(t ast.Expr, known map[string]string) string {
	switch t := t.(type) {
	case *ast.Ident:
		if s, ok := known[t.Name]; ok {
			return s
		}
		irNo("Go type %s in a core type", t.Name)
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]" + hostTypeText(t.Elt, known)
		}
	case *ast.MapType:
		return "map[" + hostTypeText(t.Key, known) + "]" + hostTypeText(t.Value, known)
	}
	irNo("Go core type form")
	return ""
}
