package testinputs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Every subprocess a test starts goes through Command or CommandContext, and
// TestSubprocessesDeclareInputs fails on any other way to start one. Go's
// test cache sees only what the test process itself opens, so these declare,
// before the subprocess runs, the repository files it is known to read:
//
//   - the executable and every argument that names a path in the repository,
//     resolved against the command's directory, and the path in a
//     -flag=path argument: a file, or every directory of a tree; a missing
//     path that looks like one is declared absent;
//   - for bun and node, the script the runtime executes and every module it
//     preloads, by flag or by bunfig.toml, with the module graph and the
//     directories around it (see script and runtime); a runtime flag or
//     bunfig key outside the model fails the declaration; for tsc, each
//     source file it checks, the same way (see typescript); a script-named
//     argument to any other command is only a path;
//   - for bun, the configuration and environment files it reads from a
//     working directory in the repository;
//   - for go build, run, test, list, vet and install, every repository
//     package the command loads, with its embedded files and its module's
//     go.mod and go.sum.
//
// Reads declares what a subprocess reads that no argument names, such as the
// files an imported source reaches. The installed node_modules tree and the
// tool digest, which cover what Node, Bun and tsc resolve and the tool
// versions and environment the gate passes, are declared by Run for every
// package, so a package that uses Command must call Run from TestMain.
// Declarations are appended to the test log when the tests finish, like the
// node_modules tree; outside cmd/go's caching they cost nothing.

// Command returns exec.Command(name, args...) running in dir, the package
// directory when dir is empty, after declaring its repository inputs. Pass the
// directory here rather than setting Dir afterwards: relative arguments
// resolve against it.
func Command(t testing.TB, dir, name string, args ...string) *exec.Cmd {
	t.Helper()
	declareCommand(t, dir, name, args)
	command := exec.Command(name, args...)
	command.Dir = dir
	return command
}

// CommandContext is Command under exec.CommandContext.
func CommandContext(ctx context.Context, t testing.TB, dir, name string, args ...string) *exec.Cmd {
	t.Helper()
	declareCommand(t, dir, name, args)
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = dir
	return command
}

// Reads declares paths a subprocess reads that none of its arguments names,
// resolved against the test's working directory: each repository file or
// tree, as an argument naming it would be.
func Reads(t testing.TB, paths ...string) {
	t.Helper()
	declarer, ok := newDeclarer(t, "")
	if !ok {
		return
	}
	for _, path := range paths {
		if err := declarer.path(path, true); err != nil {
			t.Errorf("testinputs: declare %s: %v", path, err)
		}
	}
	declarer.commit()
}

// declared holds the entries Run appends to the test log, and the repository
// root while Run is active.
var declared struct {
	sync.Mutex
	root    string
	entries map[string]bool
	memo    map[string]*memo
	view    *repoView
}

// memo holds one result computed once per test process.
type memo struct {
	once    sync.Once
	entries []string
	err     error
}

// activate records the repository root for the duration of m.Run.
func activate(root string) {
	declared.Lock()
	defer declared.Unlock()
	declared.root = root
	declared.entries = map[string]bool{}
	declared.memo = map[string]*memo{}
	declared.view = &repoView{}
}

// pending returns the declared entries in order, and stops accepting more.
func pending() []string {
	declared.Lock()
	defer declared.Unlock()
	entries := make([]string, 0, len(declared.entries))
	for entry := range declared.entries {
		entries = append(entries, entry)
	}
	slices.Sort(entries)
	declared.root = ""
	return entries
}

func caching() bool {
	logFlag := flag.Lookup("test.testlogfile")
	return logFlag != nil && logFlag.Value.String() != ""
}

type declarer struct {
	root    string
	base    string
	entries []string
	scripts map[string]bool
	view    *repoView
	// target is the runtime a script is resolved for, bun or node; bun is
	// the command's own bun executable, if it is one; options are the
	// modelled runtime flags that can change a script's graph.
	target, bun string
	options     []string
}

// newDeclarer reports false when there is nothing to declare: cmd/go is not
// caching this run, or the declaration cannot be made, which fails the test.
// Failures use t.Error rather than t.Fatal, so a command may be built on a
// goroutine other than the test's.
func newDeclarer(t testing.TB, dir string) (*declarer, bool) {
	t.Helper()
	declared.Lock()
	root, view := declared.root, declared.view
	declared.Unlock()
	if root == "" {
		t.Error("testinputs: a package that starts subprocesses must call testinputs.Run from TestMain")
		return nil, false
	}
	if !caching() {
		return nil, false
	}
	base := dir
	if base == "" || !filepath.IsAbs(base) {
		wd, err := os.Getwd()
		if err != nil {
			t.Errorf("testinputs: %v", err)
			return nil, false
		}
		base = filepath.Join(wd, base)
	}
	return &declarer{root: root, base: base, scripts: map[string]bool{}, view: view}, true
}

func declareCommand(t testing.TB, dir, name string, args []string) {
	t.Helper()
	declarer, ok := newDeclarer(t, dir)
	if !ok {
		return
	}
	if err := declarer.command(name, args); err != nil {
		t.Errorf("testinputs: declare %s %s: %v", name, strings.Join(args, " "), err)
	}
	declarer.commit()
}

