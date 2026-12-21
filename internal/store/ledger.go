package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// The size ledger, Root/store.size, keeps the store's size without a walk
// per write: its first line is "=BYTES FLOOR", the size the last eviction
// measured and, when that eviction ended over the cap with every entry
// live, that size again as the floor; each write appends "+BYTES". A write
// whose sum passes the cap and the floor runs an eviction under the claim
// of Root/store.lock (taken without waiting: a store another process is
// evicting is left to it), which measures the root, evicts and starts the
// ledger again. A missing or torn first line is a store never measured, so
// the next write measures it. A write appended while an eviction rewrites
// the ledger is not counted: the ledger only ever undercounts, and the next
// eviction measures.

const (
	ledgerName = "store.size"
	claimName  = "store.lock"
	// ledgerLines is how long the ledger grows before a write folds it.
	ledgerLines = 4096
)

// self is the running tool's head, which every eviction of this process
// counts live; SetSelf sets it.
var self struct {
	sync.Mutex
	head Head
}

// reporter receives the store's OverCap report. The default writes one
// line to standard error; ReportJSON makes it one JSON object.
var reporter = func(o OverCap) { fmt.Fprintln(os.Stderr, o.String()) }

// ReportJSON makes the OverCap report a JSON object on standard error
// (a command run with --json, whose standard output is its own report).
func ReportJSON() {
	reporter = func(o OverCap) {
		data, _ := json.Marshal(o)
		fmt.Fprintln(os.Stderr, string(data))
	}
}

// Wrote records that a write of n bytes went into the store at root and,
// when that takes the store over its cap (Cap of the environment), runs
// the eviction. It never fails the write: a ledger it cannot keep only
// delays the next measurement.
func Wrote(root string, n int64) {
	if root == "" || n <= 0 || !evicts {
		return
	}
	cap, err := Cap(os.Getenv)
	if err != nil {
		capRefusal.Do(func() { fmt.Fprintln(os.Stderr, "ergo:", err) })
	}
	path := filepath.Join(root, ledgerName)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(f, "+%d\n", n)
	_, _ = f.Seek(0, io.SeekStart)
	data, _ := io.ReadAll(f)
	f.Close()
	l := readLedger(data)
	if l.measured && (l.size <= cap || l.floor > 0 && l.size <= l.floor+cap/16) {
		if l.lines > ledgerLines {
			withClaim(root, func() {
				_ = writeAtomic(path, []byte(fmt.Sprintf("=%d %d\n", l.size, l.floor)))
			})
		}
		return
	}
	withClaim(root, func() { Run(root, cap) })
}

var capRefusal sync.Once

// Measured measures the store at root and evicts what is over the cap,
// as a write over the cap does: for the emission cache's due trim (at most
// hourly), which corrects a ledger that writers outside it (law verdicts,
// test results, a shared IR compiler's build) left short.
func Measured(root string) {
	if root == "" || !evicts {
		return
	}
	cap, _ := Cap(os.Getenv)
	withClaim(root, func() { Run(root, cap) })
}

// Run is the eviction of root to cap, as a write over the cap runs it:
// under the claim, against the heads of the root and this tool's own; it
// starts the ledger again and reports OverCap once per eviction that ends
// over the cap.
func Run(root string, cap int64) Result {
	self.Lock()
	own := self.head
	self.Unlock()
	path := filepath.Join(root, ledgerName)
	data, _ := os.ReadFile(path)
	before := readLedger(data)
	r := Evict(root, LoadHeads(root, own), cap)
	floor := int64(0)
	if r.Over != nil {
		floor = r.After
		if before.floor == 0 {
			reporter(*r.Over)
		}
	}
	_ = writeAtomic(path, []byte(fmt.Sprintf("=%d %d\n", r.After, floor)))
	return r
}

// withClaim runs fn while this process holds root's eviction claim, taken
// without waiting; when another process holds it, fn does not run.
func withClaim(root string, fn func()) {
	f, err := os.OpenFile(filepath.Join(root, claimName), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	if !tryLockExclusive(f) {
		return
	}
	fn()
}

type ledger struct {
	measured           bool
	size, floor, lines int64
}

func readLedger(data []byte) ledger {
	var l ledger
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		l.lines++
		if i == 0 && strings.HasPrefix(line, "=") {
			f := strings.Fields(line[1:])
			if len(f) == 2 {
				size, err1 := strconv.ParseInt(f[0], 10, 64)
				floor, err2 := strconv.ParseInt(f[1], 10, 64)
				if err1 == nil && err2 == nil {
					l.measured, l.size, l.floor = true, size, floor
				}
			}
			continue
		}
		if n, err := strconv.ParseInt(strings.TrimPrefix(line, "+"), 10, 64); err == nil && strings.HasPrefix(line, "+") {
			l.size += n
		}
	}
	return l
}

// SetSelf makes h the running tool's head for this process's evictions
// and registers it in root (Register).
func SetSelf(root string, h Head) error {
	self.Lock()
	self.head = h
	self.Unlock()
	return Register(root, h)
}

// WriteShared writes data to path as one name of a content file under
// contentDir (DIGEST plus path's extension): a second path with the same
// bytes links the same file, so the store keeps them once. The name
// appears by one rename, whole or not at all. It returns the bytes the
// store grew by: 0 when the content was there.
func WriteShared(contentDir, path string, data []byte) (int64, error) {
	sum := sha256.Sum256(data)
	content := filepath.Join(contentDir, hex.EncodeToString(sum[:])+filepath.Ext(path))
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	grew := int64(0)
	if info, err := os.Lstat(content); err != nil || !info.Mode().IsRegular() || info.Size() != int64(len(data)) {
		if err := writeAtomic(content, data); err != nil {
			return 0, err
		}
		grew = int64(len(data))
	}
	var nonce [8]byte
	_, _ = rand.Read(nonce[:])
	tmp := filepath.Join(filepath.Dir(path), ".link-"+hex.EncodeToString(nonce[:]))
	if err := os.Link(content, tmp); err != nil {
		// No hard links here (another file system, a limit), or an
		// eviction took the content between the write and the link: the
		// name gets its own copy.
		if err := writeAtomic(path, data); err != nil {
			return grew, err
		}
		return grew + int64(len(data)), nil
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return grew, err
	}
	return grew, nil
}
