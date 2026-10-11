package testinputs

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRuntimeCommandsDeclareScriptGraphs(t *testing.T) {
	if _, err := exec.LookPath("bun"); err != nil {
		t.Skip("bun reports script module graphs; it is not installed")
	}
	f := newFixture(t)
	f.write("scripts/main.mjs", "import \"./side.mjs\";\nexport * from \"../shared/util.js\";\nconst late = await import(\"./late\");\nimport { x } from \"effect\";\nconsole.log(late, x);\n")
	f.write("scripts/side.mjs", "require(\"./cjs.cjs\");\n")
	f.write("scripts/cjs.cjs", "module.exports = 1;\n")
	f.write("scripts/late.mjs", "export default 1;\n")
	f.write("scripts/bunfig.toml", "# preloads\npreload = [\n  \"./pre.mjs\", # first\n]\n[test]\npreload = \"./test-pre.mjs\"\n")
	f.write("scripts/pre.mjs", "export {};\n")
	f.write("scripts/test-pre.mjs", "export {};\n")
	f.write("shared/util.js", "export {};\n")
	// A JSON escape in extends decodes to ./base.
	f.write("shared/tsconfig.json", "{ \"extends\": \"\\u002e/base\" }\n")
	f.write("shared/base.json", "{ \"extends\": [\"../root.json\"] }\n")
	f.write("root.json", "{}\n")
	f.write("node_modules/effect/package.json", "{ \"name\": \"effect\", \"main\": \"index.js\" }\n")
	f.write("node_modules/effect/index.js", "export const x = 1;\n")
	f.write("fixtures/a/b.txt", "b\n")
	f.write("config.json", "{}\n")
	outside := t.TempDir()
	d := &declarer{root: f.root, base: filepath.Join(f.root, "scripts"), scripts: map[string]bool{}}
	if err := d.command("bun", []string{"--silent", "run", "main.mjs", "../fixtures", "--config=../config.json", "../missing.json", outside, "-o"}); err != nil {
		t.Fatal(err)
	}
	at := func(op, name string) string { return op + " " + filepath.Join(f.root, name) + "\n" }
	want := []string{
		// The module graph as Bun resolves it, including the extensionless
		// dynamic import and the package behind a bare specifier, and the
		// preloads bunfig names.
		at("open", "scripts/main.mjs"),
		at("open", "scripts/side.mjs"),
		at("open", "scripts/cjs.cjs"),
		at("open", "scripts/late.mjs"),
		at("open", "scripts/pre.mjs"),
		at("open", "scripts/test-pre.mjs"),
		at("open", "shared/util.js"),
		at("open", "node_modules/effect/index.js"),
		// Each module's directory, and the context around it, present or
		// absent.
		at("open", "scripts"),
		at("open", "shared"),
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
		// What bun reads from its working directory.
		at("open", "scripts/bunfig.toml"),
		at("open", "scripts/.env"),
		at("open", "scripts/.env.local"),
		at("open", "scripts/.env.development"),
		at("open", "scripts/.env.development.local"),
		at("open", "scripts/.env.production"),
		at("open", "scripts/.env.production.local"),
		at("open", "scripts/.env.test"),
		at("open", "scripts/.env.test.local"),
		// The script's own arguments, as paths.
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

// Only what a runtime executes is graphed: a script-named argument to any
// other command is a path, so a fixture that does not build is no error.
func TestOnlyExecutedScriptsAreGraphed(t *testing.T) {
	f := newFixture(t)
	f.write("broken.mjs", "import { from \"nowhere\n")
	d := &declarer{root: f.root, base: f.root, scripts: map[string]bool{}}
	if err := d.command("git", []string{"diff", "--no-index", "broken.mjs", "broken.mjs"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"open " + filepath.Join(f.root, "broken.mjs") + "\n"}; !slices.Equal(slices.Compact(d.entries), want) {
		t.Fatalf("entries = %q, want %q", d.entries, want)
	}
}

// A file tsc checks is graphed like a script; its other arguments are paths.
func TestTypeScriptInputsAreGraphed(t *testing.T) {
	if _, err := exec.LookPath("bun"); err != nil {
		t.Skip("bun reports script module graphs; it is not installed")
	}
	f := newFixture(t)
	f.write("check/main.ts", "import { y } from \"../lib/dep\";\nexport const z: number = y;\n")
	f.write("lib/dep.ts", "export const y = 1;\n")
	d := &declarer{root: f.root, base: f.root, scripts: map[string]bool{}}
	if err := d.command("tsc", []string{"--noEmit", "--module", "nodenext", "check/main.ts"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"open check/main.ts", "open lib/dep.ts", "open lib", "open check", "open check/tsconfig.json"} {
		op, name, _ := strings.Cut(want, " ")
		if entry := op + " " + filepath.Join(f.root, name) + "\n"; !slices.Contains(d.entries, entry) {
			t.Errorf("tsc did not declare %q; entries:\n%s", entry, strings.Join(d.entries, ""))
		}
	}
}

// A runtime flag or bunfig key outside the model fails the declaration.
func TestUnmodelledRuntimeOptionsFailClosed(t *testing.T) {
	for _, c := range []struct {
		target string
		args   []string
	}{
		{"bun", []string{"--conditions=custom", "main.mjs"}},
		{"bun", []string{"--conditions", "custom", "main.mjs"}},
		{"bun", []string{"--eval", "console.log(1)"}},
		{"bun", []string{"-e", "console.log(1)"}},
		{"bun", []string{"-p", "1"}},
		{"bun", []string{"--tsconfig-override=x.json", "main.mjs"}},
		{"bun", []string{"test"}},
		{"bun", []string{"build", "main.mjs"}},
		{"bun", []string{"x", "tsc"}},
		{"bun", nil},
		{"bun", []string{"-"}},
		{"node", []string{"--loader", "x.mjs", "main.mjs"}},
		{"node", []string{"--conditions=custom", "main.mjs"}},
		{"node", []string{"--input-type=module", "-e", "1"}},
		{"node", []string{"--preserve-symlinks=1", "main.mjs"}},
	} {
		if _, err := parseRuntime(c.target, c.args); err == nil {
			t.Errorf("%s %q parsed", c.target, c.args)
		}
	}
	for _, c := range []struct {
		target string
		args   []string
		want   runtimeCommand
	}{
		{"bun", []string{"--silent", "run", "-r", "a.mjs", "--preload=b.mjs", "main.mjs", "--conditions=x"}, runtimeCommand{preloads: []string{"a.mjs", "b.mjs"}, script: "main.mjs", rest: []string{"--conditions=x"}}},
		// --no-install only refuses auto-install; it loads nothing.
		{"bun", []string{"run", "--no-install", "main.ts"}, runtimeCommand{script: "main.ts"}},
		{"node", []string{"--preserve-symlinks", "--import", "file:///s.mjs", "--", "main.mjs", "-e"}, runtimeCommand{options: []string{"--preserve-symlinks"}, preloads: []string{"file:///s.mjs"}, script: "main.mjs", rest: []string{"-e"}}},
	} {
		got, err := parseRuntime(c.target, c.args)
		if err != nil || !slices.Equal(got.options, c.want.options) || !slices.Equal(got.preloads, c.want.preloads) || got.script != c.want.script || !slices.Equal(got.rest, c.want.rest) {
			t.Errorf("parseRuntime(%s, %q) = %+v, %v; want %+v", c.target, c.args, got, err, c.want)
		}
	}
	for _, bunfig := range []string{
		"plugins = [\"./plugin.ts\"]\n",
		"[serve.static]\nplugins = [\"./plugin.ts\"]\n",
		"[install]\npreload = \"./x.mjs\"\n",
		"preload = 3\n",
	} {
		f := newFixture(t)
		f.write("bunfig.toml", bunfig)
		f.write("main.mjs", "export {};\n")
		d := &declarer{root: f.root, base: f.root, scripts: map[string]bool{}}
		if err := d.command("bun", []string{"main.mjs"}); err == nil || !strings.Contains(err.Error(), "bunfig.toml") {
			t.Errorf("bunfig %q: err = %v", bunfig, err)
		}
	}
	// A preload by package name is not modelled either.
	f := newFixture(t)
	f.write("main.mjs", "export {};\n")
	d := &declarer{root: f.root, base: f.root, scripts: map[string]bool{}}
	if err := d.command("bun", []string{"--preload", "some-package", "main.mjs"}); err == nil {
		t.Error("a package preload declared")
	}
}
