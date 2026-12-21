package check

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestStdImportNamesBrokenPackage is the smallest repro of TM's bug: a std
// package with a check error made each importer report S104 "unknown
// package", which hid the error (actor's `unknown package "tasks"` while
// tasks had an S101). The import now names the package that does not check
// and its first diagnostic with its file, through every importer on the
// way. Mutants: std-broken-as-unknown, std-broken-no-file.
func TestStdImportNamesBrokenPackage(t *testing.T) {
	lib := map[string]map[string]string{
		"zzbroke": {"broke.ergo": "func Go() int { missing }\n"},
		"zzuser":  {"user.ergo": "import zzbroke\n\nfunc Start() int { zzbroke.Go() }\n"},
	}
	s := newStdImporter()
	s.sources = func(path string) (map[string]string, bool) {
		files, ok := lib[path]
		return files, ok
	}
	f, err := syntax.Parse("import zzuser\n\nfunc main() {\n\tlet _ = zzuser.Start()\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	_, diags := Check("main", []*syntax.File{f}, s)
	if len(diags) != 1 {
		t.Fatalf("want one diagnostic at the import, got %v", diags)
	}
	got := diags[0].String()
	for _, want := range []string{`1:8: S104 package "zzuser" does not check: user.ergo:1:8: S104 package "zzbroke" does not check: broke.ergo:1:17: S104`, "missing"} {
		if !strings.Contains(got, want) {
			t.Fatalf("got %q\nwant it to contain %q", got, want)
		}
	}
	if strings.Contains(got, "unknown package") {
		t.Fatalf("got %q: a package that does not check is not unknown", got)
	}
}

// TestStdImportReadsNoTestFile: a std package imported is its build, so its
// test files are not read: one that does not check as a dependency (an
// embedded asset, which only the loader of the package under test
// resolves; std/utf8's recorded Go answers) leaves its importers checking.
// The defect it repairs is in this Go checker's std importer, which no Ergo
// test reaches. Mutant: dep-loader-reads-test-files.
func TestStdImportReadsNoTestFile(t *testing.T) {
	lib := map[string]map[string]string{
		"zzrecorded": {
			"recorded.ergo":      "func One() int { 1 }\n",
			"recorded_test.ergo": "let answers = embedded[string](\"testdata/answers.txt\")\n",
		},
	}
	s := newStdImporter()
	s.sources = func(path string) (map[string]string, bool) {
		files, ok := lib[path]
		return files, ok
	}
	f, err := syntax.Parse("import zzrecorded\n\nfunc main() {\n\tlet _ = zzrecorded.One()\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, diags := Check("main", []*syntax.File{f}, s); len(diags) != 0 {
		t.Fatalf("an importer of a package whose test file reads an asset: %v", diags)
	}
}
