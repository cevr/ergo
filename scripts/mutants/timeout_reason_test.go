//go:build unix

package main

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestTimeoutReasonIsOneEvent: a child whose failure is only a timeout
// has one reason, whichever clock fired first: its own -test.timeout
// (its panic line, then its exit) or the runner's deadline (the group
// stop). Under the 2026-11-22 IO stall the runner's deadline won the race
// and TestRunnerMatchesModel/seed2 read "deadline" where the model said
// "fail" (MUTANTS-MODEL-TIMING, /tmp/opencode/b22/h/g25zr.log). Each
// order is forced here, with no sleep: (a) the child prints the panic and
// exits under an hour's deadline; (b) the deadline is 0, so the runner's
// timer fires at once, while the child blocks opening a FIFO nobody
// writes, until the group stop ends it. The child is sh, so it builds no
// Go. Mutant (testdata/mutants.json): mut-timeout-reason-by-clock.
func TestTimeoutReasonIsOneEvent(t *testing.T) {
	work := t.TempDir()
	e := &engine{cfg: Config{Work: work}}
	ownClock := e.exec(context.Background(), work, []string{"sh", "-c", "echo '" + timeoutPanic + "1s'; exit 2"}, os.Environ(), time.Hour)
	fifo := filepath.Join(work, "never-written")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	runnerClock := e.exec(context.Background(), work, []string{"sh", "-c", "read x < " + fifo}, os.Environ(), 0)
	for name, o := range map[string]outcome{"the test's own timeout": ownClock, "the runner's deadline": runnerClock} {
		if !o.timeout {
			t.Errorf("%s: reason %q, not a timeout", name, o.reason)
		}
	}
	if ownClock.reason != runnerClock.reason || ownClock.reason != "timeout" {
		t.Errorf("the reason depends on which clock fired: the test's own %q, the runner's %q; want \"timeout\" for both", ownClock.reason, runnerClock.reason)
	}
}

// TestKillRequiresCompletedTestAndSeparatesInfraOOM: a test that did not
// run to its end does not kill a mutant. A cgroup OOM ("signal: killed"),
// a toolchain evicted from under a test's build ("patched-…/goroot/bin/go:
// no such file or directory") or a subprocess memory cap is the
// infrastructure failing, not the test: killedBy says no, foldRun records
// no kill, and the row is unjudged. A regenerate step that runs out of
// memory is unjudged too, never invalid: it says nothing of the mutant.
// The fixtures are verbatim measured output (/tmp/opencode/frozen-run2/
// internal_stage0_syntax.rows.log:30,38). The intentional -memory
// RLIMIT_DATA kill keeps its "memory" reason and stays a kill
// (internal/proclimit). Mutants (testdata/mutants.json):
// mutants-couldnotrun-counts-killed, mutants-couldnotrun-regen-blames-invalid.
func TestKillRequiresCompletedTestAndSeparatesInfraOOM(t *testing.T) {
	const evicted = "=== RUN   TestAppendDuringSliceRangeAgrees\n    append_range_test.go:69: Go build failed: fork/exec /tmp/irc/patched-55d3246bf67d7596e8ff/goroot/bin/go: no such file or directory\nFAIL\n"
	const oomKilled = "=== RUN   TestCompilerCheckAgrees\nsignal: killed\nFAIL\n"
	const rlimitOOM = "fatal error: out of memory allocating heap arena metadata\n"
	m := &Mutant{Name: "row"}
	for _, tc := range []struct {
		name     string
		o        outcome
		wantKill bool
	}{
		{"evicted toolchain", outcome{reason: "fail", started: true, tail: evicted}, false},
		{"cgroup OOM", outcome{reason: "fail", started: true, tail: oomKilled}, false},
		{"RLIMIT_DATA kill", outcome{reason: "memory", started: true, tail: rlimitOOM}, true},
	} {
		if got := killedBy(tc.o); got != tc.wantKill {
			t.Errorf("%s: killedBy=%t, want %t (reason %q)", tc.name, got, tc.wantKill, tc.o.reason)
		}
		var r Result
		couldNotRun := foldRun(&r, m, "pkg:TestX", &tc.o)
		if couldNotRun == tc.wantKill {
			t.Errorf("%s: foldRun couldNotRun=%t, want %t; killer %q", tc.name, couldNotRun, !tc.wantKill, r.Killer)
		}
		if tc.wantKill && (r.Killer != "pkg:TestX" || r.Reason != "memory") {
			t.Errorf("%s: foldRun killer=%q reason=%q, want pkg:TestX memory", tc.name, r.Killer, r.Reason)
		}
		if !tc.wantKill && r.Killer != "" {
			t.Errorf("%s: foldRun credited a kill to %q", tc.name, r.Killer)
		}
	}
	w := &worker{root: t.TempDir(), e: &engine{cfg: Config{Memory: 512 << 20, CoverDeadline: time.Hour}}}
	regenerate := w.regenerate(context.Background(), &Regenerate{Dir: ".", Argv: []string{"sh", "-c", "echo '" + rlimitOOM + "' >&2; exit 2"}})
	if regenerate == "" {
		t.Fatal("an out-of-memory regenerate step reported success")
	}
	if got := checkStatus(regenerate); got != Unjudged {
		t.Errorf("an out-of-memory regenerate step: status %q, want %q (detail %q)", got, Unjudged, regenerate)
	}
	const refused = "regenerate [\"go\" \"run\" \"./scripts/linked\"] in .: exit status 1: gen/g.go:3:1: undefined: Seven"
	if got := checkStatus(refused); got != Invalid {
		t.Errorf("a generator's real failure: status %q, want %q", got, Invalid)
	}
}
