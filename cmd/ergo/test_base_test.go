package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestTestLinksAgainstABaseImage is the counted receipt of FT11b's wiring
// (test-speed plan §3.6): `ergo test` links a package's test binary in
// full the first time its base image is wanted, links the image and the
// program against it the second time, and from then on links the
// program alone against the image, an edit included; ERGO_LINK=static
// never uses one. Every run prints what the static link prints, and a
// user link writes less than a quarter of an image: the program's module,
// the image being cloned. Counted by the stage report
// (ERGO_STAGE_REPORT): links (the test binary's), base_images and
// user_link_bytes. It builds Go because the claim is about the
// links of real test builds. Mutants: ft-base-first-sighting (the
// image is built at the first link: a cold build pays for it) and
// ft-base-user-key-no-archives (the user link's key leaves out the
// archives: an edit reuses the old test binary).
func TestTestLinksAgainstABaseImage(t *testing.T) {
	if testing.Short() {
		t.Skip("the counts of real test builds run in the full tier")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the base image is linux/amd64 only")
	}
	bin := buildTestCLI(t)
	root := physicalTempDir(t)
	smokeWrite(t, root, "ergo.mod", "module based\n")
	smokeWrite(t, root, "p/p.ergo", "func twice(n int) int { n + n }\n\ntest Twice { assert twice(2) == 4 }\n")
	type outcome struct {
		stdout, link      string
		code              int
		links, baseImages int64
		userLinkBytes     int64
	}
	run := func(env ...string) outcome {
		t.Helper()
		report := filepath.Join(t.TempDir(), "stage.json")
		command := exec.Command(bin, "test", "-work", "--count", "1", "./p")
		command.Dir = root
		command.Env = append(append(os.Environ(), "GOFLAGS=", "ERGO_LINK=", "ERGO_STAGE_REPORT="+report), env...)
		out, stderr, code := runSmokeCommand(t, command)
		counts := readStageReport(t, report)
		var link string
		for line := range strings.Lines(string(stderr)) {
			if l, ok := strings.CutPrefix(line, "LINK="); ok {
				link = strings.TrimSpace(l)
			}
		}
		return outcome{stdout: string(out), link: link, code: code, links: counts["links"], baseImages: counts["base_images"], userLinkBytes: counts["user_link_bytes"]}
	}
	steps := []struct {
		name              string
		edit              func()
		links, baseImages int64
		base              string
	}{
		{"first", func() {}, 1, 0, "image wanted once"},
		{"second", func() {}, 1, 1, "image built"},
		{"edit", func() {
			smokeWrite(t, root, "p/p.ergo", "func twice(n int) int { 2 * n }\n\ntest Doubles { assert twice(2) == 4 }\n")
		}, 1, 0, "image used"},
	}
	for _, step := range steps {
		step.edit()
		got := run()
		want := run("ERGO_LINK=static")
		if want.code != 0 || want.baseImages != 0 || strings.Contains(want.link, "base") {
			t.Fatalf("%s, ERGO_LINK=static: %+v", step.name, want)
		}
		if got.links != step.links || got.baseImages != step.baseImages || !strings.Contains(got.link, "base ("+step.base+")") {
			t.Errorf("%s run: %d links, %d base images, %q; want %d, %d and base (%s)", step.name, got.links, got.baseImages, got.link, step.links, step.baseImages, step.base)
		}
		// A user link writes the program's module, not the image (a clone).
		if image := smallestImage(t); step.base != "image wanted once" && (got.userLinkBytes == 0 || 4*got.userLinkBytes > image) {
			t.Errorf("%s run: the user link wrote %d bytes; the image is %d", step.name, got.userLinkBytes, image)
		}
		if got.stdout != want.stdout || got.code != want.code {
			t.Errorf("%s run printed (exit %d)\n%s\nthe static link (exit %d)\n%s", step.name, got.code, got.stdout, want.code, want.stdout)
		}
	}
}

