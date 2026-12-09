// Package store keeps Ergo's one store, the cache root (build.DefaultRoot),
// under its byte cap by itself (STORE-EVICTION; docs/specs/workspace.md,
// "Small: one store"). Kinds declares every kind of entry the root holds:
// how its entries are listed, how many bytes each holds exclusively, and
// what makes one live, as one function per kind. A write that takes the
// store over the cap (Wrote) runs an eviction: it removes entries no live
// head reaches, the kinds with the most such bytes first and, in a kind,
// the least recently used first, until the store is under the cap. It
// never removes a live entry. When every entry left is live and the store
// is still over, it says so once (OverCap) and removes nothing more.
//
// A live head is a tool that can still ask the store a question: the
// running process, any process that holds its head's record (Register),
// and every recorded tool whose executable is still there, unchanged. A
// lane's tool is its bin/ergo, so a lane removed or a branch rebuilt makes
// its tool's entries unreachable at once; a branch head that no tool was
// built from has no key into the store to reach.
//
// A removal never corrupts a reader. A directory entry is renamed aside
// under its exclusive flock, taken without waiting, so an entry a build
// holds (build.Cache.Module) is passed over; a file entry is unlinked, and
// a reader that opened it keeps its bytes. A reader that comes later sees
// a miss, never a part of an entry.
//
// Prior art: Go's build cache trims by age only (cmd/go/internal/cache);
// Cargo's automatic clean of its home cache removes by last use under a
// size limit; Nix's garbage collector removes store paths no GC root
// reaches, which is the liveness here, with the cap deciding when.
package store

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CapVariable names the byte cap of the store (owner, 2026-11-27: "Larger:
// 10 GiB"): a count of bytes, or one with a KiB, MiB, GiB or TiB suffix.
const CapVariable = "ERGO_CACHE_MAX"

// DefaultCap is the cap when CapVariable is unset: 10 GiB.
const DefaultCap int64 = 10 << 30

// Cap is the byte cap getenv names, and the refusal of a value that is no
// size (the cap then stays DefaultCap).
func Cap(getenv func(string) string) (int64, error) {
	v := strings.TrimSpace(getenv(CapVariable))
	if v == "" {
		return DefaultCap, nil
	}
	mult := int64(1)
	for _, s := range []struct {
		suffix string
		mult   int64
	}{{"KiB", 1 << 10}, {"MiB", 1 << 20}, {"GiB", 1 << 30}, {"TiB", 1 << 40}} {
		if n, ok := strings.CutSuffix(v, s.suffix); ok {
			v, mult = strings.TrimSpace(n), s.mult
			break
		}
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return DefaultCap, fmt.Errorf("%s=%q is not a size (bytes, or KiB, MiB, GiB, TiB); the cap stays %d bytes", CapVariable, getenv(CapVariable), DefaultCap)
	}
	return n * mult, nil
}

// Entry is one entry of the store: the paths that make it (one, or a
// file's every hard link), the bytes it holds that no other entry holds
// (the apparent size of its regular files and links, each inode once),
// its last use, and what its kind's liveness reads (Meta).
type Entry struct {
	Kind  string
	Paths []string
	Bytes int64
	Used  time.Time
	// Dir reports a directory entry, removed under its exclusive flock.
	Dir  bool
	Meta string
	Live bool
}

// Kind is one kind of entry the root holds.
type Kind struct {
	Name string
	// Size says how an entry's bytes are counted.
	Size string
	// Rule says what makes an entry live.
	Rule string
	// List lists the kind's entries under root.
	List func(w *walker) []Entry
	// Live reports whether e is reachable from a live head of h.
	Live func(e Entry, h Heads) bool
}

var (
	kindsOnce  sync.Once
	kindsTable []Kind
)

// Kinds returns the declared table of the store's kinds, in the order a
// root's top-level names are claimed: every name of the root belongs to the
// first kind that lists it, and a name no kind lists is "other". It is
// built on its first use, never at start (docs/tooling.md, "Process
// start"): each kind's List is a closure, and the table allocated 432 B in
// `ergo version`'s init (ERGO-STARTUP-2).
func Kinds() []Kind {
	kindsOnce.Do(func() {
		kindsTable = []Kind{
			{
				Name: "toolchain copy",
				Size: "the copy's files and links, its work folder beside it (irc/toolchain/R/work/patched-K) and a gocache inside an old copy, not the release they link to",
				Rule: "a shared IR compiler (irc/toolchain/R/patched-K) is live when a live head's lock ports its manifest's patch; a copy in the old root (toolchain/R/patched-K, baselink-K) never is: no tool reads that root since 6f7a16494",
				List: listToolchainCopies,
				Live: func(e Entry, h Heads) bool { return e.Meta != "" && h.Patches[e.Meta] },
			},
			{
				Name: "std snapshot",
				Size: "one inode once: a snapshot shared by several tools (std/content) counts once, with every name that links it",
				Rule: "live when one of its names is under std/TAG of a live head's tool (Tag); a name in the old flat layout (std/KEY.snap) never is: no tool reads it",
				List: listStdSnapshots,
				Live: func(e Entry, h Heads) bool {
					for _, p := range e.Paths {
						if tag := filepath.Base(filepath.Dir(p)); tag != "std" && tag != "content" && h.Tags[tag] {
							return true
						}
					}
					return false
				},
			},
			{
				Name: "build output",
				Size: "the published module's files (modules/KEY)",
				Rule: "live when its manifest's compiler is a live head's identity",
				List: listModules,
				Live: func(e Entry, h Heads) bool { return h.Identities[e.Meta] },
			},
			{
				Name: "go build step",
				Size: "each file of go/plans, go/actions and go/blobs",
				Rule: "never live: an action keyed on its inputs that a build misses is compiled again, and the build's answer is the same",
				List: listFiles("go/plans", "go/actions", "go/blobs"),
				Live: func(Entry, Heads) bool { return false },
			},
			{
				Name: "lint copies",
				Size: "each module's file of lint copies (lint/NAME)",
				Rule: "never live: a lint that misses an entry reads the package's trees again, and its answer is the same",
				List: listFiles("lint"),
				Live: func(Entry, Heads) bool { return false },
			},
			{
				Name: "residue answers",
				Size: "each repository's file of the tree rules' answers (residue/NAME)",
				Rule: "never live: a run that misses an answer runs the rule again, and its answer is the same",
				List: listFiles("residue"),
				Live: func(Entry, Heads) bool { return false },
			},
			{
				Name: "toolchain release",
				Size: "the release tree (toolchain/R/release)",
				Rule: "live when a live head's lock ports the release",
				List: listReleases,
				Live: func(e Entry, h Heads) bool { return h.Releases[e.Meta] },
			},
			{
				Name: "proof",
				Size: "the laws folder, every verdict file of it",
				Rule: "always live: the writer's identity is hashed into the verdict's name, so no head can be ruled out; the count cap (build's lawCap) bounds them",
				List: listTop("laws"),
				Live: func(Entry, Heads) bool { return true },
			},
			{
				Name: "verdict",
				Size: "each top-level folder or file of results, warm, foreignkeys, seed and fix",
				Rule: "always live: bounded by the emission trim's age pass, which knows their use marks",
				List: listTop("results", "warm", "foreignkeys", "seed", "fix"),
				Live: func(Entry, Heads) bool { return true },
			},
			{
				Name: "download",
				Size: "the folder (gomod-examples, opentui, toolchain/pins, toolchain/probe-K)",
				Rule: "always live: a miss needs the network",
				List: listDownloads,
				Live: func(Entry, Heads) bool { return true },
			},
			{
				Name: "obs object",
				Size: "the object's folder (obs/ID: its header and its segments file)",
				Rule: "never live: recordings, experiments and stops go least recently used first under the cap; an object an experiment cites is to be held while the experiment is (BENCH-NATIVE, with the first exp_ object)",
				List: listTop("obs"),
				Live: func(Entry, Heads) bool { return false },
			},
			{
				Name: headKind,
				Size: "each record of heads",
				Rule: "live while its head is (LoadHeads): a process holds it, or its executable is the file it recorded",
				List: listTop("heads"),
				Live: func(e Entry, h Heads) bool { return !h.dead[e.Paths[0]] },
			},
		}
	})
	return kindsTable
}

// otherKind is the kind of every name no declared kind lists (staging,
// private, the stamps, a folder a later tool adds): live, owned by its own
// locks and trims.
const otherKind = "other"

// headKind is the kind of the head records, which only removeRecord
// removes: under the record's lock, so never one a process just took.
const headKind = "head"

// KindBytes is one kind's line of a measurement.
type KindBytes struct {
	Kind      string `json:"kind"`
	Entries   int    `json:"entries"`
	Bytes     int64  `json:"bytes"`
	LiveBytes int64  `json:"liveBytes"`
	// Removed is what the eviction removed (or, in a plan, would remove).
	Removed      int   `json:"removed"`
	RemovedBytes int64 `json:"removedBytes"`
}

// OverCap is the store's one report when every entry left is live and the
// store is still over its cap.
type OverCap struct {
	Tag    string      `json:"_tag"`
	Cap    int64       `json:"cap"`
	Bytes  int64       `json:"bytes"`
	ByKind []KindBytes `json:"byKind"`
}

func (o OverCap) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "ergo: the store holds %d bytes, over its cap of %d (%s), and every entry left is live:", o.Bytes, o.Cap, CapVariable)
	for _, k := range o.ByKind {
		if k.Bytes > 0 {
			fmt.Fprintf(&b, " %s %d;", k.Kind, k.Bytes)
		}
	}
	return strings.TrimSuffix(b.String(), ";")
}

