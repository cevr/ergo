package kernelprobe_test

import (
	"bytes"
	"encoding/json"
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
	for _, want := range []string{
		`{"seq":7,"cell":"c","type":"output","text":"table: #1\n"}`,
		`{"seq":10,"cell":"b","type":"ended","status":"ok","value":15,"bindings":[],"lost":[]}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the worker's frames lack %s:\n%s", want, text)
		}
	}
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
