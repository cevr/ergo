package toolchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/pinset"
	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/toolchain/ir"
)

// The patched compile is the second artifact of the toolchain cache (owner
// q131, q136; plan-tier §1.4, IRT0b). Every ergo build compiles Ergo
// bodies through typed IR, which only the patched cmd/compile reads
// (-ergoir). ergo applies the patch that toolchain/ir/lock ports to the
// Go release a build runs, to that release's own source, and builds
// cmd/compile once:
//
//	<cache>/toolchain/<release>.<goos>-<goarch>/patched-<key>/compile  the compile
//
// key digests every input of the compile (ircInputs: the patch, the
// release's tree by content, the host, the build's environment), and the
// directory names the release and the host (compile is a host program for
// every target). It appears by one rename under the folder's lock, whole
// or not at all, with a manifest that proves it and read-only. Callers
// keep it in the host's shared root (irc.go, IRCRoot): the shared entry is
// the compile and nothing that can go, so it links into no release and
// names no release's path.
//
// A GOROOT of that compile is a view of one release with the compile in
// its tool directory: every other entry is a symbolic link to the
// release's own (the go command, the linker, the standard library), and
// the compile is a symbolic link to the shared entry's. A view points into
// one release, so it lives with that release, under the cache that holds
// it (<ReleaseRoot>/toolchain/<release>.<goos>-<goarch>/views/<source>/),
// never in the shared root: a temporary cache takes its view with it and
// leaves the shared entry whole (irc.go, TestIRCEntryOutlivesItsSource).
// A process's hold keeps the entry, and so the view's compile link, from
// going while it runs.
//
// The patched compile without -ergoir compiles exactly as the stock one
// does (stock equivalence, checked for every port by scripts/irport), and
// prints the stock -V=full line, so Go's build cache shares the standard
// library between them. A compile with -ergoir is keyed by its flag and its
// files: the direct path keys every compile on the compile's content.

// Patched is a Go release with ergo's patched compile.
type Patched struct {
	// Root is the GOROOT a build runs with: a view of the release, with
	// the patched compile in its tool directory.
	Root string
	// Go is Root's go command.
	Go string
	// Entry is the shared entry's folder: the patched compile with its
	// manifest and hold.
	Entry string
	// Release is the Go release, such as go1.27.4.
	Release string
	// Digest is the sha256 of the patch, as toolchain/ir/lock records it.
	Digest string
}

// PatchConfig is one patched compile.
type PatchConfig struct {
	// Cache is ergo's cache directory.
	Cache string
	// Source is the GOROOT of the pristine release, with its source.
	Source string
	// ReleaseRoot is ergo's cache root, where the release at Source lives
	// (a managed release is <ReleaseRoot>/toolchain/<release>.<goos>-
	// <goarch>/release). The per-source GOROOT view is made under it,
	// beside the release, so it ends with the cache that holds the
	// release.
	ReleaseRoot string
	// Log receives one line when the compile is built; nil is none.
	Log io.Writer

	// lock is the lock and patches; nil is toolchain/ir's (tests).
	lock fs.FS
	// Pins, when set, are the pin sets a tools set of the patched compile
	// is taken from (ToolsKey) instead of building it; nil builds it.
	Pins *pinset.Source

	// build builds cmd/compile; nil is buildCompile (tests).
	build func(source, overlay, out string) error
	// waiting runs when another build holds the lock (tests).
	waiting func()
}

// BuildNote begins the line Patch writes to PatchConfig.Log when it builds
// the compile: the first build in a cache, once per release and patch.
const BuildNote = "ergo: building the IR compiler for "

// patchedSchema versions the artifact's key: the second carries the
// entry's hold file (irc.go, holdName), the third is the compile alone (a
// source's GOROOT is a view under that source's cache), so entries of
// another layout are another key and never taken.
const patchedSchema = "ergo-ir-patched-3"

