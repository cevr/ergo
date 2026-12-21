package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/lint"
)

// lintProofFixture is the module the lint law edits: lib (two files and its
// tests), app, which imports lib, and other, which nothing imports; its
// ergo.lint.json turns every built-in rule on, the complexity caps at 0,
// so every function is a finding of each.
func lintProofFixture() map[string]string {
	f := map[string]string{
		"ergo.mod":         "module m\n",
		"lib/lib.ergo":     "// Package lib counts.\n\n// Double is n twice.\nfunc Double(n int) int {\n\tif n > 0 {\n\t\tn + n\n\t} else {\n\t\t0\n\t}\n}\n",
		"lib/more.ergo":    "// Inc is n plus one.\nfunc Inc(n int) int {\n\tn + 1\n}\n",
		"lib/tests.ergo":   "test Doubles {\n\tassert Double(2) == 4\n}\n",
		"app/app.ergo":     "import m/lib\n\n// Quad is n four times.\nfunc Quad(n int) int {\n\tlib.Double(lib.Double(n))\n}\n",
		"other/other.ergo": "// Package other is a base.\n\n// Base is zero.\nfunc Base() int {\n\t0\n}\n",
	}
	f["ergo.lint.json"] = lintDoc(0)
	return f
}

// lintDoc is the fixture's configuration: every rule at warning, with
// the complexity caps at max.
func lintDoc(max int) string {
	rules := map[string]any{}
	for _, r := range lint.Builtin().Rules() {
		rules[r.Name] = "warning"
	}
	for _, name := range []string{"cognitive-complexity", "cyclomatic-complexity", "halstead-difficulty"} {
		rules[name] = map[string]any{"severity": "warning", "options": map[string]any{"max": max}}
	}
	data, err := json.Marshal(map[string]any{"version": 1, "rules": rules})
	if err != nil {
		panic(err)
	}
	return string(data) + "\n"
}

// lintEdits are the law's changes: an edit of a file, of another file of
// the same package, of an importer and of an import, a rule's options,
// a new tool and an added file.
var lintEdits = []kindEdit{
	{name: "file", apply: func(f map[string]string, _ *kindConfig) {
		replaceIn(f, "lib/lib.ergo", "\t\tn + n\n", "\t\tif n > 9 {\n\t\t\tn * 2\n\t\t} else {\n\t\t\tn + n\n\t\t}\n")
	}},
	{name: "another file of the package", apply: func(f map[string]string, _ *kindConfig) {
		f["lib/more.ergo"] += "\nfunc unusedPick(a int, b int, c int, d int, e int, g int) int {\n\tif a > b {\n\t\ta\n\t} else {\n\t\tb\n\t}\n}\n"
	}},
	{name: "importer", apply: func(f map[string]string, _ *kindConfig) {
		f["app/app.ergo"] += "\n// Six is n six times.\nfunc Six(n int) int {\n\tlib.Double(n) + lib.Double(n) + lib.Double(n)\n}\n"
	}},
	{name: "import", apply: func(f map[string]string, _ *kindConfig) {
		replaceIn(f, "lib/more.ergo", "func Inc(n int) int {\n\tn + 1\n}", "func Inc(n int) int {\n\tif n < 0 {\n\t\t0\n\t} else {\n\t\tn + 1\n\t}\n}")
	}},
	{name: "rule options", apply: func(f map[string]string, _ *kindConfig) {
		max := 0
		if f["ergo.lint.json"] == lintDoc(0) {
			max = 1
		}
		f["ergo.lint.json"] = lintDoc(max)
	}},
	{name: "tool version", all: true, apply: func(_ map[string]string, c *kindConfig) { c.tool = newTool() }},
	{name: "added file", apply: func(f map[string]string, _ *kindConfig) {
		n := 0
		for name := range f {
			if strings.HasPrefix(name, "lib/added") {
				n++
			}
		}
		f[fmt.Sprintf("lib/added%d.ergo", n)] = fmt.Sprintf("// Added%d is n.\nfunc Added%d(n int) int {\n\tif n > %d {\n\t\tn\n\t} else {\n\t\t0\n\t}\n}\n", n, n, n)
	}},
}

