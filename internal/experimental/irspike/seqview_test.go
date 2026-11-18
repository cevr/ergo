package irspike

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRSeqViewsMatchSource is the seeded property over the fors on views'
// Seqs (SEQ-COST, FOOTPRINT-VIEW; GenerateSeqViews): std's slices.Values,
// maps.Values and maps.Keys and a user's views, in loops that break,
// continue, return early, grow or write what they walk, nest, and
// evaluate a printing argument, beside fors on near views and other Seqs.
// Each program prints the same under the source path and the IR path, the
// views' callers have IR bodies, and no view differs from its plain twin
// (the function with its loops written over the arguments themselves):
// the twin is the reference both paths share none of the view fact with.
// A failing seed prints the Ergo source, both outcomes and its replay
// command.
//
// It builds Go because the source path is checked only as the Go it
// prints, compiled and run.
//
// Mutants (testdata/mutants.json): seqview-off (no view: every Seq loop
// calls its Seq, and the functions keep their source bodies),
// seqview-pos-dropped (a view of keys or indices yields the values),
// seqview-pos-binding and seqview-text-pos-binding (the position slot's
// view binds the value slot, on the IR and the source path),
// seqview-sense-unchecked (a loop that stops when yield says go on is a
// view), seqview-param-unchecked (a loop over a package let is a view of
// the parameter).
func TestIRSeqViewsMatchSource(t *testing.T) {
	src, ir := needsBuild(t)
	name := "TestIRSeqViewsMatchSource"
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateSeqViews(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run " + name + " ./internal/experimental/irspike"
		dir := t.TempDir()
		file := filepath.Join(dir, "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("the program does not check: %v\n%s", err, text)
		}
		sb, ib, rep := both(t, u, src, ir, dir, BuildOptions{})
		a, b := run(t, sb), run(t, ib)
		if a != b {
			t.Fatalf("the paths differ\nsource: %+v\nir:     %+v\n%s\n%s", a, b, replay, text)
		}
		if strings.Contains(a.stdout, "MISMATCH") {
			t.Fatalf("a view differs from its plain twin\n%s\n%s\n%s", a.stdout, replay, text)
		}
		got := map[string]bool{}
		for _, f := range rep.IR {
			got[f] = true
		}
		for _, f := range seqViewFuncs {
			if !got[f] {
				t.Errorf("seed %d: %s has no IR body (IR bodies: %v)\n%s", seed, f, rep.IR, text)
			}
		}
	}
}

// TestViewLoopsPollOnlyWhenTheirBodyWaits checks FOOTPRINT-VIEW's
// interruption rule, in process on LowerIR's IR (GenerateViewPolls): a for
// over a view's call whose body waits (a queue's Pop) or calls a
// capability still polls at its back edge, and one whose body is pure
// polls nowhere, as the plain loop does (runtime.md, Interruption 4).
//
// Mutants: seqview-footprint-pure (every view loop's frame is pure, so a
// waiting body is not polled), seqview-footprint-opaque (a view loop is
// opaque, as at SEQ-COST round 1: a pure body polls per element).
func TestViewLoopsPollOnlyWhenTheirBodyWaits(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text, impure := GenerateViewPolls(uint64(seed))
		file := filepath.Join(t.TempDir(), "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("seed %d: the program does not check: %v\n%s", seed, err, text)
		}
		files, _, err := lower.LowerIR(u)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, text)
		}
		var irf struct {
			Funcs []struct {
				Name string `json:"name"`
				Body any    `json:"body"`
			} `json:"funcs"`
		}
		for _, f := range files {
			if f.Path == lower.IRFileName {
				if err := json.Unmarshal(f.Data, &irf); err != nil {
					t.Fatal(err)
				}
			}
		}
		bodies := map[string]any{}
		for _, fn := range irf.Funcs {
			bodies[fn.Name] = fn.Body
		}
		for name, waits := range impure {
			body, ok := bodies[name]
			if !ok {
				t.Errorf("seed %d: %s has no IR body\n%s", seed, name, text)
				continue
			}
			inLoop, all := checks(body, false)
			switch {
			case waits && inLoop == 0:
				t.Errorf("seed %d: %s's loop waits or calls a capability, and has no back-edge poll\n%s", seed, name, text)
			case !waits && all != 0:
				t.Errorf("seed %d: %s's loop is pure, and polls %d times (want none, as the plain loop)\n%s", seed, name, all, text)
			}
		}
	}
}

// checks counts the polls (Check calls) under v: those inside a range
// loop, and all of them.
func checks(v any, loop bool) (inLoop, all int) {
	switch x := v.(type) {
	case map[string]any:
		k, _ := x["k"].(string)
		if k == "mcall" && x["name"] == "Check" {
			all++
			if loop {
				inLoop++
			}
		}
		for _, e := range x {
			i, a := checks(e, loop || k == "range")
			inLoop, all = inLoop+i, all+a
		}
	case []any:
		for _, e := range x {
			i, a := checks(e, loop)
			inLoop, all = inLoop+i, all+a
		}
	}
	return inLoop, all
}
