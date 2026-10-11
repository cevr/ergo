package testinputs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) { os.Exit(Run(m, filepath.Join("..", ".."))) }

// fixture writes files under a temporary module root with distinct
// modification times well in the past: cmd/go refuses to cache a result
// that read a file modified in the last two seconds, which would make every
// "not cached" assertion pass vacuously.
type fixture struct {
	t     *testing.T
	root  string
	clock time.Time
}

func newFixture(t *testing.T) *fixture {
	return &fixture{t: t, root: t.TempDir(), clock: time.Now().Add(-time.Hour)}
}

func (f *fixture) write(name, content string) {
	f.t.Helper()
	path := filepath.Join(f.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
	f.clock = f.clock.Add(time.Second)
	if err := os.Chtimes(path, f.clock, f.clock); err != nil {
		f.t.Fatal(err)
	}
}

// TestDeclaredInputsInvalidateCachedResults drives cmd/go over a fixture
// module whose tests use this package's source, proving that editing what a
// subprocess reads misses Go's test cache: the installed dependencies, the
// tool digest, a script argument and its relative import, and the sources of
// a package that a go subprocess builds but the test does not import.
func TestDeclaredInputsInvalidateCachedResults(t *testing.T) {
	f := newFixture(t)
	f.write("go.mod", "module fixture\n\ngo 1.22\n")
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if !strings.HasSuffix(name, "_test.go") {
			source, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			f.write(filepath.Join("testinputs", name), string(source))
		}
	}
	f.write("probe/probe_test.go", `package probe

import (
	"os"
	"testing"

	"fixture/testinputs"
)

func TestMain(m *testing.M) { os.Exit(testinputs.Run(m, "..")) }

func TestProbe(t *testing.T) {
	output, err := testinputs.Command(t, "..", "go", "run", "./tool", "scripts/main.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}
`)
	f.write("tool/main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n\t\"fixture/lib\"\n)\n\nfunc main() {\n\tdata, err := os.ReadFile(os.Args[1])\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\tfmt.Println(lib.Size(data))\n}\n")
	f.write("lib/lib.go", "package lib\n\nfunc Size(data []byte) int { return len(data) }\n")
	f.write("scripts/main.mjs", "import { one } from \"./lib.mjs\";\nconsole.log(one);\n")
	f.write("scripts/lib.mjs", "export const one = 1;\n")
	f.write("node_modules/.store/dep@1/index.js", "export const one = 1\n")
	if err := os.Symlink(".store/dep@1", filepath.Join(f.root, "node_modules/dep")); err != nil {
		t.Fatal(err)
	}
	cached := func(digest string) bool {
		t.Helper()
		// The fixture's go test runs this package's own Command, which
		// starts go itself; keep its go run on this module and offline.
		command := Command(t, f.root, "go", "test", "./probe")
		command.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local", ToolDigest+"="+digest)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("go test: %v\n%s", err, output)
		}
		return strings.Contains(string(output), "(cached)")
	}
	cached("one")
	if !cached("one") {
		t.Fatal("an unchanged run was not cached; the fixture cannot observe invalidation")
	}
	for _, edit := range []struct{ name, file, content string }{
		{"an edited dependency behind a symlink", "node_modules/.store/dep@1/index.js", "export const one = 2 // edited\n"},
		{"an added dependency file", "node_modules/.store/dep@1/added.js", "export {}\n"},
		{"an edited script argument", "scripts/main.mjs", "import { one } from \"./lib.mjs\"; // edited\nconsole.log(one);\n"},
		{"an edited relative import of a script", "scripts/lib.mjs", "export const one = 1; // edited\n"},
		{"an edited main package a go subprocess runs", "tool/main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n\t\"fixture/lib\"\n)\n\n// edited\nfunc main() {\n\tdata, err := os.ReadFile(os.Args[1])\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\tfmt.Println(lib.Size(data))\n}\n"},
		{"an edited package a go subprocess imports", "lib/lib.go", "package lib\n\n// edited\nfunc Size(data []byte) int { return len(data) }\n"},
	} {
		f.write(edit.file, edit.content)
		if cached("one") {
			t.Fatalf("%s replayed the cached result", edit.name)
		}
	}
	if cached("two") {
		t.Fatal("a changed tool digest replayed the cached result")
	}
	if !cached("two") {
		t.Fatal("an unchanged run was not cached after invalidation")
	}
}

func TestEntriesDeclareEachResolvedDirectoryOnce(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "node_modules/.store/a/lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".store/a", filepath.Join(root, "node_modules/a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(root, "node_modules/.store/a/lib/cycle")); err != nil {
		t.Fatal(err)
	}
	entries, err := Entries(filepath.Join(root, "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	opens := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry, "open ") {
			opens++
		}
	}
	// node_modules, .store, .store/a and .store/a/lib: the link to a and the
	// cycle back to it resolve to directories already declared.
	if opens != 4 || entries[0] != "getenv "+ToolDigest+"\n" {
		t.Fatalf("entries = %q", entries)
	}
	absent, err := Entries(filepath.Join(root, "missing"))
	if err != nil || len(absent) != 2 || !strings.HasPrefix(absent[1], "stat ") {
		t.Fatalf("absent tree entries = %q, %v", absent, err)
	}
}

