package toolchain

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/proclimit"
	"ergo.local/prototype/toolchain/base"
)

// The tests of the base image's linker (test-speed plan §3.6, FT11b) link
// a small Go program by hand, as the direct build path does
// (internal/sketch/build, direct_base.go): the release's compile, the
// stock linker for the reference, and the patched linker for a base image
// and a user link against it. They build Go because the question is what
// two linker binaries write and what the executables they write do; no
// in-process check reaches either.
//
// The patch's own mutants are not ledger rows (a row would change the
// patch's digest, and BaseLinker would refuse it before any link); they run
// against a lock directory that holds the mutated patch and its digest:
// ERGO_TOOLCHAIN_TEST_BASE=DIR go test -run 'TestBase|TestUserLink' ./internal/toolchain.

// baseProgramMemory bounds every program these tests run (the kernel
// enforces it).
const baseProgramMemory = 1 << 30

// baseLib is the program's library package, ex/lib: a type that
// implements a standard interface, an error value and an init.
const baseLib = `package lib

import (
	"errors"
	"fmt"
)

type Rect struct{ W, H float64 }

func (r Rect) Area() float64  { return r.W * r.H }
func (r Rect) String() string { return fmt.Sprintf("rect %gx%g", r.W, r.H) }

var ErrEmpty = errors.New("empty")

var Inited []string

func init() { Inited = append(Inited, "lib") }

// Kept is a pointerful global of the library the collector scans.
var Kept []*Rect

func Keep(n int) {
	for i := range n {
		Kept = append(Kept, &Rect{W: float64(i)})
	}
}

// Shapes converts Rect to fmt.Stringer in the library: an itab main makes too.
func Shapes() []fmt.Stringer { return []fmt.Stringer{Rect{W: 1, H: 1}, Rect{W: 2, H: 2}} }

const Version = 1
`

// baseMain is the program: init order across the two modules, interface
// conversions and type identity between the user's types and the base's,
// errors.Is through a wrap, reflection, JSON of a user type, goroutines,
// a pointerful global the collector scans, a recovered panic, a user
// function's name from the pc table, and an exit status.
const baseMain = `package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"

	"ex/lib"
)

type pair struct {
	K string ` + "`json:\"k\"`" + `
	V int    ` + "`json:\"v\"`" + `
}

var big [1 << 12]struct {
	p *int
	s string
	e error
}

// tag is a type of main's module alone with an itab of its own.
type tag string

func (t tag) String() string { return string(t) }

var order = []string{}

func init() { order = append(order, "main") }

//go:noinline
func here() string {
	pc, _, _, _ := runtime.Caller(0)
	return runtime.FuncForPC(pc).Name()
}

func main() {
	fmt.Println("init", lib.Inited, order)
	lib.Keep(1 << 10)
	runtime.GC()
	w := 0.0
	for _, r := range lib.Kept {
		w += r.W
	}
	shapes := lib.Shapes()
	fmt.Println("kept", w, shapes, shapes[0] == fmt.Stringer(lib.Rect{W: 1, H: 1}))
	var st fmt.Stringer = tag("t")
	var dyn any = tag("t")
	fmt.Println("itab", st == dyn.(fmt.Stringer), shapes[1] == any(lib.Rect{W: 2, H: 2}).(fmt.Stringer))
	var s fmt.Stringer = lib.Rect{W: 2, H: 3}
	fmt.Println(s, reflect.TypeOf(s), reflect.TypeOf(s).NumMethod())
	var a any = s
	if _, ok := a.(interface{ Area() float64 }); !ok {
		fmt.Println("no Area")
	}
	err := fmt.Errorf("open: %w", fs.ErrNotExist)
	fmt.Println(errors.Is(err, fs.ErrNotExist), errors.Is(fmt.Errorf("x: %w", lib.ErrEmpty), lib.ErrEmpty))
	fmt.Println(reflect.TypeOf(errors.New("x")) == reflect.TypeOf(lib.ErrEmpty))
	var e *fs.PathError
	fmt.Println(errors.As(&fs.PathError{Op: "read", Path: "p", Err: fs.ErrClosed}, &e), e.Op)
	data, _ := json.Marshal([]pair{{"b", 2}, {"a", 1}})
	var back []pair
	if err := json.Unmarshal(data, &back); err != nil {
		fmt.Println(err)
	}
	sort.Slice(back, func(i, j int) bool { return back[i].K < back[j].K })
	fmt.Println(string(data), back)
	var wg sync.WaitGroup
	sums := make(chan int, 8)
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n := 0
			for j := range 1000 {
				n += len(strings.Repeat("x", (i+j)%7))
			}
			sums <- n
		}()
	}
	wg.Wait()
	close(sums)
	total := 0
	for n := range sums {
		total += n
	}
	fmt.Println("sum", total)
	for i := range big {
		v := i
		big[i].p = &v
		big[i].s = strings.Repeat("y", i%5)
		big[i].e = fmt.Errorf("e%d", i)
	}
	for range 3 {
		_ = make([]byte, 1<<20)
		runtime.GC()
	}
	ok := true
	for i := range big {
		if *big[i].p != i || len(big[i].s) != i%5 || big[i].e.Error() != fmt.Sprintf("e%d", i) {
			ok = false
		}
	}
	fmt.Println("big", ok)
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		var m map[string]int
		m["x"] = 1
	}()
	fmt.Println(here())
	os.Exit(3)
}
`

