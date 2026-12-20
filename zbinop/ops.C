import compiler/syntax
import math

func minSignedBits(width uint8) uint64 {
	if width == uint8(8) {
		return u64Min8
	}
	if width == uint8(16) {
		return u64Min16
	}
	if width == uint8(32) {
		return u64Min32
	}
	u64SignBit
}

func signedNegBits(x uint64) uint64 {
	uint64(0) - x
}

func signedDivMod(a uint64, b uint64, width uint8) (uint64, uint64) {
	let minVal = minSignedBits(width)
	if a == minVal && b == u64AllOnes {
		return (minVal, uint64(0))
	}
	let aNeg = (a & u64SignBit) != uint64(0)
	let bNeg = (b & u64SignBit) != uint64(0)
	let ua = if aNeg { signedNegBits(a) } else { a }
	let ub = if bNeg { signedNegBits(b) } else { b }
	let uq = ua / ub
	let ur = ua % ub
	let q = if aNeg != bNeg { signedNegBits(uq) } else { uq }
	let r = if aNeg { signedNegBits(ur) } else { ur }
	(WrapIntBits(q, width, true), WrapIntBits(r, width, true))
}

func shiftLeftBits(a uint64, cnt uint64, width uint8, signed bool) uint64 {
	if cnt >= uint64(width) {
		return uint64(0)
	}
	WrapIntBits(a<<cnt, width, signed)
}

func shiftRightBits(a uint64, cnt uint64, width uint8, signed bool) uint64 {
	if !signed {
		if cnt >= uint64(width) {
			return uint64(0)
		}
		return WrapIntBits(a>>cnt, width, false)
	}
	let neg = (a & u64SignBit) != uint64(0)
	if cnt >= uint64(width) {
		return if neg { u64AllOnes } else { uint64(0) }
	}
	if cnt == uint64(0) {
		return a
	}
	let shifted = a >> cnt
	let fill = if neg { u64AllOnes << (uint64(64) - cnt) } else { uint64(0) }
	WrapIntBits(shifted|fill, width, true)
}

// EvalUnary evaluates a unary prefix operation (+, -, !, ^) on x.
func EvalUnary(tp TypePool, arena ValArena, op uint8, x Val) (Val, string) {
	if op == syntax.Not {
		if x.Tag == TagBool {
			return (BoolVal(x.Type, x.Data == uint64(0)), "")
		}
		return (UnitVal(), "invalid ! operand")
	}
	if op == syntax.Add {
		return (x, "")
	}
	if op == syntax.Sub {
		if x.Tag == TagFloat {
			let f = -math.Float64frombits(x.Data)
			return (MakeFloatVal(tp, x.Type, f), "")
		}
		if x.Tag == TagInt || x.Tag == TagUint {
			let res = uint64(0) - x.Data
			return (MakeIntVal(tp, x.Type, res), "")
		}
		return (UnitVal(), "invalid unary - operand")
	}
	if op == syntax.Xor {
		if x.Tag == TagInt || x.Tag == TagUint {
			let res = ^x.Data
			return (MakeIntVal(tp, x.Type, res), "")
		}
		return (UnitVal(), "invalid unary ^ operand")
	}
	let _ = arena
	(UnitVal(), "unsupported unary operator \(op)")
}