// Patch returns the release at c.Source with the patched compile, building
// the compile first when the cache does not hold it. A release that
// toolchain/ir/lock does not port is refused: ergo never patches a Go the
// patch was not ported to.
func Patch(c PatchConfig) (Patched, error) {
	l, err := c.locate()
	if err != nil {
		return Patched{}, err
	}
	source, release, port, inputs, unknown, key, dir, name, out, p := l.source, l.release, l.port, l.inputs, l.unknown, l.key, l.dir, l.name, l.out, l.p
	// What this process takes stays until it ends: the hold excludes the
	// entry's removal (evict, and the replacement below). It is taken
	// after the entry proves itself, so a damaged entry nobody holds is
	// still replaced; and taken again after a miss, for an entry that
	// went between the check and the hold.
	if entryProblem(out, key) == "" {
		fresh, err := takeHold(dir, name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Patched{}, err
		}
		if err == nil && (!fresh || entryProblem(out, key) == "") {
			// The view is per source, and may be another process's
			// (the entry is shared): made after the hold, so its compile
			// link cannot go while this process runs.
			if err := ensureView(c, l); err != nil {
				return Patched{}, err
			}
			markUsed(dir, name)
			return p, nil
		}
	}
	if !filepath.IsAbs(c.Cache) {
		return Patched{}, fmt.Errorf("toolchain cache %q is not absolute", c.Cache)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Patched{}, err
	}
	unlock, err := lock(filepath.Join(dir, "lock"), c.waiting)
	if err != nil {
		return Patched{}, err
	}
	defer unlock()
	problem := entryProblem(out, key)
	if problem == "" {
		// Another process built it while this one missed it, or waited on
		// the lock: the hold above, if any, is on the entry that is gone.
		if err := retakeHold(dir, name); err != nil {
			return Patched{}, err
		}
		if err := ensureView(c, l); err != nil {
			return Patched{}, err
		}
		markUsed(dir, name)
		return p, nil
	}
	// Under the lock no build runs: what an interrupted one left goes, and
	// so does an artifact whose release has gone.
	if locks {
		leftovers, _ := filepath.Glob(filepath.Join(dir, "tmp-*"))
		for _, path := range leftovers {
			removeEntry(path)
		}
	}
	// An entry that is there but does not prove itself is replaced, and
	// said so: never read, never kept. It is not replaced while a process
	// holds it -- that process executes its compile -- and the call fails
	// naming the entry instead: a wait would not end with that process.
	if _, err := os.Lstat(out); err == nil {
		release, free, err := freeHold(dir, name)
		if err != nil {
			return Patched{}, err
		}
		if !free {
			release()
			return Patched{}, heldEntryProblem(out, problem)
		}
		if c.Log != nil {
			fmt.Fprintf(c.Log, "ergo: replacing the IR compiler %s: %s\n", name, problem)
		}
		err = removeEntry(out)
		release()
		if err != nil {
			return Patched{}, err
		}
	}
	build := c.build
	if build == nil {
		build = buildCompile
	}
	if from, ok := c.toolsSet(release, port.digest); ok {
		build = func(_, _, out string) error { return copyExecutable(from, out) }
	} else if c.Log != nil {
		fmt.Fprintf(c.Log, "%s%s (once per Go release and patch; key %s in %s)\n", BuildNote, release, key[:20], dir)
		if len(unknown) > 0 {
			fmt.Fprintf(c.Log, "ergo: the IR compiler's key holds variables no class names: %s\n", strings.Join(unknown, ", "))
		}
	}
	tmp, err := os.MkdirTemp(dir, "tmp-")
	if err != nil {
		return Patched{}, err
	}
	err = buildCompileInto(tmp, source, port, build)
	if err == nil {
		// The entry's hold: a process takes the shared lock on it while it
		// uses the entry (lock_unix.go).
		err = os.WriteFile(filepath.Join(tmp, holdName), nil, 0o444)
	}
	if err == nil {
		err = writeManifest(tmp, key, inputs)
	}
	if err == nil {
		err = readOnly(tmp) // its folders 0555, its files without write bits
	}
	if err != nil {
		removeEntry(tmp)
		return Patched{}, fmt.Errorf("build the IR compiler for %s: %w", release, err)
	}
	if err := os.Rename(tmp, out); err != nil {
		removeEntry(tmp)
		if entryProblem(out, key) == "" {
			// Another build won the rename (no flock): take its entry.
			if err := retakeHold(dir, name); err != nil {
				return Patched{}, err
			}
			if err := ensureView(c, l); err != nil {
				return Patched{}, err
			}
			return p, nil
		}
		return Patched{}, err
	}
	verified.Store(out, true) // this process wrote and listed every file
	if err := retakeHold(dir, name); err != nil {
		return Patched{}, err
	}
	if err := ensureView(c, l); err != nil {
		return Patched{}, err
	}
	markUsed(dir, name)
	// The root keeps the entries used last, and always this one: the
	// current lock's (a removal that fails is left to the next build).
	evict(dir, name, ircKeep)
	return p, nil
}

