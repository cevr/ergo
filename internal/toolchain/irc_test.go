package toolchain

import (
	"bytes"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// ircDir is a test's root for patched compiles: a folder of its own whose
// read-only entries get their write bits back before the test's cleanup
// removes it.
func ircDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				os.Chmod(path, 0o755)
			}
			return nil
		})
	})
	return dir
}

// entryOf is the shared entry folder of a patched GOROOT.
func entryOf(p Patched) string { return p.Entry }

// releaseEntry drops this process's hold on p's entry, as the end of the
// process that took it would.
func releaseEntry(p Patched) {
	entry := entryOf(p)
	dropHold(filepath.Dir(entry), filepath.Base(entry))
}

// TestSharedEntryProvesItself: an entry is taken only when its manifest
// names the key and each file has its digest (once a process); a missing
// manifest or a changed file is a miss that rebuilds and replaces the
// entry, and the build says so; an entry is read-only. Mutants it alone
// catches: irc-digest-unchecked, irc-reads-without-manifest
// (internal/toolchain/testdata/mutants.json).
func TestSharedEntryProvesItself(t *testing.T) {
	if !holds {
		t.Skip("replacement needs a hold on this system")
	}
	var builds atomic.Int32
	var log bytes.Buffer
	c := PatchConfig{Cache: ircDir(t), Source: fakeRelease(t, "go1.27.0"), ReleaseRoot: t.TempDir(), lock: plantedLock("go1.27.0", "B"), build: fakeBuild(&builds), Log: &log}
	p, err := Patch(c)
	if err != nil {
		t.Fatal(err)
	}
	compile := filepath.Join(p.Entry, compileName())
	for _, path := range []string{compile, filepath.Join(entryOf(p), manifestName)} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s is writable after the rename: %v %v", path, info.Mode(), err)
		}
	}
	if info, err := os.Stat(entryOf(p)); err != nil || info.Mode().Perm()&0o222 != 0 {
		t.Errorf("the entry folder is writable after the rename: %v", err)
	}
	for _, tc := range []struct {
		name  string
		spoil func(entry string) error
	}{
		{"a changed compile", func(entry string) error {
			os.Chmod(filepath.Dir(compile), 0o755)
			os.Chmod(compile, 0o755)
			return os.WriteFile(compile, []byte("not the compile"), 0o755)
		}},
		{"no manifest", func(entry string) error {
			os.Chmod(entry, 0o755)
			return os.Remove(filepath.Join(entry, manifestName))
		}},
	} {
		// The process that took the entry ends, and another process finds
		// it damaged: the entry no process holds is a miss that replaces
		// it.
		releaseEntry(p)
		if err := tc.spoil(entryOf(p)); err != nil {
			t.Fatal(err)
		}
		verified.Delete(entryOf(p)) // another process: nothing checked yet
		before := builds.Load()
		log.Reset()
		again, err := Patch(c)
		if err != nil || again != p || builds.Load() != before+1 {
			t.Fatalf("%s: Patch %+v %v after %d builds, want a new build of %+v", tc.name, again, err, builds.Load()-before, p)
		}
		if !strings.Contains(log.String(), "ergo: replacing the IR compiler") {
			t.Errorf("%s: the replacement was not said: %q", tc.name, log.String())
		}
		if data, _ := os.ReadFile(compile); string(data) != "compile of a\nB\nc\n" {
			t.Errorf("%s: the compile is %q after the replacement", tc.name, data)
		}
	}
}

// TestSharedKeyHoldsTheBuildEnvironment: a variable the compile's build
// sees that no class names is in the key and named; a location is not; a
// variable the build sets itself is not. Mutant it alone catches:
// irc-key-drops-unknown-env.
func TestSharedKeyHoldsTheBuildEnvironment(t *testing.T) {
	source, root := fakeRelease(t, "go1.27.0"), ircDir(t)
	key := func(environ ...string) (string, []string) {
		in, unknown, err := ircInputs(root, source, "go1.27.0", "d", environ)
		if err != nil {
			t.Fatal(err)
		}
		return keyOf(in), unknown
	}
	base, none := key("HOME=/h")
	if len(none) != 0 {
		t.Errorf("unknown variables of a plain environment: %q", none)
	}
	if k, unknown := key("HOME=/h", "GO386=sse2"); k == base || !slices.Equal(unknown, []string{"GO386"}) {
		t.Errorf("GO386 changes no key (%v) or is not named: %q", k == base, unknown)
	}
	for _, kv := range []string{"GOCACHE=/c", "GOTMPDIR=/t", "GOMAXPROCS=3", "GOFLAGS=-x", "GOAMD64=v3", "GOENV=/e", "GOGC=400"} {
		if k, unknown := key("HOME=/h", kv); k != base || len(unknown) != 0 {
			t.Errorf("%s changes the key or is named: %q", kv, unknown)
		}
	}
}

