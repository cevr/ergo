package selfhostcheck

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// TestCompilerTaskLawsRun runs the laws of compiler/check/task (capstone
// S3c2) through `ergo test`: a name resolved into an import names that
// import's exported declaration of its own text, through a selector whose
// X is the import, and the program checks to the same resolutions on one
// task and on eight; the ready queue checks every seeded package graph as
// the wave form does, holds the packages that never freeze to the end,
// ends every package task when its caller stops, and its modelled run
// never idles a slot while a package is ready. Mutants of
// compiler/check/task/testdata/mutants.json it alone catches:
// waves-ignore-imports, deps-skip-frozen, result-by-wave-order,
// import-index-unshifted, selector-ignores-shadow, selector-unexported,
// selector-unrecorded, join-drops-ext, take-ignores-threads,
// finish-skips-importers and release-reads-late. StopEndsEveryPackageTask
// guards the Set's ownership of the package tasks, which no edit of
// check/task can break while it still compiles: its mutants are the
// runtime's.
//
// It builds Go because `ergo test` lowers the laws into a test program and
// runs it: the check-time evaluator runs an operation type's laws, not a
// package's top-level laws, so no in-process check runs these.
func TestCompilerTaskLawsRun(t *testing.T) {
	needsBuild(t)
	runCompilerLaws(t, "./check/task")
}

// TestReadyQueueBeatsWavesOnTheCompiler models the check of the
// compiler's own package graph (binddump -model: each package weighted by
// its source bytes) at four slots: the ready queue leaves no slot idle
// while a package is ready, and its run is either at the critical path
// (the bound no schedule on any number of slots beats: ready == path) or
// at most the research's ready-queue run against the wave form's
// (PRIOR_ART.md, Parcel: 96,153 against 129,588 by lines). Mutant it
// alone catches:
// ready-ignores-rank (the lowest ready index first: 0.77 of the waves).
//
// It builds Go because the model reads the compiler's folders, which no
// law or test of Ergo may reach (a test holds no Ambient), through the
// binddump program `ergo run` lowers and runs.
func TestReadyQueueBeatsWavesOnTheCompiler(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	out, err := runCompiler(t, ctx, ergoCLI(t, ctx), "run", "./cmd/binddump", "--", "-threads", "4", "-model", ".", "compiler")
	if err != nil {
		t.Fatalf("binddump -model in compiler/: %v\n%s", err, out)
	}
	var packages, threads, ready, idle, waves, wavesIdle, path, total int
	line := strings.TrimSpace(out[strings.LastIndex(strings.TrimSpace(out), "\n")+1:])
	if _, err := fmt.Sscanf(line, "packages %d threads %d ready %d idle %d waves %d wavesidle %d path %d total %d",
		&packages, &threads, &ready, &idle, &waves, &wavesIdle, &path, &total); err != nil {
		t.Fatalf("binddump -model printed %q: %v", out, err)
	}
	if packages < 100 || idle != 0 || ready < path || ready > path && ready*129588 > waves*96153 {
		t.Fatalf("the ready queue's modelled run of the compiler at 4 slots: %s (want idle 0 and ready == path or ready/waves <= 96153/129588)", line)
	}
}
