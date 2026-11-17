package residue

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestStdEmbedIsALeaf holds the checkout to GS25's layout: internal/sketch/std
// holds only the embed of the std sources (embed.go), its Go API is
// internal/sketch/stdlib, and only stdlib imports std. Go recompiles every
// importer of a package whose embedded files changed, so a std edit then
// recompiles std and stdlib and stops there. A lane that imports std again,
// or adds a Go file to it, fails here; go run ./scripts/gs25-move-std-api
// moves it. The check reads the tracked Go files, as residue reads every
// tracked file: it was scripts/gs25-move-std-api's TestCheckoutKeepsStdALeaf,
// whose walk of the whole checkout made a docs edit reach that package
// (I22 Q11).
func TestStdEmbedIsALeaf(t *testing.T) {
	const (
		leaf = "internal/sketch/std"
		api  = "internal/sketch/stdlib"
	)
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", "*.go")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	fset := token.NewFileSet()
	for _, name := range strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if name == "" || strings.Contains("/"+name, "/testdata/") {
			continue
		}
		dir := path.Dir(name)
		if dir == leaf && path.Base(name) != "embed.go" {
			t.Errorf("%s: std holds only embed.go; its API is %s (go run ./scripts/gs25-move-std-api)", name, api)
		}
		src, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(name)))
		if err != nil {
			if os.IsNotExist(err) {
				continue // deleted in the working tree
			}
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, parser.ImportsOnly)
		if err != nil {
			continue // not this check's to judge
		}
		for _, spec := range f.Imports {
			p, _ := strconv.Unquote(spec.Path.Value)
			if p == "ergo.local/prototype/"+leaf && dir != api {
				t.Errorf("%s imports %s; only %s does, so a std edit stops at it (go run ./scripts/gs25-move-std-api)", name, leaf, api)
			}
		}
	}
}
