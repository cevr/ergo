package build

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
// linux/amd64, a Go the patch is not ported to, and any failure of the
// base path link in full (the report says why).
//
//	go/actions/BASEKEY        the image's blob digest and its table's
//	go/actions/BASEKEY.seen   a link wanted this image once
//
// A link builds an image the second time it wants it: a program built
// once never pays for an image (a cold build links in full, as before),
// and an edit loop pays once. LinkVariable=base builds it at once,
// LinkVariable=static never uses one.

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
	case d.plan.GOOS != "linux" || d.plan.GOARCH != "amd64" || d.plan.pie():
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
	image, ok := d.cached(baseKey)
	if ok && (len(image) != 2 || !exists(d.blob(image[1]))) {
		ok = false
	}
	if !ok {
		seen := d.action(baseKey) + ".seen"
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
	k.add("main", all[tg.main.Module])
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
	args := []string{"-o", out, "-importcfg", cfg, "-buildmode=exe", "-buildid=" + buildID(key, 4), "-s", "-w",
		"-ergouser=" + d.blob(image[1]), "-ergobase=" + d.blob(image[0]), d.blob(all[tg.main.Module])}
	if err := d.runLink(d.t.BaseLink, args, stage.Links); err != nil {
		return "", err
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
	return []string{exeDigest, tableDigest}, d.record(baseKey, exeDigest, tableDigest)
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
