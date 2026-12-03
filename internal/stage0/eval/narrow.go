package eval

import (
	"math/big"
	"strconv"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// intFits reports whether the integer v is a value of the integer type b,
// with v's decimal; a value or type that is no integer fits (types.md,
// Conversions 5: an integer conversion keeps the value or faults).
func intFits(v Value, b *check.Basic) (string, bool) {
	if b == nil {
		return "", true
	}
	var n *big.Int
	switch v := v.(type) {
	case int:
		n = big.NewInt(int64(v))
	case int8:
		n = big.NewInt(int64(v))
	case int16:
		n = big.NewInt(int64(v))
	case int32:
		n = big.NewInt(int64(v))
	case int64:
		n = big.NewInt(v)
	case uint:
		n = new(big.Int).SetUint64(uint64(v))
	case uint8:
		n = new(big.Int).SetUint64(uint64(v))
	case uint16:
		n = new(big.Int).SetUint64(uint64(v))
	case uint32:
		n = new(big.Int).SetUint64(uint64(v))
	case uint64:
		n = new(big.Int).SetUint64(v)
	case uintptr:
		n = new(big.Int).SetUint64(uint64(v))
	default:
		return "", true
	}
	var bits uint
	signed := false
	switch b.Kind {
	case check.Int8:
		bits, signed = 8, true
	case check.Int16:
		bits, signed = 16, true
	case check.Int32:
		bits, signed = 32, true
	case check.Int, check.Int64:
		bits, signed = 64, true
	case check.Uint8:
		bits = 8
	case check.Uint16:
		bits = 16
	case check.Uint32:
		bits = 32
	case check.Uint, check.Uint64, check.Uintptr:
		bits = 64
	default:
		return "", true
	}
	one := big.NewInt(1)
	lo, hi := new(big.Int), new(big.Int).Sub(new(big.Int).Lsh(one, bits), one)
	if signed {
		h := new(big.Int).Lsh(one, bits-1)
		lo, hi = new(big.Int).Neg(h), h.Sub(h, one)
	}
	return n.String(), n.Cmp(lo) >= 0 && n.Cmp(hi) <= 0
}

// funText is a conversion's target as written: T or pkg.T.
func funText(x syntax.Expr) string {
	switch x := x.(type) {
	case *syntax.Ident:
		return x.Name
	case *syntax.ParenExpr:
		return funText(x.X)
	case *syntax.SelectorExpr:
		return funText(x.X) + "." + x.Sel.Name
	}
	return strconv.Quote("conversion")
}