// baseWork is a program compiled into dir: its packages' archives and the
// import configuration of every package it links.
type baseWork struct {
	t                       *testing.T
	goarch                  string // the target: amd64 or arm64
	source, dir             string
	stock, patched, compile string
	std                     map[string]string // the standard packages it links → their archives
	cfg                     string            // the link's importcfg
}

// baseArches are the targets of the base image (ELF): every test of the
// patched linker runs on each, a cross link where it is not the host's.
var baseArches = []string{"amd64", "arm64"}

// forBaseArches runs f as a subtest for each of baseArches.
func forBaseArches(t *testing.T, f func(t *testing.T, goarch string)) {
	for _, goarch := range baseArches {
		t.Run(goarch, func(t *testing.T) { f(t, goarch) })
	}
}

// emulator is the user-mode emulator that runs a program of goarch on this
// host, qemu-<arch> or qemu-<arch>-static on PATH; the test is skipped
// without one (a link-only host: its links are checked, not run).
func emulator(t *testing.T, goarch string) string {
	t.Helper()
	arch := map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[goarch]
	for _, name := range []string{"qemu-" + arch, "qemu-" + arch + "-static"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	t.Skipf("no qemu-%s on PATH: %s programs are linked, not run, here", arch, goarch)
	return ""
}

// newBaseWork builds the base image's linker for the managed release and
// compiles baseMain (with its library, of version) into a new directory.
func newBaseWork(t *testing.T, goarch, lib string) *baseWork {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: builds and runs Go")
	}
	if runtime.GOOS != "linux" {
		t.Skip("the base image is linux only")
	}
	cache, err := ergoCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	selected, err := Select(os.Getenv, cache, io.Discard)
	if err != nil {
		t.Fatalf("the managed release: %v", err)
	}
	// The release the lock's go line names, as a generated module's go
	// line selects it (sketchfront.ReleaseSource).
	lockData, err := base.Files.ReadFile("lock")
	if err != nil {
		t.Fatal(err)
	}
	var release string
	for line := range strings.Lines(string(lockData)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "go go"); ok {
			release = v
		}
	}
	source, err := SourceOf(selected, cache, []byte("module probe\n\ngo "+release+"\n"))
	if err != nil {
		t.Fatalf("the source of go%s: %v", release, err)
	}
	c := PatchConfig{Cache: cache, Source: source}
	if dir := os.Getenv("ERGO_TOOLCHAIN_TEST_BASE"); dir != "" {
		c.lock = os.DirFS(dir)
		c.Cache = t.TempDir()
	}
	link, ensure, err := BaseLinker(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := ensure(); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(source, "pkg", "tool", hostTools())
	w := &baseWork{t: t, goarch: goarch, source: source, dir: t.TempDir(), patched: link,
		stock: filepath.Join(tools, "link"+exe()), compile: filepath.Join(tools, "compile"+exe())}
	w.std = w.listStd()
	w.compileProgram(lib)
	return w
}

