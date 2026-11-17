package rand

import (
	"math/rand/v2"
	"testing"

	"ergo.local/prototype/runtime/rt"
)

// Benchmarks of std rand against hand-written Go (std-align S2c; plan
// section 4, Benchmark). The ergo side is the shape of the Go the lowering
// emits for Random.IntN(n) bound to rand.NewHost(): benchRandom is the
// program's Random interface, and benchHostRandom the operations
// conversion of Host. A seeded PCG is Ergo code; benchmarks/reffuse counts
// its draws against Go's PCG and the no-lock floor.

type benchRandom interface{ IntN(t *rt.Task, n int) int }

type benchRandHost struct{}

func (benchRandHost) IntN(env *benchEnv, n int) int {
	env.task.Check()
	return RandHostIntN(n)
}

type benchHostRandom struct{ v benchRandHost }

func (a *benchHostRandom) IntN(t *rt.Task, n int) int { return a.v.IntN(&benchEnv{task: t}, n) }

// benchRandSink keeps each draw alive; an int, so no draw is boxed.
var benchRandSink int

// BenchmarkRandIntN: IntN(1000) through NewHost against Go's global
// rand.IntN.
func BenchmarkRandIntN(b *testing.B) {
	task := rt.Root("bench")
	var host benchRandom = &benchHostRandom{}
	b.Run("ergo-host", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchRandSink = host.IntN(task, 1000)
		}
	})
	b.Run("go-global", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			benchRandSink = rand.IntN(1000)
		}
	})
}

// benchEnv stands for a lowered program's environment in the benchmarks.
type benchEnv struct{ task *rt.Task }
