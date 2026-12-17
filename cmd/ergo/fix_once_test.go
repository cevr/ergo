package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/internal/stage0front"
)

// K is the number of checks a package needs across the run's check modes.
//
// plain: the command's checked passes read the default mode, and a clean
// result serves them all. A package still needs two results there: the
// checker names a program root main and an import by its path, and a
// package is checked both ways in one run (its own target, and every
// target that imports it), so the two cannot share a result.
//
// probe: the implements pass records the old rule's pairs, and recording
// probes each conversion site, which does type work a check without it
// does not, so its checks are another mode: a package at its type budget
// can be refused only with the recorder on (D16). A clean probe result
// answers the plain passes; a dirty one is checked again without the
// recorder, as a run with no session reports it.
//
// infer: the clause writer's check (check.Options.Infer) is answered from
// the clean plain check, since a clean package has no site a clause would
// write (the plain check reports each as S101, S102 or S108). A package
// whose plain check has diagnostics is checked again in this mode; the
// module this law writes is clean under fix, so it has none.
const K = 2

// TestFixChecksEachPackageOnce runs the whole "ergo fix --check" command
// in process on a module of n packages in a chain (p2 imports p1, ...),
// each already clean under fix, and reads the work counter
// packages_checked. The base checked every package once per pass and once
// per folder's import closure (packages x passes x closure); the run must
// check each package at most K times.
//
// It counts work at small sizes and never times.
func TestFixChecksEachPackageOnce(t *testing.T) {
	// The command installs the embedded std before its first check
	// (cmd/ergo/main.go); a test process runs no main, so it does here.
	// Without it std is checked from source, which the suite's type
	// budget refuses, and the session's export cache cannot be made.
	stage0front.UseEmbeddedStd(true)
	for _, n := range []int{4, 8} {
		dir := t.TempDir()
		writeFixChain(t, dir, n)
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		t.Setenv("HOME", t.TempDir())

		stage.Reset()
		var per []string
		var last int64
		fixPassTrace = func(pass string, checked int64) {
			per = append(per, fmt.Sprintf("%s +%d", pass, checked-last))
			last = checked
		}
		err := command([]string{"fix", "--check", dir})
		fixPassTrace = nil
		count := stage.Get(stage.PackagesChecked)
		if err != nil {
			t.Fatalf("the premise: fix --check on a clean chain of %d packages = %v\nchecks by pass: %s", n, err, strings.Join(per, ", "))
		}
		if count > int64(K*n) {
			t.Fatalf("fix of %d packages checked %d packages, want at most %d (%d per package)\nchecks by pass: %s", n, count, K*n, K, strings.Join(per, ", "))
		}
	}
}

// writeFixChain writes a module of n packages to dir: p1 declares Add1,
// and each pi (i > 1) imports p(i-1) and calls its Add. Each package is
// clean under ergo fix: no clause is missing and no old rule admits a
// pair.
func writeFixChain(t *testing.T, dir string, n int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module example/chain\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= n; i++ {
		pkg := filepath.Join(dir, fmt.Sprintf("p%d", i))
		if err := os.MkdirAll(pkg, 0o755); err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		if i > 1 {
			fmt.Fprintf(&b, "import example/chain/p%d\n\n", i-1)
		}
		fmt.Fprintf(&b, "func Add%d(a int, b int) int {\n\ta + b\n}\n", i)
		if i > 1 {
			fmt.Fprintf(&b, "\nfunc Twice%d(v int) int {\n\tp%d.Add%d(v, v)\n}\n", i, i-1, i-1)
		}
		if err := os.WriteFile(filepath.Join(pkg, "pkg.ergo"), []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
