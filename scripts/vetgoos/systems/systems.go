// Package systems classifies every GOOS the Go toolchain lists, for
// scripts/vetgoos and the gate's hermetic check: one list, so a file that
// some vetted system builds (a `_other.go` fallback) is also type-checked
// by the hermetic rule, which refuses a file built in none of its
// configurations (scripts/gate, hermeticBuilds).
package systems

// Vetted are the systems the runtime runs on, whose whole module vets.
var Vetted = []string{"darwin", "dragonfly", "freebsd", "linux", "netbsd", "openbsd"}

// Unsupported are the systems the runtime refuses by its build tag.
var Unsupported = []string{"aix", "illumos", "js", "plan9", "solaris", "wasip1", "windows"}

// ExternalOnly are the systems Go links only with cgo.
var ExternalOnly = []string{"android", "ios"}
