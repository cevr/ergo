package lower

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// One test binary for many packages (TEST-one). `ergo test DIR/...` checks
// the module once and links one Go binary that holds the test build of
// every selected package; the binary runs once per package, so each
// package's report, exit status and receipt stay what its own test binary
// gives (Go's go test ./... spelling, as output and not as processes).
//
// LowerTestModule lowers each unit with LowerTests, unchanged: the per-
// package test build is the reference, and this file only moves it. Each
// build becomes the Go package ergotestK in the folder ergotestK of one
// module: its package clause names ergotestK, its entry main becomes Main,
// and each of its init functions (the source map, RegisterCalls, and each
// machine's graph, RegisterMachine) becomes a plain function that Main
// calls first. So a package's registrations run only in its own run, in
// file order, after its package variables, as Go's init order runs them
// before main: one run never reads another package's source map. The
// module's main.go reads `--ergo-package K` as its first two arguments,
// removes them, and runs package K's Main.
//
// Prior art: Cargo links one test harness per crate for every module's
// tests; mix test and gleam test run every module's tests in one VM; go
// test keeps one binary per package and amortises the cost with its
// build and test caches.

// TestPackageFlag is the test module's first argument: the index of the
// package whose tests a run runs, in the order LowerTestModule took.
const TestPackageFlag = "--ergo-package"

// testPackageDir is the folder and Go package name of the k-th unit.
func testPackageDir(k int) string { return "ergotest" + strconv.Itoa(k) }

// LowerTestModule lowers the test build of each unit (LowerTests) into one
// Go module whose binary runs the tests of unit K when its first arguments
// are TestPackageFlag K. The units are the packages of one Ergo module, so
// their Go requirements are one go.mod; units whose go.mod or go.sum differ
// are an error. A unit's refusal is returned as LowerTests returns it.
func LowerTestModule(units []Unit) ([]File, error) { return lowerTestModule(units, false) }

// LowerIRTestModule is LowerTestModule with the IR bodies: each unit's test
// build is LowerIRTests's, unchanged, and its IR file lies in its folder
// beside its main.go, the IR file of the Go package ergotestK. An IR body
// names its function, which the move keeps (only main, the init functions
// and the package clause change, none an Ergo function), and positions in
// the Ergo sources, which the move never touches (TEQb).
func LowerIRTestModule(units []Unit) ([]File, error) { return lowerTestModule(units, true) }

func lowerTestModule(units []Unit, ir bool) ([]File, error) {
	if len(units) == 0 {
		return nil, fmt.Errorf("lower: a test module has no package")
	}
	var body []File
	for k, u := range units {
		if !bytes.Equal(goModFile(u.Go), goModFile(units[0].Go)) || u.Go.Sum != units[0].Go.Sum {
			return nil, fmt.Errorf("lower: the packages of a test module require different Go modules")
		}
		dir := testPackageDir(k)
		code, assets, irFile, err := lowerAsMain(u, ir, dir)
		if err != nil {
			return nil, err
		}
		code, err = rehomeTest(code, dir)
		if err != nil {
			return nil, err
		}
		body = append(body, File{Path: dir + "/main.go", Data: code})
		if irFile != nil {
			body = append(body, File{Path: dir + "/" + IRFileName, Data: irFile})
		}
		for _, f := range assets {
			body = append(body, File{Path: dir + "/" + f.Path, Data: f.Data})
		}
	}
	// Each package's IR digest is in its main.go (irKeyed): go build keys
	// the compile of ergotestK on its Go files and a relative -ergoir flag.
	return irKeyed(append(moduleFiles(units[0].Go, testDispatch(len(units))), body...)), nil
}

// lowerAsMain lowers u's test build with its package named main for the
// lowering, as a load of the package alone names its root. A shared load
// checks a package that another package imports once, under its import
// path, and that check is also its root here; its name is a label, not an
// input of the check, but a type's qualified text prints it: a Script's
// no-answer defect names testing.Script[main.Photos] (TEST-one round 2).
// Units are lowered one at a time, and the name is restored before the
// next, whose lowering prints the package under its own name.
// With ir it lowers as LowerIRTests does and returns the IR file too, its
// source paths under dir (lowerIRTestParts).
func lowerAsMain(u Unit, ir bool, dir string) ([]byte, []File, []byte, error) {
	if u.Package != nil {
		name := u.Package.Name
		u.Package.Name = "main"
		defer func() { u.Package.Name = name }()
	}
	if ir {
		return lowerIRTestParts(u, dir)
	}
	code, assets, err := lowerTestParts(u)
	return code, assets, nil, err
}

