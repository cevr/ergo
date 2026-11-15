package toolchain

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ergo.local/prototype/toolchain/base"
)

// The base image's linker is the third artifact of the toolchain cache
// (test-speed plan §3.6, design B1; FT11b). ergo applies the patch that
// toolchain/base/lock ports to the Go release a build runs, to that
// release's own source, and builds cmd/link once:
//
//	<cache>/toolchain/<release>.<goos>-<goarch>/baselink-<key>/link
//
// key digests the patch and the release's GOROOT. The patched linker links
// as the stock one does unless it is given -ergotable (link a base image
// and write its table) or -ergouser (link a program's own packages against
// a base image); the build's static link stays the stock linker of the
// release (internal/sketch/build, direct.go), the reference and the path
// of every release build.

// baseLinkSchema versions the artifact's key.
const baseLinkSchema = "ergo-base-link-1"

// BaseLinker returns the path of the patched linker for the release at
// c.Source and the function that builds it there when the cache does not
// hold it yet: a build calls it only when it links against a base image.
// A release that toolchain/base/lock does not port has none: the error
// says so, and the build links in full.
func BaseLinker(c PatchConfig) (string, func() error, error) {
	source, err := filepath.Abs(c.Source)
	if err != nil {
		return "", nil, err
	}
	data, err := os.ReadFile(filepath.Join(source, "VERSION"))
	if err != nil {
		return "", nil, fmt.Errorf("the Go at %s has no VERSION file: %w", source, err)
	}
	release, _, _ := strings.Cut(string(data), "\n")
	release = strings.TrimSpace(release)
	var lockFS fs.FS = base.Files
	if c.lock != nil {
		lockFS = c.lock
	}
	port, err := portOfLock(lockFS, release, "toolchain/base/lock", "the base image's linker patch")
	if err != nil {
		return "", nil, err
	}
	var k keyer
	k.add("schema", baseLinkSchema)
	k.add("patch", port.digest)
	k.add("source", source)
	dir := Config{Cache: c.Cache, Version: release}.Dir()
	out := filepath.Join(dir, "baselink-"+k.sum()[:20])
	link := filepath.Join(out, "link"+exe())
	return link, func() error { return buildBaseLinker(c, source, release, port, dir, out, link) }, nil
}

// buildBaseLinker builds the patched linker at link, under the cache's lock.
func buildBaseLinker(c PatchConfig, source, release string, port port, dir, out, link string) error {
	if executable(link) {
		return nil
	}
	if !filepath.IsAbs(c.Cache) {
		return fmt.Errorf("toolchain cache %q is not absolute", c.Cache)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(dir, "lock"), c.waiting)
	if err != nil {
		return err
	}
	defer unlock()
	if executable(link) {
		return nil
	}
	os.RemoveAll(out)
	if c.Log != nil {
		fmt.Fprintf(c.Log, "ergo: building the base image linker for %s (once per Go release and patch)\n", release)
	}
	tmp, err := os.MkdirTemp(dir, "tmp-")
	if err != nil {
		return err
	}
	build := c.build
	if build == nil {
		build = func(source, overlay, out string) error {
			return runBuildTool(source, overlay, out, nil, "cmd/link")
		}
	}
	err = func() error {
		overlay, err := writeOverlay(tmp, source, port)
		if err != nil {
			return err
		}
		if err := build(source, overlay, filepath.Join(tmp, "link"+exe())); err != nil {
			return err
		}
		return os.Chmod(tmp, 0o755)
	}()
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.RemoveAll(tmp)
		if executable(link) {
			return nil // another build won the rename (no flock)
		}
		return fmt.Errorf("build the base image linker for %s: %w", release, err)
	}
	return nil
}

// executable reports a regular file at path.
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
