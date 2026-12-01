package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", dir, "-c", "user.name=reorg", "-c", "user.email=reorg@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/nonexistent/reorg-hooks"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=reorg", "GIT_AUTHOR_EMAIL=reorg@example.invalid", "GIT_COMMITTER_NAME=reorg", "GIT_COMMITTER_EMAIL=reorg@example.invalid")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func fixture(t *testing.T, extra map[string]string) string {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":                            "module old.local/x\n\ngo 1.27\n",
		"old/lib/lib.go":                    "package lib\n\n// F is old/lib's function.\nfunc F() string { return \"a\" }\n",
		"old/lib/lib_test.go":               "package lib\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestRead(t *testing.T) {\n\t_, _ = os.ReadFile(\"../../docs/x.md\")\n\t_, _ = os.ReadFile(\"../../nothere/x.md\")\n}\n",
		"old/lib/inner/i.go":                "package inner\n",
		"elib/oldq/q.ergo":                  "func F() int { 1 }\n",
		"sub/ergo.mod":                      "module sub\n",
		"sub/cmd/olddump/main.ergo":         "func main() {}\n",
		"app/main.ergo":                     "import elib/oldq\n\nfunc main() {\n\tlet r = R{..oldq.Zero(), A: oldq.F()}\n\tlet d = filepath.Join([]string{root, \"old\", \"lib\", \"inner\"})\n\tlet b = build(\"./cmd/olddump\")\n}\n",
		"bind/old.local/x/old/lib/lib.ergo": "extern go F func F() string\n",
		"old/libfront/f.go":                 "package libfront\n\n// G is old/libfront's.\nfunc G() string { return \"g\" }\n\nconst gen = \"package libfront\\n\"\n",
		"main.go":                           "package main\n\nimport (\n\t\"path/filepath\"\n\n\t\"old.local/x/old/lib\"\n\t\"old.local/x/old/libfront\"\n)\n\nfunc main() {\n\t_ = filepath.Join(\"old\", \"lib\", \"x\")\n\tprintln(lib.F(), libfront.G())\n}\n",
		"docs/x.md":                         "See [lib](../old/lib/lib.go), [front](../old/libfront/f.go) and https://github.com/a/b/blob/0123abcd/old/lib/lib.go.\n`libfront.G` lives in libfront.go.\n",
		"docs/decisions.md":                 "2026: old/lib was the library.\n",
		"testdata/notes.json":               "{\"x\": \"a\\told/lib/lib.go\", \"y\": \"[\\\"old\\\", \\\"lib\\\"]\"}\n",
		"tools/t.go":                        "package tools\n\nimport \"path/filepath\"\n\nvar P = filepath.Join(\"..\", \"old\", \"lib\")\n\n// Q builds with libfront.G in mind (libfront.go).\nvar Q = []string{\"./old/libfront\", \"./cmd/olddump\"}\n",
		"tools/u.go":                        "package tools\n\nimport \"old.local/x/old/libfront\"\n\nfunc U() string {\n\tfront := libfront.G()\n\treturn front\n}\n",
		"testdata/mutants.json":             "{\"mutants\": [\n  {\"name\": \"g\", \"file\": \"main.go\", \"from\": \"println(lib.F(), libfront.G())\", \"to\": \"println(lib.F())\", \"killers\": [\"old/libfront:TestG\"]}\n]}\n",
		"reorg.table": `module old.local/x new.example/x
path old/lib lib
path old/lib/inner lib/core
path old/libfront front
path elib/oldq elib/newq
path sub/cmd/olddump sub/cmd/newdump
ergopackage elib/newq oldq newq
gopackage front libfront front frontpkg
keep docs/decisions.md
list retired.txt
`,
	}
	for k, v := range extra {
		files[k] = v
	}
	writeTree(t, dir, files)
	gitIn(t, dir, "init", "-q")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestMoveIsIdempotentAndRewritesEveryReader is the law of the tool: a
