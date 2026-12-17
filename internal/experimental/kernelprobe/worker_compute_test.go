package kernelprobe_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// notAtLimit is the cause a cell that runs past its compute limit names.
const notAtLimit = "the cell did not end at its compute limit: the session VM has no interrupt, or the limit of the eval frame did not reach it"

// limitedEval is an eval frame whose limits give the cell ms of compute.
func limitedEval(cell, code string, ms int, tools ...string) string {
	listing := []map[string]string{}
	for _, id := range tools {
		listing = append(listing, map[string]string{"id": id, "description": id})
	}
	b, _ := json.Marshal(map[string]any{"type": "eval", "cell": cell, "code": code, "tools": listing,
		"limits": map[string]int{"computeMs": ms, "outputChars": 65536}})
	return string(b)
}

// ended sends the eval of cell id and returns its ended frame; a call or an
// error frame fails the test. why names what a hang would mean.
func ended(w *liveWorker, id, frame, why string) workerFrame {
	w.t.Helper()
	w.send(frame)
	w.waiting = "the ended frame of cell " + id + " (" + why + ")"
	defer func() { w.waiting = "" }()
	for {
		f := w.next()
		switch f.Type {
		case "error":
			w.t.Fatalf("cell %s: the worker refused: %s", id, f.Message)
		case "call":
			w.t.Fatalf("cell %s made a call: %s", id, f.Name)
		case "ended":
			if f.Cell == id {
				return f
			}
		}
	}
}

// atLimit fails the test unless f ended at its compute limit.
func atLimit(t *testing.T, id string, f workerFrame) {
	t.Helper()
	var msg string
	_ = json.Unmarshal(f.Value, &msg)
	if f.Status != "error" || !strings.HasPrefix(msg, "ComputeLimit:") {
		t.Fatalf("cell %s ended %s with %s: %s", id, f.Status, f.Value, notAtLimit)
	}
}

func endsOk(t *testing.T, id string, f workerFrame, want string) {
	t.Helper()
	if f.Status != "ok" || string(f.Value) != want {
		t.Fatalf("cell %s ended %s with %s, want ok with %s", id, f.Status, f.Value, want)
	}
}

// openWorker starts the built worker and opens its session.
func openWorker(t *testing.T, bin string) *liveWorker {
	t.Helper()
	w := startWorker(t, bin)
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	return w
}

// TestWorkerCellEndsAtItsComputeLimit: a cell that computes past its eval's
// limits.computeMs ends with a ComputeLimit error that no pcall, C call or
// coroutine keeps alive; the worker and the globals cells bound go on; a
// cell under its bound ends as it would; and the time a cell waits on its
// calls is not charged to it. It runs the built worker because the
// interrupt is the real Luau VM's, which no in-process check reaches. Every
// wait is for a frame; the bounds are the evals' own.
func TestWorkerCellEndsAtItsComputeLimit(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := openWorker(t, bin)
	const ms = 50
	endsOk(t, "a", ended(w, "a", limitedEval("a", "kept = 41 return kept", ms), "a cell under its bound"), "41")
	b := ended(w, "b", limitedEval("b", "spun = 1 while true do end", ms), notAtLimit)
	atLimit(t, "b", b)
	var bound []string
	if err := json.Unmarshal(b.Bindings, &bound); err != nil || !slices.Contains(bound, "spun") {
		t.Fatalf("cell b ended with bindings %s, want spun among them", b.Bindings)
	}
	endsOk(t, "c", ended(w, "c", limitedEval("c", "return kept + spun", ms), "the cell after a cell at its limit"), "42")
	// d: no pcall keeps a cell alive: the code after the pcall that was
	// running at the limit never runs, so rescued stays false.
	atLimit(t, "d", ended(w, "d", limitedEval("d", "rescued = false pcall(function() while true do end end) rescued = true while true do end", ms), notAtLimit))
	endsOk(t, "d2", ended(w, "d2", limitedEval("d2", "return rescued", ms), "the cell after a cell at its limit"), "false")
	for _, c := range []struct{ id, code string }{
		{"d3", "while true do pcall(function() while true do end end) end"},
		{"e", "table.sort({ 3, 2, 1 }, function(a, b) while true do end end)"},
		{"f", "coroutine.wrap(function() while true do end end)()"},
	} {
		atLimit(t, c.id, ended(w, c.id, limitedEval(c.id, c.code, ms), notAtLimit))
	}
	endsOk(t, "g", ended(w, "g", limitedEval("g", "local n = 0 for i = 1, 2000000 do n = n + i end return n", 3600000), "a cell under its bound"), "2000001000000")

	// h: a cell that waits on its call longer than its bound is not ended
	// for the wait. Its call is answered only after a second worker has
	// run a cell to the same bound, so more than the bound has passed.
	w.send(limitedEval("h", "local r = tools.echo({ n = 1 }) return r.n", ms, "echo"))
	w.waiting = "the call frame of cell h"
	var call workerFrame
	for call.Type != "call" {
		call = w.next()
		if call.Type == "ended" || call.Type == "error" {
			t.Fatalf("cell h: got %+v before its call", call)
		}
	}
	w.waiting = ""
	other := openWorker(t, bin)
	atLimit(t, "b", ended(other, "b", limitedEval("b", "spun = 1 while true do end", ms), notAtLimit))
	other.close()
	id, _ := json.Marshal(call.Call)
	w.send(`{"type":"result","call":` + string(id) + `,"ok":true,"value":{"n":1}}`)
	w.waiting = "the ended frame of cell h"
	var h workerFrame
	for h.Type != "ended" {
		h = w.next()
	}
	if h.Status != "ok" || string(h.Value) != "1" {
		t.Fatalf("cell h ended %s with %s, want ok with 1: the time the cell waited on its call was charged to its compute", h.Status, h.Value)
	}
	w.close()
}
