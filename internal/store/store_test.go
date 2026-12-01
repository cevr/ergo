package store

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// modelEntry is one entry of the seeded store as the reference model
// knows it: what the generator wrote, and whether a live head reaches it
// by the rules of the kinds' table, decided from the generator's own
// knowledge of heads, never by the code under test.
type modelEntry struct {
	kind  string
	paths []string
	bytes int64
	used  time.Time
	live  bool
	held  bool
}

// fixture is a seeded store: entries of every kind, lane heads (live, and
// removed), the running tool, and a cap.
type fixture struct {
	root    string
	entries []*modelEntry
	self    Head
	cap     int64
	holds   []*os.File
}

func writeSized(t *testing.T, path string, size int64, fill byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat(string(fill), int(size))), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seedStore builds the fixture of seed under a fresh root.
func seedStore(t *testing.T, seed uint64) *fixture {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 7))
	f := &fixture{root: t.TempDir()}
	bin := t.TempDir()
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	at := func() time.Time { return base.Add(time.Duration(r.IntN(10000)) * time.Minute) }
	size := func() int64 { return int64(1 + r.IntN(4000)) }

	// Heads: the running tool, lanes whose bin/ergo is there (live), lanes
	// removed (dead), and tools that never recorded a head (dead).
	type tool struct {
		id, patch string
		live      bool
	}
	tools := []tool{{"sha256:self", "patch-self", true}}
	var heads []*modelEntry
	f.self = Head{Identity: "sha256:self", Patches: []string{"patch-self"}, Releases: []string{"go1.27.4"}}
	for i := range 2 + r.IntN(4) {
		tl := tool{fmt.Sprintf("sha256:lane%d", i), fmt.Sprintf("patch-lane%d", i), r.IntN(2) == 0}
		tools = append(tools, tl)
		exe := filepath.Join(bin, fmt.Sprintf("ergo-%d", i))
		writeSized(t, exe, 10, 'x')
		h := Head{Identity: tl.id, Exe: exe, Stat: statOf(exe), Patches: []string{tl.patch}}
		data, _ := json.Marshal(h)
		record := filepath.Join(f.root, "heads", Tag(tl.id)+".json")
		writeSized(t, record, 0, 0)
		if err := os.WriteFile(record, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if !tl.live {
			os.Remove(exe)
		}
		heads = append(heads, &modelEntry{kind: "head", paths: []string{record}, bytes: int64(len(data)), live: tl.live})
	}
	tools = append(tools, tool{"sha256:unrecorded", "patch-unrecorded", false})
	pick := func() tool { return tools[r.IntN(len(tools))] }
	add := func(e *modelEntry) { f.entries = append(f.entries, e) }
	touch := func(e *modelEntry) {
		for _, p := range e.paths {
			if err := os.Chtimes(p, e.used, e.used); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, e := range heads {
		e.used = at()
		touch(e)
		add(e)
	}

	for i := range 1 + r.IntN(4) {
		tl := pick()
		dir := filepath.Join(f.root, "irc", "toolchain", "go1.27.4.linux-amd64", fmt.Sprintf("patched-%02d", i))
		manifest, _ := json.Marshal(map[string]any{"inputs": map[string]string{"patch": tl.patch}})
		n := size()
		writeSized(t, filepath.Join(dir, "goroot", "compile"), n, 'c')
		writeSized(t, filepath.Join(dir, "manifest.json"), 0, 0)
		os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0o644)
		work := filepath.Join(filepath.Dir(dir), "work", filepath.Base(dir))
		w := size()
		writeSized(t, filepath.Join(work, "gocache", "a"), w, 'w')
		e := &modelEntry{kind: "toolchain copy", paths: []string{dir}, bytes: n + w + int64(len(manifest)), used: at(), live: tl.live}
		touch(e)
		add(e)
	}
	for i := range 1 + r.IntN(4) {
		dir := filepath.Join(f.root, "toolchain", "go1.27.4.linux-amd64", fmt.Sprintf("patched-%02d", i))
		n := size()
		writeSized(t, filepath.Join(dir, "src", "f.go"), n, 's')
		e := &modelEntry{kind: "toolchain copy", paths: []string{dir}, bytes: n, used: at()}
		touch(e)
		add(e)
	}
	contents := [][]byte{}
	for i := range 2 + r.IntN(8) {
		tl := pick()
		var data []byte
		if len(contents) > 0 && r.IntN(3) == 0 {
			data = contents[r.IntN(len(contents))]
		} else {
			data = []byte(fmt.Sprintf("snapshot %d %s", i, strings.Repeat("s", int(size()))))
			contents = append(contents, data)
		}
		path := filepath.Join(f.root, "std", Tag(tl.id), fmt.Sprintf("k%02d.snap", i))
		if _, err := WriteShared(filepath.Join(f.root, "std", "content"), path, data); err != nil {
			t.Fatal(err)
		}
		_ = tl
	}
	// The std entries of the model are the contents, grouped as the
	// store keeps them: one inode, its every name.
	byContent := map[string]*modelEntry{}
	filepath.WalkDir(filepath.Join(f.root, "std"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".snap") {
			return nil
		}
		data, _ := os.ReadFile(p)
		e := byContent[string(data)]
		if e == nil {
			e = &modelEntry{kind: "std snapshot", bytes: int64(len(data))}
			byContent[string(data)] = e
			add(e)
		}
		e.paths = append(e.paths, p)
		if tag := filepath.Base(filepath.Dir(p)); tag != "content" {
			for _, tl := range tools {
				if Tag(tl.id) == tag && tl.live {
					e.live = true
				}
			}
		}
		return nil
	})
	for _, e := range f.entries {
		if e.kind == "std snapshot" {
			e.used = at()
			touch(e)
		}
	}
	for i := range 1 + r.IntN(6) {
		tl := pick()
		dir := filepath.Join(f.root, "modules", fmt.Sprintf("m%02d", i))
		manifest, _ := json.Marshal(map[string]any{"input": map[string]string{"compiler": tl.id}})
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "ergo-manifest.json"), manifest, 0o644)
		n := size()
		writeSized(t, filepath.Join(dir, "main.go"), n, 'm')
		e := &modelEntry{kind: "build output", paths: []string{dir}, bytes: n + int64(len(manifest)), used: at(), live: tl.live}
		touch(e)
		if !e.live && r.IntN(3) == 0 {
			// A build holds it (build.Cache.Module's shared lock).
			h, err := os.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := lockShared(h); err != nil {
				t.Fatal(err)
			}
			f.holds = append(f.holds, h)
			e.held = true
		}
		add(e)
	}
	for i := range 2 + r.IntN(10) {
		p := filepath.Join(f.root, "go", "blobs", fmt.Sprintf("b%02d", i))
		n := size()
		writeSized(t, p, n, 'b')
		e := &modelEntry{kind: "go build step", paths: []string{p}, bytes: n, used: at()}
		touch(e)
		add(e)
	}
	for i := range 1 + r.IntN(4) {
		p := filepath.Join(f.root, "lint", fmt.Sprintf("l%02d", i))
		n := size()
		writeSized(t, p, n, 'd')
		e := &modelEntry{kind: "lint copies", paths: []string{p}, bytes: n, used: at()}
		touch(e)
		add(e)
	}
	for i := range 1 + r.IntN(3) {
		p := filepath.Join(f.root, "residue", fmt.Sprintf("r%02d", i))
		n := size()
		writeSized(t, p, n, 'r')
		e := &modelEntry{kind: "residue answers", paths: []string{p}, bytes: n, used: at()}
		touch(e)
		add(e)
	}
	n := size()
	writeSized(t, filepath.Join(f.root, "laws", "v1", "ab", "v"), n, 'l')
	add(&modelEntry{kind: "proof", paths: []string{filepath.Join(f.root, "laws")}, bytes: n, live: true})
	t.Cleanup(func() {
		for _, h := range f.holds {
			h.Close()
		}
	})
	total := treeBytes(f.root)
	f.cap = int64(r.IntN(int(total) + 1))
	return f
}

