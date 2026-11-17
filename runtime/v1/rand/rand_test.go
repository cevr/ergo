package rand

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"ergo.local/prototype/internal/lawledger"
)

// The Go runners of std rand (std-align S2c; docs/spec/stdlib.md, rand).

// largeN bounds the large seeded n of the tests below: 2^62 where int is
// 64 bits, 2^30 where it is 32 (GOARCH=386, where 1<<62 does not fit int
// and the vet step of the gate would fail to type-check this file).
const largeN = math.MaxInt/2 + 1

// TestRandLaws runs the prelude's Random laws over the host's Go bodies:
// IntNInRange for each n in 1..1,000 and 1,000 seeded larger n;
// Float64InUnit 10,000 times. (A seeded PCG is Ergo code; eval's
// TestSeededPCGIsGos holds it to Go's stream, draw for draw.)
func TestRandLaws(t *testing.T) {
	gen := rand.New(rand.NewPCG(5, 6))
	ns := make([]int, 0, 2000)
	for n := 1; n <= 1000; n++ {
		ns = append(ns, n)
	}
	for range 1000 {
		ns = append(ns, 1001+gen.IntN(largeN))
	}
	ns = append(ns, largeN, math.MaxInt)
	intN := `IntNInRange(n int) { if n <= 0 { return true } let x = IntN(n) x >= 0 && x < n }`
	lawledger.Run(t, map[string]lawledger.Law{
		// The prelude's Random laws, on the host provider.
		"prelude Random.IntNInRange": {Statement: intN, Check: func(t *testing.T) {
			for _, n := range ns {
				if x := RandHostIntN(n); x < 0 || x >= n {
					t.Fatalf("Random.IntNInRange on the host: IntN(%d) = %d", n, x)
				}
			}
		}},
		"prelude Random.Float64InUnit": {Statement: `Float64InUnit() { let f = Float64() f >= 0.0 && f < 1.0 }`, Check: func(t *testing.T) {
			for range 10_000 {
				if f := RandHostFloat64(); f < 0 || f >= 1 {
					t.Fatalf("Float64InUnit: host Float64() = %v", f)
				}
			}
		}},
	})
}

// TestRandIntNNotPositiveIsADefect: the host's IntN of zero or less
// panics, as Go's does.
func TestRandIntNNotPositiveIsADefect(t *testing.T) {
	for _, n := range []int{0, -1, math.MinInt} {
		for name, draw := range map[string]func(int) int{"host": RandHostIntN} {
			func() {
				defer func() {
					p := recover()
					if s, ok := p.(string); !ok || !strings.Contains(s, "invalid argument to IntN") {
						t.Errorf("%s IntN(%d): panic %v, want Go's invalid argument to IntN", name, n, p)
					}
				}()
				draw(n)
			}()
		}
	}
}
