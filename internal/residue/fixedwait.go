package residue

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// fixedWaitAllow is the allow list of TestsWaitNoFixedTime: a row is
// `path<TAB>function<TAB>reason`.
const fixedWaitAllow = "testdata/fixedwait-allow.txt"

// TestsWaitNoFixedTime is the guard of fu-time-limits (Test rule: "No
// fixed time limits (wait for events)"). No test outside a benchmark waits
// a constant time: time.After, time.Sleep, time.NewTimer and time.AfterFunc
// of a constant, context.WithTimeout of one, a deadline of time.Now() plus
// one (context.WithDeadline, a connection's Set*Deadline, or a name that is
// later compared with the clock), a constant exec.Cmd.WaitDelay, and a
// constant -timeout or -test.timeout flag of a child process. A loaded gate
// host stretches any such time, so the wait turns into a verdict of the
// load. A wait ends at its event; one that needs a bound takes it from the
// test's deadline (internal/testwait, whose own constants are its poll
// interval and report share). A row of the allow list admits one function
// of one file and says why (a window that load only weakens, a fixture's
// lifetime, a named follow-up); a row that admits nothing fails too.
func TestsWaitNoFixedTime(t TB) {
	root, err := exec.Command("git", "--no-optional-locks", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("git rev-parse: %v", err)
	}
	repo := strings.TrimSpace(string(root))
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "--", "*.go")
	ls.Dir = repo
	list, err := ls.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	names := strings.Split(strings.TrimSuffix(string(list), "\x00"), "\x00")
	// A test file reads the constants of its directory's files.
	byDir := map[string][]string{}
	var tests []string
	for _, name := range names {
		if name == "" || strings.Contains("/"+name, "/testdata/") {
			continue
		}
		byDir[path.Dir(name)] = append(byDir[path.Dir(name)], name)
		if strings.HasSuffix(name, "_test.go") {
			tests = append(tests, name)
		}
	}
	if len(tests) < 100 {
		t.Fatalf("read %d tracked test files; the listing is broken", len(tests))
	}
	allow := readAllow(t, fixedWaitAllow)
	used := map[string]bool{}
	// A directory's table is kept per file, as source text, so an edit
	// that leaves the table as it was reruns no test file of the
	// directory: each test file's waits are keyed by its own bytes and the
	// table's digest.
	tables := map[string]dirDurations{}
	for _, name := range tests {
		d := path.Dir(name)
		table, ok := tables[d]
		if !ok {
			table = dirTable(t, repo, byDir[d])
			tables[d] = table
		}
		waits := memo("fixedwait\x00"+name+"\x00"+table.digest, []string{name}, func() []fixedWait {
			src, err := readFile(filepath.Join(repo, name))
			if os.IsNotExist(err) {
				return nil // deleted in the working tree
			}
			if err != nil {
				t.Fatal(err)
			}
			if table.exprs == nil {
				table.exprs = map[string]ast.Expr{}
				for k, text := range table.values {
					e, err := parser.ParseExpr(text)
					if err != nil {
						t.Fatalf("%s: the kept value of %s does not parse: %v", d, k, err)
					}
					table.exprs[k] = e
				}
				tables[d] = table
			}
			return fixedWaits(t, name, src, table.exprs)
		})
		for _, w := range waits {
			key := name + "\t" + w.Function
			if _, ok := allow[key]; ok {
				used[key] = true
				continue
			}
			t.Errorf("%s: %s waits %s; a loaded host decides it (fu-time-limits). Wait for the event, or bound the wait by the test's deadline (internal/testwait), or add `%s<TAB>%s<TAB>reason` to %s", w.At, w.Function, w.What, name, w.Function, fixedWaitAllow)
		}
	}
	for _, key := range staleRows(allow, used) {
		t.Errorf("%s: the row %q admits no fixed wait; remove it", fixedWaitAllow, strings.ReplaceAll(key, "\t", " "))
	}
}

// dirDurations is what a test file may name from its directory: each
// package-level value that could be a duration, as source text, and the
// digest of the whole table.
type dirDurations struct {
	values map[string]string
	digest string
	exprs  map[string]ast.Expr // values parsed, once a test file of the directory reruns
}