// TestTestLinksAgainstALayer is the counted receipt of FT11e: in an edit
// loop with ERGO_LINK=base (images at the first want), a test build of
// p (lowered into the test binary's main, with its tests), which calls q
// through r, links against a layer of the program's packages that did not
// change since its last link, so an edit of p links main alone; an edit of
// q links q and main against the base, and the next edit of p builds the
// layer of the new q. Counted by the stage report
// (user_link_packages, layer_images); every run prints what the static
// link prints. It builds Go because the claim is about the links of real
// test builds. Mutants: ft-layer-history-not-written (no layer is ever
// wanted), ft-layer-key-no-archives (a layer of other archives is taken:
// the linker refuses it and the build links in full).
//
// Without ERGO_LINK (FT11f), in a store of its own, a layer is built as
// the image is, the second time a link wants it: the first edit of p
// marks it wanted and links p, q and r against the image; the second
// builds it; the third uses it. Mutants: ft-layer-first-sighting (a layer
// is built at the first want), ft-layer-never-built (it never is).
func TestTestLinksAgainstALayer(t *testing.T) {
	if testing.Short() {
		t.Skip("the counts of real test builds run in the full tier")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("the base image is linux/amd64 and linux/arm64 only")
	}
	bin := buildTestCLI(t)
	t.Run("ERGO_LINK=base", func(t *testing.T) {
		layerLoop(t, bin, "base", nil, []layerStep{
			{"first", "", 2, 0, ""},
			{"edit p", "p/p.ergo", 1, 1, "layer built"},
			{"edit p again", "p/p.ergo", 1, 0, "layer used"},
			{"edit q", "q/q.ergo", 2, 0, ""},
			{"edit p after q", "p/p.ergo", 1, 1, "layer built"},
		})
	})
	t.Run("second want", func(t *testing.T) {
		layerLoop(t, bin, "", []string{"XDG_CACHE_HOME=" + t.TempDir()}, []layerStep{
			{"first", "", 0, 0, ""},  // the image wanted once: a static link
			{"second", "", 2, 0, ""}, // the image built; no history yet
			{"edit p", "p/p.ergo", 2, 0, ""},
			{"edit p again", "p/p.ergo", 1, 1, "layer built"},
			{"edit p a third time", "p/p.ergo", 1, 0, "layer used"},
		})
	})
}

// A layerStep is one test build of TestTestLinksAgainstALayer.
type layerStep struct {
	name     string
	edit     string // the file edited before the build, or none
	packages int64  // user_link_packages: main (p's code and tests) and q, or main alone
	layers   int64  // layer_images
	layer    string // in the LINK line
}

// layerLoop runs steps, each an edit and a test build of p in a fresh
// module (p calls q through r) under ERGO_LINK=link and env, and checks
// each build's counts and LINK line, and that it prints what a static
// link prints.
func layerLoop(t *testing.T, bin, link string, env []string, steps []layerStep) {
	t.Helper()
	root := physicalTempDir(t)
	smokeWrite(t, root, "ergo.mod", "module layered\n")
	smokeWrite(t, root, "q/q.ergo", "func Base(n int) int { n * 10 }\n")
	smokeWrite(t, root, "r/r.ergo", "import layered/q\n\nfunc Twice(n int) int { q.Base(n) * 2 }\n")
	smokeWrite(t, root, "p/p.ergo", "import layered/r\n\nfunc twenty(n int) int { r.Twice(n) }\n\ntest Twenty { assert twenty(1) == 20 }\n")
	run := func(link string) (string, string, map[string]int64) {
		t.Helper()
		report := filepath.Join(t.TempDir(), "stage.json")
		command := exec.Command(bin, "test", "-work", "--count", "1", "./p")
		command.Dir = root
		command.Env = append(append(os.Environ(), "GOFLAGS=", "ERGO_LINK="+link, "ERGO_STAGE_REPORT="+report), env...)
		out, stderr, code := runSmokeCommand(t, command)
		if code != 0 {
			t.Fatalf("ERGO_LINK=%s: exit %d\n%s%s", link, code, out, stderr)
		}
		var line string
		for l := range strings.Lines(string(stderr)) {
			if l, ok := strings.CutPrefix(l, "LINK="); ok {
				line = strings.TrimSpace(l)
			}
		}
		return string(out), line, readStageReport(t, report)
	}
	for i, step := range steps {
		if step.edit != "" {
			data, err := os.ReadFile(filepath.Join(root, step.edit))
			if err != nil {
				t.Fatal(err)
			}
			// An edit of q changes how it computes, not only its archive.
			smokeWrite(t, root, step.edit, strings.Replace(string(data), "n * 10", "n * 5 * 2", 1)+fmt.Sprintf("\nfunc edit%d() int { %d }\n", i, i))
		}
		got, line, counts := run(link)
		want, _, _ := run("static")
		if counts["user_link_packages"] != step.packages || counts["layer_images"] != step.layers || !strings.Contains(line, step.layer) || step.layer == "" && strings.Contains(line, "layer") {
			t.Errorf("%s: %q, %d packages loaded, %d layers linked; want %d, %d and %q", step.name, line, counts["user_link_packages"], counts["layer_images"], step.packages, step.layers, step.layer)
		}
		if got != want {
			t.Errorf("%s printed\n%s\nthe static link\n%s", step.name, got, want)
		}
	}
}

