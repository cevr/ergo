package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

func runMutantsTextInProc(t *testing.T, args ...string) (string, int) {
	t.Helper()
	opts, err := parseFileOptions("test", append([]string{"--mutants"}, args...))
	if err != nil {
		t.Fatalf("parseFileOptions(%v): %v", args, err)
	}
	var stdout, stderr bytes.Buffer
	runErr := mutantsTestCommand(opts, &stdout, &stderr)
	return stdout.String(), exitCode(runErr)
}

func TestMutantsDerivedFlagsValidation(t *testing.T) {
	if _, err := parseFileOptions("test", []string{"--derived", "."}); err == nil {
		t.Fatalf("expected error for --derived without --mutants")
	}
	if _, err := parseFileOptions("test", []string{"--mutants", "--strict", "."}); err == nil {
		t.Fatalf("expected error for --strict with --mutants without --derived")
	}
	opts, err := parseFileOptions("test", []string{"--mutants", "--derived", "--strict", "."})
	if err != nil {
		t.Fatalf("expected --mutants --derived --strict to parse cleanly, got %v", err)
	}
	if !opts.mutants || !opts.derived || !opts.strict {
		t.Fatalf("expected flags set, got %+v", opts)
	}
}

func TestMutantsDerivedOffByDefault(t *testing.T) {
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module offbydefault\n")
	smokeWrite(t, dir, "lib.ergo", `func Less(a int, b int) bool {
	a < b
}

law LessAntiSym(a int, b int) {
	!(Less(a, b) && Less(b, a))
}
`)
	smokeWrite(t, dir, filepath.Join("testdata", "mutants.json"), `{
  "about": "off by default fixture",
  "mutants": [
    {
      "name": "hand-less-true",
      "file": "lib.ergo",
      "decl": "Less",
      "from": "a < b",
      "to": "true",
      "killers": []
    }
  ]
}
`)
	rep, code := runMutantsInProc(t, "--fresh", dir)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (%+v)", code, rep)
	}
	if rep.DerivedMode || rep.DerivedGenerated != 0 {
		t.Fatalf("expected derived off by default, got DerivedMode=%v Generated=%d", rep.DerivedMode, rep.DerivedGenerated)
	}
	for _, v := range rep.Results {
		if v.Derived {
			t.Fatalf("unexpected derived verdict when --derived not passed: %+v", v)
		}
	}
}

func TestMutantsDerivedNoLedgerRequired(t *testing.T) {
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module noledger\n")
	smokeWrite(t, dir, "lib.ergo", `func IsPos(x int) bool {
	x > 0
}

law PosSign(x int) {
	IsPos(x) == (x > 0)
}

test TestIsPosBoundary {
	assert !IsPos(0)
	assert IsPos(1)
}
`)
	// No testdata/mutants.json at all!
	rep, code := runMutantsInProc(t, "--fresh", "--derived", "--strict", dir)
	if code != 0 {
		t.Fatalf("expected exit 0 when all derived mutants in law-covered decl are killed, got %d (%+v)", code, rep)
	}
	if !rep.DerivedMode || rep.DerivedGenerated == 0 {
		t.Fatalf("expected derived mutants generated without ledger, got %+v", rep)
	}
	if rep.DerivedInvalid != 0 {
		t.Fatalf("expected 0 invalid derived mutants, got %d", rep.DerivedInvalid)
	}
	if rep.DerivedKilled == 0 {
		t.Fatalf("expected derived mutants killed, got %+v", rep)
	}
	if rep.DerivedLawSurvived != 0 {
		t.Fatalf("expected 0 law-covered survivors, got %+v", rep)
	}
}

