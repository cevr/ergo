package lower

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
)

// TestLiteralBoundHoldsLongest is DTF3's stack buffer rule: the bound of a
// basic type's text (literalBound) is at least the length of its longest
// text, so a value of a fixed-width type never outgrows its stack buffer.
// The texts are the leaf's (strconv's, with a float's ".0" and a
// duration's least value), at each kind's extremes. A short bound still
// prints the right text (append grows the buffer), so the agreement
// property cannot see it.
//
// Mutant it kills (testdata/mutants.json): dtf-floor-bound-short.
func TestLiteralBoundHoldsLongest(t *testing.T) {
	ints := func(lo int64, hi uint64) []string {
		return []string{strconv.FormatInt(lo, 10), strconv.FormatUint(hi, 10)}
	}
	floats := func(bits int, vs ...float64) []string {
		var out []string
		for _, f := range vs {
			s := strconv.FormatFloat(f, 'g', -1, bits)
			if !strings.ContainsAny(s, ".eEnN") {
				s += ".0"
			}
			out = append(out, s)
		}
		return out
	}
	f64 := []float64{-math.MaxFloat64, -math.SmallestNonzeroFloat64, -2.2250738585072014e-308, -0.00012345678901234567, -123456.78901234567, -999999, math.Inf(-1), math.NaN()}
	f32 := []float64{-math.MaxFloat32, -math.SmallestNonzeroFloat32, -0.00012345678, -123456.78, -999999}
	longest := map[check.BasicKind][]string{
		check.Bool:     {"false", "true"},
		check.Int8:     ints(math.MinInt8, math.MaxInt8),
		check.Int16:    ints(math.MinInt16, math.MaxUint16),
		check.Uint16:   ints(0, math.MaxUint16),
		check.Int32:    ints(math.MinInt32, math.MaxInt32),
		check.Uint8:    ints(0, math.MaxUint8),
		check.Uint32:   ints(0, math.MaxUint32),
		check.Int:      ints(math.MinInt64, math.MaxInt64),
		check.Int64:    ints(math.MinInt64, math.MaxInt64),
		check.Uint:     ints(0, math.MaxUint64),
		check.Uint64:   ints(0, math.MaxUint64),
		check.Uintptr:  ints(0, math.MaxUint64),
		check.Float64:  floats(64, f64...),
		check.Float32:  floats(32, f32...),
		check.Duration: {"-9223372036854775807ns - 1ns", "-9223372036854775807ns"},
	}
	l := &lowerer{}
	for kind, texts := range longest {
		bound := l.literalBound(&check.Basic{Kind: kind}, nil, map[string]bool{})
		for _, s := range texts {
			if len(s) > bound {
				t.Errorf("kind %v: bound %d, but %q is %d bytes", kind, bound, s, len(s))
			}
		}
	}
}
