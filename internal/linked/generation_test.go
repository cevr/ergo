package linked

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGenerationIncludesEveryDeclaredFile generates one linked package with
// a CLI (code, the least costly: about eight seconds) and holds that every
// file the package declares, its own Go and each generated CLI folder's
// files, is a key of the map Generate returns. Mutant linked-cli-not-written
// drops the generated CLI files from that map: TestLinkedGoIsFresh would see
// it, but the stamp no longer vouches after the edit, so it regenerates all
// four linked packages and runs past the mutant runner's deadline. A Go test
// because Generate is internal/linked's Go API; no Ergo test calls it.
func TestGenerationIncludesEveryDeclaredFile(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var p Package
	found := false
	for _, q := range Packages {
		if len(q.CLIs) > 0 {
			p, found = q, true
			break
		}
	}
	if !found {
		t.Fatal("no linked package has a CLI: the law tests nothing")
	}
	files, err := Generate(root, p)
	if err != nil {
		t.Fatal(err)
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
				t.Errorf("%s/%s is no file the generation of %s writes", dir, e.Name(), p.Name)
			}
		}
	}
}
