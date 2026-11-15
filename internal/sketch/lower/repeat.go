package lower

import (
	"strconv"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Repeat of a constant length (wf10 OWN1 PA3; examples/mdhtml's
// processEmphasis, `let mut a = slices.Repeat([]int{bottom}, 12)`, 11% of
// mdhtml's allocated objects against the hand control's `var
// openersBottom [12]int`). A call slices.Repeat(lit, n) whose first
// operand is a slice literal of m elements and whose count is a constant
// (a literal, a constant expression, or a package let lowered as a Go
// constant: PA4) makes its result in the caller, with Go's make of the constant
// length m*n, and fills it with v1.SlicesFill:
//
//	ergo.SlicesFill[int](make([]int, 12), []int{bottom})
//
// Go's escape analysis keeps a make of constant length on the caller's
// stack when the slice does not escape (and moves it to the heap when it
// does, or past its stack limit), so the call allocates nothing where
// the hand control's array does not, and as much as SlicesRepeat
// elsewhere. The value is the same: n copies of the literal's elements in
// a new array, evaluated in the same order (the elements, then the
// count, which is a literal).
//
// The reference is repeatLowering "call", every Repeat a call of
// v1.SlicesRepeat: set by a test, or by a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.repeatLowering=call.
// TestValueRuleAgrees holds the filled form to a model of Go's
// slices.Repeat on seeded literals and counts, written into after (its
// paths "repeat literal" and "repeat binding"), and TestValueRuleElides
// holds a site to the form.
//
// Prior art: Go itself stack-allocates `make([]T, const)` that does not
// escape; OCaml's flambda and GHC unbox small known-size arrays only
// through their own escape analyses; ReScript lowers Belt.Array.make to
// JavaScript's Array, always on the heap; Gleam and Elixir lists are heap
// cells on the BEAM, which has no stack-allocated aggregate.
var repeatLowering string

// repeatFillLimit is the most elements a filled Repeat makes: past it the
// call stays SlicesRepeat (Go would put the make on the heap anyway).
const repeatFillLimit = 1 << 16

// repeatFill reports the Go text of the call x of slices.Repeat with the
// operands args in its filled form, or false.
func (fc *funcCtx) repeatFill(x *syntax.CallExpr, args []syntax.Expr) (string, bool) {
	if repeatLowering == "call" || len(args) != 2 {
		return "", false
	}
	lit, ok := unparen(args[0]).(*syntax.CompositeLit)
	if !ok || lit.Base != nil || len(lit.Elts) == 0 {
		return "", false
	}
	for _, e := range lit.Elts {
		if _, kv := e.(*syntax.KeyValueExpr); kv {
			return "", false
		}
	}
	// The count is a constant: a literal, a constant expression, or a
	// package let lowered as a Go constant (constOf, bounds.go), so it
	// has no effect to order and the make's length is known here.
	n, ok := fc.constOf(args[1])
	if !ok || n < 0 || n*int64(len(lit.Elts)) > repeatFillLimit {
		return "", false
	}
	s, ok := underEqual(fc.typeOf(x)).(*check.Slice)
	if !ok {
		return "", false
	}
	elem := fc.goType(s.Elem)
	vals := fc.callArgs(args[:1], x)
	size := strconv.FormatInt(n*int64(len(lit.Elts)), 10)
	fc.l.stats.RepeatFills++
	return fc.l.rt() + ".SlicesFill[" + elem + "](make([]" + elem + ", " + size + "), " + vals[0] + ")", true
}
