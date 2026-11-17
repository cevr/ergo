package lower

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// stdGo13Cases are NP4f-13's moved functions: slices.SortFunc and
// SortStableFunc, Go's own through import go (GB-CALLBACK-2), against Go's
// on a clone. Each case sorts a slice the caller reads again (it must be
// left as it was) and a fresh one that is dead after the call (sorted in
// place), so a sort that wrote the caller's slice, or sorted the wrong one,
// differs. SortFunc orders descending; SortStableFunc orders by x&3 only, so
// equal keys show whether their order in xs is kept.
func stdGo13Cases(r *rand.Rand, n int) []bodyCase {
	ints := func(xs []int) string {
		parts := make([]string, len(xs))
		for i, x := range xs {
			parts[i] = strconv.Itoa(x)
		}
		return strings.Join(parts, " ")
	}
	edges := [][]int{{}, {1}, {2, 1}, {1, 1, 1}, {3, -1, 2, math.MinInt, math.MaxInt, 0}, {4, 8, 1, 5, 0, 9, 12}}
	// Past 12 elements Go's SortFunc leaves insertion sort, which is
	// stable, so only a long slice of few keys tells a stable sort from
	// an unstable one.
	long := make([]int, 64)
	for i := range long {
		long[i] = (i*37 + 11) % 64
	}
	edges = append(edges, long)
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
	desc := func(a, b int) int {
		switch {
		case a < b:
			return 1
		case a > b:
			return -1
		}
		return 0
	}
	key := func(a, b int) int { return (a & 3) - (b & 3) }
	ref := func(sort func([]int, func(a, b int) int), cmp func(a, b int) int) func([]int) string {
		return func(xs []int) string {
			s := slices.Clone(xs)
			sort(s, cmp)
			return ints(s) + " | " + ints(xs) + " | " + ints(s)
		}
	}
	decls := `func np13Ints(xs []int) string {
	let mut out = ""
	for i, x in xs {
		if i > 0 {
			out = out + " "
		}
		out = out + "\(x)"
	}
	out
}

func np13Fresh(xs []int) []int {
	let mut out = []int{}
	for _, x in xs {
		out = out.Append(x)
	}
	out
}

func np13Desc(a int, b int) int {
	if a < b {
		return 1
	}
	if a > b {
		return -1
	}
	0
}

func np13Key(a int, b int) int { (a & 3) - (b & 3) }

func np13SortFunc(xs []int) string {
	let kept = slices.SortFunc(xs, np13Desc)
	"\(np13Ints(kept)) | \(np13Ints(xs)) | \(np13Ints(slices.SortFunc(np13Fresh(xs), np13Desc)))"
}

func np13SortStableFunc(xs []int) string {
	let kept = slices.SortStableFunc(xs, np13Key)
	"\(np13Ints(kept)) | \(np13Ints(xs)) | \(np13Ints(slices.SortStableFunc(np13Fresh(xs), np13Key)))"
}`
	f := bodyRows("slices.SortFunc", []string{"slices"}, "xs []int", "np13SortFunc(xs)", edges, n, r, gen, lit, ref(slices.SortFunc[[]int, int], desc))
	f.decls = decls
	s := bodyRows("slices.SortStableFunc", []string{"slices"}, "xs []int", "np13SortStableFunc(xs)", edges, n, r, gen, lit, ref(slices.SortStableFunc[[]int, int], key))
	return []bodyCase{f, s}
}
