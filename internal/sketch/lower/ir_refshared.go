package lower

// IR builder: the shared Ref's inline lock (FORK REF-SHARED; IRF-4's
// modify request). In a program that may start a task, an owned or plain
// Ref site whose literal can run inline (inlineSite) and cannot raise a
// defect (defectFree) runs its body at the call between two small locked
// halves, with no closure, no tuple and no defer:
//
//	p := rt.RefEnter[T](r)                // lock (inlined: Lock's fast path)
//	if rt.RefDirty[T](r, fresh) {         // poisoned or shared; shared = !fresh
//		rt.RefRepair[T](r, <copy of T>)   // poisoned raises, unlocked; or copy
//	}
//	<the literal's statements on *p>
//	rt.RefLeave[T](r)                     // unlock (inlined)
//
// The locked call (RefModify, RefUpdateOwned, …) unlocks in a defer
// because its callback may raise a defect, which then poisons the Ref. A
// body that cannot raise one needs no defer: the unlock always runs, as a
// person's `mu.Lock(); …; mu.Unlock()` around arithmetic. A body that may
// raise one keeps the locked call. The reference is refLowering=locked.
//
// Prior art: Rust's MutexGuard unlocks in Drop, which a panic runs too;
// Go's own sync code unlocks without defer on paths that cannot panic
// (sync.Once's doSlow defers, Map's Load does not). Gleam, Elixir and
// ReScript have no shared mutable cell to lock.

