package testinputs

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// guardExempt are test directories this guard does not police. scripts/gate
// is the gate runner, owned and keyed separately: its tests drive the runner
// over fixture repositories and key their own inputs.
var guardExempt = []string{"scripts/gate"}

// TestSubprocessesDeclareInputs fails when a Go test in the repository starts
// a subprocess other than through Command or CommandContext, or redirects a
// command after creating it, so every subprocess's repository reads are
// declared to Go's test cache.
func TestSubprocessesDeclareInputs(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// Git lists the test files, tracked or not, without this process listing
	// a directory that other steps write into; Reads keys the result on the
	// same tree, so an added test file reruns the guard.
	Reads(t, root)
	listing, err := Command(t, root, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*_test.go").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	type parsed struct {
		rel  string
		file *guardFile
	}
	var files []parsed
	for _, rel := range strings.Split(strings.TrimSuffix(string(listing), "\x00"), "\x00") {
		if !strings.HasSuffix(rel, "_test.go") || slices.ContainsFunc(guardExempt, func(dir string) bool { return strings.HasPrefix(rel, dir+"/") }) {
			continue
		}
		skipped := false
		for _, element := range strings.Split(rel, "/") {
			skipped = skipped || strings.HasPrefix(element, ".") || strings.HasPrefix(element, "_") || element == "testdata" || element == "vendor" || element == "node_modules"
		}
		if skipped {
			continue
		}
		file, err := parseGuardFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted but still in the index
		}
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, parsed{rel, file})
	}
	// A helper that returns a command, in any test file, makes its callers'
	// results commands everywhere: matching by name over-approximates, which
	// can only report more.
	helpers := map[string]bool{}
	for _, f := range files {
		f.file.commandHelpers(helpers)
	}
	var violations []string
	for _, f := range files {
		for _, violation := range f.file.violations(helpers) {
			violations = append(violations, f.rel+":"+violation)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("start subprocesses with testinputs.Command or testinputs.CommandContext, passing the directory, so Go's test cache sees what they read:\n%s", strings.Join(violations, "\n"))
	}
}

// startFunctions are the functions, by import path, that start a process or
// build a command to start one.
var startFunctions = map[string][]string{
	"os/exec":               {"Command", "CommandContext", "Cmd"},
	"os":                    {"StartProcess"},
	"syscall":               {"Exec", "ForkExec", "StartProcess"},
	"golang.org/x/sys/unix": {"Exec"},
}

// commandFields are the exec.Cmd fields that choose what runs and where.
var commandFields = []string{"Args", "Dir", "Path"}

// guardFile is one parsed test file and its imports by local name.
type guardFile struct {
	files   *token.FileSet
	file    *ast.File
	imports map[string]string // local name -> import path
}

func parseGuardFile(path string) (*guardFile, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	g := &guardFile{files: files, file: file, imports: map[string]string{}}
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := importPath[strings.LastIndex(importPath, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		g.imports[name] = importPath
	}
	return g, nil
}

func (g *guardFile) qualified(expr ast.Expr) (string, string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", "", false
	}
	pkg, ok := selector.X.(*ast.Ident)
	if !ok {
		return "", "", false
	}
	importPath, ok := g.imports[pkg.Name]
	return importPath, selector.Sel.Name, ok
}

// isCommandType reports *exec.Cmd or exec.Cmd, and slices, arrays, maps and
// channels of them.
func (g *guardFile) isCommandType(expr ast.Expr) bool {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
			continue
		case *ast.ArrayType:
			expr = e.Elt
			continue
		case *ast.MapType:
			expr = e.Value
			continue
		case *ast.ChanType:
			expr = e.Value
			continue
		case *ast.ParenExpr:
			expr = e.X
			continue
		}
		break
	}
	importPath, name, ok := g.qualified(expr)
	return ok && importPath == "os/exec" && name == "Cmd"
}

// finalName is the last name of an identifier or selector, through index
// expressions, so commands[i] and server.command name their holder.
func finalName(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			return e.Name
		case *ast.SelectorExpr:
			return e.Sel.Name
		case *ast.IndexExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.StarExpr:
			expr = e.X
		default:
			return ""
		}
	}
}

// commandHelpers adds to helpers each function or method declared in the file
// that returns a command among its results.
func (g *guardFile) commandHelpers(helpers map[string]bool) {
	for _, decl := range g.file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Type.Results == nil {
			continue
		}
		for _, result := range fn.Type.Results.List {
			if g.isCommandType(result.Type) {
				helpers[fn.Name.Name] = true
			}
		}
	}
}

