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
// repository can load. It does not model module resolution: Bun reports the
// modules its bundler selects (`bun build --metafile`, run from the command's
// directory for the runtime's target, with the default conditions), and
// around each one the declaration over-approximates by structure, so that a
// file Bun would pick instead also changes the key:
//
//   - a module inside node_modules is covered by that whole tree;
//   - for every other module, its directory as a listing, so that adding any
//     sibling (bridge.ts beside bridge.js) changes the key; and from that
//     directory up to the repository root, the node_modules directory (its
//     whole tree when present), package.json, and tsconfig.json and
//     jsconfig.json with the configurations they extend by relative path,
//     each present or absent.
//
// When Bun cannot report the graph, declaring fails and so does the test:
// keying less than the run reads would replay a stale pass. What remains
// outside the key: specifiers computed at run time (import(variable)), a
// tsconfig paths fallback directory Bun did not pick, node_modules above the
// repository root, which cmd/go never rechecks, and a file added directly to
// a directory that also holds what Git ignores (see tree).
func (d *declarer) script(path string) error {
	if !slices.Contains(scriptExtensions, filepath.Ext(path)) || d.scripts[path] {
		return nil
	}
	d.scripts[path] = true
	if inModules(d.root, path) {
		return nil // an installed package, declared whole by Run
	}
	target := d.target
	if target == "" {
		target = "bun"
	}
	key := strings.Join(append([]string{"script", d.bun, d.base, target, path}, d.options...), "\x00")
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

// module declares one module of a script's graph and the context around it.
func (d *declarer) module(path string) error {
	inside, ok := d.inside(path)
	if !ok {
		return nil
	}
	d.entries = append(d.entries, "open "+inside+"\n")
	if inModules(d.root, inside) {
		return nil // within a node_modules tree, declared as a whole
	}
	d.listing(filepath.Dir(inside))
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

// listing declares a directory's entries without its subtrees: the directory
// itself, so that any entry added, removed or changed beside the files in it
// changes the key; or, where it also holds what Git ignores, each file Git
// tracks there (see tree for why).
func (d *declarer) listing(dir string) {
	if view := d.repository(); view != nil {
		if node := view.dirs[dir]; node != nil && node.mixed {
			for _, child := range node.children {
				if view.tracked[child] && view.dirs[child] == nil {
					d.entries = append(d.entries, "open "+child+"\n")
				}
			}
			return
		}
	}
	d.entries = append(d.entries, "open "+dir+"\n")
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

// extendsPaths matches a tsconfig "extends", a string or an array of
// strings; stringLiterals matches each JSON string in it, escapes included.
var extendsPaths = regexp.MustCompile(`"extends"\s*:\s*(\[[^\]]*\]|"(?:[^"\\]|\\.)*")`)
var stringLiterals = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// config declares a tsconfig or jsconfig, present or absent, and the
// configurations it extends by relative path, transitively, each literal
// decoded as JSON. An extends by package name resolves in a node_modules
// tree that module declares. The match is textual, so an extends in a
// comment is declared too: more, never less.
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
		for _, literal := range stringLiterals.FindAll(match[1], -1) {
			var target string
			if err := json.Unmarshal(literal, &target); err != nil {
				return fmt.Errorf("%s: extends %s: %v", inside, literal, err)
			}
			if !strings.HasPrefix(target, "./") && !strings.HasPrefix(target, "../") {
				continue
			}
			name := filepath.Join(filepath.Dir(inside), filepath.FromSlash(target))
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
