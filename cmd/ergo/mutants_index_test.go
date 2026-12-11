package main

import (
	"path/filepath"
	"testing"
)

// TestMutantsIndexOnlyTheSelectedRowsPackages: a run that --run narrows
// to one row checks only that row's package and its killer's package,
// never the other packages under the ledger's folder, and judges the row
// as the run over the whole ledger does.
func TestMutantsIndexOnlyTheSelectedRowsPackages(t *testing.T) {
	t.Setenv("ERGO_CACHE", t.TempDir())
	t.Setenv("ERGO_LAW_CACHE", t.TempDir())
	dir := t.TempDir()
	smokeWrite(t, dir, "ergo.mod", "module narrow\n")
	smokeWrite(t, dir, filepath.Join("inc", "inc.ergo"), `func Inc(x int) int {
	x + 1
}
`)
	// The row in inc is killed by a law of another package.
	smokeWrite(t, dir, filepath.Join("user", "user.ergo"), `import narrow/inc

law IncAddsOne(x int where x > 0 && x < 100) {
	inc.Inc(x) == x + 1
}
`)
	smokeWrite(t, dir, filepath.Join("dec", "dec.ergo"), `func Dec(x int) int {
	x - 1
}

law DecTakesOne(x int where x > 0 && x < 100) {
	Dec(x) == x - 1
}
`)
	smokeWrite(t, dir, filepath.Join("other", "other.ergo"), `func Twice(x int) int {
	x * 2
}
`)
	smokeWrite(t, dir, "testdata/mutants.json", `{
  "about": "narrow index fixture",
  "mutants": [
    {"name": "inc-adds-two", "file": "inc/inc.ergo", "decl": "Inc", "from": "x + 1", "to": "x + 2", "rule": "Inc adds one", "killers": ["user:law:IncAddsOne"]},
    {"name": "dec-takes-two", "file": "dec/dec.ergo", "decl": "Dec", "from": "x - 1", "to": "x - 2", "rule": "Dec takes one", "killers": ["dec:law:DecTakesOne"]}
  ]
}
`)

	all, code := runMutantsInProc(t, "--fresh", dir)
	if code != 0 {
		t.Fatalf("unfiltered run: exit %d (%+v)", code, all)
	}
	one, code := runMutantsInProc(t, "--fresh", "--run", "^inc-adds-two$", dir)
	if code != 0 {
		t.Fatalf("filtered run: exit %d (%+v)", code, one)
	}
	// inc and user: the row's package and its killer's package.
	if one.IndexedPackages != 2 {
		t.Fatalf("the run of one row indexed %d packages, want 2 (inc and user); the whole ledger indexed %d", one.IndexedPackages, all.IndexedPackages)
	}
	if len(one.Results) != 1 {
		t.Fatalf("the run of one row judged %d rows, want 1: %+v", len(one.Results), one.Results)
	}
	want, got := verdictByName(t, all, "inc-adds-two"), verdictByName(t, one, "inc-adds-two")
	if got.Status != want.Status || got.Killer != want.Killer || got.Status != mutantKilled {
		t.Fatalf("the run of one row judged %s by %q; the whole ledger judged it %s by %q", got.Status, got.Killer, want.Status, want.Killer)
	}
}