func evalFloatBinary(tp TypePool, op uint8, typ uint32, fx float64, fy float64) (Val, string) {
	let u = UnwrapType(tp, typ)
	let is32 = int(u) < tp.Width.Len() && tp.Width[int(u)] == uint8(32)
	if op == syntax.Eql { return (BoolVal(TypeBool, fx == fy), "") }
	if op == syntax.Neq { return (BoolVal(TypeBool, fx != fy), "") }
	if op == syntax.Lss { return (BoolVal(TypeBool, fx < fy), "") }
	if op == syntax.Leq { return (BoolVal(TypeBool, fx <= fy), "") }
	if op == syntax.Gtr { return (BoolVal(TypeBool, fx > fy), "") }
	if op == syntax.Geq { return (BoolVal(TypeBool, fx >= fy), "") }
	if is32 {
		let a32 = float32(fx)
		let b32 = float32(fy)
		let r32 = if op == syntax.Add {
			a32 + b32
		} else if op == syntax.Sub {
			a32 - b32
		} else if op == syntax.Mul {
			a32 * b32
		} else if op == syntax.Quo {
			a32 / b32
		} else {
			return (UnitVal(), "unsupported float32 binary op")
		}
		return (MakeFloatVal(tp, typ, float64(r32)), "")
	}
	let r64 = if op == syntax.Add {
		fx + fy
	} else if op == syntax.Sub {
		fx - fy
	} else if op == syntax.Mul {
		fx * fy
	} else if op == syntax.Quo {
		fx / fy
	} else {
		return (UnitVal(), "unsupported float64 binary op")
	}
	(MakeFloatVal(tp, typ, r64), "")
}

// EvalBinary evaluates a binary arithmetic, bitwise, shift, or comparison operation on x and y.
func EvalBinary(tp mut TypePool, arena mut ValArena, op uint8, outType uint32, x Val, y Val) (Val, string) {
	if op == syntax.Eql {
		return (BoolVal(TypeBool, EqualVals(*tp, *arena, x, y)), "")
	}
	if op == syntax.Neq {
		return (BoolVal(TypeBool, !EqualVals(*tp, *arena, x, y)), "")
	}
	if op == syntax.Rem && (tp.Kind[int(x.Type)] == KindDefined || tp.Kind[int(y.Type)] == KindDefined) {
		return (UnitVal(), "unsupported binary operator")
	}
	if x.Tag == TagStr && y.Tag == TagStr {
		let sx = ReadStr(*arena, x)
		let sy = ReadStr(*arena, y)
		if op == syntax.Add {
			let resT = if outType != TypeVoid { outType } else { x.Type }
			return (AllocStrVal(arena, resT, sx+sy), "")
		}
		if op == syntax.Lss { return (BoolVal(TypeBool, sx < sy), "") }
		if op == syntax.Leq { return (BoolVal(TypeBool, sx <= sy), "") }
		if op == syntax.Gtr { return (BoolVal(TypeBool, sx > sy), "") }
		if op == syntax.Geq { return (BoolVal(TypeBool, sx >= sy), "") }
	}
	if x.Tag == TagFloat && y.Tag == TagFloat {
		return evalFloatBinary(*tp, op, x.Type, math.Float64frombits(x.Data), math.Float64frombits(y.Data))
	}
	if op == syntax.Shl || op == syntax.Shr {
		if y.Tag == TagInt && SignedBitsLT(y.Data, uint64(0)) {
			return (UnitVal(), "runtime error: negative shift amount")
		}
		let (w, signed) = IntBitWidth(*tp, x.Type)
		let res = if op == syntax.Shl {
			shiftLeftBits(x.Data, y.Data, w, signed)
		} else {
			shiftRightBits(x.Data, y.Data, w, signed)
		}
		let rtype = if outType != TypeVoid { outType } else { x.Type }
		return (MakeIntVal(*tp, rtype, res), "")
	}
	if (x.Tag == TagInt || x.Tag == TagUint) && (y.Tag == TagInt || y.Tag == TagUint) {
		let (w, signed) = IntBitWidth(*tp, x.Type)
		let rtype = if outType != TypeVoid { outType } else { x.Type }
		if op == syntax.Lss {
			let less = if signed { SignedBitsLT(x.Data, y.Data) } else { x.Data < y.Data }
			return (BoolVal(TypeBool, less), "")
		}
		if op == syntax.Leq {
			let leq = if signed { x.Data == y.Data || SignedBitsLT(x.Data, y.Data) } else { x.Data <= y.Data }
			return (BoolVal(TypeBool, leq), "")
		}
		if op == syntax.Gtr {
			let gtr = if signed { SignedBitsLT(y.Data, x.Data) } else { x.Data > y.Data }
			return (BoolVal(TypeBool, gtr), "")
		}
		if op == syntax.Geq {
			let geq = if signed { x.Data == y.Data || SignedBitsLT(y.Data, x.Data) } else { x.Data >= y.Data }
			return (BoolVal(TypeBool, geq), "")
		}
		if op == syntax.Add { return (MakeIntVal(*tp, rtype, x.Data+y.Data), "") }
		if op == syntax.Sub { return (MakeIntVal(*tp, rtype, x.Data-y.Data), "") }
		if op == syntax.Mul { return (MakeIntVal(*tp, rtype, x.Data*y.Data), "") }
		if op == syntax.And { return (MakeIntVal(*tp, rtype, x.Data&y.Data), "") }
		if op == syntax.Or { return (MakeIntVal(*tp, rtype, x.Data|y.Data), "") }
		if op == syntax.Xor { return (MakeIntVal(*tp, rtype, x.Data^y.Data), "") }
		if op == syntax.AndNot { return (MakeIntVal(*tp, rtype, x.Data&^y.Data), "") }
		if op == syntax.Quo || op == syntax.Rem {
			if y.Data == uint64(0) {
				return (UnitVal(), "runtime error: integer divide by zero")
			}
			if signed {
				let (q, r) = signedDivMod(x.Data, y.Data, w)
				return (MakeIntVal(*tp, rtype, if op == syntax.Quo { q } else { r }), "")
			}
			let uq = x.Data / y.Data
			let ur = x.Data % y.Data
			return (MakeIntVal(*tp, rtype, if op == syntax.Quo { uq } else { ur }), "")
		}
	}
	(UnitVal(), "unsupported binary operator \(op) on \(tp.Name[int(x.Type)]) and \(tp.Name[int(y.Type)])")
}

// ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo: for each operator
// and each operand kind the checker admits for it, EvalBinary gives the
// value Go gives at that kind (the reference is the same Ergo operator,
// run on the Go route), and a defined type over the kind gives the same
// value under its own type: the operand's type names it, never its
// operator. The admitted pairs are checkBinaryOp's
// (compiler/check/expr/assign.ergo):
//
//	if op == syntax.Lss || op == syntax.Leq || op == syntax.Gtr || op == syntax.Geq {
//		if !isOrderedWithFacts(s, k, k.facts, pcons, u) {
//	...
//	if op == syntax.Add {
//		isNumOrd(ord) || ord == bString || ord == 18
//	} else if op == syntax.Sub {
//		isNumOrd(ord) || ord == 18
//	} else if op == syntax.Rem {
//		isIntOrd(ord)
//	} else {
//		isNumOrd(ord)
//	}
//
// with the bit operators and the shifts on integers (operandPair's bit,
// checkShiftBinary). The kinds drawn are int64, int8 and uint8 (wide,
// narrow and unsigned integers), float64 and string; each value is moved
// to a bound (the least, the greatest, 0, -1, "") by edge. Division or
// remainder by zero and a negative shift count are the defect Go panics
// with, compared by its text.
law ABinaryOperatorOverTheCheckersOperandPairsAgreesWithGo(edge uint8, a int64, b int64, fa float64, fb float64, sa string, sb string) {
	let ops = []uint8{syntax.Add, syntax.Sub, syntax.Mul, syntax.Quo, syntax.Rem, syntax.And, syntax.Or, syntax.Xor, syntax.AndNot, syntax.Shl, syntax.Shr, syntax.Lss, syntax.Leq, syntax.Gtr, syntax.Geq}
	let mut all = true
	for op in ops {
		for kind in 0..5 {
			all = all && opsLawAgrees(op, kind, false, edge, a, b, fa, fb, sa, sb) && opsLawAgrees(op, kind, true, edge, a, b, fa, fb, sa, sb)
		}
	}
	all
}

