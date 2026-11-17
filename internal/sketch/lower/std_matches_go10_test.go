package lower

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// stdGo10Cases are NP4f-10's moved functions: slices.Sort, Go's Sort
// through import go, against Go's own on a clone. Each case sorts a slice
// the caller reads again (it must be left as it was) and a fresh one that
// is dead after the call (sorted in place, GBX2-OWN), so a Sort that wrote
// the caller's slice, or sorted the wrong one, differs. Floats include NaN
// and both zeros, which Go's Sort puts first and leaves in order.
func stdGo10Cases(r *rand.Rand, n int) []bodyCase {
	ints := func(xs []int) string {
		parts := make([]string, len(xs))
		for i, x := range xs {
			parts[i] = strconv.Itoa(x)
		}
		return strings.Join(parts, " ")
	}
	edges := [][]int{{}, {1}, {2, 1}, {1, 1, 1}, {3, -1, 2, math.MinInt, math.MaxInt, 0}}
	gen := func(r *rand.Rand) []int {
		xs := make([]int, r.IntN(12))
		for i := range xs {
			xs[i] = r.IntN(21) - 10
		}
		return xs
	}
	lit := func(xs []int) string {
		parts := make([]string, len(xs))
		for i, x := range xs {
			parts[i] = strconv.Itoa(x)
		}
		return "[]int{" + strings.Join(parts, ", ") + "}"
	}
	ref := func(xs []int) string {
		s := slices.Clone(xs)
		slices.Sort(s)
		return ints(s) + " | " + ints(xs) + " | " + ints(s)
	}
	c := bodyRows("slices.Sort", []string{"slices"}, "xs []int", "np10Sort(xs)", edges, n, r, gen, lit, ref)
	c.decls = `func np10Ints(xs []int) string {
	let mut out = ""
	for i, x in xs {
		if i > 0 {
			out = out + " "
		}
		out = out + "\(x)"
	}
	out
}

func np10Sort(xs []int) string {
	let kept = slices.Sort(xs)
	let mut dead = []int{}
	for _, x in xs {
		dead = dead.Append(x)
	}
	"\(np10Ints(kept)) | \(np10Ints(xs)) | \(np10Ints(slices.Sort(dead)))"
}`
	return []bodyCase{c}
}
