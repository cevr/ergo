package toolchain

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// ircHolder stands for one process that has taken an entry through one
// source: its own open file on the entry's hold, so its shared lock is
// independent of this test's (flock locks are per open file description,
// not per process), and the entry and view it took.
type ircHolder struct {
	key    int
	keyHex string
	source int
	p      Patched
	hold   *entryHold
}

// ircRun is one root of patched entries, its sources, its keys, and the
// holders that stand for the processes using them. A source is a release
// of its own under the cache that holds it (cfg[s][0].ReleaseRoot), and
// sources of one content share the entries of a key.
type ircRun struct {
	t        *testing.T
	dir      string
	entryDir string
	replay   string
	cfgs     [][]PatchConfig // [source][key]
	keys     [][]string      // [source][key]
	names    [][]string      // [source][key]
	sources  []string
	deleted  []bool
	builds   atomic.Int32
	holders  map[string]*ircHolder
	damaged  map[[2]int]bool // [source][key]
	steps    []string
}

// newIRCRun makes a root of nkeys distinct keys over one release.
func newIRCRun(t *testing.T, sub string, nkeys int) *ircRun {
	t.Helper()
	return newSourcesRun(t, "TestIRCEntryInUseIsNeverRemoved", sub, []string{""}, nkeys)
}

