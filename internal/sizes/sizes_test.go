package sizes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	v1 "github.com/cevr/ergo/runtime/v1"
)

// TestBudgetSubtractsTheControl checks a ceiling on synthetic receipts:
// one whose file is over the ceiling but whose Ergo-only bytes are within
// it passes, and one whose Ergo-only bytes pass it fails and names the
// fixture, its file size and the package that grew most.
// Mutants: bs0-compare-off (the comparison accepts any size; the second
// receipt passes) and bs0-no-control (Ergo-only bytes omit the
// subtraction; the first receipt fails).
func TestBudgetSubtractsTheControl(t *testing.T) {
	control := Binary{Size: 4500, Stripped: 3000, Text: map[string]uint64{"runtime": 900}}
	budget := Budget{Fixtures: map[string]Fixture{"within": {ErgoOnly: 1000, ErgoOnlyStripped: 1000, GoPackages: 10}, "over": {ErgoOnly: 1000, ErgoOnlyStripped: 1000, GoPackages: 10}}}
	within := Receipt{Fixture: "within", Binary: Binary{Size: 5000, Stripped: 3500, GoPackages: 10}, Control: control}
	over := Receipt{Fixture: "over", Binary: Binary{Size: 6000, Stripped: 3500, GoPackages: 10, Text: map[string]uint64{"runtime": 950, "fmt": 400}}, Control: control}
	problems := budget.Check([]Receipt{within, over})
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "over: ") || !strings.Contains(problems[0], "file 6000") || !strings.Contains(problems[0], "fmt +400, runtime +50") {
		t.Fatalf("problems %q, want one for over naming file 6000 and fmt +400, runtime +50", problems)
	}
}

// TestBudgetFactsMatchSymbols checks a fact against a synthetic receipt
// that links a forbidden symbol.
// Mutant: bs0-fact-off (the symbol matcher matches nothing).
func TestBudgetFactsMatchSymbols(t *testing.T) {
	budget := Budget{Fixtures: map[string]Fixture{"hello": {ErgoOnly: 1, ErgoOnlyStripped: 1, GoPackages: 1, Forbid: []string{`^crypto/`}}}}
	r := Receipt{Fixture: "hello", Binary: Binary{symbols: []string{"main.main", "crypto/sha256.Sum256"}}}
	problems := budget.Check([]Receipt{r})
	if len(problems) != 1 || !strings.Contains(problems[0], "crypto/sha256.Sum256") {
		t.Fatalf("problems %q, want the fact to name crypto/sha256.Sum256", problems)
	}
}

// TestBudgetPackagesNameTheLinkedPackages checks a fixture's package list
// against a synthetic receipt that links one package outside it: the
// problem names that package, and the linker's own entries (type:, go:,
// assembly) never count.
// Mutant: size-hello-packages-off (the list accepts every package).
func TestBudgetPackagesNameTheLinkedPackages(t *testing.T) {
	budget := Budget{Fixtures: map[string]Fixture{"hello": {ErgoOnly: 1 << 20, ErgoOnlyStripped: 1 << 20, GoPackages: 100, Packages: []string{"main", "runtime"}}}}
	r := Receipt{Fixture: "hello", Binary: Binary{Text: map[string]uint64{"main": 10, "runtime": 100, "runtime/metrics": 7, "type:": 3, "go:builtin": 2, "(asm)": 5}}}
	problems := budget.Check([]Receipt{r})
	if len(problems) != 1 || !strings.Contains(problems[0], "links package runtime/metrics (7 text bytes)") {
		t.Fatalf("problems %q, want one naming runtime/metrics", problems)
	}
}

// TestBudgetRaiseNamesItsBytes checks the ceiling ledger: a ceiling above
// its base fails until a raise that names its owners covers it, and a
// raise whose owner names no symbols does not count; the repository's own
// budgets.json passes.
// Mutants: size-hello-ledger-off (any ceiling passes), size-hello-owner-unnamed
// (a raise with an empty owner counts).
func TestBudgetRaiseNamesItsBytes(t *testing.T) {
	f := Fixture{ErgoOnly: 110, ErgoOnlyStripped: 100, GoPackages: 2, Base: Ceilings{100, 100, 2}}
	if err := f.ledger(); err == nil || !strings.Contains(err.Error(), "ergoOnly 110 is above base and raises, 100") {
		t.Fatalf("unrecorded raise: %v, want the ergoOnly ceiling named", err)
	}
	owner := Owner{Owner: "PACE1", Bytes: 3, Symbols: []string{"runtime.initMetrics +3"}}
	f.Raises = []Raise{{Unit: "U", From: "a", To: "b", Ceilings: Ceilings{ErgoOnly: 10}, Owners: []Owner{owner}}}
	if err := f.ledger(); err != nil {
		t.Fatalf("recorded raise: %v", err)
	}
	f.Raises[0].Owners = []Owner{{Owner: "PACE1", Bytes: 3}}
	if err := f.ledger(); err == nil || !strings.Contains(err.Error(), "an owner names no bytes or symbols") {
		t.Fatalf("raise with an unnamed owner: %v", err)
	}
	if _, err := Checked(); err != nil {
		t.Fatal(err)
	}
}

