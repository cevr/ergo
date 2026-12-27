package main

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// fixture is a git repository with a counter script: each run of `count NAME`
// appends a line to runs/NAME, so a test can tell an execution from a replay.
func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"--no-optional-locks", "-c", "user.name=gate", "-c", "user.email=gate@invalid", "-c", "commit.gpgsign=false"}, args...)...)
		command.Dir = root
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	git("init", "-q")
	write(t, root, ".gitignore", "/runs/\n")
	write(t, root, "src/input.txt", "one\n")
	write(t, root, "docs/notes.md", "notes\n")
	git("add", ".")
	git("commit", "-qm", "fixture")
	return root
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// repositorySteps returns the repository root and its gate steps, declared
// over the packages the durations file shards rather than over `go list
// ./...`: the test needs the declarations, not the package list, and listing
// the packages walks every directory in the module, including the ones the
// gate rewrites, so Go's test cache would never replay the test in a gate.
func repositorySteps(t *testing.T) (string, []*Step) {
	t.Helper()
	repository := checkoutRoot(t)
	durations, err := readDurations(repository)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := declareSteps(repository, slices.Sorted(maps.Keys(durations)))
	if err != nil {
		t.Fatal(err)
	}
	return repository, steps
}

func count(name string) []string {
	return []string{"sh", "-c", `mkdir -p runs && echo run >> runs/"$1" && echo "ran $1"`, "count", name}
}

func runs(t *testing.T, root, name string) int {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, "runs", name))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(content), "run\n")
}

// runGate runs a gate in this test process. A test that calls it, or that
// captures a step's output in this process in any other way, stays serial:
// the output pipes are close-on-exec, but a program another parallel test
// starts holds their write ends between its fork and its exec, and the gate
// then reports the step's output as held open
// (TestCommandOutputReachesEOFAfterStepStop failed so at -parallel 8).
func runGate(t *testing.T, root, cache string, steps []*Step) (int, string) {
	t.Helper()
	var out bytes.Buffer
	g := &gate{root: root, cacheDir: cache, steps: steps}
	return g.run(&out), out.String()
}

