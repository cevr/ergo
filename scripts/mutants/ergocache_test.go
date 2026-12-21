package main

import (
	"os"
	"os/exec"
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

// TestRunnerRotatesBoundedGoCache: the runner gives its children a private
// GOCACHE under its work directory rather than the caller's shared cache,
// rotates it to a fresh directory once the cached files exceed
// -gocache-max, removes the old directory, and removes the private root at
// engine close unless -gocache-keep. An Ergo test cannot inspect the
// environment the runner hands its children before any program starts.
//
// Mutant it catches: mutants-gocache-never-rotated (this ledger: the size
// guard removed).
func TestRunnerRotatesBoundedGoCache(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	caller := t.TempDir()
	t.Setenv("GOCACHE", caller)
	out, err := exec.Command(goCommand(), "env", "GOCACHE").Output()
	if err != nil {
		t.Skipf("go env GOCACHE: %v", err)
	}
	callerCache := strings.TrimSpace(string(out))
	const maxBytes = 4096
	work := t.TempDir()
	e, err := newEngine(Config{Root: root, Work: work, Workers: 1, Procs: 1, Tests: 1, GoCacheMax: maxBytes})
	if err != nil {
		t.Fatal(err)
	}
	gocacheOf := func(env []string) string {
		var found []string
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, goCacheVariable+"="); ok {
				found = append(found, v)
			}
		}
		if len(found) != 1 {
			t.Fatalf("GOCACHE entries %q; want exactly one", found)
		}
		return found[0]
	}
	bin := filepath.Join(work, "w0", "bin")
	s := &Suite{Name: "example.com/test", Package: "./"}
	_, _, env := e.argv(s, root, bin, "TestX", time.Minute)
	gocache := gocacheOf(env)
	gcRoot := filepath.Join(work, "gocache")
	if gocache == callerCache || gocache == caller {
		t.Errorf("the child's GOCACHE is the caller's %q", gocache)
	}
	if !filepath.IsAbs(gocache) || !strings.HasPrefix(gocache, gcRoot+string(filepath.Separator)) {
		t.Errorf("the child's GOCACHE %q is not under %s", gocache, gcRoot)
	}
	if got := gocacheOf(e.env()); got != gocache {
		t.Errorf("a build command's GOCACHE is %q; want the suite's %q", got, gocache)
	}
	own := &Suite{Name: s.Name, Package: "./", Env: []string{"GOCACHE=/mine"}}
	_, _, ownEnv := e.argv(own, root, bin, "TestX", time.Minute)
	if got := gocacheOf(ownEnv); got != "/mine" {
		t.Errorf("a ledger's GOCACHE: %q; want /mine", got)
	}
	// Below the ceiling the cache does not rotate.
	before, err := filepath.EvalSymlinks(gocache)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gocache, "small"), make([]byte, maxBytes/2), 0o644); err != nil {
		t.Fatal(err)
	}
	e.rotateGoCacheIfOver()
	if after, err := filepath.EvalSymlinks(gocache); err != nil || after != before {
		t.Errorf("cache below -gocache-max rotated from %q to %q (%v)", before, after, err)
	}
	// Crossing the ceiling rotates to a fresh sibling and removes the old.
	if err := os.WriteFile(filepath.Join(gocache, "large"), make([]byte, maxBytes), 0o644); err != nil {
		t.Fatal(err)
	}
	e.rotateGoCacheIfOver()
	after, err := filepath.EvalSymlinks(gocache)
	if err != nil {
		t.Fatal(err)
	}
	if after == before {
		t.Errorf("cache over -gocache-max kept directory %q; want a fresh one", before)
	}
	if _, err := os.Stat(filepath.Join(gocache, "large")); !os.IsNotExist(err) {
		t.Errorf("the rotated cache still holds large (%v); want an empty directory", err)
	}
	if _, err := os.Stat(before); !os.IsNotExist(err) {
		t.Errorf("the old cache directory %q was not removed (%v)", before, err)
	}
	if err := e.rotateGoCacheClose(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gcRoot); !os.IsNotExist(err) {
		t.Errorf("the private gocache root %s was not removed on close (%v)", gcRoot, err)
	}
	// -gocache-keep keeps the directory on close.
	workKeep := t.TempDir()
	kept, err := newEngine(Config{Root: root, Work: workKeep, Workers: 1, Procs: 1, Tests: 1, GoCacheMax: maxBytes, GoCacheKeep: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := kept.rotateGoCacheClose(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workKeep, "gocache")); err != nil {
		t.Errorf("-gocache-keep removed the private gocache: %v", err)
	}
}
