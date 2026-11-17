package lower

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"sync/atomic"
)

// stdGo8Cases are NP4f-8's moved functions: atomic's Int64 and Bool, Ergo
// records over Go's sync/atomic values by address, against Go's own
// sync/atomic run on the same steps. The steps go through a copy of each
// handle, so a handle that copied its cell instead of sharing it differs.
// Edges are 0, ±1 and the ends of int64, where Add wraps.
func stdGo8Cases(r *rand.Rand, n int) []bodyCase {
	type steps struct {
		a, b int64
		x    bool
	}
	edges := []steps{{0, 0, false}, {0, 0, true}, {1, -1, false}, {-1, 1, true}, {5, 5, false},
		{math.MaxInt64, 1, true}, {math.MinInt64, -1, false}, {math.MaxInt64, math.MaxInt64, true}, {math.MinInt64, math.MinInt64, false}}
	gen := func(r *rand.Rand) steps {
		a := int64(r.Uint64()) >> r.UintN(64)
		b := a
		if r.IntN(4) != 0 {
			b = int64(r.Uint64()) >> r.UintN(64)
		}
		return steps{a, b, r.IntN(2) == 1}
	}
	lit := func(v steps) string {
		return strconv.FormatInt(v.a, 10) + ", " + strconv.FormatInt(v.b, 10) + ", " + strconv.FormatBool(v.x)
	}
	ref := func(v steps) string {
		c := new(atomic.Int64)
		c.Store(v.a)
		alias := c
		sum := alias.Add(v.b)
		old := c.Swap(v.b)
		hit := c.CompareAndSwap(v.b, v.a)
		miss := c.CompareAndSwap(v.b, v.a)
		f := new(atomic.Bool)
		f.Store(v.x)
		g := f
		was := g.Swap(!v.x)
		fhit := f.CompareAndSwap(!v.x, v.x)
		fmiss := f.CompareAndSwap(!v.x, v.x)
		return fmt.Sprint(sum, old, hit, miss, c.Load(), was, fhit, fmiss, f.Load())
	}
	c := bodyRows("atomic.Int64 and Bool", []string{"atomic"}, "a int64, b int64, x bool", "atomicSteps(a, b, x)", edges, n, r, gen, lit, ref)
	c.decls = `func atomicSteps(a int64, b int64, x bool) string {
	let c = atomic.NewInt64(a)
	let alias = c
	let sum = alias.Add(b)
	let old = c.Swap(b)
	let hit = c.CompareAndSwap(b, a)
	let miss = c.CompareAndSwap(b, a)
	let f = atomic.NewBool(x)
	let g = f
	let was = g.Swap(!x)
	let fhit = f.CompareAndSwap(!x, x)
	let fmiss = f.CompareAndSwap(!x, x)
	"\(sum) \(old) \(hit) \(miss) \(c.Load()) \(was) \(fhit) \(fmiss) \(f.Load())"
}`
	return []bodyCase{c}
}