// treeBytes is the apparent size of root's regular files, each inode once.
func treeBytes(root string) int64 {
	seen := map[inodeKey]bool{}
	var n int64
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if k, ok := inodeOf(info); ok {
			if seen[k] {
				return nil
			}
			seen[k] = true
		}
		n += info.Size()
		return nil
	})
	return n
}

// expected is the model's eviction: the dead entries, the kinds with the
// most dead bytes first, the least recently used first in a kind, each
// taken unless a build holds it, while the store is over the cap.
func (f *fixture) expected(total int64) (removed []*modelEntry, after int64) {
	deadBytes := map[string]int64{}
	var dead []*modelEntry
	for _, e := range f.entries {
		if !e.live {
			deadBytes[e.kind] += e.bytes
			dead = append(dead, e)
		}
	}
	slices.SortStableFunc(dead, func(a, b *modelEntry) int {
		if c := cmp.Compare(deadBytes[b.kind], deadBytes[a.kind]); c != 0 {
			return c
		}
		if c := strings.Compare(a.kind, b.kind); c != 0 {
			return c
		}
		if c := a.used.Compare(b.used); c != 0 {
			return c
		}
		return strings.Compare(a.paths[0], b.paths[0])
	})
	after = total
	for _, e := range dead {
		if after <= f.cap {
			break
		}
		if e.held {
			continue
		}
		removed = append(removed, e)
		after -= e.bytes
	}
	return removed, after
}

