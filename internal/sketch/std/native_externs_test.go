package std

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNativeExternRowsResolve holds each row of native.externs (the native
// bodies of std's Go-bound externs, docs/specs/native-backend/std-externs.md)
// to an extern std declares, a target that exists (an Ergo function of the
// named package for an ergo row) and a law of the named package, so the
// native route never reads a row that names nothing.
func TestNativeExternRowsResolve(t *testing.T) {
	text, err := os.ReadFile("native.externs")
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	pkgText := map[string]string{}
	externRe := regexp.MustCompile(`(?m)^extern go (\S+) func `)
	err = filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ergo") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range externRe.FindAllStringSubmatch(string(b), -1) {
			declared[m[1]] = true
		}
		pkgText[filepath.Dir(path)] += string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	rows := 0
	for i, line := range strings.Split(string(text), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rows++
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			t.Errorf("native.externs:%d: %d fields, want 4: %q", i+1, len(f), line)
			continue
		}
		ext, kind, target, law := f[0], f[1], f[2], f[3]
		if seen[ext] {
			t.Errorf("native.externs:%d: %s has two rows", i+1, ext)
		}
		seen[ext] = true
		if !declared[ext] {
			t.Errorf("native.externs:%d: std declares no extern go %s", i+1, ext)
		}
		lawPkg, lawName, _ := strings.Cut(law, ".")
		if !regexp.MustCompile(`(?m)^law ` + regexp.QuoteMeta(lawName) + `\(`).MatchString(pkgText[lawPkg]) {
			t.Errorf("native.externs:%d: package %s has no law %s", i+1, lawPkg, lawName)
		}
		switch kind {
		case "ergo":
			pkg, fn, _ := strings.Cut(target, ".")
			if !regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(fn) + `[\[(]`).MatchString(pkgText[pkg]) {
				t.Errorf("native.externs:%d: package %s has no func %s", i+1, pkg, fn)
			}
		case "prim":
		default:
			t.Errorf("native.externs:%d: kind %q is neither ergo nor prim", i+1, kind)
		}
	}
	if rows == 0 {
		t.Error("native.externs has no rows")
	}
}