// Result is one eviction or plan of a root.
type Result struct {
	Cap    int64       `json:"cap"`
	Before int64       `json:"before"`
	After  int64       `json:"after"`
	ByKind []KindBytes `json:"byKind"`
	// Removed are the removed entries' first paths, in removal order.
	Removed []string `json:"removed"`
	// Entries is how many entries the root holds; Examined counts the
	// entries the eviction looked at, its listing and its removals.
	Entries  int `json:"entries"`
	Examined int `json:"examined"`
	// Held counts entries passed over because a build held them.
	Held int      `json:"held"`
	Over *OverCap `json:"over,omitempty"`
}

// Measure lists root's entries by kind, each marked live by its kind's
// rule against h. It removes nothing.
func Measure(root string, h Heads) []Entry {
	w := &walker{root: root, inodes: map[inodeKey]bool{}}
	claimed := map[string]bool{}
	var all []Entry
	for _, k := range Kinds() {
		for _, e := range k.List(w) {
			e.Kind = k.Name
			e.Live = k.Live(e, h)
			all = append(all, e)
			claimed[topName(root, e.Paths[0])] = true
		}
	}
	// Names that hold kinds' entries are claimed as a whole folder: the
	// rest of such a folder (toolchain/R/lock, irc/toolchain/R/used) is
	// other, counted once here.
	names, _ := os.ReadDir(root)
	for _, n := range names {
		path := filepath.Join(root, n.Name())
		if claimed[n.Name()] {
			for _, rest := range w.rest(path) {
				all = append(all, Entry{Kind: otherKind, Paths: []string{rest}, Bytes: w.bytes(rest), Live: true})
			}
			continue
		}
		all = append(all, Entry{Kind: otherKind, Paths: []string{path}, Bytes: w.bytes(path), Live: true})
	}
	return all
}

