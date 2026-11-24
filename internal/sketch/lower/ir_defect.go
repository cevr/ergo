package lower

// IR builder: unreachable raises a defect that holds its reason and site:
//   - a statement, or the last statement of a body or branch, is
//     panic(ergo.UnreachableAt(reason, "file:line:col")), which Go counts
//     as terminating, so a branch that ends in it needs no value;
//   - a value position is ergo.Never[T](reason, "file:line:col"), T the
//     type the checker gave the expression.
// The compatibility call uses precisely the same lowering.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// unreachableReason is the reason of a terminating expression, or nil.
func (b *irBuilder) unreachableReason(x syntax.Expr) syntax.Expr {
	switch x := x.(type) {
	case *syntax.UnreachableExpr:
		return x.Reason
	case *syntax.CallExpr:
		if check.IsUnreachable(b.l.info.Calls[x]) {
			return legacyUnreachableReason(x)
		}
	}
	return nil
}

func legacyUnreachableReason(x *syntax.CallExpr) syntax.Expr {
	if len(x.Args) != 1 || x.Trailing != nil {
		irNo("Unreachable form")
	}
	return x.Args[0]
}

// unreachableArgs evaluates the reason once, then supplies the source site
// of the keyword (or legacy call), not the site of the reason.
func (b *irBuilder) unreachableArgs(x, reason syntax.Expr, p irPos) ([]*irStmt, []*irExpr) {
	pre, value := b.value(reason)
	site := &irExpr{K: "const", Pos: p, T: "string", V: b.l.siteText(x)}
	b.keepImport("var _ = " + b.l.rt() + ".UnreachableAt")
	return pre, []*irExpr{value, site}
}

func (b *irBuilder) unreachableStmt(x, reason syntax.Expr) []*irStmt {
	p := b.pos(x, x.Pos())
	pre, args := b.unreachableArgs(x, reason, p)
	defect := &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "UnreachableAt", Args: args}
	return append(pre, &irStmt{K: "panic", Pos: p, X: defect})
}

// unreachableValue is the call x where its value is used: Never of the
// type the checker gave it there.
func (b *irBuilder) unreachableValue(x, reason syntax.Expr) ([]*irStmt, *irExpr) {
	t := b.l.info.Types[x]
	if t == nil || t == check.NoValue {
		irNo("Unreachable in a value position with no type")
	}
	p := b.pos(x, x.Pos())
	pre, args := b.unreachableArgs(x, reason, p)
	return pre, &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: "Never", V: b.goType(t, x), Args: args}
}
