package lower

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// Calls (Info.Calls). A declared function is called by its Go name, or as a
// Go method on its first argument, with the environment first when its
// capability row is not empty and its error last when its error row is not
// (spec D3); generic type arguments are written out from the call's
// TypeArgs, never left to Go's inference. A capability's operation is called
// on the provider the environment holds; an operation type's operation on
// the value. A function value has the uniform shape (typeCtx.funcType).

// call lowers a call in a value position: a result is bound to a
// temporary, so it is evaluated exactly here, in order.
func (fc *funcCtx) call(x *syntax.CallExpr) operand {
	c := fc.l.info.Calls[x]
	if c == nil {
		ice(x, "a call with no Calls entry")
	}
	switch c.Kind {
	case check.CallWith:
		return fc.withExpr(x)
	case check.CallConversion:
		if len(x.Args) != 1 {
			ice(x, "a conversion with %d arguments", len(x.Args))
		}
		if check.WrappingProviderOf(c.Type) != nil {
			if n, ok := c.Type.(*check.Named); ok {
				return operand{val: fc.wrapProviderLit(x, n)}
			}
		}
		target := fc.goType(c.Type)
		if cv, ok := fc.l.info.Values[x.Args[0]]; ok && c.Bits {
			// A same-width sign change of a constant: the constant its bits
			// read (Go refuses uint32(-1)).
			return operand{val: target + "(" + bitsConst(cv, c.Type).ExactString() + ")"}
		}
		arg := fc.value(x.Args[0])
		from := fc.typeOf(x.Args[0])
		if isString(c.Type) && isInteger(from) {
			arg = "rune(" + arg + ")" // Go's string(int) is a rune conversion; vet asks for it spelled out
		}
		if helper := floatToInteger(from, c.Type); helper != "" {
			return operand{val: fc.l.rt() + "." + helper + "(" + float64Of(from, arg) + ")"}
		}
		if !c.Bits && fc.l.narrows(x.Args[0], c.Type) {
			return operand{val: fc.l.rt() + ".Narrow[" + target + ", " + fc.goType(from) + "](" + arg + ", " + strconv.Quote(fc.l.nodeText(x.Fun)) + ", " + strconv.Quote(fc.l.siteText(x)) + ")"}
		}
		return operand{val: target + "(" + arg + ")"}
	case check.CallLen:
		if len(x.Args) != 1 {
			ice(x, "len with %d arguments", len(x.Args))
		}
		return operand{val: "len(" + fc.value(x.Args[0]) + ")"}
	case check.CallGoError:
		return fc.goErrorCall(x, c) // gocall.go
	case check.CallEncode, check.CallDecode:
		return fc.wireCall(x, c)
	case check.CallPattern:
		return fc.patternCall(x, c) // refinematch.go
	case check.CallHash:
		return fc.hashCall(x) // ir_mapprovider.go
	case check.CallTestSeed:
		return operand{val: fc.l.rt() + ".TestSeed()"}
	case check.CallTestFile:
		return operand{val: strconv.Quote(fc.l.testFile(x))}
	case check.CallTestSource:
		return operand{val: fc.l.rt() + ".TestSource(" + fc.value(x.Args[0]) + ")"}
	case check.CallTestShown:
		return fc.testShown(x)
	}
	if check.IsUnreachable(c) {
		return fc.unreachableValue(x)
	}
	if check.IsInForce(c) {
		return fc.inForce(x, c) // inforce.go
	}
	if goImportCall(c, fc.typeOf) {
		return fc.goCall(x, c) // gocall.go
	}
	if goExternCall(c) {
		return fc.goExtern(x, c) // gocall.go, Level 2 adapters
	}
	held := fc.holdTaken(x, c)
	captures := fc.captureOwners(x)
	text, result, fallible := fc.callText(x, c)
	if op := fc.inlined; op != nil {
		fc.inlined = nil
		// A forwarder's taken values leave with the block (holdTaken,
		// check.HoldsTaken): a defect inside it leaves them to the frame.
		fc.handCaptures(held, x)
		return *op // inline.go: its block is written
	}
	defer fc.identify(x, c)()
	if len(captures) > 0 {
		return fc.captureCall(x, c, captures, text, result, fallible)
	}
	if len(held) > 0 {
		if c.Kind == check.CallFunc {
			return fc.captureCall(x, c, held, text, result, fallible)
		}
		if !fallible || result {
			ice(x, "a bodiless call that takes an owned value and is not a fallible call with no result")
		}
		return fc.settleTaken(held, text, failsHere(c), x)
	}
	if hostCalled(c) {
		v := ""
		if result {
			v = fc.temp("v")
		}
		if fallible {
			e := fc.temp("err")
			fc.hostFallible(x, c, v, e, text)
			if !failsHere(c) {
				ice(x, "a user extern that fails go.Error with an empty row at its call")
			}
			return operand{val: v, err: e}
		}
		fc.line(fc.hostStmt(x, c, v, text))
		fc.markFresh(v)
		return operand{val: v}
	}
	if result && fc.noValue(x) {
		// The Go form returns struct{}, a no-value type argument's
		// (types.md, Inference): Wait on a Task whose T is no value, or a
		// generic function whose result T a block with no value bound.
		switch {
		case fallible && failsHere(c):
			e := fc.temp("err")
			fc.line("_, " + e + " := " + text)
			return operand{err: e}
		case fallible:
			fc.line("_, _ = " + text)
		default:
			fc.line("_ = " + text)
		}
		return operand{}
	}
	switch {
	case result && fallible:
		v, e := fc.temp("v"), fc.temp("err")
		fc.line(v + ", " + e + " := " + text)
		fc.markFresh(v)
		if !failsHere(c) {
			fc.line("_ = " + e)
			return operand{val: v}
		}
		return operand{val: v, err: e}
	case fallible:
		e := fc.temp("err")
		fc.line(e + " := " + text)
		if !failsHere(c) {
			fc.line("_ = " + e)
			return operand{}
		}
		return operand{err: e}
	case result:
		v := fc.temp("v")
		fc.line(v + " := " + text)
		fc.markFresh(v)
		return operand{val: v}
	}
	fc.line(text)
	return operand{}
}

// callStmt is a call whose results are discarded, as one Go statement. A
// call that cannot fail at this site drops its error, which is nil.
func (fc *funcCtx) callStmt(x *syntax.CallExpr) string {
	c := fc.l.info.Calls[x]
	if goImportCall(c, fc.typeOf) || goExternCall(c) {
		// A Go call writes its own statements (goCall, goExtern); a
		// discarded value is used once so Go accepts it.
		op := operand{}
		if goExternCall(c) {
			op = fc.goExtern(x, c)
		} else {
			op = fc.goCall(x, c)
		}
		if op.err != "" {
			ice(x, "an untried fallible call in a statement")
		} else if op.val != "" {
			return "_ = " + op.val
		}
		return ""
	}
	if c.Kind == check.CallEncode || c.Kind == check.CallDecode {
		// A codec call writes its own statements (wire.go).
		if op := fc.wireCall(x, c); op.err != "" {
			ice(x, "an untried fallible call in a statement")
		} else if op.val != "" {
			return "_ = " + op.val
		}
		return ""
	}
	fc.stmtCall = x // its value is dropped (drop.go, builtin delete)
	text, _, fallible := fc.callText(x, c)
	fc.stmtCall = nil
	if op := fc.inlined; op != nil {
		// inline.go: its block is written; a statement discards its value.
		fc.inlined = nil
		if op.err != "" && failsHere(c) {
			ice(x, "an untried fallible call in a statement")
		}
		if op.val != "" {
			return "_ = " + op.val
		}
		return ""
	}
	if fallible && failsHere(c) {
		ice(x, "an untried fallible call in a statement")
	}
	fc.identify(x, c) // the caller writes text next, the statement's last line
	if hostCalled(c) {
		return fc.hostStmt(x, c, "_", text)
	}
	return text
}

// failsHere reports whether the call c can fail at its site: its error row
// there (Info's Fails, after substitution) is not empty. A call whose Go
// form returns an error where the row is empty drops it, which is nil: a
// declared row such as Task's E may be empty at the site (stage D3b round
// 1 review m4: one owner of the empty-row drop).
func failsHere(c *check.Call) bool { return len(rowElems(c.Fails)) > 0 }

