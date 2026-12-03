package std

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestNativeExternRowsResolve holds native.externs (the native bodies of
// std's Go-bound externs, docs/specs/native-backend/std-externs.md, in
// compiler/nativert's ParseRows shape) and native.laws (each one's
// agreement law) to what std declares: every row names an extern std
// declares, an Ergo row a function of the named package, a c row a symbol
// compiler/nativert's std or host files define, every law a law of its
// package or (go:DIR.TestName) a Go test that runs a host primitive,
// and each row has exactly one law row; so the native route never reads a
// row that names nothing.
func TestNativeExternRowsResolve(t *testing.T) {
	declared := map[string]bool{}
	pkgText := map[string]string{}
	externRe := regexp.MustCompile(`(?m)^extern go (\S+) func `)
	// An extern go type is declared too, and so is each of its operations
	// (TYPE.Op): a t row names the type, a handle's c row an operation.
	typeRe := regexp.MustCompile(`(?m)^extern go (\S+) type \w+(?:\[[^\]]*\])? \{([^}]*)`)
	opRe := regexp.MustCompile(`(?m)^\t([A-Z]\w*)\(`)
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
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
		for _, m := range typeRe.FindAllStringSubmatch(string(b), -1) {
			declared[m[1]] = true
			for _, op := range opRe.FindAllStringSubmatch(m[2], -1) {
				declared[m[1]+"."+op[1]] = true
			}
			// A type that embeds core.Closer declares its one
			// operation, Close.
			if regexp.MustCompile(`(?m)^\t\.\.core\.Closer,`).MatchString(m[2]) {
				declared[m[1]+".Close"] = true
			}
		}
		pkgText[filepath.Dir(path)] += string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	has := func(pkg, kind, name string) bool {
		return regexp.MustCompile(`(?m)^` + kind + ` ` + regexp.QuoteMeta(name) + `[\[(]`).MatchString(pkgText[pkg])
	}
	stdC := ""
	for _, f := range nativeCFiles {
		c, err := os.ReadFile("../compiler/nativert/" + f)
		if err != nil {
			t.Fatal(err)
		}
		stdC += string(c)
	}
	ergoRows, cRows := map[string]bool{}, map[string]bool{}
	for _, r := range rowsOf(t, "native.externs") {
		ext, f := r.f[0], r.f[1:]
		if !declared[ext] {
			t.Errorf("native.externs:%d: std declares no extern go %s", r.line, ext)
		}
		switch {
		case len(f) == 2 && f[0] == "t":
			if !map[string]bool{"cell": true, "secret": true, "queue": true, "openqueue": true, "exit": true, "taskset": true, "timeline": true, "mapped": true}[f[1]] {
				t.Errorf("native.externs:%d: t row kind %q is no runtime kind", r.line, f[1])
			}
		case len(f) == 4 && f[0] == "c":
			if !strings.HasPrefix(f[1], "ergo_") {
				t.Errorf("native.externs:%d: c symbol %q does not start ergo_", r.line, f[1])
			}
			if !regexp.MustCompile(`(?m)^\S[^;\n]* \*?` + regexp.QuoteMeta(f[1]) + `\([^;\n]*\) \{`).MatchString(stdC) {
				t.Errorf("native.externs:%d: compiler/nativert (%v) defines no %s", r.line, nativeCFiles, f[1])
			}
			cRows[ext] = true
		case len(f) == 2 && f[0] != "c":
			if ergoRows[ext] {
				t.Errorf("native.externs:%d: %s has two rows", r.line, ext)
			}
			ergoRows[ext] = true
			if !has(f[0], "func", f[1]) {
				t.Errorf("native.externs:%d: package %s has no func %s", r.line, f[0], f[1])
			}
		default:
			t.Errorf("native.externs:%d: neither PATH.NAME, PACKAGE, FUNCTION nor PATH.NAME, c, SYMBOL, PARAMS, RESULTS", r.line)
		}
	}
	lawRows := map[string]bool{}
	for _, r := range rowsOf(t, "native.laws") {
		ext := r.f[0]
		if len(r.f) != 2 && len(r.f) != 3 {
			t.Errorf("native.laws:%d: %d fields, want EXTERN, LAW and an optional PRIMITIVE", r.line, len(r.f))
			continue
		}
		if lawRows[ext] {
			t.Errorf("native.laws:%d: %s has two rows", r.line, ext)
		}
		lawRows[ext] = true
		if !declared[ext] {
			t.Errorf("native.laws:%d: std declares no extern go %s", r.line, ext)
		}
		if len(r.f) == 2 && !ergoRows[ext] {
			t.Errorf("native.laws:%d: %s names no primitive and has no native.externs row", r.line, ext)
		}
		if len(r.f) == 3 && ergoRows[ext] {
			t.Errorf("native.laws:%d: %s names a primitive but has an Ergo row", r.line, ext)
		}
		if dir, test, ok := strings.Cut(strings.TrimPrefix(r.f[1], "go:"), ".Test"); ok && strings.HasPrefix(r.f[1], "go:") {
			// A host primitive no law can drive twice (the process's
			// arguments, standard input) is held by a Go test of the
			// repository that runs it beside Go's answer.
			if len(r.f) != 3 || !goTestExists("../"+dir, "Test"+test) {
				t.Errorf("native.laws:%d: %s names no Go test of the repository, or no primitive", r.line, r.f[1])
			}
			continue
		}
		pkg, law, _ := strings.Cut(r.f[1], ".")
		if !has(pkg, "law", law) {
			t.Errorf("native.laws:%d: package %s has no law %s", r.line, pkg, law)
		}
	}
	for ext := range cRows {
		if !lawRows[ext] {
			t.Errorf("native.externs: %s has no native.laws row", ext)
		}
	}
	for ext := range ergoRows {
		if !lawRows[ext] {
			t.Errorf("native.externs: %s has no native.laws row", ext)
		}
	}
	if len(ergoRows) == 0 {
		t.Error("native.externs has no rows")
	}
}

// nativeCFiles are compiler/nativert's files whose symbols a c row names:
// std's primitives and the host's.
var nativeCFiles = []string{"ergo_std.c", "ergo_fs.c", "ergo_os.c", "ergo_io.c", "ergo_exec.c", "ergo_ref.c", "ergo_queue.c", "ergo_timeline.c", "ergo_mapped.c"}

// goTestExists reports whether a _test.go file of dir declares the Go test
// name.
func goTestExists(dir, name string) bool {
	files, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err == nil && strings.Contains(string(b), "\nfunc "+name+"(t *testing.T) {") {
			return true
		}
	}
	return false
}

type row struct {
	line int
	f    []string
}

// rowsOf are file's tab-separated rows, '#' lines and empty lines left out.
func rowsOf(t *testing.T, file string) []row {
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out []row
	for i, line := range strings.Split(string(text), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if strings.LastIndex(f[0], ".") <= 0 {
			t.Errorf("%s:%d: %q is not PATH.NAME", file, i+1, f[0])
			continue
		}
		out = append(out, row{line: i + 1, f: f})
	}
	return out
}
