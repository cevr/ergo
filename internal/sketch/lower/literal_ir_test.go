package lower_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketch/lower"
	"ergo.local/prototype/internal/sketch/sketchtest"
	"ergo.local/prototype/internal/sketchfront"
)

// The test is in package lower_test because it imports sketchfront, which
// imports lower; lower.LiteralRunForTest (literal_bridge_test.go) builds
// and runs the program with the package's CLI helpers.

// TestLiteralIRAgreesWithEval is DTF1's lowering property (types.md, Text
// forms): the seeded literal modules of eval's TestLiteralRoundTrips,
// joined into one program (sketchtest.LiteralProgram), are built on the IR
// path and print what the evaluator, the reference model, prints: each
// value's literal(v), its "\(v)", and the text kinds' own functions give.
// It runs under each union layout (unionLowering default, "slots",
// "interface"), so a flat union, a slot per variant and a Go interface
// print one text, and under DTF1's simple lowering of the callers
// (literalLowering "simple"), the reference of DTF3's floor: a folded
// constant, a union's constant table, a bounded stack buffer and an
// interpolation in one buffer and a Map's one key buffer print what the
// simple lowering prints. A body that calls literal and keeps its source
// body is refused at build (literalFallback), so a build that succeeds
// lowered every such body on the IR path.
//
// It builds Go because the subject is what the lowered text functions
// print, and go/types type-checks the Go text only, not the IR; the IR's
// output is observable only in a built program (one per layout, every
// seed in it).
//
// Mutants it kills (testdata/mutants.json): dtf-field-order,
// dtf-drop-quote, dtf-map-unsorted, dtf-float-no-point,
// dtf-named-no-conv, dtf-empty-braces, dtf-qualify,
// dtf-interp-basic-quoted, dtf-duration-unit, dtf-marker-follows,
// dtf-array-as-slice, dtf-generic-args-dropped, dtf-eval-*: each changes
// one writer's text, so the IR and the evaluator differ. The floor's
// helpers (DTF3): dtf-floor-fold-int, dtf-floor-table-text,
// dtf-floor-key-reuse, dtf-floor-interp-lead (dtf-floor-bound-short
// prints the right text: TestLiteralBoundHoldsLongest). Through kinds'
// generic functions (DTF2: Show, Twice, Pairs, ShowSteps over a value of
// a type parameter under printable): dtf-witness-wrong-arg and
// dtf-asking-package.
//
// Replay one seed: ERGO_SEED=N go test -run '^TestLiteralIRAgreesWithEval$' ./internal/sketch/lower
func TestLiteralIRAgreesWithEval(t *testing.T) {
	lower.NeedsBuildForTest(t)
	var ms []*sketchtest.LiteralModule
	rows := map[string]bool{}
	seeds := 24
	only := os.Getenv("ERGO_SEED")
	for s := uint64(1); s <= uint64(seeds); s++ {
		if only != "" && only != fmt.Sprint(s) {
			continue
		}
		m := sketchtest.GenerateLiteral(s, 8)
		for r := range m.Rows {
			rows[r] = true
		}
		ms = append(ms, m)
	}
	if only == "" {
		for _, r := range sketchtest.LiteralRows {
			if !rows[r] {
				t.Errorf("no seed reached the row %q", r)
			}
		}
	}
	dir := t.TempDir()
	for name, text := range sketchtest.LiteralProgram(ms) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := literalEval(t, filepath.Join(dir, "app"))
	for _, layout := range []string{"", "slots", "interface", "simple"} {
		got := lower.LiteralRunForTest(t, layout, dir)
		if got == want {
			continue
		}
		// The first seed whose lines differ, with its source.
		g, w := literalSeeds(got), literalSeeds(want)
		for _, m := range ms {
			k := fmt.Sprint(m.Seed)
			if g[k] != w[k] {
				t.Fatalf("union layout %q, seed %d: the IR build prints\n%s\nthe evaluator\n%s\nreplay: ERGO_SEED=%d go test -run '^TestLiteralIRAgreesWithEval$' ./internal/sketch/lower\n%s", layout, m.Seed, g[k], w[k], m.Seed, m.PrintBody())
			}
		}
		t.Fatalf("union layout %q: the IR build prints\n%s\nthe evaluator\n%s", layout, got, want)
	}
}

// literalSeeds splits LiteralProgram's output by its "seed N" lines.
func literalSeeds(out string) map[string]string {
	seeds := map[string]string{}
	seed := ""
	for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if s, ok := strings.CutPrefix(l, "seed "); ok {
			seed = s
			continue
		}
		seeds[seed] += l + "\n"
	}
	return seeds
}

// literalEval checks the package at app and runs its main in the
// evaluator: its stdout.
func literalEval(t *testing.T, app string) string {
	t.Helper()
	a, err := sketchfront.CheckDir(app)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range a.Diagnostics {
		t.Errorf("%s:%d:%d %s %s", d.File, d.Span.Line, d.Span.Column, d.Code, d.Message)
	}
	if t.Failed() {
		t.FailNow()
	}
	pkgs := a.Checked()
	got, err := eval.RunMain(pkgs[len(pkgs)-1], eval.DefaultBudget(), eval.Process{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Skipped != "" || got.Incomplete != "" || got.Status != 0 {
		t.Fatalf("the evaluator: skipped %q, incomplete %q, status %d, stderr %s", got.Skipped, got.Incomplete, got.Status, got.Stderr)
	}
	return got.Stdout
}
