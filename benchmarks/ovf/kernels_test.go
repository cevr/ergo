package ovf

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"sync"
	"testing"
)

// Shared with js/kernels.mjs: the runner compares the two targets' outputs.
const (
	accountingItems = 1024
	accountingSeed  = 108
	hashItems       = 1024
	hashSeed        = 81
)

var (
	sinkInt  int64
	sinkOK   bool
	sinkOpt  efOption[int64]
	inputsMu sync.Once
	items    []Item
	agreed   int64
	agreeErr error
)

func optionValue(o efOption[int64]) (int64, bool) {
	if s, ok := o.(efOptionSome[int64]); ok {
		return s.EfFieldValue, true
	}
	return 0, false
}

// agreement computes every accounting variant once and fails unless all
// return the same value. Benchmarks call it before their timer starts.
func agreement() (int64, error) {
	inputsMu.Do(func() {
		items = NewItems(accountingItems, accountingSeed)
		want := AccountingWrap(items)
		got := map[string]int64{
			"defect":     AccountingDefect(items),
			"defect-div": AccountingDefectDiv(items),
			"defect-xor": AccountingDefectXor(items),
		}
		if v, ok := optionValue(AccountingOption(items)); ok {
			got["option"] = v
		} else {
			agreeErr = fmt.Errorf("option variant returned None on non-overflowing input")
			return
		}
		if v, ok := AccountingCommaOK(items); ok {
			got["commaok"] = v
		} else {
			agreeErr = fmt.Errorf("commaok variant returned !ok on non-overflowing input")
			return
		}
		for name, v := range got {
			if v != want {
				agreeErr = fmt.Errorf("variant %s = %d, wrap = %d", name, v, want)
				return
			}
		}
		agreed = want
	})
	return agreed, agreeErr
}

func emit(t *testing.T, kind string, value any) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"kind": kind, "value": value})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("OVF_JSON %s", data)
}

func TestAccountingAgreement(t *testing.T) {
	total, err := agreement()
	if err != nil {
		t.Fatal(err)
	}
	// The input must stay far from the boundary, or the agreement is luck.
	if total <= 0 || total > math.MaxInt64/1024 {
		t.Fatalf("accounting total %d is not well inside the i64 range", total)
	}
	emit(t, "accounting-total", fmt.Sprint(total))
}

type outcome struct {
	Kind  string `json:"kind"` // value, panic, none
	Value string `json:"value,omitempty"`
}

func catch(f func() int64) (o outcome) {
	defer func() {
		if r := recover(); r != nil {
			o = outcome{Kind: "panic", Value: fmt.Sprint(r)}
		}
	}()
	return outcome{Kind: "value", Value: fmt.Sprint(f())}
}

func fromOption(o efOption[int64]) outcome {
	if v, ok := optionValue(o); ok {
		return outcome{Kind: "value", Value: fmt.Sprint(v)}
	}
	return outcome{Kind: "none"}
}

func fromOK(v int64, ok bool) outcome {
	if ok {
		return outcome{Kind: "value", Value: fmt.Sprint(v)}
	}
	return outcome{Kind: "none"}
}

func exact(op string, a, b int64) *big.Int {
	x, y := big.NewInt(a), big.NewInt(b)
	switch op {
	case "+":
		return x.Add(x, y)
	case "-":
		return x.Sub(x, y)
	default:
		return x.Mul(x, y)
	}
}

func fits(v *big.Int) bool { return v.IsInt64() }

type opVariants struct {
	wrap   func(a, b int64) int64
	defect []func(a, b int64) int64
	option func(a, b int64) efOption[int64]
	ok     func(a, b int64) (int64, bool)
}

var ops = map[string]opVariants{
	"+": {func(a, b int64) int64 { return a + b }, []func(a, b int64) int64{addDefect, addDefectXor}, addOption, addOK},
	"-": {func(a, b int64) int64 { return a - b }, []func(a, b int64) int64{subDefect, subDefectXor}, subOption, subOK},
	"*": {func(a, b int64) int64 { return a * b }, []func(a, b int64) int64{mulDefect, mulDefectDiv}, mulOption, mulOK},
}

// checkPair asserts every variant of one operation against the exact
// result: wrap equals the low 64 bits, defect panics exactly on overflow,
// absence is returned exactly on overflow.
func checkPair(t *testing.T, op string, a, b int64) {
	t.Helper()
	v := ops[op]
	e := exact(op, a, b)
	overflow := !fits(e)
	low := new(big.Int).And(e, new(big.Int).SetUint64(math.MaxUint64)).Uint64()
	if got := v.wrap(a, b); got != int64(low) {
		t.Fatalf("%d %s %d: wrap %d, want %d", a, op, b, got, int64(low))
	}
	for i, d := range v.defect {
		got := catch(func() int64 { return d(a, b) })
		if overflow && got.Kind != "panic" || !overflow && (got.Kind != "value" || got.Value != e.String()) {
			t.Fatalf("%d %s %d: defect[%d] %+v, exact %s", a, op, b, i, got, e)
		}
	}
	if got := fromOption(v.option(a, b)); overflow && got.Kind != "none" || !overflow && got.Value != e.String() {
		t.Fatalf("%d %s %d: option %+v, exact %s", a, op, b, got, e)
	}
	if got := fromOK(v.ok(a, b)); overflow && got.Kind != "none" || !overflow && got.Value != e.String() {
		t.Fatalf("%d %s %d: commaok %+v, exact %s", a, op, b, got, e)
	}
}