// ergoCacheDir is ergo's cache (internal/sketch/build, DefaultRoot), where
// the managed release and the base linker are kept across test runs.
func ergoCacheDir() (string, error) {
	if xdg := os.Getenv("XDG_CACHE_HOME"); filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "ergo"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "ergo"), nil
}

// listStd lists the standard packages baseMain links, with archives the
// release's go command compiles with the stock compile.
func (w *baseWork) listStd() map[string]string {
	imports := []string{"encoding/json", "errors", "fmt", "io/fs", "os", "reflect", "runtime", "sort", "strings", "sync"}
	cmd := exec.Command(filepath.Join(w.source, "bin", "go"+exe()), append([]string{"list", "-export", "-deps", "-json=ImportPath,Export"}, imports...)...)
	cmd.Env = append(os.Environ(), "GOROOT="+w.source, "GOTOOLCHAIN=local", "GOFLAGS=", "CGO_ENABLED=0", "GOWORK=off", "GOOS=linux", "GOARCH="+w.goarch)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		w.t.Fatalf("go list -export: %v\n%s", err, stderr.String())
	}
	std := map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p struct{ ImportPath, Export string }
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			w.t.Fatal(err)
		}
		if p.Export != "" {
			std[p.ImportPath] = p.Export
		}
	}
	return std
}

// importcfg writes an import configuration of the standard packages and
// extra lines to name.
func (w *baseWork) importcfg(name string, extra ...string) string {
	var cfg strings.Builder
	for _, path := range slices.Sorted(mapKeys(w.std)) {
		fmt.Fprintf(&cfg, "packagefile %s=%s\n", path, w.std[path])
	}
	for _, line := range extra {
		cfg.WriteString(line + "\n")
	}
	file := filepath.Join(w.dir, name)
	if err := os.WriteFile(file, []byte(cfg.String()), 0o644); err != nil {
		w.t.Fatal(err)
	}
	return file
}

// compilePkg compiles the Go files into the archive name.
func (w *baseWork) compilePkg(pkg, name, cfg string, files map[string]string) string {
	w.t.Helper()
	dir := filepath.Join(w.dir, name+".src")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		w.t.Fatal(err)
	}
	var paths []string
	for _, file := range slices.Sorted(mapKeys(files)) {
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(files[file]), 0o644); err != nil {
			w.t.Fatal(err)
		}
		paths = append(paths, path)
	}
	out := filepath.Join(w.dir, name+".a")
	w.run(w.compile, append([]string{"-p", pkg, "-importcfg", cfg, "-pack", "-trimpath", dir + "=>" + pkg, "-o", out}, paths...)...)
	return out
}

// compileProgram compiles ex/lib from lib and main from baseMain, and
// writes the link's importcfg.
func (w *baseWork) compileProgram(lib string) {
	libA := w.compilePkg("ex/lib", "lib", w.importcfg("lib.cfg"), map[string]string{"lib.go": lib})
	mainA := w.compilePkg("main", "main", w.importcfg("main.cfg", "packagefile ex/lib="+libA), map[string]string{"main.go": baseMain})
	w.cfg = w.importcfg("link.cfg", "packagefile ex/lib="+libA, "packagefile main="+mainA)
}

// run runs a tool with GOROOT the release's and returns its output; a
// failure fails the test.
func (w *baseWork) run(tool string, args ...string) string {
	w.t.Helper()
	out, err := w.try(tool, args...)
	if err != nil {
		w.t.Fatalf("%s %s: %v\n%s", filepath.Base(tool), strings.Join(args, " "), err, out)
	}
	return out
}