// command declares what running name with args reads.
func (d *declarer) command(name string, args []string) error {
	var errs []error
	if strings.ContainsRune(name, filepath.Separator) {
		errs = append(errs, d.path(name, false))
	}
	switch filepath.Base(name) {
	case "bun", "node":
		if filepath.Base(name) == "bun" {
			d.bun = name
		}
		return joinErrors(append(errs, d.runtime(filepath.Base(name), args)))
	case "tsc":
		return joinErrors(append(errs, d.typescript(args)))
	}
	for _, arg := range args {
		errs = append(errs, d.argument(arg))
	}
	if filepath.Base(name) == "go" {
		if err := d.goPackages(args); err != nil {
			errs = append(errs, fmt.Errorf("declare the packages of go %s: %v", strings.Join(args, " "), err))
		}
	}
	return joinErrors(errs)
}

// typescript declares a tsc command: each source file it checks, with the
// module graph and context around it as for a script, and every other
// argument as a path. The graph comes from Bun's bundler, which erases
// type-only imports; the directory listings and whole node_modules trees
// cover what such an import reaches nearby, and a type-only import of a
// repository file in another directory remains outside the key.
func (d *declarer) typescript(args []string) error {
	d.target = "node"
	var errs []error
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") && slices.Contains(scriptExtensions, filepath.Ext(arg)) {
			errs = append(errs, d.executed(arg, "tsc input"))
			continue
		}
		errs = append(errs, d.argument(arg))
	}
	return joinErrors(errs)
}

func (d *declarer) commit() {
	declared.Lock()
	defer declared.Unlock()
	for _, entry := range d.entries {
		declared.entries[entry] = true
	}
}

func (d *declarer) argument(arg string) error {
	if strings.HasPrefix(arg, "-") {
		if _, value, ok := strings.Cut(arg, "="); ok {
			return d.path(value, false)
		}
		return nil
	}
	return d.path(arg, false)
}

// inside returns the absolute form of name and whether it lies in the
// repository, the only place cmd/go rechecks test inputs.
func (d *declarer) inside(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, "\n\x00") {
		return "", false
	}
	path := name
	if !filepath.IsAbs(path) {
		path = filepath.Join(d.base, path)
	}
	path = filepath.Clean(path)
	rel, err := filepath.Rel(d.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return path, true
}

// bunFiles are the files Bun reads from its working directory unasked: its
// configuration and the environment files it loads.
var bunFiles = []string{"bunfig.toml", "package.json", ".env", ".env.local", ".env.development", ".env.development.local", ".env.production", ".env.production.local", ".env.test", ".env.test.local"}

// bunConfiguration declares, present or not, the files Bun reads from a
// working directory in the repository.
func (d *declarer) bunConfiguration() {
	if dir, ok := d.inside(d.base); ok {
		for _, name := range bunFiles {
			d.entries = append(d.entries, "open "+filepath.Join(dir, name)+"\n")
		}
	}
}

var goSubcommands = []string{"build", "install", "list", "run", "test", "vet"}

// goValueFlags take the next argument as their value unless written -flag=value.
var goValueFlags = []string{"-C", "-asmflags", "-bench", "-benchtime", "-blockprofile", "-blockprofilerate", "-buildmode", "-compiler", "-count", "-covermode", "-coverpkg", "-coverprofile", "-cpu", "-cpuprofile", "-exec", "-f", "-fuzz", "-fuzzcachedir", "-fuzzminimizetime", "-fuzztime", "-gccgoflags", "-gcflags", "-installsuffix", "-ldflags", "-list", "-memprofile", "-memprofilerate", "-mod", "-modfile", "-mutexprofile", "-mutexprofilefraction", "-o", "-outputdir", "-overlay", "-p", "-parallel", "-pgo", "-pkgdir", "-run", "-shuffle", "-skip", "-reuse", "-tags", "-timeout", "-toolexec", "-trace", "-vet", "-vettool"}

// goBoolFlags take no value. A flag in neither list fails the declaration.
var goBoolFlags = []string{"-a", "-asan", "-benchmem", "-buildvcs", "-compiled", "-cover", "-deps", "-e", "-export", "-failfast", "-find", "-fullpath", "-i", "-json", "-linkshared", "-m", "-modcacherw", "-msan", "-n", "-race", "-retracted", "-short", "-test", "-trimpath", "-u", "-v", "-versions", "-work", "-x"}

// goListFlags change which packages a build loads, so go list repeats them.
var goListFlags = []string{"-mod", "-modfile", "-overlay", "-tags"}

// goInvocation is what a go command loads: its subcommand, the directory it
// resolves packages in, the flags that change which packages load, and the
// package patterns.
type goInvocation struct {
	subcommand string
	dir        string
	listFlags  []string
	patterns   []string
}

