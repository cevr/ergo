// Package testinputs makes files that test subprocesses read into inputs of
// Go's test cache.
//
// Go's test cache keys a package's result on the files and environment
// variables the test process itself consulted, which the testing package
// records in a log for cmd/go while tests run. A child process reads files
// the log cannot observe: a script, the package a go build compiles, the
// installed JavaScript packages Node, Bun and tsc resolve. An edit there
// would replay a cached pass. Command declares what each subprocess reads
// (see command.go); Run appends those declarations to the same log after the
// tests finish, with the node_modules tree as one "open" entry per directory,
// which cmd/go hashes by every entry's name, size, mode and modification
// time, and a "getenv" entry for EFFRA_TOOL_VERSIONS, through which the gate
// passes a content digest of the same trees and the tool versions and
// environment the subprocesses read.
//
// The log format is cmd/go's (cmd/go/internal/test.computeTestInputsID). If
// it ever changes, cmd/go refuses the log as malformed and stops caching the
// package rather than replaying a stale pass, and
// TestDeclaredInputsInvalidateCachedResults fails so the change is noticed.
package testinputs

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ToolDigest is the variable through which the gate passes a digest of the
// JavaScript tool versions and the installed dependency contents.
const ToolDigest = "EFFRA_TOOL_VERSIONS"

// Run runs the package's tests, then declares as inputs of the result the
// installed JavaScript dependencies under repositoryRoot, what the tests'
// subprocesses read, and the repository Go packages matching goImports. Use
// it from TestMain: os.Exit(testinputs.Run(m, "../..")).
//
// goImports are package patterns, relative to repositoryRoot, that the code
// under test loads through its own go subprocess, out of the guard's sight:
// the compiler runs go list on a source's `import go` packages. Each matching
// package and its repository dependencies are declared as Command declares a
// go build's, with the main module's effra.bindings.json beside them.
func Run(m *testing.M, repositoryRoot string, goImports ...string) int {
	root, err := filepath.Abs(repositoryRoot)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testinputs:", err)
		return 1
	}
	activate(root)
	code := m.Run()
	subprocesses := pending()
	if len(goImports) > 0 && caching() {
		d := &declarer{root: root, base: root}
		imports, err := d.listPackages(root, false, nil, goImports)
		if err != nil {
			fmt.Fprintln(os.Stderr, "testinputs: declare Go imports:", err)
			return 1
		}
		subprocesses = append(append(subprocesses, imports...), "open "+filepath.Join(root, "effra.bindings.json")+"\n")
	}
	if err := declare(root, subprocesses); err != nil {
		fmt.Fprintln(os.Stderr, "testinputs: declare subprocess inputs:", err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

// declare appends the node_modules tree and the subprocess declarations to
// the test log.
func declare(root string, subprocesses []string) error {
	if !caching() {
		return nil // cmd/go is not caching this run
	}
	entries, err := Entries(filepath.Join(root, "node_modules"))
	if err != nil {
		return err
	}
	file, err := os.OpenFile(flag.Lookup("test.testlogfile").Value.String(), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	_, err = file.WriteString(strings.Join(append(entries, subprocesses...), ""))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// Entries returns the test-log entries that declare a dependency tree: the
// tool digest variable, the tree's root (whose absence is an input too), and
// every directory beneath it, following symbolic links but listing each
// resolved directory once. Paths stay under dir, inside the module root,
// because cmd/go rechecks only inputs there.
func Entries(dir string) ([]string, error) {
	entries, err := tree(dir)
	return append([]string{"getenv " + ToolDigest + "\n", "stat " + dir + "\n"}, entries...), err
}

// tree returns an "open" entry for dir and every directory beneath it,
// following symbolic links but listing each resolved directory once. Each
// entry makes cmd/go hash the names, sizes, modes and modification times of
// the directory's children, so every file of the tree is an input; a link to
// a file is opened too, since a listing hashes the link and not its target.
func tree(dir string) ([]string, error) {
	var entries []string
	visited := map[string]bool{}
	var walk func(name string) error
	walk = func(name string) error {
		info, err := os.Stat(name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !info.IsDir() {
			// A link to a file: the listing hashes the link, so open it to
			// hash the target.
			entries = append(entries, "open "+name+"\n")
			return nil
		}
		// Identify the directory by device and inode from the stat already
		// taken: resolving the path instead would lstat every ancestor up to
		// /, and the testing package would log each as an input, so adding
		// any entry to the repository root would miss the cache.
		resolved, err := identity(name, info)
		if err != nil {
			return err
		}
		if visited[resolved] {
			return nil
		}
		visited[resolved] = true
		if strings.Contains(name, "\n") {
			return fmt.Errorf("directory name %q cannot be declared", name)
		}
		entries = append(entries, "open "+name+"\n")
		children, err := os.ReadDir(name)
		if err != nil {
			return err
		}
		for _, child := range children {
			if child.IsDir() || child.Type()&fs.ModeSymlink != 0 {
				if err := walk(filepath.Join(name, child.Name())); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return entries, walk(dir)
}
