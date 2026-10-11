package testinputs

import (
	"os"
	"os/exec"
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
	if _, err := exec.LookPath("bun"); err != nil {
		t.Skip("bun reports script module graphs; it is not installed")
	}
	f.write("scripts/main.mjs", "import \"./side.mjs\";\nexport * from \"../shared/util.js\";\nconst late = await import(\"./late\");\nimport { x } from \"effect\";\nconsole.log(late, x);\n")
	f.write("scripts/side.mjs", "require(\"./cjs.cjs\");\n")
	f.write("scripts/cjs.cjs", "module.exports = 1;\n")
	f.write("scripts/late.mjs", "export default 1;\n")
	f.write("shared/util.js", "export {};\n")
	f.write("shared/tsconfig.json", "{ \"extends\": \"./base\" }\n")
	f.write("shared/base.json", "{ \"extends\": [\"../root.json\"] }\n")
	f.write("root.json", "{}\n")
	f.write("node_modules/effect/package.json", "{ \"name\": \"effect\", \"main\": \"index.js\" }\n")
	f.write("node_modules/effect/index.js", "export const x = 1;\n")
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
		// The module graph as Bun resolves it, including the extensionless
		// dynamic import and the package behind a bare specifier.
		at("open", "scripts/main.mjs"),
		at("open", "scripts/side.mjs"),
		at("open", "scripts/cjs.cjs"),
		at("open", "scripts/late.mjs"),
		at("open", "shared/util.js"),
		at("open", "node_modules/effect/index.js"),
		// The resolution context around each module, present or absent.
		at("stat", "scripts/node_modules"),
		at("stat", "shared/node_modules"),
		at("open", "node_modules"),
		at("open", "node_modules/effect"),
		at("open", "scripts/package.json"),
		at("open", "shared/package.json"),
		at("open", "package.json"),
		at("open", "scripts/tsconfig.json"),
		at("open", "scripts/jsconfig.json"),
		at("open", "shared/tsconfig.json"),
		at("open", "shared/base"),
		at("open", "shared/base.json"),
		at("open", "root.json"),
		at("open", "shared/jsconfig.json"),
		at("open", "tsconfig.json"),
		at("open", "jsconfig.json"),
		// Plain arguments.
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
		{[]string{"run", "-compiler", "gc", "-pgo", "off", "./tool"}, "/repo/cmd/ef", nil, []string{"./tool"}},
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
	// A flag of unknown arity could swallow the package pattern; refusing it
	// keeps a new go flag from silently under-declaring.
	if _, _, err := parseGo("/repo", []string{"run", "-newflag", "./tool"}); err == nil {
		t.Error("an unknown go flag parsed")
	}
}
