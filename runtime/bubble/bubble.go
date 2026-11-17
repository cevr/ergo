// Package bubble runs an ergo test build inside a testing/synctest bubble,
// so testing.VirtualClock's time is the bubble's: it moves when every
// goroutine of the program is durably blocked (Go's own rule), an
// import-go goroutine and a Go channel wait included, which the domain of
// runtime/rt's auto clock (rt.NewAuto) cannot see. Only the test build
// imports it: it links package testing, which no shipped program carries.
//
// The reference path stays selectable: ERGO_TEST_CLOCK=rt runs the build
// as before, under v1.Main with the rt auto clock. An explored build
// (rt.Exploring) always takes the reference path, since its scheduler
// decides every step itself; so does a program that is already a go test
// binary (testing.Testing), whose bubble would nest.
package bubble

import (
	"flag"
	"os"
	"testing"
	"testing/synctest"

	"ergo.local/prototype/runtime/rt"
	v1 "ergo.local/prototype/runtime/v1"
)

// Env names the variable that selects the clock of a test build: "rt" is
// the reference (runtime/rt's auto clock); anything else, unset included,
// is the bubble.
const Env = "ERGO_TEST_CLOCK"

// Bubbled reports whether a test build started with getenv's variables
// runs its tests in a bubble.
func Bubbled(getenv func(string) string) bool {
	return choose(rt.Exploring, testing.Testing(), getenv(Env))
}

// choose is Bubbled's rule: a bubble unless the build explores, the
// process is a go test binary, or clock selects the reference "rt".
func choose(exploring, goTest bool, clock string) bool {
	return !exploring && !goTest && clock != "rt"
}

// Main is v1.Main for a test build: body runs as the root task, inside a
// synctest bubble unless Bubbled says no. v1.Main exits the process from
// inside the bubble, so package testing prints nothing of its own (no PASS
// line) and the exit status is v1.Main's.
//
// synctest.Test needs a *testing.T, which only testing.MainStart's runner
// makes; testing.Main is its one public entry. Its m.Run parses the
// command line with package flag unless it is parsed, and the test build's
// arguments are its own (a seed, --cached), so the runner sees a flag set
// of its own, parsed empty, and the program's flag.CommandLine comes back
// before body runs.
//
//ergo:host
func Main(body func(*rt.Task) error) {
	if !Bubbled(os.Getenv) {
		v1.Main(body)
		return
	}
	program := flag.CommandLine
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	testing.Init()
	_ = flag.CommandLine.Parse(nil)
	tests := []testing.InternalTest{{Name: "ergo", F: func(t *testing.T) {
		flag.CommandLine = program
		synctest.Test(t, func(*testing.T) {
			v1.VirtualInBubble()
			v1.Main(body)
		})
	}}}
	testing.Main(matchAll, tests, nil, nil)
}

// matchAll matches every test name: the runner holds the one test above.
func matchAll(string, string) (bool, error) { return true, nil }
