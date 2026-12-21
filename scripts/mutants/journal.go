package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// A run survives its own death (GT-BOUND: three lanes had full mutant runs
// killed by server restarts and judged the rest by hand). Each verdict, and
// each named test's run on the unmutated tree (a baseline), is appended to
// the journal of the tree as it lands, and synced; a run of the same tree
// (Config.JournalDir, the tree key, its root and -all/-compiles name the
// file) takes the verdicts and baselines it holds and judges only the rest.
// An exclusive lock prevents two concurrent runs on the same tree from
// corrupting or removing each other's journal. A complete run removes its
// journal. An interrupted verdict is never written.

// journal is the open journal of one tree.
type journal struct {
	path      string
	lockPath  string
	lockF     *os.File
	mu        sync.Mutex
	f         *os.File
	results   map[string]Result
	baselines map[string]*covTest
	// tree are the baselines taken on the schemata tree (journalEntry.Tree).
	tree map[string]bool
}

// plain are the tests whose journaled baseline ran on the unmutated tree.
func (j *journal) plain() map[string]bool {
	out := map[string]bool{}
	for id := range j.baselines {
		if !j.tree[id] {
			out[id] = true
		}
	}
	return out
}

// journalEntry is one line of the journal: a verdict or a baseline.
type journalEntry struct {
	Result   *Result  `json:"result,omitempty"`
	Baseline *covTest `json:"baseline,omitempty"`
	// Tree marks a Baseline run on the schemata tree with no mutant
	// enabled, not on the unmutated tree. A journal that lacks it (an
	// older tool's) reads every Baseline as the unmutated tree's, and an
	// older tool reads this one so too: the same program's run.
	Tree bool `json:"tree,omitempty"`
}

// resultKey names a row in the journal: its ledger and its name.
func resultKey(ledger, name string) string {
	if abs, err := filepath.Abs(ledger); err == nil {
		ledger = abs
	}
	return ledger + "\x00" + name
}

// journalName names the journal file for this engine's tree, root, suites
// and mode. Including the root separates concurrent runs on different lanes
// even when their non-ledger files and suites match.
func (e *engine) journalName() string {
	root := e.cfg.Root
	if root != "" {
		if abs, err := filepath.Abs(root); err == nil {
			root = abs
		}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s", e.key, root)
	name := hex.EncodeToString(h.Sum(nil))[:16]
	switch {
	case e.compileOnly:
		name += "-compiles"
	case e.cfg.All:
		name += "-all"
	}
	return name
}

func sameFile(f *os.File, path string) bool {
	openInfo, err := f.Stat()
	if err != nil {
		return false
	}
	pathInfo, err := os.Stat(path)
	return err == nil && os.SameFile(openInfo, pathInfo)
}

func flockNB(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

func acquireJournalLock(lockPath string) (*os.File, error) {
	for range 16 {
		lockF, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			return nil, err
		}
		err = flockNB(lockF)
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			data, _ := os.ReadFile(lockPath)
			lockF.Close()
			if pid := strings.TrimSpace(string(data)); pid != "" {
				return nil, fmt.Errorf("another run is judging these rows: pid %s", pid)
			}
			return nil, errors.New("another run is judging these rows")
		}
		if err != nil {
			lockF.Close()
			return nil, err
		}
		if sameFile(lockF, lockPath) {
			_ = lockF.Truncate(0)
			_, _ = lockF.Seek(0, 0)
			_, _ = fmt.Fprintf(lockF, "%d\n", os.Getpid())
			return lockF, nil
		}
		lockF.Close()
	}
	return nil, errors.New("another run is judging these rows")
}

// openJournal reads the journal of the engine's tree, if any, and opens it
// for appending. With no JournalDir it keeps nothing.
func (e *engine) openJournal() (*journal, error) {
	j := &journal{results: map[string]Result{}, baselines: map[string]*covTest{}, tree: map[string]bool{}}
	if e.cfg.JournalDir == "" {
		return j, nil
	}
	j.path = filepath.Join(e.cfg.JournalDir, e.journalName()+".jsonl")
	j.lockPath = j.path + ".lock"
	if err := os.MkdirAll(e.cfg.JournalDir, 0o755); err != nil {
		return nil, err
	}
	lockF, err := acquireJournalLock(j.lockPath)
	if err != nil {
		return nil, err
	}
	j.lockF = lockF
	cleanupLock := func() {
		_ = os.Remove(j.lockPath)
		_ = j.lockF.Close()
		j.lockF = nil
	}
	if f, err := os.Open(j.path); err == nil {
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 1<<20), 16<<20)
		for scanner.Scan() {
			var entry journalEntry
			// A line cut by the death of the run that wrote it is not read.
			if json.Unmarshal(scanner.Bytes(), &entry) != nil {
				continue
			}
			switch {
			case entry.Result != nil && entry.Result.Status != "":
				j.results[resultKey(entry.Result.Ledger, entry.Result.Name)] = *entry.Result
			case entry.Baseline != nil:
				j.baselines[entry.Baseline.ID] = entry.Baseline
				j.tree[entry.Baseline.ID] = entry.Tree
			}
		}
		f.Close()
	} else if !errors.Is(err, fs.ErrNotExist) {
		cleanupLock()
		return nil, err
	}
	f, err := os.OpenFile(j.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		cleanupLock()
		return nil, err
	}
	j.f = f
	return j, nil
}

// add appends an entry and syncs it.
func (j *journal) add(entry journalEntry) error {
	if j.f == nil {
		return nil
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, err := j.f.Write(append(line, '\n')); err != nil {
		return err
	}
	return j.f.Sync()
}

// close closes the journal; complete removes it.
func (j *journal) close(complete bool) error {
	if j.f == nil && j.lockF == nil {
		return nil
	}
	var err error
	if j.f != nil {
		err = j.f.Close()
		j.f = nil
	}
	if complete && err == nil {
		err = os.Remove(j.path)
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if j.lockF != nil {
		_ = os.Remove(j.lockPath)
		err = errors.Join(err, j.lockF.Close())
		j.lockF = nil
	}
	return err
}
