package main

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// skipModule writes a module whose package prints law Lamp.Stays's skip
// (its machine's step needs a capability, which a law run holds none of)
// and, when listed, an expected-skips file naming that line. A law no case
// can feed is a check error, not a skip (LAW-UNFED), so it cannot serve here.
func skipModule(t *testing.T, listed bool) (dir string) {
	t.Helper()
	root := t.TempDir()
	smokeWrite(t, root, "ergo.mod", "module skips\n")
	smokeWrite(t, root, "lib/lib.ergo", "type Light = Off{} | On{}\n\ntype Event = Tick{}\n\nfunc step(s Light, e Event) Decision[Light, string] needs Console {\n\tmatch s {\n\tcase Off:\n\t\treturn Enter[Light]{Next: On}\n\tcase On:\n\t\treturn Ignore\n\t}\n}\n\nfunc lit(s Light) bool {\n\tmatch s {\n\tcase Off:\n\t\ttrue\n\tcase On:\n\t\ttrue\n\t}\n}\n\ntype Lamp machine[Light, Event] {\n\tinitial: Off,\n\tstep: step,\n\tlaw Stays always lit,\n}\n\ntest Plain {\n\tassert 1 + 1 == 2\n}\n")
	if listed {
		smokeWrite(t, root, expectedSkipsFile, "# its step needs a capability, which a law run holds none of\n"+twiceSkip+"\n")
	}
	return filepath.Join(root, "lib")
}

const twiceSkip = "skip law Lamp.Stays: its step step needs a capability, and a law runs a step with none"

func unexpectedSkipExit(t *testing.T, err error) {
	t.Helper()
	var exit exitStatusError
	if !errors.As(err, &exit) || exit.code != 1 || !strings.Contains(exit.message, "1 unexpected skips") || !strings.Contains(exit.message, twiceSkip) {
		t.Fatalf("got %v, want exit 1 naming the skip", err)
	}
}

// TestUnexpectedSkipFails: a skip line that the module's expected-skips
// does not list fails a test run, live or replayed; a listed one and a
// --skip-law one pass (runtime.md, Tests 4; MODELCHECK T3c). In process:
// the judgment reads the run's stdout and the file. Kills
// test-skip-unlisted-passes and test-skip-replay-unjudged.
func TestUnexpectedSkipFails(t *testing.T) {
	for _, listed := range []bool{false, true} {
		dir := skipModule(t, listed)
		out := []byte("ok Plain\n" + twiceSkip + "\nskip law Other: --skip-law\nPASS (1 tests, 2 skipped)\n")
		err := skipsExit(out, dir)
		stored, _ := json.Marshal(stored{Stdout: out})
		replayed := replayTestResult(stored, dir, io.Discard, io.Discard)
		if listed {
			if err != nil || replayed != nil {
				t.Fatalf("a listed skip: live %v, replayed %v", err, replayed)
			}
			continue
		}
		unexpectedSkipExit(t, err)
		unexpectedSkipExit(t, replayed)
	}
}

// TestTestRunFailsAnUnexpectedSkip: ergo test of a package whose law cannot
// run (its machine's step needs a capability) exits 1 naming the skip, and
// 0 once expected-skips lists it. Kills test-skip-live-unjudged. It builds
// Go because the skip line is the test binary's output.
func TestTestRunFailsAnUnexpectedSkip(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	t.Setenv("ERGO_DEV", "off")
	t.Setenv("ERGO_LAWCACHE", "off")
	for _, listed := range []bool{false, true} {
		err := testCommand([]string{skipModule(t, listed), "--count", "1"}) // no stored result replays
		if listed {
			if err != nil {
				t.Fatalf("a listed skip: %v", err)
			}
			continue
		}
		unexpectedSkipExit(t, err)
	}
}