import (
	"go/constant"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// refSharedOK is the admission of the shortcut ref-shared-inline: the
// site s runs inline under RefEnter and RefLeave when its literal can run
// inline (inlineSite) and its body cannot raise a defect (defectFree). A
// program that starts no task takes ref-task-local first.
func (b *irBuilder) refSharedOK(s *refSite, ip *inPlaceLit, list []syntax.Expr) bool {
	l := b.l
	if !l.takes("ref-shared-inline") || !b.inlineSite(s, ip, list) {
		return false
	}
	if !l.defectFree(s.lit.Body.List, map[*check.Func]bool{}) {
		return false
	}
	l.took("ref-shared-inline")
	return true
}

// defectFree reports whether the statements list cannot raise a defect:
// each is a let of names or a tuple of names, an assignment to a name, or
// an expression, and every expression is defectFreeExpr's. It reads the
// syntax and the checker's types and constants only, so it errs toward
// false. seen holds the functions being read, so a recursive call is not.
func (l *lowerer) defectFree(list []syntax.Stmt, seen map[*check.Func]bool) bool {
	for _, st := range list {
		switch st := st.(type) {
		case *syntax.ExprStmt:
			if !l.defectFreeExpr(st.X, seen) {
				return false
			}
		case *syntax.DeclStmt:
			if st.Decl == nil || st.Decl.Extern != nil {
				return false
			}
			for _, sp := range st.Decl.Specs {
				if sp.Pattern != nil {
					if t, ok := unparen(sp.Pattern).(*syntax.TupleExpr); !ok || !namesOnly(t.Elts) {
						return false
					}
				}
				for _, v := range sp.Values {
					if !l.defectFreeExpr(v, seen) {
						return false
					}
				}
			}
		case *syntax.AssignStmt:
			if st.Tok != syntax.ASSIGN && st.Tok != syntax.DEFINE || !namesOnly(st.Lhs) {
				return false
			}
			for _, v := range st.Rhs {
				if !l.defectFreeExpr(v, seen) {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func namesOnly(xs []syntax.Expr) bool {
	for _, x := range xs {
		if _, ok := unparen(x).(*syntax.Ident); !ok {
			return false
		}
	}
	return true
}

// defectFreeExpr reports whether x cannot raise a defect: a name, a
// literal, a field of a record value, a record or tuple built of such
// expressions, a unary operator, an arithmetic, bitwise, logical or
// comparison operator on basic operands (Go's integer arithmetic wraps),
// a shift by a constant, a division or remainder by a nonzero constant,
// or a call of a function of the package whose body is defect-free too,
// with no error row and no effect. Every other form (an index, a slice, a
// conversion, a call of Go, a function value or an operation, an implicit
// conversion) may raise one.
func (l *lowerer) defectFreeExpr(x syntax.Expr, seen map[*check.Func]bool) bool {
	info := l.info
	if _, ok := info.Implicit[x]; ok {
		return false
	}
	if _, ok := info.Values[x]; ok {
		return true // a constant: the checker folded it
	}
	switch x := x.(type) {
	case *syntax.Ident:
		_, isVar := info.Uses[x].(*check.Var)
		return isVar
	case *syntax.BasicLit:
		return true
	case *syntax.ParenExpr:
		return l.defectFreeExpr(x.X, seen)
	case *syntax.UnaryExpr:
		switch x.Op {
		case syntax.SUB, syntax.ADD, syntax.NOT, syntax.XOR:
			return l.basicOperand(x.X) && l.defectFreeExpr(x.X, seen)
		}
		return false
	case *syntax.BinaryExpr:
		if !l.basicOperand(x.X) || !l.basicOperand(x.Y) || !l.defectFreeExpr(x.X, seen) || !l.defectFreeExpr(x.Y, seen) {
			return false
		}
		switch x.Op {
		case syntax.ADD, syntax.SUB, syntax.MUL, syntax.AND, syntax.OR, syntax.XOR, syntax.AND_NOT,
			syntax.LAND, syntax.LOR, syntax.EQL, syntax.NEQ, syntax.LSS, syntax.LEQ, syntax.GTR, syntax.GEQ:
			return true
		case syntax.SHL, syntax.SHR:
			// A constant count is never negative (the checker refuses
			// one), so Go raises nothing.
			_, ok := info.Values[x.Y]
			return ok
		case syntax.QUO, syntax.REM:
			v, ok := info.Values[x.Y]
			return ok && v.Kind() == constant.Int && constant.Sign(v) != 0
		}
		return false
	case *syntax.SelectorExpr:
		// A field of a record value, not through a pointer: Go reads it
		// from the struct. The checker records no Use of a field name.
		st, ok := underOf(info.Types[x.X]).(*check.Struct)
		if !ok {
			return false
		}
		for _, fd := range st.Fields {
			if fd.Name == x.Sel.Name {
				return l.defectFreeExpr(x.X, seen)
			}
		}
		return false
	case *syntax.TupleExpr:
		for _, e := range x.Elts {
			if !l.defectFreeExpr(e, seen) {
				return false
			}
		}
		return true
	case *syntax.CompositeLit:
		if _, ok := underOf(info.Types[x]).(*check.Struct); !ok || x.Base != nil {
			return false
		}
		for _, e := range x.Elts {
			if kv, ok := e.(*syntax.KeyValueExpr); ok {
				e = kv.Value
			}
			if !l.defectFreeExpr(e, seen) {
				return false
			}
		}
		return true
	case *syntax.CallExpr:
		return l.defectFreeCall(x, seen)
	}
	return false
}

// defectFreeCall reports a call of a function of the package, with a body
// and no type parameter, error row or effect, whose body is defect-free,
// on defect-free operands; or of a Go function its binding proves raises
// no panic (totalGoCall).
func (l *lowerer) defectFreeCall(x *syntax.CallExpr, seen map[*check.Func]bool) bool {
	c := l.info.Calls[x]
	if c == nil || c.Kind != check.CallFunc || c.Recv != nil || x.Trailing != nil || c.StartsTask {
		return false
	}
	f := c.Func
	if f != nil && check.GoTotal(f) {
		return l.totalGoCall(x, f, seen)
	}
	if f == nil || f.Pkg != l.pkg || f.Decl == nil || f.Decl.Body == nil || f.Decl.Extern != nil || seen[f] {
		return false
	}
	if f.Sig == nil || len(f.Sig.TParams) > 0 || f.Sig.Fallible || len(rowElems(f.Sig.Errors)) > 0 {
		return false
	}
	if fp, ok := l.info.Footprints[f.Decl]; !ok || !fp.Empty() {
		return false
	}
	for _, a := range x.Args {
		if !l.defectFreeExpr(a, seen) {
			return false
		}
	}
	seen[f] = true
	defer delete(seen, f)
	return l.defectFree(f.Decl.Body.List, seen)
}

// totalGoCall reports a call of a Go function of import go whose binding
// carries `// ergo:total` (GO-NOPANIC; gobind's analysis proves it returns
// normally on every operand, on every platform): with no type parameter,
// error row or capability, not memory-only, not variadic and taking no
// context, on defect-free operands, the call raises no defect.
func (l *lowerer) totalGoCall(x *syntax.CallExpr, f *check.Func, seen map[*check.Func]bool) bool {
	s := f.Sig
	if s == nil || len(s.TParams) > 0 || s.Fallible || len(rowElems(s.Errors)) > 0 || len(rowElems(s.Uses)) > 0 {
		return false
	}
	if check.GoEffect(f) || check.GoVariadic(f) || check.GoContext(f) {
		return false
	}
	for _, op := range x.Args {
		if !l.defectFreeExpr(op, seen) {
			return false
		}
	}
	return true
}

// basicOperand reports an operand of a basic type (a number, a string, a
// bool): Go's operators on it raise nothing but a division by zero and a
// negative shift, which defectFreeExpr reads apart. An interface's ==
// may raise (an incomparable dynamic type), so it is not one.
func (l *lowerer) basicOperand(x syntax.Expr) bool {
	_, ok := underOf(l.info.Types[x]).(*check.Basic)
	return ok
}
