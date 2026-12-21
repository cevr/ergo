package kernelprobe_test

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestWorkerMallocHasOneArena: the worker's C side allocates from one malloc
// arena, so no thread that ran a VM call keeps a secondary arena at the peak
// of the largest snapshot it ever ran. It counts the worker's secondary glibc
// arenas (unnamed anonymous rw-p mappings that start on a 64 MiB boundary,
// outside Go's heap range) after one cell and twelve snapshots. It builds and
// runs the worker because the question is the mappings of the real process
// (glibc's malloc behind the static link, called from the threads Go's
// runtime gives cgo calls), which no in-process check reaches.
func TestWorkerMallocHasOneArena(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("glibc malloc arenas and /proc/<pid>/maps are Linux's; macOS's allocator has no such arenas (the Mac build is the Mac root's)")
	}
	needsBuild(t)
	bin := builtWorker(t)
	w := startWorker(t, bin, "GOGC=100", "GOMAXPROCS=6")
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	const code = `big = {} for i = 1, 2000 do big[i] = { file = "f" .. i, line = i, text = string.rep("x", 150) } end return #big`
	if e := w.cell("big", code, nil, nil); e.Status != "ok" || string(e.Value) != "2000" {
		t.Fatalf("the cell ended %s with %s, want ok with 2000", e.Status, e.Value)
	}
	for i := 0; i < 12; i++ {
		w.send(`{"type":"snapshot"}`)
		if f := w.next(); f.Type != "stored" {
			t.Fatalf("snapshot %d: got %+v, want stored", i+1, f)
		}
	}
	arenas := secondaryArenas(t, w.cmd.Process.Pid)
	if len(arenas) != 0 {
		t.Fatalf("%d secondary malloc arenas after one cell and twelve snapshots (%s): glibc made a malloc arena per thread: each keeps the peak of the snapshots its thread ran", len(arenas), strings.Join(arenas, ", "))
	}
	t.Logf("no secondary malloc arena; private memory %d kB after one 2,000-row cell and twelve snapshots", w.privateKB())
	w.close()
}

// secondaryArenas lists, as start+size, the mappings of /proc/<pid>/maps
// that have no name, are rw-p, start on a 64 MiB boundary (glibc's
// HEAP_MAX_SIZE alignment of a secondary arena) and lie outside
// 0xc000000000..0xd000000000 (Go's heap arenas, unnamed on a kernel that
// names no anonymous mapping).
func secondaryArenas(t *testing.T, pid int) []string {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, line := range strings.Split(string(b), "\n") {
		fs := strings.Fields(line)
		if len(fs) != 5 || fs[1] != "rw-p" {
			continue
		}
		lo, hi, ok := strings.Cut(fs[0], "-")
		if !ok {
			t.Fatalf("maps: %q", line)
		}
		start, err1 := strconv.ParseUint(lo, 16, 64)
		end, err2 := strconv.ParseUint(hi, 16, 64)
		if err1 != nil || err2 != nil {
			t.Fatalf("maps: %q", line)
		}
		if start%(64<<20) != 0 || (start >= 0xc000000000 && start < 0xd000000000) {
			continue
		}
		found = append(found, fmt.Sprintf("%x+%dk", start, (end-start)>>10))
	}
	return found
}
