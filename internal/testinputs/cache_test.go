package testinputs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// link creates a symbolic link under the fixture root.
func (f *fixture) link(target, name string) {
	f.t.Helper()
	path := filepath.Join(f.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		f.t.Fatal(err)
	}
}

// TestDeclaredInputsInvalidateCachedResults drives cmd/go over a fixture
// module whose tests use this package's source, proving that editing what a
// subprocess reads misses Go's test cache. It runs twice: in a checkout
// without Git, where trees are walked on disk, and in a Git checkout, where
// they come from Git's view as in the repository itself.
//
// Each edit must miss the cache on its own, and is checked independently: a
// missed edit is reported and the next edit still decides by itself whether
// the cache is invalidated.
func TestDeclaredInputsInvalidateCachedResults(t *testing.T) {
	if _, err := exec.LookPath("bun"); err != nil {
		t.Skip("bun reports script module graphs; it is not installed")
	}
	for _, git := range []bool{false, true} {
		name := "disk"
		if git {
			name = "git"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testInvalidation(t, git)
		})
	}
}

func testInvalidation(t *testing.T, git bool) {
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
	for _, args := range [][]string{
		{"bun", "scripts/main.mjs", "data"},
		{"go", "run", "./tool", "data/a.txt"},
	} {
		output, err := testinputs.Command(t, "..", args[0], args[1:]...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, output)
		}
	}
}
`)
	tool := "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n\t\"fixture/lib\"\n)\n\nfunc main() {\n\tdata, err := os.ReadFile(os.Args[1])\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\tfmt.Println(lib.Size(data))\n}\n"
	f.write("tool/main.go", tool)
	f.write("lib/lib.go", "package lib\n\nfunc Size(data []byte) int { return len(data) }\n")
	f.write(".gitignore", "/node_modules\n")
	// A bare specifier resolved through a linked package, and an
	// extensionless relative import whose own import chains on.
	f.write("scripts/main.mjs", "import { x } from \"effect\";\nimport { y } from \"./bridge\";\nconsole.log(x, y);\n")
	f.write("scripts/bridge.js", "export { y } from \"./deep/leaf.mjs\";\n")
	f.write("scripts/deep/leaf.mjs", "export const y = 1;\n")
	// A module bun runs before the script because bunfig names it.
	f.write("bunfig.toml", "preload = [\"./boot/preload.mjs\"]\n")
	f.write("boot/preload.mjs", "globalThis.preloaded = true;\n")
	f.write("node_modules/.store/effect@1/package.json", "{ \"name\": \"effect\", \"main\": \"index.js\" }\n")
	f.write("node_modules/.store/effect@1/index.js", "export const x = 1;\n")
	f.link(".store/effect@1", "node_modules/effect")
	f.write("data/a.txt", "a\n")
	f.write("linked/x.txt", "x\n")
	f.link("../linked", "data/link")
	if git {
		for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
			if output, err := Command(t, f.root, "git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %s: %v\n%s", args[0], err, output)
			}
		}
	}
	cached := func(digest string) bool {
		t.Helper()
		// The fixture's go test runs this package's own Command, which
		// starts go itself; keep its go run on this module and offline.
		command := Command(t, f.root, "go", "test", "./probe")
		command.Env = append(os.Environ(), "GOFLAGS=-buildvcs=false", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local", ToolDigest+"="+digest)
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
	type write struct{ file, content string }
	for _, edit := range []struct {
		name string
		// setup is written first and need not miss the cache: it is not yet
		// an input. writes then must.
		setup, writes []write
	}{
		{"an edited dependency behind a symlink", nil, []write{{"node_modules/.store/effect@1/index.js", "export const x = 2; // edited\n"}}},
		{"an added dependency file", nil, []write{{"node_modules/.store/effect@1/added.js", "export {};\n"}}},
		{"an edited script argument", nil, []write{{"scripts/main.mjs", "import { x } from \"effect\";\nimport { y } from \"./bridge\";\nconsole.log(x, y); // edited\n"}}},
		{"an edited module behind an extensionless import", nil, []write{{"scripts/deep/leaf.mjs", "export const y = 2; // edited\n"}}},
		{"an added sibling Bun picks before the resolved module", nil, []write{{"scripts/bridge.ts", "export { y } from \"./deep/leaf.mjs\";\n"}}},
		{"an edited module a bunfig preload names", nil, []write{{"boot/preload.mjs", "globalThis.preloaded = 2; // edited\n"}}},
		{"a nested node_modules package that shadows the root one", nil, []write{
			{"scripts/node_modules/effect/package.json", "{ \"name\": \"effect\", \"main\": \"index.js\" }\n"},
			{"scripts/node_modules/effect/index.js", "export const x = 3;\n"},
		}},
		{"an added tsconfig whose paths remap the package", []write{{"scripts/shadow.js", "export const x = 4;\n"}}, []write{
			{"scripts/tsconfig.json", "{ \"compilerOptions\": { \"baseUrl\": \".\", \"paths\": { \"effect\": [\"./shadow.js\"] } } }\n"},
		}},
		{"an edited module that tsconfig paths resolve to", nil, []write{{"scripts/shadow.js", "export const x = 5; // edited\n"}}},
		{"an edited main package a go subprocess runs", nil, []write{{"tool/main.go", strings.Replace(tool, "func main", "// edited\nfunc main", 1)}}},
		{"an edited package a go subprocess imports", nil, []write{{"lib/lib.go", "package lib\n\n// edited\nfunc Size(data []byte) int { return len(data) }\n"}}},
		{"a file added to a tree argument", nil, []write{{"data/b.txt", "b\n"}}},
		{"an edited file in a tree argument", nil, []write{{"data/a.txt", "a edited\n"}}},
		{"an edited file behind a linked directory in a tree argument", nil, []write{{"linked/x.txt", "x edited\n"}}},
	} {
		for _, w := range edit.setup {
			f.write(w.file, w.content)
		}
		if len(edit.setup) > 0 {
			cached("one") // settle the cache on the setup
		}
		for _, w := range edit.writes {
			f.write(w.file, w.content)
		}
		if cached("one") {
			t.Errorf("%s replayed the cached result", edit.name)
		}
	}
	if cached("two") {
		t.Error("a changed tool digest replayed the cached result")
	}
	if !cached("two") {
		t.Error("an unchanged run was not cached after invalidation")
	}
}
