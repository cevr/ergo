package testinputs

import (
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
)

// A sink receives what the observer saw a process tree do. The test log's
// recorder is one; an accessLog, which ergo task exec keys a command's
// result on, is the other. Both get every call; each keeps what its key
// needs.
type sink interface {
	// open: a file read (read) or opened for writing only, a folder listed.
	open(path string, read bool)
	// stat: a lookup, a failed one included.
	stat(path string)
	// exec: a program run, with the names of the variables it received.
	exec(path string, names []string)
	// wrote: what a call does to a path's content besides its lookup,
	// told before the lookup (or, for a write that keeps the content,
	// after the read the same open makes).
	wrote(path string, how writeRole)
	// peer: an address a process binds, connects or sends to.
	peer(p peer)
	fail(reason string)
	refuse(reason string)
	reason() string
	stop()
}

// A writeRole is what a call does to a path's content.
type writeRole uint8

const (
	writeNone  writeRole = iota
	writeWhole           // makes or removes the path whatever it held: creat, O_TRUNC, mkdir, unlink, a link's or rename's new name
	writePart            // changes it and keeps the rest: O_APPEND or no O_TRUNC, chmod, utime, truncate, an xattr
	writeMove            // moves its content away: a rename's old name, which held what the new one holds
	writeRead            // reads its content without opening it: a hard link's old name
)

// The address families a peer names.
const (
	familyUnix  = 1
	familyInet  = 2
	familyInet6 = 10
)

// A peer is an address a process binds, connects or sends to: a named
// AF_UNIX socket by its absolute path, an abstract AF_UNIX name, or an
// AF_INET or AF_INET6 address and port.
type peer struct {
	family uint16
	path   string // a named AF_UNIX socket's absolute path
	name   string // an abstract AF_UNIX name, or an IP address
	port   int
	bind   bool
}

// The test log keys no write and no peer: a write's lookup is its stat
// line, and a socket file's path is a stat line too.
func (r *recorder) wrote(string, writeRole) {}
func (r *recorder) peer(peer)              {}

// SnapKind is which state of a path an input holds.
type SnapKind uint8

const (
	// SnapRead: the content, as a read or a listing saw it (a file's
	// bytes, a folder's names).
	SnapRead SnapKind = iota + 1
	// SnapLookup: what a lookup saw (kind, a file's size and mode, a
	// link's target), not the content.
	SnapLookup
	// SnapExists: only the kind of object at the path, or that there is
	// none: what a write that replaces the path depends on (mkdir and
	// O_EXCL fail when it exists).
	SnapExists
)

// An Input is one state of a path a command depended on, as the Snap hook
// of ExecSpec described it when the command first depended on it.
type Input struct {
	Path  string
	Kind  SnapKind
	State string
}

// An accessLog keeps, for a command (Exec), every input: the state of each
// path at the first access that depends on what the path held before the
// run. An access after the tree replaced the path (writeWhole) depends on
// the tree's own write, so it is no input; a write that keeps the content
// (writePart, writeMove) takes the content as an input first. It also
// keeps the paths the tree wrote, and refuses the run (fail) when the tree
// talks to a process outside it: a socket it did not bind, the network.
//
// The observer's workers call it concurrently; snap runs outside the lock,
// while the calling thread waits at its notification, so the state is the
// one the call is about to see.
type accessLog struct {
	snap func(path string, kind SnapKind) string

	mu       sync.Mutex
	inputs   map[inputKey]string
	order    []inputKey
	written  map[string]bool
	bound    map[string]bool // AF_UNIX paths and abstract names the tree bound
	ports    map[int]bool    // AF_INET and AF_INET6 ports the tree bound
	failure  string
	stopped  bool
}

type inputKey struct {
	path string
	kind SnapKind
}

func newAccessLog(snap func(string, SnapKind) string) *accessLog {
	return &accessLog{snap: snap, inputs: map[inputKey]string{}, written: map[string]bool{}, bound: map[string]bool{}, ports: map[int]bool{}}
}

