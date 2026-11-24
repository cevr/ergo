package lower

import (
	"strconv"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Text compatibility for bodies the IR cannot lower yet. The keyword and
// its compatibility call raise a defect holding the reason and position as a Go
// panic: never a returned error, so no catch, a type switch over returned
// errors, sees it (rows.md, Catch 6; runtime.md, Exit causes 7). Its Go
// body is never called, so the site is passed in and no call frame is
// added:
//   - a statement, or the last statement of a body or branch, is
//     panic(ergo.UnreachableAt(reason, "file:line:col")), the statement
//     hand-written Go writes and one Go counts as terminating, so a branch
//     that ends in it needs no value (unreachableStmt);
//   - a value position is ergo.Never[T](reason, "file:line:col"), T the
//     type the checker gave the call, which panics the same way
//     (unreachableValue).

// unreachableReason is the operand of a defect form or its compatibility
// call. x has already been unparenthesized, so it also names the site.
func unreachableReason(info *check.Info, x syntax.Expr) syntax.Expr {
	switch x := x.(type) {
	case *syntax.UnreachableExpr:
		return x.Reason
	case *syntax.CallExpr:
		if check.IsUnreachable(info.Calls[x]) {
			return legacyUnreachableReason(x)
		}
	}
	return nil
}

func legacyUnreachableReason(x *syntax.CallExpr) syntax.Expr {
	if len(x.Args) != 1 || x.Trailing != nil {
		ice(x, "Unreachable with %d arguments", len(x.Args))
	}
	return x.Args[0]
}

func (fc *funcCtx) unreachableExpr(x syntax.Expr) bool {
	return unreachableReason(fc.l.info, unparen(x)) != nil
}

// unreachableArgs are the Go arguments of the defect of x: the reason, then
// the call's position as file:line:column.
func (fc *funcCtx) unreachableArgs(x, reason syntax.Expr) string {
	return fc.value(reason) + ", " + strconv.Quote(fc.l.siteText(x))
}

// unreachableStmt writes the call x as the Go panic statement.
func (fc *funcCtx) unreachableStmt(x, reason syntax.Expr) {
	fc.line("panic(" + fc.atSite(x, x.Pos(), fc.l.rt()+".UnreachableAt("+fc.unreachableArgs(x, reason)+")") + ")")
}

// unreachableValue is the call x in a position that uses its value, of the
// type the checker gave it there.
func (fc *funcCtx) unreachableValue(x, reason syntax.Expr) operand {
	t := fc.typeOf(x)
	if t == nil || t == check.NoValue {
		ice(x, "Unreachable in a value position with no type")
	}
	args := fc.unreachableArgs(x, reason)
	return operand{val: fc.atSite(x, x.Pos(), fc.l.rt()+".Never["+fc.goType(t)+"]("+args+")")}
}
