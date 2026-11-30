package check

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/syntax"
)

// PROTOTYPE (OPS-ON-TYPES-PROTO, DRAFT docs/spec/operators-on-types.md):
// + - * and unary - on a type whose built-in operators do not apply
// resolve, by the operand's static type, to an operation of a fixed name
// that the type declares through its implements clause: the language's
// table below, read by name and shape, never by a std package.

// operatorOperation is the language's table: the operation behind an
// operator on a user type. scaled is a * whose right operand has another
// type.
func operatorOperation(op syntax.Token, unary, scaled bool) string {
	switch {
	case unary && op == syntax.SUB:
		return "Neg"
	case unary:
		return ""
	case op == syntax.ADD:
		return "Add"
	case op == syntax.SUB:
		return "Sub"
	case op == syntax.MUL && scaled:
		return "Scale"
	case op == syntax.MUL:
		return "Mul"
	}
	return ""
}

// userOperand reports a type whose arithmetic operators, if any, come from
// its operations: a named type, or a type parameter, whose underlying type
// is no basic type and no operation type's value.
func (c *checker) userOperand(t Type) bool {
	switch t := t.(type) {
	case *TypeParam:
		n, ok := t.Constraint.(*Named)
		return ok && c.asInterface(n) != nil && len(c.asInterface(n).Terms) == 0
	case *Named:
		_, basic := c.under(t).(*Basic)
		return !basic
	}
	return false
}

// operationFor finds the operation name of t's declared operation types
// whose shape fits: a parameter of type arg (nil for none; Self means t)
// and a result of type t. It returns the operation type that declares it,
// or why none fits.
func (c *checker) operationFor(t Type, name string, arg Type) (*Named, *Method, string) {
	isSelf := func(u Type) bool {
		if _, ok := u.(*SelfType); ok {
			return true
		}
		return c.identical(u, t)
	}
	var near string
	for _, opT := range c.declaredOps(t) {
		it := c.asInterface(opT)
		if it == nil {
			continue
		}
		for _, m := range it.Methods {
			if m.Name != name || m.Sig == nil || len(m.Sig.Results) != 1 || !isSelf(m.Sig.Results[0]) {
				continue
			}
			switch {
			case arg == nil && len(m.Sig.Params) == 0:
				return opT, m, ""
			case arg != nil && len(m.Sig.Params) == 1 && (isSelf(arg) && isSelf(m.Sig.Params[0].Type) || !isSelf(arg) && c.identical(arg, m.Sig.Params[0].Type)):
				return opT, m, ""
			case arg != nil && len(m.Sig.Params) == 1:
				near = fmt.Sprintf("%s's %s takes %s", opT, name, m.Sig.Params[0].Type)
			}
		}
	}
	return nil, nil, near
}