// located is where Patch finds or puts the compile of c, and its key.
type located struct {
	source, release string
	port            port
	inputs          map[string]string
	unknown         []string
	key, dir, name  string
	out, view       string
	p               Patched
}

func (c PatchConfig) locate() (located, error) {
	source, err := filepath.Abs(c.Source)
	if err != nil {
		return located{}, err
	}
	if !filepath.IsAbs(c.ReleaseRoot) {
		return located{}, fmt.Errorf("release cache %q is not absolute", c.ReleaseRoot)
	}
	data, err := os.ReadFile(filepath.Join(source, "VERSION"))
	if err != nil {
		return located{}, fmt.Errorf("the Go at %s has no VERSION file: %w", source, err)
	}
	release, _, _ := strings.Cut(string(data), "\n")
	release = strings.TrimSpace(release)
	lockFS := c.lock
	if lockFS == nil {
		lockFS = ir.Files
	}
	port, err := portOf(lockFS, release)
	if err != nil {
		return located{}, err
	}
	inputs, unknown, err := ircInputs(c.Cache, source, release, port.digest, os.Environ())
	if err != nil {
		return located{}, err
	}
	key := keyOf(inputs)
	dir := Config{Cache: c.Cache, Version: release}.Dir()
	name := "patched-" + key[:20]
	out := filepath.Join(dir, name)
	view := viewDir(c.ReleaseRoot, source, release, name)
	p := Patched{Root: filepath.Join(view, "goroot"), Entry: out, Release: release, Digest: port.digest}
	p.Go = filepath.Join(p.Root, "bin", "go"+exe())
	return located{source, release, port, inputs, unknown, key, dir, name, out, view, p}, nil
}

// viewDir is the folder of the GOROOT view a source takes of an entry,
// under the cache that holds the release: one source has one view of each
// compile it uses, named by the entry's name, and the source's absolute
// path keeps sources of one content apart. Nothing here is in the shared
// root, so a source's view goes with its cache, not with the root.
func viewDir(releaseRoot, source, release, name string) string {
	sum := sha256.Sum256([]byte(source))
	version, goos, goarch := Config{Version: release}.platform()
	return filepath.Join(releaseRoot, "toolchain", version+"."+goos+"-"+goarch, "views", hex.EncodeToString(sum[:])[:16], name)
}

