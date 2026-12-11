package kernelprobe_test

import (
	"encoding/json"
	"testing"
)

// mapRun is what one cell of the map test saw: its ended frame, the most
// calls it had unanswered at once, and the number of unanswered calls at
// each yielded frame.
type mapRun struct {
	ended   workerFrame
	most    int
	atYield []int
}

// runMapCell sends a cell whose one tool is echo and answers its calls only
// at a yielded frame, all of them at once, in the order order gives (nil:
// as they came). echo answers {"n": n}, or fails "no" for n == 2.
func runMapCell(w *liveWorker, id, code string, order func([]workerFrame) []workerFrame) mapRun {
	w.t.Helper()
	w.send(evalFrame(id, code, "echo"))
	w.waiting = "the ended frame of cell " + id
	defer func() { w.waiting = "" }()
	var run mapRun
	var pending []workerFrame
	for {
		f := w.next()
		switch f.Type {
		case "error":
			w.t.Fatalf("cell %s: the worker refused: %s", id, f.Message)
		case "call":
			pending = append(pending, f)
			run.most = max(run.most, len(pending))
		case "yielded":
			run.atYield = append(run.atYield, len(pending))
			if order != nil {
				pending = order(pending)
			}
			for _, c := range pending {
				var args struct{ N float64 }
				if err := json.Unmarshal(c.Args, &args); err != nil {
					w.t.Fatalf("cell %s: call args %s: %v", id, c.Args, err)
				}
				call, _ := json.Marshal(c.Call)
				if args.N == 2 {
					w.send(`{"type":"result","call":` + string(call) + `,"ok":false,"error":"no"}`)
				} else {
					w.send(`{"type":"result","call":` + string(call) + `,"ok":true,"value":` + string(c.Args) + `}`)
				}
			}
			pending = nil
		case "ended":
			if f.Cell == id {
				run.ended = f
				return run
			}
		}
	}
}

