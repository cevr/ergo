package kernelprobe_test

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// notHeard is the cause a computing cell that outlives its host's frame
// names.
const notHeard = "a computing cell did not hear its host: the worker reads standard input only between cells, or the interrupt did not reach the running cell"

// TestWorkerComputingCellHearsItsHost: while a cell computes, the worker
// still reads its host. A cut of the computing cell stops it and is answered
// as a cut of an open cell, with no open call, and the globals it wrote stay
// (a cell that cannot yield where it hears the cut, inside a sort's
// comparator, ends with an Interrupted error first); frames sent before the
// cut are answered before it, in order (the worker answers each frame once
// the VM stops, so the test sends the cut without waiting for the cell's
// started frame); a close is answered in its turn, after every cell queued
// before it; the end of the input ends the worker with status 0 though its
// cell never yields. It builds and runs the worker because the question is two OS threads, the reader task
// and the VM in its cgo call, over a real pipe: the laws' scripted VM
// computes nothing and takes its frames in the order a law gives them, so no
// Ergo test holds a cell computing while the host writes.
func TestWorkerComputingCellHearsItsHost(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := openWorker(t, bin)

	// (a) A cut stops a cell that computes; the globals it wrote stay. A
	// pcall does not catch the stop.
	// The cell writes n before it waits on a call, so whenever the cut
	// lands after the result, n is written.
	call := waitsOnCall(t, w, "spin", "n = 1 tools.echo({}) while true do n = n + 1 end")
	if _, err := io.WriteString(w.stdin, resultOf(call)+"\n"+`{"type":"cut","cell":"spin","reason":"idle"}`+"\n"); err != nil {
		t.Fatalf("write to the worker: %v", err)
	}
	settled(t, w, call)
	cutAnswered(t, w, "spin")
	endsOk(t, "after", ended(w, "after", limitedEval("after", "return n > 0", 3600000), notHeard), "true")
	w.send(`{"type":"snapshot"}`)
	if f := w.next(); f.Type != "stored" || !strings.Contains(string(f.Bindings), `"name":"n"`) {
		t.Fatalf("snapshot after the cut: got %s with %.200s, want stored naming n", f.Type, f.Bindings)
	}
	cutComputing(t, w, "caught", "while true do pcall(function() while true do end end) end")
	endsOk(t, "after2", ended(w, "after2", limitedEval("after2", "return 1", 3600000), notHeard), "1")

	// (b) Where the cell cannot yield, the cut ends it with an error.
	// The cut must come while the cell is in its comparator, not before:
	// the test waits until the worker has computed for 20 ticks of CPU
	// since the cell's call was answered (a counter /proc keeps; no clock
	// is read), long past the cell's way into the sort.
	call3 := waitsOnCall(t, w, "sorter", "tools.echo({}) table.sort({ 2, 1 }, function() while true do end end)")
	before := cpuTicks(t, w)
	w.send(resultOf(call3))
	if !testwait.Until(t, func() bool { return cpuTicks(t, w) >= before+20 }) {
		t.Fatalf("the cell sorter did not compute after its call was answered")
	}
	w.send(`{"type":"cut","cell":"sorter","reason":"idle"}`)
	settled(t, w, call3)
	w.waiting = "the end of cell sorter (" + notHeard + ")"
	f := w.next()
	var msg string
	_ = json.Unmarshal(f.Value, &msg)
	if f.Type != "ended" || f.Cell != "sorter" || f.Status != "error" || !strings.HasPrefix(msg, "Interrupted:") {
		t.Fatalf("cut of a cell in a comparator: got %s of %q, %s with %s; want ended error Interrupted:", f.Type, f.Cell, f.Status, f.Value)
	}
	cutAnswered(t, w, "sorter")
	endsOk(t, "after3", ended(w, "after3", limitedEval("after3", "return 3", 3600000), notHeard), "3")

	// (c) Frames sent before the cut keep their order: the snapshot is
	// taken of the stopped cell's session, then the cut is answered.
	call2 := waitsOnCall(t, w, "spin2", "spin2 = 1 tools.echo({}) while true do spin2 = spin2 + 1 end")
	if _, err := io.WriteString(w.stdin, resultOf(call2)+"\n"+`{"type":"snapshot"}`+"\n"+`{"type":"cut","cell":"spin2","reason":"idle"}`+"\n"); err != nil {
		t.Fatalf("write to the worker: %v", err)
	}
	settled(t, w, call2)
	w.waiting = "the snapshot sent before a cut (" + notHeard + ")"
	if f := w.next(); f.Type != "stored" || !strings.Contains(string(f.Bindings), `"name":"spin2"`) {
		t.Fatalf("snapshot then cut: the first answer is %s with %.200s, want stored naming spin2", f.Type, f.Bindings)
	}
	cutAnswered(t, w, "spin2")
	w.close()

	// (d) The end of the input ends a worker whose cell never yields.
	gone := openWorker(t, bin)
	gone.send(limitedEval("forever", "while true do end", 3600000))
	gone.stdin.Close()
	exitsZero(t, gone, "its input ended")

	// (e) A close is answered in its turn: cells queued before it, the
	// first computing when the close is read, are each answered, then the
	// worker exits 0.
	queued := openWorker(t, bin)
	var batch strings.Builder
	for _, id := range []string{"q1", "q2", "q3"} {
		batch.WriteString(limitedEval(id, "local n = 0 for i = 1, 3000000 do n = n + 1 end return n", 3600000) + "\n")
	}
	batch.WriteString(`{"type":"close"}` + "\n")
	if _, err := io.WriteString(queued.stdin, batch.String()); err != nil {
		t.Fatalf("write to the worker: %v", err)
	}
	for _, id := range []string{"q1", "q2", "q3"} {
		queued.waiting = "the end of cell " + id + ", queued before a close"
		for {
			f := queued.next()
			if f.Type == "ended" && f.Cell == id {
				endsOk(t, id, f, "3000000")
				break
			}
		}
	}
	exitsZero(t, queued, "the host sent close after its cells")

	// (f) A close does not end a cell that never ends; the end of the input
	// that follows does.
	closed := openWorker(t, bin)
	closed.send(limitedEval("forever", "while true do end", 3600000))
	closed.send(`{"type":"close"}`)
	closed.stdin.Close()
	exitsZero(t, closed, "the host sent close and its input ended")
}