// newSourcesRun makes a root of nkeys distinct keys over several sources:
// contents names each source's release content, sources of one class
// sharing one content at different paths, each in a cache of its own.
func newSourcesRun(t *testing.T, test, sub string, contents []string, nkeys int) *ircRun {
	t.Helper()
	r := &ircRun{
		t:       t,
		dir:     ircDir(t),
		replay:  fmt.Sprintf("go test -count=1 -v -run '^%s$/^%s$' ./internal/toolchain", test, sub),
		holders: map[string]*ircHolder{},
		damaged: map[[2]int]bool{},
	}
	base := fakeRelease(t, "go1.27.0")
	for _, class := range contents {
		cache := t.TempDir()
		source := copyTreeTo(t, base, filepath.Join(Config{Cache: cache, Version: "go1.27.0"}.Dir(), "release"))
		if class != contents[0] {
			// Another content: a file the patch does not touch, so the
			// patch still applies and the tree digest is another.
			file := filepath.Join(source, "src", "other.txt")
			if err := os.WriteFile(file, []byte("release "+class+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		r.sources = append(r.sources, source)
		r.deleted = append(r.deleted, false)
		var cfgs []PatchConfig
		var keys, names []string
		for k := range nkeys {
			c := PatchConfig{Cache: r.dir, Source: source, ReleaseRoot: cache, lock: plantedLock("go1.27.0", fmt.Sprintf("B%d", k)), build: fakeBuild(&r.builds)}
			l, err := c.locate()
			if err != nil {
				t.Fatal(err)
			}
			if r.entryDir != "" && r.entryDir != l.dir {
				t.Fatalf("keys of one run live in %s and %s", r.entryDir, l.dir)
			}
			r.entryDir = l.dir
			cfgs = append(cfgs, c)
			keys = append(keys, l.key)
			names = append(names, l.name)
		}
		r.cfgs = append(r.cfgs, cfgs)
		r.keys = append(r.keys, keys)
		r.names = append(r.names, names)
	}
	return r
}

func (r *ircRun) logf(format string, args ...any) {
	r.steps = append(r.steps, fmt.Sprintf(format, args...))
}

// fatalf fails with the steps so far, and the command that replays them.
func (r *ircRun) fatalf(format string, args ...any) {
	r.t.Helper()
	r.t.Fatalf("%s\nsteps:\n\t%s\nreplay: %s", fmt.Sprintf(format, args...), strings.Join(r.steps, "\n\t"), r.replay)
}

// forget drops this process's hold on p's entry, as the end of the process
// that took it would.
func (r *ircRun) forget(p Patched) { releaseEntry(p) }

// build is the step "build key k through source s": Patch takes the entry
// (building it when the root has it not), and the process that did ends.
// It reports whether Patch built, which is when it evicts.
func (r *ircRun) buildAt(s, k int) bool {
	r.logf("build s%d k%d", s, k)
	before := r.builds.Load()
	p, err := Patch(r.cfgs[s][k])
	if err != nil {
		r.fatalf("build s%d k%d: %v", s, k, err)
	}
	r.forget(p)
	return r.builds.Load() > before
}

// build is buildAt through the first source.
func (r *ircRun) build(k int) bool { return r.buildAt(0, k) }

// take is the step "holder h takes key k through source s": the entry is
// built if need be, the process that built it ends, and holder h holds it.
// It reports whether Patch built, which is when it evicts.
func (r *ircRun) takeAt(h string, s, k int) bool {
	r.logf("take %s s%d k%d", h, s, k)
	before := r.builds.Load()
	p, err := Patch(r.cfgs[s][k])
	if err != nil {
		r.fatalf("take %s s%d k%d: %v", h, s, k, err)
	}
	r.forget(p)
	hold, err := acquireHold(r.entryDir, r.names[s][k])
	if err != nil {
		r.fatalf("take %s s%d k%d: hold: %v", h, s, k, err)
	}
	if old := r.holders[h]; old != nil {
		old.hold.release()
	}
	r.holders[h] = &ircHolder{key: k, keyHex: r.keys[s][k], source: s, p: p, hold: hold}
	return r.builds.Load() > before
}

// take is takeAt through the first source.
func (r *ircRun) take(h string, k int) bool { return r.takeAt(h, 0, k) }

// end is the step "holder h ends", and reports whether that freed its
// entry: no holder holds it any more. Eviction skips it until the next
// build, so the root then holds one entry past its keep.
func (r *ircRun) end(h string) bool {
	r.logf("end %s", h)
	entry := r.holders[h].p.Entry
	r.holders[h].hold.release()
	delete(r.holders, h)
	for _, other := range r.holders {
		if other.p.Entry == entry {
			return false
		}
	}
	return true
}

// check is the reference model after a step: each entry a live holder took
// is still the one it took and proves itself (unless the test damaged it),
// and the root keeps at most limit entries no holder has (ircKeep after a
// Patch, the one it ended past that after an end).
func (r *ircRun) check(limit int) {
	r.t.Helper()
	held := map[string]bool{}
	for name, h := range r.holders {
		out := h.p.Entry
		held[out] = true
		now, err := os.Stat(filepath.Join(out, holdName))
		was, errWas := h.hold.f.Stat()
		if err != nil || errWas != nil || !os.SameFile(was, now) {
			r.fatalf("%s's entry %s is not the one it took (%v %v)", name, filepath.Base(out), err, errWas)
		}
		if why := entryProblem(out, h.keyHex); why != "" && !r.damaged[[2]int{h.source, h.key}] {
			r.fatalf("%s's entry %s does not prove itself: %s", name, filepath.Base(out), why)
		}
		// The view is of the holder's own source, under that source's
		// cache, and its tools and release are there: even when another
		// source's release, the one the entry was first built from, is
		// gone.
		cache := r.cfgs[h.source][h.key].ReleaseRoot
		if !strings.HasPrefix(h.p.Root, cache+string(filepath.Separator)) {
			r.fatalf("%s's view %s is not under its release's cache %s", name, h.p.Root, cache)
		}
		for _, rel := range []string{
			filepath.Join("pkg", "tool", hostTools(), "compile"+exe()),
			filepath.Join("pkg", "tool", hostTools(), "link"+exe()),
			filepath.Join("pkg", "include", "asm.h"),
			filepath.Join("bin", "go"+exe()),
			"VERSION",
		} {
			if info, err := os.Stat(filepath.Join(h.p.Root, rel)); err != nil || info.IsDir() {
				r.fatalf("%s's view %s: %s does not resolve: %v", name, h.p.Root, rel, err)
			}
		}
		compile, errC := os.Stat(filepath.Join(h.p.Root, "pkg", "tool", hostTools(), "compile"+exe()))
		entryCompile, errE := os.Stat(filepath.Join(out, compileName()))
		if errC != nil || errE != nil || !os.SameFile(compile, entryCompile) {
			r.fatalf("%s's view %s does not run its entry's compile (%v %v)", name, h.p.Root, errC, errE)
		}
	}
	paths, err := filepath.Glob(filepath.Join(r.entryDir, "patched-*"))
	if err != nil {
		r.fatalf("glob the root: %v", err)
	}
	free := 0
	for _, path := range paths {
		if !held[path] {
			free++
		}
	}
	if free > limit {
		r.fatalf("%d entries with no holder, want at most %d", free, limit)
	}
	// The shared root is plain files: an entry is the compile with its
	// manifest and hold, and nothing that points into a release.
	err = filepath.WalkDir(r.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink == 0 {
			return err
		}
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		r.fatalf("the shared root links into a release: %s -> %s", path, target)
		return nil
	})
	if err != nil {
		r.fatalf("walk the shared root: %v", err)
	}
}

// sequence runs seeded steps of builds, takes and ends over one root, and
// checks the model after each. Entries a process ends stay past the keep
// until the next Patch evicts them, so the model allows one more for each
// entry ended since the last one.
func (r *ircRun) sequence(seed uint64, steps, nkeys int) {
	rng := rand.New(rand.NewPCG(seed, 7))
	names := []string{"h0", "h1", "h2"}
	freed := 0
	for range steps {
		built := false
		switch rng.IntN(4) {
		case 0, 1:
			built = r.build(rng.IntN(nkeys))
		case 2:
			h := names[rng.IntN(len(names))]
			if _, live := r.holders[h]; live {
				if r.end(h) {
					freed++
				}
			} else {
				built = r.take(h, rng.IntN(nkeys))
			}
		case 3:
			built = r.take(names[rng.IntN(len(names))], rng.IntN(nkeys))
		}
		if built {
			freed = 0 // the build evicted
		}
		r.check(ircKeep + freed)
	}
}

// pickSource picks a source that is still there, or -1 when none is.
func (r *ircRun) pickSource(rng *rand.Rand) int {
	var alive []int
	for s := range r.sources {
		if !r.deleted[s] {
			alive = append(alive, s)
		}
	}
	if len(alive) == 0 {
		return -1
	}
	return alive[rng.IntN(len(alive))]
}

// deletableSource picks a source no holder is through, keeping one source
// to take through; -1 when there is none. A run deletes its cache after
// its process ends, so a source goes only when no live holder uses it.
func (r *ircRun) deletableSource(rng *rand.Rand) int {
	live := map[int]bool{}
	for _, h := range r.holders {
		live[h.source] = true
	}
	var free []int
	for s := range r.sources {
		if !r.deleted[s] && !live[s] {
			free = append(free, s)
		}
	}
	if len(free) <= 1 {
		return -1
	}
	return free[rng.IntN(len(free))]
}

// deleteSource deletes the cache that holds source s, as a run's scratch
// does when it ends: the release and its view go together, and the shared
// entry stays.
func (r *ircRun) deleteSource(s int) {
	for name, h := range r.holders {
		if h.source == s {
			r.fatalf("delete source s%d while %s uses it", s, name)
		}
	}
	r.logf("delete source s%d", s)
	if err := os.RemoveAll(r.cfgs[s][0].ReleaseRoot); err != nil {
		r.fatalf("delete source s%d: %v", s, err)
	}
	r.deleted[s] = true
}

// sourceSequence runs seeded steps of builds, takes and ends through
// several sources, and deletions of sources, and checks the model after
// each.
func (r *ircRun) sourceSequence(seed uint64, steps, nkeys int) {
	rng := rand.New(rand.NewPCG(seed, 7))
	names := []string{"h0", "h1", "h2"}
	freed := 0
	for range steps {
		built := false
		switch rng.IntN(6) {
		case 0, 1:
			if s := r.pickSource(rng); s >= 0 {
				built = r.buildAt(s, rng.IntN(nkeys))
			}
		case 2:
			h := names[rng.IntN(len(names))]
			if _, live := r.holders[h]; live {
				if r.end(h) {
					freed++
				}
			} else if s := r.pickSource(rng); s >= 0 {
				built = r.takeAt(h, s, rng.IntN(nkeys))
			}
		case 3, 4:
			if s := r.pickSource(rng); s >= 0 {
				built = r.takeAt(names[rng.IntN(len(names))], s, rng.IntN(nkeys))
			}
		case 5:
			if s := r.deletableSource(rng); s >= 0 {
				r.deleteSource(s)
			}
		}
		if built {
			freed = 0 // the build evicted
		}
		r.check(ircKeep + freed)
	}
}

// shared runs the sequence measured on the host: source A builds the
// entry and its cache is deleted, and a holder through source B, a copy of
// the same content, takes that entry with no build and its view works.
func (r *ircRun) shared() {
	if r.names[0][0] != r.names[1][0] {
		r.fatalf("two sources of one content have entries %s and %s", r.names[0][0], r.names[1][0])
	}
	if !r.buildAt(0, 0) {
		r.fatalf("source A did not build the entry")
	}
	r.check(ircKeep)
	r.deleteSource(0)
	// The entry, and nothing but the compile with its manifest and hold,
	// is still the artifact of the key: no release it names has gone.
	entry := filepath.Join(r.entryDir, r.names[0][0])
	if why := entryProblem(entry, r.keys[0][0]); why != "" {
		r.fatalf("the entry does not outlive the release it was built from: %s", why)
	}
	r.check(ircKeep)
	if r.takeAt("h0", 1, 0) {
		r.fatalf("source B rebuilt the entry source A built")
	}
	r.check(ircKeep)
	r.end("h0")
	r.check(ircKeep)
}

// measured runs the sequence measured on the host: one holder takes a key,
// eight other keys are built, and the first entry is still there and still
// the one it took.
func (r *ircRun) measured() {
	r.take("h0", 0)
	r.check(ircKeep)
	for k := 1; k <= 8; k++ {
		r.build(k)
		r.check(ircKeep)
	}
}

// replacement runs the sequence of a damaged entry a holder has: the
// replacement is refused while the holder runs (naming the entry, building
// nothing), and happens when the holder ends.
func (r *ircRun) replacement() {
	r.take("h0", 0)
	entry := filepath.Join(r.entryDir, r.names[0][0])
	r.logf("spoil k0: its manifest goes")
	if err := os.Chmod(entry, 0o755); err != nil {
		r.fatalf("spoil k0: %v", err)
	}
	if err := os.Remove(filepath.Join(entry, manifestName)); err != nil {
		r.fatalf("spoil k0: %v", err)
	}
	r.damaged[[2]int{0, 0}] = true
	r.check(ircKeep)
	before := r.builds.Load()
	r.logf("replace k0 while h0 holds it")
	if _, err := Patch(r.cfgs[0][0]); err == nil || !strings.Contains(err.Error(), r.names[0][0]) {
		r.fatalf("Patch replaced the entry h0 holds: %v", err)
	}
	if got := r.builds.Load(); got != before {
		r.fatalf("Patch built the compile h0 holds (%d builds, want %d)", got, before)
	}
	r.check(ircKeep)
	r.end("h0")
	r.logf("replace k0 after h0 ends")
	if _, err := Patch(r.cfgs[0][0]); err != nil {
		r.fatalf("replace k0 after h0 ends: %v", err)
	}
	if got := r.builds.Load(); got != before+1 {
		r.fatalf("the damaged entry was not rebuilt (%d builds, want %d)", got, before+1)
	}
	r.damaged[[2]int{0, 0}] = false
	r.check(ircKeep)
}

// TestIRCEntryInUseIsNeverRemoved: an entry a live process has taken is
// never removed, by eviction or by the replacement of an entry that does
// not prove itself, and the entries no process holds stay at ircKeep. The
// sequences are seeded, checked against the model after every step (takes,
// ends and builds over one root with several holders), and include the
// measured one by name: one holder takes a key, eight other keys are
// built, the first is still there. A failing seed prints its steps and the
// replay command. Mutants: irc-inuse-evict, irc-inuse-replace
// (internal/toolchain/testdata/mutants.json).
func TestIRCEntryInUseIsNeverRemoved(t *testing.T) {
	if !holds {
		t.Skip("a hold does not exclude an entry's removal on this system")
	}
	for seed := uint64(1); seed <= 30; seed++ {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			r := newIRCRun(t, fmt.Sprintf("seed%d", seed), 12)
			r.sequence(seed, 60, 12)
		})
	}
	t.Run("measured", func(t *testing.T) {
		r := newIRCRun(t, "measured", 9)
		r.measured()
	})
	t.Run("replacement", func(t *testing.T) {
		r := newIRCRun(t, "replacement", 1)
		r.replacement()
	})
}

