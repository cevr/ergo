package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testinputs"
)

func TestMain(m *testing.M) {
	if reapHelper() {
		return
	}
	os.Exit(testinputs.Main(m))
}

// TestUnjudgedFailsTheRun is the smallest repro of FT11b's cmd/ergo run,
// where 7 tests failed on the unmutated tree and the run judged their rows
// uncovered: a row a red test would judge gets no verdict, and the run
// fails and lists it. So does an invalid row (GT-COMPILE: rows "killed"
// only by a compile error), and a hung one (GT-BOUND: a timeout is no
// kill). Mutants: gt8b-unjudged-exit, gtc-invalid-exit, gtb-hung-exit.
func TestUnjudgedFailsTheRun(t *testing.T) {
	for _, c := range []struct{ status, detail, list string }{
		{Unjudged, "s:TestRed fails on the unmutated tree", "NOT JUDGED"},
		{Invalid, "does not compile: f.go:3:1: x", "row (invalid, origin o): does not compile"},
		{Hung, "s:TestRed timeout (no kill): panic: test timed out", "HUNG"},
	} {
		m := &Mutant{Name: "row", Origin: "o", File: "f.go", Killers: []string{"s:TestRed"}}
		jobs := []Job{{Path: "l.json", Ledger: &Ledger{Mutants: []*Mutant{m}}}}
		results := []Result{{Ledger: "l.json", Name: "row", Status: c.status, Detail: c.detail}}
		// The test is not marked red here: a red test fails the run on its
		// own (TestKillerRedInTheCoveragePassLeavesItsRowUnjudged), and the
		// row's status alone must fail it.
		cov := &coverage{Tests: []*covTest{{ID: "s:TestRed", Detail: "fail"}}}
		cov.Reindex()
		var out strings.Builder
		if code := report(&out, jobs, results, cov); code != 1 || !strings.Contains(out.String(), c.list) {
			t.Errorf("a row %s: exit %d, want 1, and %q listed:\n%s", c.status, code, c.list, out.String())
		}
	}
}

// TestKillerRedInTheCoveragePassLeavesItsRowUnjudged is the smallest
// repro of compiler/nb2/fromcheck's ledger runs of 2026-12-11: a named
// Ergo killer passed phase A's plain baseline, ran on the mutant and
// passed, then failed in the coverage pass (its coverage build did not
// build); phase B dropped it as already run and called the row survived.
// A row a red test ran on is unjudged, and a red test fails the run even
// when no row lists it. Mutants (testdata/mutants.json):
// redopen-ignores-phase-a-runs, red-test-exits-zero.
func TestKillerRedInTheCoveragePassLeavesItsRowUnjudged(t *testing.T) {
	cov := &coverage{Tests: []*covTest{{ID: "s:Red", Failed: true, Detail: "s:Red: Go build failed"}, {ID: "s:Green"}}}
	cov.Reindex()
	e := &engine{cov: cov}
	if got := e.redOpen([]string{"s:Green"}, Result{Ran: []string{"s:Red"}}); !slices.Equal(got, []string{"s:Red"}) {
		t.Errorf("redOpen with s:Red run in phase A = %v, want [s:Red]", got)
	}
	m := &Mutant{Name: "row", Origin: "o", File: "f.go", Killers: []string{"s:Green"}}
	jobs := []Job{{Path: "l.json", Ledger: &Ledger{Mutants: []*Mutant{m}}}}
	results := []Result{{Ledger: "l.json", Name: "row", Status: Killed, Killer: "s:Green"}}
	var out strings.Builder
	if code := report(&out, jobs, results, cov); code != 1 || !strings.Contains(out.String(), "s:Red: s:Red: Go build failed") {
		t.Errorf("a red test, its rows killed: exit %d, want 1, and the test listed:\n%s", code, out.String())
	}
}

