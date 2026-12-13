package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runMutantsInProc(t *testing.T, args ...string) (mutantReport, int) {
	t.Helper()
	opts, err := parseFileOptions("test", append([]string{"--mutants", "--json"}, args...))
	if err != nil {
		t.Fatalf("parseFileOptions(%v): %v", args, err)
	}
	var stdout, stderr bytes.Buffer
	runErr := mutantsTestCommand(opts, &stdout, &stderr)
	code := exitCode(runErr)
	var rep mutantReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal report (exit %d, stderr=%q, stdout=%q): %v", code, stderr.String(), stdout.String(), err)
	}
	return rep, code
}

func verdictByName(t *testing.T, rep mutantReport, name string) mutantVerdict {
	t.Helper()
	for _, v := range rep.Results {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("mutant %q not found in report %+v", name, rep.Results)
	return mutantVerdict{}
}

func writeMutantFixtureModule(t *testing.T, dir string) {
	t.Helper()
	smokeWrite(t, dir, "ergo.mod", "module sample\n")
	smokeWrite(t, dir, "lib.ergo", `func Add(a int, b int) int {
	a + b
}

func Sub(a int, b int) int {
	a - b
}

func Unused(x int) int {
	x + 1
}

law AddCommutes(a int, b int) {
	Add(a, b) == Add(b, a)
}

test TestAdd {
	assert Add(2, 3) == 5
}

test TestSub {
	assert Sub(7, 2) == 5
}
`)
	smokeWrite(t, dir, "unrelated.ergo", `func Unrelated(x int) int {
	x + 10
}
`)
	ledger := `{
  "about": "sample fixture ledger",
  "mutants": [
    {
      "name": "m-add-killed",
      "file": "lib.ergo",
      "decl": "Add",
      "from": "a + b",
      "to": "a - b",
      "rule": "Add sums its arguments",
      "killers": []
    },
    {
      "name": "m-sub-killed",
      "file": "lib.ergo",
      "decl": "Sub",
      "from": "a - b",
      "to": "a + b",
      "rule": "Sub subtracts b from a",
      "killers": [".:TestSub"]
    },
    {
      "name": "m-unused-survived",
      "file": "lib.ergo",
      "decl": "Unused",
      "from": "x + 1",
      "to": "x + 2",
      "rule": "Unused adds one",
      "killers": []
    },
    {
      "name": "m-invalid-type",
      "file": "lib.ergo",
      "decl": "Add",
      "from": "a + b",
      "to": "\"wrong\"",
      "rule": "type error makes row invalid",
      "killers": []
    },
    {
      "name": "m-invalid-apply",
      "file": "lib.ergo",
      "decl": "Add",
      "from": "not present",
      "to": "x",
      "rule": "missing from makes row invalid",
      "killers": []
    },
    {
      "name": "m-go-skipped",
      "file": "other.go",
      "from": "x",
      "to": "y",
      "rule": "Go row skipped by native Ergo runner",
      "killers": []
    }
  ]
}
`
	smokeWrite(t, dir, "testdata/mutants.json", ledger)
}

func TestMutantsRunnerEndToEndAndCache(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	dir := t.TempDir()
	writeMutantFixtureModule(t, dir)

	libPath := filepath.Join(dir, "lib.ergo")
	origLib, err := os.ReadFile(libPath)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Cold run of the two killable rows.
	rep, code := runMutantsInProc(t, "--fresh", "--run", "^m-(add|sub)-killed$", dir)
	if code != 0 || rep.Killed != 2 || rep.Cached != 0 || rep.Survived != 0 || rep.Invalid != 0 {
		t.Fatalf("cold run: exit %d rep %+v", code, rep)
	}
	if v := verdictByName(t, rep, "m-add-killed"); v.Status != mutantKilled || v.Cached || v.Runner != "eval" {
		t.Fatalf("m-add-killed cold: %+v", v)
	}
	if v := verdictByName(t, rep, "m-sub-killed"); v.Status != mutantKilled || v.Cached {
		t.Fatalf("m-sub-killed cold: %+v", v)
	}
	// Verify ZERO disk writes to source files.
	afterLib, err := os.ReadFile(libPath)
	if err != nil || !bytes.Equal(origLib, afterLib) {
		t.Fatalf("in-memory overlay modified disk file!")
	}

	// 2. Warm run: both rows must hit the reach-digest cache.
	rep, code = runMutantsInProc(t, "--run", "^m-(add|sub)-killed$", dir)
	if code != 0 || rep.Killed != 2 || rep.Cached != 2 {
		t.Fatalf("warm run: exit %d rep %+v; want 2 killed, 2 cached", code, rep)
	}

	// 3. Edit an UNRELATED .ergo file by 1 line: 0 cached rows may re-run!
	smokeWrite(t, dir, "unrelated.ergo", "func Unrelated(x int) int {\n\tx + 99\n}\n")
	rep, code = runMutantsInProc(t, "--run", "^m-(add|sub)-killed$", dir)
	if code != 0 || rep.Killed != 2 || rep.Cached != 2 {
		t.Fatalf("after unrelated 1-line edit: exit %d rep %+v; want 2 killed, 2 cached (0 re-runs)", code, rep)
	}

	// 4. Edit the mutated declaration Add (keeping from valid): only m-add-killed invalidates!
	editedAdd := strings.Replace(string(origLib), "func Add(a int, b int) int {\n\ta + b\n}", "func Add(a int, b int) int {\n\tlet z = 0\n\tz + a + b\n}", 1)
	smokeWrite(t, dir, "lib.ergo", editedAdd)
	rep, code = runMutantsInProc(t, "--run", "^m-(add|sub)-killed$", dir)
	if code != 0 || rep.Killed != 2 || rep.Cached != 1 {
		t.Fatalf("after editing Add: exit %d rep %+v; want 2 killed, 1 cached", code, rep)
	}
	if v := verdictByName(t, rep, "m-add-killed"); v.Cached {
		t.Fatalf("m-add-killed should have invalidated after editing Add: %+v", v)
	}
	if v := verdictByName(t, rep, "m-sub-killed"); !v.Cached {
		t.Fatalf("m-sub-killed should stay cached after editing Add: %+v", v)
	}

	// 5. Edit killer TestSub: only m-sub-killed invalidates!
	editedSubTest := strings.Replace(editedAdd, "assert Sub(7, 2) == 5", "assert Sub(9, 4) == 5", 1)
	smokeWrite(t, dir, "lib.ergo", editedSubTest)
	rep, code = runMutantsInProc(t, "--run", "^m-(add|sub)-killed$", dir)
	if code != 0 || rep.Killed != 2 || rep.Cached != 1 {
		t.Fatalf("after editing TestSub: exit %d rep %+v; want 2 killed, 1 cached", code, rep)
	}
	if v := verdictByName(t, rep, "m-add-killed"); !v.Cached {
		t.Fatalf("m-add-killed should stay cached after editing TestSub: %+v", v)
	}
	if v := verdictByName(t, rep, "m-sub-killed"); v.Cached {
		t.Fatalf("m-sub-killed should invalidate after editing TestSub: %+v", v)
	}

	// 6. Changing a row's edit (to) must invalidate its cache key.
	ledgerPath := filepath.Join(dir, "testdata", "mutants.json")
	ledgerBytes, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatal(err)
	}
	changedLedger := strings.Replace(string(ledgerBytes), `"to": "a + b"`, `"to": "a + b + 1"`, 1)
	smokeWrite(t, dir, "testdata/mutants.json", changedLedger)
	rep, code = runMutantsInProc(t, "--run", "^m-sub-killed$", dir)
	if code != 0 || rep.Killed != 1 || rep.Cached != 0 {
		t.Fatalf("after changing row edit to: exit %d rep %+v; want 1 killed, 0 cached", code, rep)
	}

	// 7. --fresh bypasses stored verdicts.
	rep, code = runMutantsInProc(t, "--fresh", "--run", "^m-sub-killed$", dir)
	if code != 0 || rep.Killed != 1 || rep.Cached != 0 {
		t.Fatalf("--fresh run: exit %d rep %+v; want 1 killed, 0 cached", code, rep)
	}

	// 8. Full ledger: invalid, survived, and skipped rows classified accurately and never cached.
	smokeWrite(t, dir, "lib.ergo", string(origLib))
	smokeWrite(t, dir, "testdata/mutants.json", string(ledgerBytes))
	rep, code = runMutantsInProc(t, dir)
	if code != 1 {
		t.Fatalf("full ledger with survived+invalid: exit %d, want 1", code)
	}
	if v := verdictByName(t, rep, "m-invalid-type"); v.Status != mutantInvalid {
		t.Fatalf("m-invalid-type: got %+v, want invalid", v)
	}
	if v := verdictByName(t, rep, "m-invalid-apply"); v.Status != mutantInvalid {
		t.Fatalf("m-invalid-apply: got %+v, want invalid", v)
	}
	if v := verdictByName(t, rep, "m-unused-survived"); v.Status != mutantSurvived || v.Cached {
		t.Fatalf("m-unused-survived: got %+v, want uncached survived", v)
	}
	if v := verdictByName(t, rep, "m-go-skipped"); v.Status != mutantSkipped {
		t.Fatalf("m-go-skipped: got %+v, want skipped", v)
	}
}

