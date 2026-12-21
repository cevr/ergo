package residue

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ExecEnvIsAValue is the guard of STD-EXEC-ENV: std exec gives a
// program exactly the environment its Command names (its Env over the
// Runner's Env()), so nothing in the runtime's Go copies this process's
// environment into a child, or looks a program up on this process's PATH.
// The reads of the whole environment are runtime/v1's OSEnvEntries, the
// entries std os's Environ body builds its map from, and OSEnviron, that
// body's Go oracle; a program reaches either only through the os.Process
// capability.
//
// The rule is syntactic, over the Go files of runtime/v1 and its packages
// that are not tests:
//
//   - os.Environ and syscall.Environ are called only in the bodies of
//     OSEnvEntries and OSEnviron;
//   - runtime/v1/exec, which starts the programs, calls none of
//     os.Getenv, os.LookupEnv, exec.Command, exec.CommandContext,
//     exec.LookPath and a Cmd's Environ: each reads this process's
//     environment or PATH for the child. An exec.Command of an absolute
//     path literal is the sandbox helper, this binary re-exec'd
//     (exec_sandbox_linux.go): it looks nothing up, and the programs it
//     forks get only their Command's environment.
//
// Mutant it kills (testdata/mutants.json): residue-exec-env-inherits.
func ExecEnvIsAValue(t TB) {
	root := filepath.Join("..", "..", "runtime", "v1")
	files := 0
	err := walkTree(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := readFile(path)
		if err != nil {
			return err
		}
		files++
		rel, _ := filepath.Rel(root, path)
		for _, at := range envReads(t, filepath.ToSlash(rel), src) {
			t.Errorf("%s: reads this process's environment for a child; the environment is a value (STD-EXEC-ENV): pass it through Command.Env", at)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 20 {
		t.Fatalf("read %d Go files of runtime/v1; the walk is broken", files)
	}
}

// envReads returns the position of each call in src, the file rel of
// runtime/v1 ("exec/exec.go"), that breaks ExecEnvIsAValue's rule.
func envReads(t TB, rel string, src []byte) []string {
	t.Helper()
	fset := sharedFset
	file, err := parseGo(fset, rel, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", rel, err)
	}
	inExec := strings.HasPrefix(rel, "exec/")
	var out []string
	for _, decl := range file.Decls {
		host := false
		if fn, ok := decl.(*ast.FuncDecl); ok {
			host = fn.Recv == nil && (fn.Name.Name == "OSEnviron" || fn.Name.Name == "OSEnvEntries") && !strings.Contains(rel, "/")
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg := ""
			if id, ok := sel.X.(*ast.Ident); ok {
				pkg = id.Name
			}
			name := sel.Sel.Name
			switch {
			case name == "Environ" && (pkg == "os" || pkg == "syscall"):
				if !host {
					out = append(out, fset.Position(call.Pos()).String())
				}
			case !inExec:
			case pkg == "exec" && name == "Command" && absoluteLiteral(call):
				// The sandbox helper, this binary re-exec'd by its path: no
				// lookup, and no program of a Command runs with its environment.
			case pkg == "os" && (name == "Getenv" || name == "LookupEnv"),
				pkg == "exec" && (name == "Command" || name == "CommandContext" || name == "LookPath"),
				name == "Environ" && len(call.Args) == 0:
				out = append(out, fset.Position(call.Pos()).String())
			}
			return true
		})
	}
	return out
}

// absoluteLiteral reports whether call's first argument is a string literal
// that names an absolute path.
func absoluteLiteral(call *ast.CallExpr) bool {
	if len(call.Args) == 0 {
		return false
	}
	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && strings.HasPrefix(s, "/")
}