// Plan is the eviction of root's entries to cap against h, without
// removing anything: what Evict would remove, by kind, and the size after.
func Plan(root string, h Heads, cap int64) Result {
	return evict(Measure(root, h), cap, func(Entry) bool { return true })
}

// Evict removes, from root, the entries an eviction to cap against h
// takes, each under the rules of the package comment. An entry a build
// holds stays, and the next one in the order goes in its place.
func Evict(root string, h Heads, cap int64) Result {
	return evict(Measure(root, h), cap, func(e Entry) bool { return remove(root, e) })
}

// evict is the eviction of entries to cap: it takes the non-live ones,
// the kinds with the most non-live bytes first and the least recently used
// first in a kind, while the total is over cap. take removes one entry and
// reports whether it did; one it could not remove counts as held.
func evict(entries []Entry, cap int64, take func(Entry) bool) Result {
	r := Result{Cap: cap, Entries: len(entries), Examined: len(entries)}
	byKind := map[string]*KindBytes{}
	var kinds []string
	var dead []Entry
	for _, e := range entries {
		k := byKind[e.Kind]
		if k == nil {
			k = &KindBytes{Kind: e.Kind}
			byKind[e.Kind] = k
			kinds = append(kinds, e.Kind)
		}
		k.Entries++
		k.Bytes += e.Bytes
		r.Before += e.Bytes
		if e.Live {
			k.LiveBytes += e.Bytes
		} else {
			dead = append(dead, e)
		}
	}
	r.After = r.Before
	slices.SortStableFunc(dead, func(a, b Entry) int {
		ka, kb := byKind[a.Kind], byKind[b.Kind]
		if c := cmp.Compare(kb.Bytes-kb.LiveBytes, ka.Bytes-ka.LiveBytes); c != 0 {
			return c
		}
		if c := strings.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		if c := a.Used.Compare(b.Used); c != 0 {
			return c
		}
		return strings.Compare(a.Paths[0], b.Paths[0])
	})
	for _, e := range dead {
		if r.After <= cap {
			break
		}
		r.Examined++
		if !take(e) {
			r.Held++
			continue
		}
		r.Removed = append(r.Removed, e.Paths[0])
		r.After -= e.Bytes
		byKind[e.Kind].Removed++
		byKind[e.Kind].RemovedBytes += e.Bytes
	}
	for _, name := range kinds {
		r.ByKind = append(r.ByKind, *byKind[name])
	}
	slices.SortStableFunc(r.ByKind, func(a, b KindBytes) int { return cmp.Compare(b.Bytes, a.Bytes) })
	if r.After > cap {
		r.Over = &OverCap{Tag: "StoreOverCap", Cap: cap, Bytes: r.After, ByKind: r.ByKind}
	}
	return r
}

