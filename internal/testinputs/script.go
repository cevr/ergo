package testinputs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var scriptExtensions = []string{".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".jsx", ".tsx"}

// script declares what running a JavaScript or TypeScript file in the
// repository loads. Bun reports the module graph rather than a resolver
// written here: `bun build --metafile`, run from the command's directory for
// the runner's target, lists every module the file resolves to, following
// nested node_modules, tsconfig paths, extensionless and index specifiers and
// package exports exactly as the runtime does. Every listed module, and every
// module an import names even when the bundler drops it, is declared.
//
// Around each module outside a node_modules tree, the resolution context is
// declared too, present or absent, up to the repository root: the
// node_modules directory (its whole tree when present), package.json,
// tsconfig.json and jsconfig.json, and the configurations a tsconfig or
// jsconfig extends by relative path. A file added there later, such as a
// node_modules/effect that would shadow the root one, changes the key.
//
// When Bun cannot report the graph, declaring fails and so does the test:
// keying less than the run reads would replay a stale pass. Specifiers
// computed at run time (import(variable)) are not in any static graph, and
// node_modules above the repository root are never rechecked by cmd/go.
func (d *declarer) script(path string) error {
	if !slices.Contains(scriptExtensions, filepath.Ext(path)) || d.scripts[path] {
		return nil
	}
	d.scripts[path] = true
	target := d.target
	if target == "" {
		target = "bun"
	}
	key := strings.Join([]string{"script", d.base, target, path}, "\x00")
	declared.Lock()
	graph := declared.memo[key]
	if graph == nil {
		graph = &memo{}
		declared.memo[key] = graph
	}
	declared.Unlock()
	graph.once.Do(func() { graph.entries, graph.err = d.moduleGraph(path, target) })
	if graph.err != nil {
		return graph.err
	}
	for _, module := range graph.entries {
		if err := d.module(module); err != nil {
			return err
		}
	}
	return nil
}

// metafile is the part of Bun's build metafile that names modules.
type metafile struct {
	Inputs map[string]struct {
		Imports []struct {
			Path     string
			External bool
		}
	}
}

// moduleGraph returns the absolute paths of the modules running path loads,
// as Bun's bundler resolves them from the command's directory.
func (d *declarer) moduleGraph(path, target string) ([]string, error) {
	bun := d.bun
	if bun == "" {
		var err error
		if bun, err = exec.LookPath("bun"); err != nil {
			return nil, fmt.Errorf("bun reports the module graph of %s, but bun is unavailable: %v", path, err)
		}
	}
	out, err := os.MkdirTemp("", "testinputs-graph-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(out)
	command := exec.Command(bun, "build", path, "--target="+target, "--outdir="+filepath.Join(out, "bundle"), "--metafile="+filepath.Join(out, "meta.json"))
	command.Dir = d.base
	var output bytes.Buffer
	command.Stdout, command.Stderr = &output, &output
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("bun build %s: %v\n%s", path, err, output.Bytes())
	}
	data, err := os.ReadFile(filepath.Join(out, "meta.json"))
	if err != nil {
		return nil, err
	}
	var meta metafile
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("bun build metafile: %v", err)
	}
	seen := map[string]bool{}
	var modules []string
	add := func(name string) {
		if name == "" {
			return
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(d.base, name)
		}
		if !seen[name] {
			seen[name] = true
			modules = append(modules, name)
		}
	}
	for input, entry := range meta.Inputs {
		add(input)
		for _, imported := range entry.Imports {
			if !imported.External {
				add(imported.Path)
			}
		}
	}
	if !seen[path] {
		return nil, fmt.Errorf("bun build metafile for %s does not list it", path)
	}
	slices.Sort(modules)
	return modules, nil
}

// module declares one module of a script's graph and the context its
// resolution consulted.
func (d *declarer) module(path string) error {
	inside, ok := d.inside(path)
	if !ok {
		return nil
	}
	d.entries = append(d.entries, "open "+inside+"\n")
	if inModules(d.root, inside) {
		return nil // within a node_modules tree, declared as a whole
	}
	for dir := filepath.Dir(inside); ; dir = filepath.Dir(dir) {
		if _, ok := d.inside(dir); !ok {
			break
		}
		if err := d.path(filepath.Join(dir, "node_modules"), true); err != nil {
			return err
		}
		d.entries = append(d.entries, "open "+filepath.Join(dir, "package.json")+"\n")
		for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
			if err := d.config(filepath.Join(dir, name), map[string]bool{}); err != nil {
				return err
			}
		}
		if dir == d.root {
			break
		}
	}
	return nil
}

// inModules reports whether path lies inside a node_modules directory below
// root.
func inModules(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	elements := strings.Split(filepath.ToSlash(rel), "/")
	return slices.Contains(elements[:len(elements)-1], "node_modules")
}

// extendsPaths matches the relative targets of a tsconfig "extends", a string
// or an array of strings.
var extendsPaths = regexp.MustCompile(`"extends"\s*:\s*(\[[^\]]*\]|"[^"]*")`)
var quoted = regexp.MustCompile(`"(\.\.?/[^"]+)"`)

// config declares a tsconfig or jsconfig, present or absent, and the
// configurations it extends by relative path, transitively. An extends by
// package name resolves in a node_modules tree that module declares.
func (d *declarer) config(path string, visited map[string]bool) error {
	inside, ok := d.inside(path)
	if !ok || visited[inside] {
		return nil
	}
	visited[inside] = true
	d.entries = append(d.entries, "open "+inside+"\n")
	source, err := os.ReadFile(inside)
	if err != nil {
		return nil // absent: the open entry keys its appearance
	}
	for _, match := range extendsPaths.FindAllSubmatch(source, -1) {
		for _, target := range quoted.FindAllSubmatch(match[1], -1) {
			name := filepath.Join(filepath.Dir(inside), string(target[1]))
			if filepath.Ext(name) != ".json" {
				if err := d.config(name+".json", visited); err != nil {
					return err
				}
			}
			if err := d.config(name, visited); err != nil {
				return err
			}
		}
	}
	return nil
}
