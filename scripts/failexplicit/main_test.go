package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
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

const (
	fixtureGoodSrc = `type Missing { Key string }

func missing(k string) Missing { Missing{Key: k} }

func get(k string) int fails Missing {
	if k == "" {
		return missing(k)
	}
	return 1
}
`
	fixtureGoodRewritten = `type Missing { Key string }

func missing(k string) Missing { Missing{Key: k} }

func get(k string) int fails Missing {
	if k == "" {
		fail missing(k)
	}
	return 1
}
`
	fixtureBadSrc = `func broken() int {
	return "not an int"
}
`
)

func writeFixtureFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFixtureFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestUnlistedKeptExitsOneAndWritesNothing: a tree with one package
// that does not check and no row in the kept file exits 1, names the
// unlisted package on stderr, processes all trees before failing, and
// writes none of the other package's files.
//
// Mutants: failexplicit-unlisted-exit-zero (unlisted kept packages exit
// 0 or files are written despite exit 1).
func TestUnlistedKeptExitsOneAndWritesNothing(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, map[string]string{
		"kept.txt":          "# empty kept list\n\n",
		"t1/bad/ergo.mod":   "module bad\n",
		"t1/bad/bad.ergo":   fixtureBadSrc,
		"t2/bad2/ergo.mod":  "module bad2\n",
		"t2/bad2/bad2.ergo": fixtureBadSrc,
		"t2/good/ergo.mod":  "module good\n",
		"t2/good/good.ergo": fixtureGoodSrc,
	})
	var stdout, stderr bytes.Buffer
	code := runTrees([]string{"-kept", "kept.txt", "t1", "t2"}, nil, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "failexplicit: not rewritten and not listed: t1/bad:") {
		t.Fatalf("stderr missing t1/bad:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "failexplicit: not rewritten and not listed: t2/bad2:") {
		t.Fatalf("stderr missing t2/bad2 (stopped at first tree?):\n%s", stderr.String())
	}
	if got := readFixtureFile(t, root, "t2/good/good.ergo"); got != fixtureGoodSrc {
		t.Fatalf("good.ergo was modified on exit 1:\n%s", got)
	}
	// Dry-run applies the same check and exit code.
	stdout.Reset()
	stderr.Reset()
	if code := runTrees([]string{"-n", "-kept", "kept.txt", "t1", "t2"}, nil, &stdout, &stderr); code != 1 {
		t.Fatalf("dry-run exit = %d, want 1\nstderr:\n%s", code, stderr.String())
	}
}

// TestListedKeptAllowsRewrite: a tree with one package that does not
// check and a matching row in the kept file exits 0 and rewrites the
// other package; a row outside an explicit tree argument is not stale.
//
// Mutants: failexplicit-list-ignored (kept list rows are ignored when
// checking kept packages).
func TestListedKeptAllowsRewrite(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, map[string]string{
		"kept.txt":            "# comment\n\ntree/bad -- intentionally broken\nother/pkg -- outside explicit tree\n",
		"tree/bad/ergo.mod":   "module bad\n",
		"tree/bad/bad.ergo":   fixtureBadSrc,
		"tree/good/ergo.mod":  "module good\n",
		"tree/good/good.ergo": fixtureGoodSrc,
	})
	var stdout, stderr bytes.Buffer
	code := runTrees([]string{"-kept", "kept.txt", "tree"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if got := readFixtureFile(t, root, "tree/good/good.ergo"); got != fixtureGoodRewritten {
		t.Fatalf("good.ergo not rewritten:\n%s\nwant:\n%s", got, fixtureGoodRewritten)
	}
	if got := readFixtureFile(t, root, "tree/bad/bad.ergo"); got != fixtureBadSrc {
		t.Fatalf("bad.ergo changed:\n%s", got)
	}
}

// TestStaleRowOnDefaultTreesExitsOne: on a default-tree run, a kept
// list row whose directory checks now or does not exist is reported as
// stale, exits 1, and writes nothing.
//
// Mutants: failexplicit-stale-row-silent (stale rows on default trees
// do not cause exit 1).
func TestStaleRowOnDefaultTreesExitsOne(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, map[string]string{
		"kept.txt":            "tree/good -- used to fail\ntree/missing -- removed\n",
		"tree/good/ergo.mod":  "module good\n",
		"tree/good/good.ergo": fixtureGoodSrc,
	})
	var stdout, stderr bytes.Buffer
	code := runTrees([]string{"-kept", "kept.txt"}, []string{"tree"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "failexplicit: stale row: tree/good") {
		t.Fatalf("stderr missing stale row for tree/good:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "failexplicit: stale row: tree/missing") {
		t.Fatalf("stderr missing stale row for tree/missing:\n%s", stderr.String())
	}
	if got := readFixtureFile(t, root, "tree/good/good.ergo"); got != fixtureGoodSrc {
		t.Fatalf("good.ergo was written on stale-row exit 1:\n%s", got)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runTrees([]string{"-n", "-kept", "kept.txt"}, []string{"tree"}, &stdout, &stderr); code != 1 {
		t.Fatalf("dry-run exit = %d, want 1\nstderr:\n%s", code, stderr.String())
	}
}

// TestTestdataFlagWalksTestdataModules: a plain run skips modules below
// a folder named testdata, while -testdata walks and rewrites them
// while still skipping dot folders.
//
// Mutants: failexplicit-testdata-skipped (-testdata still skips
// testdata folders, or a plain run rewrites them).
func TestTestdataFlagWalksTestdataModules(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	writeFixtureFiles(t, root, map[string]string{
		"kept.txt":                   "",
		"tree/testdata/mod/ergo.mod": "module td\n",
		"tree/testdata/mod/p.ergo":   fixtureGoodSrc,
		"tree/.hidden/mod/ergo.mod":  "module hid\n",
		"tree/.hidden/mod/p.ergo":    fixtureGoodSrc,
	})
	var stdout, stderr bytes.Buffer
	if code := runTrees([]string{"-kept", "kept.txt", "tree"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("plain run exit = %d, want 0\nstderr:\n%s", code, stderr.String())
	}
	if got := readFixtureFile(t, root, "tree/testdata/mod/p.ergo"); got != fixtureGoodSrc {
		t.Fatalf("plain run rewrote testdata module:\n%s", got)
	}
	if got := readFixtureFile(t, root, "tree/.hidden/mod/p.ergo"); got != fixtureGoodSrc {
		t.Fatalf("plain run rewrote dot-folder module:\n%s", got)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runTrees([]string{"-testdata", "-kept", "kept.txt", "tree"}, nil, &stdout, &stderr); code != 0 {
		t.Fatalf("-testdata run exit = %d, want 0\nstderr:\n%s", code, stderr.String())
	}
	if got := readFixtureFile(t, root, "tree/testdata/mod/p.ergo"); got != fixtureGoodRewritten {
		t.Fatalf("-testdata run did not rewrite testdata module:\n%s\nwant:\n%s", got, fixtureGoodRewritten)
	}
	if got := readFixtureFile(t, root, "tree/.hidden/mod/p.ergo"); got != fixtureGoodSrc {
		t.Fatalf("-testdata run rewrote dot-folder module:\n%s", got)
	}
}