func TestFailingStepFailsTheGateAndBlocksOnlyItsDependents(t *testing.T) {
	root := fixture(t)
	steps := []*Step{
		{Name: "broken", Argv: []string{"sh", "-c", "echo broken output; exit 3"}},
		{Name: "dependent", Needs: []string{"broken"}, Argv: count("dependent")},
		{Name: "independent", Argv: count("independent")},
	}
	code, out := runGate(t, root, t.TempDir(), steps)
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	for _, want := range []string{"== broken: FAILED", "broken output", "== dependent: not run (needs broken)", "== independent: ok", "gate: FAILED in", ": broken, dependent\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
	if runs(t, root, "dependent") != 0 || runs(t, root, "independent") != 1 {
		t.Fatalf("dependent ran %d times, independent %d", runs(t, root, "dependent"), runs(t, root, "independent"))
	}
}

func TestOutputFollowsDeclarationOrderNotCompletionOrder(t *testing.T) {
	root := fixture(t)
	steps := []*Step{
		{Name: "slow", Argv: []string{"sh", "-c", "sleep 0.3; echo slow done"}},
		{Name: "fast", Argv: []string{"sh", "-c", "echo fast done"}},
	}
	code, out := runGate(t, root, t.TempDir(), steps)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if regexp.MustCompile(`(?s)== slow: ok.*slow done.*== fast: ok.*fast done.*gate: passed 2 steps`).FindString(out) == "" {
		t.Fatalf("output out of declaration order:\n%s", out)
	}
}

func TestCachedStepReplaysOnlyWhileItsInputsAreUnchanged(t *testing.T) {
	root := fixture(t)
	cache := t.TempDir()
	steps := func() []*Step {
		return []*Step{{Name: "checked", Argv: count("checked"), Inputs: &Inputs{Paths: []string{"src/"}}}}
	}
	expect := func(executions int, cached bool) {
		t.Helper()
		code, out := runGate(t, root, cache, steps())
		if code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if got := runs(t, root, "checked"); got != executions {
			t.Fatalf("executions = %d, want %d\n%s", got, executions, out)
		}
		if strings.Contains(out, "ok, cached") != cached || !strings.Contains(out, "ran checked") {
			t.Fatalf("cached = %t, want %t (the receipt replays the output)\n%s", !cached, cached, out)
		}
	}
	expect(1, false)
	expect(1, true)
	write(t, root, "docs/notes.md", "unrelated edit\n")
	expect(1, true)
	write(t, root, "src/input.txt", "two\n")
	expect(2, false)
	expect(2, true)
	write(t, root, "src/new.txt", "an untracked input\n")
	expect(3, false)
	if err := os.Remove(filepath.Join(root, "src/new.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "src/input.txt", "one\n")
	expect(3, true)
}

// A receipt replays only the output recorded with it: an output file with
// another size or other bytes, or none, is a cache miss, and the step runs.
func TestCachedStepReplaysOnlyItsRecordedOutput(t *testing.T) {
	root := fixture(t)
	cache := t.TempDir()
	steps := func() []*Step {
		return []*Step{{Name: "checked", Argv: count("checked"), Inputs: &Inputs{Paths: []string{"src/"}}}}
	}
	expect := func(executions int, cached bool) {
		t.Helper()
		code, out := runGate(t, root, cache, steps())
		if code != 0 {
			t.Fatalf("exit %d\n%s", code, out)
		}
		if got := runs(t, root, "checked"); got != executions {
			t.Fatalf("executions = %d, want %d\n%s", got, executions, out)
		}
		if strings.Contains(out, "ok, cached") != cached || !strings.Contains(out, "ran checked\n") || strings.Contains(out, "RAN") {
			t.Fatalf("cached = %t, want %t, with the recorded output\n%s", !cached, cached, out)
		}
	}
	expect(1, false)
	expect(1, true)
	recorded, err := filepath.Glob(filepath.Join(cache, "*", "*", "*.out"))
	if err != nil || len(recorded) != 1 {
		t.Fatalf("recorded outputs %v, %v; want one", recorded, err)
	}
	for executions, tamper := range []func(string) error{
		func(name string) error { return os.WriteFile(name, []byte("ran checked"), 0o644) },
		func(name string) error { return os.WriteFile(name, []byte("RAN checked\n"), 0o644) },
		os.Remove,
	} {
		if err := tamper(recorded[0]); err != nil {
			t.Fatal(err)
		}
		expect(executions+2, false)
		expect(executions+2, true)
	}
}

func TestFailuresAreNeverCached(t *testing.T) {
	root := fixture(t)
	cache := t.TempDir()
	step := func() []*Step {
		return []*Step{{Name: "flaky", Argv: []string{"sh", "-c", `mkdir -p runs && echo run >> runs/flaky && test -f pass`}, Inputs: &Inputs{Paths: []string{"src/"}}}}
	}
	if code, out := runGate(t, root, cache, step()); code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if code, out := runGate(t, root, cache, step()); code != 1 || runs(t, root, "flaky") != 2 {
		t.Fatalf("failure replayed: exit %d, runs %d\n%s", code, runs(t, root, "flaky"), out)
	}
}

func TestToolsAreInputs(t *testing.T) {
	t.Parallel()
	root := fixture(t)
	g := &gate{root: root, cacheDir: t.TempDir()}
	key := func(inputs *Inputs) string {
		t.Helper()
		g.files, g.digests, g.tools = nil, nil, nil
		if err := g.loadFiles(); err != nil {
			t.Fatal(err)
		}
		k, err := g.key(&Step{Name: "s", Argv: []string{"true"}, Inputs: inputs})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	if key(&Inputs{Paths: []string{"src/"}}) != key(&Inputs{Paths: []string{"src/"}}) {
		t.Fatal("keys are not deterministic")
	}
	if key(&Inputs{Paths: []string{"src/"}, Tools: []string{"definitely-absent-tool"}}) == key(&Inputs{Paths: []string{"src/"}}) {
		t.Fatal("an absent tool is not an input")
	}
	if _, err := g.key(&Step{Name: "s", Inputs: &Inputs{Paths: []string{"nothing/"}}}); err == nil {
		t.Fatal("inputs that select no files were accepted")
	}
}

func TestShardsRunEveryTestExactlyOnce(t *testing.T) {
	t.Parallel()
	names := []string{"TestA", "TestB", "TestC", "TestD", "TestE"}
	durations := map[string]float64{"TestA": 10, "TestB": 1, "TestC": 1, "TestD": 8}
	groups := shard(names, durations, 3)
	selections := shardArgs(groups)
	if len(selections) != 3 || selections[2][0] != "-skip" {
		t.Fatalf("selections = %q", selections)
	}
	// TestUnlisted stands for a test the source scan missed: only the last
	// shard's skip-complement may run it, and it must.
	for _, test := range append(names, "TestUnlisted") {
		matched := 0
		for _, selection := range selections {
			pattern := regexp.MustCompile(selection[1])
			if (selection[0] == "-run") == pattern.MatchString(test) {
				matched++
			}
		}
		if matched != 1 {
			t.Fatalf("%s runs in %d shards: %q", test, matched, selections)
		}
	}
	if groups[0][0] != "TestA" || len(groups[0]) != 1 {
		t.Fatalf("the heaviest test should run alone: %q", groups)
	}

	// The property over the checker's and the lowering's test names: for
	// generated listings (a subset of the real names, so the source scan
	// may miss tests, plus names no package has), generated durations (the
	// recorded ones, other values, or none) and every shard count up to 16,
	// each real test runs in exactly one shard.
	root := checkoutRoot(t)
	recorded, err := readDurations(root)
	if err != nil {
		t.Fatal(err)
	}
	module := modulePath(root)
	seed := uint64(time.Now().UnixNano())
	random := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	for _, pkg := range []string{"internal/stage0/check", "internal/stage0/lower"} {
		defined, err := testNames(filepath.Join(root, pkg))
		if err != nil {
			t.Fatal(err)
		}
		if len(defined) < 100 {
			t.Fatalf("%s lists %d tests; the property would be vacuous", pkg, len(defined))
		}
		for trial := range 60 {
			var listed []string
			keep := random.Float64()
			for _, name := range defined {
				if random.Float64() < keep {
					listed = append(listed, name)
				}
			}
			for i := range random.IntN(4) {
				listed = append(listed, fmt.Sprintf("TestGenerated%d", i))
			}
			durations := map[string]float64{}
			for _, name := range listed {
				switch random.IntN(3) {
				case 0:
					if d, ok := recorded[module+"/"+pkg][name]; ok {
						durations[name] = d
					}
				case 1:
					durations[name] = math.Round(random.ExpFloat64()*300) / 100
				}
			}
			n := 1 + random.IntN(16)
			if len(listed) > 0 {
				n = min(n, len(listed))
			}
			selections := shardArgs(shard(listed, durations, n))
			if len(selections) == 0 || len(selections) > n {
				t.Fatalf("seed %d, %s trial %d: %d selections for %d shards", seed, pkg, trial, len(selections), n)
			}
			patterns := make([]*regexp.Regexp, len(selections))
			for i, selection := range selections {
				if selection != nil {
					patterns[i] = regexp.MustCompile(selection[1])
				}
			}
			for _, test := range append(slices.Clone(defined), "TestUnlisted") {
				matched := 0
				for i, selection := range selections {
					if selection == nil || (selection[0] == "-run") == patterns[i].MatchString(test) {
						matched++
					}
				}
				if matched != 1 {
					t.Fatalf("seed %d, %s trial %d (%d listed, %d shards): %s runs in %d shards", seed, pkg, trial, len(listed), n, test, matched)
				}
			}
		}
	}
}

func TestTestNamesFindTopLevelTestsOnly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write(t, dir, "a_test.go", "package a\n\nfunc TestMain(m *testing.M) {}\nfunc TestOne(t *testing.T) {}\nfunc helper() {}\nfunc (s suite) TestMethod(t *testing.T) {}\nfunc ExampleTwo() {}\nfunc FuzzThree(f *testing.F) {}\n")
	write(t, dir, "a.go", "package a\n\nfunc TestNotATestFile() {}\n")
	names, err := testNames(dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "ExampleTwo,FuzzThree,TestOne" {
		t.Fatalf("names = %q", names)
	}
}

// keyOf computes a step key from a fresh view of the fixture.
func keyOf(t *testing.T, root string, inputs *Inputs) string {
	t.Helper()
	g := &gate{root: root, cacheDir: t.TempDir()}
	if err := g.loadFiles(); err != nil {
		t.Fatal(err)
	}
	k, err := g.key(&Step{Name: "s", Argv: []string{"true"}, Inputs: inputs})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestInstalledTreeContentsAreInputs(t *testing.T) {
	t.Parallel()
	root := fixture(t)
	write(t, root, ".gitignore", "/runs/\n/deps/\n/src/out/\n")
	write(t, root, "deps/pkg/index.js", "export const one = 1\n")
	write(t, root, "deps/.store/lib@1/lib.js", "export const lib = 1\n")
	if err := os.Symlink(".store/lib@1", filepath.Join(root, "deps/lib")); err != nil {
		t.Fatal(err)
	}
	// A workspace link back into the repository contributes only its target.
	if err := os.Symlink("../src", filepath.Join(root, "deps/workspace")); err != nil {
		t.Fatal(err)
	}
	inputs := &Inputs{Paths: []string{"docs/"}, Installed: []string{"deps"}}
	before := keyOf(t, root, inputs)
	if keyOf(t, root, inputs) != before {
		t.Fatal("installed keys are not deterministic")
	}

	// Same size and modification time, different bytes.
	file := filepath.Join(root, "deps/pkg/index.js")
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "deps/pkg/index.js", "export const one = 2\n")
	if err := os.Chtimes(file, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	edited := keyOf(t, root, inputs)
	if edited == before {
		t.Fatal("a content edit that keeps size and mtime replayed the installed key")
	}
	write(t, root, "deps/.store/lib@1/lib.js", "export const lib = 2\n")
	linked := keyOf(t, root, inputs)
	if linked == edited {
		t.Fatal("an edit behind an internal symlink did not change the installed key")
	}
	if err := os.Chmod(file, 0o755); err != nil {
		t.Fatal(err)
	}
	moded := keyOf(t, root, inputs)
	if moded == linked {
		t.Fatal("a permission change did not change the installed key")
	}
	write(t, root, "src/out/generated.js", "ignored output\n")
	if keyOf(t, root, inputs) != moded {
		t.Fatal("an ignored output behind a workspace link changed the installed key")
	}
	if err := os.RemoveAll(filepath.Join(root, "deps")); err != nil {
		t.Fatal(err)
	}
	if keyOf(t, root, inputs) == moded {
		t.Fatal("removing the installed tree did not change the key")
	}
}

// An installed directory is the directory as a step walks it: files Git
// ignores there are inputs. Installed and repository-path digests key the
// executable bits and owner-read, the bits a step's result can depend on,
// and no other.
func TestInstalledAndPathDigestsKeyOnlyTheKeyedPermissionBits(t *testing.T) {
	t.Parallel()
	root := fixture(t)
	write(t, root, ".gitignore", "/runs/\nignored/\n")
	write(t, root, "leaf/src/index.txt", "one\n")
	installed := &Inputs{Paths: []string{"leaf/"}, Installed: []string{"leaf/"}}
	before := keyOf(t, root, installed)
	write(t, root, "leaf/src/ignored/probe.txt", "ignored\n")
	if keyOf(t, root, installed) == before {
		t.Fatal("an ignored file in an installed directory left the key unchanged")
	}
	file := filepath.Join(root, "leaf/src/index.txt")
	keyAt := func(inputs *Inputs, mode os.FileMode) string {
		t.Helper()
		if err := os.Chmod(file, mode); err != nil {
			t.Fatal(err)
		}
		return keyOf(t, root, inputs)
	}
	for _, inputs := range []*Inputs{installed, {Paths: []string{"leaf/"}}} {
		base := keyAt(inputs, 0o644)
		for _, mode := range []os.FileMode{0o600, 0o666, 0o604, 0o620, 0o622} {
			if keyAt(inputs, mode) != base {
				t.Errorf("installed %v: mode %o, differing from 0644 only in group and other read and write bits, changed the key", inputs.Installed, mode)
			}
		}
		keys := map[string]os.FileMode{base: 0o644}
		// Without owner-read an installed directory is keyed as an error that
		// never repeats, so only a repository path keys that bit as a value.
		distinct := []os.FileMode{0o744, 0o654, 0o645}
		if len(inputs.Installed) == 0 {
			distinct = append(distinct, 0o244)
		}
		for _, mode := range distinct {
			key := keyAt(inputs, mode)
			if earlier, seen := keys[key]; seen {
				t.Errorf("installed %v: mode %o replayed the key of mode %o", inputs.Installed, mode, earlier)
			}
			keys[key] = mode
		}
	}
}

func TestCheckoutIdentityNamesHeadTreeAndCleanliness(t *testing.T) {
	t.Parallel()
	root := fixture(t)
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
		command.Dir = root
		output, err := command.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(output))
	}
	want := "gate: head " + git("rev-parse", "HEAD") + " tree " + git("rev-parse", "HEAD^{tree}") + " clean="
	for _, change := range []struct {
		name  string
		apply func()
		clean bool
	}{
		{"committed", func() {}, true},
		{"ignored output", func() { write(t, root, "runs/output", "ignored\n") }, true},
		{"untracked file", func() { write(t, root, "src/new.txt", "new\n") }, false},
	} {
		change.apply()
		identity, err := checkoutIdentity(root)
		if err != nil {
			t.Fatal(err)
		}
		if identity != want+fmt.Sprint(change.clean) {
			t.Fatalf("%s: %q, want clean=%t", change.name, identity, change.clean)
		}
	}
	if err := os.Remove(filepath.Join(root, "src/new.txt")); err != nil {
		t.Fatal(err)
	}
	write(t, root, "src/input.txt", "staged\n")
	git("add", "src/input.txt")
	if identity, _ := checkoutIdentity(root); !strings.HasSuffix(identity, "clean=false") {
		t.Fatalf("staged change: %q", identity)
	}
}

// A declared input variable joins the key. Steps receive only the variables
// testenv names, so an input variable outside them is refused.
func TestEnvironmentInputsAreInputs(t *testing.T) {
	root := fixture(t)
	inputs := &Inputs{Paths: []string{"src/"}, Env: []string{"GOEXPERIMENT"}}
	t.Setenv("GOEXPERIMENT", "")
	os.Unsetenv("GOEXPERIMENT")
	unset := keyOf(t, root, inputs)
	t.Setenv("GOEXPERIMENT", "")
	if keyOf(t, root, inputs) == unset {
		t.Fatal("a declared environment variable, set but empty, did not join the key")
	}
	t.Setenv("GOEXPERIMENT", "1")
	set := keyOf(t, root, inputs)
	os.Unsetenv("GOEXPERIMENT")
	if keyOf(t, root, inputs) == set {
		t.Fatal("a declared environment variable did not join the key")
	}
	g := &gate{root: root, cacheDir: t.TempDir()}
	if err := g.loadFiles(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ERGO_GATE_ENV_INPUT", "1")
	_, err := g.key(&Step{Name: "s", Argv: []string{"true"}, Inputs: &Inputs{Paths: []string{"src/"}, Env: []string{"ERGO_GATE_ENV_INPUT"}}})
	if err == nil || !strings.Contains(err.Error(), "declares the input variable ERGO_GATE_ENV_INPUT, which no step receives") {
		t.Fatalf("an input variable no step receives was keyed: %v", err)
	}
}

// A step that reads Git history declares no inputs, so it can never replay a
// pass recorded while history it needs was present. The control removes only
// a commit's root tree and keeps the commit, as a partial object store would.
func TestHistoryReadingStepsNeverReplay(t *testing.T) {
	root := fixture(t)
	git := func(args ...string) string {
		t.Helper()
		command := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
		command.Dir = root
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	commit := git("rev-parse", "HEAD")
	tree := git("rev-parse", "HEAD^{tree}")
	reader := []*Step{{Name: "history", Argv: []string{"sh", "-c", `mkdir -p runs && echo run >> runs/history && git ls-tree "$1" -- src/input.txt`, "history", commit}}}
	cache := t.TempDir()
	for run := 1; run <= 2; run++ {
		if code, out := runGate(t, root, cache, reader); code != 0 || strings.Contains(out, "cached") || runs(t, root, "history") != run {
			t.Fatalf("run %d: exit %d, executions %d\n%s", run, code, runs(t, root, "history"), out)
		}
	}
	if err := os.Remove(filepath.Join(root, ".git", "objects", tree[:2], tree[2:])); err != nil {
		t.Fatal(err)
	}
	git("cat-file", "-e", commit+"^{commit}")
	code, out := runGate(t, root, cache, reader)
	if code != 1 || runs(t, root, "history") != 3 || !strings.Contains(out, "== history: FAILED") {
		t.Fatalf("a missing root tree did not fail the history reader: exit %d\n%s", code, out)
	}
}

// TestVetKeysGoSourcesAndEveryName: go vet replays after an edit of a file
// it does not read (a std .ergo file, which a package embeds), and runs
// again after an edit of a Go file, go.mod or go.sum, after a file is
// added or removed anywhere (an embed pattern's matches), and after a Go
// change. It catches gs21-vet-bases-ignored, gs21-vet-unlisted and
// gs21-vet-go-dropped (scripts/gate's ledger).
func TestVetKeysGoSourcesAndEveryName(t *testing.T) {
	inputs := vetInputs()
	root := fixture(t)
	write(t, root, "go.mod", "module example.test/vet\n")
	write(t, root, "lib/lib.go", "package lib\n")
	write(t, root, "lib/std/fields.ergo", "package json\n")
	withoutGo := *inputs
	withoutGo.Tools = nil
	if keyOf(t, root, inputs) == keyOf(t, root, &withoutGo) {
		t.Fatal("the Go version did not join the key")
	}
	before := keyOf(t, root, inputs)
	write(t, root, "lib/std/fields.ergo", "package json // edited\n")
	if keyOf(t, root, inputs) != before {
		t.Fatal("an edit of an embedded .ergo file ran vet again")
	}
	for _, change := range []struct {
		what string
		do   func()
	}{
		{"a Go edit", func() { write(t, root, "lib/lib.go", "package lib // edited\n") }},
		{"a go.mod edit", func() { write(t, root, "go.mod", "module example.test/vet\n\ngo 1.24\n") }},
		{"a new .ergo file", func() { write(t, root, "lib/std/more.ergo", "package json\n") }},
		{"a removed .ergo file", func() {
			if err := os.Remove(filepath.Join(root, "lib/std/fields.ergo")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		was := keyOf(t, root, inputs)
		change.do()
		if keyOf(t, root, inputs) == was {
			t.Fatalf("%s replayed vet", change.what)
		}
	}
}

func TestWayfinderSnapshotCheckKeysOnTheSnapshotSourcesAndTheCompiler(t *testing.T) {
	inputs := wayfinderSnapshotInputs()
	for name, want := range map[string]bool{
		"docs/wayfinder/snapshot.json": true, "compiler/cmd/wayfinder/main.ergo": true,
		"compiler/wayfinder/check.ergo": true, "compiler/ergo.mod": true, "go.mod": false,
	} {
		if selected(name, inputs) != want {
			t.Errorf("selected(%s) = %t, want %t", name, !want, want)
		}
	}
	root := fixture(t)
	write(t, root, "docs/wayfinder/snapshot.json", "{}\n")
	write(t, root, "cmd/wayfinder/main.go", "package main\n")
	withoutGo := *inputs
	withoutGo.Tools = nil
	if keyOf(t, root, inputs) == keyOf(t, root, &withoutGo) {
		t.Fatal("the Go version did not join the key")
	}
	before := keyOf(t, root, inputs)
	write(t, root, "docs/wayfinder/snapshot.json", "{\"changed\": true}\n")
	if keyOf(t, root, inputs) == before {
		t.Fatal("a snapshot edit replayed the recorded pass")
	}
}
