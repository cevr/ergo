package irspike

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lower/ownrun"
)

// TestIRGuaranteeModel holds the IR build to the reference model of the
// dynamic guarantees together (LANG-HEALTH unit 5, IR-GUARANTEE-MODEL):
// each seed of ownrun.Guarantees is one program built by the IR path and
// run, and its output must be the model's, line for line:
//
//   - releases run last acquired first, on every exit (normal end, return,
//     a break or continue that ends an iteration's scope, a typed failure,
//     a defect, a stop: resources R5), and an exit action
//     (scope.OnExit) is on the same list as its frame's owned values
//     (runtime.md Exit actions 5);
//   - a defect in a release or an exit action is recovered: the rest of
//     the list still runs and the program ends with the defect (Exit
//     causes 4; the run's "defect" line);
//   - a masked region is not interrupted: a release or exit action that
//     runs while the stop is pending runs its polling loop to the end and
//     prints (I2);
//   - a stop is seen at a back edge: the stopped task spins in a loop only
//     the stop ends (ownrun's spin1..spin4: an iteration that ends in an
//     if that breaks or returns, one that continues, a counted loop), so
//     a missing poll hangs, and the run's deadline names it (I1).
//
// TestOwnershipRunModel (lower) runs the same generator's releases on the
// text path; this test is its IR twin and adds the stops, masks and exit
// actions. The functions the guarantees live in (each spinK a stop case
// calls, and Close) must have IR bodies; run may fall back to the text
// body while the IR refuses owned locals (census G2), which the test logs.
//
// It builds Go because the question is the patched compiler's code for
// the IR bodies on their stop, defect and release paths, which no
// in-process check runs.
//
// Mutants it catches that no other test does (irspike mutants.json):
// ir-guar-poll-after-if (an iteration that ends in an if gets no back-edge
// poll: spin1 and spin4 hang), ir-guar-if-terminates-without-else (an if
// with no else whose arm returns counts as terminating, so the poll after
// it is dropped: spin4 hangs) and ir-guar-close-unmasked (a checked
// Close's IR body runs outside v1.Release: its loop sees the pending stop
// and its line is lost). Each survives TestIRContinuePolls,
// TestIRTextRepros and TestIRMatchesSource.
//
// Replay: ERGO_IRSPIKE_SEED=N ERGO_IRSPIKE_SEEDS=1 go test -run
// '^TestIRGuaranteeModel$' ./internal/experimental/irspike
func TestIRGuaranteeModel(t *testing.T) {
	_, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 24)
	reached := map[string]bool{}
	runIR := 0
	for seed := first; seed < first+count; seed++ {
		src, want := ownrun.Guarantees(int(seed))
		replay := fmt.Sprintf("replay: ERGO_IRSPIKE_SEED=%d ERGO_IRSPIKE_SEEDS=1 go test -run '^TestIRGuaranteeModel$' ./internal/experimental/irspike", seed)
		dir := t.TempDir()
		file := filepath.Join(dir, "p.ergo")
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		u, err := Load(file)
		if err != nil {
			t.Fatalf("seed %d: the program does not check: %v\n%s\n%s", seed, err, numberedSrc(src), replay)
		}
		rep, err := Emit(u, IR, filepath.Join(dir, "ir"))
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, replay)
		}
		var need []string
		for k := 1; k <= 4; k++ {
			if strings.Contains(src, fmt.Sprintf("spin%d(n)", k)) {
				need = append(need, fmt.Sprintf("spin%d", k))
				reached[fmt.Sprintf("spin%d", k)] = true
			}
		}
		if strings.Contains(src, "Close(r Res)") && strings.Contains(want, "close ") {
			need = append(need, "Res.Close") // Close(r Res)'s Go name
		}
		for _, f := range need {
			if !slices.Contains(rep.IR, f) {
				t.Fatalf("seed %d: %s has no IR body (IR bodies %v, fallbacks %v)\n%s", seed, f, rep.IR, fallbacks(rep.Fallback), replay)
			}
		}
		if slices.Contains(rep.IR, "run") {
			runIR++
		}
		bin := filepath.Join(dir, "ir.bin")
		if _, err := Build(ir, IR, filepath.Join(dir, "ir"), bin, BuildOptions{}); err != nil {
			t.Fatalf("seed %d: the IR build fails: %v\n%s", seed, err, replay)
		}
		o := execBounded(t, []string{bin}, dir, []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH")}, "")
		got := o.stdout
		switch o.exit {
		case 0:
		case 2:
			got += "defect\n"
		default:
			got += fmt.Sprintf("exit %d\n", o.exit)
		}
		if got != want {
			t.Fatalf("seed %d: the IR build and the model differ\n%s\ngot:\n%s\nwant:\n%s\nstderr: %s\nIR bodies %v\n%s", seed, numberedSrc(src), got, want, o.stderr, rep.IR, replay)
		}
		_, after, stop := strings.Cut(want, "stopping\n") // what runs once the stop is pending
		for _, mark := range []struct {
			key string
			hit bool
		}{
			{"exit action", strings.Contains(src, "scope.OnExit")},
			{"exit action defect", strings.Contains(src, "Unreachable(\"exit")},
			{"exit action that polls", strings.Contains(src, "j = (j * 31 + ") && strings.Contains(src, "scope.OnExit")},
			{"release after a stop", stop && strings.Contains(after, "close ")},
			{"exit action after a stop", stop && strings.Contains(after, "exit ")},
			{"defect", strings.HasSuffix(want, "defect\n")},
			{"failure", strings.Contains(want, "failure\n")},
		} {
			if mark.hit {
				reached[mark.key] = true
			}
		}
	}
	t.Logf("run has an IR body in %d of %d seeds (the rest fall back to its text body)", runIR, count)
	if count < 24 {
		return
	}
	for _, key := range []string{"spin1", "spin2", "spin3", "spin4", "exit action", "exit action defect", "exit action that polls", "release after a stop", "exit action after a stop", "defect", "failure"} {
		if !reached[key] {
			t.Errorf("no seed of %d..%d reaches %s: the property proves nothing about it", first, first+count-1, key)
		}
	}
}

// fallbacks is a report's fallback reasons, sorted.
func fallbacks(m map[string]int) []string {
	var out []string
	for k, v := range m {
		out = append(out, fmt.Sprintf("%s: %d", k, v))
	}
	sort.Strings(out)
	return out
}

// numberedSrc is src with line numbers.
func numberedSrc(src string) string {
	var b strings.Builder
	for i, l := range strings.Split(src, "\n") {
		fmt.Fprintf(&b, "%3d  %s\n", i+1, l)
	}
	return b.String()
}
