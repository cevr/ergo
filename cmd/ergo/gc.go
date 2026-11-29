package main

import (
	"os"
	"runtime/debug"
)

// compilerGCPercent is the collector's target for the compiler's own heap
// when GOGC is unset (CHK1b). A command is short and its live heap is
// small (a check of an example holds about 15 MB), so the default target
// of 100 spends a quarter of a check's CPU in the collector; 400 trades a
// larger peak heap for it, as Go's own compiler raises its GC target.
// Receipt: docs/receipts/check-speed.md (CPU and peak memory on every
// example target). The programs ergo starts keep their own environment.
const compilerGCPercent = 400

// compilerMemoryLimit is the soft limit of the compiler's own memory when
// GOMEMLIMIT is unset (BUILD-MEMORY). The target of 400 holds a heap of
// five times the live one: a build of a compiler-sized program
// (compiler/cmd/nativeagree) keeps about 300 MB live through lowering, so
// its heap grew past 1.5 GB and over the 2 GiB data limit of a program a
// test starts. The limit caps the heap of such a build where the target
// would not, and leaves a small program's (an example's) unchanged: its
// heap never reaches the limit. Go's own compiler keeps its GC target and
// is bounded the same way by GOMEMLIMIT.
const compilerMemoryLimit = 640 << 20

// tuneGC sets the compiler's GC target unless the environment sets GOGC,
// and its soft memory limit unless the environment sets GOMEMLIMIT: the
// lesser of compilerMemoryLimit and half the process's data limit.
func tuneGC() {
	if _, set := os.LookupEnv("GOGC"); !set {
		debug.SetGCPercent(compilerGCPercent)
	}
	if _, set := os.LookupEnv("GOMEMLIMIT"); !set {
		debug.SetMemoryLimit(memoryLimit())
	}
}

// memoryLimit is the compiler's soft memory limit: compilerMemoryLimit,
// or half the data limit (RLIMIT_DATA) when that is less.
func memoryLimit() int64 {
	limit := int64(compilerMemoryLimit)
	if data, ok := dataLimit(); ok && int64(data/2) < limit {
		limit = int64(data / 2)
	}
	return limit
}
