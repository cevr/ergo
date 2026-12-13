package kernelprobe_test

import (
	"encoding/json"
	"fmt"
	"sort"
	"testing"
)

// TestWorkerFunctionsReturnAfterARestart builds and runs the worker because
// its question is the C++ shim over the real Luau VM: Luau's own parser finds
// a cell's declarations, the compiler decides what a function closes over,
// and a restore runs a stored declaration in a second worker process. A
// global a top-level `function NAME(...)` or `NAME = function(...)` made is
// stored as that declaration's source while its value is still that
// function and it reads no local of its cell; a restore declares it again,
// and the restored session stores it again. Any other Luau function is stored
// as a closure (TestWorkerClosuresAndMetatablesSurviveARestart), a built-in
// as its name, and a C closure with state of its own is omitted. An Ergo test cannot reach the
// encoder, which is C++ behind the static link, and the laws of
// modules/atlas/kernel/worker run on a scripted VM.
func TestWorkerFunctionsReturnAfterARestart(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)

	first := session(t, bin, openSession,
		evalFrame("scale", "rate = 3 function scale(x) return x * rate end return scale(2)"),
		evalFrame("twice", "twice = function(x) return scale(x) * 2 end return twice(1)"),
		evalFrame("closes", "local k = 5 function closes() return k end return closes()"),
		evalFrame("gone", "function gone() return 1 end"),
		evalFrame("gone2", "gone = 7"),
		evalFrame("swapped", "function swapped() return 1 end"),
		evalFrame("swapped2", "swapped = string.len"),
		evalFrame("redone", "function redone() return 1 end"),
		evalFrame("redone2", "function redone() return 2 end"),
		evalFrame("gmatch", `gmatch_fn = string.gmatch("ab", ".")`),
		`{"type":"snapshot"}`)
	for cell, want := range map[string]string{"scale": "6", "twice": "6", "closes": "5"} {
		if f := frameOf(t, first, "ended", cell); f.Status != "ok" || string(f.Value) != want {
			t.Fatalf("cell %s ended %s %s, want ok %s", cell, f.Status, f.Value, want)
		}
	}
	stored := frameOf(t, first, "stored", "")
	var bindings []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(stored.Bindings, &bindings); err != nil {
		t.Fatal(err)
	}
	names := []string{}
	code := map[string]string{}
	for _, b := range bindings {
		names = append(names, b.Name)
		var v struct{ T, Code string }
		if json.Unmarshal(b.Value, &v) == nil && v.T == "fn" {
			code[b.Name] = v.Code
		}
	}
	if got := fmt.Sprint(names); got != "[closes gone rate redone scale swapped twice]" {
		t.Errorf("stored bindings = %s, want closes gone rate redone scale swapped twice", stored.Bindings)
	}
	if code["closes"] != "" || code["swapped"] != "" {
		t.Errorf("closes or swapped stored as a declaration: %s", stored.Bindings)
	}
	omitted := map[string]string{}
	for _, o := range stored.Omitted {
		omitted[o.Name] = o.Reason
	}
	if got := fmt.Sprint(omitted); got != "map[gmatch_fn:function]" {
		t.Errorf("omitted = %v, want gmatch_fn as function (a C closure with state of its own)", omitted)
	}

	// The host keeps each binding as the worker gave it.
	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": bindings})
	second := session(t, bin, openSession, string(restore),
		evalFrame("probe", "return scale(2), twice(1), gone, redone()"),
		evalFrame("closes", "return closes(), swapped(\"abc\")"),
		`{"type":"snapshot"}`)
	restored := frameOf(t, second, "restored", "")
	got := append([]string{}, restored.Names...)
	sort.Strings(got)
	if fmt.Sprint(got) != "[closes gone rate redone scale swapped twice]" {
		t.Errorf("restored names = %v, want closes gone rate redone scale swapped twice", restored.Names)
	}
	probe := frameOf(t, second, "ended", "probe")
	parts := []string{}
	for _, v := range probe.Values {
		parts = append(parts, string(v))
	}
	if probe.Status != "ok" || fmt.Sprint(parts) != "[6 6 7 2]" {
		t.Errorf("after the restore, scale(2), twice(1), gone, redone() ended %s %v %s, want 6 6 7 2", probe.Status, parts, probe.Value)
	}
	// closes reads its cell's local k, which the compiler folded into its
	// chunk; swapped is the built-in string.len.
	if f := frameOf(t, second, "ended", "closes"); f.Status != "ok" || valuesOf(f) != "[5,3]" {
		t.Errorf("after the restore, closes(), swapped(\"abc\") ended %s %s, want 5 3", f.Status, valuesOf(f))
	}
	again := frameOf(t, second, "stored", "")
	var rebound []struct {
		Name  string
		Value json.RawMessage
	}
	if err := json.Unmarshal(again.Bindings, &rebound); err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, b := range rebound {
		var v struct{ T, Code string }
		if b.Name == "scale" && json.Unmarshal(b.Value, &v) == nil {
			kept = v.T == "fn" && v.Code == code["scale"] && code["scale"] != ""
		}
	}
	if !kept {
		t.Errorf("the restored session stores %s, want scale again as %q", again.Bindings, code["scale"])
	}

	// A declaration that no longer compiles defines nothing.
	broken := session(t, bin, openSession,
		`{"type":"restore","bindings":[{"name":"broken","value":{"t":"fn","code":"function broken( end"}}]}`,
		evalFrame("alive", "return broken, 1"))
	if r := frameOf(t, broken, "restored", ""); len(r.Names) != 0 {
		t.Errorf("a declaration that does not compile was named restored: %v", r.Names)
	}
	if f := frameOf(t, broken, "ended", "alive"); f.Status != "ok" || string(f.Value) != "null" {
		t.Errorf("after a broken declaration, the next cell ended %s %s, want ok", f.Status, f.Value)
	}
}