func TestMutantsDerivedStrictAndLawFindings(t *testing.T) {
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module weaklaw\n")
	// WeakLaw calls Clamp with x > 10 only, so changing `x < 0` to `x <= 0` survives!
	// Uncovered has NO law covering it, so its survivors must NOT fail --strict.
	smokeWrite(t, dir, "lib.ergo", `func Clamp(x int) int {
	if x < 0 {
		return 0
	}
	x
}

func Uncovered(a int, b int) bool {
	a < b
}

law WeakClampLaw(x int where x > 10 && x < 100) {
	Clamp(x) == x
}
`)
	// Without --strict: exit 0, and a derived mutant that survives in a declaration a law covers is reported as FINDING.
	rep, code := runMutantsInProc(t, "--fresh", "--derived", dir)
	if code != 0 {
		t.Fatalf("expected exit 0 without --strict, got %d (%+v)", code, rep)
	}
	if rep.DerivedInvalid != 0 {
		t.Fatalf("expected 0 invalid derived mutants, got %d", rep.DerivedInvalid)
	}
	if rep.DerivedLawSurvived == 0 {
		t.Fatalf("expected surviving derived mutant in law-covered Clamp, got %+v", rep)
	}
	foundClampFinding := false
	foundUncoveredNonLaw := false
	for _, v := range rep.Results {
		if v.Derived && v.Decl == "Clamp" && v.Status == mutantSurvived && v.LawCovered {
			foundClampFinding = true
		}
		if v.Derived && v.Decl == "Uncovered" && v.Status == mutantSurvived && !v.LawCovered {
			foundUncoveredNonLaw = true
		}
	}
	if !foundClampFinding {
		t.Fatalf("expected surviving law-covered derived mutant in Clamp, got %+v", rep.Results)
	}
	if !foundUncoveredNonLaw {
		t.Fatalf("expected surviving non-law derived mutant in Uncovered, got %+v", rep.Results)
	}

	// Text output must print a FINDING naming decl, operator, and line.
	text, textCode := runMutantsTextInProc(t, "--fresh", "--derived", dir)
	if textCode != 0 {
		t.Fatalf("expected text exit 0 without --strict, got %d\n%s", textCode, text)
	}
	if !strings.Contains(text, "FINDING") || !strings.Contains(text, "Clamp") || !strings.Contains(text, "cmp-swap") {
		t.Fatalf("expected FINDING naming Clamp and cmp-swap in text output:\n%s", text)
	}

	// With --strict: exit 1, because a derived mutant survived in Clamp, which a law covers.
	repStrict, strictCode := runMutantsInProc(t, "--fresh", "--derived", "--strict", dir)
	if strictCode != 1 {
		t.Fatalf("expected exit 1 with --derived --strict on law-covered survivor, got %d (%+v)", strictCode, repStrict)
	}

	// Now strengthen WeakClampLaw so Clamp's derived mutants are all killed, while Uncovered still has NO law.
	smokeWrite(t, dir, "lib.ergo", `func Clamp(x int) int {
	if x < 0 {
		return 0
	}
	x
}

func Uncovered(a int, b int) bool {
	a < b
}

law StrongClampLaw(x int) {
	let c = Clamp(x)
	if x < 0 {
		assert c == 0
	} else {
		assert c == x
	}
}

test TestClampZero {
	assert Clamp(0) == 0
	assert Clamp(-1) == 0
	assert Clamp(1) == 1
}
`)
	// Note: for Clamp, `x < 0` and `x <= 0` both return 0 at x == 0 (an equivalent mutant there);
	// so a boundary function with no equivalent mutant shows strict exit 0 once every mutant of a declaration a law covers dies.
	smokeWrite(t, dir, "lib.ergo", `func IsStrictPos(x int) bool {
	x > 0
}

func Uncovered(a int, b int) bool {
	a < b
}

law StrictPosLaw(x int) {
	IsStrictPos(x) == (x > 0)
}

test TestStrictPosBoundary {
	assert !IsStrictPos(0)
	assert IsStrictPos(1)
}
`)
	repClean, cleanCode := runMutantsInProc(t, "--fresh", "--derived", "--strict", dir)
	if cleanCode != 0 {
		t.Fatalf("expected exit 0 with --derived --strict when only non-law Uncovered has survivors, got %d (%+v)", cleanCode, repClean)
	}
	if repClean.DerivedLawSurvived != 0 {
		t.Fatalf("expected 0 law-covered survivors, got %+v", repClean)
	}
	if repClean.DerivedSurvived == 0 {
		t.Fatalf("expected non-law survivors in Uncovered, got %+v", repClean)
	}
}

