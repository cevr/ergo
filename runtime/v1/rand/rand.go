package rand

import "math/rand/v2"

// The bodies of std rand (docs/spec/stdlib.md, rand; std-align S2c): the
// host's draws. A seeded PCG is std rand's own Ergo code, its state in a
// sync.Ref (LOCK), so it has no body here.

// RandSeedHi is the second word of every seeded PCG: Seeded(seed) is
// rand.NewPCG(seed, RandSeedHi). It is fixed, so one seed names one stream
// in every build, and a Go program reproduces an Ergo stream with it.
const RandSeedHi = 0x45_72_67_6f_52_61_6e_64 // "ErgoRand"

// RandHostUint64 is rand.Host's Uint64: Go's global rand.Uint64.
//
//ergo:host
//ergo:wait none
func RandHostUint64() uint64 { return rand.Uint64() }

// RandHostIntN is rand.Host's IntN: Go's global rand.IntN, which panics
// for an n of zero or less.
//
//ergo:host
//ergo:wait none
func RandHostIntN(n int) int { return rand.IntN(n) }

// RandHostFloat64 is rand.Host's Float64: Go's global rand.Float64.
//
//ergo:host
//ergo:wait none
func RandHostFloat64() float64 { return rand.Float64() }
