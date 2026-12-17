package kernelprobe_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// listingEval is an eval frame whose listing is read (with its input
// schema), handles.get and x-y, and whose agent is denied shell.
func listingEval(cell, code string) string {
	b, _ := json.Marshal(map[string]any{"type": "eval", "cell": cell, "code": code,
		"tools": []map[string]any{
			{"id": "read", "description": "Reads a file. More words.", "input": json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
			{"id": "handles.get", "description": "Reads a handle."},
			{"id": "x-y", "description": "A tool whose id is no Luau name."},
		},
		"withheld": []map[string]string{{"id": "shell", "reason": "The owner's rules deny it."}},
	})
	return string(b)
}

// listingCall is one call frame a cell made and the value it was answered.
type listingCall struct {
	name, args, answer string
}

// runListingCell sends frame, answers each call frame by its name from
// answers (a call it does not name fails the test), and returns the cell's
// ended frame and the calls it made.
func runListingCell(w *liveWorker, id, frame string, answers map[string]string) (workerFrame, []listingCall) {
	w.t.Helper()
	w.send(frame)
	w.waiting = "the ended frame of cell " + id
	defer func() { w.waiting = "" }()
	var calls []listingCall
	for {
		f := w.next()
		switch f.Type {
		case "error":
			w.t.Fatalf("cell %s: the worker refused: %s", id, f.Message)
		case "call":
			answer, ok := answers[f.Name]
			if !ok {
				w.t.Fatalf("cell %s made a call of %s (args %s), which it should not", id, f.Name, f.Args)
			}
			calls = append(calls, listingCall{f.Name, string(f.Args), answer})
			call, _ := json.Marshal(f.Call)
			w.send(`{"type":"result","call":` + string(call) + `,"ok":true,"value":` + answer + `}`)
		case "ended":
			if f.Cell == id {
				return f, calls
			}
		}
	}
}

// sameJSON reports whether two JSON texts spell the same value.
func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

func valuesOf(f workerFrame) string {
	parts := make([]string, len(f.Values))
	for i, v := range f.Values {
		parts[i] = string(v)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// TestWorkerCellReadsItsToolListing: a cell reads the listing its eval gave
// it: tools.list() and tools.docs(id); an id it does not have, or one its
// agent is denied, fails in the cell with Bun's words and never leaves;
// a dotted id is a path; tools.docs.search asks the host; and a cell of an
// eval with no withheld member runs as before. It runs the built worker
// because the tools namespace is the real Luau VM's prelude, which no
// in-process check reaches; the worker runs under the kernel's memory
// bound (startWorker).
func TestWorkerCellReadsItsToolListing(t *testing.T) {
	needsBuild(t)
	w := openWorker(t, builtWorker(t))
	const told = `. Tools: tools.handles.get, tools.read, tools["x-y"]`
	for _, c := range []struct {
		name, code string
		answers    map[string]string
		calls      []listingCall
		want       string // the cell's values
	}{
		{"a", "return tools.list()", nil, nil,
			`[[{"id":"read","description":"Reads a file. More words."},{"id":"handles.get","description":"Reads a handle."},{"id":"x-y","description":"A tool whose id is no Luau name."}]]`},
		{"b", `return tools.docs("read")`, nil, nil,
			`[{"name":"read","description":"Reads a file. More words.","input":{"type":"object","properties":{"path":{"type":"string"}}}}]`},
		{"c", `local ok, e = pcall(tools.docs, "nope") return ok, e`, nil, nil,
			mustJSON([]any{false, "tools.nope is not a tool here" + told})},
		{"d", `return tools.handles.get({ id = "h1" }).state`, map[string]string{"handles.get": `{"state":"open"}`},
			[]listingCall{{"handles.get", `{"id":"h1"}`, `{"state":"open"}`}}, `["open"]`},
		{"e", `local ok, e = pcall(function() return tools.shell({}) end) return ok, e`, nil, nil,
			mustJSON([]any{false, "tools.shell is not offered to this agent: The owner's rules deny it" + told})},
		{"f", `return tools.docs.search("file", 1)`, map[string]string{"docs.search": `[{"name":"read","summary":"Reads a file."}]`},
			[]listingCall{{"docs.search", `{"query":"file","limit":1}`, `[{"name":"read","summary":"Reads a file."}]`}},
			`[[{"name":"read","summary":"Reads a file."}]]`},
		{"g", `return type(tools.read), tools("x-y") ~= nil, #tools.all({ tools.start.handles.get({ id = "h2" }) })`, map[string]string{"handles.get": `{"state":"held"}`},
			[]listingCall{{"handles.get", `{"id":"h2"}`, `{"state":"held"}`}}, `["function",true,1]`},
	} {
		f, calls := runListingCell(w, c.name, listingEval(c.name, c.code), c.answers)
		if f.Status != "ok" || !sameJSON(valuesOf(f), c.want) {
			t.Errorf("cell %s (%s) ended %s with %s (value %s), want ok with %s", c.name, c.code, f.Status, valuesOf(f), f.Value, c.want)
		}
		if len(calls) != len(c.calls) {
			t.Errorf("cell %s made calls %v, want %v", c.name, calls, c.calls)
			continue
		}
		for i := range calls {
			if calls[i].name != c.calls[i].name || !sameJSON(calls[i].args, c.calls[i].args) {
				t.Errorf("cell %s call %d is %s %s, want %s %s", c.name, i, calls[i].name, calls[i].args, c.calls[i].name, c.calls[i].args)
			}
		}
	}
	// h: an eval as today's host sends it, with no withheld member: W10's
	// cell, whose call of a tool it does not have fails in the cell.
	f, calls := runListingCell(w, "h", evalFrame("h", `local ok = pcall(function() return tools.missing({ n = 0 }) end) return not ok`, "read"), nil)
	if f.Status != "ok" || string(f.Value) != "true" || len(calls) != 0 {
		t.Errorf("cell h ended %s with %s after calls %v, want ok with true and no call", f.Status, f.Value, calls)
	}
	w.close()
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
