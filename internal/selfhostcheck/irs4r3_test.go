package selfhostcheck

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/experimental/irspike"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/testwait"
)

// TestFoldTableHoldsItsSites kills lower-s4r3-fold-kept and
// lower-s4r3-fold-site, the two rows of compiler/fold's table that this
// head keeps alive after the old lowering goes: the table over the s4r3
// fixture keeps a closed call the evaluator refuses (PortS4r3Ten(0) in
// PortS4r3FoldKept) as Kept, as Go keeps it; and it keys every entry by
// its call's own site, the callee's byte offset in its file, so the value
// of a plain call (PortS4r3Seven in PortS4r3FoldSum, PortS4r3Greet in
// PortS4r3FoldGreet) is found there and nowhere else.
//
// The old lowering (through irdump's -folds) was the table's only reader,
// so this test reads the producer's table directly: it builds
// compiler/cmd/folddump, the same fold.Table behind a command, and runs it
// over the fixture's manifest. It builds and runs Go binaries because the
// table is computed by the compiled Ergo program; full tier only.
func TestFoldTableHoldsItsSites(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	foldBin := filepath.Join(t.TempDir(), "folddump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", foldBin, "./cmd/folddump"); err != nil {
		t.Fatalf("ergo build ./cmd/folddump: %v\n%s", err, o)
	}
	fixture := filepath.Join(repoRoot(), "internal", "selfhostcheck", "testdata", "bind", "port_s4r3")
	readerDir, producerDir := filepath.Join(fixture, "reader"), filepath.Join(fixture, "producer")
	u, err := irspike.Load(readerDir)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	line := func(name, dir string, pkg *check.Package) string {
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		e, f := filepath.Join(tmp, name+"-ext"), filepath.Join(tmp, name+"-foreign")
		writeLines(t, e, ext)
		writeLines(t, f, foreign)
		return strings.Join(append([]string{importPath(dir, pkg), e, f}, ergoFiles(t, dir)...), " ")
	}
	var producerPkg *check.Package
	for _, imp := range u.Imports {
		if imp.Package != nil && len(imp.Sources) > 0 && filepath.Dir(imp.Sources[0].Path) == producerDir {
			producerPkg = imp.Package
		}
	}
	if producerPkg == nil {
		t.Fatal("reader's unit holds no producer")
	}
	bases := []string{stdDir()}
	for _, p := range []string{"option", "collections", "core", "bits", "strings", "utf8", "semver", "decimal"} {
		bases = append(bases, filepath.Join(stdDir(), p))
	}
	lines := make([]string, len(bases))
	eachGoPackage(bases, func(i int, pkg *check.Package) {
		lines[i] = line(fmt.Sprintf("base%d", i), bases[i], pkg)
	})
	for i, l := range lines {
		if l == "" {
			t.Fatalf("std %s did not check", bases[i])
		}
	}
	readerPath := importPath(readerDir, u.Package)
	manifest := filepath.Join(tmp, "manifest")
	writeLines(t, manifest, append(lines, line("producer", producerDir, producerPkg), line("reader", readerDir, u.Package)))

	entries := map[string]string{}
	for _, l := range runDump(t, ctx, foldBin, "-std", stdDir(), "-corpus", manifest) {
		key, value, ok := strings.Cut(l, "\t")
		if !ok || value == "" {
			t.Fatalf("fold table line %q holds no value", l)
		}
		entries[key] = value
	}
	src, err := os.ReadFile(filepath.Join(readerDir, "reader.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	// site is the table key of call, found after fn's declaration in the
	// fixture's single file, which is its package's file 0.
	site := func(fn, call string) string {
		t.Helper()
		decl := bytes.Index(src, []byte("func "+fn+"("))
		if decl < 0 {
			t.Fatalf("reader.ergo declares no %s", fn)
		}
		at := bytes.Index(src[decl:], []byte(call))
		if at < 0 {
			t.Fatalf("%s's body calls no %s", fn, call)
		}
		return readerPath + "|0|" + strconv.Itoa(decl+at)
	}
	if got, ok := entries[site("PortS4r3FoldSum", "PortS4r3Seven()")]; !ok || !strings.HasPrefix(got, "I\t") {
		t.Fatalf("the table holds no folded integer at PortS4r3Seven's call: %q (table: %v)", got, entries)
	}
	if got, ok := entries[site("PortS4r3FoldGreet", "PortS4r3Greet(")]; !ok || !strings.HasPrefix(got, "S\t") {
		t.Fatalf("the table holds no folded string at PortS4r3Greet's call: %q (table: %v)", got, entries)
	}
	if got, ok := entries[site("PortS4r3FoldKept", "PortS4r3Ten(0)")]; !ok || got != "K" {
		t.Fatalf("the table does not keep the refused call PortS4r3Ten(0) as Kept: %q (table: %v)", got, entries)
	}
}