func TestMutantsDerivedDuplicateDetection(t *testing.T) {
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module dupcheck\n")
	smokeWrite(t, dir, "lib.ergo", `func InRange(x int, hi int) bool {
	x < hi
}

law InRangeLaw(x int, hi int) {
	InRange(x, hi) == (x < hi)
}
`)
	// Row 1 ("dup-cmp-swap") duplicates the derived cmp-swap `x < hi` -> `x <= hi`.
	// Row 2 ("semantic-always-true") is a semantic hand row (`true`) NOT produced by derived operators
	// (return-zero produces `false`, cmp-swap produces `x <= hi`).
	smokeWrite(t, dir, filepath.Join("testdata", "mutants.json"), `{
  "about": "duplicate detection fixture",
  "mutants": [
    {
      "name": "dup-cmp-swap",
      "file": "lib.ergo",
      "decl": "InRange",
      "from": "x < hi",
      "to": "x <= hi",
      "killers": []
    },
    {
      "name": "semantic-always-true",
      "file": "lib.ergo",
      "decl": "InRange",
      "from": "x < hi",
      "to": "true",
      "killers": []
    }
  ]
}
`)
	rep, code := runMutantsInProc(t, "--fresh", "--derived", dir)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (%+v)", code, rep)
	}
	if len(rep.Duplicates) != 1 {
		t.Fatalf("expected exactly 1 duplicate (dup-cmp-swap), got %d: %+v", len(rep.Duplicates), rep.Duplicates)
	}
	dup := rep.Duplicates[0]
	if dup.HandRow != "dup-cmp-swap" || dup.Operator != "cmp-swap" || dup.Decl != "InRange" {
		t.Fatalf("unexpected duplicate record: %+v", dup)
	}
	// Verify text output also reports the duplicate clearly.
	text, _ := runMutantsTextInProc(t, "--fresh", "--derived", dir)
	if !strings.Contains(text, "duplicate dup-cmp-swap") || strings.Contains(text, "duplicate semantic-always-true") {
		t.Fatalf("unexpected duplicate lines in text report:\n%s", text)
	}
}

