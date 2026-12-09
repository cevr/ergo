package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// failFastSource is the fixture's code: Value is what the first subtest of
// TestMarks asserts, and its row breaks it.
const failFastSource = `package one

func Value() int { return 1 }
`

// failFastTests is the fixture's one test: three subtests in order, each
// leaving a file in the marks directory named by the run that ran it (the
// row's mutant, or "base" for a run with none) and by itself.
const failFastTests = `package one

import (
	"os"
	"testing"
)

const marks = MARKS

func TestMarks(t *testing.T) {
	for _, name := range []string{"first", "second", "third"} {
		t.Run(name, func(t *testing.T) {
			who := os.Getenv("ERGO_MUTANT")
			if who == "" {
				who = "base"
			}
			f, err := os.CreateTemp(marks, who+"_"+name+"_*")
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
			if name == "first" && Value() != 1 {
				t.Fatal("Value")
			}
		})
	}
}
`

const failFastRows = `{"about":"failfast law","mutants":[
{"name":"value-two","file":"one/one.go","from":"return 1","to":"return 2","killers":["one:TestMarks"]}
]}`

// TestRowRunStopsAtItsFirstFailure: the run that judges a row stops its
// Go test at the first failing subtest, and the baselines run it whole.
// The fixture's TestMarks has three subtests, each leaving a mark; its row
// makes the first fail. On the isolated path and on the schemata tree the
// row is killed by TestMarks, its run leaves one mark (the first
// subtest's), and the baseline run (the unmutated tree's, or the
// schemata tree's with no mutant) leaves a mark of each subtest. It counts
// work, the subtests that ran, never time. It builds Go because the law is
// about the test binaries the runner runs. Mutants (testdata/mutants.json):
// row-run-failfast-dropped, row-run-isolated-not-failfast,
// row-run-schemata-not-failfast.
func TestRowRunStopsAtItsFirstFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	for _, fold := range []bool{false, true} {
		t.Run("schemata="+strconv.FormatBool(fold), func(t *testing.T) {
			root, marks := t.TempDir(), t.TempDir()
			for name, text := range map[string]string{
				"go.mod":                    "module fake.test/m\n\ngo 1.27\n",
				"one/one.go":                failFastSource,
				"one/one_test.go":           strings.Replace(failFastTests, "MARKS", strconv.Quote(marks), 1),
				"one/testdata/mutants.json": failFastRows,
			} {
				writeFile(t, filepath.Join(root, name), text)
			}
			git(t, root, "init", "-q")
			git(t, root, "add", ".")
			git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "fake")
			results, _ := schemataRun(t, root, fold)
			if r := results["value-two"]; r.Status != Killed || r.Killer != "one:TestMarks" {
				t.Fatalf("value-two: %s by %q, want killed by one:TestMarks", r.Status, r.Killer)
			}
			entries, err := os.ReadDir(marks)
			if err != nil {
				t.Fatal(err)
			}
			count := map[string]int{}
			for _, e := range entries {
				parts := strings.SplitN(e.Name(), "_", 3)
				count[parts[0]+" "+parts[1]]++
			}
			if row := count["value-two first"] + count["value-two second"] + count["value-two third"]; row != 1 || count["value-two first"] != 1 {
				t.Errorf("the row's run ran %d subtests (first %d, second %d, third %d), want only the failing first", row, count["value-two first"], count["value-two second"], count["value-two third"])
			}
			// One baseline: the unmutated tree's, or on the schemata tree
			// its run with no mutant enabled (TestKillerBaselineRunsOnce).
			runs := 1
			for _, sub := range []string{"first", "second", "third"} {
				if got := count["base "+sub]; got != runs {
					t.Errorf("the baselines ran subtest %s %d times, want %d (each baseline runs the whole test)", sub, got, runs)
				}
			}
		})
	}
}
