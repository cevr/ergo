package kernelprobe_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestWorkerSnapshotBuildsNoTree: a snapshot writes each global's encoding
// as text once, so one snapshot of one large global grows the worker by less
// than 10 times the bytes of the stored frame. It builds and runs the worker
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
	if (b-a)*1024 >= 10*n {
		t.Fatalf("one snapshot of a %d-byte frame grew the worker by %d kB (%.1f times the frame): a global is built as a tree on its way out (the shim's JsonVal 9 times, the worker's json.Value 12.8 times, measured at the base)", n, b-a, float64(b-a)*1024/float64(n))
	}
	t.Logf("one snapshot of a %d-byte frame: private memory %d kB before, %d kB after (%.1f times the frame)", n, a, b, float64(b-a)*1024/float64(n))
	w.close()
}
