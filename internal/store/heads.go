package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Head is a tool that uses the store, as its record (Root/heads/TAG.json)
// keeps it: its identity, the executable that has it, and what the
// entries of other kinds name it by (the patch digests and releases its
// lock ports).
type Head struct {
	Identity string   `json:"identity"`
	Exe      string   `json:"exe,omitempty"`
	Stat     FileStat `json:"stat"`
	Patches  []string `json:"patches,omitempty"`
	Releases []string `json:"releases,omitempty"`
}

// FileStat is what says that a file is still the one recorded: its
// device, inode, size and modification time.
type FileStat struct {
	Dev   uint64 `json:"dev"`
	Ino   uint64 `json:"ino"`
	Size  int64  `json:"size"`
	MTime int64  `json:"mtime"`
}

// Heads is what an eviction reads liveness from: the identities of the
// live heads, their folder tags (Tag), and the patches and releases their
// locks port.
type Heads struct {
	Identities map[string]bool
	Tags       map[string]bool
	Patches    map[string]bool
	Releases   map[string]bool
	// dead are the records of heads that are not live.
	dead map[string]bool
}

// Add makes h a live head of hs.
func (hs *Heads) Add(h Head) {
	if hs.Identities == nil {
		hs.Identities, hs.Tags, hs.Patches, hs.Releases = map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	}
	hs.Identities[h.Identity] = true
	hs.Tags[Tag(h.Identity)] = true
	for _, p := range h.Patches {
		hs.Patches[p] = true
	}
	for _, r := range h.Releases {
		hs.Releases[r] = true
	}
}

func (hs *Heads) markDead(path string) {
	if hs.dead == nil {
		hs.dead = map[string]bool{}
	}
	hs.dead[path] = true
}

// LoadHeads reads the head records of root: a record is live while a
// process holds it (Register) or while its executable is the file it
// recorded. The heads in extra are live too (the running tool's own).
func LoadHeads(root string, extra ...Head) Heads {
	var hs Heads
	hs.Add(Head{})
	for _, h := range extra {
		hs.Add(h)
	}
	paths, _ := filepath.Glob(filepath.Join(root, "heads", "*.json"))
	slices.Sort(paths)
	for _, p := range paths {
		data, err := os.ReadFile(p)
		var h Head
		if err != nil || json.Unmarshal(data, &h) != nil || h.Identity == "" {
			hs.markDead(p)
			continue
		}
		if held(p) || (h.Exe != "" && statOf(h.Exe) == h.Stat) {
			hs.Add(h)
			continue
		}
		hs.markDead(p)
	}
	delete(hs.Identities, "")
	return hs
}

var registered struct {
	sync.Mutex
	held map[string]*os.File
}

// Register records h as a head of root (its executable's status included,
// when h.Exe names one) and holds the record for the rest of the process,
// so no eviction counts this tool dead while it runs, even if its
// executable is replaced. It is idempotent in a process; it writes the
// record only when it is missing or differs.
func Register(root string, h Head) error {
	if root == "" || h.Identity == "" {
		return nil
	}
	if h.Exe != "" {
		h.Stat = statOf(h.Exe)
	}
	path := filepath.Join(root, "heads", Tag(h.Identity)+".json")
	registered.Lock()
	defer registered.Unlock()
	if registered.held[path] != nil {
		return nil
	}
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// An eviction may remove a dead record between the open and the lock:
	// a lock on a record no longer at path holds nothing, so try again.
	for range 4 {
		if old, err := os.ReadFile(path); err != nil || string(old) != string(data) {
			if err := writeAtomic(path, data); err != nil {
				return err
			}
		}
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		if lockShared(f) != nil {
			f.Close()
			return nil
		}
		if sameFile(f, path) {
			if registered.held == nil {
				registered.held = map[string]*os.File{}
			}
			registered.held[path] = f
			return nil
		}
		f.Close()
	}
	return nil
}

// writeAtomic writes data to path by a rename, so a reader sees all of it
// or the file before.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil && cerr == nil {
		if err := os.Rename(tmp.Name(), path); err == nil {
			return nil
		} else {
			werr = err
		}
	}
	os.Remove(tmp.Name())
	if werr != nil {
		return werr
	}
	return cerr
}