// TestHeaderLineIsCoveredByWhatReachesIt is the smallest repro of M1's
// uncovered runtime/v1 mutant: the cover tool gives a case line of a
// tagless switch no block (measured: blocks 180 and 182 around the case at
// 181 of http_client.go), so a mutant there had no covering test. The
// block that ends last before the line stands for it.
func TestHeaderLineIsCoveredByWhatReachesIt(t *testing.T) {
	c := &coverage{
		Tests: []*covTest{{ID: "s:Early"}, {ID: "s:Reaches"}, {ID: "s:Body"}},
		Files: map[string][]covBlock{"f.go": {{Start: 1, End: 3, Tests: []int{0}}, {Start: 5, End: 6, Tests: []int{1}}, {Start: 8, End: 8, Tests: []int{2}}}},
	}
	c.Reindex()
	header := headerLine("a\nb\n\t\tcase errors.Is(err, x):\n", len("a\nb\n\t\tcase "))
	got := c.Covering("f.go", 7, 7, header, nil)
	if !header || len(got) != 1 || !got["s:Reaches"] {
		t.Errorf("the tests of a header line at 7 (header %v): %v, want s:Reaches", header, got)
	}
	if other := c.Covering("f.go", 7, 7, headerLine("var x = \"lit\"\n", 9), nil); len(other) != 0 {
		t.Errorf("a line in no block that is no header is covered by %v", other)
	}
}

// TestDefaultWorkIsPrivate is the smallest repro of batch 18's shared
// scratch: two runs at once with the default -work shared
// /tmp/ergo-mutants, and one run's coverage pass removed the other's
// counters ("open /tmp/ergo-mutants/cover/counters/37: no such file").
// Each run's default is its own directory, removed at the end (mutants
// mutclean-work-shared, mutclean-work-kept).
func TestDefaultWorkIsPrivate(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	a, doneA, err := privateWork()
	if err != nil {
		t.Fatal(err)
	}
	b, doneB, err := privateWork()
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("two runs share the work directory %s", a)
	}
	doneA()
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Errorf("the run's work directory %s is left after the run: %v", a, err)
	}
	if _, err := os.Stat(b); err != nil {
		t.Errorf("ending one run removed another's work directory: %v", err)
	}
	doneB()
}

// TestScopeIsTheLedgersPackage: a ledger outside check and lower is judged
// by its own package's tests alone, so the coverage pass records that
// package's blocks and runs only its tests (M1: under ergoSuites a
// runtime/v1 mutant was uncovered, after a pass over every check, lower and
// std test and every example). The pass's work is the suites and tools it
// runs, counted here; check and lower keep ergoSuites, and two ledgers
// take the union, each suite once.
func TestScopeIsTheLedgersPackage(t *testing.T) {
	root := t.TempDir()
	var own Config
	addScope(&own, scopeOf(root, ledgerPath(root, filepath.Join(root, "runtime", "v1"))))
	if !slices.Equal(own.Cover, []string{"./runtime/v1"}) || len(own.Tools) != 0 || len(own.Suites) != 1 || own.Suites[0].Name != "runtime/v1" || own.Suites[0].Package != "./runtime/v1" {
		t.Errorf("runtime/v1's scope: cover %q, %d tools, suites %+v", own.Cover, len(own.Tools), own.Suites)
	}
	var both Config
	addScope(&both, scopeOf(root, ledgerPath(root, "lower")))
	addScope(&both, scopeOf(root, ledgerPath(root, "check")))
	addScope(&both, scopeOf(root, ledgerPath(root, filepath.Join(root, "runtime", "v1"))))
	cover, tools, suites := ergoSuites()
	var names []string
	for _, s := range both.Suites {
		names = append(names, s.Name)
	}
	want := []string{}
	for _, s := range suites {
		want = append(want, s.Name)
	}
	want = append(want, "runtime/v1")
	if !slices.Equal(both.Cover, append(cover, "./runtime/v1")) || len(both.Tools) != len(tools) || !slices.Equal(names, want) {
		t.Errorf("lower, check and runtime/v1: cover %q, %d tools, suites %q; want suites %q", both.Cover, len(both.Tools), names, want)
	}
}

