package rt

import _ "unsafe" // go:linkname

// runtimeRand is the Go runtime's own random source, the one that seeds
// Go's maps (runtime.rand: a per-M ChaCha8 state seeded from the host's
// entropy at start). The runtime pushes it under its own name (//go:linkname
// rand in runtime/rand.go, "used via linkname from other packages"), so
// the pull below needs no -checklinkname flag. math/rand/v2's top-level
// functions read the same source, but importing it links its package into
// every program (internal/sizes fact "^math/rand"); hash/maphash's
// MakeSeed reads it too, at two more packages (HELLO-SIZE, measured).
//
//go:linkname runtimeRand runtime.rand
func runtimeRand() uint64

// Seed is a word from the Go runtime's random source, as unpredictable as
// the seed of a Go map: the seed of a table whose iteration order Ergo
// leaves unspecified (v1's IntMap).
func Seed() uint64 { return runtimeRand() }
