package toolchain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The shared IR compiler root (SHARED-IRC; owner q16, orchestrator
// 2026-11-20). The patched compile is a host artifact of its key alone, so
// every process of the host, a Go test's too, takes it from one root:
//
//	<irc>/toolchain/<release>.<goos>-<goarch>/patched-<key>/   the entry
//	<irc>/toolchain/<release>.<goos>-<goarch>/patched-<key>/hold   its hold (a process's)
//	<irc>/toolchain/<release>.<goos>-<goarch>/used/patched-<key>   its last use
//
// It is the one written exception to the rule that a Go test builds in a
// cache of its own (docs/tooling.md, Emission cache bound), and it is
// earned by these:
//
//   - The key covers every input of the binary (ircInputs): the patch's
//     digest, the release, the release's whole tree by content (every
//     file and link, so one release copied to another path is one entry
//     and an edit to any of its files is another), the host, and every
//     GO*/CGO_* variable the build still sees that is not a location (an
//     unknown one is hashed and named in the manifest and the build's
//     note). The tree is hashed once per root and source: a memo under the
//     root remembers it (cachedTreeDigest).
//   - The entry is the compile and its manifest and hold, and nothing
//     that points into a release: that much is the same for every release
//     of the key's content, so it can be shared by all of them. A GOROOT
//     of it is a view of one release, the release with that compile: a
//     farm of links into that release, made under the cache that holds
//     it (PatchConfig.ReleaseRoot), never under this root. A temporary
//     cache takes its view with it and leaves the entry whole, and a
//     view's compile link is to the entry, which a process's hold keeps
//     from going while it runs.
//   - An entry proves itself: it is built beside the root and renamed in,
//     with a manifest of its key, its inputs and each file's digest; a
//     reader takes it only when the manifest's key is its own and, once a
//     process, each file has its digest. Anything else is a miss that
//     rebuilds and replaces the entry, and says so.
//   - An entry is read-only after the rename, and only Patch writes under
//     the root.
//   - One builder at a time for a release and host (the lock file).
//   - The root keeps the ircKeep entries used last, and always the one a
//     build just made (evict). An entry a process takes stays as it is
//     until that process ends: eviction skips it, and an entry that does
//     not prove itself is not replaced under it either (Patch fails,
//     naming the entry, and the next process replaces it). So of the
//     entries no process holds a root keeps the ircKeep used last; a held
//     entry is kept in addition, and the next eviction after its process
//     ends removes it once it is past that keep.
//
// ERGO_IRSPIKE_* still name another compile for the IR tests.

// IRCVariable names the shared IR compiler root, as ERGO_CACHE names the
// emission cache. It is a location: it moves the artifact, not an answer.
const IRCVariable = "ERGO_IRC"

// IRCRoot is $ERGO_IRC when it is set (absolute, or an error), else
// os.UserCacheDir()/ergo/irc.
func IRCRoot(getenv func(string) string) (string, error) {
	if dir := getenv(IRCVariable); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", fmt.Errorf("%s=%q is not absolute", IRCVariable, dir)
		}
		return dir, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("no shared IR compiler root: %w (set %s)", err, IRCVariable)
	}
	return filepath.Join(base, "ergo", "irc"), nil
}

// ircKeep is how many entries a root keeps for a release and host, of
// the entries no process holds.
const ircKeep = 8

// buildEnvLocations are the GO*/CGO_* variables the compile's build sees
// that change no byte of it: where Go keeps or reports things. Every
// other one it sees is in the key (runBuildCompile sets or removes the
// rest).
var buildEnvLocations = []string{
	"GOCACHE", "GOTMPDIR", "GOCOVERDIR", "GOPATH", "GOTELEMETRY", "GOTELEMETRYDIR",
	"GOMAXPROCS", "GOMEMLIMIT", "GODEBUG", "GOTRACEBACK", "GOPROXY",
	"GOSUMDB", "GONOSUMDB", "GOPRIVATE", "GONOPROXY", "GOINSECURE", "GOVCS",
}