// TestWorkerClosuresAndMetatablesSurviveARestart builds and runs the worker
// because its question is the C++ codec of Luau's own Closure, Proto and
// UpVal objects in native/luau_c/luau_c.cpp, behind the static link: a
// closure is stored as its chunk's source, its prototype's number and its
// upvalues, and a restore in a second worker process loads that chunk without
// running it and builds the closure again. No Ergo test reaches that encoder;
// the laws of modules/atlas/kernel/worker run on a scripted VM. Covered: a
// counter closure made inside do ... end, two closures that share one mutable
// local, a local the compiler folded into the chunk, a recursive local
// function, a closure over a live shell handle that calls the host after the
// restart (once, as the cell asks), a class instance with a computed getter
// and a method, and a second restart of what the first restored.
func TestWorkerClosuresAndMetatablesSurviveARestart(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	tools := []string{"shell"}
	run := func(w *liveWorker, id, code string, answers ...string) (workerFrame, [][2]string) {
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
	ends := func(id string, f workerFrame, want string) {
		t.Helper()
		if f.Status != "ok" || !sameJSON(valuesOf(f), want) {
			t.Fatalf("cell %s ended %s with %s (value %s), want ok with %s", id, f.Status, valuesOf(f), f.Value, want)
		}
	}
	// restart snapshots w, closes it and restores what it stored into a new
	// worker, each value through a JSON decode and encode as a host keeps it.
	restart := func(w *liveWorker, want int, gone string) *liveWorker {
		t.Helper()
		st, _ := askSnapshot(t, w, 0)
		var keep []map[string]any
		for _, b := range st.Bindings {
			var v any
			if err := json.Unmarshal(b.Value, &v); err != nil {
				t.Fatal(err)
			}
			keep = append(keep, map[string]any{"name": b.Name, "value": v})
		}
		omitted := []string{}
		for _, o := range st.Omitted {
			omitted = append(omitted, o.Name)
		}
		if len(keep) != want || fmt.Sprint(omitted) != gone {
			t.Fatalf("the snapshot stored %v and omitted %v, want %d bindings and %s omitted", bindingNames(st), omitted, want, gone)
		}
		w.close()
		restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": keep})
		w = openWorker(t, bin)
		w.send(string(restore))
		if r := w.next(); r.Type != "restored" || len(r.Names) != want {
			t.Fatalf("restore answered %+v, want %d bindings restored", r, want)
		}
		return w
	}

	w := openWorker(t, bin)
	f, _ := run(w, "a", `sh = tools.shell({ command = "sleep 5" })
do local n = 0 function inc_counter() n += 1 return n end end
counter = (function() local c = 0 return { inc = function() c += 1 return c end, get = function() return c end } end)()
local k = 5
folded = function() return k * 2 end
local function fact(x) if x <= 1 then return 1 end return x * fact(x - 1) end
fact_fn = fact
do local s = sh poll_sh = function() return s:wait(100) end end
local Box = {}
Box.__index = function(self, key) if key == "double" then return rawget(self, "v") * 2 end return Box[key] end
function Box:add(d) self.v += d return self end
box_inst = setmetatable({ v = 5 }, Box)
gm = string.gmatch("ab", ".")
return inc_counter(), counter.inc(), counter.get(), folded(), fact_fn(5), box_inst.double, box_inst:add(1).v`,
		`{"id":"s1","state":"running","runtimeMs":1,"output":"","next":0,"truncated":false}`)
	ends("a", f, `[1,1,1,10,120,10,6]`)

	w = restart(w, 7, "[gm]")
	f, calls := run(w, "r", `local h = poll_sh()
return inc_counter(), inc_counter(), counter.inc(), counter.get(), folded(), fact_fn(5), box_inst.double, box_inst:add(2).v, h.state`,
		`{"id":"s1","state":"exited","exitCode":0,"runtimeMs":5,"output":"done\n","next":5,"truncated":false}`)
	ends("r", f, `[2,3,2,2,10,120,12,8,"exited"]`)
	if len(calls) != 1 || calls[0][0] != "shell" || !sameJSON(calls[0][1], `{"action":"wait","id":"s1","ms":100}`) {
		t.Errorf("after the restart, poll_sh() made calls %v, want one shell wait of s1", calls)
	}

	// What the restart restored is stored again: a second restart keeps the
	// counter's count and the shared local.
	w = restart(w, 7, "[]")
	f, _ = run(w, "r2", `return inc_counter(), counter.inc(), counter.get(), box_inst.double, getmetatable(box_inst).add ~= nil`)
	ends("r2", f, `[4,3,3,16,true]`)
	w.close()
}
