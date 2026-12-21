package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/ergobuild"
)

// stdLawPackage is a std package: a law that sees double, a test that
// sees greet, and a member law that ergo test does not run (its operation
// type has no provider here).
const stdLawPackage = `func double(n int) int { n + n }

func greet(s string) string { "hi " + s }

type Store {
	Get() int,
	law Kept(n int) { true },
}

law DoubleIsEven(n int) { double(n) % 2 == 0 }

test GreetSaysHi {
	assert greet("x") == "hi x"
}
`

// stdLawRows anchor every row on a law of the package: the law kills the
// first; the second is one only GreetSaysHi sees; the third's law does
// not run.
const stdLawRows = `{"about":"std law route","mutants":[
{"name":"double-odd","file":"std/p/p.ergo","from":"{ n + n }","to":"{ n + n + 1 }","killers":["std/p:law:DoubleIsEven"]},
{"name":"greet-ho","file":"std/p/p.ergo","from":"\"hi \" + s","to":"\"ho \" + s","killers":["std/p:law:DoubleIsEven"]},
{"name":"greet-hey","file":"std/p/p.ergo","from":"\"hi \" + s","to":"\"hey \" + s","killers":["std/p:law:Store.Kept"]},
{"name":"keep-go","file":"std/p/keep.go","from":"a","to":"b","killers":[]}
]}`

// stdLawShim is the fixture's cmd/ergo: the ergo the test built.
const stdLawShim = `package main

import (
	"os"
	"syscall"
)

func main() {
	bin := os.Getenv("ERGO_STD_LAW_BIN")
	if err := syscall.Exec(bin, append([]string{bin}, os.Args[1:]...), os.Environ()); err != nil {
		os.Exit(2)
	}
}
`

// TestStdLawKillerIsJudgedByTheErgoRoute: a row of a std package whose
// killer is a law of that package (std/PKG:law:L) is judged by ergo test
// in the std module on the mutated package, selected to that law, as a
// compiler package's undecided law is. Before, scripts/ergotests decided
// a std law at check time or not at all, and a law check time cannot run
// (testing's Script laws) left every row it kills unjudged. The law kills
// the row it sees; a row only another test of the package sees survives,
// since the run selects the law alone; a law ergo test does not run
// ("PASS (0 tests)") leaves its row unjudged, with its reason. It
// builds Go because the route is the ergo command's run of the law on
// the mutated tree, which no check-time evaluation stands in for.
//
// Mutants (testdata/mutants.json): mutants-std-law-unselected,
// mutants-std-law-unrun-passes.
func TestStdLawKillerIsJudgedByTheErgoRoute(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	ergo := filepath.Join(t.TempDir(), "ergo")
	if out, err := ergobuild.Command(ergo, "github.com/cevr/ergo/cmd/ergo").CombinedOutput(); err != nil {
		t.Fatalf("go build cmd/ergo: %v\n%s", err, out)
	}
	t.Setenv("ERGO_STD_LAW_BIN", ergo)
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":                      "module fake.test/m\n\ngo 1.27\n",
		"cmd/ergo/main.go":            stdLawShim,
		"std/ergo.mod":                "module github.com/cevr/ergo/std\n",
		"std/p/p.ergo":                stdLawPackage,
		"std/p/testdata/mutants.json": stdLawRows,
	} {
		writeFile(t, filepath.Join(root, name), text)
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "fake")
	out := filepath.Join(t.TempDir(), "results.json")
	var stdout, stderr strings.Builder
	code := run([]string{"-root", root, "-work", t.TempDir(), "-fresh", "-resume=false", "-workers", "1", "-tests", "1",
		"-run", "^(double-odd|greet-ho|greet-hey)$", "-json", out, filepath.Join(root, "std", "p")}, &stdout, &stderr)
	if code == 2 {
		t.Fatalf("exit %d\n%s\n%s", code, stdout.String(), stderr.String())
	}
	got := map[string]Result{}
	for _, r := range readResults(t, out) {
		got[r.Name] = r
	}
	if r := got["double-odd"]; r.Status != Killed || r.Killer != "std/p:law:DoubleIsEven" {
		t.Errorf("double-odd: %s by %q %s; want killed by its law\n%s", r.Status, r.Killer, r.Detail, stderr.String())
	}
	if r := got["greet-ho"]; r.Status != Survived || !slices.Equal(r.Ran, []string{"std/p:law:DoubleIsEven"}) {
		t.Errorf("greet-ho: %s by %q, ran %v; want survived, the law alone run\n%s", r.Status, r.Killer, r.Ran, r.Detail)
	}
	if r := got["greet-hey"]; r.Status != Unjudged || !strings.Contains(r.Detail, "Store.Kept") {
		t.Errorf("greet-hey: %s %q; want unjudged with the reason its law did not run\n%s", r.Status, r.Detail, stderr.String())
	}
}

// readResults reads the results a run wrote with -json.
func readResults(t *testing.T, path string) []Result {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []Result
	dec := json.NewDecoder(bytes.NewReader(data))
	for dec.More() {
		var r Result
		if err := dec.Decode(&r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}