func TestMutantsRunnerRedBaselineIsUnjudged(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module redbase\n")
	smokeWrite(t, dir, "lib.ergo", `func Inc(x int) int {
	x + 1
}

test TestBroken {
	assert Inc(1) == 999
}
`)
	smokeWrite(t, dir, "testdata/mutants.json", `{
  "about": "red baseline fixture",
  "mutants": [
    {
      "name": "m-inc-red-base",
      "file": "lib.ergo",
      "decl": "Inc",
      "from": "x + 1",
      "to": "x + 2",
      "rule": "Inc adds one",
      "killers": []
    }
  ]
}
`)
	rep, code := runMutantsInProc(t, dir)
	if code != 1 {
		t.Fatalf("red baseline run: exit %d, want 1", code)
	}
	v := verdictByName(t, rep, "m-inc-red-base")
	if v.Status != mutantUnjudged {
		t.Fatalf("red baseline must yield unjudged (never false kill): got %+v", v)
	}
}

// TestMutantsRunnerUnranKillerIsUnjudged holds that a row whose named
// killer ran no test is unjudged, never survived.
//
// Mutant it alone catches: mutants-unran-killer-survives (cmd/ergo's ledger).
func TestMutantsRunnerUnranKillerIsUnjudged(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module unran\n")
	smokeWrite(t, dir, "lib.ergo", "func Inc(x int) int {\n\tx + 1\n}\n")
	smokeWrite(t, dir, "testdata/mutants.json", `{
  "about": "unran killer fixture",
  "mutants": [
    {
      "name": "m-inc-unran",
      "file": "lib.ergo",
      "decl": "Inc",
      "from": "x + 1",
      "to": "x + 2",
      "rule": "Inc adds one",
      "killers": [".:law:IncAddsOne"]
    }
  ]
}
`)
	rep, _ := runMutantsInProc(t, dir)
	if v := verdictByName(t, rep, "m-inc-unran"); v.Status != mutantUnjudged {
		t.Fatalf("a row whose killer ran no test must be unjudged: got %+v", v)
	}
}

