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
	var violations []string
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
		found, err := subprocessViolations(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted but still in the index
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, violation := range found {
			violations = append(violations, rel+":"+violation)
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

// subprocessViolations reports each place in a test file that starts a
// process directly, and each assignment to a command's Args, Dir or Path. A
// command is any name declared with type *exec.Cmd or bound to the result of
// Command or CommandContext, matched by its final name so that a field
// holding one (server.command) counts too.
func subprocessViolations(path string) ([]string, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	imports := map[string]string{} // local name -> import path
	for _, spec := range file.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := importPath[strings.LastIndex(importPath, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = importPath
	}
	qualified := func(expr ast.Expr) (string, string, bool) {
		selector, ok := expr.(*ast.SelectorExpr)
		if !ok {
			return "", "", false
		}
		pkg, ok := selector.X.(*ast.Ident)
		if !ok {
			return "", "", false
		}
		importPath, ok := imports[pkg.Name]
		return importPath, selector.Sel.Name, ok
	}
	isCommandType := func(expr ast.Expr) bool {
		if star, ok := expr.(*ast.StarExpr); ok {
			expr = star.X
		}
		importPath, name, ok := qualified(expr)
		return ok && importPath == "os/exec" && name == "Cmd"
	}
	isCommandCall := func(expr ast.Expr) bool {
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return false
		}
		importPath, name, ok := qualified(call.Fun)
		if ok && importPath == "effra.local/prototype/internal/testinputs" {
			return name == "Command" || name == "CommandContext"
		}
		ident, ok := call.Fun.(*ast.Ident) // inside package testinputs
		return ok && (ident.Name == "Command" || ident.Name == "CommandContext")
	}
	finalName := func(expr ast.Expr) string {
		switch expr := expr.(type) {
		case *ast.Ident:
			return expr.Name
		case *ast.SelectorExpr:
			return expr.Sel.Name
		}
		return ""
	}
	commands := map[string]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.Field:
			if isCommandType(node.Type) {
				for _, name := range node.Names {
					commands[name.Name] = true
				}
			}
		case *ast.ValueSpec:
			if node.Type != nil && isCommandType(node.Type) {
				for _, name := range node.Names {
					commands[name.Name] = true
				}
			}
			for i, value := range node.Values {
				if isCommandCall(value) && i < len(node.Names) {
					commands[node.Names[i].Name] = true
				}
			}
		case *ast.AssignStmt:
			for i, value := range node.Rhs {
				if isCommandCall(value) && i < len(node.Lhs) {
					commands[finalName(node.Lhs[i])] = true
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
		violations = append(violations, strconv.Itoa(files.Position(at).Line)+": "+message)
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			if importPath, name, ok := qualified(node); ok && slices.Contains(startFunctions[importPath], name) {
				if importPath == "os/exec" && name == "Cmd" {
					return true // the type, checked where a value is built
				}
				report(node.Pos(), importPath+"."+name)
			}
		case *ast.CompositeLit:
			if node.Type != nil && isCommandType(node.Type) {
				report(node.Pos(), "exec.Cmd literal")
			}
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				selector, ok := lhs.(*ast.SelectorExpr)
				if ok && slices.Contains(commandFields, selector.Sel.Name) && commands[finalName(selector.X)] {
					report(selector.Pos(), "assignment to a command's "+selector.Sel.Name)
				}
			}
		}
		return true
	})
	return violations, nil
}

func TestGuardFindsDirectStarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "probe_test.go")
	source := `package probe

import (
	run "os/exec"
	"os"
	"syscall"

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
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	violations, err := subprocessViolations(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"14: os/exec.Command",
		"15: os/exec.CommandContext",
		"16: exec.Cmd literal",
		"17: os.StartProcess",
		"18: syscall.Exec",
		"20: assignment to a command's Dir",
		"22: assignment to a command's Args",
		"23: assignment to a command's Path",
	}
	if !slices.Equal(violations, want) {
		t.Fatalf("violations = %q, want %q", violations, want)
	}
}
