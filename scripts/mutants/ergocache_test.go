package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/cevr/ergo/internal/toolchain"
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

// TestCommandSuiteKeepsTheCallersToolchain: a command suite's ergo CLI
// starts with the caller's Go toolchain when neither its ledger nor the
// caller names ERGO_GO. Such a suite gets a fresh ERGO_CACHE under the
// worker's bin (TestBaselineSharesErgoCache), where no managed release
// lives, so left to choose the CLI downloads go1.27.4 under the run's
// memory bound and its rows are unjudged (RECEIPT-LAW, wf10). It keeps the
// caller's managed release when the caller's cache holds one, else the go
// this runner runs; a ledger's ERGO_GO, or the caller's own, still wins. An
// Ergo test cannot reach the runner's argv, which decides a child's
// environment before any program starts.
//
// Mutant it catches: mutants-suite-drops-callers-toolchain (this ledger:
// the ERGO_GO append removed).
func TestCommandSuiteKeepsTheCallersToolchain(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the managed release names go.exe")
	}
	cache := t.TempDir()
	goBin := filepath.Join(toolchain.Config{Cache: cache}.Dir(), "release", "bin", "go")
	if err := os.MkdirAll(filepath.Dir(goBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goBin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(ergoGoVariable, "")
	t.Setenv(ergoCacheVariable, cache)
	var e engine
	s := &Suite{
		Name:    "std/ui",
		Command: []string{"{bin:ergotests}", "-ergo", "{bin:ergo}", "-killer", "{test}", "{root}/std/ui"},
	}
	goOf := func(s *Suite, bin string) []string {
		_, _, env := e.argv(s, "/checkout", bin, "law:Layout", time.Minute)
		var found []string
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, ergoGoVariable+"="); ok {
				found = append(found, v)
			}
		}
		return found
	}
	bin := filepath.Join(t.TempDir(), "w0", "bin")
	if got := goOf(s, bin); len(got) != 1 || got[0] != goBin {
		t.Errorf("a command suite's ERGO_GO is %q; want the caller's %q", got, goBin)
	}
	// The caller's own ERGO_GO stands, untouched: the child inherits it.
	t.Setenv(ergoGoVariable, "/caller/go")
	if got := goOf(s, bin); len(got) != 0 {
		t.Errorf("the caller named ERGO_GO: the suite got %q; want none added", got)
	}
	// A ledger's ERGO_GO wins.
	t.Setenv(ergoGoVariable, "")
	own := &Suite{Name: s.Name, Command: s.Command, Env: []string{"ERGO_GO=/mine"}}
	if got := goOf(own, bin); len(got) != 1 || got[0] != "/mine" {
		t.Errorf("a ledger's ERGO_GO: the suite got %q; want [/mine]", got)
	}
	// A caller cache with no managed release falls back to the runner's go.
	t.Setenv(ergoCacheVariable, t.TempDir())
	if got := goOf(s, bin); len(got) != 1 || got[0] != goCommand() {
		t.Errorf("no managed release: the suite got %q; want the runner's %q", got, goCommand())
	}
}
