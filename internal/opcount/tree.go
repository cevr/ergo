package opcount

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Event is one hardware counter of a Tree.
type Event int

const (
	// Instructions counts retired user-space instructions.
	Instructions Event = iota
	// CacheMisses counts user-space last-level cache misses.
	CacheMisses
)

// Events are every event a Tree counts, in reading order.
var Events = []Event{Instructions, CacheMisses}

func (e Event) String() string {
	switch e {
	case Instructions:
		return "instructions"
	case CacheMisses:
		return "cache-misses"
	}
	return "event(" + strconv.Itoa(int(e)) + ")"
}

func eventNamed(name string) (Event, bool) {
	for _, e := range Events {
		if e.String() == name {
			return e, true
		}
	}
	return 0, false
}

// TreeVariable names the descriptors of a handed-over Tree in a command's
// environment, in Spec's form.
const TreeVariable = "ERGO_PERF_FDS"

// Tree is a counter of a process tree that can be read while the tree
// runs: one descriptor an event. A measuring process opens it (OpenTree)
// before it starts a command; every process and thread the command starts
// from then on is counted. The measuring process can hand the descriptors
// to the command (Files, Spec, TreeVariable) so the command reads the same
// counter at the boundaries of its own regions (InheritTree): a region's
// count is the difference of two readings, on one scale with the tree's
// total, so regions and total can be checked to conserve. It is the
// counter piece a profiler of regions is built on (std/profile, `ergo
// profile`); sampling is Count's and CountShares'.
type Tree struct {
	events []Event
	files  []*os.File
}

// Events are the tree counter's events, in the order Read answers them.
func (t *Tree) Events() []Event { return t.events }

// Files are the tree counter's descriptors, in event order: the
// command's exec.Cmd.ExtraFiles, so it can read the counter (Spec).
func (t *Tree) Files() []*os.File { return t.files }

// Spec is TreeVariable's value for a command that receives Files as its
// descriptors from first on (3 for the first of exec.Cmd.ExtraFiles):
// "instructions=3,cache-misses=4".
func (t *Tree) Spec(first int) string {
	parts := make([]string, len(t.events))
	for i, e := range t.events {
		parts[i] = e.String() + "=" + strconv.Itoa(first+i)
	}
	return strings.Join(parts, ",")
}

// Close closes the tree counter's descriptors.
func (t *Tree) Close() {
	for _, f := range t.files {
		f.Close()
	}
}

// InheritTree is the tree counter whose descriptors spec names (Spec's
// form). The descriptors close on exec: the processes the command starts
// are counted, and do not receive them.
func InheritTree(spec string) (*Tree, error) {
	t := &Tree{}
	for _, part := range strings.Split(spec, ",") {
		name, fd, ok := strings.Cut(part, "=")
		e, known := eventNamed(name)
		n, err := strconv.Atoi(fd)
		if !ok || !known || err != nil || n < 0 {
			t.Close()
			return nil, fmt.Errorf("opcount: %s=%q: want EVENT=FD,... with EVENT one of instructions, cache-misses", TreeVariable, spec)
		}
		f, err := inheritFD(n, e)
		if err != nil {
			t.Close()
			return nil, err
		}
		t.events, t.files = append(t.events, e), append(t.files, f)
	}
	return t, nil
}
