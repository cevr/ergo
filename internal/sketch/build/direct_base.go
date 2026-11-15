package build

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/stage"
	"ergo.local/prototype/toolchain/base"
)

// The base image (test-speed plan §3.6, design B1; FT11b). A test build
// links the program's own packages against a prelinked image of every
// other package it links (the standard library and Ergo's runtime),
// instead of linking them all again. The image is linked once by the
// patched linker (toolchain/base) from the same archives, keyed on each
// one, and kept in the store; each user link then loads only the
// program's packages. There is no state between links: a user link is a
// function of the image and the program's archives, so two user links of
// the same inputs are byte-equal, and an edit links as a clean build does.
// The static link stays the reference: a release build, any target but
// linux/amd64 and linux/arm64, a Go the patch is not ported to, and any failure of the
// base path link in full (the report says why).
//
//	go/images/BASEKEY        the image's blob digest and its table's
//	go/images/BASEKEY.seen   a link wanted this image once
//	go/images/noclone        the store's file system cannot clone a file
//
// A link builds an image the second time it wants it: a program built
// once never pays for an image (a cold build links in full, as before),
// and an edit loop pays once. LinkVariable=base builds it at once,
// LinkVariable=static never uses one.
//
// Disk: a user link's executable is a clone of the image (a reflink, the
// patched linker's ergomerge.go) with the program's module after it, so
// it holds on disk only the blocks it writes, about the program's own
// module, and every executable of one image shares the image's blocks.
// Where the store's file system cannot clone (the linker says so), the
// store records noclone and every later link is static: an executable
// never holds a copy of an image. The images themselves are bounded:
// after each new image, the least recently used images are removed until
// they hold at most imageBytes (trimImages), as the gate's Go store is
// (GS26c).

// LinkVariable selects the link of test builds: "static" never links
// against a base image, "base" builds the image at the first link.
const LinkVariable = "ERGO_LINK"

// baseSchema versions the image's key and the user link's.
const baseSchema = "ergo-base-image-1"

// baseLink links the program against a base image, building the image
// when this is the second link that wants it. It returns the executable's
// digest, or "" with a nil error when this link is to be static.
func (d *direct) baseLink(tg *target, all map[string]string, modinfo string) (string, error) {
	switch {
	case d.plan.GOOS != "linux" || d.plan.GOARCH != "amd64" && d.plan.GOARCH != "arm64" || d.plan.pie():
		return "", fmt.Errorf("no base image for %s/%s", d.plan.GOOS, d.plan.GOARCH)
	case d.plan.Experiment != "":
		return "", fmt.Errorf("no base image with GOEXPERIMENT=%s", d.plan.Experiment)
	}
	var basePkgs []string
	for _, path := range slices.Sorted(mapKeys(all)) {
		if !within(path, tg.main.Module) {
			basePkgs = append(basePkgs, path)
		}
	}
	stub := sha256.Sum256(base.Stub)
	var bk keyer
	bk.add("schema", baseSchema)
	bk.add("linker", d.t.BaseLink)
	bk.add("compile", d.plan.Compile.Digest)
	bk.add("stub", hex.EncodeToString(stub[:]))
	bk.add("target", d.plan.GOOS+"/"+d.plan.GOARCH+" "+d.plan.LevelKey+"="+d.plan.LevelValue)
	for _, path := range basePkgs {
		bk.add("package", path)
		bk.add("archive", all[path])
	}
	baseKey := bk.sum()
	images := filepath.Join(d.c.Root, "go", "images")
	if exists(filepath.Join(images, noClone)) {
		return "", fmt.Errorf("the store's file system cannot clone the image (%s)", filepath.Join(images, noClone))
	}
	image, ok := d.image(baseKey)
	if !ok {
		if err := os.MkdirAll(images, 0o755); err != nil {
			return "", err
		}
		seen := filepath.Join(images, baseKey+".seen")
		if os.Getenv(LinkVariable) != "base" && !exists(seen) {
			d.report.Base = "image wanted once"
			return "", writeAtomic(seen, nil, d.stage)
		}
		if err := d.ensureBaseLink(); err != nil {
			return "", err
		}
		var err error
		if image, err = d.buildBase(basePkgs, all, baseKey); err != nil {
			return "", err
		}
		d.report.Base = "image built"
	}

	var k keyer
	k.add("schema", baseSchema+" user link")
	k.add("image", baseKey)
	k.add("linker", d.t.BaseLink)
	k.add("modinfo", modinfo)
	for _, path := range slices.Sorted(mapKeys(all)) {
		k.add("package", path)
		k.add("archive", all[path])
	}
	key := k.sum()
	if fields, ok := d.cached(key); ok && len(fields) == 1 {
		stage.Add(stage.LinksReused, 1)
		if d.report.Base == "" {
			d.report.Base = "image used"
		}
		return fields[0], nil
	}
	if err := d.ensureBaseLink(); err != nil {
		return "", err
	}
	cfg := d.importcfg(all, modinfo)
	out := filepath.Join(d.stage, "a.out")
	stats := filepath.Join(d.stage, "ergostats")
	args := []string{"-o", out, "-importcfg", cfg, "-buildmode=exe", "-buildid=" + buildID(key, 4), "-s", "-w",
		"-ergouser=" + d.blob(image[1]), "-ergobase=" + d.blob(image[0]), "-ergostats=" + stats, d.blob(all[tg.main.Module])}
	if err := d.runLink(d.t.BaseLink, args, stage.Links); err != nil {
		if strings.Contains(err.Error(), cloneRefused) {
			// Every later link would copy the image too: link in full,
			// and keep no image the store cannot share.
			_ = writeAtomic(filepath.Join(images, noClone), nil, d.stage)
			trimImages(d.c.Root, 0, "")
		}
		return "", err
	}
	if data, err := os.ReadFile(stats); err == nil {
		for line := range strings.Lines(string(data)) {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "bytes_written "); ok {
				n, _ := strconv.ParseInt(v, 10, 64)
				stage.Add(stage.UserLinkBytes, n)
			}
		}
	}
	digest, err := d.storeMode(out, 0o555)
	if err != nil {
		return "", err
	}
	if err := d.record(key, digest); err != nil {
		return "", err
	}
	d.report.Linked = true
	if d.report.Base == "" {
		d.report.Base = "image used"
	}
	return digest, nil
}

