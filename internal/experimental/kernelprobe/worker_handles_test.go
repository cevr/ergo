package kernelprobe_test

import (
	"encoding/json"
	"testing"
)

// TestWorkerShellAndSubagentCallsGiveHandles: a cell's tools.shell(input)
// gives the shell tool's answer as a live handle whose wait, kill and
// refresh each call shell with the action the model would send and write
// the handle answered into it; tools.shell.list() gives one for each shell;
// tools.subagent(input) gives a subagent's handle whose read and stop call
// subagents, with no wait; a snapshot stores both handles as data and a
// fresh worker restores them live; an answer that is not a handle's shape stays
// plain data. It runs the built worker because the prelude that builds the
// handles and the snapshot encoder that stores them are the real Luau VM's,
// which no in-process check (and no Ergo test) reaches; the worker runs
// under the kernel's memory bound (startWorker).
func TestWorkerShellAndSubagentCallsGiveHandles(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := openWorker(t, bin)
	tools := []string{"shell", "subagent", "subagents"}
	run := func(id, code string, answers ...string) (workerFrame, [][2]string) {
		t.Helper()
		var calls [][2]string
		f := w.cell(id, code, tools, func(f workerFrame) string {
			calls = append(calls, [2]string{f.Name, string(f.Args)})
			if len(calls) > len(answers) {
				t.Fatalf("cell %s made call %d, %s %s, which it should not", id, len(calls), f.Name, f.Args)
			}
			call, _ := json.Marshal(f.Call)
			return `{"type":"result","call":` + string(call) + `,"ok":true,"value":` + answers[len(calls)-1] + `}`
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

	// (a) The shell's answer is a live handle.
	f, calls := run("a", `sh = tools.shell({ command = "sleep 5" }) return sh.id, sh.state, type(sh.wait)`,
		`{"id":"s1","state":"running","runtimeMs":1,"output":"","next":0,"truncated":false}`)
	ends("a", f, `["s1","running","function"]`)
	wantCalls("a", calls, [2]string{"shell", `{"command":"sleep 5"}`})
	// (b) wait sends the action and writes the answer into the handle.
	f, calls = run("b", `return sh:wait(100).state`,
		`{"id":"s1","state":"exited","exitCode":0,"runtimeMs":5,"output":"done\n","next":5,"truncated":false}`)
	ends("b", f, `["exited"]`)
	wantCalls("b", calls, [2]string{"shell", `{"action":"wait","id":"s1","ms":100}`})
	f, calls = run("b2", `return sh.exitCode, sh.output`)
	ends("b2", f, `[0,"done\n"]`)
	wantCalls("b2", calls)
	// (c) kill and refresh; an answer that shows nothing new keeps the
	// output the handle has seen.
	killed := `{"id":"s1","state":"killed","exitCode":0,"runtimeMs":6,"output":"","next":5,"truncated":false}`
	f, calls = run("c", `sh:kill() sh:refresh() return sh.state, sh.output`, killed, killed)
	ends("c", f, `["killed","done\n"]`)
	wantCalls("c", calls, [2]string{"shell", `{"action":"kill","id":"s1"}`}, [2]string{"shell", `{"action":"check","id":"s1"}`})
	// (d) list gives a handle for each shell.
	f, calls = run("d", `local l = tools.shell.list() return #l, type(l[1].refresh), type(l[2].kill), l[2].next, l[2].output`,
		`{"shells":[{"id":"s1","state":"killed","runtimeMs":6,"size":5,"description":"","command":"sleep 5","started":1,"background":false},{"id":"s2","state":"running","runtimeMs":2,"size":9,"description":"","command":"yes","started":2,"background":true}]}`)
	ends("d", f, `[2,"function","function",9,""]`)
	wantCalls("d", calls, [2]string{"shell", `{"action":"list"}`})
	// (e) A handle is a cell's value as its fields.
	f, _ = run("e", `return sh`)
	ends("e", f, `[{"id":"s1","state":"killed","exitCode":0,"runtimeMs":6,"output":"done\n","next":5,"truncated":false}]`)
	// (f) The subagent's answer is a live handle with no wait; read and
	// stop call subagents.
	f, calls = run("f", `a = tools.subagent({ agent = "worker", description = "d", prompt = "p" }) return a.sessionID, type(a.stop), a.wait`,
		`{"id":"ses_1","sessionID":"ses_1","description":"d","agent":"worker","state":"running","message":"","note":""}`)
	ends("f", f, `["ses_1","function",null]`)
	wantCalls("f", calls, [2]string{"subagent", `{"agent":"worker","description":"d","prompt":"p"}`})
	view := func(state, message string) string {
		return `{"subagents":[{"sessionID":"ses_1","description":"d","agent":"worker","state":"` + state + `","message":"` + message + `","note":""}]}`
	}
	f, calls = run("f2", `return a:read().message`, view("running", "hi"))
	ends("f2", f, `["hi"]`)
	wantCalls("f2", calls, [2]string{"subagents", `{"action":"get","sessionID":"ses_1"}`})
	f, calls = run("f3", `return a:stop().state`, view("stopped", "hi"))
	ends("f3", f, `["stopped"]`)
	wantCalls("f3", calls, [2]string{"subagents", `{"action":"stop","sessionID":"ses_1"}`})
	// (g) An action's plain answer stays plain data.
	f, _ = run("g", `local r = tools.shell({ action = "list" }) return getmetatable(r) == nil, r`, `[{"id":"s1"}]`)
	ends("g", f, `[true,[{"id":"s1"}]]`)

	// (e) A snapshot stores both handles as their data; a fresh worker
	// restores them with their methods.
	w.send(`{"type":"snapshot"}`)
	var stored workerFrame
	for stored.Type != "stored" {
		stored = w.next()
	}
	for _, o := range stored.Omitted {
		if o.Name == "sh" || o.Name == "a" {
			t.Fatalf("the snapshot omitted %s as %q", o.Name, o.Reason)
		}
	}
	var bindings []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(stored.Bindings, &bindings); err != nil {
		t.Fatal(err)
	}
	var keep []map[string]any
	for _, b := range bindings {
		if b.Name == "sh" || b.Name == "a" {
			keep = append(keep, map[string]any{"name": b.Name, "value": b.Value})
		}
	}
	if len(keep) != 2 {
		t.Fatalf("the snapshot stored %s, without sh and a", stored.Bindings)
	}
	w.close()
	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": keep})
	w = openWorker(t, bin)
	w.send(string(restore))
	if r := w.next(); r.Type != "restored" || len(r.Names) != 2 {
		t.Fatalf("restore answered %+v, want sh and a restored", r)
	}
	f, _ = run("r", `return sh.id, type(sh.wait), a.sessionID, type(a.stop)`)
	ends("r", f, `["s1","function","ses_1","function"]`)
	f, calls = run("r2", `return sh:refresh().state`, killed)
	ends("r2", f, `["killed"]`)
	wantCalls("r2", calls, [2]string{"shell", `{"action":"check","id":"s1"}`})
	w.close()
}

// TestWorkerHandlesStayLiveAfterARestart: a shell's, a subagent's and a held
// call's handle, bound in a global or nested in a table, come back from a
// snapshot restored into a fresh worker with their methods: each calls its
// host tool again and writes the answer into the handle in place, two
// references to one handle in a binding restore to one table, and a snapshot
// since the restore sends the handle an update changed. It runs the built
// worker because the prelude metatables and the C++ snapshot encoder and
// reader live behind the static cgo link of the real Luau VM, which no
// in-process check and no Ergo test reaches; the worker runs under the
// kernel's memory bound (startWorker).
func TestWorkerHandlesStayLiveAfterARestart(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := openWorker(t, bin)
	tools := []string{"shell", "subagent", "subagents", "handles.get", "handles.wait", "handles.cancel"}
	run := func(id, code string, answers ...string) (workerFrame, [][2]string) {
		t.Helper()
		var calls [][2]string
		f := w.cell(id, code, tools, func(f workerFrame) string {
			calls = append(calls, [2]string{f.Name, string(f.Args)})
			if len(calls) > len(answers) {
				t.Fatalf("cell %s made call %d, %s %s, which it should not", id, len(calls), f.Name, f.Args)
			}
			call, _ := json.Marshal(f.Call)
			return `{"type":"result","call":` + string(call) + `,"ok":true,"value":` + answers[len(calls)-1] + `}`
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

	f, _ := run("a", `sh = tools.shell({ command = "sleep 5" })
sub = tools.subagent({ agent = "worker", description = "d", prompt = "p" })
ch = tools.handles.handle("h_call_1")
pair = { a = sh, b = sh }
return type(sh.wait), type(sub.read), type(ch.wait)`,
		`{"id":"s1","state":"running","runtimeMs":1,"output":"","next":0,"truncated":false}`,
		`{"id":"ses_1","sessionID":"ses_1","description":"d","agent":"worker","state":"running","message":"","note":""}`)
	ends("a", f, `["function","function","function"]`)

	st, _ := askSnapshot(t, w, 0)
	var keep []map[string]any
	for _, b := range st.Bindings {
		switch b.Name {
		case "sh", "sub", "ch", "pair":
			keep = append(keep, map[string]any{"name": b.Name, "value": b.Value})
		}
	}
	if len(keep) != 4 {
		t.Fatalf("the snapshot stored %v (omitted %v), want sh, sub, ch and pair", bindingNames(st), st.Omitted)
	}
	w.close()
	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": keep})
	w = openWorker(t, bin)
	w.send(string(restore))
	if r := w.next(); r.Type != "restored" || len(r.Names) != 4 {
		t.Fatalf("restore answered %+v, want sh, sub, ch and pair restored", r)
	}

	// Two references to one handle in a binding are one live table.
	f, _ = run("r", `return rawequal(pair.a, pair.b), getmetatable(pair.a) == getmetatable(sh), type(pair.b.kill)`)
	ends("r", f, `[true,true,"function"]`)
	before, _ := askSnapshot(t, w, 0)
	// The shell's handle calls shell again and updates in place.
	f, calls := run("r2", `local h = sh:wait(100) return rawequal(h, sh), sh.state, sh.output`,
		`{"id":"s1","state":"exited","exitCode":0,"runtimeMs":5,"output":"done\n","next":5,"truncated":false}`)
	ends("r2", f, `[true,"exited","done\n"]`)
	wantCalls("r2", calls, [2]string{"shell", `{"action":"wait","id":"s1","ms":100}`})
	// A snapshot since the restore's sends the updated handle and keeps the rest.
	since, _ := askSnapshot(t, w, before.Seq)
	if names := bindingNames(since); len(names) != 1 || names[0] != "sh" {
		t.Errorf("the snapshot since %d sent %v, want only sh", before.Seq, names)
	}
	// The nested handle answers too, and both of pair's names see the update.
	f, calls = run("r3", `pair.a:refresh() return pair.b.state`,
		`{"id":"s1","state":"killed","exitCode":0,"runtimeMs":6,"output":"","next":5,"truncated":false}`)
	ends("r3", f, `["killed"]`)
	wantCalls("r3", calls, [2]string{"shell", `{"action":"check","id":"s1"}`})
	// The subagent's handle calls subagents again.
	f, calls = run("r4", `sub:read() return sub.message`,
		`{"subagents":[{"sessionID":"ses_1","description":"d","agent":"worker","state":"running","message":"hi","note":""}]}`)
	ends("r4", f, `["hi"]`)
	wantCalls("r4", calls, [2]string{"subagents", `{"action":"get","sessionID":"ses_1"}`})
	// The held call's handle calls handles.wait again.
	f, calls = run("r5", `ch:wait(50) return ch.state, ch.value.n`, `{"state":"settled","disposition":"succeeded","value":{"n":7}}`)
	ends("r5", f, `["done",7]`)
	wantCalls("r5", calls, [2]string{"handles.wait", `{"id":"h_call_1","ms":50}`})
	w.close()
}