// TestIRCInputsClassifiesGoCoverDirAsLocation: GOCOVERDIR is where Go keeps
// coverage counters, not a byte of the compile's build, so it is a location:
// two values of it are one set of inputs, and it is never named as a variable
// no class names. Mutant it alone catches: irc-gocoverdir-unclassified.
func TestIRCInputsClassifiesGoCoverDirAsLocation(t *testing.T) {
	source, root := fakeRelease(t, "go1.27.0"), ircDir(t)
	in := func(dir string) (map[string]string, []string) {
		m, unknown, err := ircInputs(root, source, "go1.27.0", "d", []string{"HOME=/h", "GOCOVERDIR=" + dir})
		if err != nil {
			t.Fatal(err)
		}
		return m, unknown
	}
	one, unknown := in("/tmp/cov1")
	two, unknown2 := in("/tmp/cov2")
	if len(unknown) != 0 || len(unknown2) != 0 {
		t.Errorf("GOCOVERDIR is named as a variable no class names: %q %q", unknown, unknown2)
	}
	if !maps.Equal(one, two) {
		t.Errorf("GOCOVERDIR changes the IR compiler's inputs: %v vs %v", one, two)
	}
}

// copyTree writes a copy of the release tree at src in a new folder.
func copyTree(t *testing.T, src string) string {
	t.Helper()
	return copyTreeTo(t, src, t.TempDir())
}

