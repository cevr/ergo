package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const killSetRows = `{"about":"kill sets","mutants":[
{"name":"add-minus","file":"one/one.go","from":"return a + b","to":"return a - b","killers":["one:TestAdd","one:TestAddAgain","one:TestAddNeg"]},
{"name":"neg-dropped","file":"one/one.go","from":"return -n","to":"return n","killers":["one:TestNeg","one:TestAddNeg"]},
{"name":"loose-survives","file":"one/one.go","from":"return 9","to":"return 8","killers":["one:TestLoose"]}
]}`

const killSetTests = schemataTests + `
func TestAddAgain(t *testing.T) {
	if Add(1, 1) != 2 {
		t.Fatal("Add")
	}
}

func TestAddNeg(t *testing.T) {
	if Add(Neg(2), 5) != 3 {
		t.Fatal("Add or Neg")
	}
}
`

// TestKillSetsNameDuplicateTests runs -killsets on a module whose tests
// duplicate each other by behaviour: TestAddAgain kills what TestAdd
// kills, and TestAddNeg kills that and more. The kill sets name each
// test's killed and passed rows, the equal pair, and the strict subsets.
// It builds Go because the sets come from the runner's runs of the
// tests. Mutants: killsets-stop-at-first-kill, killsets-subset-equal-counted
// (testdata/mutants.json).
func TestKillSetsNameDuplicateTests(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":                    "module fake.test/m\n\ngo 1.27\n",
		"one/one.go":                schemataSource,
		"one/one_test.go":           killSetTests,
		"one/testdata/mutants.json": killSetRows,
	} {
		writeFile(t, filepath.Join(root, name), text)
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "fake")
	var stdout, stderr strings.Builder
	code := run([]string{"-root", root, "-work", t.TempDir(), "-resume=false", "-workers", "1", "-tests", "1", "-killsets",
		filepath.Join(root, "one")}, &stdout, &stderr)
	if code == 2 {
		t.Fatalf("exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "one", "testdata", "killsets.json"))
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	var got KillSetFile
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := KillSetFile{
		About:   got.About,
		Version: killSetsVersion,
		Tests: []TestKills{
			{Test: "one:TestAdd", Killed: []string{"add-minus"}},
			{Test: "one:TestAddAgain", Killed: []string{"add-minus"}},
			{Test: "one:TestAddNeg", Killed: []string{"add-minus", "neg-dropped"}},
			{Test: "one:TestLoose", Killed: []string{}, Passed: []string{"loose-survives"}},
			{Test: "one:TestNeg", Killed: []string{"neg-dropped"}},
		},
		Same: [][]string{{"one:TestAdd", "one:TestAddAgain"}},
		Subsets: []KillSubset{
			{Test: "one:TestAdd", Of: "one:TestAddNeg"},
			{Test: "one:TestAddAgain", Of: "one:TestAddNeg"},
			{Test: "one:TestNeg", Of: "one:TestAddNeg"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kill sets:\n%s\nwant %+v\n%s", data, want, stderr.String())
	}
}
