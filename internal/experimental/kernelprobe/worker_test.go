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
	if wantFirst := `{"seq":1,"cell":"","type":"ready","session":"s","snapshot":true}`; first != wantFirst {
		t.Errorf("premise: the first frame on open is %s (ready, seq 1), got %s:\n%s", wantFirst, first, text)
	}
	for _, want := range []string{
		`{"seq":8,"cell":"c","type":"output","text":"table: #1\n"}`,
		`{"seq":11,"cell":"b","type":"ended","status":"ok","value":15,"values":[15],"bindings":[],"lost":[]}`,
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

type endedFrame struct {
	cell   string
	status string
	value  json.RawMessage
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
			ended = append(ended, endedFrame{cell: cell, status: status, value: f["value"]})
		}
	}
	return text, ended
}

// TestWorkerReplaysItsLogAfterARestart runs the kernel worker (atlas-kernel,
// built by native/build_worker.sh into KERNELPROBE_LIB_DIR) across two
// separate processes. It builds and runs a binary because its question is the
// real Luau VM's globals (data tables and declared functions) after a process
// death, which no in-process check reaches.
func TestWorkerReplaysItsLogAfterARestart(t *testing.T) {
	needsBuild(t)
	bin := filepath.Join(os.Getenv("KERNELPROBE_LIB_DIR"), "atlas-kernel")
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("no worker at %s (%v); build it with native/build_worker.sh", bin, err)
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}

	openFrame := `{"type":"open","session":"s-restart","limits":{"computeMs":1,"outputChars":1},"clock":0,"seed":1}`
	evalData := `{"type":"eval","cell":"c1","code":"data = {items={1,2,3}, n=7}","tools":[]}`
	evalTwice := `{"type":"eval","cell":"c2","code":"function twice(x) return x*2 end","tools":[]}`
	in1 := strings.Join([]string{openFrame, evalData, evalTwice, `{"type":"close"}`}, "\n") + "\n"
	cmd1 := exec.Command(bin)
	cmd1.Stdin = strings.NewReader(in1)
	var out1 bytes.Buffer
	cmd1.Stdout = &out1
	cmd1.Stderr = os.Stderr
	if err := proclimit.Run(cmd1, limit); err != nil {
		t.Fatalf("process 1 worker: %v\n%s", err, out1.String())
	}

	replayFrame := `{"type":"replay","frames":[` + openFrame + `,` + evalData + `,` + evalTwice + `]}`
	evalProbe := `{"type":"eval","cell":"c3","code":"return twice(data.n) + #data.items","tools":[]}`
	in2 := strings.Join([]string{replayFrame, evalProbe, `{"type":"close"}`}, "\n") + "\n"
	cmd2 := exec.Command(bin)
	cmd2.Stdin = strings.NewReader(in2)
	var out2 bytes.Buffer
	cmd2.Stdout = &out2
	cmd2.Stderr = os.Stderr
	if err := proclimit.Run(cmd2, limit); err != nil {
		t.Fatalf("process 2 worker: %v\n%s", err, out2.String())
	}

	lines := strings.Split(strings.TrimSpace(out2.String()), "\n")
	replayedCount := 0
	callCount := 0
	endedOK := false
	for _, line := range lines {
		var frame struct {
			Seq      int      `json:"seq"`
			Cell     string   `json:"cell"`
			Type     string   `json:"type"`
			Session  string   `json:"session"`
			Status   string   `json:"status"`
			Value    any      `json:"value"`
			Bindings []string `json:"bindings"`
			Open     []string `json:"open"`
		}
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatalf("unmarshal frame %q: %v", line, err)
		}
		if frame.Cell == "c1" || frame.Cell == "c2" {
			t.Fatalf("unexpected frame for replayed cell %q: %s", frame.Cell, line)
		}
		switch frame.Type {
		case "replayed":
			replayedCount++
			if frame.Session != "s-restart" {
				t.Errorf("replayed session = %q, want s-restart", frame.Session)
			}
			if len(frame.Bindings) != 2 || frame.Bindings[0] != "data" || frame.Bindings[1] != "twice" {
				t.Errorf("replayed bindings = %v, want [data twice]", frame.Bindings)
			}
			if len(frame.Open) != 0 {
				t.Errorf("replayed open = %v, want []", frame.Open)
			}
		case "call":
			callCount++
		case "ended":
			if frame.Cell == "c3" && frame.Status == "ok" && frame.Value == float64(17) && frame.Seq == 7 {
				endedOK = true
			}
		}
	}
	if replayedCount != 1 {
		t.Errorf("replayed lines = %d, want 1\n%s", replayedCount, out2.String())
	}
	if callCount != 0 {
		t.Errorf("call lines = %d, want 0\n%s", callCount, out2.String())
	}
	if !endedOK {
		t.Errorf("c3 ended frame with value 17 and seq 7 missing:\n%s", out2.String())
	}
}

// needsBuild marks a test that runs a built program: the fast tier
// (-short) skips it, and the full tier runs it.
func needsBuild(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: runs a built program")
	}
}