func (w *baseWork) try(tool string, args ...string) (string, error) {
	cmd := exec.Command(tool, args...)
	cmd.Dir = w.dir
	cmd.Env = append(os.Environ(), "GOROOT="+w.source, "GOOS=linux", "GOARCH="+w.goarch)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// link links main with linker and flags into name.
func (w *baseWork) link(linker, name string, flags ...string) string {
	w.t.Helper()
	out := filepath.Join(w.dir, name)
	args := append([]string{"-o", out, "-importcfg", w.cfg, "-buildmode=exe", "-buildid=b"}, flags...)
	w.run(linker, append(args, filepath.Join(w.dir, "main.a"))...)
	return out
}

// baseImage links a base image of the standard packages, and of extra
// (path=archive), with the patched linker; it returns the image and its
// table.
func (w *baseWork) baseImage(name string, extra ...string) (string, string) {
	w.t.Helper()
	var imports strings.Builder
	imports.WriteString("package main\n\n")
	pkgs := slices.Sorted(mapKeys(w.std))
	var lines []string
	for _, e := range extra {
		path, _, _ := strings.Cut(e, "=")
		pkgs = append(pkgs, path)
		lines = append(lines, "packagefile "+e)
	}
	for _, path := range pkgs {
		if path != "unsafe" {
			fmt.Fprintf(&imports, "import _ %q\n", path)
		}
	}
	cfg := w.importcfg(name+".cfg", lines...)
	stub := w.compilePkg("main", name+"-stub", cfg, map[string]string{"imports.go": imports.String(), "ergolink.go": string(base.Stub)})
	linkCfg := w.importcfg(name+".link.cfg", append(lines, "packagefile main="+stub)...)
	exe, table := filepath.Join(w.dir, name), filepath.Join(w.dir, name+".table")
	w.run(w.patched, "-o", exe, "-importcfg", linkCfg, "-buildmode=exe", "-buildid=b", "-s", "-w", "-checklinkname=0", "-ergotable="+table, stub)
	return exe, table
}

// userLink links main against the base image into name and returns the
// executable and the linker's counts (-ergostats).
func (w *baseWork) userLink(name, image, table string) (string, map[string]int) {
	w.t.Helper()
	stats := filepath.Join(w.dir, name+".stats")
	exe := w.link(w.patched, name, "-s", "-w", "-ergouser="+table, "-ergobase="+image, "-ergostats="+stats)
	return exe, readStats(w.t, stats)
}

// layerImage links a layer of ex/lib (lib, its archive) on the base
// image: a stub main importing it, linked against the image with a table
// of its own (ergolayer.go). It returns the layer and its table.
func (w *baseWork) layerImage(name, image, table, lib string) (string, string) {
	w.t.Helper()
	cfg := w.importcfg(name+".cfg", "packagefile ex/lib="+lib)
	stub := w.compilePkg("main", name+"-stub", cfg, map[string]string{"layer.go": "package main\n\nimport _ \"ex/lib\"\n\nfunc main() {}\n"})
	linkCfg := w.importcfg(name+".link.cfg", "packagefile ex/lib="+lib, "packagefile main="+stub)
	exe, layerTable := filepath.Join(w.dir, name), filepath.Join(w.dir, name+".table")
	w.run(w.patched, "-o", exe, "-importcfg", linkCfg, "-buildmode=exe", "-buildid=b", "-s", "-w",
		"-ergouser="+table, "-ergobase="+image, "-ergotable="+layerTable, stub)
	return exe, layerTable
}

func readStats(t *testing.T, file string) map[string]int {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	stats := map[string]int{}
	for line := range strings.Lines(string(data)) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		n, err := strconv.Atoi(value)
		if err != nil {
			t.Fatalf("-ergostats line %q", line)
		}
		stats[name] = n
	}
	return stats
}

// outcome runs exe under the memory bound with env and returns what it
// printed and its exit status.
func (w *baseWork) outcome(exe string, env ...string) string {
	w.t.Helper()
	cmd := exec.Command(exe)
	if w.goarch != runtime.GOARCH {
		cmd = exec.Command(emulator(w.t, w.goarch), exe)
	}
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := proclimit.Run(cmd, baseProgramMemory)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		w.t.Fatalf("%s: %v\n%s", exe, err, out.String())
	}
	return fmt.Sprintf("%s(exit %d)", out.String(), cmd.ProcessState.ExitCode())
}

