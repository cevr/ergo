package irspike

import (
	"os"
	"path/filepath"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// tailProgram writes GenerateTailReturn(seed) into dir and loads it.
func tailProgram(t *testing.T, seed uint64, dir string) (lower.Unit, string) {
	t.Helper()
	text := GenerateTailReturn(seed)
	file := filepath.Join(dir, "p.ergo")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	u, err := Load(file)
	if err != nil {
		t.Fatalf("seed %d: the program does not check: %v\n%s", seed, err, text)
	}
	return u, text
}

// emitTail lowers u by the IR path with the tail-return pass on or off
// (lower.SetTailReturn) into dir.
func emitTail(t *testing.T, u lower.Unit, on bool, dir string) lower.IRReport {
	t.Helper()
	restore := lower.SetTailReturn(on)
	defer restore()
	rep, err := Emit(u, IR, dir)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// TestIRTailReturnCounts: the IR of the tail-return programs returns some
// calls directly, and with the pass off none (REUSE TAIL-RET). In
// process: the IR report counts them.
//
// Mutants it alone catches: tail-ret-never (no call is returned directly;
// the agreement property still holds), tail-ret-off-ignored (the switch
// off still rewrites).
func TestIRTailReturnCounts(t *testing.T) {
	on, off := 0, 0
	for seed := uint64(1); seed <= 8; seed++ {
		dir := t.TempDir()
		u, _ := tailProgram(t, seed, dir)
		on += emitTail(t, u, true, filepath.Join(dir, "on")).TailReturn
		off += emitTail(t, u, false, filepath.Join(dir, "off")).TailReturn
	}
	if on == 0 || off != 0 {
		t.Errorf("calls returned directly: %d with the pass on, %d off; want some, then none", on, off)
	}
}

// TestIRTailReturnAgrees is TAIL-RET's seeded property: each tail-return
// program prints the same and exits the same with the pass on and off
// (the reference: the IR without the pass). A failing seed prints the
// Ergo source, both outcomes and its replay command.
//
// Mutant it alone catches: tail-ret-other-local (a def's call is returned
// in place of another local the return reads).
//
// It builds Go because the claim is about what the IR bodies do when they
// run, which only the patched compile's machine code shows.
func TestIRTailReturnAgrees(t *testing.T) {
	_, ir := needsBuild(t)
	first, count := envInt("ERGO_TAILRET_SEED", 1), envInt("ERGO_TAILRET_SEEDS", 8)
	tails := 0
	for seed := first; seed < first+count; seed++ {
		dir := t.TempDir()
		u, text := tailProgram(t, seed, dir)
		tails += emitTail(t, u, true, filepath.Join(dir, "on")).TailReturn
		emitTail(t, u, false, filepath.Join(dir, "off"))
		onBin, offBin := filepath.Join(dir, "on.bin"), filepath.Join(dir, "off.bin")
		for _, b := range [][2]string{{"on", onBin}, {"off", offBin}} {
			if _, err := Build(ir, IR, filepath.Join(dir, b[0]), b[1], BuildOptions{}); err != nil {
				t.Fatalf("seed %d: the %s build: %v\n%s", seed, b[0], err, text)
			}
		}
		if a, b := run(t, onBin), run(t, offBin); a != b {
			t.Errorf("seed %d: the tail returns change the program\non:  %+v\noff: %+v\nreplay: ERGO_TAILRET_SEED=%d ERGO_TAILRET_SEEDS=1 go test -run TestIRTailReturnAgrees ./internal/experimental/irspike\n%s", seed, a, b, seed, text)
		}
	}
	if tails == 0 {
		t.Errorf("no seed returned a call directly: the property compares two equal lowerings")
	}
}
