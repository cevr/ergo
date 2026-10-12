package compiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spike #134 option H prototype: owner-scoped fork, the race block, the
// provide block, fork handles joined with `run`, and the timeout family as
// ordinary Effra over the race block, on both targets.

const spike134Dir = "../../docs/research/primitives/prototype"

func spike134Source(t *testing.T, name string) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join(spike134Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(source)
}

func spike134RunGo(t *testing.T, source string) string {
	t.Helper()
	r := CompileFor(source, "go")
	if !r.Checked {
		t.Fatalf("go check: %+v", r.Diagnostics)
	}
	generated, application, err := emitGoApplication(r, GoGenerationBuild)
	if err != nil {
		t.Fatal(err, r.Diagnostics)
	}
	dir := t.TempDir()
	if err := application.WriteRuntime(dir); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"go.mod": "module effra.generated\n\ngo 1.27\n", "main.go": generated} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	binary := filepath.Join(dir, "native")
	if output, err := runGoCommand(dir, "build", "-o", binary, "."); err != nil {
		t.Fatalf("native compilation: %v\n%s", err, output)
	}
	output, err := exec.Command(binary).CombinedOutput()
	if err != nil {
		t.Fatalf("native execution: %v\n%s", err, output)
	}
	return string(output)
}

func spike134RunJS(t *testing.T, source string) string {
	t.Helper()
	r := CompileFor(source, "js")
	if !r.Checked {
		t.Fatalf("js check: %+v", r.Diagnostics)
	}
	entry, _, err := r.Emit(true)
	if err != nil {
		t.Fatal(err)
	}
	dir := writeJSModule(t, map[string]string{"entry.mjs": entry})
	output, err := runNode(t, dir, "entry.mjs")
	if err != nil {
		t.Fatalf("js execution: %v\n%s", err, output)
	}
	return output
}

// The H programs print today's outputs on both targets.
func TestSpike134OptionHProgramsRunOnBothTargets(t *testing.T) {
	for _, program := range []struct{ file, want string }{
		{"dashboard.ef", "live / live\n"},
		{"concurrency.ef", "child joined\ntimed out\nrecovered\n"},
		{"layers.ef", "fixture:fixture\n"},
		{"race-library.ef", "fast\nfailure won\nabandoned loser\ngave up\nwork\ndeadline\nouter\n"},
	} {
		t.Run(program.file, func(t *testing.T) {
			t.Parallel()
			source := spike134Source(t, program.file)
			if got := spike134RunGo(t, source); got != program.want {
				t.Fatalf("go output %q, want %q", got, program.want)
			}
			if got := spike134RunJS(t, source); got != program.want {
				t.Fatalf("js output %q, want %q", got, program.want)
			}
		})
	}
}

func spike134Diagnostics(source string) []Diagnostic {
	return CompileFor(source, "go").Diagnostics
}

func spike134Has(diagnostics []Diagnostic, code, fragment string) bool {
	for _, d := range diagnostics {
		if d.Code == code && strings.Contains(d.Message, fragment) {
			return true
		}
	}
	return false
}

// spike134Prelude uses a race block, so its files are in the H surface and
// get H's owner rule and fork-handle reading (usesOptionHSurface).
const spike134Prelude = `error Bad
effect fn quick() -> string { "quick" }
effect fn bad() -> string raises { Bad } { fail Bad }
effect fn slow() -> string uses { Clock } { run Clock.sleep(1s); "slow" }
effect fn first() -> string uses { Clock } { race { fork quick() fork slow() } }
`

// No ownerless spawn: a fork outside every owner block in its function is a
// syntax error, so a child cannot outlive the function that forks it.
func TestSpike134ForkNeedsAnOwnerBlock(t *testing.T) {
	// A file without H syntax keeps today's rules: an ownerless fork is
	// admitted and owned by the dynamic owner (R9).
	legacy := `effect fn quick() -> string { "quick" }
effect fn leak() -> string { let h = fork quick(); run h.join() }`
	if r := CompileFor(legacy, "go"); !r.Checked {
		t.Fatalf("legacy ownerless fork refused: %+v", r.Diagnostics)
	}
	refused := []string{
		`effect fn leak() -> string { let h = fork quick(); run h }`,
		`effect fn leak() -> string { if true { let h = fork quick(); run h } else { "x" } }`,
	}
	for _, body := range refused {
		if d := spike134Diagnostics(spike134Prelude + body); !spike134Has(d, "EF002", "fork needs an owner") {
			t.Fatalf("ownerless fork admitted: %s\n%+v", body, d)
		}
	}
	admitted := []string{
		`effect fn owned() -> string { scope { let h = fork quick(); run h } }`,
		`effect fn owned() -> string { scope { if true { let h = fork quick(); run h } else { "x" } } }`,
		`effect fn owned() -> string uses { Clock } { race { fork quick() fork slow() } }`,
	}
	for _, body := range admitted {
		if r := CompileFor(spike134Prelude+body, "go"); !r.Checked {
			t.Fatalf("owned fork refused: %s\n%+v", body, r.Diagnostics)
		}
	}
}

