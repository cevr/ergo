package lower

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	runtimefiles "ergo.local/prototype/runtime"
)

// TestTestMainDeclaresNoHarness: the test build's main declares none of
// the harness, which is the runtime package testkit, so a store compiles
// the harness once for all its test binaries, not once per binary (FT13).
// It counts main's package-scope declarations that are a testkit entity,
// by its name or by the ergo-prefixed name the harness had when it was
// text in main, over the split property's generated programs. It kills
// the mutant ft13-harness-in-main (one harness function written into main
// again); no other test reads which declarations main holds.
func TestTestMainDeclaresNoHarness(t *testing.T) {
	src, err := runtimefiles.Files("runtime/testkit")
	if err != nil {
		t.Fatal(err)
	}
	kit := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range src {
		// Files holds the packages testkit imports too.
		if !strings.HasPrefix(f.Path, "runtime/testkit/") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Path, f.Data, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range topNames(file) {
			kit[n] = true
		}
	}
	if !kit["Try"] || !kit["Rand"] || !kit["ExploreAll"] {
		t.Fatalf("runtime/testkit declares %d names, not the harness", len(kit))
	}
	for _, seed := range []uint64{1, 2, 3} {
		g := genSplitProgram(seed)
		o := mustLowerUnit(t, "harness", g.check(t), true)
		file, err := parser.ParseFile(token.NewFileSet(), "main.go", o.mainGo(), 0)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		var copies []string
		for _, n := range topNames(file) {
			if kit[n] || (strings.HasPrefix(n, "ergo") && kit[strings.TrimPrefix(n, "ergo")]) {
				copies = append(copies, n)
			}
		}
		if len(copies) > 0 {
			t.Errorf("seed %d: the test main declares %d of the harness's entities, which testkit holds: %v", seed, len(copies), copies)
		}
		if !strings.Contains(o.mainGo(), `"`+runtimeModule+`/runtime/testkit"`) {
			t.Errorf("seed %d: the test main does not import runtime/testkit", seed)
		}
	}
}

// topNames are the package-scope names a Go file declares; a method is
// its type's, which is one of them.
func topNames(f *ast.File) []string {
	var out []string
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				out = append(out, d.Name.Name)
			}
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					out = append(out, s.Name.Name)
				case *ast.ValueSpec:
					for _, n := range s.Names {
						if n.Name != "_" {
							out = append(out, n.Name)
						}
					}
				}
			}
		}
	}
	return out
}
