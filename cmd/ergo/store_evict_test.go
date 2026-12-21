package main

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/store"
)

// lastStderr is the standard error of the last cliVerdicts run.
var lastStderr string

// cliVerdicts are the verdict lines of one `ergo test` run of the CLI:
// each obligation's verdict ("ok", "FAIL") by its label, and the ok lines
// a stored proof did not answer (the obligations the run ran and passed);
// a run the store replayed whole ran none.
func cliVerdicts(t *testing.T, bin, root, dir string, args ...string) (verdicts map[string]string, ran []string) {
	t.Helper()
	cmd := exec.Command(bin, append([]string{"test"}, append(args, dir)...)...)
	cmd.Env = append(os.Environ(), build.RootVariable+"="+root)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, _ := cmd.Output()
	lastStderr = stderr.String()
	verdicts = map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		verdict, rest, ok := strings.Cut(line, " ")
		if !ok || verdict != "ok" && verdict != "FAIL" || strings.HasPrefix(rest, "(") {
			continue
		}
		label, _, _ := strings.Cut(rest, " (")
		verdicts[label] = verdict
		if verdict == "ok" && !strings.Contains(rest, "(proof ") {
			ran = append(ran, label)
		}
	}
	if strings.Contains(lastStderr, "cached pass replayed") {
		ran = nil // the run's whole kept answer: it ran nothing
	}
	if len(verdicts) == 0 {
		t.Fatalf("ergo test %s printed no verdict:\n%s", dir, out)
	}
	return verdicts, ran
}

// TestEvictionKeepsTheAnswers is the law that evicting never changes a
// command's answer (STORE-EVICTION item 3), in the form of the default
// run's law (TestDefaultRunIsFreshRun): over a seeded order of the proof
// corpus, each change applied on the last, the CLI's default run of each
// package, then an eviction of the whole store to a cap of 0 (every entry
// no live head reaches goes), then a default run and a --fresh run: the
// two give the same verdicts, and the default run after the eviction runs
// no passing obligation again, since the proofs stay. It builds and runs
// the CLI because what it checks is the store a finished process leaves:
// in a test process the compiler's identity is process-scoped and keeps
// its proofs in memory, so an eviction of the store on disk could not
// reach them. Mutant proof-kind-dead.
func TestEvictionKeepsTheAnswers(t *testing.T) {
	needsBuild(t)
	bin := buildTestCLI(t)
	for seed := uint64(1); seed <= 2; seed++ {
		root, dir := t.TempDir(), t.TempDir()
		files := map[string]string{}
		for name, src := range proofFixture {
			files[name] = src
		}
		writeFiles(t, dir, files)
		var applied []string
		for _, i := range rand.New(rand.NewPCG(seed, 0)).Perm(len(proofEdits)) {
			proofEdits[i].apply(files)
			applied = append(applied, proofEdits[i].name)
			writeFiles(t, dir, files)
			for _, p := range proofPackages {
				pdir := filepath.Join(dir, p)
				before, _ := cliVerdicts(t, bin, root, pdir)
				passed := !slices.Contains(slices.Collect(maps.Values(before)), "FAIL")
				r := store.Evict(root, store.LoadHeads(root), 0)
				got, ran := cliVerdicts(t, bin, root, pdir)
				gotStderr := lastStderr
				fresh, _ := cliVerdicts(t, bin, root, pdir, "--fresh")
				fail := func(format string, args ...any) {
					t.Helper()
					t.Fatalf("seed %d, changes %q, package %s: %s\nevicted %d entries (%d bytes left)\ndefault %v\n--fresh %v", seed, applied, p, fmt.Sprintf(format, args...), len(r.Removed), r.After, got, fresh)
				}
				for name, v := range fresh {
					if got[name] != v {
						fail("%s: default %q after the eviction, --fresh %q", name, got[name], v)
					}
				}
				if len(got) != len(fresh) {
					fail("%d verdicts after the eviction, %d fresh", len(got), len(fresh))
				}
				// A run with a failure keeps no proof of its passes (the default
				// run's rule), so only a passing run's proofs must stay.
				if passed && len(ran) > 0 {
					fail("the eviction took the proofs of %q: they ran again\n%s", ran, gotStderr)
				}
			}
		}
	}
}