// TestTestLinksInFullWhereTheStoreCannotClone: with the store on a file
// system that cannot clone (tmpfs), the first link against a base image
// is refused, the build links in full, and the store marks itself
// (go/images/noclone) and keeps no image: from then on every link is the
// static one (ERGO_LINK=static reuses it), so no executable and no image
// copy is ever written beside it. Counted by the stage report. It builds
// Go because the claim is about the links of real test builds. Mutants:
// ft-noclone-copies (the merge copies the image when the clone fails),
// ft-noclone-images-kept (the refusal keeps the image) and
// ft-noclone-unmarked (no mark: the next build links the image again).
func TestTestLinksInFullWhereTheStoreCannotClone(t *testing.T) {
	if testing.Short() {
		t.Skip("the counts of real test builds run in the full tier")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the base image is linux/amd64 only")
	}
	xdg := noCloneDir(t)
	bin := buildTestCLI(t)
	root := physicalTempDir(t)
	smokeWrite(t, root, "ergo.mod", "module based\n")
	smokeWrite(t, root, "p/p.ergo", "func twice(n int) int { n + n }\n\ntest Twice { assert twice(2) == 4 }\n")
	run := func(link string) (string, string, map[string]int64) {
		t.Helper()
		report := filepath.Join(t.TempDir(), "stage.json")
		command := exec.Command(bin, "test", "-work", "--count", "1", "./p")
		command.Dir = root
		command.Env = append(os.Environ(), "GOFLAGS=", "XDG_CACHE_HOME="+xdg, "ERGO_LINK="+link, "ERGO_STAGE_REPORT="+report)
		out, stderr, code := runSmokeCommand(t, command)
		if code != 0 {
			t.Fatalf("ERGO_LINK=%s: exit %d\n%s%s", link, code, out, stderr)
		}
		var line string
		for l := range strings.Lines(string(stderr)) {
			if l, ok := strings.CutPrefix(l, "LINK="); ok {
				line = strings.TrimSpace(l)
			}
		}
		return string(out), line, readStageReport(t, report)
	}
	images := filepath.Join(xdg, "ergo", "go", "images")
	// ERGO_LINK=base builds the image at the first sighting.
	out, line, counts := run("base")
	if !strings.Contains(line, "cannot clone") || counts["user_link_bytes"] != 0 {
		t.Errorf("first run: %q, %d bytes written by user links; want the clone refused and none", line, counts["user_link_bytes"])
	}
	entries, _ := os.ReadDir(images)
	if len(entries) != 1 || entries[0].Name() != "noclone" {
		t.Errorf("go/images holds %v; want the noclone mark alone", entries)
	}
	for _, link := range []string{"", "base", "static"} {
		got, line, counts := run(link)
		if counts["links"] != 0 || counts["links_reused"] != 1 || counts["base_images"] != 0 {
			t.Errorf("ERGO_LINK=%s after the refusal: %q, counts %v; want the full link reused", link, line, counts)
		}
		if got != out {
			t.Errorf("ERGO_LINK=%s printed\n%s\nthe first run\n%s", link, got, out)
		}
	}
}

// smallestImage is the size of the smallest base image executable in this
// test process's ergo cache (build_test.go's private XDG_CACHE_HOME), or
// the largest int64 when it holds none.
func smallestImage(t *testing.T) int64 {
	t.Helper()
	root := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "ergo", "go")
	entries, _ := os.ReadDir(filepath.Join(root, "images"))
	least := int64(math.MaxInt64)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(root, "images", e.Name()))
		if err != nil || strings.Contains(e.Name(), ".") {
			continue
		}
		fields := strings.Fields(string(data))
		if len(fields) != 2 {
			continue
		}
		if info, err := os.Stat(filepath.Join(root, "blobs", fields[0])); err == nil && info.Size() < least {
			least = info.Size()
		}
	}
	return least
}

// baseExamples are example packages whose tests TestBaseImageAgreesOnExamples
// runs: an interpreter, an HTTP router, a JSON parser, an HTTP/1 codec and
// a terminal screen, with different standard closures.
var baseExamples = []string{"calc/eval", "router/cmd/router", "jsonv/json", "deploys/http1", "tui/screen"}

// TestBaseImageAgreesOnExamples: the tests of example packages print, and
// exit, the same linked against a base image, with the collector at GOGC=1
// (ERGO_PROGRAM_MEMORY=0 keeps the variable for the test binary), as
// linked in full (FT11b). It builds Go because the claim is about real
// test binaries of both links.
func TestBaseImageAgreesOnExamples(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the examples' test binaries in the full tier")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the base image is linux/amd64 only")
	}
	bin := buildTestCLI(t)
	examples, err := filepath.Abs(filepath.Join("..", "..", "examples"))
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range baseExamples {
		t.Run(pkg, func(t *testing.T) {
			run := func(env ...string) (string, string, int) {
				t.Helper()
				command := exec.Command(bin, "test", "-work", "--count", "1", "./"+pkg)
				command.Dir = examples
				command.Env = append(append(os.Environ(), "GOFLAGS="), env...)
				out, stderr, code := runSmokeCommand(t, command)
				return string(out), string(stderr), code
			}
			want, _, wantCode := run("ERGO_LINK=static")
			got, stderr, code := run("ERGO_LINK=base", "ERGO_PROGRAM_MEMORY=0", "GOGC=1")
			if !strings.Contains(stderr, "base (image") {
				t.Fatalf("ERGO_LINK=base linked in full:\n%s", stderr)
			}
			if got != want || code != wantCode {
				t.Errorf("against a base image (exit %d)\n%s\nlinked in full (exit %d)\n%s", code, got, wantCode, want)
			}
		})
	}
}
