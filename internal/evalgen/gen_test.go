package evalgen

import (
	"os"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

// TestNestedRangeEarlyExitGeneratorChecksAndRunsOnStage0 holds the
// generator to the corpus the evaluator agreement runs: every program of
// All parses, checks with no diagnostic, makes a non-last early exit for
// each of return, fail and try (with both the first and a middle element
// reached across the corpus), and prints the reference model's value when
// the Stage-0 evaluator runs EvalMain twice.
//
// Mutants it kills (testdata/mutants.json): evalgen-return-exits-last,
// evalgen-fail-exits-last, evalgen-try-inner-exits-last,
// evalgen-return-code-drift, evalgen-deep-code-drift,
// evalgen-model-drift.
func TestNestedRangeEarlyExitGeneratorChecksAndRunsOnStage0(t *testing.T) {
	progs := All()
	if len(progs) != Count {
		t.Fatalf("All returned %d programs, want %d", len(progs), Count)
	}
	seenName := map[string]bool{}
	positions := map[string]map[string]bool{} // mechanism -> "first"/"middle"
	for _, p := range progs {
		if p.Seed >= Count {
			t.Errorf("%s: seed %d is outside 0..%d", p.Name, p.Seed, Count-1)
		}
		if seenName[p.Name] {
			t.Errorf("two programs are named %q", p.Name)
		}
		seenName[p.Name] = true

		f, err := syntax.Parse(p.Source)
		if err != nil {
			t.Fatalf("%s: parse: %v\n%s", p.Name, err, p.Source)
		}
		f.Name = p.Name + ".ergo"
		pkg, diags := check.Check("case/"+p.Name, []*syntax.File{f}, check.Std)
		if len(diags) > 0 {
			t.Fatalf("%s: check diagnostics: %v\n%s", p.Name, diags, p.Source)
		}
		if !strings.Contains(p.Source, "for x in xs") || !strings.Contains(p.Source, "for y in ys") {
			t.Fatalf("%s: no outer for x in xs over a helper's for y in ys\n%s", p.Name, p.Source)
		}

		seen := map[string]bool{}
		for _, e := range p.Exits {
			if e.Index < 0 || e.Index >= e.Length-1 {
				t.Errorf("%s: %s exit of %s at index %d of %d is not before the last element",
					p.Name, e.Mechanism, e.Loop, e.Index, e.Length)
			}
			seen[e.Mechanism] = true
			if positions[e.Mechanism] == nil {
				positions[e.Mechanism] = map[string]bool{}
			}
			if e.Index == 0 {
				positions[e.Mechanism]["first"] = true
			} else {
				positions[e.Mechanism]["middle"] = true
			}
		}
		for _, mechanism := range []string{"return", "fail", "try"} {
			if !seen[mechanism] {
				t.Errorf("%s: no %s early exit", p.Name, mechanism)
			}
		}

		budget := eval.Budget{Steps: 1_000_000, Depth: 256, Bytes: 8 << 20, Seed: 1}
		first, err := eval.RunEntry(pkg, "EvalMain", budget, eval.Process{})
		if err != nil {
			t.Fatalf("%s: Stage-0 RunEntry(EvalMain): %v", p.Name, err)
		}
		if first.Status != 0 || first.Incomplete != "" || first.Skipped != "" {
			t.Fatalf("%s: Stage-0 EvalMain status=%d incomplete=%q skipped=%q",
				p.Name, first.Status, first.Incomplete, first.Skipped)
		}
		if got := strings.TrimSuffix(first.Stdout, "\n"); got != p.Want {
			t.Fatalf("%s: Stage-0 EvalMain printed %q, model says %q\n%s", p.Name, got, p.Want, p.Source)
		}
		second, err := eval.RunEntry(pkg, "EvalMain", budget, eval.Process{})
		if err != nil {
			t.Fatalf("%s: Stage-0 RunEntry(EvalMain) again: %v", p.Name, err)
		}
		if second.Stdout != first.Stdout || second.Status != first.Status || second.Steps != first.Steps {
			t.Fatalf("%s: Stage-0 EvalMain is not deterministic: first (status %d, steps %d, stdout %q), second (status %d, steps %d, stdout %q)",
				p.Name, first.Status, first.Steps, first.Stdout, second.Status, second.Steps, second.Stdout)
		}
	}
	for mechanism, classes := range positions {
		if !classes["first"] || !classes["middle"] {
			t.Errorf("%s early exits reach %v, want both the first and a middle element", mechanism, classes)
		}
	}
}
