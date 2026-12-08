package toolchain

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// ircHolder stands for one process that has taken an entry: its own open
// file on the entry's hold, so its shared lock is independent of this
// test's (flock locks are per open file description, not per process).
type ircHolder struct {
	key  int
	hold *entryHold
}

// ircRun is one root of patched entries, its keys, and the holders that
// stand for the processes using them.
type ircRun struct {
	t        *testing.T
	dir      string
	entryDir string
	replay   string
	cfgs     []PatchConfig
	keys     []string
	names    []string
	builds   atomic.Int32
	holders  map[string]*ircHolder
	damaged  map[int]bool
	steps    []string
}

// newIRCRun makes a root of nkeys distinct keys over one release.
func newIRCRun(t *testing.T, sub string, nkeys int) *ircRun {
	t.Helper()
	r := &ircRun{
		t:       t,
		dir:     ircDir(t),
		replay:  fmt.Sprintf("go test -count=1 -v -run '^TestIRCEntryInUseIsNeverRemoved$/^%s$' ./internal/toolchain", sub),
		holders: map[string]*ircHolder{},
		damaged: map[int]bool{},
	}
	source := fakeRelease(t, "go1.27.0")
	for i := range nkeys {
		c := PatchConfig{Cache: r.dir, Source: source, lock: plantedLock("go1.27.0", fmt.Sprintf("B%d", i)), build: fakeBuild(&r.builds)}
		l, err := c.locate()
		if err != nil {
			t.Fatal(err)
		}
		if r.entryDir != "" && r.entryDir != l.dir {
			t.Fatalf("keys of one run live in %s and %s", r.entryDir, l.dir)
		}
		r.entryDir = l.dir
		r.cfgs = append(r.cfgs, c)
		r.keys = append(r.keys, l.key)
		r.names = append(r.names, l.name)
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

// build is the step "build key k": Patch takes the entry (building it when
// the root has it not), and the process that did ends. It reports whether
// Patch built, which is when it evicts.
func (r *ircRun) build(k int) bool {
	r.logf("build k%d", k)
	before := r.builds.Load()
	p, err := Patch(r.cfgs[k])
	if err != nil {
		r.fatalf("build k%d: %v", k, err)
	}
	r.forget(p)
	return r.builds.Load() > before
}

// take is the step "holder h takes key k": the entry is built if need be,
// the process that built it ends, and holder h holds it. It reports
// whether Patch built, which is when it evicts.
func (r *ircRun) take(h string, k int) bool {
	r.logf("take %s k%d", h, k)
	before := r.builds.Load()
	p, err := Patch(r.cfgs[k])
	if err != nil {
		r.fatalf("take %s k%d: %v", h, k, err)
	}
	r.forget(p)
	hold, err := acquireHold(r.entryDir, r.names[k])
	if err != nil {
		r.fatalf("take %s k%d: hold: %v", h, k, err)
	}
	if old := r.holders[h]; old != nil {
		old.hold.release()
	}
	r.holders[h] = &ircHolder{key: k, hold: hold}
	return r.builds.Load() > before
}

// end is the step "holder h ends", and reports whether that freed its
// entry: no holder holds it any more. Eviction skips it until the next
// build, so the root then holds one entry past its keep.
func (r *ircRun) end(h string) bool {
	r.logf("end %s", h)
	key := r.holders[h].key
	r.holders[h].hold.release()
	delete(r.holders, h)
	for _, other := range r.holders {
		if other.key == key {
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
		out := filepath.Join(r.entryDir, r.names[h.key])
		held[out] = true
		now, err := os.Stat(filepath.Join(out, holdName))
		was, errWas := h.hold.f.Stat()
		if err != nil || errWas != nil || !os.SameFile(was, now) {
			r.fatalf("%s's entry %s is not the one it took (%v %v)", name, r.names[h.key], err, errWas)
		}
		if _, err := os.Stat(filepath.Join(out, "goroot", "pkg", "tool", hostTools(), "compile"+exe())); err != nil {
			r.fatalf("%s's entry %s lost its compile: %v", name, r.names[h.key], err)
		}
		if !r.damaged[h.key] {
			if why := entryProblem(out, r.keys[h.key]); why != "" {
				r.fatalf("%s's entry %s does not prove itself: %s", name, r.names[h.key], why)
			}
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
	entry := filepath.Join(r.entryDir, r.names[0])
	r.logf("spoil k0: its manifest goes")
	if err := os.Chmod(entry, 0o755); err != nil {
		r.fatalf("spoil k0: %v", err)
	}
	if err := os.Remove(filepath.Join(entry, manifestName)); err != nil {
		r.fatalf("spoil k0: %v", err)
	}
	r.damaged[0] = true
	r.check(ircKeep)
	before := r.builds.Load()
	r.logf("replace k0 while h0 holds it")
	if _, err := Patch(r.cfgs[0]); err == nil || !strings.Contains(err.Error(), r.names[0]) {
		r.fatalf("Patch replaced the entry h0 holds: %v", err)
	}
	if got := r.builds.Load(); got != before {
		r.fatalf("Patch built the compile h0 holds (%d builds, want %d)", got, before)
	}
	r.check(ircKeep)
	r.end("h0")
	r.logf("replace k0 after h0 ends")
	if _, err := Patch(r.cfgs[0]); err != nil {
		r.fatalf("replace k0 after h0 ends: %v", err)
	}
	if got := r.builds.Load(); got != before+1 {
		r.fatalf("the damaged entry was not rebuilt (%d builds, want %d)", got, before+1)
	}
	r.damaged[0] = false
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
