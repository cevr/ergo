package eval

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestSeededPCGIsGos is the model check of rand.Seeded (LOCK; it was
// runtime/v1's TestSeededRandModel while the stream was a Go body). For
// each seed it evaluates, in process, a generated mix of Uint64, IntN(n)
// and Float64 draws on rand.Seeded(seed) and on a copy of it, each
// asserted equal to the same call on Go's rand.New(rand.NewPCG(seed,
// "ErgoRand")), the reference model, drawn in the same order. The ns
// include powers of two (Go's mask path) and ns near 2^62 and MaxInt,
// where Lemire's reject loop runs often. A failing seed prints the Ergo
// source and the replay command.
//
// Mutants only it kills (testdata/mutants.json): lock-pcg-reject-once,
// lock-native-mul64-swapped.
func TestSeededPCGIsGos(t *testing.T) {
	n := 40
	if testing.Short() {
		n = 10
	}
	first := uint64(0)
	if s := os.Getenv("ERGO_EVAL_PCG_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, n = v, 1
	}
	const largeN = math.MaxInt/2 + 1
	for seed := first; seed < first+uint64(n); seed++ {
		gen := rand.New(rand.NewPCG(seed, 0x4c4f434b))
		model := rand.New(rand.NewPCG(seed, randSeedHi))
		var b strings.Builder
		fmt.Fprintf(&b, "import rand\n\ntest T {\n\tlet p = rand.Seeded(%d)\n\tlet q = p\n", seed)
		for call := range 32 {
			// Every other draw is on the copy: one stream, shared.
			on := "p"
			if call%2 == 1 {
				on = "q"
			}
			switch gen.IntN(3) {
			case 0:
				fmt.Fprintf(&b, "\tassert %s.Uint64() == %d\n", on, model.Uint64())
			case 1:
				var k int
				switch gen.IntN(4) {
				case 0:
					k = 1 + gen.IntN(40)
				case 1:
					k = 1 << gen.IntN(63)
				case 2:
					k = largeN + gen.IntN(1000)
				default:
					k = math.MaxInt - gen.IntN(1000)
				}
				fmt.Fprintf(&b, "\tassert %s.IntN(%d) == %d\n", on, k, model.IntN(k))
			default:
				f := strconv.FormatFloat(model.Float64(), 'f', -1, 64)
				if !strings.Contains(f, ".") {
					f += ".0"
				}
				fmt.Fprintf(&b, "\tassert %s.Float64() == %s\n", on, f)
			}
		}
		b.WriteString("}\n")
		src := b.String()
		if got := runSource(t, src); got != "passed" {
			t.Fatalf("seed %d: the Ergo PCG differs from Go's (%s)\n%s\nreplay: ERGO_EVAL_PCG_SEED=%d go test -run '^TestSeededPCGIsGos$' ./internal/sketch/eval", seed, got, src, seed)
		}
	}
}
