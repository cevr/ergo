package eval

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketch/testplan"
)

// argument is the type-directed replay literal, not describe's diagnostic text.
// Rendering is metered too: report construction cannot bypass the work budget.
// It is the runner's text: a value its generator's constructor builds
// with no argument prints as that call, and the root package asks.
func (in *interp) argument(fr *frame, t check.Type, v Value) string {
	return in.text(fr, t, v, in.root, true)
}

// literal is literal(v), v of type t, which the package ask writes (types.md,
// Text forms; DTF1): the text of v as an Ergo expression. It is the
// runner's text (argument) with every type spelled as ask writes it, no
// constructor call, an array as `[N]T{…}`, and a value that is not data as
// a marker: `<func>` for a function, `<T>` for an operation-type value, a
// go.Ref or a borrow. It is the reference model of the IR lowering
// (lower/ir_literal.go).
func (in *interp) literal(fr *frame, t check.Type, v Value, ask *check.Package) string {
	return in.text(fr, t, v, ask, false)
}

// text is argument (runner) or literal (!runner), asked by the package ask.
func (in *interp) text(fr *frame, t check.Type, v Value, ask *check.Package, runner bool) (out string) {
	mustCharge(in, fr, 1)
	defer func() { mustCharge(in, fr, int64(len(out))) }()
	typeText := func(t check.Type) string { return in.typeText(t, ask) }
	if runner {
		typeText = in.argumentType
	}
	variant := func(u *check.Union, rt *check.Named) check.Type {
		if runner {
			return rt
		}
		return variantOf(u, rt)
	}
	if !runner {
		if m, ok := literalMarker(t, typeText); ok {
			return m
		}
	}
	switch t := t.(type) {
	case *check.Basic:
		floatText := func(f float64, bits int) string {
			s := strconv.FormatFloat(f, 'g', -1, bits)
			if !strings.ContainsAny(s, ".eEnN") {
				s += ".0"
			}
			return s
		}
		switch v := v.(type) {
		case string:
			return strconv.Quote(v)
		case float32:
			return floatText(float64(v), 32)
		case float64:
			return floatText(v, 64)
		case complex64:
			return "complex(" + floatText(float64(real(v)), 32) + ", " + floatText(float64(imag(v)), 32) + ")"
		case complex128:
			return "complex(" + floatText(real(v), 64) + ", " + floatText(imag(v), 64) + ")"
		case int64:
			if t.Kind == check.Duration {
				if v == -1<<63 {
					return "-9223372036854775807ns - 1ns"
				}
				for _, u := range []struct {
					s string
					n int64
				}{{"h", 3600e9}, {"m", 60e9}, {"s", 1e9}, {"ms", 1e6}, {"us", 1e3}} {
					if v != 0 && v%u.n == 0 {
						return strconv.FormatInt(v/u.n, 10) + u.s
					}
				}
				return strconv.FormatInt(v, 10) + "ns"
			}
		}
		return fmt.Sprint(v)
	case *check.Named:
		// The Go build's text of the value (lower/literal.go): an operation
		// type's is the call of its builder, a value built by a
		// constructor its call when its record has no text.
		// literal(v) (!runner) writes neither: a marker or the record (DTF1).
		if _, ops := t.Underlying().(*check.Interface); ops && runner {
			return in.builtText(t)
		}
		if runner && testplan.ByConstructor(t) {
			ctor := testplan.Constructor(t)
			text := in.argumentType(t)
			if i := strings.LastIndex(text, "."); i >= 0 {
				text = text[:i+1]
			} else {
				text = ""
			}
			if len(ctor.Sig.Params) > 0 {
				return text + ctor.Name + "(…)"
			}
			return text + ctor.Name + "()"
		}
		switch under := t.Underlying().(type) {
		case *check.Struct:
			r := v.(*record)
			if len(r.fields) == 0 {
				return typeText(t)
			}
			parts := make([]string, len(r.fields))
			for i, e := range r.fields {
				parts[i] = under.Fields[i].Name + ": " + in.text(fr, under.Fields[i].Type, e, ask, runner)
			}
			return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
		case *check.Union:
			r := v.(*record)
			return in.text(fr, variant(under, r.t), v, ask, runner)
		default:
			return typeText(t) + "(" + in.text(fr, under, v, ask, runner) + ")"
		}
	case *check.Tuple:
		xs := v.(tuple).elems
		parts := make([]string, len(xs))
		for i, e := range xs {
			parts[i] = in.text(fr, t.Types[i], e, ask, runner)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case *check.Slice:
		xs := v.(sliceV).elems()
		parts := make([]string, len(xs))
		for i, e := range xs {
			parts[i] = in.text(fr, t.Elem, e, ask, runner)
		}
		return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Array:
		if runner {
			break // DTF4 gives the runner an array's text
		}
		xs := v.(sliceV).elems()
		parts := make([]string, len(xs))
		for i, e := range xs {
			parts[i] = in.text(fr, t.Elem, e, ask, runner)
		}
		return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Map:
		m := v.(mapV).b.plain()
		mustCharge(in, fr, int64(len(m)))
		// The sort below charges each comparison, so it starts from the
		// keys' fixed order, not the Map's (keyOrder over the backing's
		// canonical keys; wf10 NONDET1 and FU-audit fixed the same order,
		// merged into one).
		mb := v.(mapV).b
		keys := keyOrder(mb.m)
		for i, c := range keys {
			keys[i] = mb.key(c)
		}
		b, basic := t.Key.(*check.Basic)
		// The charged sort starts from one fixed order, so the comparisons
		// it pays for do not depend on Go's map order (ORACLE O34: a law
		// over a Map argument cost a different number of steps run to run).
		slices.SortFunc(keys, compareKeys)
		sort.Slice(keys, func(i, j int) bool {
			mustCharge(in, fr, 1)
			if basic && b.Kind != check.Bool && b.Kind != check.Complex64 && b.Kind != check.Complex128 {
				return truth(mustValue(in.binop(fr, fr.decl, syntax.LSS, keys[i], keys[j])))
			}
			return in.text(fr, t.Key, keys[i], ask, runner) < in.text(fr, t.Key, keys[j], ask, runner)
		})
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = in.text(fr, t.Key, k, ask, runner) + ": " + in.text(fr, t.Elem, m[k], ask, runner)
		}
		return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Union:
		r := v.(*record)
		return in.text(fr, variant(t, r.t), v, ask, runner)
	}
	return describe(v)
}

