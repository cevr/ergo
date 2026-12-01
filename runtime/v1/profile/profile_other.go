//go:build !linux

package profile

import (
	"runtime"

	"github.com/cevr/ergo/runtime/rt"
)

// ProfileRead refuses: the counters are read through perf_event_open,
// Linux first.
//
//ergo:host
//ergo:wait none
func ProfileRead() (ProfileReading, error) {
	return ProfileReading{}, ProfileOff{Reason: "NotOnThisOs: " + runtime.GOOS + " has no perf_event_open"}
}

// ProfileSample refuses ProfileNotOnThisOs.
//
//ergo:host
//ergo:wait caller
func ProfileSample(t *rt.Task, path string, args []string, env map[string]string, dir string) (ProfileRun, error) {
	return ProfileRun{}, ProfileNotOnThisOs{Os: runtime.GOOS}
}