// ensureView makes the GOROOT view of the entry l took: the release at
// l.source with the entry's compile in its tool directory. The view is a
// folder of links under the cache that holds the release, made whole in a
// folder of its own and renamed in once per source and key; every later
// call is two stats. Its compile is a link to the entry's own, so a
// rebuild of the same key keeps it valid, and the hold keeps the entry
// from going while this process runs. A view that does not resolve is no
// process's (a process's entry is held, so its link resolves): it is
// replaced.
func ensureView(c PatchConfig, l located) error {
	goroot := filepath.Join(l.view, "goroot")
	if patchedReady(goroot) {
		return nil
	}
	base := filepath.Dir(l.view)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	// One maker of a source's views at a time; the fast path returned
	// above, so this is a miss.
	unlock, err := lock(filepath.Join(base, "lock"), nil)
	if err != nil {
		return err
	}
	defer unlock()
	if patchedReady(goroot) {
		return nil
	}
	if _, err := os.Lstat(l.view); err == nil {
		if err := removeEntry(l.view); err != nil {
			return err
		}
	}
	tmp, err := os.MkdirTemp(base, "tmp-")
	if err != nil {
		return err
	}
	err = linkRelease(l.source, filepath.Join(tmp, "goroot"), filepath.Join(l.out, compileName()))
	if err == nil {
		err = os.Rename(tmp, l.view)
	}
	if err != nil {
		removeEntry(tmp)
		if patchedReady(goroot) { // another process won without the lock
			return nil
		}
		return err
	}
	return nil
}

// PatchedState is what `ergo version` says of c's compile: its key, its
// entry's folder, and why the entry is not there to take ("" when it is: a
// hit; else Patch would build it).
func PatchedState(c PatchConfig) (key, entry, miss string, err error) {
	l, err := c.locate()
	if err != nil {
		return "", "", "", err
	}
	return l.key[:20], l.out, entryProblem(l.out, l.key), nil
}

// patchedReady reports whether goroot is a view whose release is still
// there and whose patched compile resolves: the two files a build runs
// before it can compile anything.
func patchedReady(goroot string) bool {
	info, err := os.Stat(filepath.Join(goroot, "pkg", "tool", hostTools(), "compile"+exe()))
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	info, err = os.Stat(filepath.Join(goroot, "bin", "go"+exe()))
	return err == nil && info.Mode().IsRegular()
}

func hostTools() string { return runtime.GOOS + "_" + runtime.GOARCH }

// compileName is the patched compile's file name in an entry.
func compileName() string { return "compile" + exe() }

// applyOverlay applies the port's patch to the release at source and
// writes the patched files and the build's overlay file under dir, which
// is the build's own input folder: the files are inputs of the compile,
// never files of what the build makes.
func applyOverlay(dir, source string, port port) (string, error) {
	applied, err := ApplyPatch(source, port.data)
	if err != nil {
		return "", err
	}
	if len(applied.Rejected) > 0 {
		return "", fmt.Errorf("%s does not apply to %s: %s", port.name, source, strings.Join(applied.Rejected, "; "))
	}
	overlay := map[string]string{}
	for _, name := range slices.Sorted(mapKeys(applied.Files)) {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(file, applied.Files[name], 0o644); err != nil {
			return "", err
		}
		overlay[filepath.Join(source, filepath.FromSlash(name))] = file
	}
	data, err := json.Marshal(struct{ Replace map[string]string }{overlay})
	if err != nil {
		return "", err
	}
	overlayFile := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlayFile, data, 0o644); err != nil {
		return "", err
	}
	return overlayFile, nil
}

// buildCompileInto builds the patched compile of the release at source at
// tmp, the staging entry, and leaves nothing else there: the patched files
// and the overlay are written in a folder of their own and removed when
// the build ends, so the entry holds the compile and no part of the
// release.
func buildCompileInto(tmp, source string, port port, build func(source, overlay, out string) error) error {
	inputs := filepath.Join(tmp, "inputs")
	if err := os.MkdirAll(inputs, 0o755); err != nil {
		return err
	}
	overlayFile, err := applyOverlay(inputs, source, port)
	if err != nil {
		return err
	}
	defer os.RemoveAll(inputs)
	return build(source, overlayFile, filepath.Join(tmp, compileName()))
}

