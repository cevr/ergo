package lower

// IR builder: a for over a std view Seq is the plain loop it wraps
// (SEQ-COST). See ir_stmt.go's RangeStmt case.
//
// Three std functions are views: their Seq is one plain loop over their
// argument that yields each element and stops when yield says so.
//
//	slices.Values(xs)   for x in xs { if !yield(x) { return } }
//	maps.Values(m)      for v in m { if !yield(v) { return } }
//	maps.Keys(m)        for k, _ in m { if !yield(k) { return } }
//
// So `for v in slices.Values(xs) { body }` is `for v in xs { body }`: the
// yield inlined into the loop's body, where a break is the yield's false
// and a return leaves the caller as Go's range-over-func returns. The
// argument is evaluated once, before the loop, as the call evaluated it;
// the Seq captured that value, and the plain loop ranges over the same
// value (a Map the body writes is the plain loop's case, which its own
// lowering keeps). The view's poll at the Seq's entry and its poll per
// element become the loop's back-edge poll (loopBody), so interruption is
// still seen once per element.
//
// Without the view, a Seq loop has no IR form and its whole function keeps
// its source body: the Seq is a closure, called once per element through
// Go's range-over-func with a second closure for the yield (measured:
// 16.04 instructions per element against the plain loop's 7.01).
//
// The reference is seqViewLowering "seq" (a test, or a build with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.seqViewLowering=seq):
// a for over a view Seq has no IR form, as before.
//
// Prior art: Go inlines a range-over-func's iterator and its yield when
// both are small (cmd/compile's rangefunc rewrite plus inlining), so
// `for v := range slices.Values(xs)` costs a plain range there when the
// inliner reaches it. Rust's `iter()` adapters and Kotlin's inline
// `forEach` compile to the plain loop. Gleam's and Elixir's iterators
// (Stream) keep a closure call per element at run time.

import "ergo.local/prototype/internal/sketch/syntax"

var seqViewLowering string

// seqView is the plain loop a for over a std view Seq wraps: the
// argument it ranges over, and whether the Seq yields the map's keys
// (maps.Keys) rather than the elements or values. ok is false for any
// other Seq.
func (b *irBuilder) seqView(x syntax.Expr) (arg syntax.Expr, keys, ok bool) {
	if seqViewLowering == "seq" {
		return nil, false, false
	}
	call, isCall := unparen(x).(*syntax.CallExpr)
	if !isCall {
		return nil, false, false
	}
	c := b.l.info.Calls[call]
	if c == nil || c.Func == nil {
		return nil, false, false
	}
	// The paths name std's packages alone: no module path starts with a
	// std package's (the checker refuses it), so a user's "slices" is
	// never this one.
	f := c.Func
	switch {
	case f.Pkg.Path == "slices" && f.Name == "Values":
		return call.Args[0], false, true
	case f.Pkg.Path == "maps" && f.Name == "Values":
		return call.Args[0], false, true
	case f.Pkg.Path == "maps" && f.Name == "Keys":
		return call.Args[0], true, true
	}
	return nil, false, false
}
