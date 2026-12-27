// Command changed exits 0 iff the git diff between -base and -head in -dir
// intersects the computed input closure of a land.sh derived regeneration
// target (bodies, stdsnap, dodfloor) or of the linked compiler (linked).
//
// It computes Go package closures with the same go list -deps format as
// internal/linked/stamp.go (GOOS=linux GOARCH=amd64 CGO_ENABLED=1) so no
// Go package path list is duplicated in shell prose, and the linked target
// asks that generator for its own input list (linked.GeneratorInputs).
// Where a closure holds a linked Go package (internal/linked/<name>), the
// Ergo packages it is made from are inputs too, read from their import lines
// (linkedErgoMatch): the checked-in Go may not be made again yet.
//
// Exit codes:
//
//	0: at least one changed file intersects the target's closure (matched
//	   paths are printed, one per line)
//	1: no changed file intersects the target's closure
//	2: invalid arguments or git/go failure
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/linked"
)

// listFormat matches internal/linked/stamp.go's generatorInputs format.
const listFormat = `{{if not .Standard}}{{.Dir}}{{range .GoFiles}} {{.}}{{end}}{{range .CgoFiles}} {{.}}{{end}}{{range .SFiles}} {{.}}{{end}}{{range .EmbedFiles}} {{.}}{{end}}{{end}}`

type targetSpec struct {
	pkgs  []string
	extra func(rel string) bool
	// match, when set, is the target's whole match of a changed path: a
	// generator whose inputs are not its Go package closure computes them
	// itself rather than listing them here.
	match func(dir string) (func(rel string) bool, error)
}

var targets = map[string]targetSpec{
	"bodies": {
		pkgs: []string{
			"./scripts/exportgen",
			"./internal/stage0/check",
			"./internal/stage0/syntax",
			"./internal/stage0/check/snapshot",
			"./runtime/v1",
		},
		extra: func(rel string) bool {
			return rel == "go.mod" ||
				rel == "runtime/v1/files_gen.go" ||
				(strings.HasPrefix(rel, "std/") && strings.HasSuffix(rel, ".ergo"))
		},
	},
	"stdsnap": {
		pkgs: []string{
			"./scripts/stdlaws",
			"./internal/stage0front",
		},
		extra: func(rel string) bool {
			return rel == "go.mod" ||
				strings.HasPrefix(rel, "std/") ||
				rel == "internal/stage0front/stdsnap/std.snap" ||
				rel == "internal/stage0front/stdsnap_gen.go"
		},
	},
	"dodfloor": {
		pkgs: []string{
			"./scripts/dodfloor",
		},
		extra: func(rel string) bool {
			return rel == "go.mod" ||
				(strings.HasPrefix(rel, "compiler/") && strings.HasSuffix(rel, ".ergo"))
		},
	},
	"linked": {match: linkedMatch},
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("changed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	base := fs.String("base", "", "base commit or ref to diff against (required)")
	head := fs.String("head", "HEAD", "head commit or ref to diff")
	dir := fs.String("dir", ".", "repository root directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *base == "" || fs.NArg() != 1 {
		fmt.Fprintln(stderr, "usage: changed -base REF [-head REF] [-dir DIR] <bodies|stdsnap|dodfloor|linked>")
		return 2
	}
	name := fs.Arg(0)
	spec, ok := targets[name]
	if !ok {
		fmt.Fprintf(stderr, "changed: unknown target %q (want bodies, stdsnap, dodfloor, or linked)\n", name)
		return 2
	}
	diffFiles, err := gitDiffNames(*dir, *base, *head)
	if err != nil {
		fmt.Fprintf(stderr, "changed: %v\n", err)
		return 2
	}
	if len(diffFiles) == 0 {
		return 1
	}
	var matched []string
	if spec.match != nil {
		match, err := spec.match(*dir)
		if err != nil {
			fmt.Fprintf(stderr, "changed: %v\n", err)
			return 2
		}
		for _, rel := range diffFiles {
			if match(rel) {
				matched = append(matched, rel)
			}
		}
	} else {
		files, dirs, err := goListClosure(*dir, spec.pkgs)
		if err != nil {
			fmt.Fprintf(stderr, "changed: %v\n", err)
			return 2
		}
		ergo, err := linkedErgoMatch(*dir, dirs)
		if err != nil {
			fmt.Fprintf(stderr, "changed: %v\n", err)
			return 2
		}
		matched = matchesClosure(diffFiles, files, dirs, func(rel string) bool { return spec.extra(rel) || ergo(rel) })
	}
	if len(matched) == 0 {
		return 1
	}
	for _, m := range matched {
		fmt.Fprintln(stdout, m)
	}
	return 0
}

func gitDiffNames(dir, base, head string) ([]string, error) {
	// --no-optional-locks: a read-only diff must never refresh the index of
	// the tree it reads (internal/residue GitCallsTakeNoOptionalLocks).
	cmd := exec.Command("git", "--no-optional-locks", "-C", dir, "diff", "--name-only", base, head, "--")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff %s..%s: %v: %s", base, head, err, strings.TrimSpace(stderr.String()))
	}
	var names []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			names = append(names, filepath.ToSlash(line))
		}
	}
	return names, sc.Err()
}