// A fork handle cannot leave the scope that owns it, and an unobserved
// child's failure is still a declared failure of the owner.
func TestSpike134OwnedHandlesKeepTodaysOwnershipRules(t *testing.T) {
	escape := spike134Prelude + `effect fn escape() -> string { let h = scope { let child = fork quick(); child }; "x" }`
	if d := spike134Diagnostics(escape); !spike134Has(d, "EF123", "") {
		t.Fatalf("escaping handle admitted: %+v", d)
	}
	undeclared := spike134Prelude + `effect fn unobserved() -> string { scope { let child = fork bad(); "x" } }`
	if d := spike134Diagnostics(undeclared); !spike134Has(d, "EF107", "Bad") {
		t.Fatalf("unobserved child failure admitted: %+v", d)
	}
	observed := spike134Prelude + `effect fn observed() -> string { scope { let child = fork bad(); run child.catch<Bad>("recovered") } }`
	if r := CompileFor(observed, "go"); !r.Checked {
		t.Fatalf("catching a joined child refused: %+v", r.Diagnostics)
	}
	interrupted := spike134Prelude + `effect fn stopped() -> string raises { Bad } { scope { let child = fork bad(); interrupt child; "stopped" } }`
	if r := CompileFor(interrupted, "go"); !r.Checked {
		t.Fatalf("interrupt refused: %+v", r.Diagnostics)
	}
	// interrupt observes the child and carries its row (review 1, M2): without
	// `raises { Bad }` the retained failure is undeclared.
	silent := spike134Prelude + `effect fn stopped() -> string { scope { let child = fork bad(); interrupt child; "stopped" } }`
	if d := spike134Diagnostics(silent); !spike134Has(d, "EF107", "Bad") {
		t.Fatalf("interrupt dropped the child's failure row: %+v", d)
	}
}

// Each race arm is a fork; the arms share one result type.
func TestSpike134RaceBlockShape(t *testing.T) {
	for _, program := range []struct{ body, code, fragment string }{
		{`effect fn r() -> string { race { run quick() fork quick() } }`, "EF002", "each arm of a race block is a fork"},
		{`effect fn r() -> string { race { fork quick() } }`, "EF002", "exactly two fork arms"},
		{`effect fn r() -> string uses { Clock } { race { fork quick() fork Clock.sleep(1ms) } }`, "EF106", "same result type"},
	} {
		if d := spike134Diagnostics(spike134Prelude + program.body); !spike134Has(d, program.code, program.fragment) {
			t.Fatalf("%s: want %s %q, got %+v", program.body, program.code, program.fragment, d)
		}
	}
	// The race row is the union of its arms; the loser's failure stays declared
	// because either arm may win.
	union := spike134Prelude + `effect fn r() -> string uses { Clock } { race { fork bad() fork slow() } }`
	if d := spike134Diagnostics(union); !spike134Has(d, "EF107", "Bad") {
		t.Fatalf("race dropped an arm's failure row: %+v", d)
	}
}

// The provide block lowers to today's provision, so a missing service is
// still caught when the program is checked.
func TestSpike134ProvideBlockChecksServices(t *testing.T) {
	missing := spike134Prelude + `effect fn main() -> string { provide Clock = LiveClock { run slow() } }` + "\n" + `effect fn other() -> string { run slow() }`
	if d := spike134Diagnostics(missing); !spike134Has(d, "EF108", "Clock") {
		t.Fatalf("missing service admitted: %+v", d)
	}
	provided := spike134Prelude + `effect fn main() -> string { provide Clock = LiveClock { run slow() } }`
	if r := CompileFor(provided, "go"); !r.Checked {
		t.Fatalf("provided service refused: %+v", r.Diagnostics)
	}
}
