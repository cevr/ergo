package kernelprobe_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// TestWorkerHoldsOneLiveVM runs the kernel worker (atlas-kernel, built by
// native/build_worker.sh into KERNELPROBE_LIB_DIR) on one session. It builds
// and runs a binary because its question is the real Luau VM behind the
// static C++ link: that a cell waiting on a host call reads the globals as
// they are when it resumes, not as they were when it loaded (the VM resolves
// a global at load time unless the session's environment is marked unsafe),
// and that a printed table carries a session-counted id, never an address.
// The worker's decisions are the laws of modules/atlas/kernel/worker; no
// in-process check reaches the VM's import resolution or its tostring.
func TestWorkerHoldsOneLiveVM(t *testing.T) {
	needsBuild(t)
	bin := filepath.Join(os.Getenv("KERNELPROBE_LIB_DIR"), "atlas-kernel")
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("no worker at %s (%v); build it with native/build_worker.sh", bin, err)
	}
	in := strings.Join([]string{
		`{"type":"open","session":"s","limits":{"computeMs":1,"outputChars":1},"clock":0,"seed":1}`,
		`{"type":"eval","cell":"a","code":"y = 1","tools":[]}`,
		`{"type":"eval","cell":"b","code":"local v = tools.echo({}) return y + v","tools":[{"id":"echo","description":"e"}]}`,
		`{"type":"eval","cell":"c","code":"y = 10 print({}) return y","tools":[]}`,
		`{"type":"result","call":"k1","ok":true,"value":5}`,
		`{"type":"close"}`,
	}, "\n") + "\n"
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(in)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("worker: %v\n%s", err, out.String())
	}
	text := out.String()
	// Premise: open answers with ready as seq 1 (the law
	// AnOpenAnswersWithReadyFirst in modules/atlas/kernel/worker), so every
	// later frame's seq below counts that frame. If this line drifts, the
	// seqs in the wants drift with it; name the premise, not the wants.
	first := strings.SplitN(text, "\n", 2)[0]
	if wantFirst := `{"seq":1,"cell":"","type":"ready","session":"s"}`; first != wantFirst {
		t.Errorf("premise: the first frame on open is %s (ready, seq 1), got %s:\n%s", wantFirst, first, text)
	}
	for _, want := range []string{
		`{"seq":8,"cell":"c","type":"output","text":"table: #1\n"}`,
		`{"seq":11,"cell":"b","type":"ended","status":"ok","value":15,"bindings":[],"lost":[]}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the worker's frames lack %s:\n%s", want, text)
		}
	}
}

// TestWorkerCellHasJSON runs the built worker because its question is the
// real Luau VM behind the static C++ link: that a cell has a json global
// (decode and encode) registered in the VM's own setup, that encode's key
// order and number spelling are the VM's, and that a cell cannot replace
// the global. No in-process check reaches the VM state the C++ shim seals.
//
// Each cell pins one behavior the shim could plausibly get wrong: the
// order of encoded object keys, the offset a decode error names, a cycle
// in encode (and that the next cell still runs), replacing the json
// global, the decode depth bound, and the spelling of integral numbers
// and NaN.
func TestWorkerCellHasJSON(t *testing.T) {
	needsBuild(t)
	bin := filepath.Join(os.Getenv("KERNELPROBE_LIB_DIR"), "atlas-kernel")
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("no worker at %s (%v); build it with native/build_worker.sh", bin, err)
	}
	cells := []struct {
		code     string
		status   string // "", "ok" or "error"; "" as a want means any (the replace cell)
		value    any    // decoded value of the ended frame; nil means unchecked
		contains string // substring the ended value (an error message) must name
	}{
		{`return json.decode('{"a":[1,2,{"b":true}],"n":1.5,"s":"x"}').a[3].b`, "ok", true, ""},
		{`return json.encode({b=1, a={1,2}, c={}})`, "ok", `{"a":[1,2],"b":1,"c":{}}`, ""},
		{`return json.encode(json.decode('{"z":1,"y":[],"x":{"k":null}}'))`, "ok", `{"x":{},"y":{},"z":1}`, ""},
		{`return json.decode('{"a":')`, "error", nil, "offset"},
		{`local t = {}; t.t = t; return json.encode(t)`, "error", nil, "cycle"},
		{`return 1`, "ok", float64(1), ""},
		{`json = nil; return 1`, "", nil, ""},
		{`return type(json.decode)`, "ok", "function", ""},
		{`return json.decode(string.rep('[', 200) .. string.rep(']', 200))`, "error", nil, "128"},
		{`return json.encode({n=1, f=1.5})`, "ok", `{"f":1.5,"n":1}`, ""},
		{`return json.encode(0/0)`, "error", nil, "NaN"},
		{`return json.encode({1, x=2})`, "error", nil, ""},
	}
	codes := make([]string, len(cells))
	for i, c := range cells {
		codes[i] = c.code
	}
	out1, ended1 := runWorkerCells(t, bin, codes)
	for i, c := range cells {
		if i >= len(ended1) {
			t.Fatalf("cell %d (%s): no ended frame in %s", i, c.code, out1)
		}
		e := ended1[i]
		if c.status != "" && e.status != c.status {
			t.Errorf("cell %d (%s): status %q, want %q (value %s)", i, c.code, e.status, c.status, e.value)
		}
		if c.value != nil {
			var got any
			if err := json.Unmarshal(e.value, &got); err != nil {
				t.Errorf("cell %d (%s): value %s is not JSON: %v", i, c.code, e.value, err)
			} else if got != c.value {
				t.Errorf("cell %d (%s): value %#v, want %#v", i, c.code, got, c.value)
			}
		}
		if c.contains != "" && !strings.Contains(string(e.value), c.contains) {
			t.Errorf("cell %d (%s): value %s does not name %q", i, c.code, e.value, c.contains)
		}
	}
	if len(ended1) != len(cells) {
		t.Errorf("got %d ended frames, want %d:\n%s", len(ended1), len(cells), out1)
	}
	out2, _ := runWorkerCells(t, bin, codes)
	if out1 != out2 {
		t.Errorf("the same session twice differs:\nfirst:\n%s\nsecond:\n%s", out1, out2)
	}
}

// TestWorkerCellShowsEveryReturnedValue runs the built worker because its
// question is the real Luau VM behind the static C++ link: that a cell's
// ended frame carries every value the cell returned, in order, not only
// the first. No in-process check reaches the VM state that drops the
// extra results (the prelude runner captures one pcall result, and the
// ended writer converts stack slot 1 only).
//
// The shape, chosen by reading how the frame is relayed today: the Ergo
// side (modules/atlas/kernel/luauvm) reads only the ABI frame's "value"
// member and the worker frame writer (modules/atlas/kernel/worker)
// emits only that member, so a sibling "values" member on the ABI frame
// would be dropped before it reached stdout. A multi-value cell
// therefore ends with "value" holding one object, {"values":[...]},
// with every returned value in order; a one-value cell keeps the bare
// value and a no-value cell keeps null, exactly as today. The Ergo side
// passing the wrapper through unchanged is the next unit's to promote
// or unwrap, not this one's.
//
// Mutants this kills that no neighbour kills: the runner or the ended
// writer stopping after the first result (cells 2 and 4 lose their
// tail), compacting a nil away (cell 4's middle null moves), and always
// wrapping (cells 1 and 3 gain a wrapper they must not have).
func TestWorkerCellShowsEveryReturnedValue(t *testing.T) {
	needsBuild(t)
	bin := filepath.Join(os.Getenv("KERNELPROBE_LIB_DIR"), "atlas-kernel")
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("no worker at %s (%v); build it with native/build_worker.sh", bin, err)
	}
	cells := []struct {
		code  string
		value any // decoded "value" of the ended frame
	}{
		{`return 1`, float64(1)},
		{`return 1, "a", true`, map[string]any{"values": []any{float64(1), "a", true}}},
		{`return`, nil},
		{`return 1, nil, 3`, map[string]any{"values": []any{float64(1), nil, float64(3)}}},
	}
	codes := make([]string, len(cells))
	for i, c := range cells {
		codes[i] = c.code
	}
	out1, ended1 := runWorkerCells(t, bin, codes)
	for i, c := range cells {
		if i >= len(ended1) {
			t.Fatalf("cell %d (%s): no ended frame in %s", i, c.code, out1)
		}
		e := ended1[i]
		if e.status != "ok" {
			t.Errorf("cell %d (%s): status %q, want %q (value %s)", i, c.code, e.status, "ok", e.value)
		}
		if len(e.values) != 0 {
			t.Errorf("cell %d (%s): ended frame carries a top-level values member %s; the values ride inside value", i, c.code, e.values)
		}
		var got any
		if err := json.Unmarshal(e.value, &got); err != nil {
			t.Errorf("cell %d (%s): value %s is not JSON: %v", i, c.code, e.value, err)
		} else {
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(c.value)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("cell %d (%s): value %s, want %s", i, c.code, gotJSON, wantJSON)
			}
		}
	}
	if len(ended1) != len(cells) {
		t.Errorf("got %d ended frames, want %d:\n%s", len(ended1), len(cells), out1)
	}
	out2, _ := runWorkerCells(t, bin, codes)
	if out1 != out2 {
		t.Errorf("the same session twice differs:\nfirst:\n%s\nsecond:\n%s", out1, out2)
	}
}

type endedFrame struct {
	cell   string
	status string
	value  json.RawMessage
	values json.RawMessage
}

// runWorkerCells runs one worker session over codes, one cell each, and
// returns its whole output text and the ended frame of each cell in order.
func runWorkerCells(t *testing.T, bin string, codes []string) (string, []endedFrame) {
	t.Helper()
	frame := func(v map[string]any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	lines := []string{frame(map[string]any{"type": "open", "session": "s", "clock": 1000, "seed": 42})}
	for i, code := range codes {
		lines = append(lines, frame(map[string]any{
			"type": "eval", "cell": fmt.Sprintf("c%d", i+1), "code": code, "tools": []any{},
		}))
	}
	lines = append(lines, frame(map[string]any{"type": "close"}))
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("worker: %v\n%s", err, out.String())
	}
	text := out.String()
	var ended []endedFrame
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" {
			continue
		}
		var f map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("worker line is not JSON: %v\n%s", err, line)
		}
		var typ string
		_ = json.Unmarshal(f["type"], &typ)
		if typ == "ended" {
			var cell, status string
			_ = json.Unmarshal(f["cell"], &cell)
			_ = json.Unmarshal(f["status"], &status)
			ended = append(ended, endedFrame{cell: cell, status: status, value: f["value"], values: f["values"]})
		}
	}
	return text, ended
}

// needsBuild marks a test that runs a built program: the fast tier
// (-short) skips it, and the full tier runs it.
func needsBuild(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: runs a built program")
	}
}