// storeSeeds is the number of seeds of TestEvictionKeepsLiveHeads;
// ERGO_STORE_SEED=N replays one.
const storeSeeds = 40

func seeds(t *testing.T) []uint64 {
	if v := os.Getenv("ERGO_STORE_SEED"); v != "" {
		s, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return []uint64{s}
	}
	var out []uint64
	for s := range uint64(storeSeeds) {
		out = append(out, s+1)
	}
	return out
}

// TestEvictionKeepsLiveHeads is the law of eviction (STORE-EVICTION items
// 1, 3 and 6) against a reference model: over seeded stores of every kind,
// lane heads live and removed, held entries and a cap, an eviction (a) never
// removes an entry a live head reaches, nor one a build holds, (b) removes
// exactly the model's entries, so it neither stops early nor takes more,
// (c) leaves the store at most at the cap or with every entry left live,
// and reports OverCap exactly then, and (d) examines at most twice the
// entries it lists. Mutants evict-ignores-liveness, evict-stops-early,
// live-head-misses-lanes, evict-takes-held, evict-order-not-largest.
func TestEvictionKeepsLiveHeads(t *testing.T) {
	for _, seed := range seeds(t) {
		f := seedStore(t, seed)
		total := treeBytes(f.root)
		want, wantAfter := f.expected(total)
		got := Evict(f.root, LoadHeads(f.root, f.self), f.cap)
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d (cap %d, store %d): %s\nremoved %q\nreplay: ERGO_STORE_SEED=%d go test -count=1 -run '^TestEvictionKeepsLiveHeads$' ./internal/store", seed, f.cap, total, fmt.Sprintf(format, args...), got.Removed, seed)
		}
		for _, e := range f.entries {
			gone := false
			for _, p := range e.paths {
				if _, err := os.Lstat(p); err != nil {
					gone = true
				}
			}
			if gone && (e.live || e.held) {
				fail("%s %s is gone; live %t, held %t", e.kind, e.paths[0], e.live, e.held)
			}
			if gone != slices.Contains(want, e) {
				fail("%s %s gone %t; the model removes it: %t", e.kind, e.paths[0], gone, !gone)
			}
		}
		if after := treeBytes(f.root); after != got.After || after != wantAfter {
			fail("store holds %d after, the eviction says %d, the model %d", after, got.After, wantAfter)
		}
		allLive := true
		for _, e := range f.entries {
			if !e.live && !slices.Contains(want, e) {
				allLive = allLive && e.held
			}
		}
		if got.After > f.cap && !allLive {
			fail("over the cap with a dead entry left")
		}
		if (got.Over != nil) != (got.After > f.cap) {
			fail("OverCap %v with %d after, cap %d", got.Over, got.After, f.cap)
		}
		if got.Examined > 2*got.Entries {
			fail("examined %d for %d entries", got.Examined, got.Entries)
		}
	}
}