// buildEnvPinned are the variables runBuildCompile sets itself.
var buildEnvPinned = []string{"GOROOT", "GOTOOLCHAIN", "GOFLAGS", "GOWORK", "CGO_ENABLED", "GOMODCACHE", "GOENV"}

// ircInputs are the inputs of the patched compile of the release at
// source with the patch digest, by name, and the variables the build
// sees that no class names. The release is in as the digest of its tree,
// not its path: one release copied to another path is one compile, and a
// change to any of its files is another. root remembers the digest
// (cachedTreeDigest), so only the first call for a source there reads the
// release's tree.
func ircInputs(root, source, release, digest string, environ []string) (map[string]string, []string, error) {
	goCmd, err := fileDigest(filepath.Join(source, "bin", "go"+exe()))
	if err != nil {
		return nil, nil, err
	}
	tree, err := cachedTreeDigest(root, source, release, goCmd)
	if err != nil {
		return nil, nil, err
	}
	in := map[string]string{
		"schema":  patchedSchema,
		"patch":   digest,
		"release": release,
		"tree":    tree,
		"go":      goCmd,
		"host":    hostTools(),
	}
	var unknown []string
	for _, kv := range buildEnviron(environ, nil) {
		name, value, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(name, "GO") && !strings.HasPrefix(name, "CGO_") {
			continue
		}
		if slices.Contains(buildEnvLocations, name) || slices.Contains(buildEnvPinned, name) {
			continue
		}
		in["env "+name] = value
		unknown = append(unknown, name)
	}
	slices.Sort(unknown)
	return in, unknown, nil
}

// treeDigestFiles counts the release files releaseDigest has read in this
// process (links are not files it hashes). The read-once test counts it.
var treeDigestFiles atomic.Int64