// lintKindRun is one `ergo lint DIR/... --json` (fix: `ergo fix --check
// --json DIR`) in process: each package's findings, rule statuses and
// policy, or fix's report, and the exit; hits are the pieces a proof
// answered and earlier those a proof an earlier request kept answered.
// reference reads and keeps no proof.
func lintKindRun(t *testing.T, dir string, fix, fresh, reference bool) (answers []string, hits, earlier int, exit string) {
	t.Helper()
	if reference {
		t.Setenv("ERGO_LAWCACHE", "off")
		defer os.Unsetenv("ERGO_LAWCACHE")
	}
	args := []string{filepath.Join(dir, "..."), "--json"}
	if fix {
		args = []string{"--check", "--json", dir}
	}
	if fresh {
		args = append(args, "--fresh")
	}
	lintAccounted = func(p *lint.Proofs) { hits, earlier = p.Hits, p.Earlier }
	defer func() { lintAccounted = nil }()
	stdout, _, err := captureRun(t, func() error {
		if fix {
			return fixCommand(args)
		}
		return lintCommand(args)
	})
	exit = fmt.Sprint(err)
	dec := json.NewDecoder(strings.NewReader(stdout))
	for dec.More() {
		var doc map[string]json.RawMessage
		if err := dec.Decode(&doc); err != nil {
			t.Fatalf("not JSON: %v\n%s", err, stdout)
		}
		var b strings.Builder
		for _, k := range []string{"diagnostics", "rules", "policyPassed", "lintComplete", "suppressions", "linted", "remaining", "changed"} {
			fmt.Fprintf(&b, "%s=%s;", k, doc[k])
		}
		answers = append(answers, b.String())
	}
	return answers, hits, earlier, exit
}

// captureRun runs fn with the process's stdout and stderr in files.
func captureRun(t *testing.T, fn func() error) (string, string, error) {
	t.Helper()
	outF, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	errF, err := os.CreateTemp(t.TempDir(), "err")
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outF, errF
	runErr := fn()
	os.Stdout, os.Stderr = stdout, stderr
	read := func(f *os.File) string {
		if _, err := f.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		return string(data)
	}
	return read(outF), read(errF), runErr
}

// TestLintDefaultIsFresh is the law of `ergo lint`'s and `ergo fix`'s
// proofs (AFFECTED-BY-DEFAULT, round 4), in the form of the check law:
// over a seeded order of lintEdits, each applied on the last, the default
// run's answer of each package (its findings, its rules' statuses and its
// policy) and its exit equal --fresh's and the reference's (no store), on
// the tree's first run and its second, and so does `ergo fix --check`'s
// report; no proof answers after a new tool, nor any in a --fresh run;
// and the second run on a tree is answered by proofs. Mutants
// lint-key-drops-config, lint-key-drops-second-file, lint-fresh-reads-proofs.
func TestLintDefaultIsFresh(t *testing.T) {
	for _, seed := range kindSeeds(t) {
		t.Setenv("ERGO_CACHE", t.TempDir())
		var c kindConfig
		withTool(t, &c)
		dir := t.TempDir()
		files := lintProofFixture()
		writeFiles(t, dir, files)
		lintKindRun(t, dir, false, false, false)
		lintKindRun(t, dir, true, false, false)
		order := rand.New(rand.NewPCG(seed, 0)).Perm(len(lintEdits))
		var applied []string
		for _, i := range order {
			edit := lintEdits[i]
			edit.apply(files, &c)
			applied = append(applied, edit.name)
			removeExtra(t, dir, files)
			writeFiles(t, dir, files)
			for _, fix := range []bool{false, true} {
				got, _, earlier, gotExit := lintKindRun(t, dir, fix, false, false)
				full, freshHits, _, fullExit := lintKindRun(t, dir, fix, true, false)
				ref, _, _, refExit := lintKindRun(t, dir, fix, false, true)
				warm, _, warmEarlier, warmExit := lintKindRun(t, dir, fix, false, false)
				fail := func(format string, args ...any) {
					t.Helper()
					t.Fatalf("seed %d, changes %q, fix %v: %s\ndefault %q (%s)\n--fresh %q (%s)\nreference %q (%s)\nreplay: ERGO_PROOF_SEED=%d go test -count=1 -run '^TestLintDefaultIsFresh$' ./cmd/ergo", seed, applied, fix, fmt.Sprintf(format, args...), got, gotExit, full, fullExit, ref, refExit, seed)
				}
				if len(ref) == 0 {
					fail("the reference answers nothing")
				}
				if freshHits > 0 {
					fail("--fresh read %d proofs", freshHits)
				}
				if earlier > 0 && edit.all {
					fail("%d proofs of an earlier tool answered", earlier)
				}
				if !slices.Equal(got, ref) || !slices.Equal(full, ref) || gotExit != refExit || fullExit != refExit {
					fail("the answers differ")
				}
				if !slices.Equal(warm, ref) || warmExit != refExit {
					fail("the second default run on the tree answers %q (%s)", warm, warmExit)
				}
				if warmEarlier == 0 {
					fail("no proof answered the second run on the tree")
				}
			}
		}
	}
}