// started reads the started frame of cell id. The worker writes a host
// frame's answers once the VM stops, so a cell that computes writes its
// started frame only when the cut has stopped it: a test sends the cut
// without waiting for started, and the cut, heard before or while the cell
// runs, stands until it is answered.
func started(t *testing.T, w *liveWorker, id string) {
	t.Helper()
	w.waiting = "the started frame of cell " + id + " (" + notHeard + ")"
	defer func() { w.waiting = "" }()
	if f := w.next(); f.Type != "started" || f.Cell != id {
		t.Fatalf("eval of %s: got %s of %q, want started", id, f.Type, f.Cell)
	}
}

// waitsOnCall sends the eval of cell id, whose code calls tools.echo, and
// reads its frames up to its yielded frame; it returns the call's id.
func waitsOnCall(t *testing.T, w *liveWorker, id, code string) string {
	t.Helper()
	w.send(limitedEval(id, code, 3600000, "echo"))
	w.waiting = "the call of cell " + id
	defer func() { w.waiting = "" }()
	call := ""
	for {
		f := w.next()
		switch f.Type {
		case "started":
		case "call":
			call = f.Call
		case "yielded":
			if call == "" {
				t.Fatalf("cell %s yielded with no call", id)
			}
			return call
		default:
			t.Fatalf("cell %s: got %.200s, want its call", id, w.last)
		}
	}
}

// resultOf is the host's result line for call: ok, null.
func resultOf(call string) string {
	id, _ := json.Marshal(call)
	return `{"type":"result","call":` + string(id) + `,"ok":true,"value":null}`
}

// settled reads the next frame: the settled frame of call.
func settled(t *testing.T, w *liveWorker, call string) {
	t.Helper()
	w.waiting = "the settled frame of call " + call
	defer func() { w.waiting = "" }()
	if f := w.next(); f.Type != "settled" {
		t.Fatalf("result of %s: got %.200s, want settled", call, w.last)
	}
}

// cutComputing starts cell id computing code, cuts it, and reads the cut.
func cutComputing(t *testing.T, w *liveWorker, id, code string) {
	t.Helper()
	w.send(limitedEval(id, code, 3600000))
	w.send(`{"type":"cut","cell":"` + id + `","reason":"idle"}`)
	started(t, w, id)
	cutAnswered(t, w, id)
}

// cutAnswered reads the next frame: the cut of cell id, with no open call.
func cutAnswered(t *testing.T, w *liveWorker, id string) {
	t.Helper()
	w.waiting = "the cut of cell " + id + " (" + notHeard + ")"
	defer func() { w.waiting = "" }()
	f := w.next()
	var cut struct {
		Open []string `json:"open"`
	}
	_ = json.Unmarshal(w.last, &cut)
	if f.Type != "cut" || f.Cell != id || len(cut.Open) != 0 {
		t.Fatalf("cut of %s: got %.200s, want cut with no open call", id, w.last)
	}
}

// cpuTicks is the worker's CPU time, user and system, in clock ticks
// (/proc/<pid>/stat fields 14 and 15).
func cpuTicks(t *testing.T, w *liveWorker) int {
	t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", w.cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	fs := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(fs) < 13 {
		t.Fatalf("/proc stat: %q", s)
	}
	user, err1 := strconv.Atoi(fs[11])
	sys, err2 := strconv.Atoi(fs[12])
	if err1 != nil || err2 != nil {
		t.Fatalf("/proc stat: %q", s)
	}
	return user + sys
}

// exitsZero waits for the worker to exit, which must be with status 0; a
// worker still running by the test's deadline is killed and fails it.
func exitsZero(t *testing.T, w *liveWorker, why string) {
	t.Helper()
	stop := testwait.AfterFunc(t, func() {
		w.hung.Store(true)
		_ = w.cmd.Process.Kill()
	})
	_, _ = io.Copy(io.Discard, w.out)
	err := w.cmd.Wait()
	stop()
	w.done = true
	if w.hung.Load() {
		t.Fatalf("hung: the worker outlived its host after %s and was killed: %s", why, notHeard)
	}
	if err != nil {
		t.Fatalf("the worker did not exit 0 after %s: %v", why, err)
	}
}
