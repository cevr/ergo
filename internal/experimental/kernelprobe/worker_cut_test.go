package kernelprobe_test

import (
	"encoding/json"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// nextRaw is the worker's next frame and its raw line of a frame, beside its frame, so a test can read
// members workerFrame does not name (a cut frame's maps).
func (w *liveWorker) nextRaw() (workerFrame, []byte) {
	w.t.Helper()
	stop := testwait.AfterFunc(w.t, func() {
		w.hung.Store(true)
		_ = w.cmd.Process.Kill()
	})
	line, err := w.out.ReadBytes('\n')
	stop()
	if err != nil {
		w.t.Fatalf("the worker's output ended waiting for %s: %v (hung: %v)", w.waiting, err, w.hung.Load())
	}
	var f workerFrame
	if err := json.Unmarshal(line, &f); err != nil {
		w.t.Fatalf("a frame is not JSON: %v: %.200s", err, line)
	}
	return f, line
}

// TestWorkerCellReadsItsCutRecord: a cut of a cell whose tools.map had not
// returned names, in its frame's maps, each item finished (with its value),
// pending, started (its call held, with its handle) or not started, and the
// items left to run; the next eval's cut member is the cell's kernel.cut,
// and an eval without one leaves kernel.cut nil. It runs the built worker
// because the ledger is the real Luau prelude's map and the kernel table the
// real VM's, which neither the scripted VM of the Ergo law nor any
// in-process check reaches; the worker runs under the kernel's memory bound
// (startWorker).
func TestWorkerCellReadsItsCutRecord(t *testing.T) {
	needsBuild(t)
	w := openWorker(t, builtWorker(t))
	result := func(f workerFrame, tail string) string {
		call, _ := json.Marshal(f.Call)
		return `{"type":"result","call":` + string(call) + `,` + tail + `}`
	}
	// until reads frames up to the first of type typ, gathering the calls,
	// and returns that frame's line.
	until := func(typ string, calls *[]workerFrame) []byte {
		t.Helper()
		w.waiting = "a " + typ + " frame"
		defer func() { w.waiting = "" }()
		for {
			f, line := w.nextRaw()
			switch f.Type {
			case "error":
				t.Fatalf("the worker refused: %s", f.Message)
			case "ended":
				t.Fatalf("the cell ended before its cut: %s", line)
			case "call":
				*calls = append(*calls, f)
			}
			if f.Type == typ {
				return line
			}
		}
	}
	mapsOf := func(line []byte) string {
		t.Helper()
		var c struct {
			Maps json.RawMessage `json:"maps"`
		}
		if err := json.Unmarshal(line, &c); err != nil || c.Maps == nil {
			t.Fatalf("the cut frame %s has no maps", line)
		}
		return string(c.Maps)
	}
	cut := func(cell string) string {
		w.send(`{"type":"cut","cell":"` + cell + `","reason":"idle"}`)
		var none []workerFrame
		return mapsOf(until("cut", &none))
	}
	ends := func(id, frame, want string) {
		t.Helper()
		w.send(frame)
		w.waiting = "the ended frame of cell " + id
		defer func() { w.waiting = "" }()
		for {
			f, line := w.nextRaw()
			if f.Type == "error" || f.Type == "call" {
				t.Fatalf("cell %s: %s", id, line)
			}
			if f.Type == "ended" && f.Cell == id {
				if f.Status != "ok" || !sameJSON(valuesOf(f), want) {
					t.Fatalf("cell %s ended %s with %s (%s), want ok with %s", id, f.Status, valuesOf(f), f.Message, want)
				}
				return
			}
		}
	}

	// (a) Two items at once: a is answered, c starts, then the cut.
	w.send(evalFrame("a", `return tools.map({ "a", "b", "c", "d" }, function(x) return tools.echo({ s = x }).s end, { concurrency = 2 })`, "echo"))
	var calls []workerFrame
	until("yielded", &calls)
	if len(calls) != 2 || !sameJSON(string(calls[0].Args), `{"s":"a"}`) {
		t.Fatalf("cell a's first stop made calls %+v, want a and b", calls)
	}
	w.send(result(calls[0], `"ok":true,"value":{"s":"a"}`))
	calls = nil
	until("yielded", &calls)
	if len(calls) != 1 || !sameJSON(string(calls[0].Args), `{"s":"c"}`) {
		t.Fatalf("cell a's second stop made calls %+v, want c", calls)
	}
	record := `{"items":4,"finished":[{"index":1,"value":"a"}],"pending":[2,3],"started":[],"notStarted":[4],"remaining":["b","c","d"]}`
	if got := cut("a"); !sameJSON(got, "["+record+"]") {
		t.Fatalf("cut a wrote maps %s, want [%s]", got, record)
	}

	// (b) The next eval carries the host's record; the cell reads it and
	// runs what it left.
	ends("b", `{"type":"eval","cell":"b","code":"return kernel.cut.reason, #kernel.cut.maps[1].remaining, #tools.map(kernel.cut.maps[1].remaining, function(x) return x end)","tools":[{"id":"echo","description":"echo"}],"cut":{"reason":"idle","calls":[],"maps":[`+record+`],"sleeps":0}}`, `["idle",3,3]`)

	// (c) An eval without a cut member: kernel.cut is nil.
	ends("c", evalFrame("c", `return kernel.cut == nil`, "echo"), `[true]`)

	// (d) An item whose call is held is started, with its handle.
	w.send(evalFrame("d", `return tools.map({ "p", "q" }, function(x) return tools.echo({ s = x }).s end, { concurrency = 2 })`, "echo"))
	calls = nil
	until("yielded", &calls)
	if len(calls) != 2 {
		t.Fatalf("cell d's first stop made calls %+v, want p and q", calls)
	}
	// The cell runs on at the settled frame and makes no call, so no
	// yielded frame follows; the worker reads the cut after it is done.
	w.send(result(calls[0], `"ok":false,"error":"tools.echo is still running","handle":"h_p"`))
	until("settled", &calls)
	held := `[{"items":2,"finished":[],"pending":[2],"started":[{"index":1,"handle":"h_p"}],"notStarted":[],"remaining":["q"]}]`
	if got := cut("d"); !sameJSON(got, held) {
		t.Fatalf("cut d wrote maps %s, want %s", got, held)
	}

	// (e) A cell with no map: its cut writes no record.
	w.send(evalFrame("e", `return tools.echo({ n = 0 })`, "echo"))
	until("yielded", &calls)
	if got := cut("e"); !sameJSON(got, "[]") {
		t.Fatalf("cut e wrote maps %s, want []", got)
	}
}