// treeMemo is a release tree digest as a root remembers it: the source's
// absolute path, its VERSION line and its go command name the tree.
type treeMemo struct {
	Schema  string `json:"schema"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Go      string `json:"go"`
	Tree    string `json:"tree"`
}

const treeMemoSchema = "ergo-irc-tree-1"

// cachedTreeDigest is the digest of the release tree at source, read from
// root's memo when root has one for the source's absolute path, VERSION and
// go command, else hashed and remembered there. Those three are the cheap
// identity the path-keyed compile had: an edit in place to a release whose
// go command is unchanged is not seen after its memo is written, and a new
// path or a changed go command is hashed. A memo that does not read or is
// another tree's is a miss; failing to write one is only a hash to pay
// again, never an error. A root that is not absolute keeps no memo.
func cachedTreeDigest(root, source, version, goCmd string) (string, error) {
	name := treeMemoName(source, version, goCmd)
	if filepath.IsAbs(root) {
		if data, err := os.ReadFile(filepath.Join(root, "trees", name)); err == nil {
			var m treeMemo
			if json.Unmarshal(data, &m) == nil && m.Schema == treeMemoSchema &&
				m.Path == source && m.Version == version && m.Go == goCmd {
				return m.Tree, nil
			}
		}
	}
	tree, err := releaseDigest(source)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(root) {
		writeTreeMemo(root, name, treeMemo{
			Schema: treeMemoSchema, Path: source, Version: version, Go: goCmd, Tree: tree,
		})
	}
	return tree, nil
}

// treeMemoName is the file name of one tree's memo: the sha256 of its
// identity, so two trees never name one file by accident.
func treeMemoName(source, version, goCmd string) string {
	sum := sha256.Sum256([]byte(source + "\x00" + version + "\x00" + goCmd))
	return hex.EncodeToString(sum[:]) + ".json"
}

// writeTreeMemo writes m beside its place and renames it in: a reader sees
// the whole memo or none, and a failed write only means the next caller
// hashes the tree again.
func writeTreeMemo(root, name string, m treeMemo) {
	dir := filepath.Join(root, "trees")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	data, err := json.Marshal(m)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "tmp-"+name)
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), filepath.Join(dir, name)) != nil {
		os.Remove(tmp.Name())
	}
}

// releaseDigest is the sha256 of the release tree at root by content:
// one line per file and link, in slash-path order — the file's digest or
// the link's target digest — so two releases with the same files at
// different paths have the same digest and a change to any of them has
// another. The files are read in parallel; the lines are hashed in name
// order, so the digest does not depend on the host's scheduling.
func releaseDigest(root string) (string, error) {
	type entry struct {
		name string
		path string
		link bool
	}
	var entries []entry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		entries = append(entries, entry{filepath.ToSlash(rel), path, d.Type()&fs.ModeSymlink != 0})
		return nil
	})
	if err != nil {
		return "", err
	}
	slices.SortFunc(entries, func(a, b entry) int { return strings.Compare(a.name, b.name) })
	kind := make([]string, len(entries))
	digests := make([]string, len(entries))
	errs := make([]error, len(entries))
	workers := min(runtime.GOMAXPROCS(0), len(entries))
	if workers < 1 {
		workers = 1
	}
	var wg sync.WaitGroup
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < len(entries); i += workers {
				e := entries[i]
				if e.link {
					target, err := os.Readlink(e.path)
					if err != nil {
						errs[i] = err
						continue
					}
					sum := sha256.Sum256([]byte(target))
					kind[i], digests[i] = "link", hex.EncodeToString(sum[:])
					continue
				}
				sum, err := fileDigest(e.path)
				if err != nil {
					errs[i] = err
					continue
				}
				treeDigestFiles.Add(1)
				kind[i], digests[i] = "file", sum
			}
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return "", err
	}
	h := sha256.New()
	for i, e := range entries {
		fmt.Fprintf(h, "%s %s  %s\n", kind[i], digests[i], e.name)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// keyOf is the key of inputs.
func keyOf(in map[string]string) string {
	var k keyer
	for _, name := range slices.Sorted(mapKeys(in)) {
		k.add(name, in[name])
	}
	return k.sum()
}

// manifest is what an entry says of itself.
type manifest struct {
	Key    string            `json:"key"`
	Inputs map[string]string `json:"inputs"`
	// Files are the entry's regular files by slash path, with their
	// sha256; a link (to the release) is keyed by the release's inputs.
	Files map[string]string `json:"files"`
}

const manifestName = "manifest.json"

// holdName is the file in an entry whose shared lock says a process has
// taken the entry, and whose exclusive lock eviction and replacement take
// before they remove it (lock_unix.go).
const holdName = "hold"

// writeManifest writes the manifest of the entry built at dir.
func writeManifest(dir, key string, in map[string]string) error {
	m := manifest{Key: key, Inputs: in, Files: map[string]string{}}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		sum, err := fileDigest(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		m.Files[filepath.ToSlash(rel)] = sum
		return nil
	})
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, manifestName), data, 0o444)
}

// verified remembers the entries whose files this process checked.
var verified sync.Map

// entryProblem is why the entry at dir is not the artifact of key, or
// "" when it is: its manifest names key, its compile is there, and (once
// a process) every file it lists has its digest and the compile is among
// them.
func entryProblem(dir, key string) string {
	if _, err := os.Lstat(dir); err != nil {
		return "not built yet"
	}
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return "it has no manifest"
	}
	var m manifest
	if json.Unmarshal(data, &m) != nil {
		return "its manifest does not read"
	}
	if m.Key != key {
		return "its manifest names another key"
	}
	info, err := os.Stat(filepath.Join(dir, compileName()))
	if err != nil || !info.Mode().IsRegular() {
		return "its compile is missing"
	}
	if _, ok := verified.Load(dir); ok {
		return ""
	}
	compile := compileName()
	if m.Files[compile] == "" {
		return "its manifest lists no compile"
	}
	for _, name := range slices.Sorted(mapKeys(m.Files)) {
		sum, err := fileDigest(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil || sum != m.Files[name] {
			return name + " is not the file its manifest lists"
		}
	}
	verified.Store(dir, true)
	return ""
}

// readOnly takes the write bits off every file and folder under dir
// (links are left alone).
func readOnly(dir string) error {
	var dirs []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			dirs = append(dirs, path)
		case d.Type().IsRegular():
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.Chmod(path, info.Mode().Perm()&^0o222)
		}
		return nil
	})
	if err != nil {
		return err
	}
	// The folders last, the deepest first: a folder without write bits
	// takes no chmod of its entries' names.
	slices.Reverse(dirs)
	for _, d := range dirs {
		if err := os.Chmod(d, 0o555); err != nil {
			return err
		}
	}
	return nil
}

// removeEntry removes a read-only entry: its folders get their write bits
// back first.
func removeEntry(dir string) error {
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(path, 0o755)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// usedOnce remembers the entries this process marked used.
var usedOnce sync.Map

// markUsed records now as the last use of the entry named name in dir,
// once a process.
func markUsed(dir, name string) {
	if _, done := usedOnce.LoadOrStore(filepath.Join(dir, name), true); done {
		return
	}
	used := filepath.Join(dir, "used")
	if os.MkdirAll(used, 0o755) != nil {
		return
	}
	mark := filepath.Join(used, name)
	now := time.Now()
	if os.Chtimes(mark, now, now) != nil {
		if f, err := os.Create(mark); err == nil {
			f.Close()
		}
	}
}

// entryHold is this process's hold on one entry: the open file whose
// shared lock excludes the entry's removal (lock_unix.go), or the entry's
// hold file opened alone where the platform has no lock (lock_other.go).
type entryHold struct{ f *os.File }

func (h *entryHold) release() { h.f.Close() }

// held remembers the entries this process holds: one hold per entry, for
// as long as the process runs.
var held sync.Map

// takeHold makes this process hold the entry at dir/name, and reports
// whether it took the hold now (false: it held the entry already). It
// fails with fs.ErrNotExist when the entry is not there.
func takeHold(dir, name string) (fresh bool, err error) {
	path := filepath.Join(dir, name)
	if _, ok := held.Load(path); ok {
		return false, nil
	}
	h, err := acquireHold(dir, name)
	if err != nil {
		return false, err
	}
	if _, loaded := held.LoadOrStore(path, h); loaded {
		h.release()
		return false, nil
	}
	return true, nil
}

// retakeHold makes this process hold the entry a build just made at
// dir/name: the hold it had is on the entry that build replaced, which is
// gone. A hold on this entry is kept.
func retakeHold(dir, name string) error {
	path := filepath.Join(dir, name)
	if h, ok := held.Load(path); ok {
		was, errWas := h.(*entryHold).f.Stat()
		now, errNow := os.Stat(filepath.Join(path, holdName))
		if errWas == nil && errNow == nil && os.SameFile(was, now) {
			return nil
		}
	}
	dropHold(dir, name)
	_, err := takeHold(dir, name)
	return err
}

// dropHold releases this process's hold on the entry at dir/name, if it
// has one. Patch does when it rebuilds the entry (retakeHold); a test
// does to stand for a process that ends.
func dropHold(dir, name string) {
	if h, ok := held.LoadAndDelete(filepath.Join(dir, name)); ok {
		h.(*entryHold).release()
	}
}

// maxPatchedWorkBytes is the default byte cap across dir/work/* during
// cache trim (4 GiB).
const maxPatchedWorkBytes int64 = 4 << 30

// evict removes, from dir, the entries past the keep used last, never
// keep's own, and never one a process holds: an entry a process took stays
// until that process ends, so the root may keep more than n. It also
// trims dir/work to maxPatchedWorkBytes and sweeps orphaned work/<name>
// directories. The caller holds dir's lock.
func evict(dir, keep string, n int) error {
	return evictWithWorkCap(dir, keep, n, maxPatchedWorkBytes)
}

func evictWithWorkCap(dir, keep string, n int, maxWorkBytes int64) error {
	var errs []error
	if err := trimPatchedWork(dir, keep, maxWorkBytes); err != nil {
		errs = append(errs, err)
	}
	names, err := filepath.Glob(filepath.Join(dir, "patched-*"))
	if err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	type entry struct {
		name string
		at   time.Time
	}
	var entries []entry
	for _, path := range names {
		name := filepath.Base(path)
		if name == keep {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, "used", name))
		if err != nil {
			info, err = os.Stat(path)
		}
		if err != nil {
			continue
		}
		entries = append(entries, entry{name, info.ModTime()})
	}
	// Newest use first; equal times by name, so the order is the same on
	// every host.
	slices.SortFunc(entries, func(a, b entry) int {
		if c := b.at.Compare(a.at); c != 0 {
			return c
		}
		return strings.Compare(a.name, b.name)
	})
	for i, e := range entries {
		if i < n-1 {
			continue
		}
		release, free, err := freeHold(dir, e.name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !free {
			release() // a process holds it: it goes at a later eviction
			continue
		}
		errs = append(errs, removeEntry(filepath.Join(dir, e.name)))
		errs = append(errs, os.RemoveAll(filepath.Join(dir, "work", e.name)))
		os.Remove(filepath.Join(dir, "used", e.name))
		release()
	}
	return errors.Join(errs...)
}

// trimPatchedWork sweeps dir/work alongside cache trim: any work/<name>
// whose matching dir/<name> does not exist (and whose entry lock is not
// held) is removed immediately, and remaining unlocked work/<name> trees
// (never keep's own) are evicted oldest-first by used/<name> mtime until
// total work/ bytes are at or below maxBytes.
func trimPatchedWork(dir, keep string, maxBytes int64) error {
	workDir := filepath.Join(dir, "work")
	des, err := os.ReadDir(workDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	type workEntry struct {
		name string
		path string
		size int64
		at   time.Time
	}
	var candidates []workEntry
	var total int64
	var errs []error
	for _, de := range des {
		name := de.Name()
		workPath := filepath.Join(workDir, name)
		if _, statErr := os.Lstat(filepath.Join(dir, name)); errors.Is(statErr, fs.ErrNotExist) {
			release, workFree, err := freeHold(dir, name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if workFree {
				errs = append(errs, removeEntry(workPath))
				os.Remove(filepath.Join(dir, "used", name))
				release()
				continue
			}
			release()
		}
		size, err := dirBytes(workPath)
		if err != nil {
			errs = append(errs, err)
		}
		total += size
		if keep != "" && name == keep {
			continue
		}
		info, err := os.Stat(filepath.Join(dir, "used", name))
		if err != nil {
			info, err = os.Stat(filepath.Join(dir, name))
		}
		if err != nil {
			info, err = os.Stat(workPath)
		}
		var at time.Time
		if err == nil {
			at = info.ModTime()
		}
		candidates = append(candidates, workEntry{name: name, path: workPath, size: size, at: at})
	}
	if total <= maxBytes {
		return errors.Join(errs...)
	}
	// Oldest use first; equal times by reverse name, matching evict.
	slices.SortFunc(candidates, func(a, b workEntry) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		return strings.Compare(b.name, a.name)
	})
	for _, c := range candidates {
		if total <= maxBytes {
			break
		}
		release, workFree, err := freeHold(dir, c.name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !workFree {
			release()
			continue
		}
		err = removeEntry(c.path)
		release()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		total -= c.size
	}
	return errors.Join(errs...)
}

func dirBytes(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// PatchedWork is the writable folder of the view whose GOROOT is root
// (Patched.Root): what builds with that compile keep, such as the IR
// files' copies a -ergoir flag names or a Go build cache keyed by the
// compile. The entry itself is read-only and the view is a farm of links,
// so this folder is beside the view (work/<entry>), at the same path in
// each process (the go command keys a compile on its flags), under the
// cache that holds the release; it ends with that cache.
func PatchedWork(root string) string {
	entry := filepath.Dir(root)
	return filepath.Join(filepath.Dir(entry), "work", filepath.Base(entry))
}

// fileDigest is the sha256 of the file at path, in hex.
func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
