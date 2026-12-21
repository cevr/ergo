package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/report"
)

// TestCheckReplayReplays holds the replay line of an obligation ergo
// check refuted to its word: run by hand, `ergo test` fails the same law
// at the same case with the same arguments, by the same tier, the
// evaluator (its line marked " (evaluated)"). Each seed generates a
// package of laws whose verdicts hang on the schedule (two tasks add to
// one sync.Ref, a back-edge between each read and its write), drawn and
// not, beside plain laws; every refuted one's replay runs in process. A
// refuted case that ran tasks names the search of the compiled program's
// schedules too (Explore). Go is not on PATH, so a replay that left the
// evaluator fails to build and shows no verdict. A failing seed prints the
// source, the obligation and ERGO_REPLAY_EVAL_SEED=<seed>. Mutant only it
// kills (testdata/mutants.json): cmd-test-selection-skips-evaluator.
func TestCheckReplayReplays(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("GOFLAGS", "")
	t.Setenv("ERGO_LAWCACHE", "off")
	first, n := uint64(1), 6
	if s := os.Getenv("ERGO_REPLAY_EVAL_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, n = v, 1
	}
	replayed := 0
	for seed := first; seed < first+uint64(n); seed++ {
		src := replayEvalSource(seed)
		file := filepath.Join(t.TempDir(), "p.ergo")
		writeFile(t, file, src)
		stdout, _ := checkInProcess(t, file)
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d: %s\nsource:\n%s\nreplay: ERGO_REPLAY_EVAL_SEED=%d go test -run TestCheckReplayReplays ./cmd/ergo", seed, fmt.Sprintf(format, args...), src, seed)
		}
		var env report.CheckEnvelope
		if err := json.Unmarshal(stdout, &env); err != nil || env.Evaluation == nil {
			fail("no evaluation: %v\n%s", err, stdout)
		}
		for _, o := range env.Evaluation.Obligations {
			if o.Status != "refuted" {
				continue
			}
			if strings.Contains(o.Name, "Race") || strings.Contains(o.Name, "Drawn") {
				if o.Explore == "" {
					fail("%s ran tasks and names no schedule search", o.Name)
				}
			}
			words := strings.Fields(o.Replay)
			if len(words) < 3 || words[0] != "ergo" || words[1] != "test" {
				fail("%s: replay %q is no ergo test command", o.Name, o.Replay)
			}
			out, errOut, code := runErgoTestInProc(t, words[2:]...)
			line := lineForObligation(out, "FAIL "+o.Name)
			if code == 0 || line == "" || !strings.HasSuffix(line, " (evaluated)") {
				fail("%s: %s gives exit %d, line %q\nstdout: %s\nstderr: %s", o.Name, o.Replay, code, line, out, errOut)
			}
			if o.Case != 0 && !strings.Contains(line, "(case "+strconv.Itoa(o.Case)+" of ") {
				fail("%s: check's case %d, the replay's line %q", o.Name, o.Case, line)
			}
			for _, a := range o.Arguments {
				if !strings.Contains(line, a.Name+" = "+a.Value) {
					fail("%s: check's argument %s = %s, the replay's line %q", o.Name, a.Name, a.Value, line)
				}
			}
			replayed++
		}
	}
	if n > 1 && replayed == 0 {
		t.Fatal("no seed refuted a law: the replays ran none")
	}
}

// replayEvalSource is seed's package: race laws, drawn and not, whose
// verdict hangs on the schedule, among plain laws.
func replayEvalSource(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x2e91))
	var b strings.Builder
	b.WriteString(`import sync
import task

func raced(n int) int {
	let r = sync.NewRef(0)
	let a = task.Go() { bump(r, n) }
	let b = task.Go() { bump(r, n) }
	let _ = a.Wait()
	let _ = b.Wait()
	2 * n - r.Get()
}

func bump(r sync.Ref[int], n int) int {
	for _ in 0..n {
		let v = r.Get()
		let mut spin = 0
		for i in 0..2 {
			spin = spin + i
		}
		r.Set(v + 1 + spin - spin)
	}
	0
}
`)
	for k := range 4 + r.IntN(3) {
		switch r.IntN(3) {
		case 0:
			fmt.Fprintf(&b, "\nlaw Plain%d(x int) { x + %d != x }\n", k, 1+r.IntN(9))
		case 1:
			fmt.Fprintf(&b, "\nlaw Race%d() { raced(%d) == 0 }\n", k, 1+r.IntN(3))
		default:
			fmt.Fprintf(&b, "\nlaw Drawn%d(x int) { raced(%d) == 0 || x %% %d == 0 }\n", k, 1+r.IntN(3), 2+r.IntN(3))
		}
	}
	return b.String()
}
