package check

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/syntax"
)

// Go builtins as extern targets (OPT4b). `extern go append func Append[T](xs
// []T, x T) []T` binds Go's builtin append, in std and in user code alike:
// a target with no package path names a builtin of Go's universe scope, and
// the lowering writes the builtin at the call, with no Go function between
// (lower, builtinCall). Go's builtins are not functions of a package (their
// types are not Go types), so no binding is read: the declaration's
// signature must be one of the shapes below, each the builtin's own Go type
// at one instance. A builtin that writes its argument (copy, clear) takes a
// borrow, so the write is seen through a let mut root, as Ergo writes are
// (types.md, Bindings 1).
//
//	append  [T](xs []T, x T) []T   (xs []byte, s string) []byte
//	len     [T](xs []T) int        cap [T](xs []T) int
//	copy    [T](dst *[]T, src []T) int
//	clear   [T](xs *[]T)
//	delete  [K comparable, V](m Map[K, V], k K) Map[K, V]
//	min     (a T, b T) T           max (a T, b T) T, T an ordered type
//
// delete's value is the Map it wrote, as append's is the slice: a Map is a
// value (owner q26), so a binding returns m with k removed, and the
// lowering writes the source itself only where it is not seen again, and a
// copy of it otherwise (the value rule, lower/values.go preludeMapWrite).
// The prelude's Delete is this binding (OPT7).
//
// Prior art: ReScript's external binds a JavaScript builtin by its name;
// Gleam's @external names a host function; Go's own builtins have no
// function value, so a binding is call-only here too (externValue).
var goBuiltins = map[string]bool{"append": true, "len": true, "cap": true, "copy": true, "clear": true, "delete": true, "min": true, "max": true}

// IsGoBuiltin reports whether name is a Go builtin an extern may bind
// with no package path.
func IsGoBuiltin(name string) bool { return goBuiltins[name] }

// GoBuiltin is the Go builtin an extern function f binds, or "" when its
// target names a function of a Go package.
func GoBuiltin(f *Func) string {
	if !isExtern(f) || f.Decl.Extern.Target == nil {
		return ""
	}
	path, name := f.Decl.Extern.Split()
	if path != "" || !goBuiltins[name] {
		return ""
	}
	return name
}

// AppendsString reports an extern of Go's append at its second shape,
// `(xs []byte, s string) []byte`: Go's append(xs, s...), the bytes of s
// added at the end of xs (interop.md, Lowering 13). It is a concatenation, as
// `+` on strings is, and the check-time evaluator runs it as one.
func AppendsString(f *Func) bool {
	if GoBuiltin(f) != "append" {
		return false
	}
	s := f.Sig
	if len(s.TParams) != 0 || len(s.Params) != 2 || len(s.Results) != 1 || !s.Errors.Empty() || !s.Uses.Empty() {
		return false
	}
	isBytes := func(t Type) bool {
		sl, ok := t.(*Slice)
		if !ok {
			return false
		}
		b, ok := sl.Elem.(*Basic)
		return ok && b.Kind == Uint8
	}
	b, ok := s.Params[1].Type.(*Basic)
	return isBytes(s.Params[0].Type) && ok && b.Kind == String && isBytes(s.Results[0])
}

