package kernelprobe_test

import (
	"encoding/json"
	"testing"
)

// TestWorkerHeldCallFailsWithItsHandle: a call the host answers as still
// running past its hold (a failed result naming a handle) fails its await
// with a StillRunning error whose handle is a live call handle: its data
// are its fields, its refresh, stop and wait each call tools.handles.<action>
// with its id and write what they read into it, a snapshot stores it as data
// and a fresh worker restores it as a live handle again. The same failure naming no
// handle is caught as its words, as before. It runs the built worker because
// the prelude that raises the error and the snapshot encoder that stores the
// handle are the real Luau VM's, which no in-process check reaches; the
// worker runs under the kernel's memory bound (startWorker).
func TestWorkerHeldCallFailsWithItsHandle(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := openWorker(t, bin)
	tools := []string{"echo", "handles.get", "handles.wait", "handles.cancel"}
	const words = "tools.echo is still running"
	held := func(f workerFrame) string {
		call, _ := json.Marshal(f.Call)
		return `{"type":"result","call":` + string(call) + `,"ok":false,"error":"` + words + `","handle":"h_held"}`
	}
	// run runs a cell, answering each call from answers in turn, and returns
	// its end and the calls it made (name and args).
	run := func(id, code string, answers ...string) (workerFrame, [][2]string) {
		t.Helper()
		var calls [][2]string
		f := w.cell(id, code, tools, func(f workerFrame) string {
			calls = append(calls, [2]string{f.Name, string(f.Args)})
			if len(calls) > len(answers) {
				t.Fatalf("cell %s made call %d, %s %s, which it should not", id, len(calls), f.Name, f.Args)
			}
			answer := answers[len(calls)-1]
			if answer == "held" {
				return held(f)
			}
			call, _ := json.Marshal(f.Call)
			return `{"type":"result","call":` + string(call) + `,"ok":true,"value":` + answer + `}`
		})
		return f, calls
	}
	wantCalls := func(id string, got [][2]string, want ...[2]string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("cell %s made calls %v, want %v", id, got, want)
		}
		for i := range got {
			if got[i][0] != want[i][0] || !sameJSON(got[i][1], want[i][1]) {
				t.Errorf("cell %s call %d is %v, want %v", id, i, got[i], want[i])
			}
		}
	}
	ends := func(id string, f workerFrame, want string) {
		t.Helper()
		if f.Status != "ok" || !sameJSON(valuesOf(f), want) {
			t.Errorf("cell %s ended %s with %s (value %s), want ok with %s", id, f.Status, valuesOf(f), f.Value, want)
		}
	}

	// (a) W15's cell.
	f, _ := run("a", `local ok, e = pcall(tools.echo, { n = 0 }) return e.handle.id`, "held")
	ends("a", f, `["h_held"]`)
	// (b) The error and its handle's data.
	f, _ = run("b", `local ok, e = pcall(tools.echo, {}) held = e.handle return e.name, tostring(e), held.state, held.tool`, "held")
	ends("b", f, mustJSON([]any{"StillRunning", words, "running", "echo"}))
	// (c) refresh reads the handle and writes the reading into it.
	f, calls := run("c", `return held:refresh().state`, `{"state":"settled","disposition":"succeeded","value":{"n":7}}`)
	ends("c", f, `["done"]`)
	wantCalls("c", calls, [2]string{"handles.get", `{"id":"h_held"}`})
	f, calls = run("c2", `return held.value.n`)
	ends("c2", f, `[7]`)
	wantCalls("c2", calls)
	// (d) stop cancels a running handle; wait waits with its ms.
	f, calls = run("d", `held.state = "running" held:stop() return held.state`, `{}`, `{"state":"cancelled"}`)
	ends("d", f, `["stopped"]`)
	wantCalls("d", calls, [2]string{"handles.cancel", `{"id":"h_held"}`}, [2]string{"handles.get", `{"id":"h_held"}`})
	f, calls = run("d2", `return held:wait(50).state`, `{"state":"open"}`)
	ends("d2", f, `["running"]`)
	wantCalls("d2", calls, [2]string{"handles.wait", `{"id":"h_held","ms":50}`})
	// (f) The same failure naming no handle is caught as its words, as
	// today.
	w.send(evalFrame("f2", `local ok, e = pcall(tools.echo, {}) return ok, e`, tools...))
	for {
		g := w.next()
		if g.Type == "call" {
			call, _ := json.Marshal(g.Call)
			w.send(`{"type":"result","call":` + string(call) + `,"ok":false,"error":"` + words + `"}`)
			continue
		}
		if g.Type == "ended" && g.Cell == "f2" {
			ends("f2", g, mustJSON([]any{false, words}))
			break
		}
	}

	// (e) A snapshot stores the handle as its data; a fresh worker restores
	// it with its methods.
	w.send(`{"type":"snapshot"}`)
	var stored workerFrame
	for stored.Type != "stored" {
		stored = w.next()
	}
	for _, o := range stored.Omitted {
		if o.Name == "held" {
			t.Fatalf("the snapshot omitted held as %q", o.Reason)
		}
	}
	var bindings []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(stored.Bindings, &bindings); err != nil {
		t.Fatal(err)
	}
	var data json.RawMessage
	for _, b := range bindings {
		if b.Name == "held" {
			data = b.Value
		}
	}
	if data == nil {
		t.Fatalf("the snapshot stored %s, without held", stored.Bindings)
	}
	w.close()
	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": []map[string]any{{"name": "held", "value": data}}})
	w = openWorker(t, bin)
	w.send(string(restore))
	if r := w.next(); r.Type != "restored" || len(r.Names) != 1 || r.Names[0] != "held" {
		t.Fatalf("restore answered %+v, want held restored", r)
	}
	f, _ = run("e", `return held.id, type(held.refresh)`)
	ends("e", f, `["h_held","function"]`)
	f, calls = run("e2", `return held:refresh().state`, `{"state":"settled","disposition":"failed","value":"boom"}`)
	ends("e2", f, `["failed"]`)
	wantCalls("e2", calls, [2]string{"handles.get", `{"id":"h_held"}`})
	w.close()
}

