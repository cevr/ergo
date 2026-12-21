package lower

import (
	"go/constant"
	"math/big"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// narrows reports whether the conversion of arg to to carries the check of
// docs/spec/types.md, Conversions 5: both are integer types, arg is no
// checker constant (a constant that does not fit is S108), the target does not
// hold every value of arg's type, or of its where when it is refined, and
// arg's own expression does not bound it inside the target (P2: a mask, a
// shift, a remainder, a sum that cannot wrap, an earlier conversion; the
// checker's narrow.ergo proves the same).
func (l *lowerer) narrows(arg syntax.Expr, to check.Type) bool {
	from := l.info.Types[arg]
	fb, tb := basicOf(underlying(from)), basicOf(underlying(to))
	if fb == nil || tb == nil || intBits(fb) == 0 || intBits(tb) == 0 {
		return false
	}
	if _, ok := l.info.Values[unparen(arg)]; ok {
		return false
	}
	tlo, thi := valueRange(tb)
	// A let whose value the lowering knows (constValue: a package let or
	// a local let of a literal) is no constant to the checker, so S108
	// never saw it: it is proved in range when it fits, and when it does
	// not the conversion faults as any run-time value does.
	if v := l.constValue(arg); v != nil {
		if v = constant.ToInt(v); v.Kind() == constant.Int {
			n, ok := new(big.Int).SetString(v.ExactString(), 10)
			return !ok || n.Cmp(tlo) < 0 || n.Cmp(thi) > 0
		}
	}
	lo, hi := valueRange(fb)
	if r := check.RefinementOf(from); r != nil && !r.Len && len(r.Spans) > 0 {
		lo, hi = r.Spans[0].Lo, r.Spans[len(r.Spans)-1].Hi
	}
	if lo.Cmp(tlo) >= 0 && hi.Cmp(thi) <= 0 {
		return false
	}
	if h := l.nonnegHi(arg); h != nil && h.Cmp(thi) <= 0 {
		return false
	}
	return true
}

// nonnegHi is, when the integer expression x is never below zero, the
// largest value it can have (P2, the interval of an expression); nil when
// it can be negative or no bound is known.
func (l *lowerer) nonnegHi(x syntax.Expr) *big.Int {
	x = unparen(x)
	var byType *big.Int
	if b := basicOf(underlying(l.info.Types[x])); b != nil && intBits(b) != 0 {
		if lo, hi := valueRange(b); lo.Sign() >= 0 {
			byType = hi
		}
	}
	if v := l.constValue(x); v != nil {
		if v = constant.ToInt(v); v.Kind() == constant.Int {
			if n, ok := new(big.Int).SetString(v.ExactString(), 10); ok && n.Sign() >= 0 {
				return n
			}
		}
		return nil
	}
	switch x := x.(type) {
	case *syntax.CallExpr:
		c := l.info.Calls[x]
		if c == nil || c.Kind != check.CallConversion || len(x.Args) != 1 {
			return byType
		}
		fb, tb := basicOf(underlying(l.info.Types[x.Args[0]])), basicOf(underlying(c.Type))
		if fb == nil || tb == nil || intBits(fb) == 0 || intBits(tb) == 0 {
			return byType
		}
		// The value is the operand's, which faults otherwise: in both
		// types and in the operand's own interval.
		own := l.nonnegHi(x.Args[0])
		_, fhi := valueRange(fb)
		tlo, thi := valueRange(tb)
		if tlo.Sign() >= 0 {
			return minBig(minBig(own, thi), fhi)
		}
		if own == nil {
			return nil
		}
		return minBig(own, thi)
	case *syntax.BinaryExpr:
		a := l.nonnegHi(x.X)
		switch x.Op {
		case syntax.AND:
			return minBig(minBig(a, l.nonnegHi(x.Y)), byType)
		case syntax.SHR:
			if a == nil {
				return byType
			}
			if n := l.constNonneg(x.Y); n != nil {
				if n.Cmp(big.NewInt(64)) >= 0 {
					return new(big.Int)
				}
				return new(big.Int).Rsh(a, uint(n.Uint64()))
			}
			return a
		case syntax.REM, syntax.QUO:
			if a == nil {
				return byType
			}
			if n := l.constNonneg(x.Y); n != nil && n.Sign() > 0 {
				if x.Op == syntax.REM {
					return minBig(a, new(big.Int).Sub(n, big.NewInt(1)))
				}
				return new(big.Int).Quo(a, n)
			}
			if x.Op == syntax.QUO && l.nonnegHi(x.Y) != nil {
				return a
			}
			return byType
		}
		b := l.nonnegHi(x.Y)
		if a == nil || b == nil {
			return byType
		}
		switch x.Op {
		case syntax.OR, syntax.XOR:
			m := a
			if b.Cmp(a) > 0 {
				m = b
			}
			return new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(m.BitLen())), big.NewInt(1))
		case syntax.ADD, syntax.MUL:
			tb := basicOf(underlying(l.info.Types[x]))
			if tb == nil || intBits(tb) == 0 {
				return byType
			}
			_, thi := valueRange(tb)
			r := new(big.Int).Add(a, b)
			if x.Op == syntax.MUL {
				r = new(big.Int).Mul(a, b)
			}
			if r.Cmp(thi) <= 0 {
				return r
			}
		}
	}
	return byType
}

// constNonneg is the value of x when x is a constant integer at least 0.
func (l *lowerer) constNonneg(x syntax.Expr) *big.Int {
	v := l.constValue(x)
	if v == nil {
		return nil
	}
	if v = constant.ToInt(v); v.Kind() != constant.Int {
		return nil
	}
	if n, ok := new(big.Int).SetString(v.ExactString(), 10); ok && n.Sign() >= 0 {
		return n
	}
	return nil
}

// bitsConst is the constant v read in the integer type to, its bits kept:
// a same-width sign change of a constant (check.Call.Bits; types.md,
// Conversions 6), which Go's constant conversion refuses.
func bitsConst(v constant.Value, to check.Type) constant.Value {
	b := basicOf(underlying(to))
	n, ok := new(big.Int).SetString(constant.ToInt(v).ExactString(), 10)
	if b == nil || intBits(b) == 0 || !ok {
		return v
	}
	lo, hi := valueRange(b)
	span := new(big.Int).Add(new(big.Int).Sub(hi, lo), big.NewInt(1))
	n.Sub(n, lo).Mod(n, span).Add(n, lo)
	return constant.Make(n)
}

// minBig is the smaller of a and b, either when the other is nil.
func minBig(a, b *big.Int) *big.Int {
	if a == nil {
		return b
	}
	if b == nil || a.Cmp(b) <= 0 {
		return a
	}
	return b
}

// valueRange is the values of the integer type b.
func valueRange(b *check.Basic) (lo, hi *big.Int) {
	n := uint(intBits(b))
	one := big.NewInt(1)
	if b.Kind >= check.Int && b.Kind <= check.Int64 {
		h := new(big.Int).Lsh(one, n-1)
		return new(big.Int).Neg(h), h.Sub(h, one)
	}
	h := new(big.Int).Lsh(one, n)
	return big.NewInt(0), h.Sub(h, one)
}