// TestMutantsRunnerJudgesByItsNamedKillers holds that a verdict rests on
// the killer runs it counts: a row whose named law is red on the
// unmutated tree is unjudged even when another test that reaches the row
// passes on it (NB-6B-WASM r6: such rows were survived after 0 runs of
// their law), and a killed row counts the run that killed it.
//
// Mutants it alone catches: mutants-red-named-killer-survives,
// mutants-killer-runs-uncounted (cmd/ergo's ledger).
func TestMutantsRunnerJudgesByItsNamedKillers(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module named\n")
	smokeWrite(t, dir, "lib.ergo", `func Inc(x int) int {
	x + 1
}

func Dec(x int) int {
	x - 1
}

law DecIsBroken(x int) {
	Dec(x) == x
}

test TestDecSmaller {
	assert Dec(5) < 5
}

test TestIncTwo {
	assert Inc(1) == 2
}
`)
	smokeWrite(t, dir, "testdata/mutants.json", `{
  "about": "named killer fixture",
  "mutants": [
    {"name": "m-red-named", "file": "lib.ergo", "decl": "Dec", "from": "x - 1", "to": "x - 2", "rule": "Dec takes one", "killers": [".:law:DecIsBroken"]},
    {"name": "m-killed", "file": "lib.ergo", "decl": "Inc", "from": "x + 1", "to": "x + 2", "rule": "Inc adds one", "killers": [".:TestIncTwo"]}
  ]
}
`)
	rep, _ := runMutantsInProc(t, "--fresh", dir)
	if v := verdictByName(t, rep, "m-red-named"); v.Status != mutantUnjudged || !strings.Contains(v.Detail, "DecIsBroken") {
		t.Fatalf("a row whose named law is red at base must be unjudged, naming the law: got %+v", v)
	}
	if v := verdictByName(t, rep, "m-killed"); v.Status != mutantKilled || v.KillerRuns < 1 {
		t.Fatalf("a killed row counts the run that killed it: got %+v", v)
	}
}

