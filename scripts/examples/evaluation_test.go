package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestCheckVerdictsMatchNative guards the runner's two seams: equal exits
// do not establish agreement when an obligation, evidence or case count
// differs. The fake compiler is the process boundary; real compiler
// agreement runs in the examples step. Mutant: examples-ignore-evaluation.
func TestCheckVerdictsMatchNative(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, status, evidence, native string
		cases                          int
		bad                            bool
	}{
		{"example", "passed", "evaluated", "ok Fixture", 1, false},
		{"listed", "passed", "proved", "ok Fixture (proved: all 3 cases)", 3, false},
		{"drawn", "passed", "tested", "ok Fixture (100 cases)", 100, false},
		{"skipped", "skipped", "", "ok Fixture", 0, false},
		{"incomplete", "incomplete", "", "ok Fixture", 0, false},
		{"refuted", "refuted", "", "ok Fixture", 1, true},
		{"defect", "defect", "", "ok Fixture", 1, true},
		{"missing", "passed", "evaluated", "ok Different", 1, true},
		{"evidence", "passed", "proved", "ok Fixture (100 cases)", 100, true},
		{"count", "passed", "tested", "ok Fixture (99 cases)", 100, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			json := fmt.Sprintf(`{"checked":true,"evaluation":{"schemaVersion":1,"status":%q,"obligations":[{"name":"Fixture","status":%q,"evidence":%q,"cases":%d,"reason":"fixture limit"}]}}`, c.status, c.status, c.evidence, c.cases)
			src := "#!/bin/sh\necho hi\nexit 0\n# CHECKJSON " + json + "\n# NATIVE " + c.native + "\n"
			f.program("probe", src, "default\n", map[string]map[string]string{"basic": {"expected.out": "hi\n"}}, nil)
			code, out := f.run()
			if (code != 0) != c.bad || !strings.Contains(out, "probe: check") {
				t.Fatalf("exit %d (failure wanted: %t)\n%s", code, c.bad, out)
			}
			calls := readCalls(t, f)
			if !strings.Contains(strings.Join(calls, "\n"), "check ") {
				t.Fatalf("no check call: %q", calls)
			}
		})
	}
}

// TestParseNativeSometimesWitnessCases guards the native parse of a sometimes
// law that found its witness: non-native "sometimes" prints "witness found at
// case K of N, ..." when every case but one passed, and K is one case of N,
// so the runner compares N cases, not the single case it defaults to. A
// native "always" line keeps its two forms ("proved: all N cases", "N
// cases"). Mutant: examples-sometimes-witness-cases.
func TestParseNativeSometimesWitnessCases(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, line, evidence string
		cases                int
	}{
		{"all", "ok law Fixture (proved: all 2 cases)", "proved", 2},
		{"witness-second", "ok law Fixture (proved: witness found at case 2 of 2, every value: pin = true)", "proved", 2},
		{"witness-first", "ok law Fixture (proved: witness found at case 1 of 2, every value: pin = true)", "proved", 2},
		{"tested", "ok law Fixture (4 cases)", "tested", 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, ok := nativeEvaluations([]byte(c.line + "\n"))["law Fixture"]
			if !ok {
				t.Fatalf("%q: law Fixture not parsed", c.line)
			}
			if v.evidence != c.evidence || v.cases != c.cases {
				t.Fatalf("%q: parsed %s with %d cases, want %s with %d", c.line, v.evidence, v.cases, c.evidence, c.cases)
			}
		})
	}
}