// buildBase compiles the image's stub main, which imports every package
// of the image, links the image with its table, and records both.
func (d *direct) buildBase(basePkgs []string, all map[string]string, baseKey string) ([]string, error) {
	dir := filepath.Join(d.stage, "base")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var imports strings.Builder
	imports.WriteString("package main\n\n")
	for _, path := range basePkgs {
		fmt.Fprintf(&imports, "import _ %q\n", path)
	}
	files := []string{filepath.Join(dir, "imports.go"), filepath.Join(dir, "ergolink.go")}
	if err := os.WriteFile(files[0], []byte(imports.String()), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(files[1], base.Stub, 0o644); err != nil {
		return nil, err
	}
	var cfg strings.Builder
	cfg.WriteString("# import config\n")
	for _, path := range basePkgs {
		fmt.Fprintf(&cfg, "packagefile %s=%s\n", path, d.blob(all[path]))
	}
	compileCfg := filepath.Join(dir, "importcfg")
	if err := os.WriteFile(compileCfg, []byte(cfg.String()), 0o644); err != nil {
		return nil, err
	}
	stub := filepath.Join(dir, "stub.a")
	cmd := exec.Command(d.plan.Compile.Path, append([]string{"-o", stub, "-p", "main", "-importcfg", compileCfg, "-pack", "-trimpath=" + dir + "=>ergo/base"}, files...)...)
	cmd.Dir = dir
	cmd.Env = d.toolEnv("")
	stage.Add(stage.Processes, 1)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compile the base image's stub: %v: %s", err, firstLine(output))
	}
	linkCfg := filepath.Join(dir, "importcfg.link")
	if err := os.WriteFile(linkCfg, []byte(cfg.String()+"packagefile main="+stub+"\n"), 0o644); err != nil {
		return nil, err
	}
	exe, table := filepath.Join(dir, "base"), filepath.Join(dir, "base.table")
	args := []string{"-o", exe, "-importcfg", linkCfg, "-buildmode=exe", "-buildid=" + buildID(baseKey, 4), "-s", "-w",
		"-checklinkname=0", "-ergotable=" + table, stub}
	if err := d.runLink(d.t.BaseLink, args, stage.BaseImages); err != nil {
		return nil, fmt.Errorf("the base image: %w", err)
	}
	exeDigest, err := d.storeMode(exe, 0o555)
	if err != nil {
		return nil, err
	}
	tableDigest, err := d.store(table)
	if err != nil {
		return nil, err
	}
	images := filepath.Join(d.c.Root, "go", "images")
	if err := writeAtomic(filepath.Join(images, baseKey), []byte(exeDigest+" "+tableDigest+"\n"), d.stage); err != nil {
		return nil, err
	}
	trimImages(d.c.Root, imageBytes, baseKey)
	return []string{exeDigest, tableDigest}, nil
}