func TestMutantsDerivedWarmCache(t *testing.T) {
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module derivedcache\n")
	smokeWrite(t, dir, "lib.ergo", `func IsPos(x int) bool {
	x > 0
}

law PosLaw(x int) {
	IsPos(x) == (x > 0)
}
`)
	smokeWrite(t, dir, "unrelated.ergo", `func Helper(n int) int {
	n + 1
}
`)
	// Cold run populates both viability cache and killer verdict cache.
	cold, code := runMutantsInProc(t, "--derived", filepath.Join(dir, "lib.ergo"))
	if code != 0 {
		t.Fatalf("cold run exit %d: %+v", code, cold)
	}
	if cold.DerivedKilled == 0 || cold.DerivedCached != 0 {
		t.Fatalf("expected cold derived kills with 0 cached, got killed=%d cached=%d", cold.DerivedKilled, cold.DerivedCached)
	}

	// Warm run must hit cache for every killed derived mutant.
	warm, code := runMutantsInProc(t, "--derived", filepath.Join(dir, "lib.ergo"))
	if code != 0 {
		t.Fatalf("warm run exit %d: %+v", code, warm)
	}
	if warm.DerivedKilled != cold.DerivedKilled || warm.DerivedCached != cold.DerivedKilled {
		t.Fatalf("expected full warm cache reuse (%d/%d), got killed=%d cached=%d", cold.DerivedKilled, cold.DerivedKilled, warm.DerivedKilled, warm.DerivedCached)
	}

	// Edit unrelated.ergo: IsPos and PosLaw digests are unchanged, so killer verdicts stay cached!
	if err := os.WriteFile(filepath.Join(dir, "unrelated.ergo"), []byte("func Helper(n int) int {\n\tn + 2\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	afterEdit, code := runMutantsInProc(t, "--derived", filepath.Join(dir, "lib.ergo"))
	if code != 0 {
		t.Fatalf("after-edit run exit %d: %+v", code, afterEdit)
	}
	if afterEdit.DerivedCached != cold.DerivedKilled {
		t.Fatalf("expected derived killer verdicts to stay cached after unrelated edit, got cached=%d want=%d", afterEdit.DerivedCached, cold.DerivedKilled)
	}
}

func TestMutantsTimeoutKillsProcessGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix process group test")
	}
	// 1. Direct process-group test: child spawns a long-running grandchild and
	// prints its PID. On timeout, runBoundedChild must kill BOTH child and
	// grandchild before returning.
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	// The bound ends once the grandchild runs (its pid is written), the
	// event a timeout stands for, so no fixed time decides the verdict.
	// The grandchild sleeps longer than any test deadline so it can only
	// exit when the process group is killed.
	cmd := exec.Command("sh", "-c", "sleep 86400 >/dev/null 2>&1 & echo $! > "+pidFile+".tmp; mv "+pidFile+".tmp "+pidFile+"; wait")
	t.Cleanup(func() {
		if cmd.Process != nil && cmd.Process.Pid > 1 {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		testwait.Until(t, func() bool { _, err := os.Stat(pidFile); return err == nil })
		cancel()
	}()
	err := runBoundedChild(ctx, cmd, 0)
	if err != context.Canceled {
		t.Fatalf("expected the bound's end (context.Canceled), got %v", err)
	}
	raw, rerr := os.ReadFile(pidFile)
	if rerr != nil {
		t.Fatalf("grandchild pid file missing: %v", rerr)
	}
	gpid, perr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if perr != nil || gpid <= 1 {
		t.Fatalf("bad grandchild pid %q: %v", string(raw), perr)
	}
	pgid := cmd.Process.Pid
	// The SIGKILLed process group ends when kill(-pgid, 0) says ESRCH or,
	// under a subreaper that holds killed children as zombies until the
	// test binary exits, no non-zombie process of the group lives.
	testwait.Until(t, func() bool {
		return !processAlive(gpid) && !processGroupAlive(pgid)
	})
	if processGroupAlive(pgid) || processAlive(gpid) {
		kerr := syscall.Kill(-pgid, 0)
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		_ = syscall.Kill(gpid, syscall.SIGKILL)
		t.Fatalf("hung waiting for process group %d (grandchild %d) to exit after timeout: kill(-pgid, 0)=%v", pgid, gpid, kerr)
	}

	// 2. End-to-end infinite-loop derived mutant test: dropping `n = n - 1`
	// causes an infinite loop; runner must time out cleanly and classify
	// unjudged without hanging or leaking processes.
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	t.Setenv("ERGO_MUTANT_TIMEOUT", "1s")
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module infloop\n")
	smokeWrite(t, dir, "loop.ergo", `func CountDown(x int) int {
	let mut n = x
	if n < 0 {
		n = 0
	}
	let mut steps = 0
	for n > 0 {
		steps = steps + 1
		n = n - 1
	}
	steps
}

test TestCountDown {
	assert CountDown(3) == 3
}
`)
	rep, code := runMutantsInProc(t, "--fresh", "--derived", "--run", "drop-stmt", dir)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (%+v)", code, rep)
	}
	foundTimeout := false
	for _, v := range rep.Results {
		if v.Derived && v.Decl == "CountDown" && v.Operator == "drop-stmt" && v.Status == mutantUnjudged && strings.Contains(v.Detail, "timed out") {
			foundTimeout = true
		}
	}
	if !foundTimeout {
		t.Fatalf("expected timed-out infinite-loop mutant classified as unjudged, got %+v", rep.Results)
	}
}

func processAlive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			return false
		}
		if idx := strings.LastIndexByte(string(data), ')'); idx >= 0 && idx+2 < len(data) {
			state := data[idx+2]
			if state == 'Z' || state == 'X' {
				return false
			}
		}
	}
	return true
}

func processGroupAlive(pgid int) bool {
	if pgid <= 1 {
		return false
	}
	if err := syscall.Kill(-pgid, 0); err != nil {
		return false
	}
	if runtime.GOOS != "linux" {
		return true
	}
	// Under a Linux subreaper (such as scripts/mutants), exited members of
	// the group stay zombies until the subreaper reaps them after this test
	// exits, so kill(-pgid, 0) returns nil until we filter out Z/X states.
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return true
	}
	want := strconv.Itoa(pgid)
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 1 {
			continue
		}
		data, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		idx := strings.LastIndexByte(string(data), ')')
		if idx < 0 {
			continue
		}
		fields := strings.Fields(string(data[idx+1:]))
		if len(fields) >= 3 && fields[2] == want && fields[0] != "Z" && fields[0] != "X" {
			return true
		}
	}
	return false
}