// remove takes entry e out of root, and reports whether it did.
func remove(root string, e Entry) bool {
	if e.Kind == headKind {
		return removeRecord(e.Paths[0])
	}
	if !e.Dir {
		gone := false
		for _, p := range e.Paths {
			if os.Remove(p) == nil {
				gone = true
			}
		}
		return gone
	}
	if !takeAside(root, e.Paths[0]) {
		return false
	}
	for _, p := range e.Paths[1:] {
		takeAside(root, p)
	}
	return true
}

// Tag is the folder name of a tool's identity in the store: the first 16
// hex digits of its digest.
func Tag(identity string) string {
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])[:16]
}

func topName(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	return first
}

// walker counts bytes under root, each inode once across one measurement,
// and remembers the paths kinds listed.
type walker struct {
	root   string
	inodes map[inodeKey]bool
	listed []string
}

// bytes is the apparent size of path's regular files and links, without
// following a link, each inode not counted before.
func (w *walker) bytes(path string) int64 {
	var n int64
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if k, ok := inodeOf(info); ok {
			if w.inodes[k] {
				return nil
			}
			w.inodes[k] = true
		}
		n += info.Size()
		return nil
	})
	return n
}

// entry is the entry at path of a kind, its bytes counted and its use the
// later of its own modification time and used's.
func (w *walker) entry(path, meta string, used time.Time) (Entry, bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return Entry{}, false
	}
	w.listed = append(w.listed, path)
	at := info.ModTime()
	if used.After(at) {
		at = used
	}
	return Entry{Paths: []string{path}, Bytes: w.bytes(path), Used: at, Dir: info.IsDir(), Meta: meta}, true
}

// rest is what lies under the top-level folder path that no kind listed:
// the names beside listed entries, at the depth of the listed ones'
// parents.
func (w *walker) rest(path string) []string {
	listed := map[string]bool{}
	parents := map[string]bool{}
	for _, p := range w.listed {
		if p == path || strings.HasPrefix(p, path+string(filepath.Separator)) {
			listed[p] = true
			for d := filepath.Dir(p); len(d) >= len(path); d = filepath.Dir(d) {
				parents[d] = true
				if d == path {
					break
				}
			}
		}
	}
	var out []string
	var walk func(dir string)
	walk = func(dir string) {
		names, _ := os.ReadDir(dir)
		for _, n := range names {
			p := filepath.Join(dir, n.Name())
			switch {
			case listed[p]:
			case parents[p]:
				walk(p)
			default:
				out = append(out, p)
			}
		}
	}
	if parents[path] && !listed[path] {
		walk(path)
	}
	return out
}

// listTop lists each name of the folders dirs (relative to the root) as an
// entry.
func listTop(dirs ...string) func(w *walker) []Entry {
	return func(w *walker) []Entry {
		var out []Entry
		for _, d := range dirs {
			dir := filepath.Join(w.root, filepath.FromSlash(d))
			names, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, n := range names {
				if e, ok := w.entry(filepath.Join(dir, n.Name()), "", time.Time{}); ok {
					out = append(out, e)
				}
			}
		}
		return out
	}
}

// listFiles lists each file of the folders dirs as an entry.
func listFiles(dirs ...string) func(w *walker) []Entry { return listTop(dirs...) }