// patchInto applies the port's patch to the release at source, writes the
// patched files under tmp/inputs, links the release into tmp/goroot and
// builds the patched compile into it. It makes a whole GOROOT (the pins
// producer's tools set), not a shared entry, which buildCompileInto makes.
func patchInto(tmp, source string, port port, build func(source, overlay, out string) error) error {
	inputs := filepath.Join(tmp, "inputs")
	if err := os.MkdirAll(inputs, 0o755); err != nil {
		return err
	}
	overlayFile, err := applyOverlay(inputs, source, port)
	if err != nil {
		return err
	}
	goroot := filepath.Join(tmp, "goroot")
	if err := linkRelease(source, goroot, ""); err != nil {
		return err
	}
	return build(source, overlayFile, filepath.Join(goroot, "pkg", "tool", hostTools(), "compile"+exe()))
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// linkRelease makes goroot the release at source, every entry a symbolic
// link to the release's, except the host tool directory's compile: a
// symbolic link to compile when it is not "", else left for the build to
// write.
func linkRelease(source, goroot, compile string) error {
	keep := []string{"pkg", filepath.Join("pkg", "tool"), filepath.Join("pkg", "tool", hostTools())}
	var walk func(rel string) error
	walk = func(rel string) error {
		if err := os.MkdirAll(filepath.Join(goroot, rel), 0o755); err != nil {
			return err
		}
		entries, err := os.ReadDir(filepath.Join(source, rel))
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := filepath.Join(rel, e.Name())
			switch {
			case slices.Contains(keep, name):
				if err := walk(name); err != nil {
					return err
				}
			case name == filepath.Join("pkg", "tool", hostTools(), "compile"+exe()):
				if compile != "" {
					if err := os.Symlink(compile, filepath.Join(goroot, name)); err != nil {
						return err
					}
				}
			default:
				if err := os.Symlink(filepath.Join(source, name), filepath.Join(goroot, name)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk("")
}

// buildCompile builds the release's cmd/compile, with the overlay's
// patched files, into out: the release's own go command, for the host,
// with cgo off and no flags of the user's. Go's build cache keeps every
// package the patch leaves alone. The module cache is a new directory: the
// go command refuses an overlay of a file under GOMODCACHE, and a release
// that Go's toolchain switch installed lies there.
func buildCompile(source, overlay, out string) error {
	return buildCompileFor("", "")(source, overlay, out)
}

// buildCompileFor is buildCompile for the host goos/goarch; empty is this
// host. A tools set for another host is cross-built (ProduceTools).
func buildCompileFor(goos, goarch string) func(source, overlay, out string) error {
	return func(source, overlay, out string) error {
		var target []string
		if goos != "" {
			target = []string{"GOOS=" + goos, "GOARCH=" + goarch}
		}
		return runBuildCompile(source, overlay, out, target)
	}
}

// buildEnviron is the environment the compile's build runs in, but its
// GOROOT and GOMODCACHE: environ without the variables that would change
// what it builds, which are set (no flags of the user's, no go env file,
// cgo off) or, for target, the cross-build's. GOGC goes too: the compile
// of cmd/compile/internal/ssa runs at Go's default pace, since a caller's
// high percent grows its heap past a memory bound the caller set. GOGC=400
// under a 2 GiB RLIMIT_DATA failed with "runtime: cannot allocate memory"
// (merge tier at fca9f4f96, TestDenseAgreesWithModel), and the same build
// at the default pace passes. GOMEMLIMIT stays: a limit only makes the
// collector work harder. The shared root keys what is left (ircInputs).
func buildEnviron(environ, target []string) []string {
	env := slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains([]string{"GOROOT", "GOTOOLCHAIN", "GOFLAGS", "GOWORK", "GOOS", "GOARCH", "GOAMD64", "GOARM64", "GOEXPERIMENT", "CGO_ENABLED", "GOMODCACHE", "GOGC", "GOENV"}, name)
	})
	env = append(env, "GOTOOLCHAIN=local", "GOFLAGS=", "GOWORK=off", "CGO_ENABLED=0", "GOENV=off")
	return append(env, target...)
}

func runBuildCompile(source, overlay, out string, target []string) error {
	cmd := exec.Command(filepath.Join(source, "bin", "go"+exe()), "build", "-trimpath", "-overlay="+overlay, "-o", out, "cmd/compile")
	cmd.Dir = filepath.Join(source, "src")
	cmd.Env = append(buildEnviron(os.Environ(), target), "GOROOT="+source, "GOMODCACHE="+filepath.Join(filepath.Dir(overlay), "modcache"))
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stderr, &stderr
	stage.Add(stage.GoCommands, 1)
	stage.Add(stage.Processes, 1)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build cmd/compile: %v\n%s", err, stderr.String())
	}
	return nil
}

// SourceOf is the GOROOT of the release t runs: the managed release, or
// what the go command reports in a module whose go.mod is goMod, kept
// under cache. A build's go command runs in the generated module, so
// Go's toolchain switch (GOTOOLCHAIN) picks there the release the build
// would have run. The probe's go.mod adds a toolchain line naming Version
// (the release the lock ports), as the repository's go.mod does: a go on
// PATH older than it switches to it when GOTOOLCHAIN allows, where the go
// line alone ("go 1.27") switched a go1.26 to go1.27.0, which has no port.
// A go newer than Version, or GOTOOLCHAIN=local, keeps its own release.
func SourceOf(t Toolchain, cache string, goMod []byte) (string, error) {
	if t.Root != "" {
		return t.Root, nil
	}
	goMod = withToolchain(goMod)
	sum := sha256.Sum256(goMod)
	probe := filepath.Join(cache, "toolchain", "probe-"+hex.EncodeToString(sum[:])[:16])
	if data, err := os.ReadFile(filepath.Join(probe, "go.mod")); err != nil || !bytes.Equal(data, goMod) {
		if err := os.MkdirAll(probe, 0o755); err != nil {
			return "", err
		}
		tmp, err := os.CreateTemp(probe, "tmp-")
		if err != nil {
			return "", err
		}
		_, err = tmp.Write(goMod)
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Chmod(tmp.Name(), 0o644)
		}
		if err == nil {
			err = os.Rename(tmp.Name(), filepath.Join(probe, "go.mod"))
		}
		if err != nil {
			os.Remove(tmp.Name())
			return "", err
		}
	}
	// The answer is kept under the go command's identity, so a build
	// after the first starts no go command (compile-speed CS10).
	key := probeKey(t.Go)
	known := filepath.Join(probe, "goroot-"+key)
	if data, err := os.ReadFile(known); key != "" && err == nil {
		root := string(data)
		if info, err := os.Stat(filepath.Join(root, "bin", "go"+exe())); err == nil && !info.IsDir() {
			return root, nil
		}
	}
	cmd := exec.Command(t.Go, "env", "GOROOT")
	cmd.Dir = probe
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stage.Add(stage.GoCommands, 1)
	stage.Add(stage.Processes, 1)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s env GOROOT: %v: %s", t.Go, err, strings.TrimSpace(stderr.String()))
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return "", fmt.Errorf("%s env GOROOT is empty", t.Go)
	}
	if key == "" {
		return root, nil
	}
	if tmp, err := os.CreateTemp(probe, "tmp-"); err == nil {
		_, err = tmp.WriteString(root)
		if cerr := tmp.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), known)
		}
		if err != nil {
			os.Remove(tmp.Name())
		}
	}
	return root, nil
}