// TestMeasureReadsEachFile measures the sizes of a synthetic pair of files
// of different lengths.
// Mutant: bs0-wrong-file (the stripped size is read from the default file).
func TestMeasureReadsEachFile(t *testing.T) {
	dir := t.TempDir()
	full, stripped := filepath.Join(dir, "default"), filepath.Join(dir, "stripped")
	if err := os.WriteFile(full, []byte("eleven byte"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stripped, []byte("seven b"), 0o644); err != nil {
		t.Fatal(err)
	}
	size, small, err := fileSizes(full, stripped)
	if err != nil || size != 11 || small != 7 {
		t.Fatalf("measured %d and %d (%v), want 11 and 7", size, small, err)
	}
}

// TestRegistryFactsForbidTheRegistryOnly checks the actor fixtures' facts
// in budgets.json against synthetic receipts: the reference lowering's
// start-up registration (RegisterMachine) breaks them, and the lazy read
// of a generic flat union's variant name (VariantOf, which BS8's
// ErgoVariant calls on the trace path) does not.
// Mutants: bs8-fact-names-variant (the fact forbids VariantOf again) and
// bs8-fact-misses-register (the fact no longer names RegisterMachine).
func TestRegistryFactsForbidTheRegistryOnly(t *testing.T) {
	budget, err := Checked()
	if err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []string{"deploys", "pairing"} {
		f := budget.Fixtures[fixture]
		one := Budget{Fixtures: map[string]Fixture{fixture: f}}
		receipt := func(symbol string) Receipt {
			return Receipt{Fixture: fixture, Binary: Binary{Size: 1, Stripped: 1, symbols: []string{"main.main", symbol}}}
		}
		if problems := one.Check([]Receipt{receipt("github.com/cevr/ergo/runtime/v1.VariantOf[go.shape.struct {}]")}); len(problems) != 0 {
			t.Errorf("%s: a lazy VariantOf breaks %q; only the registry lowering should", fixture, problems)
		}
		if problems := one.Check([]Receipt{receipt("github.com/cevr/ergo/runtime/v1.RegisterMachine[go.shape.struct {},go.shape.struct {}]")}); len(problems) != 1 {
			t.Errorf("%s: RegisterMachine gives %q; want the registry fact", fixture, problems)
		}
	}
}

// TestForbidPatternsNameThisModule: every forbid pattern and package name
// of every fixture that names a path with a host (a dotted first element:
// github.com/…, ergo.local/…) names this module's path, as go.mod declares
// it, or the generated program's module (v1.ProgramModule). A fact under a
// retired module path matches nothing and holds silently (budgets.json
// lines 797 and 934 before e74ad7869, 346 and 347 before HELLO-SIZE).
// Patterns of Go's own packages (fmt, os/exec, net/) have no host.
// It reads the fields that hold paths: forbid and packages.
// Mutants: unused-csv-fact-retired-path, deploys-registry-fact-retired-path.
func TestForbidPatternsNameThisModule(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	module := ""
	for _, line := range strings.Split(string(mod), "\n") {
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			module = strings.TrimSpace(rest)
		}
	}
	if module == "" {
		t.Fatal("go.mod declares no module")
	}
	raw, err := os.ReadFile("budgets.json")
	if err != nil {
		t.Fatal(err)
	}
	budget, err := Checked()
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for name, f := range budget.Fixtures {
		start := strings.Index(text, "\n    \""+name+"\": {")
		for _, p := range append(slices.Clone(f.Forbid), f.Packages...) {
			path := strings.ReplaceAll(strings.TrimPrefix(p, "^"), "\\.", ".")
			first, _, slash := strings.Cut(path, "/")
			if !slash || !strings.Contains(first, ".") {
				continue
			}
			if strings.HasPrefix(path, module+"/") || strings.HasPrefix(path, v1.ProgramModule+"/") {
				continue
			}
			quoted, _ := json.Marshal(p)
			line := 1 + strings.Count(text[:start+strings.Index(text[start:], string(quoted))], "\n")
			t.Errorf("budgets.json:%d: fixture %s names %q, under neither %s nor %s", line, name, p, module, v1.ProgramModule)
		}
	}
}
