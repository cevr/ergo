// Package ovf holds hand-emitted Go for issue #108: what an overflow-checked
// i64 +, - and * costs against today's signed-64 wrap. It is measurement
// only; nothing here is compiler or runtime code.
//
// The arithmetic, the Option dispatch and the defect follow the Effra Go
// emitter today: plain int64 operators for wrap (internal/compiler/
// emit_go.go, the "binary" case), `panic("...")` for a pure defect, and the
// generic interface enum with None/Some structs, matched by a type switch to
// an integer tag and a payload assertion, for effra/data Option. The
// iteration is a stand-in: the kernels range over a host slice of records,
// while the emitter turns self tail recursion into a `for {}` loop over
// parameters, and the emitter's immediately invoked closures and efTemp
// copies are left out. Every variant shares the same iteration, so only the
// arithmetic differs.
package ovf

import (
	"math"
	"math/bits"
)

const overflowMessage = "i64 overflow"

// Item is one accounting line: quantity, unit price in cents, discount in
// cents. Generated inputs never overflow the accounting sum.
type Item struct {
	Qty, Price, Discount int64
}

// lcg is the shared input generator; the JS kernels use the same constants
// over BigInt.asUintN(64, ...), so both targets see identical inputs.
type lcg struct{ state uint64 }

func (g *lcg) next() uint64 {
	g.state = g.state*6364136223846793005 + 1442695040888963407
	return g.state >> 33
}

// NewItems returns n accounting lines with quantity in [1, 1000], price in
// [1, 1e9] and discount at most a tenth of the line total.
func NewItems(n int, seed uint64) []Item {
	g := lcg{state: seed}
	items := make([]Item, n)
	for i := range items {
		qty := int64(1 + g.next()%1000)
		price := int64(1 + g.next()%1_000_000_000)
		discount := int64(g.next() % uint64(qty*price/10+1))
		items[i] = Item{Qty: qty, Price: price, Discount: discount}
	}
	return items
}

// NewHashInputs returns n hash inputs in [0, 2^31).
func NewHashInputs(n int, seed uint64) []int64 {
	g := lcg{state: seed}
	xs := make([]int64, n)
	for i := range xs {
		xs[i] = int64(g.next())
	}
	return xs
}

// ---- checks ----------------------------------------------------------------

// addOverflows is the compare-based check: the form Effra source could
// spell today, and the one a compiler-owned checked operator would emit.
func addOverflows(a, b int64) bool {
	return (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b)
}

func subOverflows(a, b int64) bool {
	return (b < 0 && a > math.MaxInt64+b) || (b > 0 && a < math.MinInt64+b)
}

// mulOverflows uses math/bits: the full 128-bit product's signed high word
// must be the sign extension of the low word.
func mulOverflows(a, b int64) (int64, bool) {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	shi := int64(hi) - (a>>63)&b - (b>>63)&a
	return int64(lo), shi != int64(lo)>>63
}

// mulOverflowsDiv is the losing compare-based multiplication check: it
// divides back, so it pays an IDIV on every product.
func mulOverflowsDiv(a, b int64) (int64, bool) {
	p := a * b
	if a == 0 {
		return p, false
	}
	if (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) {
		return p, true
	}
	return p, p/a != b
}

// Sign-xor checks: the two's-complement identity, a candidate alternative
// to the compare-based form for + and -.
func addOverflowsXor(a, b int64) (int64, bool) {
	s := a + b
	return s, (s^a)&(s^b) < 0
}

func subOverflowsXor(a, b int64) (int64, bool) {
	d := a - b
	return d, (a^b)&(d^a) < 0
}

// ---- variant 2: check then defect -------------------------------------------

func addDefect(a, b int64) int64 {
	if addOverflows(a, b) {
		panic(overflowMessage)
	}
	return a + b
}

func subDefect(a, b int64) int64 {
	if subOverflows(a, b) {
		panic(overflowMessage)
	}
	return a - b
}

func mulDefect(a, b int64) int64 {
	p, overflow := mulOverflows(a, b)
	if overflow {
		panic(overflowMessage)
	}
	return p
}

func mulDefectDiv(a, b int64) int64 {
	p, overflow := mulOverflowsDiv(a, b)
	if overflow {
		panic(overflowMessage)
	}
	return p
}

func addDefectXor(a, b int64) int64 {
	s, overflow := addOverflowsXor(a, b)
	if overflow {
		panic(overflowMessage)
	}
	return s
}

func subDefectXor(a, b int64) int64 {
	d, overflow := subOverflowsXor(a, b)
	if overflow {
		panic(overflowMessage)
	}
	return d
}

// ---- variant 3: check then explicit absence (Effra's Option lowering) -------

// efOption mirrors the emitted effra/data Option: a generic interface with
// one marker method and a struct per variant.
type efOption[T any] interface{ efVariantOption() }

type efOptionNone[T any] struct{}

func (efOptionNone[T]) efVariantOption() {}

type efOptionSome[T any] struct {
	EfFieldValue T
}

func (efOptionSome[T]) efVariantOption() {}

func addOption(a, b int64) efOption[int64] {
	if addOverflows(a, b) {
		return efOption[int64](efOptionNone[int64]{})
	}
	return efOption[int64](efOptionSome[int64]{EfFieldValue: a + b})
}

func subOption(a, b int64) efOption[int64] {
	if subOverflows(a, b) {
		return efOption[int64](efOptionNone[int64]{})
	}
	return efOption[int64](efOptionSome[int64]{EfFieldValue: a - b})
}

