package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestBaselineSharesErgoCache: the killers of one tree run the ergo CLI
// under one ERGO_CACHE, under that tree's bin, so the first killer's
// emission serves the rest instead of each cold-rebuilding the package's
// closure in a cache of its own (MUTANT-RUN-COST). Each worker's copy is a
// tree of its own: a mutated tree never shares another's cache. A ledger's
// ERGO_CACHE still wins.
//
// Mutants (testdata/mutants.json): mutants-cache-per-test,
// mutants-cache-shared-tree.
func TestBaselineSharesErgoCache(t *testing.T) {
	var e engine
	s := &Suite{
		Name:    "compiler/syntax",
		Command: []string{"{bin:ergotests}", "-ergo", "{bin:ergo}", "-killer", "{test}", "{root}/compiler/syntax"},
	}
	cacheOf := func(s *Suite, bin, test string) string {
		_, _, env := e.argv(s, "/checkout", bin, test, time.Minute)
		var found []string
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, ergoCacheVariable+"="); ok {
				found = append(found, v)
			}
		}
		if len(found) != 1 {
			t.Fatalf("%s: ERGO_CACHE entries %q; want exactly one", test, found)
		}
		return found[0]
	}
	bin := filepath.Join(t.TempDir(), "w0", "bin")
	one := cacheOf(s, bin, "ScanOne")
	two := cacheOf(s, bin, "law:ScanIsOne")
	if one != two {
		t.Errorf("two killers of one tree got caches %q and %q; want one", one, two)
	}
	if !filepath.IsAbs(one) || !strings.HasPrefix(one, bin+string(filepath.Separator)) {
		t.Errorf("the shared cache %q is not under the tree's bin %s", one, bin)
	}
	other := filepath.Join(t.TempDir(), "w1", "bin")
	if got := cacheOf(s, other, "ScanOne"); got == one {
		t.Errorf("another tree's killer got %q: a mutated tree shares another's cache", got)
	}
	own := &Suite{Name: "compiler/syntax", Command: s.Command, Env: []string{"ERGO_CACHE=/mine"}}
	if got := cacheOf(own, bin, "ScanOne"); got != "/mine" {
		t.Errorf("a ledger's ERGO_CACHE: %q; want /mine", got)
	}
}
