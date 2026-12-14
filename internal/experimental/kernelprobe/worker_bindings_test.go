package kernelprobe_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// TestWorkerCellListsItsBindings builds and runs the worker because
// kernel.bindings is the snapshot's own judgement, made by the C++ encoder
// over the real Luau VM: a cell lists its session's globals, each with its
// kind, the bytes a snapshot would store and why one would be left out, and
// the snapshot sent after must agree name by name. An Ergo test cannot reach
// the encoder, which is C++ behind the static link, and the laws of
// modules/atlas/kernel/worker run on a scripted VM. The worker runs under
// the kernel-enforced memory bound of session (runBounded).
func TestWorkerCellListsItsBindings(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)

	frames := session(t, bin, openSession,
		evalFrame("count", "count = 3"),
		evalFrame("rows", "rows = { { a = 1 }, { a = 2 } }"),
		evalFrame("double", "function double(x) return x * 2 end"),
		evalFrame("closes", "local k = 1 function closes() return k end"),
		evalFrame("co", `co = coroutine.create(function() local it = string.gmatch("ab", ".") coroutine.yield(it()) return it() end) coroutine.resume(co)`),
		evalFrame("gmatch", `gmatch_fn = string.gmatch("ab", ".")`),
		evalFrame("all", "return kernel.bindings()"),
		evalFrame("some", `return #kernel.bindings("co")`),
		evalFrame("wrong", "return pcall(kernel.bindings, 1)"),
		`{"type":"snapshot"}`)

	all := frameOf(t, frames, "ended", "all")
	var listed []struct {
		Name   string  `json:"name"`
		Kind   string  `json:"kind"`
		Bytes  float64 `json:"bytes"`
		Unkept *string `json:"unkept"`
	}
	if all.Status != "ok" {
		t.Fatalf("kernel.bindings() ended %s %s", all.Status, all.Value)
	}
	if err := json.Unmarshal(all.Value, &listed); err != nil {
		t.Fatalf("kernel.bindings() = %s: %v", all.Value, err)
	}
	names := []string{}
	for _, b := range listed {
		names = append(names, b.Name)
	}
	if got := fmt.Sprint(names); got != "[closes co count double gmatch_fn rows]" {
		t.Fatalf("kernel.bindings() names %s, want closes co count double gmatch_fn rows: %s", got, all.Value)
	}

	stored := frameOf(t, frames, "stored", "")
	var kept []struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(stored.Bindings, &kept); err != nil {
		t.Fatal(err)
	}
	text := map[string]string{}
	for _, b := range kept {
		text[b.Name] = string(b.Value)
	}
	why := map[string]string{}
	for _, o := range stored.Omitted {
		why[o.Name] = o.Reason
	}
	wantKind := map[string]string{"closes": "value", "co": "value", "count": "value", "double": "declaration", "gmatch_fn": "value", "rows": "value"}
	wantWhy := map[string]string{"gmatch_fn": "function", "co": "live"}
	for _, b := range listed {
		unkept := ""
		if b.Unkept != nil {
			unkept = *b.Unkept
		}
		if b.Kind != wantKind[b.Name] || unkept != wantWhy[b.Name] {
			t.Errorf("%s listed as %s unkept %q, want %s unkept %q", b.Name, b.Kind, unkept, wantKind[b.Name], wantWhy[b.Name])
		}
		// The snapshot sent after agrees: a kept binding is stored with a
		// text of exactly its bytes, an unkept one omitted with its reason.
		if v, ok := text[b.Name]; ok != (b.Unkept == nil) || int(b.Bytes) != len(v) || why[b.Name] != unkept {
			t.Errorf("%s listed %v bytes unkept %q; the snapshot stores %q (kept %v), omits it as %q", b.Name, b.Bytes, unkept, v, ok, why[b.Name])
		}
	}
	if len(text)+len(why) != len(listed) {
		t.Errorf("the snapshot names %d bindings, the list %d: %s %v", len(text)+len(why), len(listed), stored.Bindings, why)
	}

	// The filter keeps the names that contain it: co and count.
	if f := frameOf(t, frames, "ended", "some"); f.Status != "ok" || string(f.Value) != "2" {
		t.Errorf(`#kernel.bindings("co") ended %s %s, want 2`, f.Status, f.Value)
	}
	wrong := frameOf(t, frames, "ended", "wrong")
	if wrong.Status != "ok" || len(wrong.Values) != 2 || string(wrong.Values[0]) != "false" ||
		!strings.Contains(string(wrong.Values[1]), "kernel.bindings takes a filter string or nothing") {
		t.Errorf("pcall(kernel.bindings, 1) ended %s %s %s, want false and the words", wrong.Status, wrong.Values, wrong.Value)
	}
}
