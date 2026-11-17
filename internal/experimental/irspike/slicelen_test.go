package irspike

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketchfront"
)

// TestSliceBoundsEvaluate holds the check-time evaluator to the rule
// that a slice expression of a slice is bounded by its length (SLICE-LEN;
// runtime.md, Slice bounds), in process: each seed's GenerateSliceLen
// program runs under eval.RunMain, and its output and defect must be the
// model's. Before SLICE-LEN the evaluator refused a bound past the length
// as unsupported ("reads the Go target's capacity").
//
// Mutant slicelen-eval-capacity: the evaluator's high or max bound past
// the length is not a defect (the bound reads past it as Go's capacity
// would, and the run is refused).
func TestSliceBoundsEvaluate(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 10)
	for seed := first; seed < first+count; seed++ {
		p := GenerateSliceLen(seed)
		a := sketchfront.Check(p.Source)
		if len(a.Diagnostics) > 0 {
			t.Fatalf("seed %d: %v\n%s", seed, a.Diagnostics, p.Source)
		}
		pkgs := a.Checked()
		got, err := eval.RunMain(pkgs[len(pkgs)-1], eval.DefaultBudget(), eval.Process{})
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, p.Source)
		}
		if msg := sliceLenDiffers(got.Stdout, got.Stderr, got.Status, p); msg != "" {
			t.Errorf("seed %d: the evaluator: %s (skipped: %q)\nreplay: ERGO_IRSPIKE_SEED=%d ERGO_IRSPIKE_SEEDS=1 go test -run TestSliceBoundsEvaluate ./internal/experimental/irspike\n%s", seed, msg, got.Skipped, seed, p.Source)
		}
	}
}

// TestSliceBoundsAreLength holds both lowerings to the same rule: each
// seed's program, built by the source path and by the IR path (whose
// cases body must be an IR body), prints the model's lines, and its last
// slice, when out of range, ends it with the model's defect. It builds Go
// because the rule is a run-time check of the built program (Go's own
// bounds check is against the capacity, which the window has to spare).
//
// Mutants: slicelen-text-unchecked (the emitter passes no bound through
// SliceBound), slicelen-ir-unchecked (the IR passes none).
func TestSliceBoundsAreLength(t *testing.T) {
	src, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 5)
	for seed := first; seed < first+count; seed++ {
		p := GenerateSliceLen(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run TestSliceBoundsAreLength ./internal/experimental/irspike"
		dir := t.TempDir()
		file := filepath.Join(dir, "p.ergo")
		if err := os.WriteFile(file, []byte(p.Source), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("the program does not check: %v\n%s", err, p.Source)
		}
		sb, ib, rep := both(t, u, src, ir, dir, BuildOptions{})
		onIR := false
		for _, f := range rep.IR {
			onIR = onIR || f == "cases"
		}
		if !onIR {
			t.Errorf("seed %d: cases has no IR body (IR bodies: %v)", seed, rep.IR)
		}
		for path, bin := range map[string]string{"source": sb, "ir": ib} {
			o := run(t, bin)
			if msg := sliceLenDiffers(o.stdout, o.stderr, o.exit, p); msg != "" {
				t.Errorf("seed %d: the %s path: %s\n%s\n%s", seed, path, msg, replay, p.Source)
			}
		}
	}
}

// sliceLenDiffers says how a run differs from p's model, "" when it does
// not: the same lines, and the model's defect (its text in the first
// line of the report, status 2) or none (status 0).
func sliceLenDiffers(stdout, stderr string, status int, p SliceLenProgram) string {
	if stdout != p.Stdout {
		return "stdout " + strconvQuote(stdout) + ", want " + strconvQuote(p.Stdout)
	}
	if p.Defect == "" {
		if status != 0 {
			return "status " + itoa(uint64(status)) + " (" + stderr + "), want 0"
		}
		return ""
	}
	if status != 2 || !strings.Contains(stderr, p.Defect) {
		return "status " + itoa(uint64(status)) + ", stderr " + strconvQuote(stderr) + ", want status 2 and the defect " + strconvQuote(p.Defect)
	}
	return ""
}

func strconvQuote(s string) string { return "\"" + strings.ReplaceAll(s, "\n", `\n`) + "\"" }
