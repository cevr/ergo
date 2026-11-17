package irspike

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRListTasksMatchSource is the seeded property over Tasks bound to a
// let in a frame scope (FLIP OPC-LIST, GenerateListTask): a waited Task, a
// Task the scope's end closes after an exit action, and two Tasks of which
// a failed Wait leaves one owned, print the same under both lowerings, and
// the functions have IR bodies. A failing seed prints the Ergo source,
// both outcomes and its replay command.
//
// It builds Go because the scope's End releases the list at the frame's
// exit, closing a task the runtime runs; only the compiled program runs
// it.
//
// Mutant opc-list-release-empty: the registered release does nothing, so
// no owner stops a sleeper: left's exit action and looped count no stop.
// Mutant opc-list-release-skipped: a scope's release inside the frame is
// left out, so looped's sleepers stop only at its exit, after the count.
func TestIRListTasksMatchSource(t *testing.T) {
	f7Property(t, "TestIRListTasksMatchSource", GenerateListTask, listTaskFuncs...)
}

// TestIRListTasksHaveBodies checks in process, on LowerIR's report, that
// GenerateListTask's bodies have IR bodies.
//
// Mutant opc-list-unhooked: ownable refuses an owned local in a frame
// scope again ("owned local"), so they keep their source bodies.
func TestIRListTasksHaveBodies(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateListTask(seed)
		file := filepath.Join(t.TempDir(), "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("seed %d: the program does not check: %v\n%s", seed, err, text)
		}
		_, rep, err := lower.LowerIR(u)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, text)
		}
		for _, f := range listTaskFuncs {
			if !slices.Contains(rep.IR, f) {
				t.Errorf("seed %d: %s has no IR body (IR bodies: %v, fallbacks: %v)\n%s", seed, f, rep.IR, rep.Fallback, text)
			}
		}
	}
}
