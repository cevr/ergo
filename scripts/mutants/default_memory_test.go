package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// TestDefaultMemoryFitsAColdErgoTestOfNativert is the smallest repro of the
// bug of 2026-12-15: under the default -memory of 4GiB, a cold
// `ergo test . -k ^ExecPTYChildFreestandingEchoAndNotFound$` in
// compiler/nativert (peak RSS 4,162,516 KiB) ran out of data in
// lowerIRSplitReaching, so the baseline reported the test red on the
// unmutated tree and left 54 of the package's 123 rows unjudged; the linked
// generator (`go run ./scripts/linked`, the regenerate step of 31 rows of
// compiler/check/expr) failed the same way. Every accept line that ran
// those ledgers without -memory was red whatever the unit did. The test
// reads the flag's default from the help text, as a caller sees it, and
// asks for a bound above 4GiB. Mutant: mutants-default-memory-4gib.
func TestDefaultMemoryFitsAColdErgoTestOfNativert(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := run([]string{"-h"}, &stdout, &stderr); code != 0 {
		t.Fatalf("mutants -h: exit %d:\n%s", code, stderr.String())
	}
	m := regexp.MustCompile(`(?m)^\s*-memory string\n[^\n]*\(default "([^"]*)"\)`).FindStringSubmatch(stderr.String())
	if m == nil {
		t.Fatalf("no default of -memory in the help text:\n%s", stderr.String())
	}
	n, err := proclimit.ParseSize(m[1])
	if err != nil {
		t.Fatalf("default of -memory %q: %v", m[1], err)
	}
	if n <= 4<<30 { // 0, no bound at all, is no fit either: every child runs under one
		t.Errorf("default of -memory is %s; a cold ergo test of compiler/nativert and the linked generator need more than 4GiB of data", m[1])
	}
}