// userOperator checks x, an operator on an operand of a user type, as the
// call of the operation it resolves to, and records that call
// (Info.Operators). l and r are the checked operands (r is zero for a
// unary operator).
func (c *checker) userOperator(x syntax.Expr, op syntax.Token, l, r operand, hint Type) operand {
	unary := r.typ == nil
	t := l.typ
	if !c.userOperand(t) && !unary && c.userOperand(r.typ) {
		if op == syntax.MUL {
			b := x.(*syntax.BinaryExpr)
			c.errorf(x, CodeType, "operator * takes the scalar on the right: write %s * %s (the operation Scale of %s)", operandText(b.Y, "v"), operandText(b.X, "s"), r.typ)
		} else {
			c.errorf(x, CodeType, "mismatched types %s and %s: operator %s on %s takes two %s values", l.typ, r.typ, op, r.typ, r.typ)
		}
		return bad(x)
	}
	if n, ok := t.(*Named); ok && c.asInterface(n) != nil {
		c.errorf(x, CodeType, "operator %s is not defined on %s, an operation type: an operator resolves by its operand's static type, and a value of %s has none; call the operation", op, t, t)
		return bad(x)
	}
	scaled := !unary && !c.identical(l.typ, r.typ)
	if scaled && op != syntax.MUL {
		c.errorf(x, CodeType, "mismatched types %s and %s: only * takes an operand of another type (the operation Scale)", l.typ, r.typ)
		return bad(x)
	}
	name := operatorOperation(op, unary, scaled)
	if name == "" {
		c.errorf(x, CodeType, "operator %s is not defined on %s: only + - * and unary - map to operations (Add, Sub, Mul, Scale, Neg)", op, t)
		return bad(x)
	}
	var arg Type
	if !unary {
		arg = r.typ
		if scaled && c.isLiteral(x.(*syntax.BinaryExpr).Y) {
			// A literal scalar takes the type of the Scale that fits, as a
			// literal takes the other operand's type (Operators 2).
			for _, opT := range c.declaredOps(t) {
				if it := c.asInterface(opT); it != nil {
					for _, m := range it.Methods {
						if m.Name == "Scale" && m.Sig != nil && len(m.Sig.Params) == 1 && takesLiteral(x.(*syntax.BinaryExpr).Y, m.Sig.Params[0].Type) {
							arg = m.Sig.Params[0].Type
						}
					}
				}
			}
			if arg != r.typ {
				r = c.valueExpr(x.(*syntax.BinaryExpr).Y, arg)
			}
		}
	}
	opT, m, near := c.operationFor(t, name, arg)
	if m == nil {
		where := ""
		if n, ok := t.(*Named); ok && n.Obj != nil && n.Obj.Pkg != nil {
			if n.Obj.Pkg != c.pkg {
				where = fmt.Sprintf(" in package %s, where %s is declared", n.Obj.Pkg.Name, n.Obj.Name)
			}
		}
		shape := fmt.Sprintf("%s(b Self) Self", name)
		switch {
		case unary:
			shape = name + "() Self"
		case scaled:
			shape = fmt.Sprintf("%s(s %s) Self", name, r.typ)
		}
		if near != "" {
			near = " (" + near + ")"
		}
		claim := "ops." + name
		if scaled {
			claim += "[" + r.typ.String() + "]"
		}
		c.errorf(x, CodeType, "operator %s is not defined on %s%s: %s declares no operation type with %s; write implements %s on %s%s, or call a function", op, t, opText(scaled, r.typ), t, shape, claim, t, where+near)
		return bad(x)
	}
	if m.Sig.Fallible || (m.Sig.Uses != nil && !m.Sig.Uses.Empty()) {
		c.errorf(x, CodeProvider, "operator %s on %s is pure and cannot fail: %s.%s has a fails or needs clause; call it by name", op, t, opT, name)
		return bad(x)
	}
	// One call per operator, whichever pass checks it: a pass of a body
	// that is checked again finds the call an earlier one made. The key is
	// the left operand, a source node, since x op= y makes x op y anew.
	key := opCallKey{operandExpr(x), name}
	call := c.opCalls[key]
	if call == nil {
		sel := made(c, &syntax.SelectorExpr{X: operandExpr(x), Sel: made(c, &syntax.Ident{NamePos: x.Pos(), Name: name}, operandExpr(x))}, operandExpr(x))
		call = made(c, &syntax.CallExpr{Fun: sel, Lparen: x.Pos(), Rparen: x.Pos()}, operandExpr(x))
		if c.opCalls == nil {
			c.opCalls = map[opCallKey]*syntax.CallExpr{}
		}
		c.opCalls[key] = call
	}
	sel := call.Fun.(*syntax.SelectorExpr)
	if c.prechecked == nil {
		c.prechecked = map[syntax.Expr]operand{}
	}
	c.prechecked[sel.X] = l
	if !unary {
		y := x.(*syntax.BinaryExpr).Y
		call.Args = []syntax.Expr{y}
		c.prechecked[y] = r
	}
	res := c.valueExpr(call, hint)
	delete(c.prechecked, sel.X)
	if !unary {
		delete(c.prechecked, call.Args[0])
	}
	if res.invalid() {
		return bad(x)
	}
	if c.silent == 0 {
		c.pkg.Info.Operators[x] = call
	}
	return operand{mode: modeValue, typ: res.typ, expr: x}
}

// operatorAssign records x op= y on a user type as x = call, the call of
// the operation x op y resolves to (Info.OperatorAssigns). PROTOTYPE: the
// target is read twice, so it must be a variable, a field path of one, or
// *p, whose second read has no effect.
func (c *checker) operatorAssign(s *syntax.AssignStmt, call *syntax.CallExpr) bool {
	var plain func(x syntax.Expr) bool
	plain = func(x syntax.Expr) bool {
		switch x := unparen(x).(type) {
		case *syntax.Ident:
			return true
		case *syntax.SelectorExpr:
			return plain(x.X)
		case *syntax.StarExpr:
			return plain(x.X)
		}
		return false
	}
	if !plain(s.Lhs[0]) {
		c.errorf(s, CodeType, "%s on %s takes a variable, a field or *p as its target in the prototype; write x = x %s y", s.Tok, c.pkg.Info.Types[s.Lhs[0]], assignOp(s.Tok))
		return false
	}
	if c.silent == 0 {
		c.pkg.Info.OperatorAssigns[s] = made(c, &syntax.AssignStmt{Lhs: s.Lhs, TokPos: s.TokPos, Tok: syntax.ASSIGN, Rhs: []syntax.Expr{call}}, s)
	}
	return true
}

type opCallKey struct {
	left syntax.Expr
	name string
}

func opText(scaled bool, s Type) string {
	if scaled {
		return " and " + s.String()
	}
	return ""
}

// operandText is x's source text for a repair, a literal's included, or
// name when x has none short enough.
func operandText(x syntax.Expr, name string) string {
	if lit, sign, ok := signedLit(x); ok {
		return sign + lit.Value
	}
	if s := exprText(x); s != "this expression" {
		return s
	}
	return name
}

func operandExpr(x syntax.Expr) syntax.Expr {
	switch x := x.(type) {
	case *syntax.BinaryExpr:
		return x.X
	case *syntax.UnaryExpr:
		return x.X
	}
	return x
}

// takesLiteral reports a basic literal x that the basic type t takes.
func takesLiteral(x syntax.Expr, t Type) bool {
	lit, ok := unparen(x).(*syntax.BasicLit)
	if !ok {
		return false
	}
	_, basic := t.(*Basic)
	return basic && takes(lit.Kind, t)
}