// TestKillerInAnotherSuiteIsRun: a ledger's killer in a suite its scope
// does not bring is run, and only the tests the ledger names. DIR[TAGS]
// is DIR built with -tags=TAGS (runtime/v1's ergoexplore tests, whose
// other tests hang without the explored worker: 4 h of deadlines); a
// module directory is that package (eval's row killed by
// internal/stage0front, NONDET1); an ergo suite name is that suite, with
// the tools it runs (lower runs the ergo CLI). A name that is neither is
// refused: 45 rows named v1:, main:, sched:, tsproj: … and were never run
// (fu-mutants-xpkg). Every suite records the tests the ledger names
// (Named), a note after the test is dropped, and only the selected rows
// bring suites: the run's work is the suites it builds, counted here.
// Before, the x7 rows were judged by the untagged binary, where their
// killers do not exist, and the other rows were run by hand.
func TestKillerInAnotherSuiteIsRun(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"runtime/v1", "internal/stage0front", "examples/demo/memory"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"runtime/v1/v1.go", "examples/demo/memory/demo.ergo"} {
		if err := os.WriteFile(filepath.Join(root, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Every named test exists: an id that names no test of its suite is an
	// error (hasTest).
	for file, tests := range map[string]string{
		"runtime/v1/v1_test.go":           "func TestA(t *testing.T) {}\nfunc TestB(t *testing.T) {}\nfunc TestC(t *testing.T) {}\nfunc TestOwn(t *testing.T) {}\n",
		"internal/stage0front/f_test.go":  "func TestF(t *testing.T) {}\n",
		"internal/stage0/lower/l_test.go": "func TestL(t *testing.T) {}\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(tests), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// An example's ledger edits .ergo files: it is no Go package and no
	// suite, and is judged by the killer it names alone.
	demo := &Ledger{Mutants: []*Mutant{{Name: "e", File: "examples/demo/memory/demo.ergo", Killers: []string{"examples:demo"}}}}
	cover, _, suites, err := suitesFor(root, []Job{{Path: ledgerPath(root, filepath.Join(root, "examples", "demo")), Ledger: demo}})
	if err != nil || len(cover) != 0 || len(suites) != 1 || suites[0].Name != "examples" || !slices.Equal(suites[0].Named, []string{"demo"}) {
		t.Errorf("an example's ledger: cover %q, suites %+v, err %v; want only examples running demo", cover, suites, err)
	}
	// A killer in a nested module (internal/selfhostcheck/testdata/selfhost,
	// batch-18 r4 M2) is built in that module, and its package is covered
	// by no -coverpkg: go test from the root refuses both.
	for f, text := range map[string]string{"nested/m/go.mod": "module nested.test/m\n", "nested/m/p/p.go": "package p\n", "nested/m/p/p_test.go": "package p\n\nfunc TestN(t *testing.T) {}\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, f), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nested := &Ledger{Mutants: []*Mutant{{Name: "n", File: "nested/m/p/p.go", Killers: []string{"nested/m/p:TestN"}}}}
	cover, _, suites, err = suitesFor(root, []Job{{Path: ledgerPath(root, filepath.Join(root, "examples", "demo")), Ledger: nested}})
	if err != nil || len(cover) != 0 || len(suites) != 1 || suites[0].Module != "nested/m" || suites[0].Package != "./p" {
		t.Errorf("a nested module's killer: cover %q, suites %+v, err %v; want the suite ./p of module nested/m and no cover package", cover, suites, err)
	}
	// The ledger of a nested module's package (modules/sqlite/driver) is its own
	// suite, built in that module too, and its killers name that suite
	// (MUT-MODULES: the runner built such a package in the checkout's module).
	cover, _, suites, err = suitesFor(root, []Job{{Path: ledgerPath(root, filepath.Join(root, "nested", "m", "p")), Ledger: nested}})
	if err != nil || len(cover) != 0 || len(suites) != 1 || suites[0].Name != "nested/m/p" || suites[0].Module != "nested/m" || suites[0].Package != "./p" {
		t.Errorf("a nested module's ledger: cover %q, suites %+v, err %v; want its own suite ./p of module nested/m and no cover package", cover, suites, err)
	}
	ledger := &Ledger{Mutants: []*Mutant{
		{Name: "a", Killers: []string{"runtime/v1[ergoexplore]:TestA", "runtime/v1:TestB", "internal/stage0front:TestF"}},
		{Name: "b", Killers: []string{"internal/stage0/lower:TestL", "runtime/v1:TestOwn (a note)"}, Anchor: &Anchor{Tests: []string{"runtime/v1[ergoexplore]:TestC"}}},
		{Name: "c", Killers: []string{"internal/closure:TestOther"}},
	}}
	path := ledgerPath(root, filepath.Join(root, "runtime", "v1"))
	_, tools, suites, err := suitesFor(root, []Job{{Path: path, Ledger: ledger, Select: regexp.MustCompile("^[ab]$")}})
	if err != nil {
		t.Fatal(err)
	}
	type got struct {
		name, pkg, tags string
		only, named     []string
	}
	var have []got
	for _, s := range suites {
		have = append(have, got{s.Name, s.Package, s.Tags, s.Only, s.Named})
	}
	want := []got{
		// A -run selection runs only the selected rows' killers, in the
		// ledger's own suite too (TM: irspike's 531 tests for one row).
		{"runtime/v1", "./runtime/v1", "", []string{"TestB", "TestOwn"}, []string{"TestB", "TestOwn"}},
		{"runtime/v1[ergoexplore]", "./runtime/v1", "ergoexplore", []string{"TestA", "TestC"}, []string{"TestA", "TestC"}},
		{"internal/stage0front", "./internal/stage0front", "", []string{"TestF"}, []string{"TestF"}},
		{"internal/stage0/lower", "./internal/stage0/lower", "", []string{"TestL"}, []string{"TestL"}},
	}
	same := len(have) == len(want)
	for i := 0; same && i < len(want); i++ {
		same = have[i].name == want[i].name && have[i].pkg == want[i].pkg && have[i].tags == want[i].tags && slices.Equal(have[i].only, want[i].only) && slices.Equal(have[i].named, want[i].named)
	}
	if !same {
		t.Errorf("suites %+v, want %+v (row c is not selected: internal/closure is not built)", have, want)
	}
	if len(tools) != 1 || tools[0].Name != "ergo" {
		t.Errorf("tools %+v, want the ergo CLI that lower runs", tools)
	}
	// A selected row whose killers are all in another suite builds
	// nothing of the ledger's own package.
	elsewhere := &Ledger{Mutants: []*Mutant{{Name: "own", Killers: []string{"runtime/v1:TestOwn"}}, {Name: "away", Killers: []string{"internal/stage0/lower:TestL"}}}}
	if _, _, away, err := suitesFor(root, []Job{{Path: path, Ledger: elsewhere, Select: regexp.MustCompile("^away$")}}); err != nil || len(away) != 1 || away[0].Name != "internal/stage0/lower" {
		t.Errorf("-run away: suites %+v, err %v; want lower alone", away, err)
	}
	// A family a selection names is measured as its parts.
	fam := Suite{Only: []string{"TestFam"}, Families: []string{"TestFam"}}
	if !measured(&fam, "TestFamPart0") || !measured(&fam, "TestFamPart12") || measured(&fam, "TestFamily") || measured(&fam, "TestOther") {
		t.Errorf("a selected family: measured parts %v %v, TestFamily %v, TestOther %v; want its parts alone", measured(&fam, "TestFamPart0"), measured(&fam, "TestFamPart12"), measured(&fam, "TestFamily"), measured(&fam, "TestOther"))
	}
	// Without a selection the ledger's own suite runs every test.
	if _, _, all, err := suitesFor(root, []Job{{Path: path, Ledger: elsewhere}}); err != nil || len(all) != 2 || all[0].Name != "runtime/v1" || all[0].Only != nil {
		t.Errorf("no selection: suites %+v, err %v; want runtime/v1 with every test, and lower", all, err)
	}
	for _, id := range []string{"v1:TestA", "runtime/v1:TestNone", "internal/stage0/lower:TestNone", "examples:nowhere", "runtime/v1[ergoexplore:TestA"} {
		bad := &Ledger{Mutants: []*Mutant{{Name: "d", Killers: []string{"runtime/v1:TestB", id}}}}
		if _, _, _, err := suitesFor(root, []Job{{Path: path, Ledger: bad}}); err == nil || !strings.Contains(err.Error(), id) {
			t.Errorf("killer %q: error %v, want one that names it", id, err)
		}
	}
}

// TestLedgerEnvReachesItsOwnSuite: a package ledger's env is the
// environment of its own suite, where its killers run, and of no other
// suite. Before, tsproj's TS-leg killers skipped unless the person running
// the runner remembered ERGO_TS_TEST=1, and 36 of its 62 rows went
// unjudged (MUT-names r1). check and lower share the ergo suites, so an
// env in their ledgers is refused rather than leaking into every suite.
func TestLedgerEnvReachesItsOwnSuite(t *testing.T) {
	root := t.TempDir()
	// Only a package with tests is a suite (suitesFor), so tsproj has one.
	for _, f := range []string{"internal/stage0/lower/l_test.go", "internal/tsproj/p_test.go"} {
		path := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("func TestL(t *testing.T) {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"ERGO_TS_TEST=1"}
	own := &Ledger{Env: env, Mutants: []*Mutant{{Name: "a", Killers: []string{"internal/stage0/lower:TestL"}}}}
	_, _, suites, err := suitesFor(root, []Job{{Path: ledgerPath(root, filepath.Join(root, "internal", "tsproj")), Ledger: own}})
	if err != nil {
		t.Fatal(err)
	}
	if len(suites) < 2 || suites[0].Name != "internal/tsproj" || !slices.Equal(suites[0].Env, env) {
		t.Fatalf("suites %+v: the ledger's own suite comes first with its env", suites)
	}
	for _, s := range suites[1:] {
		if slices.Contains(s.Env, env[0]) {
			t.Errorf("suite %s got the tsproj ledger's env: %q", s.Name, s.Env)
		}
	}
	if _, _, _, err := suitesFor(root, []Job{{Path: ledgerPath(root, "lower"), Ledger: &Ledger{Env: env}}}); err == nil {
		t.Error("lower's ledger took an env")
	}
	// A test of a nested module's suite (modules/sqlite) gets an emission cache
	// of its own, which internal/testinputs gives a test of the checkout's
	// module; a ledger's ERGO_CACHE wins (MUT-MODULES).
	var e engine
	cache := func(s Suite) []string {
		_, _, got := e.argv(&s, "/r", "/b", "TestX", time.Minute)
		return slices.DeleteFunc(got, func(kv string) bool { return !strings.HasPrefix(kv, "ERGO_CACHE=") })
	}
	if got := cache(Suite{Name: "hosts/m", Module: "hosts/m", Package: "./"}); !slices.Equal(got, []string{"ERGO_CACHE=" + filepath.Join("/b", "ergo-cache", "hosts", "m", "TestX")}) {
		t.Errorf("a nested module's test: ERGO_CACHE %q; want one under the work directory", got)
	}
	if got := cache(Suite{Name: "hosts/m", Module: "hosts/m", Package: "./", Env: []string{"ERGO_CACHE=/mine"}}); !slices.Equal(got, []string{"ERGO_CACHE=/mine"}) {
		t.Errorf("a ledger's ERGO_CACHE: %q; want it alone", got)
	}
	if got := cache(Suite{Name: "p", Package: "./p"}); len(got) != 0 {
		t.Errorf("a test of the checkout's module: ERGO_CACHE %q; want none (testinputs sets it)", got)
	}
}

// TestExampleCaseKillerResolves: a killer examples/PROGRAM:case:CASE (the
// modules' ledgers name examples/qualify:case:infra-memory) is one case of
// one example program, run by the examples tool as PROGRAM:case:CASE; a
// case the program does not hold names no test.
//
// Mutants (testdata/mutants.json): case-killer-not-an-examples-suite,
// case-killer-any-case-found.
func TestExampleCaseKillerResolves(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "examples", "qualify", "cases", "infra-memory"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, need, ok := namedSuite(root, "examples/qualify")
	if !ok {
		t.Fatal("examples/qualify names no suite")
	}
	if want := "qualify:{test}"; len(s.Command) == 0 || s.Command[len(s.Command)-1] != want || s.Command[0] != "{bin:examples}" {
		t.Errorf("suite command %q; want the examples tool running %q", s.Command, want)
	}
	if !slices.ContainsFunc(need, func(tl Tool) bool { return tl.Name == "examples" }) {
		t.Errorf("tools %v lack examples", need)
	}
	for test, want := range map[string]bool{"case:infra-memory": true, "case:nope": false, "infra-memory": false, "case:": false} {
		if found, _ := hasTest(root, &s, test); found != want {
			t.Errorf("hasTest(%q) = %v, want %v", test, found, want)
		}
	}
}

// TestRunnerPropagatesProgramMemoryBound: every child of the runner gets the
// runner's -memory as ERGO_PROGRAM_MEMORY, in bytes, and the value it
// inherited is dropped: a binary a test starts reads the variable
// (internal/selfhostcheck's runDump calls proclimit.Limit(os.Environ(),
// proclimit.DefaultLimit)), so without it a -memory 8GiB run bounded its own
// children and the test's program fell back to 2 GiB. 0 is no limit, as -memory
// 0 is. A Go test because scripts/mutants is a Go command.
//
// Mutants (testdata/mutants.json): mutants-env-drops-program-memory.
func TestRunnerPropagatesProgramMemoryBound(t *testing.T) {
	t.Setenv(proclimit.Variable, "123")
	for _, c := range []uint64{8 << 30, 0} {
		e := &engine{cfg: Config{Memory: c}}
		var got []string
		for _, kv := range e.env() {
			if strings.HasPrefix(kv, proclimit.Variable+"=") {
				got = append(got, kv)
			}
		}
		want := proclimit.Variable + "=" + strconv.FormatUint(c, 10)
		if !slices.Equal(got, []string{want}) {
			t.Errorf("-memory %d: the child's %s is %q; want only %q", c, proclimit.Variable, got, want)
		}
		if limit, err := proclimit.Limit(e.env(), proclimit.DefaultLimit); err != nil || limit != c {
			t.Errorf("-memory %d: a child parses %d, %v; want %d", c, limit, err, c)
		}
	}
}

// TestErgoOnlyLedgerRefusedForTheErgoRunner: the Go runner judges the rows
// whose file is not .ergo; a ledger whose rows are all .ergo is refused with
// one line naming bin/ergo-self verify mutants, and the usage names it too.
// Mutant: mutants-ergo-ledger-without-go-row-accepted.
func TestErgoOnlyLedgerRefusedForTheErgoRunner(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module fake.test/m\n\ngo 1.27\n")
	writeFile(t, filepath.Join(root, "pkg", "main.ergo"), "func f(n int) int { n }\n")
	writeFile(t, filepath.Join(root, "pkg", "testdata", "mutants.json"), "{\"about\":\"ergo only\",\"mutants\":[{\"name\":\"f-edit\",\"file\":\"pkg/main.ergo\",\"from\":\"{ n }\",\"to\":\"{ n + 1 }\",\"killers\":[]}]}")
	var stdout, stderr strings.Builder
	code := run([]string{"-root", root, "-fresh", "-work", t.TempDir(), filepath.Join(root, "pkg")}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "bin/ergo-self verify mutants --fresh") {
		t.Errorf("an Ergo-only ledger: exit %d, stderr %q; want exit 2 naming bin/ergo-self verify mutants --fresh", code, stderr.String())
	}
	var helpOut, helpErr strings.Builder
	if code := run([]string{"-h"}, &helpOut, &helpErr); code != 0 || !strings.Contains(helpErr.String(), "bin/ergo-self verify mutants --fresh PATH") {
		t.Errorf("usage: exit %d, stderr %q; want the Ergo runner named", code, helpErr.String())
	}
}

// TestMixedLedgerLeavesErgoRowsToTheErgoRunner: in a mixed ledger with no
// .go row the Go runner judges only its own rows (the ones whose file is not
// .ergo) and prints one line counting the .ergo rows it leaves to
// bin/ergo-self verify mutants: -check-apply skips the .ergo row (a stale
// one would fail the mode), and -check-touched keeps only the C row of a
// changed file. Mutant: mutants-mixed-ledger-judges-ergo-rows.
func TestMixedLedgerLeavesErgoRowsToTheErgoRunner(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pkg", "main.c"), "int f(void) { return 1; }\n")
	writeFile(t, filepath.Join(root, "pkg", "main.ergo"), "func f(n int) int { n }\n")
	ledger := filepath.Join(root, "pkg", "testdata", "mutants.json")
	writeFile(t, ledger, `{"about":"mixed","mutants":[
      {"name":"c-row","origin":"t","file":"pkg/main.c","from":"return 1","to":"return 2","rule":"r","killers":[]},
      {"name":"ergo-row","origin":"t","file":"pkg/main.ergo","from":"no such text","to":"other","rule":"r","killers":[]}
    ]}`)
	var stdout, stderr strings.Builder
	code := run([]string{"-root", root, "-check-apply", filepath.Join(root, "pkg")}, &stdout, &stderr)
	if code != 0 || strings.Contains(stdout.String()+stderr.String(), "ergo-row") {
		t.Errorf("-check-apply on a mixed ledger: exit %d, stdout %q, stderr %q; want exit 0 and no ergo-row", code, stdout.String(), stderr.String())
	}
	const note = "1 .ergo rows left to bin/ergo-self verify mutants"
	if !strings.Contains(stderr.String(), note) {
		t.Errorf("-check-apply on a mixed ledger: stderr %q, want the note %q", stderr.String(), note)
	}
	var notes strings.Builder
	jobs, err := touchedJobs(root, []string{ledger}, map[string]bool{"pkg/main.c": true, "pkg/main.ergo": true}, nil, &notes)
	if err != nil {
		t.Fatalf("touchedJobs on a mixed ledger: %v", err)
	}
	if len(jobs) != 1 || len(jobs[0].Ledger.Mutants) != 1 || jobs[0].Ledger.Mutants[0].Name != "c-row" {
		t.Errorf("touchedJobs on a mixed ledger: jobs %+v, want only c-row", jobs)
	}
	if !strings.Contains(notes.String(), note) {
		t.Errorf("touchedJobs on a mixed ledger: notes %q, want the note %q", notes.String(), note)
	}
}
