// Command duptests reports the Go tests under the named folders whose
// bodies are one shape: equal after each local's name is replaced by the
// order it is bound and each literal by its kind (go/ast normalisation).
// It is the Go side of compiler/cmd/duptests' structural tier
// (LINT-DUPLICATE-TESTS-AND-LAWS) and prints in its format:
//
//	structural HASH N: rows of one table or one seeded property
//	  FILE:LINE test NAME
//	# ROOT structural S subsumed 0 behavioural 0
//
// A test is a function TestX(t *testing.T), FuzzX or BenchmarkX in a
// _test.go file; testdata and hidden folders are skipped. A group counts
// under the root of its first member.
//
// Usage: go run ./scripts/duptests [-ratchet FILE [-write]] DIR...
//
// With -ratchet it exits 1 when a root's count is above FILE's ("TIER ROOT
// N" lines, the format of compiler/cmd/duptests); with -write it then
// rewrites FILE with the counts, so a count may only fall; a missing FILE
// is started by -write.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type site struct {
	path string
	line int
	name string
	root string
}

type group struct {
	shape   string
	members []site
}

func main() {
	ratchet := flag.String("ratchet", "", "exit 1 when a count is above this file's")
	write := flag.Bool("write", false, "rewrite the ratchet file with the counts")
	flag.Parse()
	roots := flag.Args()
	if len(roots) == 0 || *write && *ratchet == "" {
		fmt.Fprintln(os.Stderr, "usage: duptests [-ratchet FILE [-write]] DIR...")
		os.Exit(2)
	}
	var tests []site
	var shapes []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && path != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			ss, hs, err := scan(path, root)
			tests = append(tests, ss...)
			shapes = append(shapes, hs...)
			return err
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "duptests:", err)
			os.Exit(2)
		}
	}
	groups := groupsOf(tests, shapes)
	now := map[string]int{}
	for _, root := range roots {
		for _, g := range groups {
			if g.members[0].root != root {
				continue
			}
			now[root]++
			for _, l := range lines(g) {
				fmt.Println(l)
			}
		}
		fmt.Printf("# %s structural %d subsumed 0 behavioural 0\n", root, now[root])
	}
	if *ratchet == "" {
		return
	}
	old, there, err := readRatchet(*ratchet)
	if err != nil {
		fmt.Fprintln(os.Stderr, "duptests:", err)
		os.Exit(2)
	}
	if !there && !*write {
		fmt.Fprintf(os.Stderr, "duptests: no ratchet at %s: start one with -write\n", *ratchet)
		os.Exit(2)
	}
	var rises []string
	for _, root := range roots {
		if there && now[root] > old[root] {
			rises = append(rises, fmt.Sprintf("structural %s: %d > %d", root, now[root], old[root]))
		}
	}
	if len(rises) > 0 {
		fmt.Fprintf(os.Stderr, "duptests: duplicate Go tests rose above %s (a count may only fall): %s\n", *ratchet, strings.Join(rises, "; "))
		os.Exit(1)
	}
	if *write {
		for root, n := range now {
			old[root] = n
		}
		if err := os.WriteFile(*ratchet, []byte(ratchetText(old)), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "duptests:", err)
			os.Exit(2)
		}
	}
}

// scan gives the tests of the Go file at path and their shapes.
func scan(path, root string) ([]site, []string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	var ss []site
	var hs []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !isTest(fn.Name.Name) {
			continue
		}
		ss = append(ss, site{path: path, line: fset.Position(fn.Pos()).Line, name: fn.Name.Name, root: root})
		hs = append(hs, shapeOf(fn))
	}
	return ss, hs, nil
}

func isTest(name string) bool {
	for _, p := range []string{"Test", "Fuzz", "Benchmark"} {
		if strings.HasPrefix(name, p) && (len(name) == len(p) || !('a' <= name[len(p)] && name[len(p)] <= 'z')) {
			return name != "TestMain"
		}
	}
	return false
}

