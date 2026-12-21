package kernelprobe_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestWorkerCellStopsAtTheHeapLimit: the session's VM holds at most the
// open's limits.heapBytes. A cell that allocates without end under a 64 MiB
// limit ends with a HeapLimit error; the worker lives, the globals bound
// before it read back, its private memory grew by less than twice the limit,
// and the next cell has room. A caught memory error is an error like
// another. A restore of a binding the VM has no room for skips it and the
// session goes on. A VM left with no page for one more closure still
// collects, so the next cell has room. It builds and runs the worker because the allocator is the
// real VM's and the bound is on the real process (the kernel bound
// startWorker sets is what stops a worker whose VM has no limit), which no
// in-process check reaches.
func TestWorkerCellStopsAtTheHeapLimit(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := startWorker(t, bin, "GOGC=100", "MALLOC_ARENA_MAX=1")
	w.send(`{"type":"open","session":"s","limits":{"computeMs":3600000,"outputChars":65536,"heapBytes":67108864},"clock":0,"seed":1}`)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	a := w.privateKB()
	heapEnds(t, w, "a", `kept = 41 return kept`, "41")
	b := w.cell("b", `big = {} local i = 0 while true do i = i + 1 big[i] = string.rep("x", 1024) .. i end`, nil, nil)
	var msg string
	_ = json.Unmarshal(b.Value, &msg)
	if b.Status != "error" || !strings.HasPrefix(msg, "HeapLimit:") {
		t.Fatalf("the cell that allocates without end ended %s with %s, want error HeapLimit: the VM's allocator is not bounded", b.Status, b.Value)
	}
	after := w.privateKB()
	if after-a >= 2*65536 {
		t.Fatalf("the worker holds %d kB (%d kB before) after a cell that allocated without end under a 64 MiB limit: the VM's allocator is not bounded", after, a)
	}
	t.Logf("private memory %d kB before, %d kB after the cell stopped at the 64 MiB limit (%s)", a, after, msg)
	heapEnds(t, w, "c1", `return kept`, "41")
	heapEnds(t, w, "c2", `return #big > 0`, "true")
	heapEnds(t, w, "d1", `big = nil return 1`, "1")
	heapEnds(t, w, "d2", `local t = {} for i = 1, 1000 do t[i] = string.rep("y", 1024) end return #t`, "1000")
	heapEnds(t, w, "e", `local ok = pcall(function() local t = {} while true do t[#t + 1] = string.rep("z", 4096) end end) return ok`, "false")
	w.close()

	// A binding of 40,000 rows (about 10.8 MB in a VM) is stored by a worker
	// with the default limit and restored into one with an 8 MiB limit.
	big := startWorker(t, bin, "GOGC=100", "MALLOC_ARENA_MAX=1")
	big.send(openSession)
	if f := big.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	heapEnds(t, big, "rows", `big = {} for i = 1, 40000 do big[i] = { file = "src/module/file_" .. i .. ".ts", line = i, text = string.rep("x", 150) } end return #big`, "40000")
	big.send(`{"type":"snapshot"}`)
	stored := big.next()
	if stored.Type != "stored" || !strings.Contains(string(stored.Bindings), `"name":"big"`) {
		t.Fatalf("snapshot: got %s with %.100s, want stored with big", stored.Type, stored.Bindings)
	}
	big.close()

	small := startWorker(t, bin, "GOGC=100", "MALLOC_ARENA_MAX=1")
	small.send(`{"type":"open","session":"s","limits":{"computeMs":3600000,"outputChars":65536,"heapBytes":8388608},"clock":0,"seed":1}`)
	if f := small.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	small.send(`{"type":"restore","bindings":` + string(stored.Bindings) + `}`)
	small.waiting = "the restored frame of a binding over the 8 MiB limit"
	restored := small.next()
	small.waiting = ""
	if restored.Type != "restored" || len(restored.Names) != 0 {
		t.Fatalf("restore over the limit: got %s with names %v, want restored with none", restored.Type, restored.Names)
	}
	heapEnds(t, small, "after", `return 1`, "1")
	small.close()

	// A cell fills an 8 MiB VM with one-upvalue Lua closures (48 bytes, the
	// size and pages of the C closure the collection's protected call makes)
	// until no page is left for one. Where a restore or a cell stops depends
	// on what the VM holds and on Luau's GC pacer, which reads the clock;
	// this stop leaves no room for that closure on every tree and at every
	// pace, so only a collection run with the limit lifted frees the cell's
	// garbage, and the next cell has its 1 MiB.
	full := startWorker(t, bin, "GOGC=100", "MALLOC_ARENA_MAX=1")
	full.send(`{"type":"open","session":"s","limits":{"computeMs":3600000,"outputChars":65536,"heapBytes":8388608},"clock":0,"seed":1}`)
	if f := full.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	fill := full.cell("fill", `local t = table.create(200000) local i = 0 while true do i += 1 local k = i t[i] = function() return k end end`, nil, nil)
	msg = ""
	_ = json.Unmarshal(fill.Value, &msg)
	if fill.Status != "error" || !strings.HasPrefix(msg, "HeapLimit:") {
		t.Fatalf("the cell that fills the VM with closures ended %s with %s, want error HeapLimit:", fill.Status, fill.Value)
	}
	heapEnds(t, full, "room", `return buffer.len(buffer.create(1048576))`, "1048576")
	full.close()
}

// heapEnds runs one cell and fails unless it ends ok with want.
func heapEnds(t *testing.T, w *liveWorker, id, code, want string) {
	t.Helper()
	if e := w.cell(id, code, nil, nil); e.Status != "ok" || string(e.Value) != want {
		t.Fatalf("cell %s ended %s with %s, want ok with %s", id, e.Status, e.Value, want)
	}
}
