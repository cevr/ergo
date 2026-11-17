package irspike

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIROptResultsMatchSource is the seeded property over functions that
// give an Option, matched at once on their direct calls (B-OPTRES,
// GenerateOptRes): the IR gives each such function a worker that returns
// (T, bool) and each match an if on its flag; the source path returns and
// switches on the Option (the reference). Each program prints the same
// under both lowerings; the IR body of each site names its callee's
// worker, and each look-alike's names none. A failing seed prints the
// Ergo source, both outcomes and its replay command.
//
// It builds Go because the values, flags, arms and calls the two forms
// give show only when the compiled program runs them.
func TestIROptResultsMatchSource(t *testing.T) {
	f7Property(t, "TestIROptResultsMatchSource", GenerateOptRes, append(append([]string{}, optSites...), optWrapped...)...)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateOptRes(seed)
		file := filepath.Join(t.TempDir(), "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatal(err)
		}
		files, _, err := lower.LowerIR(u)
		if err != nil {
			t.Fatal(err)
		}
		bodies := irBodies(t, files)
		for _, f := range optSites {
			if !strings.Contains(bodies[f], `"tdef"`) || !strings.Contains(bodies[f], `Opt"`) {
				t.Errorf("seed %d: %s's match does not read a worker's pair\n%s", seed, f, text)
			}
		}
		for _, f := range optWrapped {
			if strings.Contains(bodies[f], `Opt"`) {
				t.Errorf("seed %d: %s calls a worker, and its match needs the Option\n%s", seed, f, text)
			}
		}
	}
}
