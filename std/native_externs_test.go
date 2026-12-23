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
// compiler/nativert's std or host files define, an m row a model and no
// body, every law a law of its
// package (a member law of a provider too), (go:DIR.TestName) a Go test
// that runs a host primitive or (agree:PROGRAM) an nb2agree program that
// calls one whose operation needs a capability no law can bind,
// and each row has exactly one law row; so the native route never reads a
// row that names nothing.
func TestNativeExternRowsResolve(t *testing.T) {
	declared := map[string]bool{}
	declaredType := map[string]bool{}
	pkgText := map[string]string{}
	externRe := regexp.MustCompile(`(?m)^extern go (\S+) func `)
	// An extern go type is declared too, and so is each of its operations
	// (TYPE.Op): a t row names the type, a handle's c row an operation. A
	// type may give its fields or, as the binder writes a basic or array
	// type, its representation on the same line.
	typeRe := regexp.MustCompile(`(?m)^extern go (\S+) type (\w+)(?:\[[^\]]*\])?(?: \{([^}]*)\}| \S)`)
	// A type's operations are its own and those of each type of its
	// package it embeds (fs.HostRoot's ..Root).
	localRe := regexp.MustCompile(`(?m)^type (\w+)(?:\[[^\]]*\])? \{([^}]*)`)
	embedRe := regexp.MustCompile(`(?m)^\t\.\.(\w+),`)
	localOps, embeds := map[string][]string{}, map[string][]string{}
	// An acquire row's extern gives a handle: its result type's t row.
	resultRe := regexp.MustCompile(`(?m)^extern go (\S+) func \w+(?:\[[^\]]*\])?\([^)]*\) (?:\w+\.)?(\w+)`)
	resultOf, typeTarget := map[string]string{}, map[string]string{}
	opRe := regexp.MustCompile(`(?m)^\t(?:own )?([A-Z]\w*)\(`)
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
		for _, m := range resultRe.FindAllStringSubmatch(string(b), -1) {
			resultOf[m[1]] = m[2]
		}
		dir := filepath.Dir(path)
		for _, m := range localRe.FindAllStringSubmatch(string(b), -1) {
			for _, op := range opRe.FindAllStringSubmatch(m[2], -1) {
				localOps[dir+":"+m[1]] = append(localOps[dir+":"+m[1]], op[1])
			}
		}
		for _, m := range typeRe.FindAllStringSubmatch(string(b), -1) {
			declared[m[1]] = true
			declaredType[m[1]] = true
			typeTarget[m[2]] = m[1]
			for _, op := range opRe.FindAllStringSubmatch(m[3], -1) {
				declared[m[1]+"."+op[1]] = true
			}
			for _, e := range embedRe.FindAllStringSubmatch(m[3], -1) {
				embeds[m[1]] = append(embeds[m[1]], dir+":"+e[1])
			}
			// A type that embeds core.Closer declares its one
			// operation, Close.
			if regexp.MustCompile(`(?m)^\t\.\.core\.Closer,`).MatchString(m[3]) {
				declared[m[1]+".Close"] = true
			}
		}
		pkgText[filepath.Dir(path)] += string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for target, es := range embeds {
		for _, e := range es {
			for _, op := range localOps[e] {
				declared[target+"."+op] = true
			}
		}
	}
	has := func(pkg, kind, name string) bool {
		// A law may be a member law of a provider (fstest's Confined), indented
		// in its implements block.
		indent := ""
		after := `[\[(]`
		if kind == "law" {
			indent = `\t?`
		} else if kind == "type" {
			after = `[ \[{]`
		}
		return regexp.MustCompile(`(?m)^` + indent + kind + ` ` + regexp.QuoteMeta(name) + after).MatchString(pkgText[pkg])
	}
	stdC := ""
	for _, f := range nativeCFiles {
		c, err := os.ReadFile("../compiler/nativert/" + f)
		if err != nil {
			t.Fatal(err)
		}
		stdC += string(c)
	}
	ergoRows, cRows, modelRows := map[string]bool{}, map[string]bool{}, map[string]bool{}
	kinds := map[string]string{}
	type acquireRow struct {
		line      int
		ext, kind string
	}
	var acquires []acquireRow
	for _, r := range rowsOf(t, "native.externs") {
		ext, f := r.f[0], r.f[1:]
		if !declared[ext] {
			t.Errorf("native.externs:%d: std declares no extern go %s", r.line, ext)
		}
		switch {
		case len(f) == 3 && f[0] == "m":
			// A model row: the native interpreter's model of the extern;
			// its law row names no primitive, as no body implements it.
			modelRows[ext] = true
		case len(f) == 2 && f[0] == "t":
			kinds[ext] = f[1]
			if !map[string]bool{"cell": true, "secret": true, "queue": true, "openqueue": true, "exit": true, "taskset": true, "timeline": true, "mapped": true, "alarms": true, "testdir": true, "root": true, "deadline": true, "running": true, "actor": true, "slots": true, "scriptop": true, "taskalarm": true}[f[1]] {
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
		case len(f) == 3 && f[0] != "c" && f[0] != "t" && strings.HasPrefix(f[2], "acquire "):
			// An acquire row: its release symbol is defined, and its
			// extern gives a handle (checked once every t row is read).
			sym := strings.TrimPrefix(f[2], "acquire ")
			if !regexp.MustCompile(`(?m)^\S[^;\n]* \*?` + regexp.QuoteMeta(sym) + `\([^;\n]*\) \{`).MatchString(stdC) {
				t.Errorf("native.externs:%d: compiler/nativert (%v) defines no release %s", r.line, nativeCFiles, sym)
			}
			acquires = append(acquires, acquireRow{r.line, ext, typeTarget[resultOf[ext]]})
			fallthrough
		case len(f) == 2 && f[0] != "c":
			if ergoRows[ext] {
				t.Errorf("native.externs:%d: %s has two rows", r.line, ext)
			}
			ergoRows[ext] = true
			if declaredType[ext] {
				if !has(f[0], "type", f[1]) {
					t.Errorf("native.externs:%d: package %s has no type %s", r.line, f[0], f[1])
				}
			} else if !has(f[0], "func", f[1]) {
				t.Errorf("native.externs:%d: package %s has no func %s", r.line, f[0], f[1])
			}
		default:
			t.Errorf("native.externs:%d: neither PATH.NAME, PACKAGE, FUNCTION nor PATH.NAME, c, SYMBOL, PARAMS, RESULTS nor PATH.NAME, m, PARAMS, RESULTS", r.line)
		}
	}
	for _, a := range acquires {
		if k := kinds[a.kind]; k == "" || k == "exit" {
			t.Errorf("native.externs:%d: %s's acquire row gives no handle (its result %q has t row kind %q)", a.line, a.ext, a.kind, k)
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
		if len(r.f) == 2 && !ergoRows[ext] && !modelRows[ext] {
			t.Errorf("native.laws:%d: %s names no primitive and has no native.externs row", r.line, ext)
		}
		if len(r.f) == 3 && ergoRows[ext] {
			t.Errorf("native.laws:%d: %s names a primitive but has an Ergo row", r.line, ext)
		}
		if prog, ok := strings.CutPrefix(r.f[1], "agree:"); ok {
			// A primitive whose operation needs a capability no law can
			// bind (HostAlarms needs a LiveScheduler, which needs Ambient)
			// is held by an nb2agree program, which runs it on the Go
			// route and on every native tier (agreeReaches).
			if len(r.f) != 3 || !agreeReaches(t, pkgText, prog, ext) {
				t.Errorf("native.laws:%d: %s names no agree program that calls the extern, or no primitive", r.line, r.f[1])
			}
			continue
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
	for ext := range modelRows {
		if !lawRows[ext] {
			t.Errorf("native.externs: %s has no native.laws row", ext)
		}
		if ergoRows[ext] || cRows[ext] {
			t.Errorf("native.externs: %s is modelled and has a body", ext)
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
var nativeCFiles = []string{"ergo_std.c", "ergo_fs.c", "ergo_os.c", "ergo_io.c", "ergo_exec.c", "ergo_exec_pipe.c", "ergo_exec_detach.c", "ergo_exec_waitfor.c", "ergo_exec_ptyproc.c", "ergo_net.c", "ergo_ref.c", "ergo_atomic.c", "ergo_queue.c", "ergo_timeline.c", "ergo_mapped.c", "ergo_tokens.c", "ergo_task.c", "ergo_alloc.c", "actor.c", "ergo_slots.c", "ergo_script.c", "ergo_profile.c"}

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

// agreeReaches is whether prog is a row of
// compiler/nb2/testdata/agree-programs.txt whose source calls ext. The
// call is found by name in the program's text, not by the checker's
// result: the program must call (NAME( or .NAME() the function an
// "extern go EXT func NAME" declares, or a function of that package whose
// body calls one of those names, to four steps (prelude's Alarms calls
// hostAlarms, the extern HostAlarms); a function whose first parameter is
// of a named type counts only where the program names that type.
func agreeReaches(t *testing.T, pkgText map[string]string, prog, ext string) bool {
	t.Helper()
	rows, err := os.ReadFile("../compiler/nb2/testdata/agree-programs.txt")
	if err != nil {
		t.Fatal(err)
	}
	path := ""
	for _, l := range strings.Split(string(rows), "\n") {
		if name, p, ok := strings.Cut(strings.TrimSpace(l), "="); ok && name == prog {
			path = p
		}
	}
	if path == "" {
		return false
	}
	src, err := os.ReadFile("../" + path)
	if err != nil {
		return false
	}
	calls := func(text, name string) bool {
		return regexp.MustCompile("(^|[^\\w])" + name + "\\(").MatchString(text)
	}
	declRe := regexp.MustCompile("(?m)^extern go " + regexp.QuoteMeta(ext) + " func (\\w+)")
	funcRe := regexp.MustCompile("(?m)^func (?:\\([^)]*\\) )?(\\w+)(?:\\[[^\\]]*\\])?\\((?:\\w+ ([A-Z]\\w*))?[^\\n]*\\{")
	for _, text := range pkgText {
		// names maps each function that reaches ext to the type of its
		// first parameter when that is a named type ("" else).
		names := map[string]string{}
		for _, m := range declRe.FindAllStringSubmatch(text, -1) {
			names[m[1]] = ""
		}
		if len(names) == 0 {
			continue
		}
		locs := funcRe.FindAllStringSubmatchIndex(text, -1)
		for step := 0; step < 4; step++ {
			for i, m := range locs {
				end := len(text)
				if i+1 < len(locs) {
					end = locs[i+1][0]
				}
				for n := range names {
					if calls(text[m[1]:end], n) {
						recv := ""
						if m[4] >= 0 {
							recv = text[m[4]:m[5]]
						}
						names[text[m[2]:m[3]]] = recv
					}
				}
			}
		}
		for n, recv := range names {
			// A function of a named first parameter (Alarms(s
			// LiveScheduler)) shares its name with other packages' (a
			// Manual's Alarms): it counts only where the program names
			// that type too.
			if calls(string(src), n) && (recv == "" || strings.Contains(string(src), recv)) {
				return true
			}
		}
	}
	return false
}