// TestStoreStaysUnderItsCap is the acceptance law of the byte cap
// (STORE-EVICTION item 2): writes into a fixture store, each reported to
// the ledger as a writer does (Wrote), keep the store at most at its cap
// while dead entries remain; the same snapshot written by a second tool
// adds no bytes; and a store over its cap with only live entries left says
// so once, with its sizes by kind, and removes nothing live. Mutants
// ledger-never-evicts, shared-content-copied, overcap-reported-every-write.
func TestStoreStaysUnderItsCap(t *testing.T) {
	root := t.TempDir()
	const cap = 64 << 10
	t.Setenv(CapVariable, strconv.Itoa(cap))
	var reports []OverCap
	saved := reporter
	reporter = func(o OverCap) { reports = append(reports, o) }
	t.Cleanup(func() { reporter = saved })
	self.Lock()
	self.head = Head{Identity: "sha256:self"}
	self.Unlock()
	t.Cleanup(func() { self.Lock(); self.head = Head{}; self.Unlock() })
	write := func(tool, key string, n int) int64 {
		data := []byte(key + strings.Repeat("d", n))
		grew, err := WriteShared(filepath.Join(root, "std", "content"), filepath.Join(root, "std", Tag(tool), key+".snap"), data)
		if err != nil {
			t.Fatal(err)
		}
		Wrote(root, grew)
		return grew
	}
	// Tools that come and go: none is a live head, so the store keeps
	// within its cap after every write.
	for i := range 40 {
		write(fmt.Sprintf("sha256:gone%d", i), fmt.Sprintf("k%d", i), 8<<10)
		if size := treeBytes(root); size > cap+4<<10 {
			t.Fatalf("write %d: the store holds %d bytes, over its cap of %d", i, size, cap)
		}
	}
	if grew := write("sha256:gone-a", "same", 4<<10); grew == 0 {
		t.Fatal("a new content added no bytes")
	}
	if grew := write("sha256:gone-b", "same", 4<<10); grew != 0 {
		t.Fatalf("the same snapshot by a second tool added %d bytes; want one copy", grew)
	}
	// The running tool's own snapshots are live: past the cap they stay,
	// and the store says so once.
	for i := range 12 {
		write("sha256:self", fmt.Sprintf("live%d", i), 8<<10)
	}
	for i := range 12 {
		if _, err := os.Stat(filepath.Join(root, "std", Tag("sha256:self"), fmt.Sprintf("live%d.snap", i))); err != nil {
			t.Fatalf("a live snapshot was evicted: %v", err)
		}
	}
	if len(reports) != 1 {
		t.Fatalf("the store reported over its cap %d times; want once", len(reports))
	}
	o := reports[0]
	if o.Tag != "StoreOverCap" || o.Cap != cap || o.Bytes <= cap || len(o.ByKind) == 0 || o.ByKind[0].Kind != "std snapshot" {
		t.Fatalf("report %+v", o)
	}
	data, err := json.Marshal(o)
	if err != nil || !strings.Contains(string(data), `"_tag":"StoreOverCap"`) {
		t.Fatalf("report JSON %s: %v", data, err)
	}
}
