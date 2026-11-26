// Go package types and calls on the IR (FLIP F7 FORK-GOCALL): a type of
// an import go package is Go's own type, which the IR names by its import
// path (PATH.NAME, ir_pkg.go spelling), and go.Ref[T] is Go's *T, as the
// emitter's goType writes them (docs/spec/interop.md, Lowering). A call
// of a Go package function is its Go target's "pcall" (ir_tuple.go
// hostCall), here widened to the emitter's goCall boundary forms the
// decoder spells with gc's own nodes.

package lower

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	v1 "ergo.local/prototype/runtime/v1"
)

// hostArgs are the IR operands of x, a call of the Go package function f,
// after their statements: each in Go's own type (a basic type, a Go
// package's type), and an Ergo function value for a Go function
// parameter through goCallback's adapter (ir_adapt.go adaptOperand): the
// value runs with the caller's environment, its Go parameters and result
// basic, its error dropped (a callback type with no fails row never
// fails). A Go function passed as is (goDirect), a callback that fails
// (v1.GoCallbackError's tunnel) has its own adapter (hostCallback,
// ir_golib.go). A go.Error operand is Go's error (goErrorArg). A Go
// method's receiver (c.Recv) is recv, evaluated before the operands
// (FORK-GOLIB). Any other operand keeps the source body.
func (b *irBuilder) hostArgs(x *syntax.CallExpr, c *check.Call, f *check.Func, p irPos) ([]*irStmt, *irExpr, []*irExpr) {
	list := x.Args
	receiver := c.Recv
	if c.RecvIsParam() {
		list = append([]syntax.Expr{receiver}, list...)
		receiver = nil
	}
	shapes := make([]*v1.Body, len(f.Sig.Params))
	fails := make([]*check.Signature, len(f.Sig.Params))
	cCbs := make([]*check.Signature, len(f.Sig.Params))
	isCBind := check.IsCBindFunc(f)
	for i, q := range f.Sig.Params {
		if cb, ok := q.Type.(*check.Signature); ok {
			if b.fc.hostFuncRef(list[i]) != nil {
				irNo("Go function passed to a Go package function")
			}
			if isCBind {
				cCbs[i] = cb // ir_golib.go hostCCallback
				continue
			}
			if cb.Fallible {
				fails[i] = cb // ir_golib.go hostCallback
				continue
			}
			shapes[i] = b.callbackShape(cb, x)
			continue
		}
		if !b.hostValue(q.Type) && !isGoErrorArg(q.Type) && !basicSlice(q.Type) && !goAnyArg(q.Type) && !b.hostArgValue(q.Type) && !goPointerArg(q.Type) { // ir_golib.go
			irNo("call of a Go package function")
		}
	}
	operands := list
	if receiver != nil {
		b.hostRecvOf(f, receiver) // ir_golib.go
		operands = append([]syntax.Expr{receiver}, list...)
	}
	pre, args := b.operands(operands) // ir_fail.go
	var recv *irExpr
	if receiver != nil {
		recv, args = args[0], args[1:]
	}
	if c.ReadsClaimReceiver() {
		if _, borrowed := b.l.info.Types[c.Recv].(*check.Pointer); borrowed {
			args[0] = &irExpr{K: "deref", Pos: p, X: args[0]}
		}
	}
	for i, q := range f.Sig.Params {
		if e, ok := b.goErrorArg(q.Type, args[i], p); ok { // ir_golib.go
			args[i] = e
		}
		if check.IsGoAny(q.Type) {
			args[i] = b.assignedTo(list[i], args[i], q.Type) // ir_union.go: Go's any
		}
		if wpre, w, ok := b.goWiden(b.l.info.Types[list[i]], q.Type, args[i], list[i], p); ok { // ir_govar.go
			pre, args[i] = append(pre, wpre...), w
		}
	}
	for i, shape := range shapes {
		if cb, ok := f.Sig.Params[i].Type.(*check.Signature); ok && !cb.NonEscaping {
			// goCallbacks' v1.GoHanded: an escaping callback may run on a
			// goroutine of Go's (rt.Alone).
			b.keepImport("var _ = " + b.l.rt() + ".GoHanded")
			pre = append(pre, &irStmt{K: "expr", Pos: p, X: &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "GoHanded"}})
		}
		if cCbs[i] != nil {
			t := b.l.info.Types[list[i]]
			if n, ok := t.(*check.Named); ok {
				t = n.Underlying()
			}
			sig, _ := t.(*check.Signature)
			bind, lit := b.hostCCallback(sig, cCbs[i], check.GoScopedCallbackParams(f, i), check.GoCallbackTypeName(f, i), list[i], args[i], p)
			pre = append(pre, bind...)
			args[i] = lit
			continue
		}
		if fails[i] != nil {
			t := b.l.info.Types[list[i]]
			if n, ok := t.(*check.Named); ok {
				t = n.Underlying()
			}
			sig, _ := t.(*check.Signature)
			bind, lit := b.hostCallback(sig, fails[i], list[i], args[i], p)
			pre = append(pre, bind...)
			args[i] = lit
			continue
		}
		if shape == nil {
			continue
		}
		t := b.l.info.Types[list[i]]
		if n, ok := t.(*check.Named); ok {
			t = n.Underlying()
		}
		sig, _ := t.(*check.Signature)
		written := i
		if c.RecvIsParam() {
			written-- // ParamNonEscaping takes written operand indices; -1 is the receiver.
		}
		bind, e, _ := b.adaptOperand(sig, list[i], args[i], v1.Param{Func: shape}, p, check.ParamNonEscaping(b.l.info, x, written))
		pre, args[i] = append(pre, bind...), e
	}
	return pre, recv, args
}

