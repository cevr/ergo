package v1

import "strconv"

// A slice expression's bounds are checked against the slice's length
// (types.md, Slices; check/call.go: "a slice's capacity is not part of the
// language"). Go checks a slice's high and max bounds against its
// capacity, so xs[0:2] then r[0:4] would read xs's elements past r's
// length: the lowering passes an explicit high or max bound of a slice
// through SliceBound, with the slice's length, unless a fact proves it in
// range. A missing high bound is the length already, and an array's
// length is its capacity.

// SliceBound is i, a slice expression's high or max bound, checked against
// n, the sliced slice's length: past it, the defect Go raises for a string
// sliced past its length. A negative i is left to Go's own check. A
// lowering helper, as StringAt is: no Ergo declaration binds it, so it
// states no waiting policy.
func SliceBound(i, n int) int {
	if i > n {
		panicSliceBound(i, n)
	}
	return i
}

// panicSliceBound is out of line, so SliceBound inlines as a compare and a
// branch.
//
//go:noinline
func panicSliceBound(i, n int) {
	panic(sliceBoundError{i, n})
}

// sliceBoundError is a runtime error (runtime.Error), as Go's own bounds
// errors are: a defect whose text is Go's for s[:i] of a string of length
// n.
type sliceBoundError struct{ i, n int }

func (e sliceBoundError) Error() string {
	return "runtime error: slice bounds out of range [:" + strconv.Itoa(e.i) + "] with length " + strconv.Itoa(e.n)
}

// RuntimeError marks e a runtime.Error.
func (sliceBoundError) RuntimeError() {}

// Storage is the first n slots of xs's array, past its length up to its
// capacity: a test's view of the storage a body left past a result, which
// the language does not show (above). No std declaration binds it; a test
// program of a trusted module binds it with extern go (lower's
// TestStdMatchesGo, FILTER-OWN's rows: no slot past slices.Filter's result
// holds an element it dropped). Past the capacity it is Go's defect.
//
//ergo:wait none
func Storage[T any](xs []T, n int) []T { return xs[:n:n] }