func TestMutantsDerivedIndexesOnlyTheReverseClosure(t *testing.T) {
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module revclosure\n")
	// 1. dep: imported by target and unrelated; does not import target.
	smokeWrite(t, dir, filepath.Join("dep", "dep.ergo"), `func Base(x int) int {
	x + 1
}
`)
	// 2. target: imports dep; exports IsPos; has BasePositive law whose name
	// collides with unrelated's law so any indexing of unrelated would show up
	// in weaken-law-premise CoveringLaws.
	smokeWrite(t, dir, filepath.Join("target", "target.ergo"), `import revclosure/dep

func IsPos(x int) bool {
	dep.Base(x) > 1
}

law BasePositive(x int where x > 0 && x < 100) {
	dep.Base(x) > 1
}
`)
	// 3. direct: directly imports target and covers IsPos with a killer law.
	smokeWrite(t, dir, filepath.Join("direct", "direct.ergo"), `import revclosure/target

func Check(x int) bool {
	target.IsPos(x)
}

law DirectIsPos(x int) {
	Check(x) == (x > 0)
}
`)
	// 4. transitive: imports direct (transitively importing target), with a
	// leading block comment before its import.
	smokeWrite(t, dir, filepath.Join("transitive", "transitive.ergo"), `/* transitive importer */
import revclosure/direct

law TransitiveIsPos(x int) {
	direct.Check(x) == (x > 0)
}
`)
	// 5. unrelated: does NOT import target, has a same-named law BasePositive.
	smokeWrite(t, dir, filepath.Join("unrelated", "unrelated.ergo"), `import revclosure/dep

law BasePositive(x int) {
	dep.Base(x) == x + 1
}
`)

	rep, code := runMutantsInProc(t, "--fresh", "--derived", filepath.Join(dir, "target"))
	if code != 0 {
		t.Fatalf("expected exit 0, got %d (%+v)", code, rep)
	}
	// Reverse closure of target is {target, direct, transitive}: 1 + 2 = 3 packages.
	const wantMax = 1 + 2
	if rep.IndexedPackages == 0 || rep.IndexedPackages > wantMax {
		t.Fatalf("indexed %d packages, want between 1 and %d (1 target + 2 importers)", rep.IndexedPackages, wantMax)
	}
	killedByImporter := false
	transitiveCovered := false
	sawBasePositivePremise := false
	for _, v := range rep.Results {
		if !v.Derived {
			continue
		}
		for _, cl := range v.CoveringLaws {
			if strings.Contains(cl, "unrelated") {
				t.Fatalf("unrelated package law %q covered mutant %+v", cl, v)
			}
			if v.Decl == "IsPos" && strings.Contains(cl, "transitive:law:TransitiveIsPos") {
				transitiveCovered = true
			}
		}
		for _, rb := range v.ReachedBy {
			if strings.Contains(rb, "unrelated") {
				t.Fatalf("unrelated package law %q reached mutant %+v", rb, v)
			}
		}
		if strings.Contains(v.Killer, "unrelated") {
			t.Fatalf("unrelated package law %q killed mutant %+v", v.Killer, v)
		}
		if v.Decl == "BasePositive" && v.Operator == "weaken-law-premise" {
			sawBasePositivePremise = true
		}
		if v.Decl == "IsPos" && v.Status == mutantKilled && (strings.Contains(v.Killer, "direct:law:DirectIsPos") || strings.Contains(v.Killer, "transitive:law:TransitiveIsPos")) {
			killedByImporter = true
		}
	}
	if !killedByImporter {
		t.Fatalf("expected at least one derived mutant in IsPos killed by importing package law, got %+v", rep.Results)
	}
	if !transitiveCovered {
		t.Fatalf("expected transitive importer law to cover IsPos, got %+v", rep.Results)
	}
	if !sawBasePositivePremise {
		t.Fatalf("expected weaken-law-premise mutant for BasePositive, got %+v", rep.Results)
	}
}