func TestArgumentsDeclareRepositoryPaths(t *testing.T) {
	f := newFixture(t)
	f.write("scripts/main.mjs", "import \"./side.mjs\";\nexport * from \"../shared/util.js\";\nconst late = await import(\"./late\");\nimport { x } from \"effect\";\n")
	f.write("scripts/side.mjs", "require(\"./cjs.cjs\");\n")
	f.write("scripts/cjs.cjs", "module.exports = 1;\n")
	f.write("shared/util.js", "export {};\n")
	f.write("fixtures/a/b.txt", "b\n")
	f.write("config.json", "{}\n")
	outside := t.TempDir()
	d := &declarer{root: f.root, base: filepath.Join(f.root, "scripts"), scripts: map[string]bool{}}
	for _, arg := range []string{"main.mjs", "run", "../fixtures", "--config=../config.json", "../missing.json", outside, "-o"} {
		if err := d.argument(arg); err != nil {
			t.Fatal(err)
		}
	}
	at := func(op, name string) string { return op + " " + filepath.Join(f.root, name) + "\n" }
	want := []string{
		at("open", "scripts/main.mjs"),
		at("open", "scripts/side.mjs"),
		at("open", "scripts/cjs.cjs"),
		at("open", "shared/util.js"),
		at("open", "scripts"), // ./late names no file as written
		at("open", "scripts/package.json"),
		at("open", "shared/package.json"),
		at("open", "package.json"),
		at("open", "fixtures"),
		at("open", "fixtures/a"),
		at("open", "config.json"),
		at("stat", "missing.json"),
	}
	slices.Sort(want)
	got := slices.Clone(d.entries)
	slices.Sort(got)
	got = slices.Compact(got)
	if !slices.Equal(got, want) {
		t.Fatalf("entries:\n%q\nwant:\n%q", got, want)
	}
}

// A tree argument covers what Git would track: an ignored build output that
// another gate step rewrites during the run is neither entered nor allowed
// to change its parent's entry.
func TestTreesLeaveOutWhatGitIgnores(t *testing.T) {
	f := newFixture(t)
	f.write(".gitignore", "bin/\n*.log\n")
	f.write("src/a.ef", "a\n")
	f.write("src/run.log", "noise\n")
	f.write("bin/ef", "binary\n")
	f.write("README.md", "readme\n")
	if output, err := Command(t, f.root, "git", "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v\n%s", err, output)
	}
	if output, err := Command(t, f.root, "git", "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v\n%s", err, output)
	}
	d := &declarer{root: f.root, base: f.root, scripts: map[string]bool{}, view: &repoView{}}
	if err := d.tree(f.root); err != nil {
		t.Fatal(err)
	}
	at := func(op, name string) string { return op + " " + filepath.Join(f.root, name) + "\n" }
	want := []string{
		at("open", ".gitignore"),
		at("open", "README.md"),
		at("open", "src/a.ef"),
	}
	got := slices.Clone(d.entries)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("entries:\n%q\nwant:\n%q", got, want)
	}
}

func TestParseGoFindsLoadedPackages(t *testing.T) {
	for _, c := range []struct {
		args     []string
		dir      string
		flags    []string
		patterns []string
	}{
		{[]string{"build", "-o", "out/bin", "../../examples/lintpack/cmd/policy-lint"}, "/repo/cmd/ef", nil, []string{"../../examples/lintpack/cmd/policy-lint"}},
		{[]string{"build", "-trimpath", "-mod=readonly", "-o", "x", "."}, "/repo/cmd/ef", []string{"-mod=readonly"}, []string{"."}},
		{[]string{"build", "-overlay", "o.json", "-o", "x", "./cmd/ef"}, "/repo/cmd/ef", []string{"-overlay=o.json"}, []string{"./cmd/ef"}},
		{[]string{"run", "-race", "."}, "/repo/cmd/ef", nil, []string{"."}},
		{[]string{"run", ".", "-o", "program-flag", "arg"}, "/repo/cmd/ef", nil, []string{"."}},
		{[]string{"run", "a.go", "b.go", "c.txt"}, "/repo/cmd/ef", nil, []string{"a.go", "b.go"}},
		{[]string{"test", "-run", "^$", "./runtime"}, "/repo/cmd/ef", nil, []string{"./runtime"}},
		{[]string{"test", "./probe", "-count", "1", "-tags", "x"}, "/repo/cmd/ef", []string{"-tags=x"}, []string{"./probe"}},
		{[]string{"list", "-deps", "-C", "../lint", "./..."}, "/repo/cmd/lint", nil, []string{"./..."}},
		{[]string{"build"}, "/repo/cmd/ef", nil, []string{"."}},
	} {
		invocation, ok, err := parseGo("/repo/cmd/ef", c.args)
		if err != nil || !ok || invocation.dir != c.dir || !slices.Equal(invocation.listFlags, c.flags) || !slices.Equal(invocation.patterns, c.patterns) {
			t.Errorf("parseGo(%q) = %+v, %v, %v", c.args, invocation, ok, err)
		}
	}
	if _, ok, _ := parseGo("/repo", []string{"version"}); ok {
		t.Error("go version loads no packages")
	}
	if _, _, err := parseGo("/repo", []string{"build", "-o"}); err == nil {
		t.Error("a value flag without its value parsed")
	}
}
