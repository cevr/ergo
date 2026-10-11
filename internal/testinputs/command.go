package testinputs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
//   - the relative imports of each JavaScript or TypeScript file so declared,
//     transitively, and every package.json from its directory up to the
//     repository root;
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
	goLists map[string]*goList
	ignored *ignoredPaths
}

// ignoredPaths are the repository paths Git ignores, listed once per run.
type ignoredPaths struct {
	once  sync.Once
	paths map[string]bool
}

type goList struct {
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
	declared.goLists = map[string]*goList{}
	declared.ignored = &ignoredPaths{}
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
	ignored *ignoredPaths
}

// newDeclarer reports false when there is nothing to declare: cmd/go is not
// caching this run, or the declaration cannot be made, which fails the test.
// Failures use t.Error rather than t.Fatal, so a command may be built on a
// goroutine other than the test's.
func newDeclarer(t testing.TB, dir string) (*declarer, bool) {
	t.Helper()
	declared.Lock()
	root, ignored := declared.root, declared.ignored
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
	return &declarer{root: root, base: base, scripts: map[string]bool{}, ignored: ignored}, true
}

func declareCommand(t testing.TB, dir, name string, args []string) {
	t.Helper()
	declarer, ok := newDeclarer(t, dir)
	if !ok {
		return
	}
	if strings.ContainsRune(name, filepath.Separator) {
		if err := declarer.path(name, false); err != nil {
			t.Errorf("testinputs: declare %s: %v", name, err)
		}
	}
	for _, arg := range args {
		if err := declarer.argument(arg); err != nil {
			t.Errorf("testinputs: declare %s: %v", arg, err)
		}
	}
	if filepath.Base(name) == "bun" {
		declarer.bunConfiguration()
	}
	if filepath.Base(name) == "go" {
		if err := declarer.goPackages(args); err != nil {
			t.Errorf("testinputs: declare the packages of go %s: %v", strings.Join(args, " "), err)
		}
	}
	declarer.commit()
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

// path declares name when it lies in the repository. A missing path is
// declared absent when explicit or when it looks like a path rather than a
// word such as a subcommand.
func (d *declarer) path(name string, explicit bool) error {
	path, ok := d.inside(name)
	if !ok {
		return nil
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if explicit || strings.ContainsRune(name, filepath.Separator) || filepath.Ext(name) != "" {
			d.entries = append(d.entries, "stat "+path+"\n")
		}
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return d.tree(path)
	}
	d.entries = append(d.entries, "open "+path+"\n")
	return d.script(path)
}

// tree declares a repository directory argument: what Git tracks or would
// track beneath it, the gate's view of a repository tree. A directory gets a
// listing entry, which covers each child's size and modification time and
// any child added. A directory holding something Git ignores, such as bin/
// or node_modules/ that another gate step rewrites while the tests run, or
// .git, gets an entry for each child file it does not ignore instead: its
// listing, and even its own modification time, change whenever a step or a
// concurrent test adds or removes a scratch entry there, so neither could
// ever be replayed. A file added directly to such a directory is therefore
// not an input. Ignored paths and .git are never entered. Links are
// followed, each resolved directory listed once.
func (d *declarer) tree(dir string) error {
	ignored := d.ignoredPaths()
	visited := map[string]bool{}
	var walk func(name string) error
	walk = func(name string) error {
		resolved, err := filepath.EvalSymlinks(name)
		if err != nil || visited[resolved] {
			return nil
		}
		visited[resolved] = true
		children, err := os.ReadDir(name)
		if err != nil {
			return err
		}
		var files, dirs []string
		mixed := false
		for _, child := range children {
			path := filepath.Join(name, child.Name())
			if child.Name() == ".git" || ignored[path] {
				mixed = true
				continue
			}
			info, err := os.Stat(path)
			if err != nil {
				continue // a dangling link
			}
			if info.IsDir() {
				dirs = append(dirs, path)
			} else {
				files = append(files, path)
			}
		}
		if mixed {
			for _, file := range files {
				d.entries = append(d.entries, "open "+file+"\n")
			}
		} else {
			d.entries = append(d.entries, "open "+name+"\n")
		}
		for _, child := range dirs {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(dir)
}

// ignoredPaths returns the absolute repository paths Git ignores, whole
// ignored directories collapsed, or none when Git cannot say.
func (d *declarer) ignoredPaths() map[string]bool {
	if d.ignored == nil {
		return nil
	}
	ignored := d.ignored
	ignored.once.Do(func() {
		ignored.paths = map[string]bool{}
		command := exec.Command("git", "-C", d.root, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
		output, err := command.Output()
		if err != nil {
			return // not a Git checkout: nothing is ignored
		}
		for _, name := range strings.Split(string(output), "\x00") {
			if name != "" {
				ignored.paths[filepath.Join(d.root, filepath.FromSlash(strings.TrimSuffix(name, "/")))] = true
			}
		}
	})
	return ignored.paths
}

var scriptExtensions = []string{".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".jsx", ".tsx"}

// relativeImport matches the relative specifiers of static and dynamic
// imports, re-exports and require calls.
var relativeImport = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["'](\.\.?/[^"'\n]+)["']`)

// script declares the relative imports of a JavaScript or TypeScript file,
// transitively. A specifier that names no file as written declares its
// directory, which holds every file resolution could pick.
func (d *declarer) script(path string) error {
	if !slices.Contains(scriptExtensions, filepath.Ext(path)) || d.scripts[path] {
		return nil
	}
	d.scripts[path] = true
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// The nearest package.json decides how Node and Bun load the file (its
	// module type, imports map and exports), so each one up to the
	// repository root, present or not, is an input.
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if _, ok := d.inside(dir); !ok {
			break
		}
		d.entries = append(d.entries, "open "+filepath.Join(dir, "package.json")+"\n")
		if dir == d.root {
			break
		}
	}
	for _, match := range relativeImport.FindAllSubmatch(source, -1) {
		target := filepath.Join(filepath.Dir(path), string(match[1]))
		if _, ok := d.inside(target); !ok {
			continue
		}
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			if err := d.path(target, true); err != nil {
				return err
			}
			continue
		}
		if directory, ok := d.inside(filepath.Dir(target)); ok {
			d.entries = append(d.entries, "open "+directory+"\n")
		}
	}
	return nil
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
var goValueFlags = []string{"-C", "-asmflags", "-bench", "-benchtime", "-count", "-covermode", "-coverpkg", "-coverprofile", "-cpu", "-exec", "-f", "-gcflags", "-ldflags", "-mod", "-modfile", "-o", "-overlay", "-p", "-parallel", "-pkgdir", "-run", "-skip", "-tags", "-timeout", "-toolexec"}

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
	list := declared.goLists[key]
	if list == nil {
		list = &goList{}
		declared.goLists[key] = list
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