// controls is the overflow control table, shared in spirit with the JS
// controls: each row names whether it overflows.
var controls = []struct {
	op   string
	a, b int64
}{
	{"+", math.MaxInt64, 1},
	{"+", math.MaxInt64, 0},
	{"+", math.MinInt64, -1},
	{"-", math.MinInt64, 1},
	{"-", -1, math.MaxInt64},
	{"-", 0, math.MinInt64},
	{"*", math.MaxInt64, 2},
	{"*", math.MinInt64, -1},
	{"*", -1, math.MaxInt64},
	{"*", 1 << 32, 1 << 31},
	{"*", -(1 << 32), 1 << 31},
	{"*", 3037000499, 3037000499},
	{"*", 3037000500, 3037000500},
}

func TestOverflowControl(t *testing.T) {
	type row struct {
		Op       string             `json:"op"`
		A        string             `json:"a"`
		B        string             `json:"b"`
		Overflow bool               `json:"overflow"`
		Variants map[string]outcome `json:"variants"`
	}
	var rows []row
	for _, c := range controls {
		checkPair(t, c.op, c.a, c.b)
		v := ops[c.op]
		rows = append(rows, row{
			Op: c.op, A: fmt.Sprint(c.a), B: fmt.Sprint(c.b),
			Overflow: !fits(exact(c.op, c.a, c.b)),
			Variants: map[string]outcome{
				"wrap":    {Kind: "value", Value: fmt.Sprint(v.wrap(c.a, c.b))},
				"defect":  catch(func() int64 { return v.defect[0](c.a, c.b) }),
				"option":  fromOption(v.option(c.a, c.b)),
				"commaok": fromOK(v.ok(c.a, c.b)),
			},
		})
	}
	emit(t, "overflow-controls", rows)
}

// TestCheckedOperatorsMatchExactArithmetic is the correctness net under the
// benchmark: random pairs biased toward the boundary.
func TestCheckedOperatorsMatchExactArithmetic(t *testing.T) {
	r := rand.New(rand.NewPCG(108, 81))
	edges := []int64{0, 1, -1, 2, -2, math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1, 1 << 31, -(1 << 31), 1 << 32, -(1 << 32), 3037000499, -3037000499, 3037000500, -3037000500}
	pick := func() int64 {
		switch r.IntN(4) {
		case 0:
			return edges[r.IntN(len(edges))]
		case 1:
			return int64(r.Uint64())
		case 2:
			return int64(r.Uint64() >> r.IntN(64))
		default:
			return -int64(r.Uint64() >> r.IntN(64))
		}
	}
	for _, a := range edges {
		for _, b := range edges {
			for op := range ops {
				checkPair(t, op, a, b)
			}
		}
	}
	for range 200_000 {
		a, b := pick(), pick()
		for op := range ops {
			checkPair(t, op, a, b)
		}
	}
}

// TestHashPolicy records what each policy does to code that relies on wrap.
// The hash is excluded from the agreement check: the checking variants are
// expected to fail where wrap returns a value.
func TestHashPolicy(t *testing.T) {
	xs := NewHashInputs(hashItems, hashSeed)
	firstOverflow := -1
	h := hashBasis
	for i, x := range xs {
		if _, overflow := mulOverflows(h, hashPrime); overflow || addOverflows(h*hashPrime, x) {
			firstOverflow = i
			break
		}
		h = h*hashPrime + x
	}
	result := map[string]any{
		"firstOverflowStep": firstOverflow,
		"wrap":              outcome{Kind: "value", Value: fmt.Sprint(HashWrap(xs))},
		"defect":            catch(func() int64 { return HashDefect(xs) }),
		"option":            fromOption(HashOption(xs)),
		"commaok":           fromOK(HashCommaOK(xs)),
	}
	if firstOverflow < 0 {
		t.Fatal("hash control did not overflow; it no longer tests the wrap policy")
	}
	if d := result["defect"].(outcome); d.Kind != "panic" || d.Value != overflowMessage {
		t.Fatalf("defect variant: %+v", d)
	}
	if o := result["option"].(outcome); o.Kind != "none" {
		t.Fatalf("option variant: %+v", o)
	}
	if o := result["commaok"].(outcome); o.Kind != "none" {
		t.Fatalf("commaok variant: %+v", o)
	}
	emit(t, "hash-policy", result)
}

// ---- benchmarks -------------------------------------------------------------

func mustAgree(b *testing.B) {
	b.Helper()
	if _, err := agreement(); err != nil {
		b.Fatalf("variants disagree; no timing recorded: %v", err)
	}
	b.ResetTimer()
}

func BenchmarkAccounting(b *testing.B) {
	b.Run("wrap", func(b *testing.B) {
		mustAgree(b)
		for b.Loop() {
			sinkInt = AccountingWrap(items)
		}
	})
	b.Run("defect", func(b *testing.B) {
		mustAgree(b)
		for b.Loop() {
			sinkInt = AccountingDefect(items)
		}
	})
	b.Run("option", func(b *testing.B) {
		mustAgree(b)
		for b.Loop() {
			sinkOpt = AccountingOption(items)
		}
	})
	b.Run("commaok", func(b *testing.B) {
		mustAgree(b)
		for b.Loop() {
			sinkInt, sinkOK = AccountingCommaOK(items)
		}
	})
	b.Run("defect-xor", func(b *testing.B) {
		mustAgree(b)
		for b.Loop() {
			sinkInt = AccountingDefectXor(items)
		}
	})
	b.Run("defect-div", func(b *testing.B) {
		mustAgree(b)
		for b.Loop() {
			sinkInt = AccountingDefectDiv(items)
		}
	})
}
