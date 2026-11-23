package testinputs

import (
	"errors"
	"io"
)

// ExecSpec is a command for Exec to run under observation.
type ExecSpec struct {
	// Argv is the command and its arguments; Argv[0] is looked up on the
	// PATH of Env, under the filter.
	Argv []string
	// Env is the command's whole environment.
	Env []string
	// Dir is its working directory.
	Dir string
	// Stdout and Stderr receive its output; nil discards it.
	Stdout, Stderr io.Writer
	// Snap returns the state of path of the given kind, at the moment
	// the command first depends on it (called while the calling thread
	// waits). It is the key's own: Exec compares nothing.
	Snap func(path string, kind SnapKind) string
}

// ExecResult is what an observed command did.
type ExecResult struct {
	// Exit is the command's exit code (128 + the signal for a signal).
	Exit int
	// Reason is why the observation is incomplete, or "": a result with
	// a reason must not be reused.
	Reason string
	// Inputs are the states the command depended on, in the order it
	// first did; absolute paths.
	Inputs []Input
	// Written are the absolute paths its tree wrote, sorted.
	Written []string
}

// ErrNoObserver is Exec's error where no observer runs (another operating
// system or architecture): the command must run unkeyed.
var ErrNoObserver = errors.New("testinputs: no observer on this platform")
