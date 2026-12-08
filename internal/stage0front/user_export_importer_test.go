package stage0front

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/check/snapshot"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// probeImporter is an Importer of a test's own type around the check's
// importer: a checker that holds it is an Importer the codec has no case
// for and the export does not name, whose type is not the check's (the test
// "an importer of another type is refused").
type probeImporter struct{ inner check.Importer }

func (p probeImporter) Import(path string) (*check.Package, error) { return p.inner.Import(path) }

// claimSrc is a module that claims a std contract (core.Appender[int]):
// checking it completes core with this check's checker, whose importer is
// the importer the check was given.
const claimSrc = `import core

type Bag { items []int } implements core.Appender[int]

func Len(b Bag) int { b.items.Len() }

func Append(b Bag, e int) Bag { Bag{items: b.items.Append(e)} }

func Reserve(b Bag, extra int) Bag {
	let _ = extra
	b
}
`

// TestUserExportNamesAStaleCheckersImporter (CHK1b, CS5b-1): a check that
// claims a std contract completes that std package with the claimant's
// checker, whose importer is the check's loader; std is process-wide, so a
// later check's export meets a loader of the earlier check, an Importer the
// codec has no case for and the export does not name. The export writes it
// as the check's own importer slot (the value a decoded checker holds,
// UserExport.SetImporter), and only when its dynamic type is the check's
// importer's: an Importer of another type stays an error, since writing it
// as the slot would alias it silently to an importer it is not.
//
// The bug (e1ebd5599): the export failed "no codec for a *stage0front.loader
// in check.Importer", so every reuse after a std claim counted zero, and only
// a whole-package run met it (the pair was two checks in one process). This
// test makes the pair in itself, deterministically: check a claimant, then
// check and export a second package.
func TestUserExportNamesAStaleCheckersImporter(t *testing.T) {
	// Leave std as the other tests of the package found it: the claimant's
	// checker stays on the std package it completed.
	t.Cleanup(func() { freshProcess(t) })

	t.Run("an earlier check's loader is written as the check's slot", func(t *testing.T) {
		freshProcess(t)
		checkPackageForTest(t, writeClaimPackage(t))
		loader := checkPackageForTest(t, writePlainPackage(t))
		u, err := snapshot.NewUserExport(loader)
		if err != nil {
			t.Fatalf("an export after a std claim must write the stale importer as the check's slot: %v", err)
		}
		if u == nil {
			t.Fatal("the export is nil and reports no error")
		}
	})

	t.Run("an importer of another type is refused", func(t *testing.T) {
		freshProcess(t)
		file, err := syntax.Parse(claimSrc)
		if err != nil {
			t.Fatal(err)
		}
		if _, diags := check.Check("main", []*syntax.File{file}, probeImporter{inner: check.Std}); len(diags) > 0 {
			t.Fatalf("the claimant must check cleanly: %v", diags[0])
		}
		if _, err := snapshot.NewUserExport(check.Std); err == nil || !strings.Contains(err.Error(), "no codec for a stage0front.probeImporter") {
			t.Fatalf("an importer of another type must not be written as the check's slot silently: err=%v", err)
		}
	})
}

// writeClaimPackage writes claimSrc as a module.
func writeClaimPackage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module userbag\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bag.ergo"), []byte(claimSrc), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// writePlainPackage writes a module that imports nothing.
func writePlainPackage(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module plainbug\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "twice.ergo"), []byte("func Twice(n int) int { n * 2 }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// checkPackageForTest checks dir and returns the importer its packages
// were checked with.
func checkPackageForTest(t *testing.T, dir string) check.Importer {
	t.Helper()
	var imp check.Importer
	checkedHook = func(i check.Importer, _ string, _ *check.Package) {
		if imp == nil {
			imp = i
		}
	}
	a, err := CheckDir(dir)
	checkedHook = nil
	if err != nil || len(a.Diagnostics) > 0 {
		t.Fatalf("%s must check cleanly: %v %v", dir, err, a.Diagnostics)
	}
	if imp == nil {
		t.Fatalf("%s was checked with no importer", dir)
	}
	return imp
}
