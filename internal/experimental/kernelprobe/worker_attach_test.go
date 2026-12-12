package kernelprobe_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// TestWorkerCellAttachesFiles: a cell's attach(path, ...) records each file
// once, in the order first named, and the cell's ended frame names them as
// absolute paths (a relative one under the worker's directory, a `~/` one
// under its home) in its `attached` member, written only when the cell
// attached one; a failed cell keeps its files; attach checks its arguments
// with Bun's words and takes at most 32 files a cell; and ready says
// "attach":true. It runs the built worker because the global is the real
// Luau VM's and the working directory and home are the real process's (main
// reads them once at start), which no in-process check reaches; an Ergo test
// cannot start the worker binary. The worker runs under the kernel's memory
// bound (startWorker).
func TestWorkerCellAttachesFiles(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	w := startWorker(t, bin, "HOME="+home, "PWD="+dir)
	w.send(openSession)
	ready, line := rawFrame(w, func(f workerFrame) bool { return f.Type == "ready" })
	if !strings.Contains(string(line), `"attach":true`) {
		t.Errorf("ready is %s, want it to say \"attach\":true (%+v)", line, ready)
	}
	run := func(id, code string) (workerFrame, map[string]json.RawMessage) {
		t.Helper()
		w.send(evalFrame(id, code))
		f, line := rawFrame(w, func(f workerFrame) bool { return f.Type == "ended" && f.Cell == id })
		var members map[string]json.RawMessage
		if err := json.Unmarshal(line, &members); err != nil {
			t.Fatalf("cell %s: %v", id, err)
		}
		return f, members
	}
	attached := func(id string, members map[string]json.RawMessage, want ...string) {
		t.Helper()
		var got []string
		if raw, ok := members["attached"]; ok {
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("cell %s: attached is %s: %v", id, raw, err)
			}
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != len(want) {
			t.Errorf("cell %s attached %q, want %q", id, got, want)
		}
	}

	// (a) W12's cell: each file once, in order, under the worker's directory.
	f, m := run("a", `attach("a.png", "b.png", "a.png")`)
	if f.Status != "ok" {
		t.Errorf("cell a ended %s: %s", f.Status, f.Value)
	}
	attached("a", m, filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png"))
	// (b) The confirmation names the paths as named; ~ is the home.
	f, m = run("b", `return attach("~/x.png", "/abs/y.png")`)
	if !sameJSON(valuesOf(f), mustJSON([]string{"attached 2 images: ~/x.png, /abs/y.png"})) {
		t.Errorf("cell b returned %s", valuesOf(f))
	}
	attached("b", m, filepath.Join(home, "x.png"), "/abs/y.png")
	// (c) A cell that attached nothing has no attached member.
	_, m = run("c", `return 1`)
	if raw, ok := m["attached"]; ok {
		t.Errorf("cell c attached nothing but its line has attached: %s", raw)
	}
	// (d) attach's arguments, in Bun's words.
	f, _ = run("d", `local ok, e = pcall(attach) local ok2, e2 = pcall(attach, 1) return ok, tostring(e), ok2, tostring(e2)`)
	if want := mustJSON([]any{false, "attach takes one or more image paths", false, "attach takes image paths as strings"}); !sameJSON(valuesOf(f), want) {
		t.Errorf("cell d returned %s, want %s", valuesOf(f), want)
	}
	// (e) At most 32 files a cell.
	f, _ = run("e", `for i = 1, 33 do attach("p" .. i .. ".png") end`)
	if f.Status != "error" || !strings.Contains(string(f.Value), "More than 32 images attached in one cell") {
		t.Errorf("cell e ended %s with %s, want an error: More than 32 images attached in one cell", f.Status, f.Value)
	}
	// (f) A failed cell's files are still named.
	f, m = run("f", `attach("a.png") error("boom")`)
	if f.Status != "error" {
		t.Errorf("cell f ended %s, want error", f.Status)
	}
	attached("f", m, filepath.Join(dir, "a.png"))
}

// rawFrame is the worker's next frame that matches, and its line. A frame
// that has not come by the test's deadline (testwait) kills the worker.
func rawFrame(w *liveWorker, match func(workerFrame) bool) (workerFrame, []byte) {
	w.t.Helper()
	for {
		stop := testwait.AfterFunc(w.t, func() {
			w.hung.Store(true)
			_ = w.cmd.Process.Kill()
		})
		line, err := w.out.ReadBytes('\n')
		stop()
		if err != nil {
			if w.hung.Load() {
				w.t.Fatalf("hung: the worker sent no frame by the test's deadline")
			}
			w.t.Fatalf("the worker's output ended: %v", err)
		}
		var f workerFrame
		if err := json.Unmarshal(line, &f); err != nil {
			w.t.Fatalf("a frame is not JSON: %v: %.200s", err, line)
		}
		if f.Type == "error" {
			w.t.Fatalf("the worker refused: %s", f.Message)
		}
		if match(f) {
			return f, line
		}
	}
}