// parseGo reads a go command's arguments as cmd/go does: flags stop at the
// first other argument, except under go test, which takes flags around its
// packages; go run builds one package, or the .go files that lead its
// arguments, and passes the rest to the program. It reports false for a
// subcommand that loads no packages.
func parseGo(dir string, args []string) (goInvocation, bool, error) {
	if len(args) == 0 || !slices.Contains(goSubcommands, args[0]) {
		return goInvocation{}, false, nil
	}
	invocation := goInvocation{subcommand: args[0], dir: dir}
arguments:
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" || arg == "-args" || arg == "--args" {
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			switch invocation.subcommand {
			case "test":
				invocation.patterns = append(invocation.patterns, arg)
				continue
			case "run":
				invocation.patterns = append(invocation.patterns, arg)
				for strings.HasSuffix(arg, ".go") && i+1 < len(args) && strings.HasSuffix(args[i+1], ".go") {
					i++
					invocation.patterns = append(invocation.patterns, args[i])
				}
			default:
				invocation.patterns = append(invocation.patterns, args[i:]...)
			}
			break arguments
		}
		flagName, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "-"), "=")
		flagName = "-" + strings.TrimPrefix(flagName, "-")
		if !hasValue && !slices.Contains(goValueFlags, flagName) && !slices.Contains(goBoolFlags, flagName) {
			// Unknown: it may take the next argument, which would then be
			// misread as the package and leave the real one undeclared.
			return goInvocation{}, false, fmt.Errorf("go flag %s is unknown to testinputs; add it to goValueFlags or goBoolFlags", arg)
		}
		if !hasValue && slices.Contains(goValueFlags, flagName) {
			if i+1 >= len(args) {
				return goInvocation{}, false, fmt.Errorf("flag %s has no value", arg)
			}
			i++
			value = args[i]
		}
		switch {
		case flagName == "-C":
			if !filepath.IsAbs(value) {
				value = filepath.Join(invocation.dir, value)
			}
			invocation.dir = value
		case slices.Contains(goListFlags, flagName):
			invocation.listFlags = append(invocation.listFlags, flagName+"="+value)
		}
	}
	if len(invocation.patterns) == 0 {
		invocation.patterns = []string{"."}
	}
	return invocation, true, nil
}

// goPackages declares the repository packages a go command loads.
func (d *declarer) goPackages(args []string) error {
	invocation, ok, err := parseGo(d.base, args)
	if !ok || err != nil {
		return err
	}
	dir, subcommand, listFlags, patterns := invocation.dir, invocation.subcommand, invocation.listFlags, invocation.patterns
	if !d.loadsRepository(dir, patterns) {
		return nil
	}
	key := strings.Join(append(append([]string{dir, subcommand}, listFlags...), patterns...), "\x00")
	declared.Lock()
	list := declared.memo[key]
	if list == nil {
		list = &memo{}
		declared.memo[key] = list
	}
	declared.Unlock()
	list.once.Do(func() { list.entries, list.err = d.listPackages(dir, subcommand == "test", listFlags, patterns) })
	d.entries = append(d.entries, list.entries...)
	return list.err
}

// loadsRepository reports whether a go command in dir over patterns can load
// a repository package: dir or a pattern lies in the repository, or the
// module dir belongs to replaces a module with a directory.
func (d *declarer) loadsRepository(dir string, patterns []string) bool {
	if _, ok := d.inside(dir); ok {
		return true
	}
	for _, pattern := range patterns {
		if filepath.IsAbs(pattern) || strings.HasPrefix(pattern, ".") {
			if _, ok := d.inside(filepath.Join(dir, pattern)); ok {
				return true
			}
		}
	}
	for current := dir; ; current = filepath.Dir(current) {
		if mod, err := os.ReadFile(filepath.Join(current, "go.mod")); err == nil {
			return bytes.Contains(mod, []byte("=>"))
		}
		if filepath.Dir(current) == current {
			return false
		}
	}
}

type listedPackage struct {
	Dir        string
	Standard   bool
	EmbedFiles []string
	Module     *struct{ GoMod string }
}

// listPackages declares, for every repository package go list loads: the
// package directory, whose listing covers each source file's size and
// modification time and any file added beside them; each embedded file and
// its directory; and the module's go.mod and go.sum.
func (d *declarer) listPackages(dir string, test bool, flags, patterns []string) ([]string, error) {
	args := []string{"list", "-e", "-deps", "-json=Dir,Standard,EmbedFiles,Module"}
	if test {
		args = append(args, "-test")
	}
	args = append(append(append(args, flags...), "--"), patterns...)
	command := exec.Command("go", args...)
	command.Dir = dir
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v\n%s", err, stderr.Bytes())
	}
	var entries []string
	add := func(op, name string) {
		if path, ok := d.inside(name); ok {
			entries = append(entries, op+" "+path+"\n")
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	for {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if pkg.Standard || pkg.Dir == "" {
			continue
		}
		add("open", pkg.Dir)
		for _, file := range pkg.EmbedFiles {
			add("open", filepath.Join(pkg.Dir, file))
			add("open", filepath.Dir(filepath.Join(pkg.Dir, file)))
		}
		if pkg.Module != nil && pkg.Module.GoMod != "" {
			add("open", pkg.Module.GoMod)
			add("open", filepath.Join(filepath.Dir(pkg.Module.GoMod), "go.sum"))
		}
	}
	return entries, nil
}
