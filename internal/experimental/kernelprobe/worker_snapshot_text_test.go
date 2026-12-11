package kernelprobe_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestWorkerSnapshotBuildsNoTree: a snapshot writes each global's encoding
// as text once, so one snapshot of one large global grows the worker by less
// than 7 times the bytes of the stored frame. Measured on this cell's frame
// (2,546,812 bytes): the base worker, which built both trees, 21.5 times; the
// worker that writes text, 4.5 times; the worker-side tree alone (Stored
// writing Raw(b.Value.Wire())) 9.5 to 10.6 times; the shim's tree alone
// (JsonVal parsed and dumped back) 15.6 times. 7 lies between the fixed
// worker and the nearest tree. It builds and runs the worker
// because the question is the resident memory of the real process (the C++
// shim's heap and the Go heap of the Ergo worker), which no in-process check
// reaches. GOGC=100 and MALLOC_ARENA_MAX=1 keep the Go heap's floor and
// glibc's arenas out of the reading.
func TestWorkerSnapshotBuildsNoTree(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := startWorker(t, bin, "GOGC=100", "GOMAXPROCS=6", "MALLOC_ARENA_MAX=1")
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	const code = `big = {} for i = 1, 10000 do big[i] = { file = "src/module/file_" .. i .. ".ts", line = i, text = string.rep("x", 150) } end return #big`
	if e := w.cell("c1", code, nil, nil); e.Status != "ok" || string(e.Value) != "10000" {
		t.Fatalf("the cell ended %s with %s, want ok with 10000", e.Status, e.Value)
	}
	a := w.privateKB()
	w.send(`{"type":"snapshot"}`)
	line, err := w.out.ReadBytes('\n')
	if err != nil {
		t.Fatalf("the worker's output ended: %v", err)
	}
	n := len(line)
	b := w.privateKB()
	var f workerFrame
	if err := json.Unmarshal(line, &f); err != nil || f.Type != "stored" {
		t.Fatalf("snapshot: got %.200s, want a stored frame", line)
	}
	if n < 2<<20 || !strings.Contains(string(f.Bindings), `"name":"big"`) {
		t.Fatalf("the stored frame is %d bytes (want at least %d) and keeps %.100s (want big)", n, 2<<20, f.Bindings)
	}
	if (b-a)*1024 >= 7*n {
		t.Fatalf("one snapshot of a %d-byte frame grew the worker by %d kB (%.1f times the frame): a global is built as a tree on its way out (the base worker grew 21.5 times, the fixed one 4.5, the worker's json.Value tree alone 9.5 to 10.6, the shim's JsonVal tree alone 15.6)", n, b-a, float64(b-a)*1024/float64(n))
	}
	t.Logf("one snapshot of a %d-byte frame: private memory %d kB before, %d kB after (%.1f times the frame)", n, a, b, float64(b-a)*1024/float64(n))
	w.close()
}
