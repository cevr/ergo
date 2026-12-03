package snapshot_test

import (
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/check/snapshot"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// goOnlyImporter resolves Go imports from Go's standard library and
// Ergo imports from std alone: a binding's plain imports (core, option)
// go through the program's importer.
type goOnlyImporter struct{ set *check.GoBindings }

func (goOnlyImporter) Import(path string) (*check.Package, error) {
	return check.Std.Import(path)
}

func (g goOnlyImporter) GoBindings() *check.GoBindings { return g.set }

// TestUserExportAfterAFailedStdImport is the smallest repro of the deep
// run's nil dereference (wf10 SELFHOST-REDS: TestIncPlanWorkWithinGoCache
// panicked in check.ReportUnfed under NewUserExport): an import through
// check.Std of a path std does not hold put the path, with no package, in
// the order StdSnapshotNow reads, so every later export in the process
// dereferenced nil.
func TestUserExportAfterAFailedStdImport(t *testing.T) {
	if _, err := check.Std.Import("nonexistent/loop-probe-x"); err == nil {
		t.Fatal("std imported a path it does not hold")
	}
	if _, err := snapshot.NewUserExport(); err != nil {
		t.Fatal(err)
	}
}

// TestUserExportCarriesGoImports is the smallest repro of B7e (batch-19
// full-r2-triage, TestPathsRoundTrip): a user package that imports a Go
// package did not export, because its segment reached the program's Go
// bindings (their lookup function) and a binding's importer (goImp, which
// had no codec). The program's GoBindings is an external of the export, as
// its loader is, and the segment decodes to the same interface.
func TestUserExportCarriesGoImports(t *testing.T) {
	f, err := syntax.Parse("import go strings\n\nfunc Up(s string) string {\n\tstrings.ToUpper(s)\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	imp := goOnlyImporter{check.NewGoBindings(nil)}
	pkg, ds := check.Check("lib", []*syntax.File{f}, imp)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	u, err := snapshot.NewUserExport(imp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.Add(pkg); err != nil {
		t.Fatalf("export: %v", err)
	}
	got, err := u.Decode("lib", func(string) *check.Package { return nil }, imp)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if g, w := check.InterfaceText(got), check.InterfaceText(pkg); g != w {
		t.Fatalf("decoded interface\n%s\nwant\n%s", g, w)
	}
}
