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

// TestWorkerCoroutinesSurviveARestart builds and runs the worker because a
// coroutine is a Luau thread whose call frames, stack slots and open
// upvalues (lua_State, CallInfo, UpVal) the C++ codec of luau_c.cpp stores
// and makes again (SnapEncoder::thread, SnapDecoder::fill), and whose waits
// reach the cell's scheduler through the prelude's coroutine.resume: an
// Ergo test cannot reach either behind the static link, and the laws of
// modules/atlas/kernel/worker run on a scripted VM. A coroutine awaits a
// host call and a timer as its cell does; a snapshot keeps a half-read
// coroutine.create generator, a half-read coroutine.wrap iterator, one
// yielding from a helper's frame mid-loop, a local a suspended coroutine
// shares with closures outside it (stored before or after them), an async
// iterator between two host calls, a dead and an unstarted coroutine, and
// one waiting in tools.all on a timer and a call in flight; one with a C
// closure of state on its stack is omitted as live. A second worker process
// resumes each from where it stopped: the shared local is still one, the
// call in flight fails with CallLost, and the timer rings at its stored
// deadline on the kernel clock.
func TestWorkerCoroutinesSurviveARestart(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	tools := []string{"echo"}
	var calls []string
	run := func(w *liveWorker, id, code string) workerFrame {
		t.Helper()
		return w.cell(id, code, tools, func(f workerFrame) string {
			calls = append(calls, string(f.Args))
			call, _ := json.Marshal(f.Call)
			return `{"type":"result","call":` + string(call) + `,"ok":true,"value":` + string(f.Args) + `}`
		})
	}
	ends := func(id string, f workerFrame, want string) {
		t.Helper()
		if f.Status != "ok" || !sameJSON(valuesOf(f), want) {
			t.Errorf("cell %s ended %s with %s (value %s), want ok with %s", id, f.Status, valuesOf(f), f.Value, want)
		}
	}

	w := openWorker(t, bin)
	ends("a", run(w, "a", `gen_co = coroutine.create(function() coroutine.yield("first") return "second" end)
local _, first = coroutine.resume(gen_co)
gen_wrap = coroutine.wrap(function() for i = 1, 3 do coroutine.yield(i) end end)
local w1 = gen_wrap()
local function step(acc, n) acc[#acc + 1] = n coroutine.yield(#acc) end
nested = coroutine.wrap(function() local acc = {} for i = 1, 4 do local n = i * 10 step(acc, n) end return table.concat(acc, ",") end)
local n1 = nested()
local function counter()
  local t = {}
  t.co = coroutine.create(function()
    local count = 0
    t.peek = function() return count end
    t.bump = function() count += 100 end
    while true do count += 1 coroutine.yield(count) end
  end)
  coroutine.resume(t.co)
  return t
end
local c1, c2 = counter(), counter()
shared_tf = { c1.co, c1.peek, c1.bump }
shared_cf = { c2.peek, c2.bump, c2.co }
dead_co = coroutine.create(function() return 1 end)
coroutine.resume(dead_co)
fresh_co = coroutine.create(function(a, b) coroutine.yield(a + b) return "done" end)
gm_co = coroutine.create(function() local it = string.gmatch("ab", ".") coroutine.yield(it()) return it() end)
coroutine.resume(gm_co)
return first, w1, n1, shared_tf[2](), shared_cf[1](), coroutine.status(dead_co), coroutine.status(fresh_co)`),
		`["first",1,1,1,1,"dead","suspended"]`)
	// The async iterator awaits a host call and a timer inside the coroutine.
	ends("b", run(w, "b", `async_gen = coroutine.wrap(function()
  local a = tools.echo({ n = 1 })
  kernel.sleep(20)
  coroutine.yield(a.n, kernel.clock)
  return tools.echo({ n = 2 }).n
end)
return async_gen()`), `[1,20]`)
	if fmt.Sprint(calls) != `[{"n":1}]` {
		t.Errorf("the async iterator's first read made calls %v, want one echo of n 1", calls)
	}
	// both waits inside tools.all on a timer and a call while its cell waits
	// on that call: the snapshot is taken then, then the cell is cut.
	waitsOnCall(t, w, "d", `both_t = kernel.after(250)
both = coroutine.wrap(function() local h = tools.start.echo({ n = 3 }) return tools.all({ both_t, h }) end)
return both()`)
	w.send(`{"type":"snapshot"}`)
	w.waiting = "the stored frame"
	st := w.next()
	for st.Type != "stored" {
		st = w.next()
	}
	w.waiting = ""
	var keep []map[string]any
	if err := json.Unmarshal(st.Bindings, &keep); err != nil {
		t.Fatal(err)
	}
	omitted := map[string]string{}
	for _, o := range st.Omitted {
		omitted[o.Name] = o.Reason
	}
	if fmt.Sprint(omitted) != "map[gm_co:live]" || len(keep) != 10 {
		t.Fatalf("the snapshot stored %d bindings and omitted %v, want 10 and gm_co as live: %s", len(keep), omitted, st.Bindings)
	}
	w.send(`{"type":"cut","cell":"d","reason":"idle"}`)
	w.waiting = "the cut of cell d"
	for f := w.next(); f.Type != "cut"; f = w.next() {
	}
	w.waiting = ""
	w.close()

	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": keep})
	w = openWorker(t, bin)
	w.send(string(restore))
	if r := w.next(); r.Type != "restored" || len(r.Names) != len(keep) {
		t.Fatalf("restore answered %+v, want %d bindings restored", r, len(keep))
	}
	calls = nil
	ends("gen", run(w, "gen", `local ok, v = coroutine.resume(gen_co)
local out = {} for i in gen_wrap do out[#out + 1] = i end
return ok, v, coroutine.status(gen_co), out`), `[true,"second","dead",[2,3]]`)
	ends("nested", run(w, "nested", `return nested(), nested(), nested(), nested()`), `[2,3,4,"10,20,30,40"]`)
	// Each shared local is one after the restart, whichever the snapshot met first.
	ends("shared", run(w, "shared", `shared_tf[3]() local _, a = coroutine.resume(shared_tf[1])
shared_cf[2]() local _, b = coroutine.resume(shared_cf[3])
return a, shared_tf[2](), b, shared_cf[1]()`), `[102,102,102,102]`)
	ends("async", run(w, "async", `return async_gen()`), `[2]`)
	if fmt.Sprint(calls) != `[{"n":2}]` {
		t.Errorf("the restored async iterator made calls %v, want one echo of n 2", calls)
	}
	ends("ends", run(w, "ends", `local ok, e = coroutine.resume(dead_co)
local ok2, s = coroutine.resume(fresh_co, 2, 3)
return ok, e, coroutine.status(dead_co), ok2, s, coroutine.status(fresh_co)`), `[false,"cannot resume dead coroutine","dead",true,5,"suspended"]`)
	// The call in flight fails with CallLost once the timer, re-armed from
	// its stored deadline, has rung.
	ends("both", run(w, "both", `local ok, e = pcall(both)
return ok, e.name, kernel.clock == both_t.deadline, both_t.deadline`), `[false,"CallLost",true,270]`)
	if len(calls) != 1 {
		t.Errorf("the restored coroutines made calls %v, want only the async iterator's", calls)
	}
	w.close()
}
