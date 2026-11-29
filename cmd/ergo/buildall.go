package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ergo.local/prototype/internal/gobind"
	"ergo.local/prototype/internal/sketch/build"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
)

// buildAll is `ergo build DIR/...`, which `ergo build` with no PATH is in a
// workspace (docs/specs/workspace.md, Discovery 5): every main package of
// the selection (buildPlan) is built. One main package is built as `ergo
// build` of it builds it, to dist/NAME or -o. Several are kept in the store
// (storeImage), each printed as "PATH HANDLE IMAGE": its import path, the
// image's handle and its file; -o, which names one file, is refused. A
// package that does not build does not stop the later ones; the run exits
// 1 when one failed.
func buildAll(opts fileOptions) error {
	if opts.lib || opts.emitted || opts.goText != "" || opts.phone != (gobind.Platform{}) {
		return invalidInvocation(fmt.Errorf("--lib, --emitted, -go-text and a phone --platform take one package, not %s", opts.file))
	}
	plan, err := buildPlan(opts.file)
	if err != nil {
		return invalidInvocation(err)
	}
	dir := filepath.Dir(filepath.Clean(opts.file))
	switch {
	case len(plan) == 0:
		return invalidInvocation(fmt.Errorf("%s: no main package below this directory, so ergo build has no entry point", dir))
	case len(plan) > 1 && opts.output != "":
		return invalidInvocation(fmt.Errorf("-o names one file, and %s holds %d main packages: name one, ergo build PKG -o FILE", dir, len(plan)))
	}
	var root string
	if len(plan) > 1 {
		if root, err = build.DefaultRoot(); err != nil {
			return err
		}
	}
	failed := false
	for _, pkg := range plan {
		one := opts
		one.file = pkg.Dir
		if opts.release {
			if one.profile, err = releaseProfile(one.file); err != nil {
				return err
			}
		}
		if len(plan) == 1 {
			output, err := buildSource(one, outputPath)
			if err != nil {
				return err
			}
			fmt.Println(output)
			return nil
		}
		handle, image, err := storeImage(root, pkg.Dir)
		if err == nil {
			_, err = buildSource(one, func(string, string) string { return image })
		}
		if stop, fail := packageOutcome(pkg.Path, err); stop != nil {
			return stop
		} else if fail {
			failed = true
			continue
		}
		fmt.Printf("%s %s %s\n", pkg.Path, handle, image)
	}
	if failed {
		return exitStatusError{code: 1, handled: true}
	}
	return nil
}

// buildPlan is what `ergo build DIR/...` builds: the packages
// sketchfront.DiscoverPackages selects at DIR (every member's at a
// workspace root) that declare a func main, in selection order. A file
// that does not parse keeps its package in: its build reports it.
func buildPlan(pattern string) ([]sketchfront.PackageTarget, error) {
	packages, err := sketchfront.DiscoverPackages(filepath.Dir(filepath.Clean(pattern)))
	if err != nil {
		return nil, err
	}
	var out []sketchfront.PackageTarget
	for _, pkg := range packages {
		entries, err := os.ReadDir(pkg.Dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name := e.Name()
			if !e.Type().IsRegular() || filepath.Ext(name) != sourceExtension || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			text, err := os.ReadFile(filepath.Join(pkg.Dir, name))
			if err != nil {
				return nil, err
			}
			if declaresMain(string(text)) {
				out = append(out, pkg)
				break
			}
		}
	}
	return out, nil
}

// declaresMain reports whether src declares a top-level func main, or
// does not parse.
func declaresMain(src string) bool {
	f, err := syntax.Parse(src)
	if err != nil {
		return true
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*syntax.FuncDecl); ok && fn.Recv == nil && fn.Name != nil && fn.Name.Name == "main" {
			return true
		}
	}
	return false
}

// storeImage is where a workspace build keeps the image of the package in
// dir: results/images/HANDLE/NAME under the store root, HANDLE the hash of
// the package's folder, so a build of the package replaces its image and
// two checkouts never share one. The store's verdict kind bounds it.
func storeImage(root, dir string) (handle, image string, err error) {
	sum := sha256.Sum256([]byte(dir))
	handle = hex.EncodeToString(sum[:8])
	folder := filepath.Join(root, "results", "images", handle)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", "", err
	}
	return handle, filepath.Join(folder, filepath.Base(dir)), nil
}