// TestUnjudgedKillerNamesItsCause holds that a named killer the mutant
// left unjudged says why in the row's detail. The mutant spends the
// evaluator's call depth, so the law goes to the native build, whose go
// command does not exist here: the detail names that build error, not only
// "ended unjudged" (the four interp-run-queue rows of the fibers trial read
// "ended unjudged on the mutant" with their Go build error dropped). A Go
// test because the case is ergo verify mutants' own report, which no Ergo
// test reaches.
//
// Mutant it alone catches: cmd-ergo-mutants-unjudged-cause-dropped
// (cmd/ergo's ledger).
func TestUnjudgedKillerNamesItsCause(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	t.Setenv("ERGO_GO", "/nonexistent/loop-probe-x/go")
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module cause\n")
	smokeWrite(t, dir, "lib.ergo", `func Deep(n int) int {
	if n == 0 { 0 } else { Deep(n - 1) }
}

func Inc(x int) int {
	x + 1
}

law IncAddsOne(x int) {
	Inc(x) == x + 1
}
`)
	smokeWrite(t, dir, "testdata/mutants.json", `{
  "about": "unjudged cause fixture",
  "mutants": [
    {"name": "m-inc-deep", "file": "lib.ergo", "decl": "Inc", "from": "x + 1", "to": "x + 1 + Deep(5000)", "rule": "Inc adds one", "killers": [".:law:IncAddsOne"]}
  ]
}
`)
	rep, _ := runMutantsInProc(t, "--fresh", dir)
	v := verdictByName(t, rep, "m-inc-deep")
	if v.Status != mutantUnjudged || !strings.Contains(v.Detail, "ended unjudged on the mutant: ") || !strings.Contains(v.Detail, "loop-probe-x") {
		t.Fatalf("an unjudged killer must name its cause (the build error): got %+v", v)
	}
}

func TestMutantsRunnerNativeMode(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	dir := t.TempDir()
	writeMutantFixtureModule(t, dir)

	// Warm eval cache first.
	rep, code := runMutantsInProc(t, "--run", "^m-add-killed$", dir)
	if code != 0 || rep.Killed != 1 || rep.Cached != 0 {
		t.Fatalf("eval cold: exit %d rep %+v", code, rep)
	}
	// --native must NOT reuse eval-only verdict; must run native binary.
	rep, code = runMutantsInProc(t, "--native", "--run", "^m-add-killed$", dir)
	if code != 0 || rep.Killed != 1 || rep.Cached != 0 {
		t.Fatalf("native cold after eval warm: exit %d rep %+v; want 1 killed, 0 cached", code, rep)
	}
	if v := verdictByName(t, rep, "m-add-killed"); v.Runner != "native" {
		t.Fatalf("native run: runner = %q, want native", v.Runner)
	}
	// Second --native run hits the native cache.
	rep, code = runMutantsInProc(t, "--native", "--run", "^m-add-killed$", dir)
	if code != 0 || rep.Killed != 1 || rep.Cached != 1 {
		t.Fatalf("native warm: exit %d rep %+v; want 1 killed, 1 cached", code, rep)
	}
}

