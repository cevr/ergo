package gofacts

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
)

// Reads rows of Go's generic slices functions (GB-READS-GENERIC). Go
// prints a generic function's escape verdict per instance shape, not per
// declaration, so ergo bind derives no fact for one (LAWFFI risk 3) and
// the value rule copied a live slice before each call: the GB-CALLBACK
// count probe paid two allocations a call for MinFunc and IndexFunc. Each
// function is one body for every element type; it only indexes or ranges
// over the slice and hands an element by value to a comparison or to its
// callback. A callback could still reach the slice: the lowering skips the
// copy only for a callback that is pure and does not escape (lower
// gofacts.go, callReadsWhy), and each guard passes a pure one.
const genericReason = "a generic function, one body for every element type (Go prints no verdict for its declaration): "

// genericRows are the rows, one per slice parameter.
var genericRows = []Row{
	{Target: "slices.Index", Fact: "reads", Param: "s", Reason: genericReason + "it ranges over s and compares each element with v", Source: "3e3651dffe70", CallInts: func(r *rand.Rand, p []int) { _ = slices.Index(p, smallInt(r)) }},
	{Target: "slices.IndexFunc", Fact: "reads", Param: "s", Reason: genericReason + "it ranges over s and passes each element to f by value", Source: "c3f7ac4748e4", CallInts: func(r *rand.Rand, p []int) {
		k := smallInt(r)
		_ = slices.IndexFunc(p, func(x int) bool { return x == k })
	}},
	{Target: "slices.Contains", Fact: "reads", Param: "s", Reason: genericReason + "it is Index(s, v) >= 0", Source: "9903a9467c71", CallInts: func(r *rand.Rand, p []int) { _ = slices.Contains(p, smallInt(r)) }},
	{Target: "slices.ContainsFunc", Fact: "reads", Param: "s", Reason: genericReason + "it is IndexFunc(s, f) >= 0", Source: "d8ba1dbbf770", CallInts: func(r *rand.Rand, p []int) {
		k := smallInt(r)
		_ = slices.ContainsFunc(p, func(x int) bool { return x > k })
	}},
	{Target: "slices.Equal", Fact: "reads", Param: "s1", Reason: genericReason + "it compares the lengths, then ranges over s1 and compares each element with s2[i]", Source: "82e9e1076fc1", CallInts: func(r *rand.Rand, p []int) { _ = slices.Equal(p, near(r, p)) }},
	{Target: "slices.Equal", Fact: "reads", Param: "s2", Reason: genericReason + "it compares the lengths, then ranges over s1 and compares each element with s2[i]", Source: "82e9e1076fc1", CallInts: func(r *rand.Rand, p []int) { _ = slices.Equal(near(r, p), p) }},
	{Target: "slices.EqualFunc", Fact: "reads", Param: "s1", Reason: genericReason + "it compares the lengths, then ranges over s1 and passes each element and s2[i] to eq by value", Source: "9807eb7a3b63", CallInts: func(r *rand.Rand, p []int) {
		_ = slices.EqualFunc(p, near(r, p), func(a, b int) bool { return a == b })
	}},
	{Target: "slices.EqualFunc", Fact: "reads", Param: "s2", Reason: genericReason + "it compares the lengths, then ranges over s1 and passes each element and s2[i] to eq by value", Source: "9807eb7a3b63", CallInts: func(r *rand.Rand, p []int) {
		_ = slices.EqualFunc(near(r, p), p, func(a, b int) bool { return a == b })
	}},
	{Target: "slices.Compare", Fact: "reads", Param: "s1", Reason: genericReason + "it ranges over s1, reads s2[i] and compares the two with cmp.Compare", Source: "088d8bb86674", CallInts: func(r *rand.Rand, p []int) { _ = slices.Compare(p, near(r, p)) }},
	{Target: "slices.Compare", Fact: "reads", Param: "s2", Reason: genericReason + "it ranges over s1, reads s2[i] and compares the two with cmp.Compare", Source: "088d8bb86674", CallInts: func(r *rand.Rand, p []int) { _ = slices.Compare(near(r, p), p) }},
	{Target: "slices.CompareFunc", Fact: "reads", Param: "s1", Reason: genericReason + "it ranges over s1, reads s2[i] and passes the two to cmp by value", Source: "2b5b9069e010", CallInts: func(r *rand.Rand, p []int) { _ = slices.CompareFunc(p, near(r, p), cmp.Compare[int]) }},
	{Target: "slices.CompareFunc", Fact: "reads", Param: "s2", Reason: genericReason + "it ranges over s1, reads s2[i] and passes the two to cmp by value", Source: "2b5b9069e010", CallInts: func(r *rand.Rand, p []int) { _ = slices.CompareFunc(near(r, p), p, cmp.Compare[int]) }},
	{Target: "slices.BinarySearch", Fact: "reads", Param: "x", Reason: genericReason + "a binary search that reads x[h] and compares it with target", Source: "01bf0ad43f94", CallInts: func(r *rand.Rand, p []int) { _, _ = slices.BinarySearch(p, smallInt(r)) }},
	{Target: "slices.BinarySearchFunc", Fact: "reads", Param: "x", Reason: genericReason + "a binary search that passes x[h] and target to cmp by value", Source: "bb3a8fb4da9e", CallInts: func(r *rand.Rand, p []int) { _, _ = slices.BinarySearchFunc(p, smallInt(r), cmp.Compare[int]) }},
	{Target: "slices.IsSorted", Fact: "reads", Param: "x", Reason: genericReason + "it ranges over x and compares x[i] with x[i-1]", Source: "de33d7b6619e", CallInts: func(_ *rand.Rand, p []int) { _ = slices.IsSorted(p) }},
	{Target: "slices.IsSortedFunc", Fact: "reads", Param: "x", Reason: genericReason + "it ranges over x and passes x[i] and x[i-1] to cmp by value", Source: "10ecf7f682aa", CallInts: func(_ *rand.Rand, p []int) { _ = slices.IsSortedFunc(p, cmp.Compare[int]) }},
	{Target: "slices.Min", Fact: "reads", Param: "x", Reason: genericReason + "it panics on an empty x, else ranges over x[1:] keeping the least element by value", Source: "17b8144c5179", CallInts: func(_ *rand.Rand, p []int) { nonEmpty(p, func() { _ = slices.Min(p) }) }},
	{Target: "slices.MinFunc", Fact: "reads", Param: "x", Reason: genericReason + "it panics on an empty x, else ranges over x[1:] passing each element and the least so far to cmp by value", Source: "48edab5b4c2d", CallInts: func(r *rand.Rand, p []int) {
		k := smallInt(r)
		nonEmpty(p, func() { _ = slices.MinFunc(p, func(a, b int) int { return (a+k)%17 - (b+k)%17 }) })
	}},
	{Target: "slices.Max", Fact: "reads", Param: "x", Reason: genericReason + "it panics on an empty x, else ranges over x[1:] keeping the greatest element by value", Source: "f79e8921fd44", CallInts: func(_ *rand.Rand, p []int) { nonEmpty(p, func() { _ = slices.Max(p) }) }},
	{Target: "slices.MaxFunc", Fact: "reads", Param: "x", Reason: genericReason + "it panics on an empty x, else ranges over x[1:] passing each element and the greatest so far to cmp by value", Source: "e043056094ac", CallInts: func(_ *rand.Rand, p []int) { nonEmpty(p, func() { _ = slices.MaxFunc(p, cmp.Compare[int]) }) }},
}