// noClone is the mark, in go/images, of a store whose file system cannot
// clone; cloneRefused is how the patched linker says so (ergomerge.go,
// ergoCloneError).
const (
	noClone      = "noclone"
	cloneRefused = "the file system cannot clone the base image"
)

// imageBytes bounds the images of the store: their executables and
// tables, least recently used removed first.
var imageBytes int64 = 1 << 30

// image is the record of the image baseKey, when it and both its blobs are
// present; it marks them used.
func (d *direct) image(baseKey string) ([]string, bool) {
	path := filepath.Join(d.c.Root, "go", "images", baseKey)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	fields := strings.Fields(string(data))
	if len(fields) != 2 {
		return nil, false
	}
	for _, p := range []string{path, d.blob(fields[0]), d.blob(fields[1])} {
		info, err := os.Stat(p)
		if err != nil {
			return nil, false
		}
		mark(p, info, d.now)
	}
	return fields, true
}

// trimImages removes the least recently used images of the store at root
// (go/images: a record and its two blobs) until the rest hold at most
// bound bytes; it keeps the image keep, the one just built. An executable
// linked against a removed image keeps its blocks: it is a clone, not a
// reference. It returns the images it removed.
func trimImages(root string, bound int64, keep string) int {
	dir := filepath.Join(root, "go", "images")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	type image struct {
		key   string
		used  int64
		size  int64
		blobs []string
	}
	var all []image
	var total int64
	for _, e := range entries {
		name := e.Name()
		if strings.Contains(name, ".") || name == noClone {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		im := image{key: name, used: info.ModTime().UnixNano()}
		for _, digest := range strings.Fields(string(data)) {
			blob := filepath.Join(root, "go", "blobs", digest)
			if info, err := os.Stat(blob); err == nil {
				im.size += info.Size()
			}
			im.blobs = append(im.blobs, blob)
		}
		total += im.size
		all = append(all, im)
	}
	slices.SortFunc(all, func(a, b image) int {
		if a.used != b.used {
			return cmp.Compare(a.used, b.used)
		}
		return strings.Compare(a.key, b.key)
	})
	removed := 0
	for _, im := range all {
		if total <= bound {
			break
		}
		if im.key == keep {
			continue
		}
		// The record first: a reader that finds no record links nothing
		// against the blobs.
		if os.Remove(filepath.Join(dir, im.key)) != nil {
			continue
		}
		for _, blob := range im.blobs {
			os.Remove(blob)
		}
		total -= im.size
		removed++
	}
	return removed
}

// importcfg writes the link's import configuration: every package of all
// at its blob, and the build information.
func (d *direct) importcfg(all map[string]string, modinfo string) string {
	var cfg strings.Builder
	cfg.WriteString("# import config\n")
	for _, path := range slices.Sorted(mapKeys(all)) {
		fmt.Fprintf(&cfg, "packagefile %s=%s\n", path, d.blob(all[path]))
	}
	fmt.Fprintf(&cfg, "modinfo %q\n", modinfo)
	path := filepath.Join(d.stage, "importcfg.link")
	if err := os.WriteFile(path, []byte(cfg.String()), 0o644); err != nil {
		return path // the link reports the missing file
	}
	return path
}

// runLink runs a linker with args in the module's directory, counted as
// counter (a link or a base image).
func (d *direct) runLink(linker string, args []string, counter stage.Counter) error {
	cmd := exec.Command(linker, args...)
	cmd.Dir = d.module.Dir
	cmd.Env = d.toolEnv("")
	stage.Add(counter, 1)
	stage.Add(stage.Processes, 1)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("link: %v: %s", err, firstLine(output))
	}
	return nil
}

// ensureBaseLink builds the patched linker when the toolchain cache does
// not hold it yet: once per Go release and patch.
func (d *direct) ensureBaseLink() error {
	if d.t.BuildBaseLink == nil {
		return nil
	}
	return d.t.BuildBaseLink()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
