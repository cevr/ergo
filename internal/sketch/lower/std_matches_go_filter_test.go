package lower

import (
	"math/rand/v2"
	"strconv"
	"strings"
)

// filterInput is one input of stdGoFilterCases: a slice and the bound its
// elements must stay under.
type filterInput struct {
	xs  []int
	lim int
}

// stdGoFilterCases hold slices.Filter (FILTER-OWN) to a Go filter of a
// copy. Each case filters a slice the caller reads again (copied, then
// filtered) and a fresh one dead after the call (filtered in place), and
// reads the storage past each result up to the input's length: no slot
// there may hold an element Filter dropped (as Go's slices.DeleteFunc
// clears it), so a Filter that leaves its tail as it was differs. A slice
// expression is bounded by the length (SLICE-LEN), so the read past a
// result's length goes through the test-only view v1.Storage, which the
// program binds as a trusted module (trusted); a result with no element
// has none to read.
func stdGoFilterCases(r *rand.Rand, n int) []bodyCase {
	ints := func(xs []int) string {
		parts := make([]string, len(xs))
		for i, x := range xs {
			parts[i] = strconv.Itoa(x)
		}
		return strings.Join(parts, " ")
	}
	edges := []filterInput{{nil, 3}, {[]int{5}, 3}, {[]int{1}, 3}, {[]int{1, 9, 2, 9, 8}, 3}, {[]int{9, 9, 1}, 3}, {[]int{1, 2, 3}, 9}}
	gen := func(r *rand.Rand) filterInput {
		xs := make([]int, r.IntN(12))
		for i := range xs {
			xs[i] = r.IntN(21) - 10
		}
		return filterInput{xs, r.IntN(21) - 10}
	}
	lit := func(in filterInput) string {
		parts := make([]string, len(in.xs))
		for i, x := range in.xs {
			parts[i] = strconv.Itoa(x)
		}
		return "[]int{" + strings.Join(parts, ", ") + "}, " + strconv.Itoa(in.lim)
	}
	ref := func(in filterInput) string {
		var kept []int
		for _, x := range in.xs {
			if x < in.lim {
				kept = append(kept, x)
			}
		}
		return ints(kept) + " | 0 | " + ints(kept) + " | 0 | " + ints(in.xs)
	}
	c := bodyRows("slices.Filter", []string{"slices"}, "xs []int, lim int", "foFilter(xs, lim)", edges, n, r, gen, lit, ref)
	c.trusted = true
	c.decls = `extern go ergo.local/prototype/runtime/v1.Storage func foStorage[T](xs []T, n int) []T

func foInts(xs []int) string {
	let mut out = ""
	for i, x in xs {
		if i > 0 {
			out = out + " "
		}
		out = out + "\(x)"
	}
	out
}

// foDropped counts the slots of r's storage past its length, up to n, that
// hold no element of r (foStorage, the test-only view).
func foDropped(r []int, n int) int {
	if len(r) == 0 {
		return 0
	}
	let all = foStorage(r, n)
	let mut c = 0
	for i in len(r)..n {
		if !slices.Contains(r, all[i]) {
			c = c + 1
		}
	}
	c
}

func foFilter(xs []int, lim int) string {
	let n = len(xs)
	let kept = slices.Filter(xs, func(x int) bool { x < lim })
	let mut dead = []int{}
	for _, x in xs {
		dead = dead.Append(x)
	}
	let fresh = slices.Filter(dead, func(x int) bool { x < lim })
	"\(foInts(kept)) | \(foDropped(kept, n)) | \(foInts(fresh)) | \(foDropped(fresh, n)) | \(foInts(xs))"
}`
	return []bodyCase{c}
}