// testDispatch is the test module's main.go: it runs the Main of the
// package that TestPackageFlag names, with the two arguments removed, so
// the package's runner reads the arguments its own binary reads.
func testDispatch(n int) []byte {
	var b strings.Builder
	b.WriteString("// Code generated by ergo: the test module's entry (TEST-one). DO NOT EDIT.\n\npackage main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n\n")
	for k := 0; k < n; k++ {
		b.WriteString("\t" + testPackageDir(k) + " " + strconv.Quote(programModule+"/"+testPackageDir(k)) + "\n")
	}
	b.WriteString(")\n\nfunc main() {\n")
	b.WriteString("\tif len(os.Args) > 2 && os.Args[1] == " + strconv.Quote(TestPackageFlag) + " {\n")
	b.WriteString("\t\tk := os.Args[2]\n\t\tos.Args = append(os.Args[:1:1], os.Args[3:]...)\n\t\tswitch k {\n")
	for k := 0; k < n; k++ {
		b.WriteString("\t\tcase " + strconv.Quote(strconv.Itoa(k)) + ":\n\t\t\t" + testPackageDir(k) + ".Main()\n\t\t\treturn\n")
	}
	b.WriteString("\t\t}\n\t}\n")
	b.WriteString("\tfmt.Fprintln(os.Stderr, " + strconv.Quote("usage: "+TestPackageFlag+" K [test flags]: K is a package of this test module, 0 to "+strconv.Itoa(n-1)) + ")\n")
	b.WriteString("\tos.Exit(2)\n}\n")
	return []byte(b.String())
}

// rehomeTest makes the test build's main.go the Go package name: the
// package clause names it, main becomes Main, and each init function
// becomes a function of a fresh name that Main calls first, in file order.
// It edits the text in place on each line, so no line moves and every
// //line directive keeps its line.
func rehomeTest(src []byte, name string) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", src, 0)
	if err != nil {
		return nil, fmt.Errorf("lower: a test build does not parse (a compiler defect): %w", err)
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	if f.Scope.Lookup("Main") != nil {
		return nil, fmt.Errorf("lower: a test build already names Main (a compiler defect)")
	}
	type edit struct {
		at, end int
		text    string
	}
	offset := func(p token.Pos) int { return fset.Position(p).Offset }
	edits := []edit{{offset(f.Name.Pos()), offset(f.Name.End()), name}}
	var entry *ast.FuncDecl
	if obj := f.Scope.Lookup("main"); obj != nil {
		entry, _ = obj.Decl.(*ast.FuncDecl)
	}
	if entry == nil || entry.Body == nil {
		return nil, fmt.Errorf("lower: a test build has no main (a compiler defect)")
	}
	// An init function is the one function Go never declares in the file's
	// scope (go/parser's resolver), so it is the function with no object.
	var inits []string
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Obj == nil {
			fresh := "ergoTestInit"
			for k := 2; used[fresh]; k++ {
				fresh = "ergoTestInit" + strconv.Itoa(k)
			}
			used[fresh] = true
			inits = append(inits, fresh)
			edits = append(edits, edit{offset(fd.Name.Pos()), offset(fd.Name.End()), fresh})
		}
	}
	// main is a Go function only the runtime calls; any other use of the
	// name is a local or a field, which keeps it.
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "main" && id != f.Name && id.Obj != nil && id.Obj.Decl == entry {
			edits = append(edits, edit{offset(id.Pos()), offset(id.End()), "Main"})
		}
		return true
	})
	if len(inits) > 0 {
		at := offset(entry.Body.Lbrace) + 1
		edits = append(edits, edit{at, at, " " + strings.Join(inits, "(); ") + "();"})
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].at > edits[j].at })
	out := append([]byte{}, src...)
	for _, e := range edits {
		out = append(out[:e.at], append([]byte(e.text), out[e.end:]...)...)
	}
	return out, nil
}
