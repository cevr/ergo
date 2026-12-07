package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckTouchedNamedOnlySkipsPhaseBAndFailsSurvivor is the acceptance
// law of -check-touched. A changed production file's rows run their
// recorded named killers alone: a killed row passes, a row whose named
// killer lets it survive fails the run and is named, and a row of an
// untouched file is never judged (a stale one would fail if it were).
// Phase B never runs: TestMulStrong covers the same line as TestMul and
// would kill calc-mul-sign, so a full run would pass this tree; only the
// phase-A-only path can report the survivor. The in-process runner cannot
// stand in: the law is about what this command executes, from the git diff
// to the child tests, and a fake would decide that for itself.
//
// Mutants (testdata/mutants.json): mutants-touched-untouched-selected,
// mutants-touched-survivor-passed.
func TestCheckTouchedNamedOnlySkipsPhaseBAndFailsSurvivor(t *testing.T) {
	repo := t.TempDir()
	base := initGitRepo(t, repo, map[string]string{
		"go.mod": "module test.local/touched\n\ngo 1.27\n",
		"calc/calc.go": `package calc

func Add(a, b int) int {
	return a + b
}

func Mul(a, b int) int {
	return a * b
}
`,
		"calc/calc_test.go": `package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("Add(2, 3) != 5")
	}
}

func TestMul(t *testing.T) {
	if Mul(2, 3) != 6 {
		t.Fatal("Mul(2, 3) != 6")
	}
}

// TestMulStrong reaches the same line as TestMul: the phase B pass would
// run it and kill calc-mul-sign once TestMul is weakened.
func TestMulStrong(t *testing.T) {
	if Mul(2, 3) != 6 || Mul(10, 4) != 40 {
		t.Fatal("Mul is not the product of its arguments")
	}
}
`,
		"calc/testdata/mutants.json": `{
  "about": "touched-file fixture",
  "mutants": [
    {"name":"calc-add-sign","origin":"test","file":"calc/calc.go","decl":"Add","from":"return a + b","to":"return a - b","rule":"Add returns the sum of its arguments.","killers":["calc:TestAdd"]},
    {"name":"calc-mul-sign","origin":"test","file":"calc/calc.go","decl":"Mul","from":"return a * b","to":"return a + b","rule":"Mul returns the product of its arguments.","killers":["calc:TestMul"]}
  ]
}
`,
		// util is untouched since base; its row's from no longer occurs, so
		// judging it would fail the run. Reading it at all is the bug.
		"util/util.go": `package util

func X() int {
	return 1
}
`,
		"util/util_test.go": `package util

import "testing"

func TestX(t *testing.T) {
	if X() != 1 {
		t.Fatal("X")
	}
}
`,
		"util/testdata/mutants.json": `{
  "about": "untouched-file fixture",
  "mutants": [
    {"name":"util-rot","origin":"test","file":"util/util.go","decl":"X","from":"return 2","to":"return 3","rule":"X returns 1.","killers":["util:TestX"]}
  ]
}
`,
	})

	// Touch a production file and commit it: -check-touched reads
	// BASE...HEAD, not the working tree.
	calcPath := filepath.Join(repo, "calc", "calc.go")
	src, err := os.ReadFile(calcPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(calcPath, append(src, []byte("\n// touched after the base commit\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "calc/calc.go")
	runGit(t, repo, "commit", "-q", "-m", "touch calc")

	// All rows killed: exit 0, and the untouched file's stale row is not
	// judged (it would fail the run).
	var okOut, okErr bytes.Buffer
	if code := run([]string{"-root", repo, "-check-touched", base, "-workers", "1", "-tests", "1", "-procs", "2"}, &okOut, &okErr); code != 0 {
		t.Fatalf("all rows killed: exit %d, want 0\nstdout:\n%s\nstderr:\n%s", code, okOut.String(), okErr.String())
	}
	if !strings.Contains(okOut.String(), "2 killed") {
		t.Errorf("all rows killed: output lacks \"2 killed\":\n%s", okOut.String())
	}
	if strings.Contains(okOut.String()+okErr.String(), "util-rot") {
		t.Errorf("an untouched file's row was judged:\nstdout:\n%s\nstderr:\n%s", okOut.String(), okErr.String())
	}

	// Weaken TestMul: calc-mul-sign survives its named killer, while
	// TestMulStrong (which covers the same line and kills it) must never run.
	weakened := `package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 3) != 5 {
		t.Fatal("Add(2, 3) != 5")
	}
}

func TestMul(t *testing.T) {
	_ = Mul(2, 3)
}

func TestMulStrong(t *testing.T) {
	if Mul(2, 3) != 6 || Mul(10, 4) != 40 {
		t.Fatal("Mul is not the product of its arguments")
	}
}
`
	if err := os.WriteFile(filepath.Join(repo, "calc", "calc_test.go"), []byte(weakened), 0o644); err != nil {
		t.Fatal(err)
	}
	var negOut, negErr bytes.Buffer
	code := run([]string{"-root", repo, "-check-touched", base, "-workers", "1", "-tests", "1", "-procs", "2"}, &negOut, &negErr)
	if code != 1 {
		t.Fatalf("survivor: exit %d, want 1\nstdout:\n%s\nstderr:\n%s", code, negOut.String(), negErr.String())
	}
	for _, want := range []string{"calc-mul-sign", "calc/calc.go", "calc:TestMul", "survived"} {
		if !strings.Contains(negOut.String(), want) {
			t.Errorf("survivor output missing %q:\n%s", want, negOut.String())
		}
	}
	if strings.Contains(negOut.String()+negErr.String(), "TestMulStrong") {
		t.Errorf("phase B ran TestMulStrong on the survivor:\nstdout:\n%s\nstderr:\n%s", negOut.String(), negErr.String())
	}
	if strings.Contains(negOut.String(), "util-rot") {
		t.Errorf("an untouched file's row was judged:\n%s", negOut.String())
	}
	if got := strings.Join([]string{negOut.String(), negErr.String()}, "\n"); strings.Contains(got, "coverage:") {
		t.Errorf("the coverage pass ran:\n%s", got)
	}
}