// withToolchain is goMod with a toolchain line naming Version, unless it
// names one already.
func withToolchain(goMod []byte) []byte {
	for _, line := range strings.Split(string(goMod), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "toolchain ") {
			return goMod
		}
	}
	out := append([]byte(nil), goMod...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	return append(out, "\ntoolchain "+Version+"\n"...)
}

// probeKey keys a go command's GOROOT answer on what chooses it: the
// command's file and its status, the go.env beside it, the go variables
// of the environment and the user's go env file. Any change asks the go
// command again; "" when the key cannot be made, and then nothing is kept.
func probeKey(goCmd string) string {
	h := sha256.New()
	path, err := exec.LookPath(goCmd)
	if err == nil {
		path, err = filepath.Abs(path)
	}
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	var info os.FileInfo
	if err == nil {
		info, err = os.Stat(path)
	}
	if err != nil {
		return ""
	}
	fmt.Fprintf(h, "go %s %d %d\n", path, info.Size(), info.ModTime().UnixNano())
	goEnv, _ := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(path)), "go.env"))
	fmt.Fprintf(h, "go.env %q\n", goEnv)
	var vars []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GO") || strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			vars = append(vars, kv)
		}
	}
	slices.Sort(vars)
	fmt.Fprintf(h, "env %q\n", vars)
	envFile := os.Getenv("GOENV")
	if envFile == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			envFile = filepath.Join(dir, "go", "env")
		}
	}
	if envFile != "" && envFile != "off" {
		data, _ := os.ReadFile(envFile)
		fmt.Fprintf(h, "GOENV %q\n", data)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// LockPorts are the releases toolchain/ir/lock ports and the digests of
// the patches it ports them to: what names this tool's shared IR
// compilers and managed releases in the store (internal/store, Head).
func LockPorts() (releases, patches []string) {
	data, err := fs.ReadFile(ir.Files, "lock")
	if err != nil {
		return nil, nil
	}
	digests := map[string]string{}
	var ported [][2]string
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "patch":
			digests[f[1]] = strings.TrimPrefix(f[2], "sha256:")
		case len(f) == 3 && f[0] == "port":
			ported = append(ported, [2]string{f[1], f[2]})
		}
	}
	for _, p := range ported {
		releases = append(releases, p[0])
		if d := digests[p[1]]; d != "" && !slices.Contains(patches, d) {
			patches = append(patches, d)
		}
	}
	return releases, patches
}