// second run with the same table changes nothing, and the first moved
// every folder and rewrote every kind of reader (imports, Join runs,
// comments, climbing paths of a file whose depth changed, Markdown links,
// the package clause and its qualifiers, ledger rows anchored on them),
// leaving history, permalinks and unrelated paths as they were.
func TestMoveIsIdempotentAndRewritesEveryReader(t *testing.T) {
	dir := fixture(t, nil)
	table := filepath.Join(dir, "reorg.table")
	n, err := run(dir, table, false, true, "move", io.Discard)
	if err != nil || n == 0 {
		t.Fatalf("first run: %d changes, %v", n, err)
	}
	n, err = run(dir, table, false, true, "move", io.Discard)
	if err != nil || n != 0 {
		t.Fatalf("second run: %d changes, %v (want 0)", n, err)
	}
	if st := gitIn(t, dir, "status", "--porcelain"); st != "" {
		t.Fatalf("the move left changes uncommitted:\n%s", st)
	}
	want := map[string][]string{
		"go.mod":                          {"module new.example/x\n"},
		"lib/lib.go":                      {"// F is lib's function."},
		"lib/core/i.go":                   {"package inner\n"},
		"app/main.ergo":                   {"import elib/newq\n", "R{..newq.Zero(), A: newq.F()}", `[]string{root, "lib", "core"}`, `build("./cmd/newdump")`},
		"bind/new.example/x/lib/lib.ergo": {"extern go F"},
		"lib/lib_test.go":                 {`"../docs/x.md"`, `"../../nothere/x.md"`},
		"front/f.go":                      {"package front\n", "// G is front's.", `const gen = "package front\n"`},
		"main.go":                         {`"new.example/x/lib"`, `"new.example/x/front"`, `filepath.Join("lib", "x")`, "front.G()"},
		"docs/x.md":                       {"(../lib/lib.go)", "(../front/f.go)", "/blob/0123abcd/old/lib/lib.go", "`front.G` lives in libfront.go."},
		"docs/decisions.md":               {"old/lib was"},
		"testdata/notes.json":             {`a\tlib/lib.go`, `\"lib\"]`},
		"tools/t.go":                      {`filepath.Join("..", "lib")`, `"./front", "./cmd/newdump"`, "Q builds with front.G in mind (libfront.go)."},
		"tools/u.go":                      {`frontpkg "new.example/x/front"`, "front := frontpkg.G()"},
		"testdata/mutants.json":           {`"from": "println(lib.F(), front.G())"`, `"./front:TestG"`},
		"retired.txt":                     {"\nelib/oldq\nold.local/x\nold/lib\nold/lib/inner\nold/libfront\n"},
	}
	for name, parts := range want {
		got := read(t, dir, name)
		for _, p := range parts {
			if !strings.Contains(got, p) {
				t.Errorf("%s lacks %q:\n%s", name, p, got)
			}
		}
	}
	if strings.Contains(read(t, dir, "main.go"), "libfront") {
		t.Errorf("main.go still names libfront:\n%s", read(t, dir, "main.go"))
	}
	for _, gone := range []string{"old/lib/lib.go", "old/libfront/f.go", "lib/inner/i.go"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); err == nil {
			t.Errorf("%s was not moved", gone)
		}
	}
}

// TestMoveRefusesSuffixMarkersAndDirtyTrees: a quoted path opened by a
// slash is a suffix match whose new text could widen it (the std marker
// bug), and an uncommitted change would be mixed into the move; both
// refuse with the tree untouched.
func TestMoveRefusesSuffixMarkersAndDirtyTrees(t *testing.T) {
	dir := fixture(t, map[string]string{"marker.go": "package main\n\nconst marker = \"/old/lib/\"\n"})
	head := gitIn(t, dir, "rev-parse", "HEAD")
	_, err := run(dir, filepath.Join(dir, "reorg.table"), false, true, "move", io.Discard)
	if err == nil || !strings.Contains(err.Error(), "marker.go:3") {
		t.Fatalf("a suffix marker was not refused: %v", err)
	}
	if st := gitIn(t, dir, "status", "--porcelain"); st != "" || gitIn(t, dir, "rev-parse", "HEAD") != head {
		t.Fatalf("a refused move changed the tree:\n%s", st)
	}

	dir = fixture(t, nil)
	writeTree(t, dir, map[string]string{"main.go": "package main\n"})
	if _, err := run(dir, filepath.Join(dir, "reorg.table"), false, true, "move", io.Discard); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("a dirty tree was not refused: %v", err)
	}
}
