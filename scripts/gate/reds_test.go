package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// redsOfOutput is the red lines of one failed step's printed output.
func redsOfOutput(t *testing.T, set redSet, step, output string) {
	t.Helper()
	w := redsOf(set, step)
	if _, err := fmt.Fprint(w, output); err != nil {
		t.Fatal(err)
	}
	w.Close()
}

// A test red on the base hides no new line in it: the comparison is by
// failure line (kills reds-compare-by-test-name), and a line that only
// moved, to another line number, another shard or another time, is the
// base's line (kills reds-position-sensitive), and so is a path under
// another checkout's folder (kills reds-root-kept): both sides are
// normalised at compare time, each with its own root. The record a run writes
// reads back as the set it was (the base's side of -new-reds).
func TestRedsCompareByFailureLine(t *testing.T) {
	base, head := redSet{}, redSet{}
	redsOfOutput(t, base, "go test ./internal/stage0/stdlib [1/2]",
		"--- FAIL: TestStdGoShareOnlyFalls (0.20s)\n"+
			"    goshare_test.go:45: hmac.keyState has no row\n"+
			"    goshare_test.go:45: sql.pool has no row\n"+
			"    goshare_test.go:47: /w/main/internal/stage0/check/mappedtext.go:77: not inventoried\n"+
			"FAIL\n"+
			"FAIL\tgithub.com/cevr/ergo/internal/stage0/stdlib\t0.31s\n")
	redsOfOutput(t, head, "go test ./internal/stage0/stdlib [2/3]",
		"--- FAIL: TestStdGoShareOnlyFalls (0.42s)\n"+
			"    goshare_test.go:46: hmac.keyState has no row\n"+
			"    goshare_test.go:46: json.isNumber has no row\n"+
			"    goshare_test.go:48: /w/lane/internal/stage0/check/mappedtext.go:77: not inventoried\n"+
			"FAIL\n"+
			"FAIL\tgithub.com/cevr/ergo/internal/stage0/stdlib\t0.29s")
	added, fixed := compareReds(compared(base, "/w/main"), compared(head, "/w/lane"))
	want := redKey("go test ./internal/stage0/stdlib", "TestStdGoShareOnlyFalls", "goshare_test.go:N: json.isNumber has no row")
	if !slices.Equal(added, []string{want}) {
		t.Errorf("new lines %q; want only %q", added, want)
	}
	fixedWant := redKey("go test ./internal/stage0/stdlib", "TestStdGoShareOnlyFalls", "goshare_test.go:N: sql.pool has no row")
	if !slices.Equal(fixed, []string{fixedWant}) {
		t.Errorf("fixed lines %q; want only %q", fixed, fixedWant)
	}
	dir := t.TempDir()
	if err := writeReds(dir, "tree", "fast", "/w/main", base); err != nil {
		t.Fatal(err)
	}
	read, root, err := readReds(filepath.Join(dir, redsSubdir, "tree.fast"))
	if err != nil {
		t.Fatal(err)
	}
	if added, fixed := compareReds(base, read); len(added)+len(fixed) != 0 || root != "/w/main" {
		t.Errorf("the record reads back with %q new and %q fixed, root %q", added, fixed, root)
	}
}

// A test that could not run on either side is no excuse: the same OOM line
// on the base and the head (the wf10-hel land's agree_test fixture) fails
// the gate, while an ordinary assertion identical on both sides stays
// excused. Kills gate-couldnotrun-excused-by-base.
func TestNewRedsNeverExcusesCouldNotRunAgainstBase(t *testing.T) {
	const step = "go test ./internal/stage0/compile [1/9]"
	const fixture = "--- FAIL: TestCompilerCheckAgrees (847.74s)\n" +
		"    agree_test.go:349: checkdump [...]: program /tmp/TestCompilerCheckAgrees1627607991/002/checkdump exceeded its memory limit of 2 GiB (set ERGO_PROGRAM_MEMORY to change it, 0 for none): exit status 2\n" +
		"        fatal error: runtime: cannot allocate memory\n" +
		"    agree_test.go:350: checkdump: output differs\n"
	base, head := redSet{}, redSet{}
	redsOfOutput(t, base, step, fixture)
	redsOfOutput(t, head, step, fixture)
	var out strings.Builder
	if code := redsReport(&out, compared(base, ""), compared(head, ""), "BASE", "record"); code != 1 {
		t.Errorf("exit %d for a crash on both sides; want 1\n%s", code, out.String())
	}
	report := out.String()
	if !strings.Contains(report, "COULD NOT RUN") || !strings.Contains(report, "exceeded its memory limit") {
		t.Errorf("the report names no COULD NOT RUN crash:\n%s", report)
	}
	if strings.Contains(report, "output differs") {
		t.Errorf("an assertion identical on base and head was not excused:\n%s", report)
	}
	// The same comparison without a crash stays excused.
	cleanBase, cleanHead := redSet{}, redSet{}
	redsOfOutput(t, cleanBase, step, "--- FAIL: TestOther (0.10s)\n    other_test.go:9: want 1, got 2\n")
	redsOfOutput(t, cleanHead, step, "--- FAIL: TestOther (0.20s)\n    other_test.go:9: want 1, got 2\n")
	out.Reset()
	if code := redsReport(&out, compared(cleanBase, ""), compared(cleanHead, ""), "BASE", "record"); code != 0 {
		t.Errorf("exit %d for an assertion red on both sides; want 0\n%s", code, out.String())
	}
	// Every kind of non-execution line is one, an assertion is not.
	for _, line := range []string{
		"exceeded its memory limit",
		"fatal error: runtime: cannot allocate memory",
		"fatal error: out of memory",
		"runtime: out of memory",
		"signal: killed",
		"write /x: no space left on device",
		"wait: patched-/goroot/bin/go: no such file or directory",
	} {
		if !couldNotRunLine(line) {
			t.Errorf("couldNotRunLine(%q) = false", line)
		}
	}
	if couldNotRunLine("want 1, got 2") || couldNotRunLine("patched-code.go: no such file") {
		t.Errorf("an ordinary assertion was called a non-execution")
	}
}
