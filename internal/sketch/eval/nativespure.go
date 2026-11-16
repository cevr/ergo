package eval

import (
	"reflect"
	"sync"
	"unsafe"

	"ergo.local/prototype/internal/gofacts/puremembers"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/runtime/v1/purebodies"
)

// A pure Go call at check time (MX-EVNATIVE; ORACLE O20; interop.md,
// Foreign facts 7). An extern of a guarded member of v1.PureImports
// (puremembers.Members: every exported function with no type parameter of
// those packages, minus v1.PureImportsExcept) runs as the same Go
// function, when its package's guard line in the ledger the checker reads
// acts (check.PureActs: current and validated), the same gate under which
// ergo bind go writes the member in the pure tier. There is no hand list:
// a member the guard has not validated, or one whose package's line is
// missing, stale or refuted, stays a skip. A std extern of a pure
// runtime/v1 body (purebodies.Bodies: v1.Body.Pure, no hidden and no type
// parameter) runs the same way when its file imports only packages of
// v1.PureImports, each with a line that acts; a body whose file imports a
// package with no guard line (time, encoding/csv) stays a skip. A
// hand-written native (natives.go) still comes first. The call converts each argument
// to the Go parameter's type and each result to the extern's Ergo type; a
// member with a parameter or result the evaluator does not hold as a Go
// value (a function, an interface, a pointer, an error, a map) is not
// run, and neither is an extern with a needs or fails row.

// pureCache is each extern's native, nil when it does not run: the gate
// and the signature are read once per extern and ledger text (a run that
// installs another ledger, scripts/stdlaws, reads them again).
var pureCache sync.Map // pureKey -> pureEntry

type pureKey struct {
	fn     *check.Func
	ledger *byte // the ledger text's bytes: its identity, not its hash
	n      int
}

type pureEntry struct{ n native }

// pureGoOf is the native of fn, an extern of a guarded pure Go member, or
// nil.
func pureGoOf(fn *check.Func) native {
	// A Go package's binding (gostd, ergo bind go: a host package) is an
	// extern of its member too.
	if fn.Decl == nil || fn.Decl.Extern == nil || fn.Pkg == nil || fn.Decl.Recv != nil {
		return nil
	}
	l := check.FactLedger()
	key := pureKey{fn, unsafe.StringData(l), len(l)}
	if e, ok := pureCache.Load(key); ok {
		return e.(pureEntry).n
	}
	path, name := fn.Decl.Extern.Split()
	n := pureNative(fn, path, path+"."+name)
	pureCache.Store(key, pureEntry{n})
	return n
}

// pureFunc is the Go function of target when it runs at check time: a
// guarded member of a package whose guard line acts, or a pure runtime/v1
// body whose file imports only packages of v1.PureImports, each with a
// line that acts.
func pureFunc(path, target string) (any, bool) {
	if g, ok := puremembers.Members[target]; ok {
		return g, check.PureActs(path)
	}
	b, ok := purebodies.Bodies[target]
	if !ok {
		return nil, false
	}
	for _, p := range b.Imports {
		if !check.PureActs(p) {
			return nil, false
		}
	}
	return b.Fn, true
}

func pureNative(fn *check.Func, path, target string) native {
	g, ok := pureFunc(path, target)
	if !ok || !rowless(fn) {
		return nil
	}
	gv := reflect.ValueOf(g)
	gt := gv.Type()
	sig := fn.Sig
	if gt.IsVariadic() || gt.NumIn() != len(sig.Params) || len(sig.TParams) > 0 {
		return nil
	}
	for i := range gt.NumIn() {
		if !pureGoType(gt.In(i)) || !pureErgoType(sig.Params[i].Type) {
			return nil
		}
	}
	var results []check.Type
	switch {
	case gt.NumOut() == len(sig.Results):
		results = sig.Results
	case gt.NumOut() > 1 && len(sig.Results) == 1:
		tu, ok := sig.Results[0].(*check.Tuple)
		if !ok || len(tu.Types) != gt.NumOut() {
			return nil
		}
		results = tu.Types
	default:
		return nil
	}
	for i := range gt.NumOut() {
		if !pureGoType(gt.Out(i)) || !pureErgoType(results[i]) {
			return nil
		}
	}
	many := gt.NumOut() > 1
	return func(in *interp, fr *frame, at syntax.Node, fn *check.Func, args []Value) (Value, *abrupt) {
		if ab := in.charge(fr, at, 1+argWork(args)); ab != nil {
			return nil, ab
		}
		ins := make([]reflect.Value, len(args))
		for i, a := range args {
			v, ok := toGo(a, gt.In(i))
			if !ok {
				return nil, fr.unsupported(at, "an argument of the Go function %s it does not convert (%s)", target, describe(a))
			}
			ins[i] = v
		}
		var outs []reflect.Value
		if _, why := guard(func() Value { outs = gv.Call(ins); return nil }); why != "" {
			return nil, fr.defect(at, "%s", why)
		}
		vals := make([]Value, len(outs))
		for i, o := range outs {
			v, ok := fromGo(o, results[i])
			if !ok {
				return nil, fr.unsupported(at, "a result of the Go function %s it does not convert", target)
			}
			vals[i] = v
		}
		var out Value = unit{}
		switch {
		case many:
			out = tuple{elems: vals}
		case len(vals) == 1:
			out = vals[0]
		}
		return out, in.allocate(fr, at, valueSize(out))
	}
}

