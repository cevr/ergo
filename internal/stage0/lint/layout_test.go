package lint_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cevr/ergo/internal/stage0/lint"
	"github.com/cevr/ergo/internal/stage0front"
)

// layoutConf is the base preset off and the layout preset on, with
// with-at-entry's options.
func layoutConf(t *testing.T, functions []string) *lint.Configuration {
	t.Helper()
	settings := map[string]lint.Setting{}
	for _, r := range lint.Builtin().Rules() {
		settings[r.Name] = lint.Setting{Severity: lint.Off, HasSeverity: true}
	}
	for _, name := range []string{"with-at-entry", "concept-file-names"} {
		settings[name] = lint.Setting{Severity: lint.Warning, HasSeverity: true}
	}
	if functions != nil {
		raw, _ := json.Marshal(map[string][]string{"functions": functions})
		settings["with-at-entry"] = lint.Setting{Severity: lint.Warning, HasSeverity: true, Options: raw}
	}
	conf, err := lint.Builtin().Configure(lint.Config{Version: lint.ConfigVersion, Rules: settings}, []string{lint.Layout})
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

// layoutFindings lints every package below dir (a module) under conf and
// returns its findings as "file:line rule", once each.
func layoutFindings(t *testing.T, dir string, conf *lint.Configuration) []string {
	t.Helper()
	targets, err := stage0front.DiscoverPackages(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, target := range targets {
		a, err := stage0front.CheckDir(target.Dir)
		if err != nil {
			t.Fatalf("%s: %v", target.Dir, err)
		}
		in := lint.InputOf(a)
		if !in.Checked {
			continue // the examples' own gates own their diagnostics
		}
		for _, f := range conf.Run(in).Findings {
			key := fmt.Sprintf("%s:%d %s", f.File, f.Line, f.Rule)
			if !slices.Contains(out, key) {
				out = append(out, key)
			}
		}
	}
	slices.Sort(out)
	return out
}

// TestLayoutPresetOnExamples holds the examples to the layout their
// AGENTS.md rule states (owner, 2026-11-04): each example module is clean
// under the layout preset, with no options. A planted module then
// shows each rule firing where the layout is broken, and only there: a
// kind-suffixed file and a with that picks a program implementation
// outside the entry file; not the same with in a function the options
// list, in a file of tests, or in the binary's package (cmd/NAME/main.ergo
// and its sibling drill.ergo; a package below it, sub, is reported), nor a with of a
// capability value passed down. A named context picks as a with does:
// reported by its own entries (Picked), through a context it embeds
// (Wide), when exported in a file of contexts only (Shared) and when
// unexported in a file with functions (local); not when it binds std
// providers only (Clocked), in the entry file (Main), in a file of tests
// (inTests) or unexported in a file of contexts only (fixedStore), or of
// contexts and the unexported lets they need (viaLet), whose with in a
// function is reported at that with (ViaTests). A let its contexts do not
// name (stray), or an exported one (seeded), makes the file no test file;
// an unexported type with its functions and an unexported function the
// contexts reach do not (viaDouble), an exported function does (twelve).
// Mutants: lint-context-unchecked, lint-context-no-embedding,
// lint-context-any-type, lint-testfile-exported, lint-testfile-funcs,
// lint-testfile-contexts-only, lint-testfile-let-any, lint-testfile-let-unneeded,
// lint-testfile-let-exported, lint-testfile-helper-type-refused,
// lint-testfile-helper-func-exported, lint-testfile-method-unowned,
// lint1-wae-entry, lint-wae-entry-below-cmd.
func TestLayoutPresetOnExamples(t *testing.T) {
	conf := layoutConf(t, nil)
	modules, err := filepath.Glob(filepath.Join("..", "..", "..", "examples", "*", "ergo.mod"))
	if err != nil || len(modules) == 0 {
		t.Fatalf("no example modules: %v", err)
	}
	for _, mod := range modules {
		if got := layoutFindings(t, filepath.Dir(mod), conf); len(got) > 0 {
			t.Errorf("example %s breaks the layout preset: %v", filepath.Base(filepath.Dir(mod)), got)
		}
	}

	dir := t.TempDir()
	files := map[string]string{
		"ergo.mod": "module app\n",
		"store/store.ergo": `// Store keeps counts.
type Store {
	Get() int,
}

// Fixed is a Store of one count.
type Fixed { N int } implements Store

func Get(f Fixed) int { f.N }
`,
		"store/store_service.ergo": "func zero() int {\n\t0\n}\n",
		"run/run.ergo": `import app/store
import time

func Count() int needs store.Store {
	store.Store.Get()
}

func Wired() int {
	with context { store.Store: store.Fixed{N: 1} } {
		Count()
	}
}

func Listed() int {
	with context { store.Store: store.Fixed{N: 2} } {
		Count()
	}
}

func Passed(s store.Store) int {
	with context { store.Store: s } {
		Count()
	}
}

let Picked = context { store.Store: store.Fixed{N: 6} }

let Wide = context { fixedStore }

let Clocked = context { Scheduler: time.NewManual(0) }

func ViaTests() int {
	with fixedStore {
		Count()
	}
}
`,
		"run/bindings.ergo":    "import app/store\n\nlet fixedStore = context { store.Store: store.Fixed{N: 7} }\n",
		"run/shared.ergo":      "import app/store\n\nlet Shared = context { store.Store: store.Fixed{N: 8} }\n",
		"run/wired.ergo":       "import app/store\n\nlet twelve = store.Fixed{N: twelveN}\n\nlet twelveN = 12\n\nlet viaLet = context { store.Store: twelve }\n",
		"run/stray.ergo":       "import app/store\n\nlet spare = 13\n\nlet stray = context { store.Store: store.Fixed{N: 14} }\n",
		"run/seeded.ergo":      "import app/store\n\nlet Seed = store.Fixed{N: 15}\n\nlet seeded = context { store.Store: Seed }\n",
		"run/double.ergo":      "import app/store\n\ntype fake {} implements store.Store\n\nfunc Get(f fake) int { seven() }\n\nfunc seven() int { 7 }\n\nlet viaDouble = context { store.Store: fake }\n",
		"run/twelve.ergo":      "import app/store\n\nfunc Twelve() store.Fixed { store.Fixed{N: 12} }\n\nlet viaExported = context { store.Store: Twelve() }\n",
		"cmd/app/drill.ergo":   "import app/run\nimport app/store\n\nfunc drill() int {\n\twith context { store.Store: store.Fixed{N: 16} } {\n\t\trun.Count()\n\t}\n}\n",
		"cmd/app/sub/sub.ergo": "import app/run\nimport app/store\n\nfunc Drill() int {\n\twith context { store.Store: store.Fixed{N: 17} } {\n\t\trun.Count()\n\t}\n}\n",
		"run/helpers.ergo":     "import app/store\n\nlet local = context { store.Store: store.Fixed{N: 11} }\n\nfunc viaLocal() int {\n\twith local {\n\t\tCount()\n\t}\n}\n",
		"run/tests.ergo": `import app/store

let inTests = context { store.Store: store.Fixed{N: 9} }

func fixed(n int) int {
	with context { store.Store: store.Fixed{N: n} } {
		Count()
	}
}

test WithInATest {
	assert fixed(3) == 3
}
`,
		"cmd/app/main.ergo": `import app/run
import app/store

let Main = context { store.Store: store.Fixed{N: 10} }

func main() needs Console {
	let n = with context { store.Store: store.Fixed{N: 4} } {
		run.Count()
	}
	Console.Println("\(n) \(run.Wired()) \(run.Listed()) \(run.Passed(store.Fixed{N: 5}))")
}
`,
	}
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		"cmd/app/sub/sub.ergo:5 with-at-entry",
		"run/helpers.ergo:3 with-at-entry", "run/helpers.ergo:6 with-at-entry",
		"run/run.ergo:26 with-at-entry", "run/run.ergo:28 with-at-entry", "run/run.ergo:33 with-at-entry", "run/run.ergo:9 with-at-entry",
		"run/seeded.ergo:5 with-at-entry", "run/shared.ergo:3 with-at-entry", "run/stray.ergo:5 with-at-entry",
		"run/twelve.ergo:5 with-at-entry",
		"store/store_service.ergo:1 concept-file-names",
	}
	if got := layoutFindings(t, dir, layoutConf(t, []string{"run.Listed"})); !slices.Equal(got, want) {
		t.Fatalf("the planted module gave %v, want %v", got, want)
	}
}

// TestWithAtEntrySkipsATestErgoFile mirrors the Ergo linter's
// WithAtEntrySkipsATestFileByItsName: a *_test.ergo file whose operation
// type is exported and whose law is a member, so testFile (which reads the
// declarations) does not call it a test file, still holds no with the run
// build reaches, because the build without tests skips the file (Tests 1,
// S104). The same text in a file named otherwise is reported at its with.
// Mutant: with-at-entry-test-ergo-suffix-not-skipped.
func TestWithAtEntrySkipsATestErgoFile(t *testing.T) {
	src := `type Store {
	Get() int,

	law GetsNonnegative() { true },
}
type MemStore {} implements Store
func Get(m MemStore) int { 1 }
func run() int needs Store { Store.Get() }
func Provide() int {
	with context { Store: MemStore } { run() }
}
`
	dir := t.TempDir()
	files := map[string]string{
		"ergo.mod":       "module app\n",
		"pa/a_test.ergo": src,
		"pb/b.ergo":      src,
	}
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"pb/b.ergo:10 with-at-entry"}
	if got := layoutFindings(t, dir, layoutConf(t, nil)); !slices.Equal(got, want) {
		t.Fatalf("the planted module gave %v, want %v", got, want)
	}
}