// opsLawAgrees is whether EvalBinary gives Go's x op y at kind (0 int64,
// 1 int8, 2 uint8, 3 float64, 4 string), under a defined type over it when
// wrap is set; a pair the checker refuses is true.
func opsLawAgrees(op uint8, kind int, wrap bool, edge uint8, a int64, b int64, fa float64, fb float64, sa string, sb string) bool {
	let x = opsLawEdge(a, edge)
	let y = opsLawEdge(b, edge/uint8(5))
	let isCmp = op == syntax.Lss || op == syntax.Leq || op == syntax.Gtr || op == syntax.Geq
	let isInt = kind < 3
	if !isInt && !isCmp && op != syntax.Add && (kind == 4 || op != syntax.Sub && op != syntax.Mul && op != syntax.Quo) {
		// Not admitted: a float takes no %, bit or shift operator, a
		// string only + and the comparisons.
		return true
	}
	let mut tp = NewTypePool()
	let mut arena = NewValArena()
	let base = if kind == 0 { TypeInt64 } else if kind == 1 { TypeInt8 } else if kind == 2 { TypeUint8 } else if kind == 3 { TypeFloat64 } else { TypeString }
	let t = if wrap { AllocNamedType(&tp, KindDefined, uint32(0), "D", base) } else { base }
	let isShift = op == syntax.Shl || op == syntax.Shr
	if kind == 4 {
		let s1 = if edge%uint8(5) == uint8(0) { "" } else { sa }
		let (got, err) = EvalBinary(&tp, &arena, op, t, AllocStrVal(&arena, t, s1), AllocStrVal(&arena, t, sb))
		if op == syntax.Add {
			return err == "" && got.Type == t && ReadStr(arena, got) == s1+sb
		}
		let want = if op == syntax.Lss { s1 < sb } else if op == syntax.Leq { s1 <= sb } else if op == syntax.Gtr { s1 > sb } else { s1 >= sb }
		return err == "" && got.Tag == TagBool && (got.Data == uint64(1)) == want
	}
	if kind == 3 {
		let (got, err) = EvalBinary(&tp, &arena, op, t, MakeFloatVal(tp, t, fa), MakeFloatVal(tp, t, fb))
		if isCmp {
			let want = if op == syntax.Lss { fa < fb } else if op == syntax.Leq { fa <= fb } else if op == syntax.Gtr { fa > fb } else { fa >= fb }
			return err == "" && got.Tag == TagBool && (got.Data == uint64(1)) == want
		}
		let want = if op == syntax.Add { fa + fb } else if op == syntax.Sub { fa - fb } else if op == syntax.Mul { fa * fb } else { fa / fb }
		let g = math.Float64frombits(got.Data)
		return err == "" && got.Type == t && (g == want || (g != g && want != want))
	}
	// A shift's count is its own int, from -2 to 69: past every width, and
	// negative.
	let yv = if isShift { MakeIntVal(tp, TypeInt, opsLawBits(opsLawCount(b))) } else { MakeIntVal(tp, t, opsLawBits(y)) }
	let (got, err) = EvalBinary(&tp, &arena, op, t, MakeIntVal(tp, t, opsLawBits(x)), yv)
	let (bits, isBool, defect) = if kind == 0 {
		opsLawInt64(op, x, if isShift { opsLawCount(b) } else { y })
	} else if kind == 1 {
		opsLawInt8(op, opsLawI8(x), if isShift { opsLawCount(b) } else { int64(opsLawI8(y)) })
	} else {
		opsLawUint8(op, uint8(opsLawLow(x)), if isShift { opsLawCount(b) } else { opsLawLow(y) })
	}
	if defect != "" {
		return err == defect
	}
	if isBool {
		return err == "" && got.Tag == TagBool && got.Data == bits
	}
	err == "" && got.Type == t && got.Data == bits
}

