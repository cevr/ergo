package check_test

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// TestBuiltinBindingShapes holds the diagnostics of a Go builtin binding
// (builtin.go): one row per refusal, its text. An accepted binding of each
// builtin is TestBuiltinsAgree's prelude (lower), which runs it.
func TestBuiltinBindingShapes(t *testing.T) {
	for _, row := range []struct{ src, want string }{
		{"extern go append func push[T](xs []T, x [][]T) []T\n", "the extern push binds Go's builtin append, whose shape is func [T](xs []T, x T) []T, or [T](xs []T, ys []T) []T"},
		{"extern go copy func into[T](dst []T, src []T) int\n", "the extern into binds Go's builtin copy, whose shape is func [T](dst *[]T, src []T) int"},
		{"extern go delete func drop[K comparable, V](m Map[K, V], k V) Map[K, V]\n", "the extern drop binds Go's builtin delete, whose shape is func [K comparable, V](m Map[K, V], k K) Map[K, V]"},
		{"extern go min func least(a bool, b bool) bool\n", "the extern least binds Go's builtin min, whose shape is func (a T, b T) T, T an ordered basic type"},
		{"extern go len func size[T](xs []T) int fails Stop\n\ntype Stop {}\n", "the extern size binds Go's builtin len, whose shape is func with no fails or needs row"},
		{"extern go print func say(s string)\n", "an extern target is an import path, a dot and a function name, or a Go builtin"},
		{"extern go len let Size int\n", "a Go builtin is bound by a func"},
	} {
		_, diags := check.CheckSource(row.src)
		found := false
		for _, d := range diags {
			found = found || strings.Contains(d.Message, row.want)
		}
		if !found {
			t.Errorf("%q: want a diagnostic containing %q, got %v", row.src, row.want, diags)
		}
	}
}

// TestIntBitsSignature holds the diagnostic of an "ergo:builtin intbits"
// function whose signature is no same-width sign change (types.md,
// Conversions 6): one row per way to miss it. An accepted one in a
// package other than std is nb2's oracle program convkeep, which every
// route runs. It kills intbits-accepts-same-sign and
// intbits-accepts-other-width (testdata/mutants.json).
func TestIntBitsSignature(t *testing.T) {
	const want = "ergo:builtin intbits declares a same-width sign change"
	for _, sig := range []string{
		"func f(x int32) int32 { x }",
		"func f(x int32) uint16 { uint16(x & 0xffff) }",
		"func f(x uint) uint64 { uint64(x) }",
		"func f(x int32, y int32) uint32 { uint32(x & y & 0x7fffffff) }",
		"func f(x float64) uint64 { uint64(x) }",
	} {
		src := "// f is a sign change.\n//\n// ergo:builtin intbits\n" + sig + "\n"
		_, diags := check.CheckSource(src)
		found := false
		for _, d := range diags {
			found = found || strings.Contains(d.Message, want)
		}
		if !found {
			t.Errorf("%q: want a diagnostic containing %q, got %v", sig, want, diags)
		}
	}
}