// callbackShape is the Go function a Go package function's callback
// parameter cb stands for, as goCallback writes it, when the IR adapts
// it: basic parameters, at most one basic result, no fails row (a
// callback that fails is hostCallback's).
func (b *irBuilder) callbackShape(cb *check.Signature, site syntax.Node) *v1.Body {
	if cb.Fallible || len(cb.Results) > 1 {
		irNo("Go callback that fails or has several results")
	}
	shape := &v1.Body{}
	for _, q := range cb.Params {
		if !hostBasic(q.Type) {
			irNo("Go callback of another shape")
		}
		shape.Params = append(shape.Params, v1.Param{Type: b.goType(q.Type, site)})
	}
	for _, r := range cb.Results {
		if !hostBasic(r) {
			irNo("Go callback of another shape")
		}
		shape.Results = append(shape.Results, b.goType(r, site))
	}
	return shape
}

// hostCloseCall is the release of a Go value at slot (the emitter's
// hostRelease): the checked Go method takes no operands; the caller's
// task goes to v1.Release instead. An error becomes a defect naming the
// acquisition (v1.CloseFailed). A concrete Go value that may need an
// implicit address keeps the Go-text release.
func (b *irBuilder) hostCloseCall(cl *check.Close, s irSlot, env, slot int, p irPos) (*irExpr, bool) {
	if cl.Op == nil && !strings.HasPrefix(b.fc.goType(s.t), "*") {
		return nil, false
	}
	var name string
	if cl.Op != nil {
		name = cl.Op.Name
	} else {
		name = cl.Func.Name
	}
	call := &irExpr{K: "mcall", Pos: p, Name: name, X: &irExpr{K: "deref", Pos: p, X: &irExpr{K: "local", Pos: p, I: slot}}}
	if cl.HostFallible() {
		site := s.site
		src, line, column := b.l.locate(site, site.Pos())
		at := src + ":" + strconv.Itoa(line) + ":" + strconv.Itoa(column)
		b.keepImport("var _ = " + b.l.rt() + ".CloseFailed")
		call = &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "CloseFailed", Args: []*irExpr{{K: "const", Pos: p, T: "string", V: at}, call}}
	}
	end := p
	lit := &irExpr{K: "func", Pos: p, T: "func()", Body: []*irStmt{{K: "expr", Pos: p, X: call}}, End: &end}
	task := &irExpr{K: "field", Pos: p, Name: envTask, X: &irExpr{K: "local", Pos: p, I: env}}
	b.keepImport("var _ = " + b.l.rt() + ".Release")
	return &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "Release", Args: []*irExpr{task, lit}}, true
}

// hostGeneric reports a Go package function with a type parameter Go
// sees (slices.IndexFunc's E): a row parameter (sort.Search's CR) is
// Ergo's alone, erased from Go's call as typeArgs erases it.
func hostGeneric(f *check.Func) bool {
	for _, tp := range f.Sig.TParams {
		if tp.Kind == check.KindType {
			return true
		}
	}
	return false
}

// hostValue reports a type a Go package function's operand or result
// passes as is (goCall with nothing to adapt): a basic type, or a Go
// package's own named type (time.Month) that is not go.Error (goResult's
// go.Error, IG5), go.Ref (its nil check) or a value that holds a slice or
// a Map (the value rule's copy at the boundary).
func (b *irBuilder) hostValue(t check.Type) bool {
	if hostBasic(t) {
		return true
	}
	if a, ok := t.(*check.Array); ok && hostBasic(a.Elem) {
		return true // a Go array of basic values ([32]byte, sha256.Sum256): a value (PORT-CALLS-2)
	}
	n, ok := t.(*check.Named)
	return ok && n.Obj != nil && n.Obj.BindsGoType() && !check.IsGoError(n) && !isGoRef(n) && len(n.TArgs) == 0 && !b.l.holdsValue(n)
}

// hostArgValue reports a Go parameter type beyond hostValue/basicSlice/go.Error/
// go.Any/go.Ref that crosses Go's boundary in Go's own type on the IR:
// a Go package named type that holds a slice or Map (driver.Arg, url.Values),
// a slice or array of admitted host types ([]driver.Arg, [][]byte, []go.Ref[T]),
// or a plain Go Map of admitted host types. Value-rule boundary copies are
// applied to the operand by valueCopy (values.go goArgs).
func (b *irBuilder) hostArgValue(t check.Type) bool {
	if b.nicheOption(t) {
		return true
	}
	switch t := t.(type) {
	case *check.Named:
		return t.Obj != nil && t.Obj.BindsGoType() && !check.IsGoError(t) && !isGoRef(t) && len(t.TArgs) == 0
	case *check.Slice:
		return b.hostArgElem(t.Elem)
	case *check.Array:
		return b.hostArgElem(t.Elem)
	case *check.Map:
		return !b.l.intMap(t) && !check.IsProviderMap(t) && b.hostArgElem(t.Key) && b.hostArgElem(t.Elem)
	}
	return false
}

func (b *irBuilder) hostArgElem(t check.Type) bool {
	return b.hostValue(t) || basicSlice(t) || goAnyArg(t) || goPointerArg(t) || b.hostArgValue(t)
}

// admitHost admits t, a type of a Go package or a go.Ref of one (gocall.go
// isGoRef): Go's own type, with nothing of the program's to declare.
// go.Ref[T]'s T is admitted as any type. go.Error is the runtime's
// v1.GoError (FORK-GOLIB; decls.go goErrorDecl).
func (b *irBuilder) admitHost(t *check.Named, depth int) {
	if check.IsGoError(t) {
		return
	}
	if elem, ok := check.GoRefElem(t); ok {
		b.admit(elem, depth+1)
		return
	}
	if len(t.TArgs) > 0 {
		irNo("generic Go package type")
	}
}