// listToolchainCopies lists the patched copies of the shared IR compiler
// root (irc), with their manifest's patch, and those of the old root,
// with none.
func listToolchainCopies(w *walker) []Entry {
	var out []Entry
	shared, _ := filepath.Glob(filepath.Join(w.root, "irc", "toolchain", "*", "patched-*"))
	for _, p := range shared {
		var m struct {
			Inputs map[string]string `json:"inputs"`
		}
		data, _ := os.ReadFile(filepath.Join(p, "manifest.json"))
		_ = json.Unmarshal(data, &m)
		used := time.Time{}
		if info, err := os.Stat(filepath.Join(filepath.Dir(p), "used", filepath.Base(p))); err == nil {
			used = info.ModTime()
		}
		if e, ok := w.entry(p, m.Inputs["patch"], used); ok {
			// The entry's work folder (irc.go: the IR files' copies and the
			// go-text cache beside the read-only entry) goes with it.
			work := filepath.Join(filepath.Dir(p), "work", filepath.Base(p))
			if _, err := os.Lstat(work); err == nil {
				w.listed = append(w.listed, work)
				e.Paths = append(e.Paths, work)
				e.Bytes += w.bytes(work)
			}
			out = append(out, e)
		}
	}
	for _, pattern := range []string{"patched-*", "baselink-*"} {
		old, _ := filepath.Glob(filepath.Join(w.root, "toolchain", "*", pattern))
		for _, p := range old {
			if e, ok := w.entry(p, "", time.Time{}); ok {
				out = append(out, e)
			}
		}
	}
	return out
}

// listReleases lists the managed releases, toolchain/R.GOOS-GOARCH/release,
// each with its release name R.
func listReleases(w *walker) []Entry {
	var out []Entry
	dirs, _ := filepath.Glob(filepath.Join(w.root, "toolchain", "*", "release"))
	for _, p := range dirs {
		name := filepath.Base(filepath.Dir(p))
		release := name
		if i := strings.LastIndex(name, "."); i > 0 {
			release = name[:i]
		}
		if e, ok := w.entry(p, release, time.Time{}); ok {
			out = append(out, e)
		}
	}
	return out
}

// listDownloads lists the folders a miss would fetch from the network.
func listDownloads(w *walker) []Entry {
	var out []Entry
	for _, d := range []string{"gomod-examples", "opentui", filepath.Join("toolchain", "pins")} {
		if e, ok := w.entry(filepath.Join(w.root, d), "", time.Time{}); ok {
			out = append(out, e)
		}
	}
	probes, _ := filepath.Glob(filepath.Join(w.root, "toolchain", "probe-*"))
	for _, p := range probes {
		if e, ok := w.entry(p, "", time.Time{}); ok {
			out = append(out, e)
		}
	}
	return out
}

// listModules lists the published modules, each with its manifest's
// compiler identity.
func listModules(w *walker) []Entry {
	var out []Entry
	dir := filepath.Join(w.root, "modules")
	names, _ := os.ReadDir(dir)
	for _, n := range names {
		p := filepath.Join(dir, n.Name())
		var m struct {
			Input struct {
				Compiler string `json:"compiler"`
			} `json:"input"`
		}
		data, _ := os.ReadFile(filepath.Join(p, "ergo-manifest.json"))
		_ = json.Unmarshal(data, &m)
		if e, ok := w.entry(p, m.Input.Compiler, time.Time{}); ok {
			out = append(out, e)
		}
	}
	return out
}

// listStdSnapshots lists the std snapshots, one entry per inode: the
// shared content and every name that links it (std/TAG/KEY.snap,
// std/content/DIGEST.snap, an old std/KEY.snap).
func listStdSnapshots(w *walker) []Entry {
	std := filepath.Join(w.root, "std")
	var paths []string
	for _, pattern := range []string{"*.snap", filepath.Join("*", "*.snap")} {
		found, _ := filepath.Glob(filepath.Join(std, pattern))
		paths = append(paths, found...)
	}
	slices.Sort(paths)
	groups := map[inodeKey]int{}
	var out []Entry
	for _, p := range paths {
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		w.listed = append(w.listed, p)
		k, ok := inodeOf(info)
		if i, seen := groups[k]; ok && seen {
			out[i].Paths = append(out[i].Paths, p)
			if info.ModTime().After(out[i].Used) {
				out[i].Used = info.ModTime()
			}
			continue
		}
		e := Entry{Paths: []string{p}, Used: info.ModTime()}
		if !ok || !w.inodes[k] {
			e.Bytes = info.Size()
		}
		if ok {
			w.inodes[k] = true
			groups[k] = len(out)
		}
		out = append(out, e)
	}
	return out
}