func TestMutantsRunnerCLIErrors(t *testing.T) {
	cases := [][]string{
		{"build", "--fresh", "."},
		{"test", "--mutants", "--affected", "."},
		{"test", "--mutants", "--trace", "."},
		{"test", "--mutants", "--run", "[invalid", "."},
		{"check", "--mutants", "."},
	}
	for _, argv := range cases {
		err := command(argv)
		if code := exitCode(err); code != 2 {
			t.Errorf("ergo %v: exit %d (%v), want 2", argv, code, err)
		}
	}
}

// TestMutantsNarrowIndexHoldsOnGapAndExplicitSurvivor checks that a
// --run row indexes only the packages it names: a gap row none beyond
// its own, a row that survives its named killer none beyond the
// killer's, and a discovery row the ledger's folder and only the
// packages selected rows name. It alone catches the mutants
// mutants-narrow-index-holds (a gap row widens to the folder),
// mutants-narrow-index-holds-survivor (a named survivor widens) and
// mutants-narrow-index-holds-selected (the wide index reads unselected
// rows). A Go test because the runner under test is cmd/ergo's Go code
// and its index count is not visible to an Ergo test.
func TestMutantsNarrowIndexHoldsOnGapAndExplicitSurvivor(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAWCACHE", "")
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module narrow\n")
	smokeWrite(t, dir, "lib/a/a.ergo", "func A(x int) int {\n\tx + 1\n}\n")
	smokeWrite(t, dir, "lib/b/b.ergo", "func B(x int) int {\n\tx + 2\n}\n")
	smokeWrite(t, dir, "lib/c/c.ergo", "func C(x int) int {\n\tx + 3\n}\n\ntest TestC {\n\tassert C(0) > 0\n}\n")
	smokeWrite(t, dir, "other/o.ergo", "func O(x int) int {\n\tx + 4\n}\n\ntest TestO {\n\tassert O(0) == 4\n}\n")
	smokeWrite(t, dir, "lib/testdata/mutants.json", `{
  "about": "narrow index fixture",
  "mutants": [
    {"name": "gap-row", "file": "lib/a/a.ergo", "decl": "A", "from": "x + 1", "to": "x + 9", "rule": "A adds one", "killers": [], "gap": "no test covers A"},
    {"name": "survivor", "file": "lib/c/c.ergo", "decl": "C", "from": "x + 3", "to": "x + 4", "rule": "C adds three", "killers": ["lib/c:TestC"]},
    {"name": "discovery", "file": "lib/b/b.ergo", "decl": "B", "from": "x + 2", "to": "x + 5", "rule": "B adds two", "killers": []},
    {"name": "elsewhere", "file": "lib/b/b.ergo", "decl": "B", "from": "x + 2", "to": "x + 6", "rule": "B adds two", "killers": ["other:TestO"]}
  ]
}
`)
	ledger := filepath.Join(dir, "lib")
	for _, tc := range []struct {
		run    string
		status map[string]mutantStatus
		most   int
	}{
		{"^gap-row$", map[string]mutantStatus{"gap-row": mutantGap}, 1},
		{"^survivor$", map[string]mutantStatus{"survivor": mutantSurvived}, 1},
		{"^(gap-row|survivor)$", map[string]mutantStatus{"gap-row": mutantGap, "survivor": mutantSurvived}, 2},
		// The folder under the ledger holds a, b and c; other is named
		// only by the unselected row elsewhere.
		{"^discovery$", map[string]mutantStatus{"discovery": mutantSurvived}, 3},
	} {
		rep, _ := runMutantsInProc(t, "--fresh", "--run", tc.run, ledger)
		for name, want := range tc.status {
			if v := verdictByName(t, rep, name); v.Status != want {
				t.Fatalf("--run %s: %s is %s, want %s: %+v", tc.run, name, v.Status, want, v)
			}
		}
		if rep.IndexedPackages > tc.most {
			t.Fatalf("--run %s indexed %d packages, want at most %d (the packages its rows name)", tc.run, rep.IndexedPackages, tc.most)
		}
	}
}