// callText is a call's Go text, whether it returns a value, and whether its
// Go form returns an error.
func (fc *funcCtx) callText(x *syntax.CallExpr, c *check.Call) (string, bool, bool) {
	args := x.Args
	if x.Trailing != nil {
		args = append(append([]syntax.Expr{}, args...), nil) // the trailing block, lowered below
	}
	switch c.Kind {
	case check.CallTestReport:
		return fc.l.helper("Reported") + "(" + fc.value(x.Args[0]) + ")", false, false
	case check.CallFunc:
		if g := fc.uiGroup(x, c); g != nil {
			return fc.groupCall(x, c, g) // a component call (uigroup.go)
		}
		sp := fc.specAt(x, c)
		if sp == nil && fc.inGroup != x && fc.inlineAt(x, c) {
			return "", false, false // the value is fc.inlined
		}
		fd := fc.l.useFunc(c.Func, x)
		if b := check.GoBuiltin(c.Func); b != "" {
			return fc.builtinCall(x, c, args, b), len(c.Func.Sig.Results) > 0, false
		}
		if userExtern(c.Func) {
			return fc.hostCall(x, c, args), len(c.Func.Sig.Results) > 0, c.Func.Sig.Fallible
		}
		if body, name, ok := fc.l.stdBody(fd); ok {
			if c.Recv != nil && c.RecvIsParam() {
				// An Ergo dot-form function whose first parameter is the
				// receiver passes its receiver as the body's first operand.
				return fc.stdCall(x, c, append([]syntax.Expr{c.Recv}, args...), body, name)
			}
			if c.Recv != nil {
				ice(x, "a dot call to the std function %s", c.Func.Name)
			}
			return fc.stdCall(x, c, args, body, name)
		}
		list := args
		if c.Recv != nil {
			list = append([]syntax.Expr{c.Recv}, args...)
		}
		// A *T function called on an addressable T takes the receiver's
		// address where the receiver is evaluated, so a later argument's
		// spill keeps the place, never a copy (types.md, Methods 1 and 5).
		addr := false
		if c.BorrowsReceiver() {
			_, isPtr := fc.typeOf(c.Recv).(*check.Pointer)
			addr = !isPtr
		}
		// A call whose callbacks are all known goes to the known variant
		// (known.go), its literals lowered plain.
		known := fc.knownSite(x, c)
		// A call whose result its statement discards goes to the variant
		// with no result (forms.go, droppedSite).
		dropped := !known && fc.droppedSite(x, c, fd)
		// A call of a known instance goes to its plain copy (mono.go).
		var mono *specCopy
		if sp == nil && !known {
			mono = fc.monoAt(x, c, c.Func, c.TypeArgs)
		}
		// A call whose result its caller only matches writes the caller's
		// slots (slot.go).
		var slot *slotSite
		if !known && !dropped && sp == nil && mono == nil { // a plain instance copy has no slot variant
			slot = fc.slotAdmit(x, c, fd)
		}
		// An argument for a parameter func(…) T whose T a block with no
		// value binds needs no adapter: a function value with no result
		// and the instance's func(…) struct{} are one Go shape (C11).
		vals := fc.callArgsAddr(list, x, addr)
		if c.ReadsClaimReceiver() {
			if _, borrowed := fc.typeOf(c.Recv).(*check.Pointer); borrowed {
				vals[0] = "*(" + vals[0] + ")"
			}
		}
		vals = fc.valueSource(x, c, vals)
		if fd.method == nil && !known {
			if text := fc.handoverAppend(x, c, vals); text != "" {
				// A hand-over Append (handover.go).
				return text, true, fd.fallible
			}
		}
		var head string
		var rest []string
		if fd.method != nil {
			if len(vals) == 0 {
				ice(x, "a method call with no receiver")
			}
			name := fd.name
			if fc.l.vals != nil && fc.l.vals.ownCall[x] {
				// The owned body, a method too (V5).
				fc.ownedCallSite(x, c)
				name = fc.l.pkgName(ownedKey(c.Func), c.Func.Name+"Owned")
			}
			if known {
				name = fc.l.knownName(c.Func, fd)
			}
			if dropped {
				name = fc.l.droppedName(c.Func, fd)
			}
			head, rest = "("+vals[0]+")."+name, vals[1:]
			if mono != nil {
				// The copy is a plain function of the receiver.
				head, rest = mono.name, vals
			}
		} else {
			// Info names every type argument of a generic call: written,
			// inferred, bound by a dot call's receiver (D-D8) or by an
			// instance in parentheses, (Fn[int])(1) (D-E1, Info.Instances).
			name := fd.name
			if fc.l.vals != nil && fc.l.vals.ownCall[x] {
				// The body that takes its owned arguments as they are
				// passed: this call passes them unshared (values.go, V5).
				fc.ownedCallSite(x, c)
				name = fc.l.pkgName(ownedKey(c.Func), c.Func.Name+"Owned")
			}
			if known {
				name = fc.l.knownName(c.Func, fd)
			}
			if dropped {
				name = fc.l.droppedName(c.Func, fd)
			}
			if slot != nil {
				name = fc.l.slotName(c.Func, fd)
				vals = append(vals, slotArgs(slot.sl)...)
			}
			head, rest = name+fc.typeArgs(c.Func.Sig, c.TypeArgs, x), vals
			if sp != nil && !known {
				// The copy for the known record (record.go): one
				// instance, so no type arguments.
				head = sp.name
			} else if !known && !dropped && slot == nil && fd.pure {
				if v, ok := fc.tabAt(c, vals); ok {
					return v, true, false // the function's table (tabulate.go)
				}
			}
			if mono != nil {
				head = mono.name // one instance: no type arguments
			}
		}
		// A pure function takes no environment (pure.go): no Task result
		// and no witness either, so its call passes its operands alone.
		var lead []string
		if sp != nil && sp.wit != nil && !known || mono != nil && mono.wits != nil {
			// The copy for a known witness takes none (witspec.go), nor
			// does a copy for an instance whose witnesses are known
			// (mono.go monoWitnesses).
		} else {
			lead = fc.witnessArgsExcept(c.Func, fc.l.info.Instances[x], x, mono.claimParams())
		}
		if !fd.envFree {
			lead = append(fc.taskDestArgs(x, c, c.Func.Sig), lead...)
		}
		rest = append(lead, rest...)
		return head + "(" + strings.Join(rest, ", ") + ")", len(c.Func.Sig.Results) > 0 && !dropped, fd.fallible
	case check.CallOp:
		if c.Recv == nil || c.Op == nil {
			ice(x, "an operation call with no receiver or operation")
		}
		return fc.opCallExpr(x, c, args)
	case check.CallProviderOp, check.CallLawOp:
		var cap *check.Named
		if c.Kind == check.CallLawOp {
			// A bare operation call in a member law calls the provider
			// under test, which the law's run binds to its own operation
			// type's capability (tests.go, Laws).
			if fc.l.tests == nil || fc.l.tests.law == nil || fc.l.tests.law.Owner == nil || c.Op == nil {
				ice(x, "an operation call of a law outside the law's test-build body")
			}
			own, ok := fc.l.tests.law.Owner.Type.(*check.Named)
			if !ok {
				ice(x, "a law whose operation type is not named")
			}
			cap = own
		} else {
			sel, ok := unparen(x.Fun).(*syntax.SelectorExpr)
			if !ok || c.Op == nil {
				ice(x, "a capability call that is not Cap.op(…)")
			}
			named, ok := fc.typeOf(sel.X).(*check.Named)
			if !ok {
				ice(sel.X, "a capability with no named type")
			}
			cap = named
		}
		// The interruption point (runtime.md, I1): before the operands, so
		// no poll separates an operand's delivered value (a Pop's, a Wait's,
		// any call's result) from the operation that receives it. The
		// operands then run once and in order. A checked Close starts a
		// release instead (entersRelease).
		if fc.frame.polls && !fc.entersRelease(x) {
			fc.poll(x)
			if fc.lastPos == x.Pos() {
				// The call's own Go line follows its directive (identify),
				// so the call table and a defect name it, not the poll.
				fc.lastPos = syntax.NoPos
			}
		}
		vals := fc.callArgs(args, x)
		env := fc.envExpr(x)
		if recv := fc.l.tests.lawOwnOf(c); recv != "" {
			// A law of a generic operation type calls the provider it
			// takes (lawDecl), as a call on a value of the type does.
			return fc.opCall(cap, c.Op, fc.typeOf(x), append([]string{recv}, vals...), env, x, c, x)
		}
		if c.Kind == check.CallLawOp && fc.l.runtimeNamed(cap, x) {
			// A law of an extern Go type (std rand.Stream, time.Timeline)
			// calls the bound value's runtime method, with that body's
			// hidden arguments and no task, as a call on a value does.
			return fc.opCall(cap, c.Op, fc.typeOf(x), append([]string{env + "." + fc.l.envField(cap)}, vals...), env, x, c, x)
		}
		// A capability's operation takes the running task first (rows.md,
		// Rows 7).
		vals = append([]string{taskOf(env)}, vals...)
		return env + "." + fc.l.envField(cap) + "." + memberName(c.Op.Name) + "(" + strings.Join(vals, ", ") + ")", len(c.Op.Sig.Results) > 0, len(rowElems(c.Op.Sig.Errors)) > 0
	case check.CallFuncValue:
		// A value of a declared function type (Seq[T]) calls through its
		// underlying signature.
		ft := fc.typeOf(x.Fun)
		if n, isNamed := ft.(*check.Named); isNamed {
			ft = n.Underlying()
		}
		sig, ok := ft.(*check.Signature)
		if !ok {
			ice(x.Fun, "a called value that is not a function")
		}
		if fc.inlineAt(x, c) {
			return "", false, false // a substituted literal (inline.go)
		}
		if text, hasValue, fallible, ok := fc.recordCallText(x, c, sig); ok {
			return text, hasValue, fallible // a field of a known record (record.go)
		}
		vals := fc.callArgs(append([]syntax.Expr{x.Fun}, args...), x)
		if id, ok := unparen(x.Fun).(*syntax.Ident); ok {
			if v, ok := fc.l.info.Uses[id].(*check.Var); ok && fc.plain[v] {
				// A known variant's callback (known.go): a direct Go call,
				// with no environment and no error.
				return vals[0] + "(" + strings.Join(vals[1:], ", ") + ")", len(sig.Results) > 0, false
			}
		}
		// The uniform shape returns a Go value even with no result: struct{}
		// (typeCtx.funcType), which call discards.
		return vals[0] + "(" + strings.Join(append(fc.taskDestArgs(x, c, sig), vals[1:]...), ", ") + ")", true, true
	}
	ice(x, "an unknown call kind %d", c.Kind)
	return "", false, false
}

// userExtern reports an extern that does not bind the Ergo runtime (C26,
// 196x; a runtime-bound extern is the trusted door, stdBody): the
// checker admits one only with a signature of basic types, no needs row,
// no fails row but go.Error (G4), no type parameters and at most one
// result, and with a target in
// Go's standard library (check/extern.go).
func userExtern(f *check.Func) bool {
	return f != nil && f.Decl != nil && f.Decl.Extern != nil && f.Decl.Extern.Target != nil && !check.BindsRuntime(f) && !f.Pkg.Host() && check.GoBuiltin(f) == ""
}

// builtinCall is the Go text of the call x of an extern that binds Go's
// builtin b (check/builtin.go): the builtin itself, with no Go function
// between, its operands evaluated as a call's are (and its slice operand
// clipped as the value rule requires, valueSource). A borrow operand,
// copy's dst and clear's slice, is written through.
func (fc *funcCtx) builtinCall(x *syntax.CallExpr, c *check.Call, args []syntax.Expr, b string) string {
	list := args
	if c.Recv != nil {
		list = append([]syntax.Expr{c.Recv}, args...)
	}
	vals := fc.callArgsAddr(list, x, false)
	vals = fc.valueSource(x, c, vals)
	for i, p := range c.Func.Sig.Params {
		if _, ok := p.Type.(*check.Pointer); ok && i < len(vals) {
			vals[i] = "*(" + vals[i] + ")"
		}
	}
	if check.AppendsString(c.Func) {
		// Go's append at its string shape: the bytes of s, spread.
		b = "appendString"
		if builtinLowering != "call" {
			return "append(" + vals[0] + ", " + vals[1] + "...)"
		}
	}
	if check.AppendSpreads(c.Func) {
		// One bulk append (SL2): Go's append(xs, ys...).
		if builtinLowering == "call" {
			return fc.l.builtinHelper("appendAll", x) + "(" + vals[0] + ", " + vals[1] + ")"
		}
		text := "append(" + vals[0] + ", " + vals[1] + "...)"
		if fc.stmtCall == x {
			return "_ = " + text // Go's append is not an expression statement.
		}
		return text
	}
	if builtinLowering == "call" {
		return fc.l.builtinHelper(b, x) + "(" + strings.Join(vals, ", ") + ")"
	}
	if b == "delete" {
		// Go's delete is a statement; the binding's value is the Map it
		// wrote (check/builtin.go). A statement call (the in-place
		// m = m.Delete(k), mapStore) is the builtin alone; elsewhere the
		// Map is bound once so it is read after.
		if fc.stmtCall == x {
			return "delete(" + vals[0] + ", " + vals[1] + ")"
		}
		m := fc.temp("t")
		fc.line(m + " := " + vals[0])
		fc.line("delete(" + m + ", " + vals[1] + ")")
		return m
	}
	return b + "(" + strings.Join(vals, ", ") + ")"
}

// builtinLowering "call" is the reference of builtinCall: each builtin is
// called through a Go function of the program that calls it, as the
// prelude's Append called its runtime/v1 wrapper before OPT4b. It is set by
// a test, or by a build with
// -ldflags=-X=github.com/cevr/ergo/internal/stage0/lower.builtinLowering=call.
// TestBuiltinsAgree runs generated programs under both.
var builtinLowering string

