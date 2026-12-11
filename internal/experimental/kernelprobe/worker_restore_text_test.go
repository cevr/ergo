package kernelprobe_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// TestWorkerRestoreBuildsNoTree: a restore hands each stored value to the VM
// as the text it came in, so a fresh worker restoring one large global grows
// by less than 10 times the bytes of the frame that stored it (measured on
// this cell's frame, 2,546,812 bytes: the base worker, which built the frame
// as a json.Value tree and each value as a JsonVal tree, 20.3 times), and the
// next cell reads the global whole. A frame an older worker stored, whose
// members come in another order, still restores (the shim's tree path).
// It builds and runs the worker because the question is the resident memory
// of the real process (the C++ shim's heap and the Go heap of the Ergo
// worker), which no in-process check reaches. GOGC=100 and
// MALLOC_ARENA_MAX=1 keep the Go heap's floor and glibc's arenas out of the
// reading.
func TestWorkerRestoreBuildsNoTree(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	env := []string{"GOGC=100", "GOMAXPROCS=6", "MALLOC_ARENA_MAX=1"}

	first := startWorker(t, bin, env...)
	first.send(openSession)
	if f := first.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	const code = `big = {} for i = 1, 10000 do big[i] = { file = "src/module/file_" .. i .. ".ts", line = i, text = string.rep("x", 150) } end return #big`
	if e := first.cell("c1", code, nil, nil); e.Status != "ok" || string(e.Value) != "10000" {
		t.Fatalf("the cell ended %s with %s, want ok with 10000", e.Status, e.Value)
	}
	first.send(`{"type":"snapshot"}`)
	line, err := first.out.ReadBytes('\n')
	if err != nil {
		t.Fatalf("the worker's output ended: %v", err)
	}
	n := len(line)
	var stored workerFrame
	if err := json.Unmarshal(line, &stored); err != nil || stored.Type != "stored" {
		t.Fatalf("snapshot: got %.200s, want a stored frame", line)
	}
	if n < 2<<20 || !strings.Contains(string(stored.Bindings), `"name":"big"`) {
		t.Fatalf("the stored frame is %d bytes (want at least %d) and keeps %.100s (want big)", n, 2<<20, stored.Bindings)
	}
	first.close()

	// Two bindings as an older worker may have spelled them: a table's
	// members out of the encoder's order (the text reader meets the id where
	// it reads the hash, and the binding is read as a tree), and a binding's
	// members swapped.
	const older = `,{"name":"old","value":{"array":[7,{"t":"ref","id":1}],"id":1,"hash":[["k","v"]],"t":"table"}},{"value":{"array":["w"],"hash":[],"id":1,"t":"table"},"name":"swapped"}`
	bindings := strings.TrimSuffix(string(stored.Bindings), "]") + older + "]"

	second := startWorker(t, bin, env...)
	second.send(openSession)
	if f := second.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	a := second.privateKB()
	second.send(`{"type":"restore","bindings":` + bindings + "}")
	restored := second.next()
	b := second.privateKB()
	if restored.Type != "restored" || fmt.Sprint(restored.Names) != "[big old swapped]" {
		t.Fatalf("restore: got %+v, want restored naming big, old and swapped", restored)
	}
	if (b-a)*1024 >= 10*n {
		t.Fatalf("a restore of a %d-byte frame grew the worker by %d kB (%.1f times the frame; 20.3 at the base): a stored value is built as a tree on its way in", n, b-a, float64(b-a)*1024/float64(n))
	}
	t.Logf("a restore of a %d-byte frame: private memory %d kB before, %d kB after (%.1f times the frame)", n, a, b, float64(b-a)*1024/float64(n))
	e := second.cell("c2", `return #big, big[10000].line, #big[1].text, old[1], old.k, old[2] == old, swapped[1]`, nil, nil)
	if got := fmt.Sprintf("%s", e.Values); e.Status != "ok" || got != `[10000 10000 150 7 "v" true "w"]` {
		t.Fatalf("the cell after the restore ended %s with %s, want ok with [10000 10000 150 7 \"v\" true \"w\"]", e.Status, got)
	}
	second.close()
}