// port is the patch toolchain/ir/lock ports to one release.
type port struct {
	name, digest string
	data         []byte
}

// portOf reads the lock: the port line of release, and the patch it names,
// whose content must be the lock's digest.
func portOf(lockFS fs.FS, release string) (port, error) {
	data, err := fs.ReadFile(lockFS, "lock")
	if err != nil {
		return port{}, err
	}
	digests := map[string]string{}
	var name string
	var ported []string
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "patch":
			digests[f[1]] = strings.TrimPrefix(f[2], "sha256:")
		case len(f) == 3 && f[0] == "port":
			ported = append(ported, f[1])
			if f[1] == release {
				name = f[2]
			}
		}
	}
	if name == "" {
		want := Version
		if !slices.Contains(ported, want) && len(ported) > 0 {
			want = ported[len(ported)-1]
		}
		return port{}, fmt.Errorf("Go %s has no port of the IR compiler patch (toolchain/ir/lock ports %s); build with one of those: unset ERGO_GO (ergo installs %s), let the go command switch to it (GOTOOLCHAIN=auto), or install it with `go install golang.org/dl/%s@latest && %s download` and set ERGO_GO=$(go env GOPATH)/bin/%s", release, strings.Join(ported, ", "), Version, want, want, want)
	}
	patch, err := fs.ReadFile(lockFS, name)
	if err != nil {
		return port{}, err
	}
	sum := sha256.Sum256(patch)
	digest := hex.EncodeToString(sum[:])
	if digests[name] != digest {
		return port{}, fmt.Errorf("toolchain/ir/lock does not lock %s at its content (sha256:%s)", name, digest)
	}
	return port{name: name, digest: digest, data: patch}, nil
}

// keyer hashes named fields, each length-prefixed.
type keyer struct{ buf bytes.Buffer }

func (k *keyer) add(name, value string) {
	fmt.Fprintf(&k.buf, "%d:%s%d:%s", len(name), name, len(value), value)
}

func (k *keyer) sum() string {
	s := sha256.Sum256(k.buf.Bytes())
	return hex.EncodeToString(s[:])
}