// violations reports each place in the file that starts a process directly,
// dot-imports a package that can, and each write to a command's Args, Dir or
// Path: an assignment to the field or an element of it, its address taken, or
// a copy into it. A command is any name declared with type *exec.Cmd, or
// bound to the result of Command, CommandContext or a helper returning a
// command, matched by its final name so that a field holding one
// (server.command) counts too.
func (g *guardFile) violations(helpers map[string]bool) []string {
	// isCommandCall reports a value that is or holds a command: a call to a
	// command constructor or helper, or a literal of a command type such as
	// []*exec.Cmd{built}.
	isCommandCall := func(expr ast.Expr) bool {
		if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
			expr = unary.X
		}
		if literal, ok := expr.(*ast.CompositeLit); ok {
			return literal.Type != nil && g.isCommandType(literal.Type)
		}
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return false
		}
		importPath, name, ok := g.qualified(call.Fun)
		if ok && importPath == "effra.local/prototype/internal/testinputs" {
			return name == "Command" || name == "CommandContext"
		}
		name = finalName(call.Fun)
		return name == "Command" || name == "CommandContext" || helpers[name]
	}
	commands := map[string]bool{}
	ast.Inspect(g.file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Field:
			if g.isCommandType(node.Type) {
				for _, name := range node.Names {
					commands[name.Name] = true
				}
			}
		case *ast.ValueSpec:
			if node.Type != nil && g.isCommandType(node.Type) {
				for _, name := range node.Names {
					commands[name.Name] = true
				}
			}
			for _, value := range node.Values {
				if isCommandCall(value) {
					for _, name := range node.Names { // a helper may return several values
						commands[name.Name] = true
					}
				}
			}
		case *ast.AssignStmt:
			for _, value := range node.Rhs {
				if isCommandCall(value) {
					for _, lhs := range node.Lhs {
						commands[finalName(lhs)] = true
					}
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := node.Key.(*ast.Ident); ok && isCommandCall(node.Value) {
				commands[key.Name] = true
			}
		}
		return true
	})
	var violations []string
	report := func(at token.Pos, message string) {
		violations = append(violations, strconv.Itoa(g.files.Position(at).Line)+": "+message)
	}
	// commandField returns the field name when expr is, or indexes into, a
	// command's Args, Dir or Path.
	commandField := func(expr ast.Expr) (string, bool) {
		for {
			switch e := expr.(type) {
			case *ast.IndexExpr:
				expr = e.X
				continue
			case *ast.SliceExpr:
				expr = e.X
				continue
			case *ast.ParenExpr:
				expr = e.X
				continue
			}
			break
		}
		selector, ok := expr.(*ast.SelectorExpr)
		if ok && slices.Contains(commandFields, selector.Sel.Name) && commands[finalName(selector.X)] {
			return selector.Sel.Name, true
		}
		return "", false
	}
	for _, spec := range g.file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		if spec.Name != nil && spec.Name.Name == "." && startFunctions[importPath] != nil {
			report(spec.Pos(), "dot import of "+importPath)
		}
	}
	ast.Inspect(g.file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if importPath, name, ok := g.qualified(node); ok && slices.Contains(startFunctions[importPath], name) {
				if importPath == "os/exec" && name == "Cmd" {
					return true // the type, checked where a value is built
				}
				report(node.Pos(), importPath+"."+name)
			}
		case *ast.CompositeLit:
			if importPath, name, ok := g.qualified(node.Type); ok && importPath == "os/exec" && name == "Cmd" {
				report(node.Pos(), "exec.Cmd literal")
			}
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				if field, ok := commandField(lhs); ok {
					report(lhs.Pos(), "assignment to a command's "+field)
				}
			}
		case *ast.IncDecStmt:
			if field, ok := commandField(node.X); ok {
				report(node.Pos(), "assignment to a command's "+field)
			}
		case *ast.UnaryExpr:
			if node.Op == token.AND {
				if field, ok := commandField(node.X); ok {
					report(node.Pos(), "address of a command's "+field)
				}
			}
		case *ast.CallExpr:
			if ident, ok := node.Fun.(*ast.Ident); ok && ident.Name == "copy" && len(node.Args) > 0 {
				if field, ok := commandField(node.Args[0]); ok {
					report(node.Pos(), "copy into a command's "+field)
				}
			}
		}
		return true
	})
	return violations
}

func TestGuardFindsDirectStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "probe_test.go")
	source := `package probe

import (
	run "os/exec"
	"os"
	"syscall"
	. "os/exec"

	"effra.local/prototype/internal/testinputs"
)

type server struct{ command *run.Cmd }

func probe(t *testing.T, given *run.Cmd) {
	_ = run.Command("bun", "script.mjs")
	_ = run.CommandContext(nil, "node")
	_ = &run.Cmd{Path: "/bin/true"}
	_, _ = os.StartProcess("/bin/true", nil, nil)
	_ = syscall.Exec("/bin/true", nil, nil)
	command := testinputs.Command(t, "", "bun", "a.mjs")
	command.Dir = "elsewhere"
	s := server{command: testinputs.Command(t, "", "bun")}
	s.command.Args = nil
	given.Path = "x"
	var other struct{ Dir string }
	other.Dir = "fine"
	keyed := testinputs.Command(t, "dir", "bun")
	keyed.Stdin = nil
	command.Args[1] = "other.mjs"
	built := start(t)
	built.Dir = "elsewhere"
	shell, err := s.spawn(t)
	shell.Args = append(shell.Args, "x")
	p := &command.Dir
	copy(command.Args[1:], []string{"y"})
	all := []*run.Cmd{built}
	all[0].Path = "z"
	_, _, _ = err, p, other
}

func start(t *testing.T) *run.Cmd { return testinputs.Command(t, "", "bun") }

func (server) spawn(t *testing.T) (*run.Cmd, error) { return testinputs.Command(t, "", "sh"), nil }
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	file, err := parseGuardFile(path)
	if err != nil {
		t.Fatal(err)
	}
	helpers := map[string]bool{}
	file.commandHelpers(helpers)
	violations := file.violations(helpers)
	want := []string{
		"7: dot import of os/exec",
		"15: os/exec.Command",
		"16: os/exec.CommandContext",
		"17: exec.Cmd literal",
		"18: os.StartProcess",
		"19: syscall.Exec",
		"21: assignment to a command's Dir",
		"23: assignment to a command's Args",
		"24: assignment to a command's Path",
		"29: assignment to a command's Args",
		"31: assignment to a command's Dir",
		"33: assignment to a command's Args",
		"34: address of a command's Dir",
		"35: copy into a command's Args",
		"37: assignment to a command's Path",
	}
	if !slices.Equal(violations, want) {
		t.Fatalf("violations = %q, want %q", violations, want)
	}
}
