package main

import (
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cevr/ergo/internal/ergobuild"
)

// ergoSchemataRows edit .ergo source a Go test compiles with ergo build
// while it runs: one dies on the tree, one survives (the isolated path
// confirms it), and one does not check, which the source check refuses
// (the fake's cmd/ergo runs the ergo command the law built).
const ergoSchemataRows = `{"about":"ergo schemata law","mutants":[
{"name":"add-minus","file":"prog/main.ergo","from":"a + b","to":"a - b","killers":["prog:TestAdd"]},
{"name":"add-swapped","file":"prog/main.ergo","from":"a + b","to":"b + a","killers":["prog:TestAdd"]},
{"name":"add-unbound","file":"prog/main.ergo","from":"a + b","to":"a + c","killers":["prog:TestAdd"]},
{"name":"keep-go","file":"prog/keep.go","from":"a","to":"b","killers":[]}
]}`

const ergoSchemataProgram = `func add(a int, b int) int { a + b }

func main() needs Console {
	Console.Println("\(add(2, 3))")
}
`

const ergoSchemataTest = `package prog

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAdd(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "prog")
	if out, err := exec.Command(os.Getenv("ERGO_SCHEMATA_LAW_BIN"), "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("ergo build: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil || string(out) != "5\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}
`

const ergoSchemataShim = `package main

import (
	"os"
	"syscall"
)

func main() {
	bin := os.Getenv("ERGO_SCHEMATA_LAW_BIN")
	if err := syscall.Exec(bin, append([]string{bin}, os.Args[1:]...), os.Environ()); err != nil {
		os.Exit(2)
	}
}
`

// TestSchemataFoldsErgoRows is the schemata law for .ergo rows: a row
// whose killer is a Go test that runs ergo build gets on the schemata
// tree, where that build folds the row's mutated program into the one it
// links, the verdict and killers the isolated run gives it, and the row
// the tree kills pays no build of its own. It builds Go because the law
// is about the builds of the runner, of the ergo command and the
// processes they run. Mutants: schemata-ergo-spec-unset
// (testdata/mutants.json), schemata-build-unfolded
// (internal/stage0front/testdata/mutants.json).
func TestSchemataFoldsErgoRows(t *testing.T) {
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
	t.Setenv("ERGO_SCHEMATA_LAW_BIN", ergo)
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod":                     "module fake.test/m\n\ngo 1.27\n",
		"cmd/ergo/main.go":           ergoSchemataShim,
		"prog/main.ergo":             ergoSchemataProgram,
		"prog/prog_test.go":          ergoSchemataTest,
		"prog/testdata/mutants.json": ergoSchemataRows,
	} {
		writeFile(t, filepath.Join(root, name), text)
	}
	git(t, root, "init", "-q")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "fake")
	isolated, isoBuilds := schemataRunIn(t, root, "prog", false, "^(add-minus|add-swapped|add-unbound)$")
	folded, treeBuilds := schemataRunIn(t, root, "prog", true, "^(add-minus|add-swapped|add-unbound)$")
	want := map[string]string{"add-minus": Killed, "add-swapped": Survived, "add-unbound": Invalid}
	for name, status := range want {
		iso, fold := isolated[name], folded[name]
		if iso.Status != status {
			t.Fatalf("%s: the isolated run says %s, the module means %s: %s %s", name, iso.Status, status, iso.Reason, iso.Detail)
		}
		if fold.Status != iso.Status || fold.Killer != iso.Killer || !slices.Equal(fold.Killers, iso.Killers) {
			t.Errorf("%s: schemata %s %s %v, isolated %s %s %v", name, fold.Status, fold.Killer, fold.Killers, iso.Status, iso.Killer, iso.Killers)
		}
	}
	if isoBuilds != [2]int{2, 0} {
		t.Errorf("the isolated run built %d mutated copies and %d trees, want one copy per valid row", isoBuilds[0], isoBuilds[1])
	}
	// The tree kills add-minus with its one build; the survivor takes a
	// copy of its own, and the row that does not check none.
	if treeBuilds != [2]int{1, 1} {
		t.Errorf("the schemata run built %d mutated copies and %d trees, want 1 and 1", treeBuilds[0], treeBuilds[1])
	}
}
