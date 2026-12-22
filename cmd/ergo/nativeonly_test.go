package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestWalkNamesAnImporterOfAnotherModulesNativeOnlyPackage holds a walk of
// the Go route (ergo check DIR/..., in this process) over a module that
// says extern c nowhere: its package b imports package m of a required
// module, which imports a, which declares an extern c type with no body.
// The walk prints b's line, checks d alone and exits 0. The line and the
// exit are the CLI's; no Ergo test reaches stage 0's walk. It kills
// stage0-walk-notice-misses-a-required-module and
// stage0-walk-notice-misses-an-importer.
func TestWalkNamesAnImporterOfAnotherModulesNativeOnlyPackage(t *testing.T) {
	root := t.TempDir()
	smokeWrite(t, root, "lib/ergo.mod", "module example.com/lib\n")
	smokeWrite(t, root, "lib/go.mod", "module example.com/lib\n\ngo 1.27\n")
	smokeWrite(t, root, "lib/a/a.ergo", "extern c sqlite3 type Db\n")
	smokeWrite(t, root, "lib/m/m.ergo", "import example.com/lib/a\n\nfunc M(d a.Db) a.Db { d }\n")
	smokeWrite(t, root, "app/ergo.mod", "module app\n")
	smokeWrite(t, root, "app/go.mod", "module app\n\ngo 1.27\n\nrequire example.com/lib v0.0.0\n\nreplace example.com/lib => ../lib\n")
	smokeWrite(t, root, "app/b/b.ergo", "import example.com/lib/m\n\nlet B = m.M\n")
	smokeWrite(t, root, "app/d/d.ergo", "func D() int32 { int32(4) }\n")
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	saved := os.Stdout
	os.Stdout = f
	err = checkCommand([]string{filepath.Join(root, "app", "...")})
	os.Stdout = saved
	out, rerr := os.ReadFile(f.Name())
	if rerr != nil {
		t.Fatal(rerr)
	}
	var lines []string
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "native only: ") {
			lines = append(lines, l)
		}
	}
	if want := []string{"native only: app/b (imports example.com/lib/m)"}; err != nil || !slices.Equal(lines, want) || strings.Count(string(out), "{\"checked\":true,") != 1 {
		t.Fatalf("walk: exit %d, lines %q; want exit 0, %q and d checked\n%s", exitCode(err), lines, want, out)
	}
}
