package build

import (
	"os"
	"runtime"
	"syscall"
	"testing"

	"ergo.local/prototype/internal/stage"
)

func init() { platformHelpers["link-garbage"] = linkGarbageHelper }

// garbageBytes is what the link-garbage helper allocates, a MiB at a time,
// keeping none of it; garbageBound is the RLIMIT_DATA it sets on itself
// first, so the kernel stops it whatever its collector does.
const (
	garbageBytes = 768 << 20
	garbageBound = 1 << 30
)

// garbageSink keeps each allocation from being optimized away.
var garbageSink []byte

// linkGarbageHelper stands in for a user link whose heap grows: it
// allocates garbageBytes of garbage, under the collector settings it was
// started with.
func linkGarbageHelper() int {
	if err := syscall.Setrlimit(syscall.RLIMIT_DATA, &syscall.Rlimit{Cur: garbageBound, Max: garbageBound}); err != nil {
		return 1
	}
	for range garbageBytes >> 20 {
		garbageSink = make([]byte, 1<<20)
		for i := 0; i < len(garbageSink); i += 4096 {
			garbageSink[i] = 1 // touch each page: resident
		}
	}
	runtime.KeepAlive(garbageSink)
	return 0
}

// TestUserLinkStaysUnderItsMemoryLimit (FT11g): a user link runs with the
// collector off up to a memory limit, so one that allocates far past the
// limit stays near it: the helper, standing in for the linker, allocates
// 768 MiB of garbage under a limit of 64 MiB and peaks under 160 MiB
// (counted by user_link_rss; the collector off and no limit would keep
// all 768 MiB). A base image's or a layer's link is stock: the counter
// counts user links alone. Mutant: ft-link-memory-limit-dropped.
func TestUserLinkStaysUnderItsMemoryLimit(t *testing.T) {
	saved := userLinkMemory
	userLinkMemory = 64 << 20
	t.Cleanup(func() { userLinkMemory = saved })
	t.Setenv(helperVariable, "link-garbage")
	d := &direct{module: Module{Dir: t.TempDir()}}
	before := stage.Get(stage.UserLinkRSS)
	if err := d.runLink(os.Args[0], nil, stage.Links); err != nil {
		t.Fatal(err)
	}
	peak := stage.Get(stage.UserLinkRSS) - before
	t.Logf("the user link peaked at %d MiB", peak>>20)
	if peak <= 0 || peak > 160<<20 {
		t.Errorf("the user link peaked at %d MiB; want at most 160 MiB under a 64 MiB limit", peak>>20)
	}
	if err := d.runLink(os.Args[0], nil, stage.BaseImages); err != nil {
		t.Fatal(err)
	}
	if got := stage.Get(stage.UserLinkRSS) - before; got != peak {
		t.Errorf("a base image's link added %d bytes to user_link_rss", got-peak)
	}
}