func goListClosure(dir string, pkgs []string) (map[string]bool, map[string]bool, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, err
	}
	if realDir, err := filepath.EvalSymlinks(absDir); err == nil {
		absDir = realDir
	}
	cmdArgs := append([]string{"list", "-e", "-deps", "-f", listFormat}, pkgs...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Dir = absDir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, nil, fmt.Errorf("go list -deps %v: %v: %s", pkgs, err, strings.TrimSpace(stderr.String()))
	}
	files := make(map[string]bool)
	dirs := make(map[string]bool)
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		relDir, err := filepath.Rel(absDir, fields[0])
		if err != nil {
			continue
		}
		relDir = filepath.ToSlash(relDir)
		if strings.HasPrefix(relDir, "..") {
			continue
		}
		dirs[relDir] = true
		for _, f := range fields[1:] {
			files[path.Join(relDir, filepath.ToSlash(f))] = true
		}
	}
	return files, dirs, sc.Err()
}

// linkedMatch is the input match of `go run ./scripts/linked`: the
// generator's own input list (linked.GeneratorInputs: the go list -deps
// closure of internal/linked, go.mod, and every file under each linked Ergo
// module, compiler/ with its C sources among them), the closure's package
// directories (a new .go or .s file there is an input too) and every path
// under a linked Ergo module, which the generator walks whole, so a new .ergo
// or C source is an input too. No path list is copied here.
func linkedMatch(dir string) (func(rel string) bool, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	files, dirs, err := goListClosure(root, []string{linked.Module + "/internal/linked"})
	if err != nil {
		return nil, err
	}
	inputs, err := linked.GeneratorInputs(root)
	if err != nil {
		return nil, fmt.Errorf("linked.GeneratorInputs: %w", err)
	}
	for _, f := range inputs {
		rel, err := filepath.Rel(root, f)
		if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			return nil, fmt.Errorf("linked input %s is outside %s", f, root)
		}
		files[filepath.ToSlash(rel)] = true
	}
	ergo := make([]string, 0, len(linked.Packages))
	for _, p := range linked.Packages {
		if d := p.ModuleDir(); !slices.Contains(ergo, d) {
			ergo = append(ergo, d)
		}
	}
	return func(rel string) bool {
		if files[rel] {
			return true
		}
		if dirs[path.Dir(rel)] && (strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, ".s")) {
			return true
		}
		for _, d := range ergo {
			if rel == d || strings.HasPrefix(rel, d+"/") {
				return true
			}
		}
		return false
	}, nil
}

// linkedErgoMatch matches the Ergo sources of the linked Go packages among
// goDirs, a target's Go closure: for each row of linked.Packages whose folder
// the closure holds, the sources of its exported package and of every package
// of its module that one reaches by import, and the module's ergo.mod. The
// packages are read from the tree at dir, so no list of them is kept here.
func linkedErgoMatch(dir string, goDirs map[string]bool) (func(rel string) bool, error) {
	packages := map[string]bool{}
	mods := map[string]bool{}
	for _, p := range linked.Packages {
		if !goDirs[p.Dir()] {
			continue
		}
		mods[path.Join(p.ModuleDir(), "ergo.mod")] = true
		if err := addErgoClosure(dir, p, packages); err != nil {
			return nil, fmt.Errorf("the Ergo packages of %s: %w", p.Dir(), err)
		}
	}
	return func(rel string) bool {
		return mods[rel] || (packages[path.Dir(rel)] && linkedSource(path.Base(rel)))
	}, nil
}

