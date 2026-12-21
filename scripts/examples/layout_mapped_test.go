package main

import (
	"path/filepath"
	"testing"
)

// TestLayoutAdmitsMappedAssets: the layout admits exactly the files an
// ergo.mod map line selected, each mapped asset (use/q/a.txt) and each
// companion of one (schema/one.txt), in a folder below the module root
// that holds no .ergo file; a file no map line selects (use/q/stray.txt)
// stays a layout error. The module root's ergo.cases (Ruling 38) is one of
// the root files moduleRootFile admits, beside the ergo.mod. It kills
// examples-layout-mapped-admits-unselected, which admits every file of a
// folder with no .ergo file, examples-layout-mapped-skips-companions, which
// leaves the companions out of the mapped set, and examples-cases-tape-layout,
// which refuses ergo.cases at the module root.
func TestLayoutAdmitsMappedAssets(t *testing.T) {
	_, _, problems := loadLayout(filepath.Join("testdata", "layout-mapped"), false)
	want := "modules/mapped: unexpected use/q/stray.txt; a package folder holds .ergo files, an optional ergo.gen, and package folders"
	if len(problems) != 1 || problems[0] != want {
		t.Fatalf("layout problems = %q, want exactly %q", problems, want)
	}
}