// pureGoType reports a Go type the call converts: a basic type with no
// methods of its own, or a slice or array of one.
func pureGoType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		return pureGoType(t.Elem())
	case reflect.Bool, reflect.String, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return t.PkgPath() == "" || t.NumMethod() == 0
	}
	return false
}

// pureErgoType reports an Ergo type whose value is a basic Go value, or a
// slice or array of one.
func pureErgoType(t check.Type) bool {
	switch u := t.(type) {
	case *check.Slice:
		return pureErgoType(u.Elem)
	case *check.Array:
		return pureErgoType(u.Elem)
	}
	b, ok := t.(*check.Basic)
	return ok && b.Kind != check.Duration && b.Kind != check.Complex64 && b.Kind != check.Complex128
}

// toGo is the Ergo value v as a value of the Go type t.
func toGo(v Value, t reflect.Type) (reflect.Value, bool) {
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		s, ok := v.(sliceV)
		if !ok {
			return reflect.Value{}, false
		}
		es := s.elems()
		var out reflect.Value
		if t.Kind() == reflect.Slice {
			out = reflect.MakeSlice(t, len(es), len(es))
		} else {
			if len(es) != t.Len() {
				return reflect.Value{}, false
			}
			out = reflect.New(t).Elem()
		}
		for i, e := range es {
			ev, ok := toGo(e, t.Elem())
			if !ok {
				return reflect.Value{}, false
			}
			out.Index(i).Set(ev)
		}
		return out, true
	}
	rv := reflect.ValueOf(v)
	if !rv.IsValid() || !rv.Type().ConvertibleTo(t) || (rv.Kind() == reflect.String) != (t.Kind() == reflect.String) || (rv.Kind() == reflect.Bool) != (t.Kind() == reflect.Bool) {
		return reflect.Value{}, false
	}
	return rv.Convert(t), true
}

// fromGo is the Go value o as a value of the Ergo type t.
func fromGo(o reflect.Value, t check.Type) (Value, bool) {
	switch u := t.(type) {
	case *check.Slice, *check.Array:
		var elem check.Type
		if s, ok := u.(*check.Slice); ok {
			elem = s.Elem
		} else {
			elem = u.(*check.Array).Elem
		}
		if o.Kind() != reflect.Slice && o.Kind() != reflect.Array {
			return nil, false
		}
		es := make([]Value, o.Len())
		for i := range es {
			e, ok := fromGo(o.Index(i), elem)
			if !ok {
				return nil, false
			}
			es[i] = e
		}
		s := newSlice(es)
		_, s.array = u.(*check.Array)
		return s, true
	}
	b, ok := t.(*check.Basic)
	if !ok {
		return nil, false
	}
	switch o.Kind() {
	case reflect.Bool:
		return o.Bool(), b.Kind == check.Bool
	case reflect.String:
		return o.String(), b.Kind == check.String
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fromInt64(b.Kind, o.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return fromUint64(b.Kind, o.Uint())
	case reflect.Float32, reflect.Float64:
		if b.Kind != check.Float32 && b.Kind != check.Float64 {
			return nil, false
		}
		return fromFloat(b.Kind, o.Float())
	}
	return nil, false
}
