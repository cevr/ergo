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
// and the restored session stores it again. An Ergo test cannot reach the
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
	if got := fmt.Sprint(names); got != "[gone rate redone scale twice]" {
		t.Errorf("stored bindings = %s, want gone rate redone scale twice", stored.Bindings)
	}
	omitted := map[string]string{}
	for _, o := range stored.Omitted {
		omitted[o.Name] = o.Reason
	}
	if got := fmt.Sprint(omitted); got != "map[closes:function swapped:function]" {
		t.Errorf("omitted = %v, want closes and swapped as function (closes reads its cell's local k; swapped was rebound)", omitted)
	}

	// The host keeps each binding as the worker gave it.
	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": bindings})
	second := session(t, bin, openSession, string(restore),
		evalFrame("probe", "return scale(2), twice(1), gone, redone()"),
		evalFrame("closes", "return closes"),
		`{"type":"snapshot"}`)
	restored := frameOf(t, second, "restored", "")
	got := append([]string{}, restored.Names...)
	sort.Strings(got)
	if fmt.Sprint(got) != "[gone rate redone scale twice]" {
		t.Errorf("restored names = %v, want gone rate redone scale twice", restored.Names)
	}
	probe := frameOf(t, second, "ended", "probe")
	parts := []string{}
	for _, v := range probe.Values {
		parts = append(parts, string(v))
	}
	if probe.Status != "ok" || fmt.Sprint(parts) != "[6 6 7 2]" {
		t.Errorf("after the restore, scale(2), twice(1), gone, redone() ended %s %v %s, want 6 6 7 2", probe.Status, parts, probe.Value)
	}
	if f := frameOf(t, second, "ended", "closes"); f.Status != "ok" || string(f.Value) != "null" {
		t.Errorf("after the restore, closes ended %s %s, want nil", f.Status, f.Value)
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
