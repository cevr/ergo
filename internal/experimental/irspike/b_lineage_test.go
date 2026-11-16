package irspike

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRHandoverReportsMatch is the seeded property over the hand-over's
// Appends on the IR (B-LINEAGE, GenerateLineage), checked in process: the
// IR lowering's copy report (ergo build -report copies) is the emitter's,
// site for site and form for form, and its one-extender sites call
// v1.LineageAppend, in a test build v1.LineageAppendCheck. A failing seed
// prints the Ergo source, both reports and its replay command.
//
// Mutants it alone catches: b-lineage-refused (the IR clips and appends,
// a copy every call, and records no site), b-lineage-notes-dropped (the
// IR's sites never reach the report), b-lineage-check-dropped (a test
// build's IR appends in place unchecked).
func TestIRHandoverReportsMatch(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateLineage(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run TestIRHandoverReportsMatch ./internal/experimental/irspike"
		file := filepath.Join(t.TempDir(), "p.ergo")
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("the program does not check: %v\n%s", err, text)
		}
		var src, ir lower.CopyReport
		u.Copies = &src
		if _, err := lower.Lower(u); err != nil {
			t.Fatalf("seed %d: lower: %v\n%s", seed, err, text)
		}
		u.Copies = &ir
		files, rep, err := lower.LowerIR(u)
		if err != nil {
			t.Fatalf("seed %d: lower IR: %v\n%s", seed, err, text)
		}
		for _, f := range lineageFuncs {
			if !slices.Contains(rep.IR, f) {
				t.Errorf("seed %d: %s has no IR body (IR bodies: %v, fallback %v)\n%s", seed, f, rep.IR, rep.Fallback, text)
			}
		}
		if !slices.Equal(src.Sites, ir.Sites) {
			t.Errorf("seed %d: the copy reports differ\nsource: %+v\nir:     %+v\n%s\n%s", seed, src.Sites, ir.Sites, replay, text)
		}
		if !irFileCalls(t, files)["LineageAppend"] {
			t.Errorf("seed %d: the IR calls no LineageAppend\n%s\n%s", seed, replay, text)
		}
		u.Copies = nil
		files, _, err = lower.LowerIRTests(u)
		if err != nil {
			t.Fatalf("seed %d: lower IR tests: %v\n%s", seed, err, text)
		}
		if calls := irFileCalls(t, files); !calls["LineageAppendCheck"] || calls["LineageAppend"] {
			t.Errorf("seed %d: the test build's IR does not call LineageAppendCheck alone (it calls %v)\n%s\n%s", seed, calls, replay, text)
		}
	}
}

// irFileCalls are lyIRCalls of the IR file among files.
func irFileCalls(t *testing.T, files []lower.File) map[string]bool {
	t.Helper()
	for _, f := range files {
		if f.Path == lower.IRFileName {
			p := filepath.Join(t.TempDir(), "ir.json")
			if err := os.WriteFile(p, f.Data, 0o644); err != nil {
				t.Fatal(err)
			}
			return lyIRCalls(t, p)
		}
	}
	t.Fatal("no IR file")
	return nil
}

// TestIRLineageMatchSource is the seeded property over one-extender
// Appends built and run (GenerateLineage): each program prints the same
// under both lowerings, and the functions that append have IR bodies.
//
// It builds Go because an Append that writes in place a slice another
// value holds shows only when the compiled program reads both values.
func TestIRLineageMatchSource(t *testing.T) {
	lyProperty(t, "TestIRLineageMatchSource", GenerateLineage, []string{"LineageAppend"}, lineageFuncs...)
}
