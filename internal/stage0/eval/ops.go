package eval

import (
	"github.com/cevr/ergo/internal/stage0/syntax"
)

type integer interface {
	~int8 | ~int16 | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

type float interface{ ~float32 | ~float64 }

type ordered interface{ integer | float | ~string }

// binop applies op to a and b, two values of one checked type (a shift's
// count may have another integer type). Go's operators on the values' Go
// types give the target's wrapping and rounding; the defects Go panics on
// (an integer divided by zero, a negative shift) are defects here.
func (in *interp) binop(fr *frame, at syntax.Node, op syntax.Token, a, b Value) (Value, *abrupt) {
	if x, ok := a.(int64); ok {
		if y, ok := b.(int64); ok {
			switch op {
			case syntax.ADD:
				return boxInt(x + y), nil
			case syntax.SUB:
				return boxInt(x - y), nil
			case syntax.MUL:
				return boxInt(x * y), nil
			case syntax.LSS:
				return x < y, nil
			case syntax.LEQ:
				return x <= y, nil
			case syntax.GTR:
				return x > y, nil
			case syntax.GEQ:
				return x >= y, nil
			case syntax.EQL:
				return x == y, nil
			case syntax.NEQ:
				return x != y, nil
			}
		}
	}
	if in.sym != nil && (symbolic(a) || symbolic(b)) {
		// A symbolic run takes a term only for + on strings (symbolic.go).
		_, sa := a.(string)
		_, sb := b.(string)
		if op != syntax.ADD || !(sa || stringTerm(a)) || !(sb || stringTerm(b)) {
			in.sym.blame(a, b)
			ab := fr.abrupt(ctlUnsupported, at, nil, frameName(fr)+" computes with a symbol at "+in.siteText(fr, at.Pos()))
			ab.onTerm = true
			return nil, ab
		}
		if ab := in.charge(fr, at, 1); ab != nil {
			return nil, ab
		}
		return concatString(a, b), nil
	}
	switch op {
	case syntax.EQL, syntax.NEQ:
		eq, ab := in.equal(fr, at, a, b)
		if ab != nil {
			return nil, ab
		}
		return eq == (op == syntax.EQL), nil
	case syntax.SHL, syntax.SHR:
		n, negative, ok := shiftCount(b)
		if !ok {
			ice("a shift count of %T", b)
		}
		if negative {
			return nil, fr.defect(at, "runtime error: negative shift amount")
		}
		if v, ok := shift(op, a, n); ok {
			return v, nil
		}
		ice("a shift of %T", a)
	}
	if s, ok := a.(string); ok && op == syntax.ADD {
		t := b.(string)
		if ab := in.build(fr, at, byteWork(int64(len(s))+int64(len(t))), 0, int64(len(s))+int64(len(t))); ab != nil {
			return nil, ab
		}
		return s + t, nil
	}
	v, defect, ok := arith(op, a, b)
	switch {
	case !ok:
		return nil, fr.unsupported(at, "the operator %s on %T yet", op, a)
	case defect != "":
		return nil, fr.defect(at, "%s", defect)
	}
	return v, nil
}

// arith dispatches on the operands' Go type.
func arith(op syntax.Token, a, b Value) (Value, string, bool) {
	switch a := a.(type) {
	case int8:
		return intOp(op, a, b.(int8))
	case int16:
		return intOp(op, a, b.(int16))
	case int32:
		return intOp(op, a, b.(int32))
	case int64:
		return intOp(op, a, b.(int64))
	case uint8:
		return intOp(op, a, b.(uint8))
	case uint16:
		return intOp(op, a, b.(uint16))
	case uint32:
		return intOp(op, a, b.(uint32))
	case uint64:
		return intOp(op, a, b.(uint64))
	case float32:
		return floatOp(op, a, b.(float32))
	case float64:
		return floatOp(op, a, b.(float64))
	case string:
		v, ok := compare(op, a, b.(string))
		return v, "", ok
	}
	return nil, "", false
}

func intOp[T integer](op syntax.Token, a, b T) (Value, string, bool) {
	switch op {
	case syntax.ADD:
		return a + b, "", true
	case syntax.SUB:
		return a - b, "", true
	case syntax.MUL:
		return a * b, "", true
	case syntax.QUO:
		if b == 0 {
			return nil, "runtime error: integer divide by zero", true
		}
		return a / b, "", true
	case syntax.REM:
		if b == 0 {
			return nil, "runtime error: integer divide by zero", true
		}
		return a % b, "", true
	case syntax.AND:
		return a & b, "", true
	case syntax.OR:
		return a | b, "", true
	case syntax.XOR:
		return a ^ b, "", true
	case syntax.AND_NOT:
		return a &^ b, "", true
	}
	v, ok := compare(op, a, b)
	return v, "", ok
}

func floatOp[T float](op syntax.Token, a, b T) (Value, string, bool) {
	switch op {
	case syntax.ADD:
		return a + b, "", true
	case syntax.SUB:
		return a - b, "", true
	case syntax.MUL:
		return a * b, "", true
	case syntax.QUO:
		return a / b, "", true
	}
	v, ok := compare(op, a, b)
	return v, "", ok
}

func compare[T ordered](op syntax.Token, a, b T) (Value, bool) {
	switch op {
	case syntax.LSS:
		return a < b, true
	case syntax.LEQ:
		return a <= b, true
	case syntax.GTR:
		return a > b, true
	case syntax.GEQ:
		return a >= b, true
	}
	return nil, false
}

// shiftCount is an integer shift count as a uint64, and whether it is
// negative.
func shiftCount(v Value) (uint64, bool, bool) {
	switch v := v.(type) {
	case int8:
		return uint64(v), v < 0, true
	case int16:
		return uint64(v), v < 0, true
	case int32:
		return uint64(v), v < 0, true
	case int64:
		return uint64(v), v < 0, true
	case uint8:
		return uint64(v), false, true
	case uint16:
		return uint64(v), false, true
	case uint32:
		return uint64(v), false, true
	case uint64:
		return v, false, true
	}
	return 0, false, false
}

func shift(op syntax.Token, a Value, n uint64) (Value, bool) {
	switch a := a.(type) {
	case int8:
		return shiftOp(op, a, n), true
	case int16:
		return shiftOp(op, a, n), true
	case int32:
		return shiftOp(op, a, n), true
	case int64:
		return shiftOp(op, a, n), true
	case uint8:
		return shiftOp(op, a, n), true
	case uint16:
		return shiftOp(op, a, n), true
	case uint32:
		return shiftOp(op, a, n), true
	case uint64:
		return shiftOp(op, a, n), true
	}
	return nil, false
}

func shiftOp[T integer](op syntax.Token, a T, n uint64) Value {
	if op == syntax.SHL {
		return a << n
	}
	return a >> n
}

// unop applies a unary operator.
func unop(op syntax.Token, a Value) (Value, bool) {
	switch op {
	case syntax.ADD:
		return a, true
	case syntax.NOT:
		b, ok := a.(bool)
		return !b, ok
	case syntax.SUB:
		switch a := a.(type) {
		case int8:
			return -a, true
		case int16:
			return -a, true
		case int32:
			return -a, true
		case int64:
			return -a, true
		case uint8:
			return -a, true
		case uint16:
			return -a, true
		case uint32:
			return -a, true
		case uint64:
			return -a, true
		case float32:
			return -a, true
		case float64:
			return -a, true
		}
	case syntax.XOR:
		switch a := a.(type) {
		case int8:
			return ^a, true
		case int16:
			return ^a, true
		case int32:
			return ^a, true
		case int64:
			return ^a, true
		case uint8:
			return ^a, true
		case uint16:
			return ^a, true
		case uint32:
			return ^a, true
		case uint64:
			return ^a, true
		}
	}
	return nil, false
}