// dirTable is the table of files (one directory), merged in file order as
// a package's scope is, each file's part kept by its bytes.
func dirTable(t TB, repo string, files []string) dirDurations {
	values := map[string]string{}
	for _, f := range files {
		part := memoFile("fixedwait-durations", f, func() map[string]string {
			data, err := readFile(filepath.Join(repo, f))
			if os.IsNotExist(err) {
				return nil // deleted in the working tree
			}
			if err != nil {
				t.Fatal(err)
			}
			file, err := parseGo(sharedFset, f, data, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse %s: %v", f, err)
			}
			out := map[string]string{}
			for k, v := range packageDurations(file) {
				if durationShaped(v) {
					out[k] = string(data[sharedFset.Position(v.Pos()).Offset:sharedFset.Position(v.End()).Offset])
				}
			}
			return out
		})
		for k, v := range part {
			values[k] = v
		}
	}
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(values)) {
		fmt.Fprintf(h, "%s\x00%s\x00", k, values[k])
	}
	return dirDurations{values: values, digest: hex.EncodeToString(h.Sum(nil))}
}

// durationShaped reports whether e could measure a duration: no composite
// or function literal, which measure.value never evaluates.
func durationShaped(e ast.Expr) bool {
	shaped := true
	ast.Inspect(e, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.CompositeLit, *ast.FuncLit:
			shaped = false
		}
		return shaped
	})
	return shaped
}

// packageDurations returns the top-level constants of file, and its
// top-level variables with a value, by name: what a test of its package
// may name as a duration.
func packageDurations(file *ast.File) map[string]ast.Expr {
	out := map[string]ast.Expr{}
	for _, decl := range file.Decls {
		g, ok := decl.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST && g.Tok != token.VAR {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			for i, name := range v.Names {
				if i < len(v.Values) {
					out[name.Name] = v.Values[i]
				}
			}
		}
	}
	return out
}

// fixedWait is one fixed wait the rule refuses.
type fixedWait struct {
	At, Function, What string
}

// timeoutFlag is a child's -timeout or -test.timeout flag with its value.
var timeoutFlag = regexp.MustCompile(`^-(?:test\.)?timeout=(.+)$`)

// fixedWaits returns each fixed wait in src, outside a Benchmark function.
// consts holds the durations its package declares; the file's own
// constants, function constants included, and a function's names that are
// only ever given a constant duration count too.
func fixedWaits(t TB, name string, src []byte, consts map[string]ast.Expr) []fixedWait {
	t.Helper()
	fset := sharedFset
	file, err := parseGo(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	all := map[string]ast.Expr{}
	for k, v := range consts {
		all[k] = v
	}
	for k, v := range fileConstants(file) {
		all[k] = v
	}
	var out []fixedWait
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || strings.HasPrefix(fn.Name.Name, "Benchmark") {
			continue
		}
		m := &measure{consts: localDurations(fn, all)}
		add := func(n ast.Node, what string) {
			out = append(out, fixedWait{At: fset.Position(n.Pos()).String(), Function: fn.Name.Name, What: what})
		}
		fixed := func(e ast.Expr) (time.Duration, bool) {
			d, ok := m.duration(e)
			return d, ok && d > 0
		}
		// nowPlus reports the constant of time.Now().Add(constant).
		nowPlus := func(e ast.Expr) (time.Duration, bool) {
			call, ok := e.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return 0, false
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Add" || !isCall(sel.X, "time", "Now") {
				return 0, false
			}
			return fixed(call.Args[0])
		}
		deadlines := map[string]ast.Node{} // names given time.Now().Add(constant)
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if i >= len(n.Rhs) {
						break
					}
					if id, ok := lhs.(*ast.Ident); ok {
						if _, ok := nowPlus(n.Rhs[i]); ok {
							deadlines[id.Name] = n
						}
					}
					if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "WaitDelay" {
						if d, ok := fixed(n.Rhs[i]); ok {
							add(n, fmt.Sprintf("a WaitDelay of %v", d))
						}
					}
				}
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					if s, err := strconv.Unquote(n.Value); err == nil {
						if f := timeoutFlag.FindStringSubmatch(s); f != nil {
							if d, err := time.ParseDuration(f[1]); err == nil && d > 0 {
								add(n, fmt.Sprintf("the flag %s", s))
							}
						}
					}
				}
			case *ast.CompositeLit:
				flagPairs(n.Elts, add)
			case *ast.CallExpr:
				flagPairs(n.Args, add)
				sel, ok := n.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, _ := sel.X.(*ast.Ident)
				switch {
				case pkg != nil && pkg.Name == "time" && len(n.Args) >= 1 && (sel.Sel.Name == "After" || sel.Sel.Name == "Sleep" || sel.Sel.Name == "NewTimer" || sel.Sel.Name == "AfterFunc"):
					if d, ok := fixed(n.Args[0]); ok {
						add(n, fmt.Sprintf("time.%s(%v)", sel.Sel.Name, d))
					}
				case pkg != nil && pkg.Name == "context" && sel.Sel.Name == "WithTimeout" && len(n.Args) == 2:
					if d, ok := fixed(n.Args[1]); ok {
						add(n, fmt.Sprintf("context.WithTimeout of %v", d))
					}
				case sel.Sel.Name == "WithDeadline" || strings.HasPrefix(sel.Sel.Name, "Set") && strings.HasSuffix(sel.Sel.Name, "Deadline"):
					for _, arg := range n.Args {
						if d, ok := nowPlus(arg); ok {
							add(n, fmt.Sprintf("a deadline %v from now (%s)", d, sel.Sel.Name))
						}
					}
				}
			}
			return true
		})
		// A name given time.Now().Add(constant) is a fixed deadline when it
		// is compared with the clock: time.Until(name), time.Now().Before
		// or After(name).
		compared := map[string]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			id, ok := call.Args[0].(*ast.Ident)
			if !ok || deadlines[id.Name] == nil {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if ok && (isCall(n.(*ast.CallExpr), "time", "Until") || (sel.Sel.Name == "Before" || sel.Sel.Name == "After") && isCall(sel.X, "time", "Now")) {
				compared[id.Name] = true
			}
			return true
		})
		for name, at := range deadlines {
			if compared[name] {
				d, _ := nowPlus(at.(*ast.AssignStmt).Rhs[indexOf(at.(*ast.AssignStmt), name)])
				add(at, fmt.Sprintf("until a deadline %v from now (%s)", d, name))
			}
		}
	}
	return out
}