// smallInt is a drawn element or target of a generic row's guard, from a
// small range so a search finds it and slices have equal runs.
func smallInt(r *rand.Rand) int { return r.IntN(9) - 4 }

// near is a second operand for p: a copy of p, then one element changed
// or one dropped or added, so a compare runs to a drawn depth.
func near(r *rand.Rand, p []int) []int {
	q := slices.Clone(p)
	switch r.IntN(4) {
	case 0:
	case 1:
		if len(q) > 0 {
			q[r.IntN(len(q))] = smallInt(r)
		}
	case 2:
		if len(q) > 0 {
			q = q[:len(q)-1]
		}
	default:
		q = append(q, smallInt(r))
	}
	return q
}

// nonEmpty runs call unless p is empty, where Go's Min and Max panic.
func nonEmpty(p []int, call func()) {
	if len(p) > 0 {
		call()
	}
}

// intsGuard is the guard of a reads row of a generic function, run at
// []int: each length of guardLengths, then GuardCases drawn ones, half of
// them sorted (for the binary searches), and the guard fails at the first
// call that left the slice changed.
func (r Row) intsGuard(seed uint64) error {
	rng := rand.New(rand.NewPCG(seed, 0x9e5))
	for i := range len(guardLengths) + GuardCases {
		size := rng.IntN(1 << uint(rng.IntN(13)+1))
		if i < len(guardLengths) {
			size = guardLengths[i]
		}
		p := make([]int, size)
		for j := range p {
			p[j] = smallInt(rng)
		}
		if i%2 == 1 {
			slices.Sort(p)
		}
		held := slices.Clone(p)
		r.CallInts(rng, p)
		if !slices.Equal(held, p) {
			return fmt.Errorf("%s wrote %s at case %d (length %d, seed %d)", r.Target, r.Param, i, size, seed)
		}
	}
	return nil
}