// copyTreeTo writes a copy of the release tree at src at dst, so two
// sources of one content stand at two paths (the key ignores the path).
func copyTreeTo(t *testing.T, src, dst string) string {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(to, 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, to)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return os.WriteFile(to, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// TestIRCKeyIgnoresSourcePathForSameRelease: two copies of one Go release
// at different paths are one key, so one Patch builds the compile once and
// both paths use that entry; an edit to a file of the release is another
// compile for a tree whose digest is read (releaseDigest, or a source with
// no memo), never the key of the tree it was. Mutants it alone catches:
// irc-key-source-path, irc-key-source-not-content
// (internal/toolchain/testdata/mutants.json).
func TestIRCKeyIgnoresSourcePathForSameRelease(t *testing.T) {
	cache, releaseRoot := ircDir(t), t.TempDir()
	a := fakeRelease(t, "go1.27.0")
	b := copyTree(t, a)
	key := func(source string) string {
		in, _, err := ircInputs(cache, source, "go1.27.0", plantedDigest(t), os.Environ())
		if err != nil {
			t.Fatal(err)
		}
		return keyOf(in)
	}
	ka, kb := key(a), key(b)
	if ka != kb {
		t.Fatalf("one release copied to another path is another key: %s at %s, %s at %s", ka[:20], a, kb[:20], b)
	}
	var builds atomic.Int32
	c := PatchConfig{Cache: cache, Source: a, ReleaseRoot: releaseRoot, lock: plantedLock("go1.27.0", "B"), build: fakeBuild(&builds)}
	first, err := Patch(c)
	if err != nil {
		t.Fatal(err)
	}
	c.Source = b
	second, err := Patch(c)
	if err != nil {
		t.Fatal(err)
	}
	if second.Entry != first.Entry || second.Release != first.Release || second.Digest != first.Digest || builds.Load() != 1 {
		t.Fatalf("the copy at %s: %+v after %d builds; want %+v after 1", b, second, builds.Load(), first)
	}
	// An edit to a file of the release is another compile; the patch still
	// applies to the edited file (a, b and c stay). A memoized path keeps
	// its key, as the path-keyed key kept its own: the edit is seen by
	// releaseDigest and by a source whose tree has not been read yet.
	digestA, err := releaseDigest(a)
	if err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(b, "src", "cmd", "compile", "x.go")
	if err := os.WriteFile(edited, []byte("a\nb\nc\nd\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if digestB, err := releaseDigest(b); err != nil || digestB == digestA {
		t.Fatalf("releaseDigest of the edited tree %q %v, want another than %q", digestB, err, digestA)
	}
	c.Source = copyTree(t, b)
	if k := key(c.Source); k == ka {
		t.Fatalf("a source whose tree was read after the edit has the key of the tree it was: %s", k[:20])
	}
	third, err := Patch(c)
	if err != nil {
		t.Fatal(err)
	}
	if third == first || builds.Load() != 2 {
		t.Fatalf("the edited release: %+v after %d builds; want a new compile", third, builds.Load())
	}
}

// TestIRCTreeDigestIsReadOncePerSource: the first locate of a source in a
// root hashes the release tree once; each later locate of the same source
// reads the memo and hashes no release file, so a build pays no walk for
// its key. Another source (another path, the same tree) pays one walk of
// its own, and its later locates none. Mutant it alone catches:
// irc-tree-memo-never-read (internal/toolchain/testdata/mutants.json).
func TestIRCTreeDigestIsReadOncePerSource(t *testing.T) {
	cache, releaseRoot := ircDir(t), t.TempDir()
	a := fakeRelease(t, "go1.27.0")
	c := PatchConfig{Cache: cache, Source: a, ReleaseRoot: releaseRoot, lock: plantedLock("go1.27.0", "B")}
	hashed := func() int64 { return treeDigestFiles.Load() }
	before := hashed()
	if _, _, _, err := PatchedState(c); err != nil {
		t.Fatal(err)
	}
	first := hashed() - before
	if first == 0 {
		t.Fatalf("the first locate hashed no release file")
	}
	for i := range 3 {
		before := hashed()
		if _, _, _, err := PatchedState(c); err != nil {
			t.Fatal(err)
		}
		if got := hashed() - before; got != 0 {
			t.Fatalf("locate %d of one source hashed %d release files, want none", i+2, got)
		}
	}
	b := copyTree(t, a)
	before = hashed()
	keyA, entryA, _, err := PatchedState(PatchConfig{Cache: cache, Source: a, ReleaseRoot: releaseRoot, lock: c.lock})
	if err != nil {
		t.Fatal(err)
	}
	c.Source = b
	keyB, entryB, _, err := PatchedState(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := hashed() - before; got != first {
		t.Fatalf("the copy at another path hashed %d release files, want its own tree's %d", got, first)
	}
	if keyA != keyB || entryA != entryB {
		t.Fatalf("the copy at %s: key %s entry %s, want %s %s", b, keyB, entryB, keyA, entryA)
	}
	before = hashed()
	if _, _, _, err := PatchedState(c); err != nil {
		t.Fatal(err)
	}
	if got := hashed() - before; got != 0 {
		t.Fatalf("the copy's second locate hashed %d release files, want none", got)
	}
}

// TestSharedRootKeepsTheUsedLast: under a seeded set of entries and last
// uses, evict keeps the entry it is told to and the n-1 others used last
// (an entry with no mark counts from its own time), and removes the rest.
// Mutant it alone catches: irc-evicts-current.
func TestSharedRootKeepsTheUsedLast(t *testing.T) {
	if !holds {
		t.Skip("eviction needs a hold on this system")
	}
	for seed := uint64(1); seed <= 20; seed++ {
		r := rand.New(rand.NewPCG(seed, 7))
		dir := ircDir(t)
		count, n := 1+r.IntN(10), 1+r.IntN(4)
		at := map[string]time.Time{}
		var names []string
		base := time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)
		for i := range count {
			name := "patched-" + strconv.Itoa(i)
			names = append(names, name)
			entry := filepath.Join(dir, name, "goroot")
			if err := os.MkdirAll(entry, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := readOnly(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(PatchedWork(entry), "ir"), 0o755); err != nil {
				t.Fatal(err)
			}
			at[name] = base.Add(time.Duration(r.IntN(1000)) * time.Minute)
			if r.IntN(4) == 0 {
				os.Chtimes(filepath.Join(dir, name), at[name], at[name]) // no mark
				continue
			}
			os.MkdirAll(filepath.Join(dir, "used"), 0o755)
			mark := filepath.Join(dir, "used", name)
			os.WriteFile(mark, nil, 0o644)
			os.Chtimes(mark, at[name], at[name])
		}
		keep := names[r.IntN(count)]
		// The model: keep, then the others by newest use (name breaks a tie).
		others := slices.DeleteFunc(slices.Clone(names), func(s string) bool { return s == keep })
		slices.SortFunc(others, func(a, b string) int {
			if c := at[b].Compare(at[a]); c != 0 {
				return c
			}
			return strings.Compare(a, b)
		})
		want := append([]string{keep}, others[:min(len(others), n-1)]...)
		slices.Sort(want)
		if err := evict(dir, keep, n); err != nil {
			t.Fatal(err)
		}
		left, _ := filepath.Glob(filepath.Join(dir, "patched-*"))
		var got []string
		for _, l := range left {
			got = append(got, filepath.Base(l))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: %d entries, keep %s, n %d: left %q, want %q", seed, count, keep, n, got, want)
		}
		// An entry's writable folder goes with it, and only with it.
		work, _ := filepath.Glob(filepath.Join(dir, "work", "patched-*"))
		got = got[:0]
		for _, w := range work {
			got = append(got, filepath.Base(w))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Fatalf("seed %d: work folders left %q, want those of the entries left %q", seed, got, want)
		}
	}
}

// TestPatchedWorkTrimBoundsBytesAndOrphans checks that cache trim removes
// orphaned work/<name> directories (whose dir/<name> is gone), preserves
// held entries' work/<name>, and evicts oldest unlocked work/<name> trees by
// used/<name> mtime until total work/ bytes are at or below the cap.
//
// This is a Go test rather than an Ergo test because it exercises
// internal/toolchain's unexported trim pass (evict, evictWithWorkCap) and
// OS flock holds (acquireHold), which are internal compiler-cache mechanics
// outside Ergo language semantics.
//
// Mutant it catches: toolchain-patched-work-keeps-orphans.
func TestPatchedWorkTrimBoundsBytesAndOrphans(t *testing.T) {
	if !holds {
		t.Skip("eviction needs a hold on this system")
	}

	// Default evict (4 GiB cap) sweeps orphaned work/<name> immediately.
	t.Run("evict-sweeps-orphan", func(t *testing.T) {
		dir := ircDir(t)
		for _, name := range []string{"patched-keep", "patched-live"} {
			entry := filepath.Join(dir, name, "goroot")
			if err := os.MkdirAll(entry, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name, holdName), nil, 0o444); err != nil {
				t.Fatal(err)
			}
			if err := readOnly(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(PatchedWork(entry), "gocache"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(PatchedWork(entry), "gocache", "obj"), make([]byte, 64), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		orphanWork := filepath.Join(dir, "work", "patched-orphan")
		if err := os.MkdirAll(filepath.Join(orphanWork, "sub"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(orphanWork, "sub", "stale.bin"), make([]byte, 128), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := evict(dir, "patched-keep", ircKeep); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(orphanWork); !os.IsNotExist(err) {
			t.Fatalf("orphan work folder %s still exists (err=%v)", orphanWork, err)
		}
		for _, name := range []string{"patched-keep", "patched-live"} {
			if _, err := os.Stat(filepath.Join(dir, "work", name, "gocache", "obj")); err != nil {
				t.Fatalf("live work folder for %s was removed: %v", name, err)
			}
		}
	})

	// Seeded property against reference model: orphans, held locks, and LRU byte cap.
	for seed := uint64(1); seed <= 20; seed++ {
		r := rand.New(rand.NewPCG(seed, 19))
		dir := ircDir(t)
		count := 2 + r.IntN(8)
		base := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

		at := map[string]time.Time{}
		sizes := map[string]int64{}
		heldMap := map[string]bool{}
		var names []string
		var releases []*entryHold
		var liveTotal int64

		for i := range count {
			name := "patched-" + strconv.Itoa(i)
			names = append(names, name)
			entryDir := filepath.Join(dir, name)
			goroot := filepath.Join(entryDir, "goroot")
			if err := os.MkdirAll(goroot, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(entryDir, holdName), nil, 0o444); err != nil {
				t.Fatal(err)
			}
			if err := readOnly(entryDir); err != nil {
				t.Fatal(err)
			}

			workSub := filepath.Join(PatchedWork(goroot), "sub")
			if err := os.MkdirAll(workSub, 0o755); err != nil {
				t.Fatal(err)
			}
			var sz int64
			nfiles := 1 + r.IntN(3)
			for f := range nfiles {
				nbytes := 64 + r.IntN(512)
				sz += int64(nbytes)
				if err := os.WriteFile(filepath.Join(workSub, "f"+strconv.Itoa(f)), make([]byte, nbytes), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			sizes[name] = sz
			liveTotal += sz

			at[name] = base.Add(time.Duration(r.IntN(1000)) * time.Minute)
			if r.IntN(4) == 0 {
				os.Chtimes(entryDir, at[name], at[name]) // no used mark
			} else {
				os.MkdirAll(filepath.Join(dir, "used"), 0o755)
				mark := filepath.Join(dir, "used", name)
				if err := os.WriteFile(mark, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				os.Chtimes(mark, at[name], at[name])
			}

			if r.IntN(3) == 0 {
				h, err := acquireHold(dir, name)
				if err != nil {
					t.Fatal(err)
				}
				releases = append(releases, h)
				heldMap[name] = true
			}
		}

		// Add 1..3 orphaned work/<name> trees with no matching dir/<name>.
		nOrphans := 1 + r.IntN(3)
		for j := range nOrphans {
			oName := "patched-orphan-" + strconv.Itoa(j)
			oDir := filepath.Join(dir, "work", oName, "nested")
			if err := os.MkdirAll(oDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(oDir, "blob"), make([]byte, 128+r.IntN(256)), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		keep := names[r.IntN(count)]
		var capBytes int64
		switch r.IntN(3) {
		case 0:
			capBytes = 0
		case 1:
			capBytes = liveTotal / 2
		default:
			capBytes = liveTotal + 100
		}

		// Reference model.
		type cand struct {
			name string
			at   time.Time
		}
		var cands []cand
		for _, name := range names {
			if name == keep {
				continue
			}
			cands = append(cands, cand{name, at[name]})
		}
		slices.SortFunc(cands, func(a, b cand) int {
			if c := a.at.Compare(b.at); c != 0 {
				return c
			}
			return strings.Compare(b.name, a.name)
		})
		want := map[string]bool{}
		for _, name := range names {
			want[name] = true
		}
		wantTotal := liveTotal
		for _, c := range cands {
			if wantTotal <= capBytes {
				break
			}
			if heldMap[c.name] {
				continue
			}
			delete(want, c.name)
			wantTotal -= sizes[c.name]
		}

		err := evictWithWorkCap(dir, keep, count+1, capBytes)
		for _, h := range releases {
			h.release()
		}
		if err != nil {
			t.Fatalf("seed %d: evictWithWorkCap: %v", seed, err)
		}

		workEntries, err := os.ReadDir(filepath.Join(dir, "work"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		var gotNames []string
		for _, we := range workEntries {
			gotNames = append(gotNames, we.Name())
		}
		slices.Sort(gotNames)
		var wantNames []string
		for name := range want {
			wantNames = append(wantNames, name)
		}
		slices.Sort(wantNames)
		if !slices.Equal(gotNames, wantNames) {
			t.Fatalf("seed %d (keep=%s cap=%d live=%d): got work %q, want %q", seed, keep, capBytes, liveTotal, gotNames, wantNames)
		}

		gotTotal, err := dirBytes(filepath.Join(dir, "work"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if gotTotal != wantTotal {
			t.Fatalf("seed %d: got work bytes %d, want %d", seed, gotTotal, wantTotal)
		}
		// Live dir/<name> entries must remain untouched by work-only trim.
		for _, name := range names {
			if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
				t.Fatalf("seed %d: live entry %s disappeared: %v", seed, name, err)
			}
		}
	}
}

// raceChild is the variable that makes this test binary one of the two
// processes of TestSharedRootRaceBuildsOnce.
const raceChild = "ERGO_TOOLCHAIN_RACE_CHILD"

// TestSharedRootRaceBuildsOnce: two processes that ask a cold root for one
// key end with one entry, built once, and both use it. The builder waits,
// inside its build, until the other process waits on the lock (a fifo the
// waiter opens), so the two overlap on every run. Mutant: irt-patch-no-lock
// (as TestPatchBuildsOnceForTwoBuilds, in one process); this is the two
// processes the q16 ruling asks for.
func TestSharedRootRaceBuildsOnce(t *testing.T) {
	if dir := os.Getenv(raceChild); dir != "" {
		raceChildMain(t, dir)
		return
	}
	if !locks {
		t.Skip("no install lock on this system")
	}
	dir := t.TempDir()
	cache, releaseRoot := ircDir(t), t.TempDir()
	source := fakeRelease(t, "go1.27.0")
	if err := syscall.Mkfifo(filepath.Join(dir, "waiting"), 0o600); err != nil {
		t.Skip("no fifo:", err)
	}
	var children []*exec.Cmd
	outs := make([]*bytes.Buffer, 2)
	for i := range 2 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSharedRootRaceBuildsOnce$", "-test.count=1")
		cmd.Env = append(os.Environ(), raceChild+"="+dir, "RACE_CACHE="+cache, "RACE_SOURCE="+source, "RACE_RELEASE="+releaseRoot)
		outs[i] = &bytes.Buffer{}
		cmd.Stdout, cmd.Stderr = outs[i], outs[i]
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		children = append(children, cmd)
	}
	var roots []string
	for i, cmd := range children {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("child %d: %v\n%s", i, err, outs[i])
		}
		_, root, ok := strings.Cut(outs[i].String(), "root=")
		if !ok {
			t.Fatalf("child %d printed no root:\n%s", i, outs[i])
		}
		root, _, _ = strings.Cut(root, "\n")
		roots = append(roots, root)
	}
	builds, _ := os.ReadFile(filepath.Join(dir, "builds"))
	if roots[0] != roots[1] || strings.Count(string(builds), "\n") != 1 {
		t.Fatalf("roots %q, builds %q: want one build both use", roots, builds)
	}
	entries, _ := filepath.Glob(filepath.Join(cache, "toolchain", "*", "patched-*"))
	if len(entries) != 1 {
		t.Fatalf("entries %q, want one", entries)
	}
	in, _, err := ircInputs(cache, source, "go1.27.0", plantedDigest(t), os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	if why := entryProblem(entries[0], keyOf(in)); why != "" {
		t.Fatalf("the entry does not prove itself: %s", why)
	}
}

// plantedDigest is the digest plantedLock("go1.27.0", "B") locks.
func plantedDigest(t *testing.T) string {
	t.Helper()
	p, err := portOf(plantedLock("go1.27.0", "B"), "go1.27.0")
	if err != nil {
		t.Fatal(err)
	}
	return p.digest
}

// raceChildMain is one process of the race: it builds, holding its build
// until the other waits (opens the fifo for writing), or it waits.
func raceChildMain(t *testing.T, dir string) {
	fifo := filepath.Join(dir, "waiting")
	var builds atomic.Int32
	inner := fakeBuild(&builds)
	c := PatchConfig{Cache: os.Getenv("RACE_CACHE"), Source: os.Getenv("RACE_SOURCE"), ReleaseRoot: os.Getenv("RACE_RELEASE"), lock: plantedLock("go1.27.0", "B"),
		build: func(source, overlay, out string) error {
			f, err := os.OpenFile(filepath.Join(dir, "builds"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			f.WriteString("build\n")
			f.Close()
			// Blocks until the other process waits on the lock.
			w, err := os.OpenFile(fifo, os.O_RDONLY, 0)
			if err != nil {
				return err
			}
			w.Close()
			return inner(source, overlay, out)
		},
		waiting: func() {
			if f, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
				f.Close()
			}
		},
	}
	p, err := Patch(c)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("root=" + p.Root + "\n")
}