// TestBaseImageLinkerIsStockWithoutItsFlags: the patched linker, given
// none of its flags, writes the executable the release's stock linker
// writes, byte for byte, with and without the symbol table, so the static
// link (the reference and the release path) could use either. Mutant: a
// hunk of the patch active without its flags (ft-base-active-without-flags).
func TestBaseImageLinkerIsStockWithoutItsFlags(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		for _, flags := range [][]string{{"-s", "-w"}, nil} {
			stock, err := os.ReadFile(w.link(w.stock, "stock", flags...))
			if err != nil {
				t.Fatal(err)
			}
			patched, err := os.ReadFile(w.link(w.patched, "patched", flags...))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(stock, patched) {
				t.Errorf("flags %q: the patched linker wrote another executable (%d bytes) than the stock one (%d)", flags, len(patched), len(stock))
			}
		}
	})
}

// TestBaseImageAgrees: a program linked against a base image does what
// its static link does, output and exit status, with the collector at its
// default and at GOGC=1 with the checkmark check of every cycle: init
// order across the two modules, interface conversions and type identity
// between them, wrapped errors, reflection, JSON of a user type,
// goroutines, a pointerful global, a recovered panic and a user function's
// name from its pc table. Mutants: ft-base-symbol-address-off,
// ft-type-not-resolved-to-base, ft-module-not-chained,
// ft-user-init-before-base, ft-main-fixup-missing,
// ft-user-pc-table-missing, ft-user-bss-not-mapped.
func TestBaseImageAgrees(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		static := w.link(w.stock, "static", "-s", "-w")
		image, table := w.baseImage("base")
		user, _ := w.userLink("user", image, table)
		for _, env := range [][]string{nil, {"GOGC=1", "GODEBUG=gccheckmark=1"}} {
			want, got := w.outcome(static, env...), w.outcome(user, env...)
			if got != want {
				t.Errorf("env %q: the user link printed\n%s\nthe static link\n%s", env, got, want)
			}
		}
	})
}

// TestLayerAgrees: a program linked against a layer of its library on the
// base image (three modules: the base, the layer with ex/lib, the
// program's main) does what its static link does, at the default
// collector and at GOGC=1 with the checkmark check; its user link loads
// main alone (the counted guard of FT11e: a link against a layer loads
// only the packages the layer lacks); and a main compiled against another
// ex/lib than the layer's is refused as a stale image. Mutants:
// ft-layer-not-chained, ft-layer-itabs-not-added, ft-layer-table-no-pkgs,
// ft-layer-records-dropped.
func TestLayerAgrees(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		static := w.link(w.stock, "static", "-s", "-w")
		image, table := w.baseImage("base")
		layer, layerTable := w.layerImage("layer", image, table, filepath.Join(w.dir, "lib.a"))
		user, stats := w.userLink("user", layer, layerTable)
		if stats["packages_loaded"] != 1 {
			t.Errorf("the user link against the layer loaded %d packages, not main alone", stats["packages_loaded"])
		}
		for _, env := range [][]string{nil, {"GOGC=1", "GODEBUG=gccheckmark=1"}} {
			want, got := w.outcome(static, env...), w.outcome(user, env...)
			if got != want {
				t.Errorf("env %q: the user link against a layer printed\n%s\nthe static link\n%s", env, got, want)
			}
		}
		w.compileProgram(strings.Replace(baseLib, "const Version = 1", "const Version = 2\n\nfunc More() int { return Version }", 1))
		out, err := w.try(w.patched, "-o", filepath.Join(w.dir, "stale"), "-importcfg", w.cfg, "-buildmode=exe", "-buildid=b", "-s", "-w",
			"-ergouser="+layerTable, "-ergobase="+layer, filepath.Join(w.dir, "main.a"))
		if err == nil || !strings.Contains(out, "stale base image") {
			t.Errorf("a user link against a layer of another ex/lib: err %v\n%s", err, out)
		}
	})
}