// builtinRefusal is the refusal of an extern of the Go builtin b whose
// signature is not b's shape, or "".
func builtinRefusal(f *Func, b string) string {
	s := f.Sig
	bad := func(shape string) string {
		return fmt.Sprintf("the extern %s binds Go's builtin %s, whose shape is func %s; this signature is not it", f.Name, b, shape)
	}
	if !s.Errors.Empty() || !s.Uses.Empty() {
		return bad("with no fails or needs row")
	}
	elem := func(t Type) Type {
		if sl, ok := t.(*Slice); ok {
			return sl.Elem
		}
		return nil
	}
	ptrElem := func(t Type) Type {
		if p, ok := t.(*Pointer); ok {
			return elem(p.Elem)
		}
		return nil
	}
	isInt := func(t Type) bool {
		bt, ok := t.(*Basic)
		return ok && bt.Kind == Int
	}
	one := len(s.TParams) == 1 && s.TParams[0].Kind == KindType
	var t Type
	if one {
		t = s.TParams[0]
	}
	switch b {
	case "append":
		if AppendsString(f) {
			return ""
		}
		if !one || len(s.Params) != 2 || len(s.Results) != 1 || elem(s.Params[0].Type) != t || s.Params[1].Type != t || elem(s.Results[0]) != t {
			return bad("[T](xs []T, x T) []T")
		}
	case "len", "cap":
		if !one || len(s.Params) != 1 || len(s.Results) != 1 || elem(s.Params[0].Type) != t || !isInt(s.Results[0]) {
			return bad("[T](xs []T) int")
		}
	case "copy":
		if !one || len(s.Params) != 2 || len(s.Results) != 1 || ptrElem(s.Params[0].Type) != t || elem(s.Params[1].Type) != t || !isInt(s.Results[0]) {
			return bad("[T](dst *[]T, src []T) int")
		}
	case "clear":
		if !one || len(s.Params) != 1 || len(s.Results) != 0 || ptrElem(s.Params[0].Type) != t {
			return bad("[T](xs *[]T)")
		}
	case "delete":
		if len(s.TParams) != 2 || s.TParams[0].Kind != KindType || s.TParams[1].Kind != KindType || len(s.Params) != 2 || len(s.Results) != 1 {
			return bad("[K comparable, V](m Map[K, V], k K) Map[K, V]")
		}
		k, v := s.TParams[0], s.TParams[1]
		isMap := func(t Type) bool {
			m, ok := t.(*Map)
			return ok && m.Key == k && m.Elem == v
		}
		if !isMap(s.Params[0].Type) || s.Params[1].Type != k || !isMap(s.Results[0]) {
			return bad("[K comparable, V](m Map[K, V], k K) Map[K, V]")
		}
	case "min", "max":
		if len(s.TParams) != 0 || len(s.Params) != 2 || len(s.Results) != 1 || s.Params[0].Type.String() != s.Params[1].Type.String() || s.Params[0].Type.String() != s.Results[0].String() || !orderedBasic(s.Results[0]) {
			return bad("(a T, b T) T, T an ordered basic type")
		}
	}
	return ""
}

// literalCall checks literal(v) (types.md, Text forms; DTF1): the text of
// v as an Ergo expression, a string, derived by the compiler from v's
// type. Every concrete type has one; a part that is not data prints as a
// marker (`<func>`, `<Store>`). A type that reaches a type parameter is
// S108: its text depends on the argument (printable, DTF2). It fails
// nothing and needs nothing beyond its argument's row.
//
// Prior art: Gleam's string.inspect and Go's %#v print any value as
// source, by reflection; Haskell's derived Show states the round trip
// read (show x) == x, which is this text's law (LiteralRoundTrips).
func (c *checker) literalCall(x *syntax.CallExpr) operand {
	if len(x.Args) != 1 {
		c.errorf(x, CodeType, "literal takes one value: literal(v) (types.md, Text forms)")
		c.silentArgs(x)
		return bad(x)
	}
	v, ok := c.argValue(x.Args[0], nil, x)
	if !ok || v.invalid() {
		return bad(x)
	}
	t := c.typeOf(&v)
	if isInvalid(t) {
		return bad(x)
	}
	if !c.textOfType(x.Args[0], t, true) {
		return bad(x)
	}
	call := c.callInfo(x)
	call.Kind, call.Type = CallLiteral, t
	return operand{mode: modeValue, typ: Typ[String], errs: v.errs}
}

// textOfType reports whether t has a literal text in this body, and
// refuses at e a type whose text depends on a type parameter (S108). In
// literal(v) (printableOK) a type parameter under printable carries its
// text as a witness (DTF2); interpolation takes none (Text forms 6). A
// function type and an operation type print as a marker, which reads no
// type parameter it is built from beyond its name.
func (c *checker) textOfType(e syntax.Expr, t Type, printableOK bool) bool {
	p := typeParamOf(t, func(tp *TypeParam) bool { return !printableOK || !IsPrintable(tp) })
	if p == nil {
		return true
	}
	if IsPrintable(p) {
		c.errorf(e, CodeType, "the text of a %s depends on its argument; write \\(literal(v)) (types.md, Text forms)", c.localTypeText(p))
		return false
	}
	before := len(c.diags)
	c.errorf(e, CodeType, "the text of a %s depends on its argument; write \\(literal(v)) and declare [%s printable] (types.md, Text forms)", c.localTypeText(p), p.Name)
	if printableOK && len(c.diags) > before {
		c.diags[len(c.diags)-1].Fix = c.printableFix(p)
	}
	return false
}