// TestIRCEntryOutlivesItsSource: what the shared root holds is what the
// release's content alone makes, the patched compile with its manifest and
// hold, and every GOROOT of it is a view of one source, made under the
// cache that holds that source. So the entry outlives the release it was
// built from, and two sources of one content share it: the second takes it
// with no build. A view goes with its source's cache. The model extends
// TestIRCEntryInUseIsNeverRemoved's (holders, keys) with sources: after
// every step, what each live holder took still proves itself, its compile
// is its entry's, and its view's tools resolve, even when the release
// another holder built the entry from is gone; the shared root links into
// no release. It includes the measured sequence by name: source A builds
// the entry and is deleted, and a holder through source B of the same
// content takes it with no build and works. Mutants:
// irc-source-entry-links-source, irc-source-entry-per-source
// (internal/toolchain/testdata/mutants.json).
func TestIRCEntryOutlivesItsSource(t *testing.T) {
	if !holds {
		t.Skip("a hold does not exclude an entry's removal on this system")
	}
	t.Run("measured", func(t *testing.T) {
		r := newSourcesRun(t, "TestIRCEntryOutlivesItsSource", "measured", []string{"A", "A", "C"}, 3)
		r.shared()
	})
	for seed := uint64(1); seed <= 20; seed++ {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			r := newSourcesRun(t, "TestIRCEntryOutlivesItsSource", fmt.Sprintf("seed%d", seed), []string{"A", "A", "C"}, 6)
			r.sourceSequence(seed, 50, 6)
		})
	}
}
