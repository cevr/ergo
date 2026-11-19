package main

import (
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// examplesPathSeedVariable replays one seed of TestExamplesPathRule.
const examplesPathSeedVariable = "ERGO_GATE_EXAMPLES_PATH_SEED"

// The round tier's path rule for examples (confinedExamples): a seeded
// property against a model. Each seed draws a change of 0 to 5 files from
// a pool: files in example folders (some tagged default, some not, one
// nested a level down), the examples folder's own README, and files
// outside examples. The model: the change is confined when it is not
// empty and every file lies in an example's folder; then the programs
// are the default-tagged examples it touches, sorted, each once. A failing
// seed prints the change and the replay command.
//
// Mutants (testdata/mutants.json): examples-path-any-file,
// examples-path-top-level-file, examples-path-untagged-run,
// examples-path-empty-confined.
func TestExamplesPathRule(t *testing.T) {
	pool := []string{
		"examples/jobq/main.ergo", "examples/jobq/cases/a/expected.out",
		"examples/chat/server/hub.ergo", "examples/gui-demo/main.ergo",
		"examples/README.md", "internal/sketch/check/check.go", "docs/tooling.md",
	}
	isDefault := func(name string) bool { return name == "jobq" || name == "chat" }
	seeds, first := 500, 0
	if s := os.Getenv(examplesPathSeedVariable); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("%s=%q: %v", examplesPathSeedVariable, s, err)
		}
		first, seeds = n, 1
	}
	for seed := first; seed < first+seeds; seed++ {
		r := rand.New(rand.NewPCG(uint64(seed), 13))
		var changes []fileChange
		var paths []string
		for range r.IntN(6) {
			p := pool[r.IntN(len(pool))]
			paths = append(paths, p)
			changes = append(changes, fileChange{Path: p, Is: r.IntN(4) > 0, Was: true})
		}
		wantConfined := len(paths) > 0
		var want []string
		for _, p := range paths {
			name, inFolder := strings.CutPrefix(p, "examples/")
			name, _, inFolder = strings.Cut(name, "/")
			if !strings.HasPrefix(p, "examples/") || !inFolder {
				wantConfined = false
				break
			}
			if isDefault(name) && !slices.Contains(want, name) {
				want = append(want, name)
			}
		}
		slices.Sort(want)
		if !wantConfined {
			want = nil
		}
		got, confined := confinedExamples(changes, isDefault)
		if confined != wantConfined || !slices.Equal(got, want) {
			t.Fatalf("seed %d (replay: %s=%d): change %q: confinedExamples = %v %v; model %v %v", seed, examplesPathSeedVariable, seed, paths, got, confined, want, wantConfined)
		}
	}
}