// flagPairs adds each `"-timeout", "<constant>"` pair of list (a call's
// arguments, a slice's elements): a child's -timeout flag with its value.
func flagPairs(list []ast.Expr, add func(ast.Node, string)) {
	for i := 0; i+1 < len(list); i++ {
		if !isString(list[i], "-timeout") && !isString(list[i], "-test.timeout") {
			continue
		}
		if lit, ok := list[i+1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if s, err := strconv.Unquote(lit.Value); err == nil {
				if d, err := time.ParseDuration(s); err == nil && d > 0 {
					add(list[i], "the flag -timeout "+s)
				}
			}
		}
	}
}

// indexOf is the position of name among the left sides of a.
func indexOf(a *ast.AssignStmt, name string) int {
	for i, lhs := range a.Lhs {
		if id, ok := lhs.(*ast.Ident); ok && id.Name == name {
			return i
		}
	}
	return 0
}

// isCall reports whether e is a call of pkg.fn.
func isCall(e ast.Expr, pkg, fn string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// localDurations adds to consts the names of fn that are given only
// constant durations (`limit := 5 * time.Second`); a name of fn that is
// also given anything else, or is a parameter, hides a constant of the
// same name.
func localDurations(fn *ast.FuncDecl, consts map[string]ast.Expr) map[string]ast.Expr {
	out := map[string]ast.Expr{}
	for k, v := range consts {
		out[k] = v
	}
	m := &measure{consts: consts}
	given, other := map[string]ast.Expr{}, map[string]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			for _, id := range n.Names {
				other[id.Name] = true
			}
		case *ast.RangeStmt:
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if id, ok := e.(*ast.Ident); ok {
					other[id.Name] = true
				}
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if i < len(n.Values) && len(n.Names) == len(n.Values) {
					if _, ok := m.duration(n.Values[i]); ok {
						given[id.Name] = n.Values[i]
						continue
					}
				}
				other[id.Name] = true
			}
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				if len(n.Lhs) == len(n.Rhs) && n.Tok != token.ADD_ASSIGN && n.Tok != token.SUB_ASSIGN && n.Tok != token.MUL_ASSIGN && n.Tok != token.QUO_ASSIGN {
					if _, ok := m.duration(n.Rhs[i]); ok {
						given[id.Name] = n.Rhs[i]
						continue
					}
				}
				other[id.Name] = true
			}
		}
		return true
	})
	for name := range other {
		delete(out, name)
	}
	for name, e := range given {
		if !other[name] {
			out[name] = e
		}
	}
	return out
}

// readAllow reads an allow list of rows `path<TAB>function<TAB>reason`;
// each row must give a reason.
func readAllow(t TB, file string) map[string]string {
	t.Helper()
	data, err := readFile(file)
	if err != nil {
		t.Fatal(err)
	}
	allow := map[string]string{}
	for i, text := range strings.Split(string(data), "\n") {
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		fields := strings.Split(text, "\t")
		if len(fields) != 3 || fields[0] == "" || fields[1] == "" || strings.TrimSpace(fields[2]) == "" {
			t.Errorf("%s:%d: want `path<TAB>function<TAB>reason`, got %q", file, i+1, text)
			continue
		}
		allow[fields[0]+"\t"+fields[1]] = fields[2]
	}
	return allow
}