func mulOption(a, b int64) efOption[int64] {
	p, overflow := mulOverflows(a, b)
	if overflow {
		return efOption[int64](efOptionNone[int64]{})
	}
	return efOption[int64](efOptionSome[int64]{EfFieldValue: p})
}

// optionTag is the emitted match prologue: a type switch to an integer tag.
func optionTag(o efOption[int64]) int {
	var tag int
	switch o.(type) {
	case efOptionNone[int64]:
		tag = 0
	case efOptionSome[int64]:
		tag = 1
	default:
		panic("unreachable enum variant")
	}
	return tag
}

// ---- candidate lowering: comma-ok (not emitted today) -----------------------

func addOK(a, b int64) (int64, bool) {
	if addOverflows(a, b) {
		return 0, false
	}
	return a + b, true
}

func subOK(a, b int64) (int64, bool) {
	if subOverflows(a, b) {
		return 0, false
	}
	return a - b, true
}

func mulOK(a, b int64) (int64, bool) {
	p, overflow := mulOverflows(a, b)
	if overflow {
		return 0, false
	}
	return p, true
}

// ---- kernel 1: accounting sum (the cost measurement) ------------------------

// AccountingWrap is today's emission: acc + (qty * price - discount).
func AccountingWrap(items []Item) int64 {
	var acc int64
	for _, x := range items {
		acc = acc + (x.Qty*x.Price - x.Discount)
	}
	return acc
}

// AccountingDefect checks every operation and panics on overflow.
func AccountingDefect(items []Item) int64 {
	var acc int64
	for _, x := range items {
		acc = addDefect(acc, subDefect(mulDefect(x.Qty, x.Price), x.Discount))
	}
	return acc
}

// AccountingDefectDiv is the losing variant with a division-based * check.
func AccountingDefectDiv(items []Item) int64 {
	var acc int64
	for _, x := range items {
		acc = addDefect(acc, subDefect(mulDefectDiv(x.Qty, x.Price), x.Discount))
	}
	return acc
}

// AccountingDefectXor uses sign-xor checks for + and -.
func AccountingDefectXor(items []Item) int64 {
	var acc int64
	for _, x := range items {
		acc = addDefectXor(acc, subDefectXor(mulDefect(x.Qty, x.Price), x.Discount))
	}
	return acc
}

// AccountingOption returns None at the first overflow. Each checked result
// is matched as the emitter matches an enum: tag switch, then a type
// assertion for the payload.
func AccountingOption(items []Item) efOption[int64] {
	var acc int64
	for _, x := range items {
		m := mulOption(x.Qty, x.Price)
		var product int64
		switch tag := optionTag(m); {
		case tag == 0:
			return efOption[int64](efOptionNone[int64]{})
		case tag == 1:
			product = m.(efOptionSome[int64]).EfFieldValue
		default:
			panic("unreachable non-exhaustive match")
		}
		s := subOption(product, x.Discount)
		var line int64
		switch tag := optionTag(s); {
		case tag == 0:
			return efOption[int64](efOptionNone[int64]{})
		case tag == 1:
			line = s.(efOptionSome[int64]).EfFieldValue
		default:
			panic("unreachable non-exhaustive match")
		}
		a := addOption(acc, line)
		switch tag := optionTag(a); {
		case tag == 0:
			return efOption[int64](efOptionNone[int64]{})
		case tag == 1:
			acc = a.(efOptionSome[int64]).EfFieldValue
		default:
			panic("unreachable non-exhaustive match")
		}
	}
	return efOption[int64](efOptionSome[int64]{EfFieldValue: acc})
}

// AccountingCommaOK is the candidate (int64, bool) lowering.
func AccountingCommaOK(items []Item) (int64, bool) {
	var acc int64
	for _, x := range items {
		product, ok := mulOK(x.Qty, x.Price)
		if !ok {
			return 0, false
		}
		line, ok := subOK(product, x.Discount)
		if !ok {
			return 0, false
		}
		acc, ok = addOK(acc, line)
		if !ok {
			return 0, false
		}
	}
	return acc, true
}

// ---- kernel 2: hash mix that relies on wrap (the policy comparison) ---------

// FNV-style multiplicative mix over + and * only, the i64 operators Effra
// admits. The offset is the FNV-1a 64-bit basis read as a signed value.
const (
	hashBasis int64 = -3750763034362895579
	hashPrime int64 = 1099511628211
)

func HashWrap(xs []int64) int64 {
	h := hashBasis
	for _, x := range xs {
		h = h*hashPrime + x
	}
	return h
}

func HashDefect(xs []int64) int64 {
	h := hashBasis
	for _, x := range xs {
		h = addDefect(mulDefect(h, hashPrime), x)
	}
	return h
}

func HashOption(xs []int64) efOption[int64] {
	h := hashBasis
	for _, x := range xs {
		m := mulOption(h, hashPrime)
		if optionTag(m) == 0 {
			return efOption[int64](efOptionNone[int64]{})
		}
		a := addOption(m.(efOptionSome[int64]).EfFieldValue, x)
		if optionTag(a) == 0 {
			return efOption[int64](efOptionNone[int64]{})
		}
		h = a.(efOptionSome[int64]).EfFieldValue
	}
	return efOption[int64](efOptionSome[int64]{EfFieldValue: h})
}

func HashCommaOK(xs []int64) (int64, bool) {
	h := hashBasis
	for _, x := range xs {
		m, ok := mulOK(h, hashPrime)
		if !ok {
			return 0, false
		}
		h, ok = addOK(m, x)
		if !ok {
			return 0, false
		}
	}
	return h, true
}