// TestWorkerToolsMapSettlesEachItem: tools.map(items, fn, { concurrency? })
// runs fn(item, index) for each item, the calls of up to concurrency items
// leaving in one stop (32 when left out), and gives each item settled, in
// the items' order, a failure as its text and never a raise; nested maps
// and tools.all inside an item wait with it; wrong arguments raise Bun's
// words. It runs the built worker because the items' coroutines and their
// yields are the real Luau VM's prelude, which no in-process check
// reaches; the worker runs under the kernel's memory bound (startWorker).
func TestWorkerToolsMapSettlesEachItem(t *testing.T) {
	needsBuild(t)
	w := openWorker(t, builtWorker(t))
	want := func(id string, r mapRun, value string) {
		t.Helper()
		if r.ended.Status != "ok" || !sameJSON(string(r.ended.Value), value) {
			t.Fatalf("cell %s ended %s with %s, want ok with %s", id, r.ended.Status, r.ended.Value, value)
		}
	}
	reversed := func(cs []workerFrame) []workerFrame {
		out := make([]workerFrame, 0, len(cs))
		for i := len(cs) - 1; i >= 0; i-- {
			out = append(out, cs[i])
		}
		return out
	}
	// b: one item at a time: each stop has one open call.
	r := runMapCell(w, "b", `return tools.map({ 1, 3, 4 }, function(x) return tools.echo({ n = x }).n end, { concurrency = 1 })`, nil)
	want("b", r, `[{"ok":true,"value":1},{"ok":true,"value":3},{"ok":true,"value":4}]`)
	if len(r.atYield) != 3 || r.most != 1 {
		t.Fatalf("cell b had %v calls open at its stops (at most %d), want one at each of 3", r.atYield, r.most)
	}
	// a: three items' calls leave in one stop; answered last first, they
	// still settle in the items' order, the failure as its text.
	r = runMapCell(w, "a", `local r = tools.map({ 1, 2, 3 }, function(x) return tools.echo({ n = x }).n * 10 end) return r`, reversed)
	want("a", r, `[{"ok":true,"value":10},{"ok":false,"error":"no"},{"ok":true,"value":30}]`)
	if len(r.atYield) == 0 || r.atYield[0] != 3 {
		t.Errorf("cell a had %v calls open at its stops, want 3 at the first", r.atYield)
	}
	// c: 40 items and no option: 32 at once, then the rest; all settle in order.
	r = runMapCell(w, "c", `local items = {} for i = 1, 40 do items[i] = i + 2 end
return tools.map(items, function(x) return tools.echo({ n = x }).n end)`, reversed)
	var c []struct {
		Ok    bool
		Value int
	}
	if r.ended.Status != "ok" || json.Unmarshal(r.ended.Value, &c) != nil || len(c) != 40 {
		t.Fatalf("cell c ended %s with %s, want 40 settled items", r.ended.Status, r.ended.Value)
	}
	for i, s := range c {
		if !s.Ok || s.Value != i+3 {
			t.Errorf("cell c item %d settled %+v, want ok with %d", i+1, s, i+3)
		}
	}
	if r.most != 32 {
		t.Errorf("cell c had at most %d calls open, want 32", r.most)
	}
	// d: an fn with no call runs at once, given the index from 1.
	r = runMapCell(w, "d", `return tools.map({ 5, 5 }, function(x, i) return x + i end)`, nil)
	want("d", r, `[{"ok":true,"value":6},{"ok":true,"value":7}]`)
	if r.most != 0 {
		t.Errorf("cell d made calls (at most %d open), want none", r.most)
	}
	// e: an item that raises a table settles as its text; one that returns
	// nothing settles ok with no value.
	r = runMapCell(w, "e", `local r = tools.map({ 1, 2 }, function(x) if x == 1 then error({ code = 1 }) end end)
return type(r[1].error), r[1].ok, r[2].ok, r[2].value == nil`, nil)
	if r.ended.Status != "ok" || !sameJSON(valuesOf(r.ended), `["string",false,true,true]`) {
		t.Errorf("cell e ended %s with %s, want ok with [string,false,true,true]", r.ended.Status, valuesOf(r.ended))
	}
	// f: wrong arguments raise Bun's words.
	r = runMapCell(w, "f", `local f = function(x) return x end
local function why(...) local ok, e = pcall(tools.map, ...) return e end
return why("x", f), why({ 1 }, 3), why({ a = 1 }, f), why({ 1 }, f, { concurrency = 0 }), why({ 1 }, f, { concurrency = 1.5 }), why({ 1 }, f, 4)`, nil)
	const list, conc = "tools.map takes a list of items, then a function of one", "tools.map's concurrency is a whole number of 1 or more"
	if b, _ := json.Marshal([]string{list, list, list, conc, conc, conc}); r.ended.Status != "ok" || !sameJSON(valuesOf(r.ended), string(b)) {
		t.Errorf("cell f ended %s with %s, want ok with %s", r.ended.Status, valuesOf(r.ended), b)
	}
	// g: an item awaits two calls with tools.all, another runs a nested
	// map: all four calls leave in one stop.
	r = runMapCell(w, "g", `return tools.map({ 1, 2 }, function(x)
  if x == 1 then
    local r = tools.all({ tools.start.echo({ n = 10 }), tools.start.echo({ n = 11 }) })
    return r[1].n + r[2].n
  end
  local inner = tools.map({ 20, 21 }, function(y) return tools.echo({ n = y }).n end)
  return inner[1].value + inner[2].value
end)`, reversed)
	want("g", r, `[{"ok":true,"value":21},{"ok":true,"value":41}]`)
	if len(r.atYield) != 1 || r.atYield[0] != 4 {
		t.Errorf("cell g had %v calls open at its stops, want 4 at one", r.atYield)
	}
	// h: a map's result kept in a global is data the next cell reads.
	r = runMapCell(w, "h", `kept = tools.map({ 7 }, function(x) return { x = x } end)`, nil)
	if r.ended.Status != "ok" {
		t.Fatalf("cell h ended %s with %s", r.ended.Status, r.ended.Value)
	}
	r = runMapCell(w, "h2", `return kept[1].ok, kept[1].value.x`, nil)
	if !sameJSON(valuesOf(r.ended), `[true,7]`) {
		t.Errorf("cell h2 ended %s with %s, want ok with [true,7]", r.ended.Status, valuesOf(r.ended))
	}
	w.close()
}