// TestUserLinkIsDeterministic: two user links of the same archives
// against the same base image, in two directories, write the same bytes.
// The direct path keeps the executable under a key of its inputs
// (direct_base.go), which holds only when the link is a function of them.
func TestUserLinkIsDeterministic(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		image, table := w.baseImage("base")
		first, _ := w.userLink("user1", image, table)
		second, _ := w.userLink("user2", image, table)
		a, err := os.ReadFile(first)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(second)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("two user links differ: sha256 %x and %x", sha256.Sum256(a), sha256.Sum256(b))
		}
	})
}

// TestBaseImageIsUntouched: a user link leaves the image's file as it was,
// and its output is the image's bytes but five words (the program
// header's place and count, main.ergoLink's two words, the runtime's
// lastmoduledatap and main.main's jump), then the user module, whose
// segments keep their file offsets congruent to their addresses by their
// alignment (64K on arm64), as a kernel of that page size maps them.
// Mutants: ft-base-bytes-modified (the merge also writes the base's
// firstmoduledata.next, a word of the runtime's) and
// ft-user-segments-misaligned (the user module placed at a 4K boundary).
func TestBaseImageIsUntouched(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		image, table := w.baseImage("base")
		before, err := os.ReadFile(image)
		if err != nil {
			t.Fatal(err)
		}
		user, _ := w.userLink("user", image, table)
		a, err := os.ReadFile(user)
		if err != nil {
			t.Fatal(err)
		}
		after, err := os.ReadFile(image)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Fatal("the user link changed the base image's file")
		}
		if len(a) < len(before) {
			t.Fatalf("the user link (%d bytes) is shorter than its image (%d)", len(a), len(before))
		}
		f, err := elf.NewFile(bytes.NewReader(a))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && p.Off%p.Align != p.Vaddr%p.Align {
				t.Errorf("a segment at %#x is at file offset %#x, not congruent by its alignment %#x", p.Vaddr, p.Off, p.Align)
			}
		}
		// The changed bytes, in regions: a run of changes with gaps of less
		// than 8 bytes. Each of the five words is a region of at most 16 bytes
		// (two may share one).
		var regions [][2]int
		for i := range before {
			if a[i] == before[i] {
				continue
			}
			if n := len(regions); n > 0 && i-regions[n-1][1] < 8 {
				regions[n-1][1] = i
			} else {
				regions = append(regions, [2]int{i, i})
			}
		}
		for _, r := range regions {
			if r[1]-r[0] >= 16 {
				t.Errorf("the user link changed the image's bytes %#x to %#x, more than one word", r[0], r[1])
			}
		}
		if len(regions) > 5 {
			t.Errorf("the user link changed %d regions of the image's bytes (%#x); five words are its to change", len(regions), regions)
		}
	})
}

// TestStaleBaseImageIsRefused: a user link whose objects were compiled
// against another version of a package the base image holds is refused
// (a stale base image), so the build links in full instead of running the
// program against the wrong package. Mutant: ft-stale-base-accepted.
func TestStaleBaseImageIsRefused(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		oldLib := filepath.Join(w.dir, "lib.a")
		kept := filepath.Join(w.dir, "lib-v1.a")
		if err := os.Rename(oldLib, kept); err != nil {
			t.Fatal(err)
		}
		image, table := w.baseImage("base", "ex/lib="+kept)
		user, stats := w.userLink("fresh", image, table)
		if stats["packages_loaded"] != 1 {
			t.Errorf("a user link of main against an image with ex/lib loaded %d packages, not main alone", stats["packages_loaded"])
		}
		if got := w.outcome(user); !strings.Contains(got, "init [lib] [main]") {
			t.Errorf("the user link against an image that holds ex/lib printed\n%s", got)
		}
		w.compileProgram(strings.Replace(baseLib, "const Version = 1", "const Version = 2\n\nfunc More() int { return Version }", 1))
		out, err := w.try(w.patched, "-o", filepath.Join(w.dir, "stale"), "-importcfg", w.cfg, "-buildmode=exe", "-buildid=b", "-s", "-w",
			"-ergouser="+table, "-ergobase="+image, filepath.Join(w.dir, "main.a"))
		if err == nil || !strings.Contains(out, "stale base image") {
			t.Errorf("a user link against an image of another ex/lib: err %v\n%s", err, out)
		}
	})
}

