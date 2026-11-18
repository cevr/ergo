package irspike

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// listForms are the programs lowered here with every plain frame in the
// list form (lower.SetReleaseLoweringForTest("scope"), the emitter's B1
// reference), so they run the frame scope's list (OPC-LIST2):
// GenerateListOwn's frames, whose releases depend on the path, and FORK's
// GenerateOwn, which the default lowering runs in the static form: its
// returned locals (give, guarded: v1.Returned), its generic Box (a
// generic Close) and the defect in a Close at its last call.
var listForms = []struct {
	name  string
	gen   func(uint64) string
	funcs []string
}{
	{"list-own", GenerateListOwn, listOwnFuncs},
	{"own", GenerateOwn, append([]string{"ow0", "ow1", "ow2"}, ownFuncs...)},
	{"glue", GenerateListGlue, listGlueFuncs},
}

// inListForm runs f with every plain frame in the list form.
func inListForm(t *testing.T, f func()) {
	t.Helper()
	prev := lower.SetReleaseLoweringForTest("scope")
	defer lower.SetReleaseLoweringForTest(prev)
	f()
}

// TestIRListFramesMatchSource is the seeded property over plain frames in
// the list form (FLIP OPC-LIST2): each of listForms' programs prints and
// exits the same under both lowerings with every plain frame in the list
// form, and its functions have IR bodies. A failing seed prints the Ergo
// source, both outcomes and its replay command.
//
// It builds Go because what a frame releases, when and in which order is
// what the built program's scope does at run time; only a run shows it.
//
// Mutant opc-list2-owning-dropped: an owned local or taken parameter is
// never registered (v1.Owning), so the frame's end leaves it unreleased.
// Mutant opc-list2-returned-handed: a returned local leaves its entry
// (v1.Hand), so the defect in a later Close of its frame no longer
// releases it. Mutant opc-list2-keys-unchecked: a body whose catch arm
// owns a value (GenerateOwn's caught) is built though no release is
// written at the arm's end, so the value is released at the exit, late.
func TestIRListFramesMatchSource(t *testing.T) {
	inListForm(t, func() {
		for _, g := range listForms {
			f7Property(t, "TestIRListFramesMatchSource", g.gen, g.funcs...)
		}
	})
}

// TestIRListFramesHaveBodies checks in process, on LowerIR's report, that
// the plain frames of listForms' programs have IR bodies in the list form.
//
// Mutant opc-list2-try-refused: a try whose failure leaves the frame is
// refused again (tried). Mutant opc-list2-generic-refused: a generic Close
// is refused again (GenerateOwn's bodies that own a Box).
// Mutant opc-list2-plain-gated: irFrame refuses a plain frame again, so
// the gate keeps their source bodies ("body that needs a frame").
func TestIRListFramesHaveBodies(t *testing.T) {
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	inListForm(t, func() {
		for _, g := range listForms {
			for seed := first; seed < first+count; seed++ {
				text := g.gen(seed)
				file := filepath.Join(t.TempDir(), "p.ergo")
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				u, err := Load(file)
				if err != nil {
					t.Fatalf("%s seed %d: the program does not check: %v\n%s", g.name, seed, err, text)
				}
				_, rep, err := lower.LowerIR(u)
				if err != nil {
					t.Fatalf("%s seed %d: %v\n%s", g.name, seed, err, text)
				}
				for _, f := range g.funcs {
					if !slices.Contains(rep.IR, f) {
						t.Errorf("%s seed %d: %s has no IR body (IR bodies: %v, fallbacks: %v)\n%s", g.name, seed, f, rep.IR, rep.Fallback, text)
					}
				}
			}
		}
	})
}