// builtinHelpers are the reference's Go functions, by builtin; ORD stands
// for the import name of Go's cmp.
var builtinHelpers = sync.OnceValue(func() map[string]string {
	return map[string]string{
		"append":       "[T any](xs []T, x T) []T { return append(xs, x) }",
		"appendString": "(xs []byte, s string) []byte { return append(xs, s...) }",
		"len":          "[T any](xs []T) int { return len(xs) }",
		"cap":          "[T any](xs []T) int { return cap(xs) }",
		"copy":         "[T any](dst []T, src []T) int { return copy(dst, src) }",
		"clear":        "[T any](xs []T) { clear(xs) }",
		"delete":       "[K comparable, V any](m map[K]V, k K) map[K]V { delete(m, k); return m }",
		"min":          "[T ORD.Ordered](a T, b T) T { return min(a, b) }",
		"max":          "[T ORD.Ordered](a T, b T) T { return max(a, b) }",

		// appendAll is the reference of the spread binding (check.AppendSpreads).
		"appendAll": "[T any](xs []T, ys []T) []T { return append(xs, ys...) }",
	}
})

// builtinHelper is the name of the reference's Go function for b, written
// once.
func (l *lowerer) builtinHelper(b string, site syntax.Node) string {
	name := l.pkgName(pkgKey{"builtin", b}, "ergoBuiltin_"+b)
	if l.builtinDone == nil {
		l.builtinDone = map[string]bool{}
	}
	if !l.builtinDone[b] {
		l.builtinDone[b] = true
		text := builtinHelpers()[b]
		if strings.Contains(text, "ORD.") {
			text = strings.ReplaceAll(text, "ORD.", l.hostPkg("cmp", site)+".")
		}
		// l.gen, not l.user: a body may be written to l.user while it is
		// emitted (a test's function), and the helper is a declaration
		// of its own.
		l.gen.WriteString("func " + name + text + "\n\n")
	}
	return name
}

// hostCall is the Go text of the call x of the user extern c.Func: a direct
// call of its Go target, with no environment, no wrapper and no poll (a
// host call is not an interruption point; runtime.md). The extern is never
// a value (P3), so this is its only lowering. Go checks the call against
// the Ergo signature: every argument is already typed (a literal lowers
// as T(lit), 196u: no untyped constants), and hostStmt binds the result
// at its Ergo result's Go type. A target whose signature is not assignable
// is go build's error, at the call's //line (D-E5).
func (fc *funcCtx) hostCall(x *syntax.CallExpr, c *check.Call, args []syntax.Expr) string {
	f := c.Func
	if c.RecvIsParam() {
		args = append([]syntax.Expr{c.Recv}, args...)
	}
	if (c.Recv != nil && !c.RecvIsParam()) || len(f.Sig.TParams) > 0 || len(args) != len(f.Sig.Params) || len(f.Sig.Results) > 1 {
		ice(x, "a call of the user extern %s outside its checked domain", f.Name)
	}
	vals := fc.callArgs(args, x)
	if c.RecvIsParam() {
		_, borrowed := fc.typeOf(c.Recv).(*check.Pointer)
		if c.ReadsClaimReceiver() && borrowed {
			vals[0] = "*(" + vals[0] + ")"
		}
	}
	for i, p := range f.Sig.Params {
		if cb, ok := p.Type.(*check.Signature); ok {
			// The adapter is bound once, so hostStmt's check and the call
			// share it rather than each writing the literal.
			vals[i] = fc.spill(fc.hostCallback(fc.bindFunc(vals[i]), cb, x))
		}
	}
	return fc.hostTarget(x, f) + "(" + strings.Join(vals, ", ") + ")"
}

// hostTarget is the Go expression that names the target of the user
// extern f: the imported package's name and the target's name.
func (fc *funcCtx) hostTarget(site syntax.Node, f *check.Func) string {
	path, name := f.Decl.Extern.Split()
	if p, typ, m := f.Decl.Extern.SplitMethod(); f.Pkg != nil && f.Pkg.Host() && p == f.Pkg.Path && path != f.Pkg.Path {
		// A method of a Go type that is an Ergo type of its own, bound as
		// a function of its receiver (GBX4; gobind ownTypeMethods): Go's
		// method expression, time.Duration.String.
		return fc.l.hostPkg(p, site) + "." + typ + "." + m
	}
	return fc.l.hostPkg(path, site) + "." + name
}

// hostCallback adapts fv, an Ergo function value of the uniform shape
// (typeCtx.funcType), to the plain Go function a user extern's callback
// parameter takes (G1; check.externCallback): func(params) result, with
// basic types only. The adapter calls fv with the environment of the code
// that calls the extern, captured here, so the callback runs on its
// caller's task: its interruption points poll that task, and a stop
// unwinds through the Go target as a panic does. The callback type has no
// rows, so fv returns no failure, and the adapter drops its error, which
// is nil. The caller binds fv once (bindFunc, or a parameter's name), so
// the adapter calls the value as it was where the call was made.
func (fc *funcCtx) hostCallback(fv string, sig *check.Signature, site syntax.Node) string {
	if len(sig.Results) > 1 || len(rowElems(sig.Errors)) != 0 || len(rowElems(sig.Uses)) != 0 {
		ice(site, "a user extern callback outside its checked domain")
	}
	return fc.envClosure(capturedEnv, "e", site, func(env string) (params []string, results, body string) {
		args := []string{env}
		for _, p := range sig.Params {
			name := fc.scope.alloc("p")
			params = append(params, name+" "+fc.goType(p.Type))
			args = append(args, name)
		}
		ind := strings.Repeat("\t", fc.depth+1)
		call := fv + "(" + strings.Join(args, ", ") + ")"
		if len(sig.Results) == 0 {
			return params, "", ind + "_, _ = " + call + "\n"
		}
		r := fc.scope.alloc("r")
		return params, " " + fc.goType(sig.Results[0]), ind + r + ", _ := " + call + "\n" + ind + "return " + r + "\n"
	})
}

// hostValue lowers the user extern f used as a value (G1): a literal of the
// uniform shape (typeCtx.funcType) that calls the Go target, as hostCall
// and hostStmt write a direct call: the `if false { defer … }` check that
// the target is called, and the result bound at its Ergo type. A callback
// parameter is adapted with the environment the value is called with.
func (fc *funcCtx) hostValue(f *check.Func, sig *check.Signature, site syntax.Node) string {
	if len(sig.TParams) > 0 || len(sig.Results) > 1 {
		ice(site, "the user extern %s used as a value outside its checked domain", f.Name)
	}
	callbacks := false
	for _, p := range sig.Params {
		if _, ok := p.Type.(*check.Signature); ok {
			callbacks = true
		}
	}
	envParam := "_"
	if callbacks {
		envParam = "e"
	}
	return fc.envClosure(callerEnv, envParam, site, func(env string) (params []string, results, body string) {
		fc.depth++
		defer func() { fc.depth-- }()
		var args []string
		for _, p := range sig.Params {
			name := fc.scope.alloc("p")
			params = append(params, name+" "+fc.goType(p.Type))
			if cb, ok := p.Type.(*check.Signature); ok {
				name = fc.hostCallback(name, cb, site)
			}
			args = append(args, name)
		}
		ind := strings.Repeat("\t", fc.depth)
		text := fc.hostTarget(site, f) + "(" + strings.Join(args, ", ") + ")"
		body = ind + "if false { defer " + text + " }\n"
		if sig.Fallible {
			// A target that fails go.Error (G4): hostFallible's binding,
			// with the error returned as the value's failure.
			e := fc.scope.alloc("err")
			body += ind + "var " + e + " error\n"
			if len(sig.Results) == 0 {
				return params, fc.valueResults(nil), body + ind + e + " = " + text + "\n" + ind + "return struct{}{}, " + fc.l.goErrorOf() + "(" + e + ")\n"
			}
			r := fc.scope.alloc("r")
			body += ind + "var " + r + " " + fc.goType(sig.Results[0]) + "\n" + ind + r + ", " + e + " = " + text + "\n"
			return params, fc.valueResults(sig.Results[0]), body + ind + "return " + r + ", " + fc.l.goErrorOf() + "(" + e + ")\n"
		}
		if len(sig.Results) == 0 {
			return params, fc.valueResults(nil), body + ind + text + "\n" + ind + "return struct{}{}, nil\n"
		}
		r := fc.scope.alloc("r")
		return params, fc.valueResults(sig.Results[0]), body + ind + "var " + r + " " + fc.goType(sig.Results[0]) + " = " + text + "\n" + ind + "return " + r + ", nil\n"
	})
}

// stdValue lowers the std extern f, whose runtime/v1 body is body, used as
// a value (G1): a literal of the uniform shape that calls the body. The
// checker admits only a body with no hidden argument, no function
// parameter, no type parameter and no deferred Seq (check.externValue), so
// the call reads no environment and is made exactly as a direct call's.
func (fc *funcCtx) stdValue(f *check.Func, body v1.Body, name string, sig *check.Signature, site syntax.Node) string {
	if len(body.Hidden) > 0 || len(body.TypeParams) > 0 || defersCall(body) || len(sig.Results) > 1 || len(body.Params) != len(sig.Params) {
		ice(site, "the std extern %s used as a value, whose body the checker does not admit as one", f.Name)
	}
	for _, p := range body.Params {
		if p.Func != nil {
			ice(site, "the std extern %s used as a value takes a function", f.Name)
		}
	}
	envParam := "_"
	return fc.envClosure(callerEnv, envParam, site, func(_ string) (params []string, results, text string) {
		fc.depth++
		defer func() { fc.depth-- }()
		var vals []string
		for _, p := range sig.Params {
			name := fc.scope.alloc("p")
			params = append(params, name+" "+fc.goType(p.Type))
			vals = append(vals, name)
		}
		var result check.Type
		if len(sig.Results) == 1 {
			result = sig.Results[0]
		}
		call := fc.stdResult(body, result, "", site, func(env string) string {
			return fc.runtimeCall(name, body, "", "", vals, env, nil, nil, site)
		})
		ind := strings.Repeat("\t", fc.depth)
		return params, fc.valueResults(result), uniformBody(ind, call, goValue(body), result != nil, goFallible(body))
	})
}

// hostCalled reports a call of a user extern (hostCall).
func hostCalled(c *check.Call) bool { return c.Kind == check.CallFunc && userExtern(c.Func) }

// hostStmt is the Go statement of the call x of a user extern, whose Go
// text is text (hostCall), in every use: call's value, and callStmt's
// statement or discard. Both run after the call's //line directive, so
// go build reports either check at the Ergo call's line.
//
// First it writes `if false { defer pkg.F(args) }`, the same call text in
// a statement that admits only a function call, so Go proves the call a
// call. Without it, the call time.Duration(x) of `extern go time.Duration
// func F(x float64) duration` would be a conversion that truncates x; under
// defer it is "defer requires function call, not conversion". A constant
// fails ("cannot call"). A variadic target (fmt.Sprint) passes, and so does
// a generic Go function (cmp.Compare): Go infers its type arguments from
// the typed arguments, as it does at the call itself. The block is never
// run, and the Go compiler drops it. Go's qualified built-ins (unsafe.Sizeof)
// would fail under defer; the checker refuses a target in unsafe (S108), so
// none reaches here (hostPkg).
//
// Then it binds the result to v at its Ergo result's Go type, the blank
// identifier when the result is discarded, so a target's float64 result is
// go build's error wherever the Ergo int is used or dropped. The call is
// made once.
func (fc *funcCtx) hostStmt(x *syntax.CallExpr, c *check.Call, v, text string) string {
	fc.line("if false { defer " + text + " }")
	switch {
	case len(c.Func.Sig.Results) == 0:
		return text
	case v == "":
		ice(x, "a result of the user extern %s with no variable", c.Func.Name)
	}
	return "var " + v + " " + fc.goType(c.Func.Sig.Results[0]) + " = " + text
}