// TestUserLinkLoadsOnlyTheProgram is the counted guard of the user link's
// work (plan §3.6): at two program sizes, a main alone and a main with its
// library, the user link loads the program's own packages and none of the
// base's, however many the base holds, and writes the program's module,
// never the image: its bytes written stay under the static executable's
// size while it clones the whole image. Mutant: ft-base-image-copied (the
// merge writes the image's bytes instead of cloning them).
func TestUserLinkLoadsOnlyTheProgram(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		static, err := os.Stat(w.link(w.stock, "static", "-s", "-w"))
		if err != nil {
			t.Fatal(err)
		}
		image, table := w.baseImage("base")
		_, two := w.userLink("two", image, table)
		libImage, libTable := w.baseImage("base-lib", "ex/lib="+filepath.Join(w.dir, "lib.a"))
		_, one := w.userLink("one", libImage, libTable)
		if one["packages_loaded"] != 1 || two["packages_loaded"] != 2 {
			t.Errorf("packages loaded: %d with ex/lib in the image (want 1), %d without (want 2), of %d standard packages", one["packages_loaded"], two["packages_loaded"], len(w.std))
		}
		if one["from_base"] == 0 || two["from_base"] == 0 {
			t.Errorf("no symbol taken from the base: %v %v", one, two)
		}
		for name, stats := range map[string]map[string]int{"one": one, "two": two} {
			if stats["bytes_written"] == 0 || int64(stats["bytes_written"]) >= static.Size() {
				t.Errorf("%s: the user link wrote %d bytes; the static executable is %d", name, stats["bytes_written"], static.Size())
			}
			if int64(stats["bytes_cloned"]) <= static.Size() {
				t.Errorf("%s: the user link cloned %d bytes, less than the static executable (%d)", name, stats["bytes_cloned"], static.Size())
			}
		}
	})
}

// TestUserLinkRefusesWithoutAClone: where the output's file system cannot
// clone the image (tmpfs), the user link fails with the refusal the build
// reads (it then links in full) and leaves no file: it never writes a copy
// of the image. Mutant: ft-noclone-copies (the merge copies the image when
// the clone fails).
func TestUserLinkRefusesWithoutAClone(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		dir := noCloneDir(t)
		w := newBaseWork(t, goarch, baseLib)
		image, table := w.baseImage("base")
		out := filepath.Join(dir, "user")
		msg, err := w.try(w.patched, "-o", out, "-importcfg", w.cfg, "-buildmode=exe", "-buildid=b", "-s", "-w",
			"-ergouser="+table, "-ergobase="+image, filepath.Join(w.dir, "main.a"))
		if err == nil || !strings.Contains(msg, "the file system cannot clone the base image") {
			t.Errorf("a user link onto tmpfs: err %v\n%s", err, msg)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("the refused user link left %v", entries)
		}
	})
}

// TestUserLinkSharesTheImage: on a file system that clones, a user link's
// executable holds on disk only the blocks it wrote; the rest it shares
// with the image. Its own blocks are at most twice the static executable's
// size (the disk bound of FT11b r2), read with FIEMAP. Mutant:
// ft-base-image-copied.
func TestUserLinkSharesTheImage(t *testing.T) {
	forBaseArches(t, func(t *testing.T, goarch string) {
		w := newBaseWork(t, goarch, baseLib)
		static, err := os.Stat(w.link(w.stock, "static", "-s", "-w"))
		if err != nil {
			t.Fatal(err)
		}
		image, table := w.baseImage("base")
		user, _ := w.userLink("user", image, table)
		own, err := ownBytes(user)
		if err != nil {
			t.Fatal(err)
		}
		if own > 2*static.Size() {
			t.Errorf("the user link's executable holds %d bytes of its own; the static executable is %d", own, static.Size())
		}
	})
}