// shapeOf is the hash of fn's signature and body, its name aside, each
// local named by the order it is bound and each literal by its kind.
func shapeOf(fn *ast.FuncDecl) string {
	binds := map[*ast.Ident]bool{}
	named := map[*ast.Ident]bool{}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.Field:
			for _, id := range v.Names {
				binds[id] = true
			}
		case *ast.AssignStmt:
			if v.Tok == token.DEFINE {
				for _, e := range v.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						binds[id] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range v.Names {
				binds[id] = true
			}
		case *ast.RangeStmt:
			if v.Tok == token.DEFINE {
				for _, e := range []ast.Expr{v.Key, v.Value} {
					if id, ok := e.(*ast.Ident); ok {
						binds[id] = true
					}
				}
			}
		case *ast.LabeledStmt:
			binds[v.Label] = true
		case *ast.SelectorExpr:
			named[v.Sel] = true
		case *ast.KeyValueExpr:
			if id, ok := v.Key.(*ast.Ident); ok {
				named[id] = true
			}
		}
		return true
	})
	var b strings.Builder
	order := map[string]int{}
	next := 0
	var walk func(n ast.Node) bool
	walk = func(n ast.Node) bool {
		if n == nil {
			b.WriteByte(')')
			return false
		}
		fmt.Fprintf(&b, "(%T", n)
		switch v := n.(type) {
		case *ast.Ident:
			if v == fn.Name {
				b.WriteString(" _")
			} else if named[v] {
				b.WriteString(" ." + v.Name)
			} else if binds[v] {
				order[v.Name] = next
				next++
				fmt.Fprintf(&b, " D%d", order[v.Name])
			} else if k, ok := order[v.Name]; ok {
				fmt.Fprintf(&b, " L%d", k)
			} else {
				b.WriteString(" " + v.Name)
			}
		case *ast.BasicLit:
			b.WriteString(" " + v.Kind.String())
		case *ast.BinaryExpr:
			b.WriteString(" " + v.Op.String())
		case *ast.UnaryExpr:
			b.WriteString(" " + v.Op.String())
		case *ast.AssignStmt:
			b.WriteString(" " + v.Tok.String())
		case *ast.IncDecStmt:
			b.WriteString(" " + v.Tok.String())
		case *ast.BranchStmt:
			b.WriteString(" " + v.Tok.String())
		case *ast.RangeStmt:
			b.WriteString(" " + v.Tok.String())
		case *ast.ChanType:
			b.WriteString(" " + strconv.Itoa(int(v.Dir)))
		}
		return true
	}
	ast.Inspect(fn, walk)
	sum := sha256.Sum256([]byte(b.String()))
	return string(sum[:16])
}

// groupsOf is the groups of two or more tests of one shape, in the order
// of each group's first member.
func groupsOf(tests []site, shapes []string) []group {
	at := map[string]int{}
	var gs []group
	for i, s := range tests {
		k, ok := at[shapes[i]]
		if !ok {
			k = len(gs)
			at[shapes[i]] = k
			gs = append(gs, group{shape: shapes[i]})
		}
		gs[k].members = append(gs[k].members, s)
	}
	var out []group
	for _, g := range gs {
		if len(g.members) > 1 {
			out = append(out, g)
		}
	}
	return out
}

// lines is the report's lines of g, as compiler/duptests.Lines prints a
// structural group.
func lines(g group) []string {
	out := []string{fmt.Sprintf("structural %s %d: rows of one table or one seeded property", hex.EncodeToString([]byte(g.shape))[:12], len(g.members))}
	for _, m := range g.members {
		out = append(out, fmt.Sprintf("  %s:%d test %s", m.path, m.line, m.name))
	}
	return out
}

// readRatchet is the structural counts of the ratchet at path and
// whether it is there.
func readRatchet(path string) (map[string]int, bool, error) {
	out := map[string]int{}
	text, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return out, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	for i, line := range strings.Split(string(text), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Fields(t)
		if len(f) != 3 || f[0] != "structural" {
			return nil, true, fmt.Errorf("%s:%d: want structural ROOT N", path, i+1)
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, true, fmt.Errorf("%s:%d: N is not a count", path, i+1)
		}
		out[f[1]] = n
	}
	return out, true, nil
}

func ratchetText(counts map[string]int) string {
	var roots []string
	for r := range counts {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	var b strings.Builder
	b.WriteString("# Derived by go run ./scripts/duptests -write (LINT-DUPLICATE-TESTS-AND-LAWS): duplicate Go tests per root; a count may only fall. Do not edit.\n")
	for _, r := range roots {
		fmt.Fprintf(&b, "structural %s %d\n", r, counts[r])
	}
	return b.String()
}
