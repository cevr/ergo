package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cevr/ergo/internal/stage0front"
)

// TestSitesAreTheCheckersFailures: in one package, the return and the
// tail the checker classifies as failures are the only sites, and apply
// spells them fail; the constructor whose result is its own error type
// returns its value and stays, and so does the where of a refined type,
// whose parse body the checker makes.
//
// Mutants: failexplicit-success-sites (sites takes ReturnedValues true
// too); failexplicit-made-tails (a tail need not be a statement).
func TestSitesAreTheCheckersFailures(t *testing.T) {
	dir := t.TempDir()
	src := `type Missing { Key string }

type Small int where it < 10

func missing(k string) Missing { Missing{Key: k} }

func get(k string) int fails Missing {
	if k == "" {
		return missing(k)
	}
	if k == "x" {
		return 1
	}
	missing(k)
}
`
	for name, text := range map[string]string{"ergo.mod": "module p\n", "p.ergo": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := stage0front.NewCheckCache().CheckDir(dir)
	if err != nil || len(a.Diagnostics) > 0 {
		t.Fatalf("check: %v %v", err, a.Diagnostics)
	}
	_, pkg, files, ok := a.RootPackage()
	if !ok {
		t.Fatal("no root package")
	}
	got := apply(files[0].Src, sites(pkg.Info, files[0]))
	want := `type Missing { Key string }

type Small int where it < 10

func missing(k string) Missing { Missing{Key: k} }

func get(k string) int fails Missing {
	if k == "" {
		fail missing(k)
	}
	if k == "x" {
		return 1
	}
	fail missing(k)
}
`
	if got != want {
		t.Fatalf("rewrite:\n%s\nwant:\n%s", got, want)
	}
}
