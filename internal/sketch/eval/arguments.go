package eval

import (
	"fmt"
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
	return in.text(fr, rtype{t, fr.env}, v, in.root, true)
}

// literal is literal(v), v of type t, which the package ask writes (types.md,
// Text forms; DTF1): the text of v as an Ergo expression. It is the
// runner's text (argument) with every type spelled as ask writes it, no
// constructor call, an array as `[N]T{…}`, and a value that is not data as
// a marker: `<func>` for a function, `<T>` for an operation-type value, a
// go.Ref or a borrow. It is the reference model of the IR lowering
// (lower/ir_literal.go).
func (in *interp) literal(fr *frame, t check.Type, v Value, ask *check.Package) string {
	return in.text(fr, rtype{t, fr.env}, v, ask, false)
}

// bound is r with each type parameter its substitution binds followed to
// its type argument, and the package that wrote that argument (DTF2): a
// type parameter's value prints as its caller's code writes its type.
func bound(r rtype, ask *check.Package) (rtype, *check.Package) {
	for {
		tp, ok := r.t.(*check.TypeParam)
		if !ok || r.env == nil {
			return r, ask
		}
		b, has := r.env.lookup(tp)
		if !has {
			return r, ask
		}
		if a := r.env.askOf(tp); a != nil {
			ask = a
		}
		r = b
	}
}

// text is argument (runner) or literal (!runner) of v, of the type rt read
// in its substitution, asked by the package ask.
func (in *interp) text(fr *frame, rt rtype, v Value, ask *check.Package, runner bool) (out string) {
	mustCharge(in, fr, 1)
	defer func() { mustCharge(in, fr, int64(len(out))) }()
	rt, ask = bound(rt, ask)
	t, env := rt.t, rt.env
	typeText := func(t check.Type) string { return in.typeText(rtype{t, env}, ask) }
	if runner {
		typeText = func(t check.Type) string { return in.argumentType(rtype{t, env}) }
	}
	part := func(t check.Type, v Value) string { return in.text(fr, rtype{t, env}, v, ask, runner) }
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
		switch under := t.Underlying().(type) {
		case *check.Struct:
			if ctor := testplan.Constructor(t); runner && ctor != nil && len(ctor.Sig.Params) == 0 {
				return ctor.Name + "()"
			}
			r := v.(*record)
			if len(r.fields) == 0 {
				return typeText(t)
			}
			parts := make([]string, len(r.fields))
			for i, e := range r.fields {
				parts[i] = under.Fields[i].Name + ": " + part(under.Fields[i].Type, e)
			}
			return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
		case *check.Union:
			r := v.(*record)
			return part(variant(under, r.t), v)
		default:
			return typeText(t) + "(" + part(under, v) + ")"
		}
	case *check.Tuple:
		xs := v.(tuple).elems
		parts := make([]string, len(xs))
		for i, e := range xs {
			parts[i] = part(t.Types[i], e)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case *check.Slice:
		xs := v.(sliceV).elems()
		parts := make([]string, len(xs))
		for i, e := range xs {
			parts[i] = part(t.Elem, e)
		}
		return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Array:
		if runner {
			break // DTF4 gives the runner an array's text
		}
		xs := v.(sliceV).elems()
		parts := make([]string, len(xs))
		for i, e := range xs {
			parts[i] = part(t.Elem, e)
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
		// A key of a type parameter sorts as its type argument's (bound).
		kr, _ := bound(rtype{t.Key, env}, ask)
		b, basic := kr.t.(*check.Basic)
		sort.Slice(keys, func(i, j int) bool {
			mustCharge(in, fr, 1)
			if basic && b.Kind != check.Bool && b.Kind != check.Complex64 && b.Kind != check.Complex128 {
				return truth(mustValue(in.binop(fr, fr.decl, syntax.LSS, keys[i], keys[j])))
			}
			return part(t.Key, keys[i]) < part(t.Key, keys[j])
		})
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = part(t.Key, k) + ": " + part(t.Elem, m[k])
		}
		return typeText(t) + "{" + strings.Join(parts, ", ") + "}"
	case *check.Union:
		r := v.(*record)
		return part(variant(t, r.t), v)
	}
	return describe(v)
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

// argumentType is r as the runner writes it (the root package asks).
func (in *interp) argumentType(r rtype) string {
	r, _ = bound(r, nil)
	at := func(t check.Type) string { return in.argumentType(rtype{t, r.env}) }
	switch t := r.t.(type) {
	case *check.Named:
		n := t.Obj.Name
		if p := t.Obj.Pkg; p != nil && p != in.root && p.Path != "prelude" {
			n = p.Name + "." + n
		}
		if len(t.TArgs) > 0 {
			var as []string
			for _, a := range t.TArgs {
				as = append(as, at(a))
			}
			n += "[" + strings.Join(as, ", ") + "]"
		}
		return n
	case *check.Slice:
		return "[]" + at(t.Elem)
	case *check.Map:
		return "Map[" + at(t.Key) + ", " + at(t.Elem) + "]"
	}
	return r.t.String()
}

// typeText is r as the package ask writes it: a type of ask or of the
// prelude by its name, any other as pkg.Name, its package's name; a type
// parameter's argument as the package that bound it writes it (bound).
func (in *interp) typeText(r rtype, ask *check.Package) string {
	r, ask = bound(r, ask)
	tt := func(t check.Type) string { return in.typeText(rtype{t, r.env}, ask) }
	join := func(ts []check.Type, sep string) string {
		parts := make([]string, len(ts))
		for i, e := range ts {
			parts[i] = tt(e)
		}
		return strings.Join(parts, sep)
	}
	switch t := r.t.(type) {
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
		return "[]" + tt(t.Elem)
	case *check.Array:
		return "[" + strconv.FormatInt(t.Len, 10) + "]" + tt(t.Elem)
	case *check.Map:
		return "Map[" + tt(t.Key) + ", " + tt(t.Elem) + "]"
	case *check.Tuple:
		return "(" + join(t.Types, ", ") + ")"
	case *check.Pointer:
		return "*" + tt(t.Elem)
	case *check.Union:
		return join(t.Variants, " | ")
	}
	return r.t.String()
}