// TestWorkerInflightCallRestoresAsCallLost: a tools.start handle is carried
// across a snapshot and a restore, never dropped. A call that had settled
// (ok, failed, or held as still running) comes back with its outcome, and
// tools.await, tools.all and tools.map give it again without calling the
// host; a call still in flight when the session saved (snapshotted while its
// cell waited on it, and again after the cell was cut) comes back lost:
// awaiting it fails at once with a CallLost error naming its call and tool,
// uncaught or caught, and a lost handle snapshotted again stays lost.
// kernel.bindings keeps every such handle. It runs the built worker, not an
// Ergo test, because the prelude that awaits the handle and the C++ snapshot
// encoder and reader that store it (SESSION_PRELUDE, SnapEncoder, SnapReader
// in atlas-kernel) live behind the static cgo link of the real Luau VM; the
// worker runs under the kernel's memory bound (startWorker).
func TestWorkerInflightCallRestoresAsCallLost(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := openWorker(t, bin)
	tools := []string{"echo"}
	run := func(id, code string, answers ...string) workerFrame {
		t.Helper()
		calls := 0
		return w.cell(id, code, tools, func(f workerFrame) string {
			calls++
			if calls > len(answers) {
				t.Fatalf("cell %s made call %d, %s %s, which it should not", id, calls, f.Name, f.Args)
			}
			call, _ := json.Marshal(f.Call)
			return `{"type":"result","call":` + string(call) + `,` + answers[calls-1] + `}`
		})
	}
	ends := func(id string, f workerFrame, want string) {
		t.Helper()
		if f.Status != "ok" || !sameJSON(valuesOf(f), want) {
			t.Errorf("cell %s ended %s with %s (value %s), want ok with %s", id, f.Status, valuesOf(f), f.Value, want)
		}
	}
	stored := func(w *liveWorker) (map[string]json.RawMessage, map[string]string) {
		t.Helper()
		w.send(`{"type":"snapshot"}`)
		w.waiting = "the stored frame"
		var f workerFrame
		for f.Type != "stored" {
			f = w.next()
		}
		w.waiting = ""
		var bindings []struct {
			Name  string          `json:"name"`
			Value json.RawMessage `json:"value"`
		}
		if err := json.Unmarshal(f.Bindings, &bindings); err != nil {
			t.Fatal(err)
		}
		values, omitted := map[string]json.RawMessage{}, map[string]string{}
		for _, b := range bindings {
			values[b.Name] = b.Value
		}
		for _, o := range f.Omitted {
			omitted[o.Name] = o.Reason
		}
		return values, omitted
	}
	restored := func(values map[string]json.RawMessage, names map[string]string) *liveWorker {
		t.Helper()
		var list []map[string]any
		for to, from := range names {
			if values[from] == nil {
				t.Fatalf("the snapshot stored no %s", from)
			}
			list = append(list, map[string]any{"name": to, "value": values[from]})
		}
		frame, _ := json.Marshal(map[string]any{"type": "restore", "bindings": list})
		r := openWorker(t, bin)
		r.send(string(frame))
		if f := r.next(); f.Type != "restored" || len(f.Names) != len(names) {
			t.Fatalf("restore answered %+v, want %d names", f, len(names))
		}
		return r
	}
	const keptAll = `local out = {} for _, b in ipairs(kernel.bindings()) do out[b.name] = b.unkept or "kept" end
return out.settled_h, out.failed_h, out.held_h, out.inflight`

	ends("a", run("a", `settled_h = tools.start.echo({ n = 77 }) return tools.await(settled_h)`, `"ok":true,"value":77`), `[77]`)
	ends("b", run("b", `failed_h = tools.start.echo({ n = 2 })`, `"ok":false,"error":"boom"`), `[]`)
	ends("c", run("c", `held_h = tools.start.echo({ n = 3 })`, `"ok":false,"error":"tools.echo is still running","handle":"h_held"`), `[]`)
	// The cell waits on its call: one snapshot while it waits, one after its cut.
	call := waitsOnCall(t, w, "d", `inflight = tools.start.echo({ n = 99 }) return tools.await(inflight)`)
	yielded, omitted := stored(w)
	if len(omitted) != 0 {
		t.Errorf("the snapshot while d waits omitted %v, want nothing", omitted)
	}
	w.send(`{"type":"cut","cell":"d","reason":"idle"}`)
	w.waiting = "the cut of cell d"
	for f := w.next(); f.Type != "cut"; f = w.next() {
	}
	w.waiting = ""
	afterCut, omitted := stored(w)
	if len(omitted) != 0 {
		t.Errorf("the snapshot after d's cut omitted %v, want nothing", omitted)
	}
	ends("bindings", run("bindings", keptAll), `["kept","kept","kept","kept"]`)
	w.close()

	lostWords := `"CallLost: tools.echo (` + call + `) was in flight when the session saved and cannot settle after a restart"`
	r := restored(afterCut, map[string]string{"settled_h": "settled_h", "failed_h": "failed_h", "held_h": "held_h", "inflight": "inflight"})
	w = r
	ends("r1", run("r1", `return tools.await(settled_h), tools.all({ settled_h })[1]`), `[77,77]`)
	ends("r2", run("r2", `local ok, e = pcall(tools.await, failed_h) local ok2, e2 = pcall(tools.all, { failed_h }) return ok, e, ok2, e2`), `[false,"boom",false,"boom"]`)
	ends("r3", run("r3", `local ok, e = pcall(tools.await, held_h) return ok, e.name, e.handle.id`), `[false,"StillRunning","h_held"]`)
	ends("r4", run("r4", `local ok, e = pcall(tools.await, inflight) local ok2, e2 = pcall(tools.all, { settled_h, inflight })
return ok, e.name, e.tool, e.call, tostring(e), ok2, e2.name`), mustJSON([]any{false, "CallLost", "echo", call, json.RawMessage(lostWords), false, "CallLost"}))
	ends("r5", run("r5", `local r = tools.map({ settled_h, inflight }, function(h) return tools.await(h) end)
return r[1].ok, r[1].value, r[2].ok, string.sub(tostring(r[2].error), 1, 9)`), `[true,77,false,"CallLost:"]`)
	if f := run("r6", `return tools.await(inflight)`); f.Status != "error" || !sameJSON(string(f.Value), lostWords) {
		t.Errorf("an uncaught await of a lost call ended %s with %s, want error %s", f.Status, f.Value, lostWords)
	}
	ends("r7", run("r7", keptAll), `["kept","kept","kept","kept"]`)
	again, omitted := stored(w)
	if len(omitted) != 0 {
		t.Errorf("the snapshot of the restored handles omitted %v, want nothing", omitted)
	}
	w.close()

	// The handle snapshotted while its cell waited is lost too, and a lost
	// handle snapshotted again stays lost; a settled one keeps its value.
	values := map[string]json.RawMessage{"yielded": yielded["inflight"], "again": again["inflight"], "settled": again["settled_h"]}
	w = restored(values, map[string]string{"inflight": "yielded", "relost": "again", "settled_h": "settled"})
	ends("y", run("y", `local ok, e = pcall(tools.await, inflight) local ok2, e2 = pcall(tools.await, relost)
return e.name, e.call, e2.name, e2.call, tools.await(settled_h)`), mustJSON([]any{"CallLost", call, "CallLost", call, 77}))
	w.close()
}
