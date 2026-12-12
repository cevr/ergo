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
// and a fresh worker restores the data without the methods, and
// tools.handles.handle(id) builds one again. The same failure naming no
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
	// the data, without methods, and builds a handle again from its id.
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
	f, _ = run("e", `return held.id, held.refresh`)
	ends("e", f, `["h_held",null]`)
	f, calls = run("e2", `return tools.handles.handle(held.id):refresh().state`, `{"state":"settled","disposition":"failed","value":"boom"}`)
	ends("e2", f, `["failed"]`)
	wantCalls("e2", calls, [2]string{"handles.get", `{"id":"h_held"}`})
	w.close()
}
