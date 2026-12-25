package main

import (
	"path/filepath"
	"slices"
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

// TestNativeOnlyPackageEmbedsItsFiles: the layout admits the files that a
// package the Go route leaves out reads: what an extern c package embeds
// (db/help.txt, the folder db/steps), and what a package that imports it
// embeds (use/note.txt) and maps (use/q/a.txt and its companion
// schema/one.txt). A file neither names, one an embedded folder leaves out included, stays a layout error.
// It kills examples-native-only-embeds-dropped, whose summary of a
// native-only folder holds the files of its C binding alone. It is a Go test
// because it calls the runner's own layout load, which is Go.
func TestNativeOnlyPackageEmbedsItsFiles(t *testing.T) {
	_, _, problems := loadLayout(filepath.Join("testdata", "nativeonlyembed"), false)
	var want []string
	for _, stray := range []string{"db/steps/_draft.sql", "db/stray.txt", "use/q/stray.txt"} {
		want = append(want, "modules/nativeonly: unexpected "+stray+"; a package folder holds .ergo files, an optional ergo.gen, and package folders")
	}
	slices.Sort(problems)
	if !slices.Equal(problems, want) {
		t.Fatalf("layout problems = %q, want exactly %q", problems, want)
	}
}
