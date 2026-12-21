package residue

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestErgoDeclSpansMatchTheParser holds the mutant runner's Ergo
// declarations, read line by line (scripts/mutants/anchor.ErgoDecls,
// which keeps the parser out of the runner's and the gate's closures) to
// the parser, on
// every .ergo file a ledger row anchors in by declaration (MN0
// DECL-ANCHOR): the named declarations start where the parser's top-level
// declarations start (their doc comments included), in the same order,
// and each span holds its declaration and stops before the next. So a row
// located inside a declaration's span is inside that declaration's text.
// Mutant: anchor-ergo-doc-across-blank (a span that takes in the comments
// and blank lines above a declaration's doc comment).
func TestErgoDeclSpansMatchTheParser(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]bool{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "tmp") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "mutants.json" || filepath.Base(filepath.Dir(path)) != "testdata" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var l struct {
			Mutants []struct{ File, Decl string } `json:"mutants"`
		}
		if err := json.Unmarshal(data, &l); err != nil {
			return nil // compiler/hygiene's LedgerFindings reports it
		}
		for _, m := range l.Mutants {
			if m.Decl != "" && strings.HasSuffix(m.File, ".ergo") {
				files[m.File] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if why := declSpansDiffer(src); why != "" {
			t.Errorf("%s: %s", name, why)
		}
	}
}
