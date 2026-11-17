package irspike

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// listForms are FORK's static-form generators, lowered here with every
// plain frame in the list form (lower.SetReleaseLoweringForTest("scope"),
// the emitter's B1 reference): the same programs then run the frame
// scope's list (OPC-LIST2) where they ran the static bit set.
var listForms = []struct {
	name  string
	gen   func(uint64) string
	funcs []string
}{
	{"list-own", GenerateListOwn, listOwnFuncs},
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
// Mutant opc-list2-owner-scope: a plain frame opens v1.NewScope, whose end
// is an interruption point, instead of v1.NewOwnerScope. Mutant
// opc-list2-param-unregistered: a taken parameter is never registered, so
// the frame's end leaves it unreleased.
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