// hostFallible writes the call x of a user extern that fails go.Error (G4;
// decision O14), whose Go target's last result is error: hostStmt's call
// check, then the call, its result bound to v at the Ergo result's Go type
// and its error to e, typed error, so a target whose results differ is go
// build's error at the call's line. A non-nil error becomes
// the go.Error that keeps it (v1.GoErrorOf, IG5). The partial value a Go
// function returns with an error (strconv's limit on a range error) is
// dropped: the caller reads v only when e is nil, as an Ergo failure has
// no value.
func (fc *funcCtx) hostFallible(x *syntax.CallExpr, c *check.Call, v, e, text string) {
	fc.line("if false { defer " + text + " }")
	fc.line("var " + e + " error")
	if v == "" {
		fc.line(e + " = " + text)
	} else {
		fc.line("var " + v + " " + fc.goType(c.Func.Sig.Results[0]))
		fc.line(v + ", " + e + " = " + text)
	}
	fc.goErrorOf(x, e)
}

// hostPkg is the name in main.go of the Go package path that a user
// extern's target names, imported under that name (module.go). The naming
// pass gave it (hostImportNames), so it never collides with a generated
// or a declared name, and two packages with one last element (math/rand/v2
// and crypto/rand) get two names.
func (l *lowerer) hostPkg(path string, site syntax.Node) string {
	if path == "time" {
		return l.timePkg()
	}
	if first, _, _ := strings.Cut(path, "/"); (first == "" || strings.Contains(first, ".")) && !l.goModule.covers(path) && path != hostFSImport {
		ice(site, "the Go package %q is outside Go's standard library and in no module of the go.mod beside ergo.mod; the loader refuses it (IG7)", path)
	}
	if path == "unsafe" {
		// Go's unsafe holds the qualified built-ins, whose calls the
		// hostStmt check (defer) does not admit.
		ice(site, "a user extern of Go's unsafe, which the checker refuses (S108: Ergo has no unsafe)")
	}
	if l.hostImports == nil {
		l.hostImports = map[string]bool{}
	}
	l.hostImports[path] = true
	return l.pkgName(pkgKey{"import", path}, hostBase(path))
}

