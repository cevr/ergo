package eval

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"

	v1 "ergo.local/prototype/runtime/v1"
)

// TestJSONStartAgreesWithOpen holds runtime/v1's one-pass Cursor
// (JSONStart, JSONSettle: std json's Decode, JL-FLOOR) to the two phases
// (JSONOpen, then a Cursor over a validated text), on TestJSONAgreesWithRuntime's
// texts (every escape, numbers past int64, one-byte damage) under random
// MaxBytes and MaxDepth. A seeded walk keeps the read protocol decode
// keeps and may stop at any step, as a failed decode does. JSONStart fails
// where JSONOpen fails for MaxBytes; on a text JSONOpen accepts, the walk's
// every answer on the start Cursor is the open Cursor's and JSONSettle is
// nil; on a text it refuses, the walk ends (no read panics or runs past the
// text) and JSONSettle gives JSONOpen's offset and rule. It lives beside
// the evaluator's test for the generator; the evaluator's start and settle
// natives are held to the same answer by the std json laws.
//
// Mutants only it kills (testdata/mutants.json): jl-floor-more-no-comma,
// jl-floor-settle-trusts-early-stop, jl-floor-number-loose,
// jl-floor-string-control, jl-floor-skip-unchecked,
// jl-floor-depth-unchecked, jl-floor-settle-root-untaken. (Its two
// Cursors run the same More, so a More that passes a comma twice is
// TestJSONAgreesWithRuntime's to kill: jl-floor-more-not-idempotent.)
func TestJSONStartAgreesWithOpen(t *testing.T) {
	n := 3000
	if testing.Short() {
		n = 800
	}
	first := uint64(0)
	if s := os.Getenv("ERGO_JSON_START_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, n = v, 1
	}
	replay := func(seed uint64) string {
		return fmt.Sprintf("replay: ERGO_JSON_START_SEED=%d go test -run TestJSONStartAgreesWithOpen ./internal/sketch/eval", seed)
	}
	verdict := func(err error) string {
		if err == nil {
			return "ok"
		}
		m := err.(v1.JSONMalformed)
		return fmt.Sprintf("Malformed{%d %q}", m.Offset, m.Reason)
	}
	type stop struct{}
	for seed := first; seed < first+uint64(n); seed++ {
		g := jsonGen{rand.New(rand.NewPCG(seed, 0x51))}
		text := g.text()
		// Half the texts stand inside a list with a value after them, so
		// a read past the text's own end (End after a More, say) has
		// something left to get wrong; a quarter take damage inside a
		// string, which a walk that reads the string meets.
		if g.r.IntN(2) == 0 {
			text = "[" + text + ",1]"
		}
		if q := strings.IndexByte(text, '"'); q >= 0 && g.r.IntN(4) == 0 {
			bad := []string{"\x01", "\n", "\\q", "\\u12", "\\"}
			text = text[:q+1] + bad[g.r.IntN(len(bad))] + text[q+1:]
		}
		maxBytes, maxDepth := 0, 0
		if g.r.IntN(4) == 0 {
			maxBytes = g.r.IntN(len(text) + 4)
		}
		if g.r.IntN(3) == 0 {
			maxDepth = g.r.IntN(5)
		}
		open, openErr := v1.JSONOpen(text, maxBytes, maxDepth)
		cur, startErr := v1.JSONStart(text, maxBytes, maxDepth)
		if startErr != nil {
			if verdict(startErr) != verdict(openErr) {
				t.Fatalf("seed %d: text %q (%d, %d): JSONStart %s, JSONOpen %s\n%s", seed, text, maxBytes, maxDepth, verdict(startErr), verdict(openErr), replay(seed))
			}
			continue
		}
		cutoff := -1
		if g.r.IntN(3) == 0 {
			cutoff = g.r.IntN(40)
		}
		steps := 0
		ask := func(step int, op string) any {
			if step == cutoff {
				panic(stop{})
			}
			if steps++; steps > 100000 {
				t.Fatalf("seed %d: text %q: the walk on the start Cursor does not end\n%s", seed, text, replay(seed))
			}
			got := cursorOp(cur, op)
			if openErr == nil {
				if want := cursorOp(open, op); fmt.Sprint(got) != fmt.Sprint(want) {
					t.Fatalf("seed %d: text %q, step %d %s: the start Cursor gives %v, the open Cursor %v\n%s", seed, text, step, op, got, want, replay(seed))
				}
			}
			return got
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, ok := r.(stop); !ok {
						t.Fatalf("seed %d: text %q: the walk on the start Cursor panics: %v\n%s", seed, text, r, replay(seed))
					}
				}
			}()
			jsonWalk(g, ask)
		}()
		if got, want := verdict(v1.JSONSettle(cur)), verdict(openErr); got != want {
			t.Fatalf("seed %d: text %q (%d, %d), walk stopped at %d: JSONSettle %s, JSONOpen %s\n%s", seed, text, maxBytes, maxDepth, cutoff, got, want, replay(seed))
		}
	}
}
