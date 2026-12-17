package v1

import (
	"runtime"
	"runtime/debug"
	"strconv"
)

// AllocsPerRun is std testing's AllocCounter.PerRun (MX-P3 F6): the mean
// number of heap allocations of one call of f, over runs calls after one
// warm-up call, as Go's testing.AllocsPerRun counts them: GOMAXPROCS is 1
// while it counts, runtime.ReadMemStats reads the heap's Mallocs before and
// after, and the mean is an integer division, so a call that allocates
// nothing is 0 exactly. It does not import testing, so a test binary holds
// none of its flags. The count is the process's: an allocation of another
// goroutine in the window counts too, as in Go's, so a law over it runs no
// other task while it counts. Only the test's ambient makes the counter
// (std testing.NewAllocCounter). A runs below 1 is a defect.
//
// f takes no task: it runs on the caller's task, in the environment of
// the Ergo call (the lowering's captured environment), so the counter
// adds no adapter or environment copy per call to the count.
//
//ergo:wait none
func AllocsPerRun(runs int, f func()) int {
	if runs < 1 {
		panic("testing.AllocCounter.PerRun: runs " + strconv.Itoa(runs) + " is below 1")
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	f()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	before := ms.Mallocs
	for range runs {
		f()
	}
	runtime.ReadMemStats(&ms)
	return int((ms.Mallocs - before) / uint64(runs))
}

// PaceReading is std pace's reading on the Go route (law
// pace.GiveBackEmptiesTheReading): the heap's allocated bytes, runtime's
// HeapAlloc, which counts what the program dropped until a collection
// frees it. The native body is compiler/nativert's ergo_alloc_reading, the
// free bytes the calling thread's heap holds (docs/spec/stdlib.md, Pacing
// on the native runtime 3).
//
//ergo:wait none
func PaceReading() int64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return int64(ms.HeapAlloc)
}

// PaceGiveBack is std pace's give-back on the Go route: a collection
// (runtime.GC, which returns when the cycle has swept), so what the program
// dropped leaves the reading. The native body is ergo_alloc_give_back,
// which returns the pages of the thread's spare chunks.
//
//ergo:wait none
func PaceGiveBack() {
	runtime.GC()
}

// PaceAtEdgesStart is std pace's NewAtEdges setup on the Go route: the
// collector's percent off and the memory limit set, so under AtEdges only
// edges and the memory limit collect. The native route's row is a no-op:
// the native runtime has no collector to turn off and no limit to set.
//
//ergo:wait none
func PaceAtEdgesStart(limit int64) {
	debug.SetGCPercent(-1)
	debug.SetMemoryLimit(limit)
}
