package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/linked"
)

// TestLinkedGoIsFresh: the stamp vouches for the checked-in generation of
// the linked packages (internal/linked), which is the pinned stage0
// (docs/specs/stage0-bump.md): its generator digest is this tree's and
// every file it lists hashes as listed, and the generated folders hold no
// other file. An edit of compiler/** or std/** Ergo leaves it green (the
// generation lags them, linked.Lags); an edit of the generator's Go (the
// stage0 checker, the lowering, a linked module in internal/linked) fails
// it until `go run ./scripts/linked` has run. On a miss it regenerates to
// name each stale file. It lives in cmd/ergo, the binary that links the
// packages, and runs in every tier, the fast one too: it skipped under
// -short, and main's code.go went stale through batch 22 unnoticed
// (SELFHOST-MERGE, codego-stale.md). Mutants linked-source-ignored, linked-exports-all,
// linked-ir-ignored, library-reach-main-only and linked-gofmt-one-pass
// (testdata/mutants.json); linked-cli-not-written is killed by
// internal/linked's TestGenerationIncludesEveryDeclaredFile, which generates
// one package instead of all four; the stamp's own mutants are
// internal/linked's.
func TestLinkedGoIsFresh(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	read := func(rel string) ([]byte, error) { return os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))) }
	stamp, _ := read(linked.StampFile)
	inputs, err := linked.GeneratorDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	fresh := linked.Fresh(stamp, inputs, read)
	if !fresh {
		t.Errorf("%s does not vouch for the generated files (the generator's Go changed or a file differs): run go run ./scripts/linked, a stage0 bump (docs/specs/stage0-bump.md); regenerating to name the stale files", linked.StampFile)
	}
	for _, p := range linked.Packages {
		var files map[string][]byte
		if !fresh {
			files, err = linked.Generate(root, p)
			if err != nil {
				t.Fatal(err)
			}
			for _, rel := range linked.Sorted(files) {
				have, err := read(rel)
				if err != nil || !bytes.Equal(have, files[rel]) {
					t.Errorf("%s is stale: run go run ./scripts/linked", rel)
				}
			}
		} else {
			files = stampedFiles(stamp)
		}
		dirs := []string{p.Dir()}
		for _, c := range p.CLIs {
			dirs = append(dirs, p.Dir()+"/ergo/"+c.Dir)
		}
		for _, dir := range dirs {
			entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.IsDir() || strings.HasSuffix(e.Name(), "_test.go") {
					continue
				}
				if _, ok := files[dir+"/"+e.Name()]; !ok {
					t.Errorf("%s/%s is no file the generation of %s writes: remove it", dir, e.Name(), p.Name)
				}
			}
		}
	}
}

// stampedFiles is the set of paths a stamp lists.
func stampedFiles(stamp []byte) map[string][]byte {
	out := map[string][]byte{}
	lines := strings.Split(strings.TrimSuffix(string(stamp), "\n"), "\n")
	for _, line := range lines[1:] {
		if _, rel, ok := strings.Cut(line, " "); ok {
			out[rel] = nil
		}
	}
	return out
}