// hostImportNames reserves, in the naming pass, the import name of every Go
// package a user extern of the program names as its target, in path order.
func (l *lowerer) hostImportNames(pkgs []*check.Package) {
	seen := map[string]bool{}
	var paths []string
	for _, p := range pkgs {
		for _, f := range l.canon.funcs(p) {
			if _, own := check.ModuleBody(f); !userExtern(f) && !own {
				continue
			}
			if path, _ := f.Decl.Extern.Split(); path != "time" && !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
	}
	// The Go interface parameter of a Go function the program calls (an
	// `own io.Reader` of a binding it imports): the IR spells a Go
	// value's conversion to it (opsConv, ir_with.go; IR-GOCALLS-4) and
	// another Go interface's (goWiden, ir_govar.go; IR-GOCALLS-5), though
	// the program may not import its package.
	for _, p := range pkgs {
		for _, c := range p.Info.Calls {
			if c == nil || c.Func == nil || c.Func.Sig == nil || c.Func.Pkg == nil || !c.Func.Pkg.Host() {
				continue
			}
			for _, q := range c.Func.Sig.Params {
				if n, ok := q.Type.(*check.Named); ok && goInterface(n) && n.Obj.Pkg.Path != "time" && !seen[n.Obj.Pkg.Path] {
					seen[n.Obj.Pkg.Path] = true
					paths = append(paths, n.Obj.Pkg.Path)
				}
			}
		}
	}
	// Every Go package the program reaches through import go (libraryPackages).
	l.libraries()
	for _, p := range l.goPkgs {
		if p.Path != "time" && !seen[p.Path] {
			seen[p.Path] = true
			paths = append(paths, p.Path)
		}
	}
	if builtinLowering == "call" {
		// The reference's builtin helpers, and Go's cmp for min and max
		// (builtinHelper): reserved, written only where a call needs one.
		var bs []string
		for b := range builtinHelpers() {
			bs = append(bs, b)
		}
		sort.Strings(bs)
		for _, b := range bs {
			l.pkgName(pkgKey{"builtin", b}, "ergoBuiltin_"+b)
		}
		if !seen["cmp"] {
			paths = append(paths, "cmp")
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		l.pkgName(pkgKey{"import", path}, hostBase(path))
	}
}

// hostBase is the preferred Go name of an import of path: its last element,
// or the one before a major version (math/rand/v2 is rand), as an
// identifier.
func hostBase(path string) string {
	elems := strings.Split(path, "/")
	base := elems[len(elems)-1]
	if len(elems) > 1 && len(base) > 1 && base[0] == 'v' && strings.Trim(base[1:], "0123456789") == "" {
		base = elems[len(elems)-2]
	}
	return strings.NewReplacer("-", "_", ".", "_").Replace(base)
}

// taskDestArgs are the leading arguments of a call of a declared function
// or a function value: the environment. A returned Task is an owned value
// (L8 B3t): the caller registers it where it receives it, so no
// destination frame is passed.
func (fc *funcCtx) taskDestArgs(x *syntax.CallExpr, _ *check.Call, _ *check.Signature) []string {
	return []string{fc.envExpr(x)}
}

// callArgs lowers a call's operands left to right, with each argument's
// implicit conversion. A nil operand is the call's trailing block.
func (fc *funcCtx) callArgs(list []syntax.Expr, call *syntax.CallExpr) []string {
	return fc.callArgsAddr(list, call, false)
}

// callArgsAddr is callArgs; with addr, the first operand is a receiver
// place whose address is the operand.
func (fc *funcCtx) callArgsAddr(list []syntax.Expr, call *syntax.CallExpr, addr bool) []string {
	later := make([]bool, len(list)+1)
	for i := len(list) - 1; i >= 0; i-- {
		later[i] = later[i+1] || (list[i] != nil && (fc.emits(list[i]) || fc.handsOff(list[i])))
	}
	parts := fc.partsFrom(list)
	out := make([]string, len(list))
	for i, x := range list {
		if x == nil {
			out[i] = fc.funcLit(nil, call.Trailing.List, call.Trailing)
			continue
		}
		switch {
		case i == 0 && addr:
			out[i] = fc.place(x, later[1])
		case i == 0 && x == call.Fun:
			out[i] = fc.value(x)
		default:
			out[i] = fc.assigned(x)
		}
		if (later[i+1] || i >= parts) && !fc.isConst(x) {
			out[i] = fc.spill(out[i])
		}
	}
	fc.handParts(list)
	if c := fc.l.info.Calls[call]; c != nil && c.Site != nil {
		out = append(out, fc.siteValue(call, c.Site))
	}
	return out
}

// siteValue is the CallSite the call x passes for the final parameter it
// leaves out (types.md, Call sites): where x starts, as a defect names it.
// Its Pkg is the package variable of the call's package (siteid.go), which
// nothing writes, and its other fields constants, so it runs after the
// written operands with no spill.
func (fc *funcCtx) siteValue(x *syntax.CallExpr, site *check.Named) string {
	file, line, column, pkg, id := fc.l.callSite(x)
	td := fc.l.typeDecl(site.Obj, x)
	return fmt.Sprintf("%s{%s: %q, %s: %d, %s: %d, %s: %s, %s: %d}", fc.goType(site), td.fieldName["File"], file, td.fieldName["Line"], line, td.fieldName["Column"], column, td.fieldName["Pkg"], pkg, td.fieldName["Id"], id)
}

// typeArgs writes a generic call's type-kinded arguments, from the call's
// Info: the row arguments are erased.
func (fc *funcCtx) typeArgs(sig *check.Signature, args []check.Type, site syntax.Node) string {
	var out []string
	for i, tp := range sig.TParams {
		if !fc.l.goParam(tp) {
			continue
		}
		if i >= len(args) {
			ice(site, "a generic call with %d type arguments for %d parameters", len(args), len(sig.TParams))
		}
		out = append(out, fc.goArg(tp, args[i]))
	}
	if len(out) == 0 {
		return ""
	}
	return "[" + strings.Join(out, ", ") + "]"
}

// envExpr is the current environment, which every call receives: every Go
// function the lowering writes binds one (stage D3b, Rule 1).
func (fc *funcCtx) envExpr(site syntax.Node) string {
	if fc.env == "" {
		ice(site, "a call where no environment is bound")
	}
	return fc.env
}

// funcValue lowers a declared function used as a value: a closure of the
// uniform shape that calls it. An explicit instance, Fn[int], is inst
// (Info.Instances) and passes its type arguments; a bare generic
// function's come from Go's inference on the closure's typed parameters,
// so every type-kinded parameter must appear in a parameter type.
func (fc *funcCtx) funcValue(f *check.Func, t check.Type, site syntax.Node, inst *check.Instance) string {
	sig, ok := t.(*check.Signature)
	if !ok {
		ice(site, "the function %s used as a value has no function type", f.Name)
	}
	if f.Pkg.Host() {
		// A Go function of import go (wf10 D2): passed to a Go function
		// parameter it is Go's own function, as hand Go passes
		// sha256.New; elsewhere a literal of the uniform shape that calls
		// it, as a user extern's (check.GoDirectSig admits only a type
		// whose Go form needs no conversion).
		if fc.goDirect[site] {
			return fc.hostTarget(site, f)
		}
		return fc.hostValue(f, sig, site)
	}
	fd := fc.l.useFunc(f, site)
	// An extern with no Go function of its own (a user extern's target, a
	// std body of runtime/v1) is a value through a literal of the uniform
	// shape that calls it (G1; the checker admits only externs whose call
	// needs no hidden argument, check.externValue). A prelude intrinsic is
	// a Go function, which an operation table reaches when the extern
	// satisfies an operation (196m: Sleep makes LiveScheduler a Scheduler).
	if userExtern(f) {
		return fc.hostValue(f, sig, site)
	}
	if body, name, std := fc.l.stdBody(fd); std {
		return fc.stdValue(f, body, name, sig, site)
	}
	if inst == nil {
		for _, tp := range f.Sig.TParams {
			if fc.l.goParam(tp) && !paramsMention(f.Sig, tp) {
				unreachable(site, ruleGenericValue, "the generic function %s used as a value with no instance, and its type parameter %s in no parameter", f.Name, tp.Name)
			}
		}
	}
	return fc.declaredValue(f, fd, sig, site, inst, "")
}

// methodValue196 lowers x.f, the function f on x's type taken as a value
// (types.md, Methods 2; check.Info.MethodValues): x is evaluated here,
// once, and the closure funcValue writes passes it as f's first argument,
// as Go's method value binds its receiver. The checker admits only an
// Ergo function whose first parameter takes x by value.
func (fc *funcCtx) methodValue196(x *syntax.SelectorExpr, f *check.Func) string {
	sig, ok := fc.typeOf(x).(*check.Signature)
	if !ok {
		ice(x, "the method value %s has no function type", x.Sel.Name)
	}
	recv := fc.value(x.X)
	if _, ptr := fc.typeOf(x.X).(*check.Pointer); ptr {
		recv = "*" + recv // a borrow's value, copied as a call's argument is
	}
	recv = fc.spill(recv)
	fd := fc.l.useFunc(f, x)
	if fc.plainMVs[x] {
		return fc.plainMethodValue(fd, sig, x, recv)
	}
	return fc.declaredValue(f, fd, sig, x, fc.l.info.Instances[x], recv)
}

// plainMethodValue is the known pure method value x (pureMethodValue,
// knownSite) as a plain Go closure, func(params) R, over recv, the
// receiver's copy: a direct call of the function, which takes no
// environment and cannot fail, as a known pure literal's body is.
func (fc *funcCtx) plainMethodValue(fd *funcDecl, sig *check.Signature, x *syntax.SelectorExpr, recv string) string {
	return fc.envClosure(plainEnv, "", x, func(string) (params []string, results, body string) {
		args := []string{recv}
		for _, p := range sig.Params {
			name := fc.scope.alloc("p")
			params = append(params, name+" "+fc.goType(p.Type))
			args = append(args, name)
		}
		head := fd.name
		if fd.method != nil {
			head, args = args[0]+"."+fd.name, args[1:]
		}
		call := head + "(" + strings.Join(args, ", ") + ")"
		ind := strings.Repeat("\t", fc.depth+1)
		if len(sig.Results) == 1 {
			return params, " " + fc.goType(sig.Results[0]), ind + "return " + call + "\n"
		}
		return params, "", ind + call + "\n"
	})
}

// declaredValue is the closure of the uniform shape that calls the
// declared function f (funcValue), with recv, when not "", as its first
// argument before the value's parameters (methodValue196).
func (fc *funcCtx) declaredValue(f *check.Func, fd *funcDecl, sig *check.Signature, site syntax.Node, inst *check.Instance, recv string) string {
	// The value has the one Go shape of every function value; for a pure
	// function the closure discards its environment (pure.go).
	envParam := "env"
	if fd.envFree {
		envParam = "_"
	}
	return fc.envClosure(callerEnv, envParam, site, func(env string) (params []string, results, body string) {
		lead := fd.envLead(env)
		var args []string
		if recv != "" {
			args = append(args, recv)
		}
		for _, p := range sig.Params {
			name := fc.scope.alloc("p")
			params = append(params, name+" "+fc.goType(p.Type))
			args = append(args, name)
		}
		// An instance's witnesses, from its operations (witness.go): a
		// struct value passed on each call of the value.
		var mono *specCopy
		var head string
		switch {
		case fd.method != nil:
			head, args = args[0]+"."+fd.name, args[1:]
		case inst != nil:
			head = fd.name + fc.typeArgs(f.Sig, inst.TypeArgs, site)
			if mono = fc.monoAt(nil, nil, f, inst.TypeArgs); mono != nil {
				head = mono.name // the instance's plain copy (mono.go)
				fc.monoWitnesses(mono, inst)
			}
		default:
			head = fd.name
		}
		if mono == nil || mono.wits == nil {
			lead = append(lead, fc.witnessArgsExcept(f, inst, site, mono.claimParams())...)
		}
		args = append(lead, args...)
		call := head + "(" + strings.Join(args, ", ") + ")"
		var result check.Type
		if len(sig.Results) == 1 {
			result = sig.Results[0]
		}
		ind := strings.Repeat("\t", fc.depth+1)
		body = uniformBody(ind, call, len(f.Sig.Results) > 0, result != nil, fd.fallible)
		return params, fc.valueResults(result), body
	})
}

// paramsMention reports whether a parameter type of sig names tp.
func paramsMention(sig *check.Signature, tp *check.TypeParam) bool {
	for _, p := range sig.Params {
		if walkType(p.Type, func(t check.Type, _ bool) bool { return t == tp }) {
			return true
		}
	}
	return false
}

// walkType reports whether visit holds for t or a type inside it; visit's
// second argument says the type is a function type's result.
func walkType(t check.Type, visit func(t check.Type, result bool) bool) bool {
	var walk func(t check.Type, result bool) bool
	walk = func(t check.Type, result bool) bool {
		if visit(t, result) {
			return true
		}
		switch t := t.(type) {
		case *check.Named:
			for _, a := range t.TArgs {
				if walk(a, false) {
					return true
				}
			}
		case *check.Slice:
			return walk(t.Elem, false)
		case *check.Array:
			return walk(t.Elem, false)
		case *check.Map:
			return walk(t.Key, false) || walk(t.Elem, false)
		case *check.Pointer:
			return walk(t.Elem, false)
		case *check.Tuple:
			for _, e := range t.Types {
				if walk(e, false) {
					return true
				}
			}
		case *check.Signature:
			for _, p := range t.Params {
				if walk(p.Type, false) {
					return true
				}
			}
			for _, r := range t.Results {
				if walk(r, true) {
					return true
				}
			}
		}
		return false
	}
	return walk(t, false)
}

// withExpr lowers with A, …, Z { block } (rows.md, With) as its nesting,
// with A { … with Z { block } … } (With 7): one Go block per operand, the
// first operand outermost, each read from its own With fact (With.Next).
// The block's tail is the with's value, and its untried failure the with's.
func (fc *funcCtx) withExpr(x *syntax.CallExpr) operand {
	w := fc.l.info.Withs[x]
	if w == nil {
		ice(x, "a with with no Withs entry")
	}
	if len(x.Args) == 0 || x.Trailing == nil {
		ice(x, "a with without a context and a block")
	}
	var res operand
	if !fc.noValue(x) {
		res.val = fc.temp("v")
		fc.line("var " + res.val + " " + fc.goType(fc.typeOf(x)))
		fc.armHeldVar(x, res.val)
		fc.armValueVar(x, res.val)
	}
	if fc.fallibleExpr(x) {
		res.err = fc.temp("err")
		fc.line("var " + res.err + " error")
	}
	// The block yields by the one tail rule (D-C1, D-C2): its last
	// statement, through a final if, match or block, assigns the with's
	// value and passes its failure on.
	d := dest{kind: destStmt}
	if res.val != "" || res.err != "" {
		d = dest{kind: destAssign, name: res.val, err: res.err, site: fc.trackResultSite(x, res.val), typ: fc.typeOf(x)}
	}
	fc.with(x, 0, w, d)
	fc.armValueEnd(x, res.val)
	return res
}

// with lowers operand i of the with x, whose fact is w, around the
// operands after it and the block, which yields to d. A context operand
// is a Go block that copies the environment, builds the context's
// providers into the copy and runs what it holds against it, with no
// closure (With 8). A named context's providers are built by its builder;
// an inline or a local context's in place, so a local context is its
// literal at each with that names it, and its recipe has no value at run
// time (rows.md, Context 9).
func (fc *funcCtx) with(x *syntax.CallExpr, i int, w *check.With, d dest) {
	arg := x.Args[i]
	if (w.Next == nil) != (i == len(x.Args)-1) {
		ice(arg, "a with of %d operands whose With.Next chain ends at operand %d", len(x.Args), i+1)
	}
	inner := func() {
		if w.Next != nil {
			fc.with(x, i+1, w.Next, d)
		} else {
			fc.scoped(x.Trailing, func() bool { return fc.yieldList(x.Trailing.List, d) })
		}
	}
	if w.Value != nil {
		fc.contextWith(arg, w.Value, inner) // the context owner (context.go)
		return
	}
	if w.Installs != nil {
		fc.installWith(arg, inner) // a Context value (contextvalues.go)
		return
	}
	if len(w.Contexts) == 0 {
		ice(arg, "a with operand with neither a context nor a context binding (With.Contexts, With.Value)")
	}
	// A named context of an imported user package is built as the root's
	// are (196b U4): the unit sources it. One of a std package is built as
	// a std body is (stdContext). One of neither is a compiler defect.
	if w.Contexts[0].Lit == nil && !fc.l.declaredContext(w.Contexts[0]) {
		ice(arg, "a with of the context %s, which no source file of the program declares", w.Contexts[0].Name)
	}
	// The with lifetime owner (resources.md, Context ownership; runtime.md,
	// With cleanup): a with that acquires a resource opens its own scope on
	// the scope of the code around it. The builder registers each
	// provider's release in it as the provider is built; the block's tasks
	// belong to it (frameScope); the normal end of the block ends it here,
	// and the frame's End ends it on every other exit (v1.Scope.close).
	owning := ownsResources(w)
	if owning && (fc.frame == nil || fc.frame.scope == "") {
		ice(arg, "a with that owns a provider with a Close outside a function body; the checker refuses one (S108, check/frames.go)")
	}
	lit := w.Contexts[0].Lit != nil // an inline or a local context
	build := ""
	if !lit {
		build = fc.l.contextBuilder(w, arg)
	}
	env := fc.temp("env")
	fc.line("{")
	fc.depth++
	outer := fc.envExpr(arg)
	fc.line(env + " := *" + outer)
	if ta := w.Contexts[0].TestAmbient; ta != nil {
		fc.testAmbient(env, ta)
	}
	if tl := w.Contexts[0].TestLoopback; tl != nil {
		fc.line(testLoopbackGrant(fc.l, env, tl))
	}
	if lit {
		// An empty inline context and a pure body may read no capability.
		fc.line("_ = " + env)
	}
	savedWith := ""
	ws := ""
	if owning {
		ws = fc.temp("ws")
		fc.line(ws + " := " + fc.scopeCall("Scope.OpenWith", fc.frameScope(arg), nil, arg))
		if fc.l.holdsRows() {
			// The innermost owning with, for a held context (inforce.go).
			fc.line(env + "." + envWith + " = " + ws)
		}
		savedWith, fc.frame.with = fc.frame.with, ws
	}
	if lit {
		fc.l.localContext(w.Contexts[0], arg)
		fc.buildProviders(w, "(&"+env+")", outer, ws)
	} else {
		call := build + "(&" + env + ")"
		if owning {
			call = build + "(&" + env + ", " + outer + ", " + ws + ")"
		}
		if fallibleBuild(w) {
			// with try W: the build's failure leaves the with before its
			// block runs; the frame's scope ends the with's scope, which
			// releases what the builder had built (rows.md, With 6).
			err := fc.temp("err")
			fc.line("if " + err + " := " + call + "; " + err + " != nil {")
			fc.depth++
			fc.fail(err)
			fc.depth--
			fc.line("}")
		} else {
			fc.line(call)
		}
	}
	saved := fc.env
	fc.env = "(&" + env + ")"
	inner()
	fc.env = saved
	if owning {
		fc.frame.with = savedWith
		errArg := "nil"
		if d.err != "" {
			errArg = "&" + d.err
		}
		fc.line(fc.scopeCall("Scope.EndWith", ws, []string{errArg}, arg))
	}
	fc.depth--
	fc.line("}")
}

// testAmbient gives the build of a context that needs TestAmbient
// (rows.md, Test's ambient) its case's folder: a fresh one made here, which the
// runner's provider of TestAmbient in env names, and removed when the
// Go function that holds the with returns, which for a with in a test is
// the end of the test's case (the checker admits it only in a test).
func (fc *funcCtx) testAmbient(env string, ta *check.Named) {
	dir := fc.temp("dir")
	fc.line(testAmbientOpen(fc.l, env, dir, ta))
}

// testAmbientOpen is the Go statements that make the folder dir, remove
// it at the end of the enclosing Go function, and put the runner's
// provider of the test's ambient ta into the environment env.
func testAmbientOpen(l *lowerer, env, dir string, ta *check.Named) string {
	rt := l.rt()
	return dir + " := " + rt + ".OpenTestDirectory(); defer " + dir + ".End(); " +
		env + "." + l.envField(ta) + " = " + l.helper("TestAmbient") + "{dir: " + dir + "}"
}

func testLoopbackGrant(l *lowerer, env string, tl *check.Named) string {
	return env + "." + l.envField(tl) + " = " + l.helper("TestLoopback") + "{}"
}

// scopeCall writes a call of the with scope's method name on recv through
// the runtime binding emitter.
func (fc *funcCtx) scopeCall(name, recv string, vals []string, site syntax.Node) string {
	body, err := runtimeBody(name)
	if err != nil {
		ice(site, "the with scope binding %s has no runtime/v1 body: %v", name, err)
	}
	return fc.runtimeCall(name, body, "", recv, vals, "", nil, nil, site)
}

// ownsResources reports a with that opens a scope: one that acquires a
// provider with a checked Close, which it releases or lends
// (With.Acquired, the checker's ownership fact; Acquisition.Scoped).
func ownsResources(w *check.With) bool {
	for _, a := range w.Acquired {
		if a.Scoped() {
			return true
		}
	}
	return false
}

// contextSet names the builder of a with: its context and the providers it
// acquires, by node identity in acquisition order (nodeID). Two withs that
// acquire the same entries share one builder. A position is no identity:
// two files' providers can start at one offset (196b).
type contextSet struct {
	w       *check.Context
	set     string
	capture *check.ContextEntry
}

func (l *lowerer) acquiredSet(w *check.With) contextSet {
	var b strings.Builder
	for _, a := range w.Acquired {
		b.WriteString(strconv.Itoa(l.nodeID(a.Entry.Provider)))
		b.WriteByte(' ')
	}
	return contextSet{w: w.Contexts[0], set: b.String()}
}

// contextBuilder is the Go function that builds the providers a with acquires
// into an environment (rows.md, Context 4: its own function, so its providers
// do not see the caller's locals). It builds the with's acquisitions
// (With.Acquired), each once, in the checker's acquisition order, so a
// shared entry is one value under each of its keys, an overridden or
// unreached provider never runs (Context 7), and an entry whose provider uses
// a capability of this context is built after that capability's entry.
func (l *lowerer) contextBuilder(w *check.With, site syntax.Node) string {
	return l.contextBuilderCapturing(w, site, nil)
}

// contextBuilderCapturing also writes the selected raw entry before its
// operation conversions. It is still built and released exactly once.
func (l *lowerer) contextBuilderCapturing(w *check.With, site syntax.Node, t check.Type) string {
	key := l.contextBuildKey(w, t != nil)
	if name, ok := l.contexts[key]; ok {
		return name
	}
	name := l.pkgName(pkgKey{"context", key}, "build"+key.w.Name)
	l.contexts[key] = name
	l.queue(key.w.Decl, func() { l.emitContext(w, name, site, t) })
	return name
}

func (l *lowerer) contextBuildKey(w *check.With, capture bool) contextSet {
	key := l.acquiredSet(w)
	if capture {
		key.capture = w.Entries[0]
	}
	return key
}

// fallibleBuild reports a with whose named context's build may fail: its
// builder returns the failure (emitContext), which the caller propagates
// (check/contextneeds.go, rule 3). An embedded context's failures are in
// the header row of the context that embeds it (rule 1).
func fallibleBuild(w *check.With) bool {
	return len(w.Contexts) > 0 && !w.Contexts[0].BuildFails().Empty()
}

// emitContext writes the builder name for the with w. A with that owns a
// resource passes its builder the environment outside the with and its
// scope: right after the builder builds a provider with a checked Close,
// it registers that provider's release in the scope, so a later
// provider's defect still closes it. The release runs in the outer
// environment, where the checker charged its needs (With.Acquired).
func (l *lowerer) emitContext(with *check.With, name string, site syntax.Node, capture check.Type) {
	w := with.Contexts[0]
	if !l.declaredContext(w) {
		ice(site, "a builder of the context %s, which no source file of the program declares", w.Name)
	}
	l.localContext(w, site)
	// A std context's builder is a std body (lower-gaps G2, batch 11): it
	// goes into the generated part with no //line directive and no row in
	// the declaration table, and it reads its own package's Info.
	std := l.stdContext(w)
	fc := newFuncCtx(l, newNamer(l.names), !std)
	fc.marks = std && l.coverMarks
	fc.owner = w.Name
	if std {
		saved := l.info
		l.info = w.Package().Info
		defer func() { l.info = saved }()
	} else {
		l.recordDecl(w.Name, w.Decl)
	}
	// A builder has no loop. Its providers read what its header needs from
	// env, the with site's copy, which holds the capabilities the checker
	// charged there (check/contextneeds.go); its frame reads the context's
	// footprint all the same.
	// A context whose header writes a fails row returns its build's
	// failure: an entry's try leaves the builder with it (fail), and the
	// with that called it propagates it (check/contextneeds.go, rule 3).
	fallible := !w.BuildFails().Empty()
	fc.frame = newFrame(nil, fallible, framePolls(l.info, w.Decl))
	fc.depth = 1
	fc.env = fc.scope.alloc("env")
	params := fc.env + " *" + l.env()
	outer, ws := "", ""
	if ownsResources(with) {
		outer, ws = fc.scope.alloc("outer"), fc.scope.alloc("ws")
		params += ", " + outer + " *" + l.env() + ", " + ws + " *" + l.rt() + ".Scope"
		// A direct provider result can start a task. The callback that
		// acquires it uses this scope and registers its release here.
		fc.frame.with = ws
	}
	raw := ""
	if capture != nil {
		raw = fc.scope.alloc("raw")
		params += ", " + raw + " *" + fc.goType(capture)
	}
	fc.entryPoll(l.info, w.Decl)
	l.analyzeValues(w.Decl, l.info)
	fc.buildProvidersCapturing(with, fc.env, outer, ws, raw)
	decl := "func " + name + "(" + params + ") {\n" + fc.out.String() + "}\n\n"
	if fallible {
		decl = "func " + name + "(" + params + ") error {\n" + fc.out.String() + "\treturn nil\n}\n\n"
	}
	if std {
		l.gen.WriteString(decl)
		return
	}
	l.user.WriteString(l.directive(w.Decl) + decl)
}

// localContext checks that every named context w embeds, at any depth, has
// a source in the program, equally for named and inline contexts: an
// embedded context of an imported user package is built as the root's
// are (196b U4), and one with no source is a compiler defect.
func (l *lowerer) localContext(w *check.Context, site syntax.Node) {
	visited := map[*check.Context]bool{}
	var walk func(*check.Context)
	walk = func(v *check.Context) {
		if visited[v] {
			return
		}
		visited[v] = true
		if v.Lit == nil && !l.declaredContext(v) {
			ice(site, "an embedded context %s, which no source file of the program declares", v.Name)
		}
		for _, e := range v.Entries {
			if e.Embedded != nil {
				walk(e.Embedded)
			}
		}
	}
	walk(w)
}

// buildProviders is the acquisition owner shared by named builders and
// lexical inline and local contexts. All consume exactly the checker's
// Acquired fact. The entries of an inline or a local context, and of each
// local context it embeds, see the environment outside the with, where the
// checker charged what they use (rows.md, Context 3 and 9); embedded named
// entries see the partially built context, as their checked Uses require.
func (fc *funcCtx) buildProviders(with *check.With, target, outer, ws string) {
	fc.buildProvidersCapturing(with, target, outer, ws, "")
}

func (fc *funcCtx) buildProvidersCapturing(with *check.With, target, outer, ws, capture string) {
	local := map[*check.ContextEntry]bool{}
	var lexical func(*check.Context)
	lexical = func(w *check.Context) {
		if w.Lit == nil {
			return
		}
		for _, e := range w.Entries {
			if e.Embedded != nil {
				lexical(e.Embedded)
			} else {
				local[e] = true
			}
		}
	}
	lexical(with.Contexts[0])
	// The package of each entry, by the context that holds it: an entry of
	// a std context is lowered as a std body is (buildProvider).
	pkgs := map[*check.ContextEntry]*check.Package{}
	var owners func(*check.Context)
	owners = func(w *check.Context) {
		for _, e := range w.Entries {
			if _, ok := pkgs[e]; ok {
				continue
			}
			pkgs[e] = w.Package()
			if e.Embedded != nil {
				owners(e.Embedded)
			}
		}
	}
	owners(with.Contexts[0])
	for _, a := range with.Acquired {
		raw := ""
		if capture != "" && a.Entry == with.Entries[0] {
			raw = capture
		}
		fc.buildProvider(a, target, outer, ws, local[a.Entry], pkgs[a.Entry], raw)
	}
}

// buildProvider builds the provider of one acquisition into target. Its
// expression is lowered within its own file and its package's Info: an
// entry of an imported context (196b U4) reads the facts of the package
// that declares it, as every declaration of that package does (sources.go).
// An entry of a std context, pkg std, reads its std package's Info and
// writes no //line directive and no call identity, as a std body does
// (lower-gaps G2, batch 11).
func (fc *funcCtx) buildProvider(a *check.Acquisition, target, outer, ws string, local bool, pkg *check.Package, raw string) {
	e := a.Entry
	defer fc.l.leave(fc.l.enter(e.Provider, nil))
	if pkg != nil && pkg.Std() {
		fc.l.info = pkg.Info // leave restores it
		saved, savedMarks := fc.directives, fc.marks
		fc.directives, fc.marks = false, fc.l.coverMarks
		defer func() { fc.directives, fc.marks = saved, savedMarks }()
	}
	fc.at(e.Provider)
	saved := fc.env
	fc.env = target
	if local {
		fc.env = outer
	}
	if ws != "" && !a.Lent {
		// A lent provider is a place: its value cannot fail, and the
		// with registers no release for it (R11), so it is published
		// in place like a plain one.
		fc.withClose(a, target, outer, ws, e.Provider, raw)
	} else {
		fc.publishProvider(a, target, raw)
	}
	fc.env = saved
}

func (fc *funcCtx) publishProvider(a *check.Acquisition, target, raw string) string {
	e := a.Entry
	val := fc.value(e.Provider)
	if len(a.Caps) > 1 || a.Releases() || raw != "" {
		val = fc.spill(val)
	}
	if raw != "" {
		fc.line("*" + raw + " = " + val)
	}
	for _, i := range a.Caps {
		cap, ok := e.Caps[i].(*check.Named)
		if !ok {
			ice(e.Provider, "a context entry key that is not a named capability")
		}
		conv := check.Conversion{}
		if i < len(e.Conversions) {
			conv = e.Conversions[i]
		}
		fc.line(target + "." + fc.l.envField(cap) + " = " + fc.convert(conv, val, e.Provider))
	}
	return val
}

// declaredContext reports a named context the lowering can build: one that
// a source file of the program declares, or one a std package declares
// (stdContext). Any other is a compiler defect at its with.
func (l *lowerer) declaredContext(w *check.Context) bool {
	return w.Decl != nil && (l.stdContext(w) || !l.unsourced(w))
}

// stdContext reports a named context of a std package. Its builder is a
// std body: no source file of the program holds it, so it has no //line
// directive and reads its package's Info (emitContext).
func (l *lowerer) stdContext(w *check.Context) bool {
	return w.Lit == nil && w.Package().Std() && l.unsourced(w)
}

// unsourced reports a named context that no source file of the program
// declares: neither the root package's nor an imported user package's.
func (l *lowerer) unsourced(w *check.Context) bool {
	for _, s := range l.srcs {
		for _, d := range s.file.Decls {
			if d == syntax.Decl(w.Decl) {
				return false
			}
		}
	}
	return true
}

// operations converts val to the operation type of an operations
// conversion (Info.Implicit, Context entries): an adapter struct whose methods
// call the table's functions. An operation takes the caller's task first
// (rows.md, Rows 7) and a function takes an environment, so no Go method of
// the source has the operation's Go signature, and the adapter is always
// written (stage D3b).
//
// Inside a generic function (D-E1, C8) the adapter is a generic Go type over
// the function's type parameters the conversion names; a source that is a
// type parameter T (or *T) carries T's witness beside the value, and its
// methods call the witness (witness.go).
func (fc *funcCtx) operations(conv check.Conversion, val string, site syntax.Node) string {
	l := fc.l
	if check.ScriptOf(conv.From) != nil {
		return fc.scriptOperations(conv, val, site) // a Script's derived methods (script.go)
	}
	// A *T source (types.md, Methods 5) holds the pointer: a table function
	// on T reads *v, one on *T takes v (stage C round 4 review T1).
	if from, ok := conv.From.(*check.Named); ok && l.runtimeNamed(from, site) {
		return fc.sealedOperations(conv, from, val, site) // a sealed std value (sealedops.go)
	}
	if from, ok := conv.From.(*check.Named); ok && from.Underlying() != nil {
		if _, ops := from.Underlying().(*check.Interface); ops {
			if rowWidening(conv) {
				return "&" + fc.widenOps(conv, site) + "{v: " + val + "}"
			}
			// A sealed std operation type that Ergo code implements
			// (http.Streaming): its value is already an interface value.
			return val
		}
	}
	key, base, ok := l.adapterName(conv)
	if !ok {
		unreachable(site, ruleAccepted, "an operations conversion from %s to %s with no adapter (adapterName)", conv.From, conv.To)
	}
	to := conv.To.(*check.Named)
	_, ptrSource, _ := opsSource(conv.From)
	param, ptrParam := paramSource(conv.From)
	if param != nil {
		ptrSource = ptrParam
		if _, ok := fc.witness[param]; !ok {
			ice(site, "an operations conversion from %s, whose witness is not bound here", conv.From)
		}
	}
	if l.runtimeNamed(to, site) {
		// A std type is the runtime's concrete Go type (stage D3b), a sealed
		// std protocol the checker refuses a conversion to (C28).
		ice(site, "a value of the program converted to the sealed std type %s, which the checker refuses", conv.To)
	}
	toDecl := l.typeDecl(to.Obj, site)
	if toDecl.kind != kindOps {
		ice(site, "an operations conversion to %s, which is not an operation type", conv.To)
	}
	ops := to.Underlying().(*check.Interface).Methods
	tc := &typeCtx{l: l, params: map[*check.TypeParam]string{}, site: site}
	// The adapter's own type parameters stand for the enclosing function's
	// that the conversion names; the site instantiates it with them.
	free := convParams(conv)
	adapterScope := newNamer(l.names)
	var tpDecl, tpArgs []string
	for _, tp := range free {
		n := adapterScope.alloc(tp.Name)
		tc.params[tp] = n
		tpDecl = append(tpDecl, n+" "+l.constraint(tp, site))
		tpArgs = append(tpArgs, fc.goType(tp))
	}
	declParams, instArgs, recvArgs := "", "", ""
	if len(free) > 0 {
		declParams = "[" + strings.Join(tpDecl, ", ") + "]"
		instArgs = "[" + strings.Join(tpArgs, ", ") + "]"
		var own []string
		for _, tp := range free {
			own = append(own, tc.params[tp])
		}
		recvArgs = "[" + strings.Join(own, ", ") + "]"
	}
	fromGo := tc.goType(conv.From)
	tc.goType(conv.To) // the adapter implements it: the type is emitted
	// An instance of a generic operation type, A[int]: its operations'
	// signatures name A's type parameters, which stand for the instance's
	// arguments here (stage C round 4 review T1).
	if to.Orig != nil {
		for i, tp := range to.Orig.TParams {
			if i < len(to.TArgs) && tp.Kind == check.KindType {
				tc.params[tp] = tc.goType(to.TArgs[i])
			}
		}
	}
	for _, op := range ops {
		f := conv.Table[op.Name]
		if param != nil {
			continue // the witness supplies every operation
		}
		if f == nil {
			ice(site, "the operations conversion to %s has no function for %s", conv.To, op.Name)
		}
		if len(witnessParams(f.Sig)) > 0 {
			if inst := conv.Instances[op.Name]; inst == nil || inst.Func != f {
				ice(site, "the operations conversion to %s has no instance for %s", conv.To, op.Name)
			}
		}
		// A provider's requirements are met where a context builds it (rows.md,
		// Context 4 and 6), never by the caller of its operation, so the
		// adapter's environment holds the task alone. The checker refuses a
		// table function that needs capabilities (S108, with context construction), except
		// go.Foreign and Ambient, which the converting site holds (README
		// Gap 17; HOST-ROW): no environment holds go.Foreign (module.go),
		// and the converting frame's, which the adapter keeps, holds
		// Ambient.
		if len(rowElems(f.Sig.Uses)) > 0 && !check.Captured(f.Sig) {
			ice(site, "the operation %s of %s is provided by %s, which needs capabilities", op.Name, conv.To, f.Name)
		}
		l.useFunc(f, site)
	}
	// Store the table functions' witnesses in the adapter. Each method
	// forwards them before its receiver, preserving the function's rows.
	var fields, values []string
	witnessFields := map[string][]string{}
	if param == nil {
		for _, op := range ops {
			f := conv.Table[op.Name]
			inst := conv.Instances[op.Name]
			args := fc.witnessArgs(f, inst, site)
			for i, arg := range args {
				w := &inst.Witnesses[i]
				var ops []string
				for _, wo := range w.Ops {
					ops = append(ops, memberName(wo.Name)+" "+tc.goType(wo.Sig))
				}
				field := fmt.Sprintf("w%d", len(fields))
				fields = append(fields, field+" struct{ "+strings.Join(ops, "; ")+" }")
				values = append(values, field+": "+arg)
				witnessFields[op.Name] = append(witnessFields[op.Name], field)
			}
		}
	}
	name, ok := l.adapters[key]
	if !ok {
		name = l.pkgName(pkgKey{"adapter", key}, base)
		l.adapters[key] = name
		var b strings.Builder
		if param != nil {
			b.WriteString(fmt.Sprintf("// %s provides %s through the witness of %s (an operations conversion).\n", name, conv.To, param.Name))
			b.WriteString("type " + name + declParams + " struct {\n\tv " + fromGo + "\n\tw " + tc.witnessType(param, param) + "\n}\n\n")
		} else {
			b.WriteString(fmt.Sprintf("// %s provides %s through the functions of %s (an operations conversion).\n", name, conv.To, conv.From))
			b.WriteString("type " + name + declParams + " struct{ v " + fromGo + "; env *" + l.env())
			for _, field := range fields {
				b.WriteString("; " + field)
			}
			b.WriteString(" }\n\n")
		}
		for _, op := range ops {
			locals := newNamer(l.names) // so no local hides the function it calls
			if param != nil {
				b.WriteString(fc.witnessMethod(tc, locals, name+recvArgs, op, ptrSource))
				continue
			}
			f := conv.Table[op.Name]
			fd := l.funcDecl(f)
			self := locals.alloc("a")
			// The operation takes the caller's task first (rows.md, Rows 7).
			// The table function needs no capability, but the releases it
			// runs (a value it takes, the fields its Close releases, R3)
			// run in an environment, as every release does: the
			// environment of the frame that converted the value, with the
			// caller's task (OWGEN round 3; 16a r6 On base).
			task := locals.alloc("t")
			params := []string{task + " *" + l.taskPkg() + ".Task"}
			pre, e := "", ""
			if fd.envFree {
				// A pure table function takes no environment (pure.go).
				params[0] = "_ *" + l.taskPkg() + ".Task"
			} else {
				// The converting frame's environment as it is when the
				// task is the same; else a copy with the caller's task.
				e = locals.alloc("e")
				c := locals.alloc("c")
				pre = "\t" + e + " := " + self + ".env\n\tif " + e + " == nil || " + taskOf(e) + " != " + task + " {\n\t\t" +
					c + " := " + l.env() + "{" + envTask + ": " + task + "}\n\t\tif " + e + " != nil {\n\t\t\t" + c + " = *" + e + "\n\t\t\t" + taskOf(c) + " = " + task + "\n\t\t}\n\t\t" + e + " = &" + c + "\n\t}\n"
			}
			args := fd.envLead(e)
			hidden := len(args) // the environment
			for _, p := range op.Sig.Params {
				n := locals.alloc("p")
				params = append(params, n+" "+tc.goType(p.Type))
				args = append(args, n)
			}
			recv := self + ".v"
			switch {
			case fd.ptr && !ptrSource:
				recv = "&" + recv
			case !fd.ptr && ptrSource:
				recv = "*" + recv
			}
			var call string
			if fd.method != nil {
				call = "(" + recv + ")." + fd.name + "(" + strings.Join(args, ", ") + ")"
			} else {
				lead := slices.Clone(args[:hidden])
				for _, field := range witnessFields[op.Name] {
					lead = append(lead, self+"."+field)
				}
				lead = append(lead, recv)
				call = fd.name + "(" + strings.Join(append(lead, args[hidden:]...), ", ") + ")"
			}
			var result check.Type
			if len(op.Sig.Results) == 1 {
				result = op.Sig.Results[0]
			}
			opFallible := len(rowElems(op.Sig.Errors)) > 0
			if len(witnessFields[op.Name]) == 0 && declParams == "" && (fd.fallible == opFallible && (result != nil || opFallible) || result == nil && !opFallible && !fd.fallible) {
				l.headAdapterMethod(name, memberName(op.Name), headForward(fd, ptrSource, len(op.Sig.Params)), result != nil || opFallible, fd.envFree, len(op.Sig.Params))
			}
			b.WriteString("func (" + self + " *" + name + recvArgs + ") " + memberName(op.Name) + "(" + strings.Join(params, ", ") + ")" + tc.resultList(result, opFallible) + " {\n" + pre)
			switch {
			case fd.fallible == opFallible && (result != nil || opFallible):
				b.WriteString("\treturn " + call + "\n")
			case result != nil && opFallible:
				b.WriteString("\treturn " + call + ", nil\n")
			case opFallible:
				b.WriteString("\t" + call + "\n\treturn nil\n")
			case fd.fallible:
				ice(site, "the provider function %s fails and the operation %s cannot", f.Name, op.Name)
			default:
				b.WriteString("\t" + call + "\n")
			}
			b.WriteString("}\n\n")
		}
		l.gen.WriteString(b.String())
	}
	if param != nil {
		return "&" + name + instArgs + "{v: " + val + ", w: " + fc.witness[param] + "}"
	}
	if len(values) > 0 {
		val += ", " + strings.Join(values, ", ")
	}
	if fc.env != "" {
		// The releases the adapter's functions run use this frame's
		// environment (a pure frame has none: the task's alone).
		val += ", env: " + fc.env
	}
	return "&" + name + instArgs + "{v: " + val + "}"
}

// mentionsTypeParam reports a type that names a type parameter.
func mentionsTypeParam(t check.Type) bool {
	switch t := t.(type) {
	case *check.TypeParam, *check.Reapplied, *check.SelfType:
		return true
	case *check.Named:
		for _, a := range t.TArgs {
			if mentionsTypeParam(a) {
				return true
			}
		}
	case *check.Slice:
		return mentionsTypeParam(t.Elem)
	case *check.Array:
		return mentionsTypeParam(t.Elem)
	case *check.Map:
		return mentionsTypeParam(t.Key) || mentionsTypeParam(t.Elem)
	case *check.Pointer:
		return mentionsTypeParam(t.Elem)
	case *check.Signature:
		// A function type names one in a parameter or a result (std ui's
		// []func(KeyPress) Option[E]: a mono copy of since there would
		// spell E outside every scope that declares it).
		for _, p := range t.Params {
			if mentionsTypeParam(p.Type) {
				return true
			}
		}
		for _, r := range t.Results {
			if mentionsTypeParam(r) {
				return true
			}
		}
	case *check.Tuple:
		for _, e := range t.Types {
			if mentionsTypeParam(e) {
				return true
			}
		}
	}
	return false
}

func isString(t check.Type) bool {
	b, ok := t.(*check.Basic)
	return ok && b.Kind == check.String
}

// Call identities. Every call of the program's source, to a function,
// an operation or a function value, keeps its Ergo identity: the source
// declaration that makes it, what it calls and its position. The program
// lists them in its call table, ergoCalls, and the Go line that makes the
// call stands directly after the //line directive of its own position, so a
// Go stack and the table name one site: a defect's report reads its Ergo
// call chain from them (v1.RegisterCalls). Only user code has identities:
// library bodies carry no directives.

// identify records x's identity when it has one and writes the directive
// of its position, unless the current directive already names it. The Go
// call line comes next. The function it returns writes the directive that
// was current before, so the rest of the statement maps back to it; call
// it after the call line.
func (fc *funcCtx) identify(x *syntax.CallExpr, c *check.Call) func() {
	none := func() {}
	if !fc.directives || !x.Pos().IsValid() {
		return none
	}
	fc.l.recordCall(x, fc.owner, fc.callee(x, c))
	if x.Pos() == fc.lastPos {
		return none
	}
	prev, prevNode, site := fc.lastPos, fc.lastNode, fc.site
	if prevNode == nil {
		prevNode = x // no directive yet: prev is an offset in x's file
	}
	fc.at(x)
	return func() {
		if prev.IsValid() {
			_, src, line, column := fc.l.at(prevNode, prev)
			fc.writeDir(Directive(fc.tagPath(src), line, column))
			fc.lastPos, fc.lastNode = prev, prevNode
		}
		fc.site = site
	}
}

// callee is the Ergo name of what x calls: a function, qualified by its
// package outside the user's and the prelude, a same-named function by its
// receiver's type, an operation by its operations or capability type, and
// a function value by the name it is called through.
func (fc *funcCtx) callee(x *syntax.CallExpr, c *check.Call) string {
	typeName := func(t check.Type) string {
		if p, ok := t.(*check.Pointer); ok {
			t = p.Elem
		}
		if n, ok := t.(*check.Named); ok {
			return n.Obj.Name
		}
		return t.String()
	}
	switch c.Kind {
	case check.CallFunc:
		if c.Recv != nil {
			return typeName(fc.typeOf(c.Recv)) + "." + c.Func.Name
		}
		if p := c.Func.Pkg; p != nil && p != fc.l.pkg && p.Path != "prelude" {
			return p.Path + "." + c.Func.Name
		}
		return c.Func.Name
	case check.CallOp:
		return typeName(fc.typeOf(c.Recv)) + "." + c.Op.Name
	case check.CallProviderOp:
		if sel, ok := unparen(x.Fun).(*syntax.SelectorExpr); ok {
			return typeName(fc.typeOf(sel.X)) + "." + c.Op.Name
		}
	case check.CallLawOp:
		if fc.l.tests != nil && fc.l.tests.law != nil && fc.l.tests.law.Owner != nil {
			return fc.l.tests.law.Owner.Name + "." + c.Op.Name
		}
	case check.CallFuncValue:
		switch f := unparen(x.Fun).(type) {
		case *syntax.Ident:
			return f.Name
		case *syntax.SelectorExpr:
			return f.Sel.Name
		}
		return "a function value"
	}
	return "a call"
}

// callIdent is one entry of the call table.
type callIdent struct {
	src, offset  int // the source file (sources.go) and the offset in it
	fn, callee   string
	line, column int
}

// recordCall adds x's identity to the call table once: a body lowered
// again (an instance) does not repeat it.
func (l *lowerer) recordCall(x *syntax.CallExpr, owner, callee string) {
	if l.callSeen[x] {
		return
	}
	if l.callSeen == nil {
		l.callSeen = map[*syntax.CallExpr]bool{}
	}
	l.callSeen[x] = true
	src, _, line, column := l.at(x, x.Pos())
	l.calls = append(l.calls, callIdent{src: src, offset: int(x.Pos()), fn: owner, callee: callee, line: line, column: column})
}

// declIdent is one entry of the declaration table: a source declaration's
// name (the Func of its calls) and its first and last lines.
type declIdent struct {
	src, offset int // the source file (sources.go) and the offset in it
	name        string
	line, end   int
}

// recordDecl adds the source declaration n, named name, to the
// declaration table once.
func (l *lowerer) recordDecl(name string, n syntax.Node) {
	l.recordDeclAt(name, n, -1)
}

// recordDeclAt records n. A negative src resolves the source file lazily.
func (l *lowerer) recordDeclAt(name string, n syntax.Node, src int) {
	if l.declSeen[n] {
		return
	}
	if src < 0 {
		i, ok := l.sourceOf(n)
		if !ok {
			ice(n, "a location of a node that no source file holds")
		}
		src = i
	}
	if l.declSeen == nil {
		l.declSeen = map[syntax.Node]bool{}
	}
	l.declSeen[n] = true
	file := l.srcs[src].file
	line, _ := file.Position(n.Pos())
	end, _ := file.Position(n.End())
	l.decls = append(l.decls, declIdent{src: src, offset: int(n.Pos()), name: name, line: line, end: end})
}

// callTable is the Go declaration of the program's source map and the init
// function that registers it with the runtime (v1.RegisterCalls), written
// for every program, its tables empty or not (stage C round 2 review m1):
// the declaration table, each source declaration's name and lines, and the
// call table, in source order. The compact table interns the function,
// callee and file strings once and holds their indices plus line and
// column in five uint32 words. The wide table stays selectable as the
// reference. Registered, the tables
// name the Ergo frames of a defect in its report and no Go frame
// (runtime.md, Exit causes). It is written after the entry, so it may name
// the runtime package.

// callLowering selects the old wide table as the reference. It changes
// metadata only, never an executable call: -ldflags=-X=.../lower.callLowering=wide.
var callLowering string

func (l *lowerer) callTable() string {
	// Source order: by source file (sources.go), then by offset.
	sort.SliceStable(l.decls, func(i, j int) bool {
		a, b := l.decls[i], l.decls[j]
		return a.src < b.src || a.src == b.src && a.offset < b.offset
	})
	sort.SliceStable(l.calls, func(i, j int) bool {
		a, b := l.calls[i], l.calls[j]
		return a.src < b.src || a.src == b.src && a.offset < b.offset
	})
	declEntry := l.pkgName(pkgKey{"decl", nil}, "ergoDecl")
	declTable := l.pkgName(pkgKey{"decls", nil}, "ergoDecls")
	entry := l.pkgName(pkgKey{"call", nil}, "ergoCall")
	table := l.pkgName(pkgKey{"calls", nil}, "ergoCalls")
	names := l.pkgName(pkgKey{"callnames", nil}, "ergoCallNames")
	file := func(src int) string { return strconv.Quote(l.srcs[src].path) }
	var b strings.Builder
	b.WriteString("// " + declEntry + " is one source declaration and its lines (#230).\n")
	b.WriteString("type " + declEntry + " = struct {\n\tName      string\n\tFile      string\n\tLine, End int\n}\n\n")
	b.WriteString("// " + declTable + " lists the program's source declarations, in source order.\n")
	b.WriteString("var " + declTable + " = [...]" + declEntry + "{\n")
	for _, d := range l.decls {
		fmt.Fprintf(&b, "\t{Name: %s, File: %s, Line: %d, End: %d},\n", strconv.Quote(d.name), file(d.src), d.line, d.end)
	}
	b.WriteString("}\n\n")
	inlines, register := l.inlineTable(func(src, offset int) int {
		for i, c := range l.calls {
			if c.src == src && c.offset == offset {
				return i
			}
		}
		ice(nil, "an inline site with no call table entry")
		return -1
	})
	b.WriteString(inlines)
	// One init registers the source map: the call table, then the inline
	// sites over it.
	b.WriteString("// " + entry + " is the Ergo identity of one lowered call (#230).\n")
	if callLowering == "wide" {
		b.WriteString("type " + entry + " = struct {\n\tFunc, Callee string\n\tFile         string\n\tLine, Column int\n}\n\n")
		b.WriteString("// " + table + " lists the identity of each call of the program, in source order.\n")
		b.WriteString("var " + table + " = [...]" + entry + "{\n")
		for _, c := range l.calls {
			fmt.Fprintf(&b, "\t{Func: %s, Callee: %s, File: %s, Line: %d, Column: %d},\n", strconv.Quote(c.fn), strconv.Quote(c.callee), file(c.src), c.line, c.column)
		}
		b.WriteString("}\n\n")
		b.WriteString("func init() {\n\t" + l.rt() + ".RegisterCalls(" + declTable + "[:], " + table + "[:])\n" + register + "}\n\n")
	} else {
		b.WriteString("type " + entry + " = " + l.rt() + ".SourceCall\n\n")
		var texts []string
		indices := map[string]int{}
		intern := func(text string) int {
			if i, ok := indices[text]; ok {
				return i
			}
			i := len(texts)
			indices[text] = i
			texts = append(texts, text)
			return i
		}
		b.WriteString("var " + table + " = [...]" + entry + "{\n")
		for _, c := range l.calls {
			fmt.Fprintf(&b, "\t{Func: %d, Callee: %d, File: %d, Line: %d, Column: %d},\n", intern(c.fn), intern(c.callee), intern(l.srcs[c.src].path), c.line, c.column)
		}
		b.WriteString("}\n\nvar " + names + " = [...]string{\n")
		for _, text := range texts {
			fmt.Fprintf(&b, "\t%s,\n", strconv.Quote(text))
		}
		b.WriteString("}\n\nfunc init() {\n\t" + l.rt() + ".RegisterCompactCalls(" + declTable + "[:], " + names + "[:], " + table + "[:])\n" + register + "}\n\n")
	}
	return b.String()
}