// builtText is the text of a value of the operation type n: its builder's
// call, `fstest.NewMemory()`, with `…` for generated arguments, as the Go
// build writes it (lower/builders.go builtText).
func (in *interp) builtText(n *check.Named) string {
	b := in.root.Builder(n)
	if b == nil {
		return in.argumentType(n)
	}
	text := b.Func.Name
	if p := b.Func.Pkg; p != nil && p != in.root && p.Path != "prelude" {
		text = p.Name + "." + text
	}
	if targs, _ := b.Instance(n); len(targs) > 0 {
		parts := make([]string, len(targs))
		for i, a := range targs {
			parts[i] = in.argumentType(a)
		}
		text += "[" + strings.Join(parts, ", ") + "]"
	}
	if b.World() {
		return text + "()"
	}
	return text + "(…)"
}

// variantOf is the variant of u that the record type rt instantiates: u's
// own, whose type arguments are u's (a generic union's variant record may
// hold its origin), or rt when u has none of that name.
func variantOf(u *check.Union, rt *check.Named) check.Type {
	for _, v := range u.Variants {
		if n, ok := v.(*check.Named); ok && n.Obj == rt.Obj {
			return n
		}
	}
	return rt
}

// literalMarker is the text of a value of t that is not data (types.md,
// Text forms): `<func>` for a function, `<T>` for an operation-type value
// (a capability, a Task, a sealed type), a go.Ref or a borrow, with T
// spelled by name. Its parts are never followed. ok is false for data.
func literalMarker(t check.Type, name func(check.Type) string) (string, bool) {
	switch u := t.(type) {
	case *check.Signature:
		return "<func>", true
	case *check.Pointer, *check.MachineType:
		return "<" + name(t) + ">", true
	case *check.Named:
		switch u.Underlying().(type) {
		case *check.Signature:
			return "<func>", true
		case *check.Interface, *check.Pointer, *check.MachineType:
			return "<" + name(t) + ">", true
		}
	}
	return "", false
}

// argumentType is t as the runner writes it (the root package asks).
func (in *interp) argumentType(t check.Type) string {
	switch t := t.(type) {
	case *check.Named:
		n := t.Obj.Name
		if p := t.Obj.Pkg; p != nil && p != in.root && p.Path != "prelude" {
			n = p.Name + "." + n
		}
		if len(t.TArgs) > 0 {
			var as []string
			for _, a := range t.TArgs {
				as = append(as, in.argumentType(a))
			}
			n += "[" + strings.Join(as, ", ") + "]"
		}
		return n
	case *check.Slice:
		return "[]" + in.argumentType(t.Elem)
	case *check.Map:
		return "Map[" + in.argumentType(t.Key) + ", " + in.argumentType(t.Elem) + "]"
	}
	return t.String()
}

// typeText is t as the package ask writes it: a type of ask or of the
// prelude by its name, any other as pkg.Name, its package's name.
func (in *interp) typeText(t check.Type, ask *check.Package) string {
	join := func(ts []check.Type, sep string) string {
		parts := make([]string, len(ts))
		for i, e := range ts {
			parts[i] = in.typeText(e, ask)
		}
		return strings.Join(parts, sep)
	}
	switch t := t.(type) {
	case *check.Named:
		n := t.Obj.Name
		if p := t.Obj.Pkg; p != nil && p != ask && p.Path != "prelude" {
			n = p.Name + "." + n
		}
		args := t.TArgs
		for len(args) > 0 {
			// A trailing empty row is left out, as a source may.
			ra, ok := args[len(args)-1].(*check.RowArg)
			if !ok || len(ra.Row.Elems()) > 0 {
				break
			}
			args = args[:len(args)-1]
		}
		if len(args) > 0 {
			n += "[" + join(args, ", ") + "]"
		}
		return n
	case *check.RowArg:
		return join(t.Row.Elems(), " | ")
	case *check.Slice:
		return "[]" + in.typeText(t.Elem, ask)
	case *check.Array:
		return "[" + strconv.FormatInt(t.Len, 10) + "]" + in.typeText(t.Elem, ask)
	case *check.Map:
		return "Map[" + in.typeText(t.Key, ask) + ", " + in.typeText(t.Elem, ask) + "]"
	case *check.Tuple:
		return "(" + join(t.Types, ", ") + ")"
	case *check.Pointer:
		return "*" + in.typeText(t.Elem, ask)
	case *check.Union:
		return join(t.Variants, " | ")
	}
	return t.String()
}