// normal returns the path an access log keeps for a path the observer
// decoded, or false for one that is no input: /proc, /dev and /sys, whose
// files are the kernel's view of the moment (declared not inputs, as the
// clock is). A path with ".." is resolved by its folder, as virtual does.
func normal(path string) (string, bool) {
	if virtual(path) {
		return "", false
	}
	if hasDotDot(path) {
		dir, base := filepath.Split(path)
		if base == ".." || base == "." {
			dir, base = path, ""
		}
		if physical, ok := physicalDir(dir); ok {
			return filepath.Join(physical, base), true
		}
	}
	return filepath.Clean(path), true
}

// depend takes path's state of kind as an input, unless the tree already
// replaced the path or the input is already taken.
func (l *accessLog) depend(path string, kind SnapKind) {
	k := inputKey{path, kind}
	l.mu.Lock()
	_, have := l.inputs[k]
	skip := have || l.written[path] || l.stopped
	l.mu.Unlock()
	if skip {
		return
	}
	state := l.snap(path, kind)
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, have := l.inputs[k]; !have && !l.stopped {
		l.inputs[k] = state
		l.order = append(l.order, k)
	}
}

func (l *accessLog) open(path string, read bool) {
	if p, ok := normal(path); ok && read {
		l.depend(p, SnapRead)
	}
}

func (l *accessLog) stat(path string) {
	if p, ok := normal(path); ok {
		l.depend(p, SnapLookup)
	}
}

// exec takes the program's content and its #! interpreters' as inputs.
// The variables need no key: the command's environment is the caller's,
// and every later one derives from it.
func (l *accessLog) exec(path string, _ []string) {
	for range 5 {
		if p, ok := normal(path); ok {
			l.depend(p, SnapRead)
		}
		if path = shebang(path); path == "" {
			return
		}
	}
}

func (l *accessLog) wrote(path string, how writeRole) {
	p, ok := normal(path)
	if !ok {
		return
	}
	switch how {
	case writeWhole:
		l.depend(p, SnapExists)
	case writePart, writeMove, writeRead:
		l.depend(p, SnapRead)
	}
	if how == writeRead {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.stopped {
		l.written[p] = true
	}
}

// peer refuses the run when the tree talks to something it did not start:
// a socket file or abstract name it did not bind, or a network address
// other than a loopback port it bound.
func (l *accessLog) peer(p peer) {
	key := p.path
	if p.path == "" && p.family == familyUnix {
		key = "@" + p.name
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped {
		return
	}
	if p.bind {
		if p.family == familyUnix {
			l.bound[key] = true
		} else {
			l.ports[p.port] = true
		}
		return
	}
	if l.failure != "" {
		return
	}
	switch {
	case p.family == familyUnix && !l.bound[key]:
		l.failure = "the command talked to a process outside it through socket " + key
	case p.family != familyUnix && !(net.ParseIP(p.name).IsLoopback() && l.ports[p.port]):
		l.failure = "the command used the network (" + net.JoinHostPort(p.name, strconv.Itoa(p.port)) + ")"
	}
}

func (l *accessLog) fail(reason string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.stopped && l.failure == "" {
		l.failure = reason
	}
}

func (l *accessLog) refuse(reason string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.failure == "" {
		l.failure = reason
	}
}

func (l *accessLog) reason() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.failure
}

func (l *accessLog) stop() {
	l.mu.Lock()
	l.stopped = true
	l.mu.Unlock()
}

// result returns the inputs, in the order the run first depended on them,
// and the paths it wrote, sorted.
func (l *accessLog) result() ([]Input, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	inputs := make([]Input, 0, len(l.order))
	for _, k := range l.order {
		inputs = append(inputs, Input{Path: k.path, Kind: k.kind, State: l.inputs[k]})
	}
	written := make([]string, 0, len(l.written))
	for p := range l.written {
		written = append(written, p)
	}
	slices.Sort(written)
	return inputs, written
}