// opsLawEdge is v, or a bound of int64 when pick says so: the least, the
// greatest, 0 or -1.
func opsLawEdge(v int64, pick uint8) int64 {
	let p = pick % uint8(5)
	if p == uint8(1) { return int64(-9223372036854775807) - 1 }
	if p == uint8(2) { return int64(9223372036854775807) }
	if p == uint8(3) { return 0 }
	if p == uint8(4) { return -1 }
	v
}

// opsLawBits is v's two's complement bits, as Go's uint64(v).
func opsLawBits(v int64) uint64 {
	if v >= 0 {
		return uint64(v)
	}
	uint64(v+int64(9223372036854775807)+1) | (uint64(1) << 63)
}

// opsLawLow is v's low byte, 0 to 255.
func opsLawLow(v int64) int64 { ((v % 256) + 256) % 256 }

// opsLawI8 is v's low byte read as int8, as Go's int8(v).
func opsLawI8(v int64) int8 {
	let u = opsLawLow(v)
	if u >= 128 {
		return int8(u - 256)
	}
	int8(u)
}

// opsLawCount is a shift count from -2 to 69.
func opsLawCount(b int64) int64 { ((b%72)+72)%72 - 2 }

// opsLawInt64 is Go's x op y on int64: the bits of an integer result, or
// a comparison's 0 or 1 with true, or the text of Go's panic.
func opsLawInt64(op uint8, x int64, y int64) (uint64, bool, string) {
	if op == syntax.Lss { return (if x < y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Leq { return (if x <= y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Gtr { return (if x > y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Geq { return (if x >= y { uint64(1) } else { uint64(0) }, true, "") }
	if (op == syntax.Quo || op == syntax.Rem) && y == 0 { return (uint64(0), false, "runtime error: integer divide by zero") }
	if (op == syntax.Shl || op == syntax.Shr) && y < 0 { return (uint64(0), false, "runtime error: negative shift amount") }
	let r = if op == syntax.Add { x + y } else if op == syntax.Sub { x - y } else if op == syntax.Mul { x * y } else if op == syntax.Quo { x / y } else if op == syntax.Rem { x % y } else if op == syntax.And { x & y } else if op == syntax.Or { x | y } else if op == syntax.Xor { x ^ y } else if op == syntax.AndNot { x &^ y } else if op == syntax.Shl { x << uint64(y) } else { x >> uint64(y) }
	(opsLawBits(r), false, "")
}

// opsLawInt8 is opsLawInt64 on int8, whose results wrap at eight bits.
func opsLawInt8(op uint8, x int8, y64 int64) (uint64, bool, string) {
	let y = opsLawI8(y64)
	if op == syntax.Lss { return (if x < y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Leq { return (if x <= y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Gtr { return (if x > y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Geq { return (if x >= y { uint64(1) } else { uint64(0) }, true, "") }
	if (op == syntax.Quo || op == syntax.Rem) && y == int8(0) { return (uint64(0), false, "runtime error: integer divide by zero") }
	if (op == syntax.Shl || op == syntax.Shr) && y64 < 0 { return (uint64(0), false, "runtime error: negative shift amount") }
	let r = if op == syntax.Add { x + y } else if op == syntax.Sub { x - y } else if op == syntax.Mul { x * y } else if op == syntax.Quo { x / y } else if op == syntax.Rem { x % y } else if op == syntax.And { x & y } else if op == syntax.Or { x | y } else if op == syntax.Xor { x ^ y } else if op == syntax.AndNot { x &^ y } else if op == syntax.Shl { x << uint64(y64) } else { x >> uint64(y64) }
	(opsLawBits(int64(r)), false, "")
}

// opsLawUint8 is opsLawInt64 on uint8: unsigned, eight bits.
func opsLawUint8(op uint8, x uint8, y64 int64) (uint64, bool, string) {
	let y = uint8(opsLawLow(y64))
	if op == syntax.Lss { return (if x < y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Leq { return (if x <= y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Gtr { return (if x > y { uint64(1) } else { uint64(0) }, true, "") }
	if op == syntax.Geq { return (if x >= y { uint64(1) } else { uint64(0) }, true, "") }
	if (op == syntax.Quo || op == syntax.Rem) && y == uint8(0) { return (uint64(0), false, "runtime error: integer divide by zero") }
	if (op == syntax.Shl || op == syntax.Shr) && y64 < 0 { return (uint64(0), false, "runtime error: negative shift amount") }
	let r = if op == syntax.Add { x + y } else if op == syntax.Sub { x - y } else if op == syntax.Mul { x * y } else if op == syntax.Quo { x / y } else if op == syntax.Rem { x % y } else if op == syntax.And { x & y } else if op == syntax.Or { x | y } else if op == syntax.Xor { x ^ y } else if op == syntax.AndNot { x &^ y } else if op == syntax.Shl { x << uint64(y64) } else { x >> uint64(y64) }
	(uint64(r), false, "")
}

law SignedDivisionWrapsMinOverMinusOne() {
	let mut tp = NewTypePool()
	let mut arena = NewValArena()
	let a = MakeIntVal(tp, TypeInt8, u64Min8)
	let b = MakeIntVal(tp, TypeInt8, u64AllOnes)
	let (q, qErr) = EvalBinary(&tp, &arena, syntax.Quo, TypeInt8, a, b)
	let (r, rErr) = EvalBinary(&tp, &arena, syntax.Rem, TypeInt8, a, b)
	let neg8Bits uint64 = 0xfffffffffffffff8
	let neg8 = MakeIntVal(tp, TypeInt8, neg8Bits)
	let pos2 = MakeIntVal(tp, TypeInt8, uint64(2))
	let (sq, sqErr) = EvalBinary(&tp, &arena, syntax.Quo, TypeInt8, neg8, pos2)
	let wantNeg4 uint64 = 0xfffffffffffffffc
	qErr == "" && rErr == "" && q.Data == u64Min8 && r.Data == uint64(0) && sqErr == "" && sq.Data == wantNeg4
}

law NegativeShiftAndZeroDivProduceDefects() {
	let mut tp = NewTypePool()
	let mut arena = NewValArena()
	let a = MakeIntVal(tp, TypeInt, uint64(8))
	let z = MakeIntVal(tp, TypeInt, uint64(0))
	let neg = MakeIntVal(tp, TypeInt, u64AllOnes)
	let (_, dErr) = EvalBinary(&tp, &arena, syntax.Quo, TypeInt, a, z)
	let (_, sErr) = EvalBinary(&tp, &arena, syntax.Shl, TypeInt, a, neg)
	dErr == "runtime error: integer divide by zero" && sErr == "runtime error: negative shift amount"
}

law RightShiftRespectsSignedness() {
	let mut tp = NewTypePool()
	let mut arena = NewValArena()
	let n16 uint64 = 0xfffffffffffffff0
	let n4 uint64 = 0xfffffffffffffffc
	let neg = MakeIntVal(tp, TypeInt8, n16)
	let neg64 = MakeIntVal(tp, TypeInt64, n16)
	let posU = MakeIntVal(tp, TypeUint8, uint64(0xf0))
	let sh = MakeIntVal(tp, TypeInt, uint64(2))
	let (sr, e1) = EvalBinary(&tp, &arena, syntax.Shr, TypeInt8, neg, sh)
	let (sr64, e64) = EvalBinary(&tp, &arena, syntax.Shr, TypeInt64, neg64, sh)
	let (ur, e2) = EvalBinary(&tp, &arena, syntax.Shr, TypeUint8, posU, sh)
	e1 == "" && e64 == "" && e2 == "" && sr.Data == n4 && sr64.Data == n4 && ur.Data == uint64(0x3c)
}
