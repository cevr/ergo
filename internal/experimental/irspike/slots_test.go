package irspike

import (
	"os"
	"path/filepath"
	"testing"
)

// TestIRSlotsMatchSource is LY-DEFTY's seeded property (GenerateSlots):
// a generic whose result is its type parameter, called at no value under
// catch, try and as a fallible frame's tail, and a body with witness
// parameters into which the inliner copies a callee with a string
// parameter beside a caught fallible call. Each program builds and prints
// the same on both lowerings, walk and Tally.step have IR bodies, and the
// inliner copied a call in. A failing seed prints the Ergo source, both
// outcomes and its replay command.
//
// It builds Go because both faults it guards are the IR checker's
// (ergoir) refusals of a def whose type is not its value's, which only
// the patched Go compiler reports, and a local numbered onto another
// shows only when the program runs.
func TestIRSlotsMatchSource(t *testing.T) {
	src, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateSlots(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run '^TestIRSlotsMatchSource$' ./internal/experimental/irspike"
		dir := t.TempDir()
		file := filepath.Join(dir, "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("seed %d: the program does not check: %v\n%s", seed, err, text)
		}
		sb, ib, rep := both(t, u, src, ir, dir, BuildOptions{})
		a, b := run(t, sb), run(t, ib)
		if a != b {
			t.Fatalf("seed %d: the paths differ\nsource: %+v\nir:     %+v\n%s\n%s", seed, a, b, replay, text)
		}
		got := map[string]bool{}
		for _, f := range rep.IR {
			got[f] = true
		}
		for _, f := range []string{"walk", "Tally.step"} {
			if !got[f] {
				t.Errorf("seed %d: %s has no IR body (IR bodies: %v)\n%s\n%s", seed, f, rep.IR, replay, text)
			}
		}
		if rep.Inlined == 0 {
			t.Errorf("seed %d: the inliner copied no call in\n%s\n%s", seed, replay, text)
		}
	}
}