// linkedSource reports whether the linked generator reads the file name of a
// package folder: an Ergo source that is not the test build's, or a C source
// or header the package may embed.
func linkedSource(name string) bool {
	switch path.Ext(name) {
	case ".ergo":
		return !strings.HasSuffix(name, "_test.ergo")
	case ".c", ".h":
		return true
	}
	return false
}

// addErgoClosure adds to packages the folders, from the repository root dir,
// of p's exported package and of the packages of its module it reaches. An
// import of std is no folder of the module and ends there (the targets take
// std/ whole); one that names no folder of either is an error.
func addErgoClosure(dir string, p linked.Package, packages map[string]bool) error {
	module, err := ergoModuleName(filepath.Join(dir, filepath.FromSlash(p.ModuleDir()), "ergo.mod"))
	if err != nil {
		return err
	}
	queue := []string{path.Join(p.ModuleDir(), p.Exports)}
	for len(queue) > 0 {
		pkg := queue[0]
		queue = queue[1:]
		if packages[pkg] {
			continue
		}
		packages[pkg] = true
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(pkg)))
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || path.Ext(e.Name()) != ".ergo" || !linkedSource(e.Name()) {
				continue
			}
			file := path.Join(pkg, e.Name())
			text, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file)))
			if err != nil {
				return err
			}
			imports, err := ergoImports(string(text))
			if err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
			for _, imp := range imports {
				folder := path.Join("std", imp)
				inModule := imp == module || strings.HasPrefix(imp, module+"/")
				if inModule {
					folder = path.Join(p.ModuleDir(), strings.TrimPrefix(imp, module))
				}
				if info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(folder))); err != nil || !info.IsDir() {
					return fmt.Errorf("%s: import %s names no folder (%s)", file, imp, folder)
				}
				if inModule {
					queue = append(queue, folder)
				}
			}
		}
	}
	return nil
}

// ergoModuleName is the module an ergo.mod names.
func ergoModuleName(file string) (string, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(text)) {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" {
			return f[1], nil
		}
	}
	return "", fmt.Errorf("%s names no module", file)
}

// ergoImports is the Ergo import paths of a source: its lines
// `import [alias] path`, which come before every other declaration
// (docs/spec/grammar.md, Declarations 1). It reads the lines and not the
// syntax tree, because the parser this binary links may be older than the
// source. A Go import (`import go`) names no Ergo package: the linked Go
// imports it, so go list has it.
func ergoImports(text string) ([]string, error) {
	var out []string
	for {
		text = strings.TrimLeft(text, " \t\r\n;")
		if strings.HasPrefix(text, "//") {
			_, text, _ = strings.Cut(text, "\n")
			continue
		}
		if strings.HasPrefix(text, "/*") {
			_, text, _ = strings.Cut(text, "*/")
			continue
		}
		end := len(text)
		for _, stop := range []string{"\n", ";", "//", "/*"} {
			if i := strings.Index(text[:end], stop); i >= 0 {
				end = i
			}
		}
		f := strings.Fields(text[:end])
		text = text[end:]
		switch {
		case len(f) == 0 || f[0] != "import":
			return out, nil
		case len(f) > 2 && f[1] == "go":
		case len(f) == 2 || len(f) == 3:
			out = append(out, f[len(f)-1])
		default:
			return nil, fmt.Errorf("cannot read the import line %q", strings.Join(f, " "))
		}
	}
}

func matchesClosure(changed []string, files, dirs map[string]bool, extra func(string) bool) []string {
	var matched []string
	for _, rel := range changed {
		if (extra != nil && extra(rel)) ||
			files[rel] ||
			(dirs[path.Dir(rel)] && (strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, ".s"))) {
			matched = append(matched, rel)
		}
	}
	slices.Sort(matched)
	return matched
}