// printableFix is ergo fix's edit that declares p printable (DTF2): " printable"
// after p's name, when p is a type parameter of a function of the file
// being checked written first in a group with no constraint (`[T]`,
// `[T, U]`), so the constraint is p's alone; "printable " before the
// group's comparable, ordered or number, which it joins (DTF2b). Nil
// otherwise: a group that ends in another constraint or in any, or p of
// a generic type, is the author's to rewrite.
func (c *checker) printableFix(p *TypeParam) *ClauseFix {
	fi := c.cur
	if fi == nil || fi.syntax == nil {
		return nil
	}
	for _, d := range fi.syntax.Decls {
		fd, ok := d.(*syntax.FuncDecl)
		if !ok || fd.TypeParams == nil || fd.Body == nil {
			continue
		}
		for _, field := range fd.TypeParams.List {
			if len(field.Names) == 0 || field.Names[0].Pos() != p.Pos {
				continue
			}
			if it := asInterface(p.Constraint); field.Type != nil && field.Any == 0 && field.Lent == 0 && field.Printable == 0 && it != nil && it.Set >= SetComparable && len(it.Methods) == 0 {
				fix := &ClauseFix{File: fi.index, Clause: "constraint", Function: fd.Name.Name, Row: []string{"printable"}, InsertAt: int(field.Type.Pos()), Text: "printable "}
				fix.Signature = signatureText(fi.syntax.Src, fd, fix)
				return fix
			}
			if field.Type != nil || field.Any > 0 || field.Lent > 0 {
				return nil
			}
			fix := &ClauseFix{File: fi.index, Clause: "constraint", Function: fd.Name.Name, Row: []string{"printable"}, InsertAt: int(field.Names[0].End()), Text: " printable"}
			fix.Signature = signatureText(fi.syntax.Src, fd, fix)
			return fix
		}
	}
	return nil
}

// printableParamOf is the first type parameter t's text reaches that does
// not carry its text (printable), or nil.
func printableParamOf(t Type) *TypeParam {
	return typeParamOf(t, func(tp *TypeParam) bool { return !IsPrintable(tp) })
}

// typeParamOf is the first type parameter t's text reaches for which
// stop holds, or nil: a function type is a marker, whose parts are not
// followed.
func typeParamOf(t Type, stop func(*TypeParam) bool) *TypeParam {
	var p *TypeParam
	seen := map[Type]bool{}
	var walk func(Type)
	walk = func(t Type) {
		if t == nil || p != nil || seen[t] {
			return
		}
		seen[t] = true
		switch u := t.(type) {
		case *TypeParam:
			if stop(u) {
				p = u
			}
			return
		case *Signature:
			return // <func>
		}
		_, _, _, _, kids := shape(t)
		for _, k := range kids {
			walk(k)
		}
	}
	walk(t)
	return p
}

// orderedBasic reports an integer, float or string type, or a type defined
// over one: the types Go's min and max take.
func orderedBasic(t Type) bool {
	if n, ok := t.(*Named); ok {
		t = n.Underlying()
	}
	bt, ok := t.(*Basic)
	if !ok {
		return false
	}
	switch bt.Kind {
	case Invalid, Bool, Complex64, Complex128:
		return false
	}
	return true
}

// IsPrintable reports a type parameter whose text is a witness (types.md,
// Text forms 6): under printable, or a constraint printable joins,
// [K printable comparable] (DTF2b).
func IsPrintable(tp *TypeParam) bool {
	it := asInterface(tp.Constraint)
	return it != nil && (it.Set == SetPrintable || it.Printable)
}
