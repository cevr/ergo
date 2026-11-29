// Package profile is the host of std profile (docs/specs/native-backend/
// observability.md, Measure and compare): the counter tree a measuring
// process hands a program (TreeVariable), read by the program at the ends
// of its regions, and the sampler that runs a program under the counter
// tree and samples its user instructions with their call chains. Linux
// reads both through perf_event_open; elsewhere every body refuses
// ProfileNotOnThisOs. The C half for natively built programs is
// compiler/nativert's ergo_profile.c, which reads the same variables.
package profile

import (
	"os"
	"strconv"
	"strings"
)

// TreeVariable names the descriptors of the counter tree a measuring
// process hands the program: "instructions=3,cache-misses=4"
// (internal/opcount's Tree.Spec).
const TreeVariable = "ERGO_PERF_FDS"

// RegionsVariable names the file the program writes its regions to
// (internal/stage's regions format, each record with its parent).
const RegionsVariable = "ERGO_STAGE_REGIONS"

// ProfileReading is profile.Reading: the counter tree's user instructions
// and last-level cache misses.
type ProfileReading struct {
	Instructions uint64
	CacheMisses  uint64
}

// ProfileOff is profile.Off: no counter tree was handed over, or it could
// not be read; Reason says which.
type ProfileOff struct{ Reason string }

// Error is the failure's text.
func (e ProfileOff) Error() string { return "profile.Off{Reason:" + e.Reason + "}" }

// ProfileNoCounter is profile.NoCounter: an event the kernel would not
// open or count in full.
type ProfileNoCounter struct {
	Event  string
	Reason string
}

// Error is the failure's text.
func (e ProfileNoCounter) Error() string {
	return "profile.NoCounter{Event:" + e.Event + " Reason:" + e.Reason + "}"
}

// ProfileNotOnThisOs is profile.NotOnThisOs: this operating system has no
// perf_event_open.
type ProfileNotOnThisOs struct{ Os string }

// Error is the failure's text.
func (e ProfileNotOnThisOs) Error() string { return "profile.NotOnThisOs{Os:" + e.Os + "}" }

// ProfileFailed is profile.Failed: the program could not start.
type ProfileFailed struct {
	Name   string
	Reason string
}

// Error is the failure's text.
func (e ProfileFailed) Error() string {
	return "profile.Failed{Name:" + e.Name + " Reason:" + e.Reason + "}"
}

// ProfileRun is profile.Run: what a sampled run gave. Status is the exit
// status (128 plus the signal for a signalled end); the counts are the
// whole process tree's from its exec; each sample is its leaf address
// (Ips), its weight in instructions (Weights: the period the kernel
// sampled it at) and its call chain, leaf first, as ChainLens[i] words of
// Chains; Lost and Throttled count what the kernel dropped; Regions is the
// text of the regions file the program wrote ("" when none).
type ProfileRun struct {
	Status       int
	Stdout       string
	Stderr       string
	Instructions uint64
	CacheMisses  uint64
	Ips          []uint64
	Weights      []uint64
	ChainLens    []uint64
	Chains       []uint64
	Lost         uint64
	Throttled    uint64
	Regions      string
}

// ProfileRegionsPath is the regions file this process was asked to write,
// "" when none.
//
//ergo:host
//ergo:wait none
func ProfileRegionsPath() string { return os.Getenv(RegionsVariable) }

// ProfileWriteRegions replaces the regions file at path with text.
//
//ergo:host
//ergo:wait none
func ProfileWriteRegions(path string, text string) error {
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return ProfileOff{Reason: "write " + path + ": " + err.Error()}
	}
	return nil
}

// treeFds are the descriptors TreeVariable names, in the order
// instructions, cache-misses; a missing event is -1.
func treeFds(spec string) ([2]int, string) {
	fds := [2]int{-1, -1}
	if spec == "" {
		return fds, TreeVariable + " is unset: no counter tree was handed over"
	}
	for _, part := range strings.Split(spec, ",") {
		name, fd, ok := strings.Cut(part, "=")
		n, err := strconv.Atoi(fd)
		if !ok || err != nil || n < 0 {
			return fds, TreeVariable + "=" + spec + ": want EVENT=FD,..."
		}
		switch name {
		case "instructions":
			fds[0] = n
		case "cache-misses":
			fds[1] = n
		default:
			return fds, TreeVariable + "=" + spec + ": unknown event " + name
		}
	}
	if fds[0] < 0 {
		return fds, TreeVariable + "=" + spec + ": no instructions counter"
	}
	return fds, ""
}
