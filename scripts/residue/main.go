// Command residue runs the rules of the tracked tree (internal/residue) at
// the repository root: what a document, a list, a spelling or a file's
// place must be. Run it as go run ./scripts/residue [-fix] in the
// repository. It is small, so go run's own check is cheap: it finds the
// sources scripts/residue/check builds from, builds that once per state of
// them into bin/, and runs it on the repository this file belongs to. It
// refuses to run from a directory outside that repository.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"ergo.local/prototype/internal/residue/source"
)

func main() {
	root, err := ownRoot()
	if err != nil {
		fail(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fail(err)
	}
	if err := source.Inside(cwd, root); err != nil {
		fail(err)
	}
	bin, err := built(root)
	if err != nil {
		fail(err)
	}
	args := append([]string{bin, "-root", root}, os.Args[1:]...)
	fail(syscall.Exec(bin, args, os.Environ()))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "residue:", err)
	os.Exit(2)
}

// ownRoot is the repository this file was built from: go run compiles it
// in place, so its path names the checkout.
func ownRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(file) {
		return "", fmt.Errorf("cannot tell which repository this command belongs to (%q); run it with go run ./scripts/residue, without -trimpath", file)
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file))), nil
}

// built is the path of scripts/residue/check built from its sources as
// they are now: bin/residue-DIGEST, built when missing. Builds of earlier
// states are removed.
func built(root string) (string, error) {
	cacheFile := filepath.Join(root, "bin", "residue.sources")
	cache := source.Load(cacheFile)
	c, err := cache.Closure(root, "scripts/residue/check")
	if err != nil {
		return "", err
	}
	if err := cache.Save(cacheFile); err != nil {
		return "", err
	}
	bin := filepath.Join(root, "bin", "residue-"+c.Digest[:16])
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	tmp := fmt.Sprintf("%s.%d", bin, os.Getpid())
	build := exec.Command("go", "build", "-o", tmp, "./scripts/residue/check")
	build.Dir, build.Stdout, build.Stderr = root, os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("go build ./scripts/residue/check: %v", err)
	}
	if err := os.Rename(tmp, bin); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(root, "bin", "residue-*"))
	for _, o := range old {
		if o != bin && !strings.Contains(filepath.Base(o), ".") {
			os.Remove(o)
		}
	}
	return bin, nil
}
