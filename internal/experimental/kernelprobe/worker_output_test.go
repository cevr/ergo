package kernelprobe_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cevr/ergo/internal/testwait"
)

// outputFrame is a frame of a cell's output as the worker wrote it: its
// text, the bytes the worker says it dropped before it (nil: no member), and
// the raw line.
type outputFrame struct {
	Text    string
	Omitted *int
	Raw     string
}

// boundedEval is an eval frame whose limits let the host show chars
// characters of the cell's output.
func boundedEval(cell, code string, chars int) string {
	b, _ := json.Marshal(map[string]any{"type": "eval", "cell": cell, "code": code, "tools": []any{},
		"limits": map[string]int{"outputChars": chars}})
	return string(b)
}

// outputOf sends the eval of cell id and returns its output frames, in
// order, and its ended frame; an error or a call frame fails the test.
func outputOf(w *liveWorker, id, frame string) ([]outputFrame, workerFrame) {
	w.t.Helper()
	w.send(frame)
	w.waiting = "the ended frame of cell " + id
	defer func() { w.waiting = "" }()
	var out []outputFrame
	for {
		line := w.nextLine()
		var o struct {
			Type    string `json:"type"`
			Cell    string `json:"cell"`
			Text    string `json:"text"`
			Omitted *int   `json:"omitted"`
		}
		if err := json.Unmarshal(line, &o); err != nil {
			w.t.Fatalf("a frame is not JSON: %v: %.200s", err, line)
		}
		// An output frame's omitted is a number; workerFrame reads a
		// snapshot's, so it reads every other frame.
		var f workerFrame
		if o.Type != "output" {
			if err := json.Unmarshal(line, &f); err != nil {
				w.t.Fatalf("a frame is not JSON: %v: %.200s", err, line)
			}
		}
		switch o.Type {
		case "error":
			w.t.Fatalf("cell %s: the worker refused: %s", id, f.Message)
		case "call":
			w.t.Fatalf("cell %s made a call: %s", id, f.Name)
		case "output":
			if o.Cell == id {
				out = append(out, outputFrame{Text: o.Text, Omitted: o.Omitted, Raw: string(line)})
			}
		case "ended":
			if f.Cell == id {
				return out, f
			}
		}
	}
}

// nextLine is the worker's next line, waited for as next waits for a frame:
// a hung worker is killed at the test's deadline and named.
func (w *liveWorker) nextLine() []byte {
	w.t.Helper()
	stop := testwait.AfterFunc(w.t, func() {
		w.hung.Store(true)
		_ = w.cmd.Process.Kill()
	})
	line, err := w.out.ReadBytes('\n')
	stop()
	if err != nil {
		if w.hung.Load() {
			w.t.Fatalf("hung: the worker sent no frame by the test's deadline; it was killed waiting for %s", w.waiting)
		}
		w.t.Fatalf("the worker's output ended: %v", err)
	}
	return line
}

// bytesOf is the bytes of the frames' texts and the omitted they name.
func bytesOf(fs []outputFrame) (sent, omitted, marked int) {
	for _, f := range fs {
		sent += len(f.Text)
		if f.Omitted != nil {
			omitted += *f.Omitted
			marked++
		}
	}
	return sent, omitted, marked
}

// TestWorkerCellOutputKeepsHeadAndTail: a cell under limits.outputChars N
// sends the head and the tail of what it prints, each at most 4N bytes, and
// one output frame, the tail's first, says how many bytes it dropped
// between; a cell under its bound sends its output as before, with no
// omitted member; a cut never splits a character; and a cell that fails
// still sends its tail before it ends. It runs the built worker because
// print and its buffer are the real Luau VM's (luau_c.cpp), which no Ergo
// test reaches: the worker's Ergo tests drive the Scripted VM, which never
// drops. The worker runs under the kernel-enforced bound startWorker sets.
func TestWorkerCellOutputKeepsHeadAndTail(t *testing.T) {
	needsBuild(t)
	w := openWorker(t, builtWorker(t))
	defer w.close()

	printed := 0
	for i := 1; i <= 100000; i++ {
		printed += len("line " + strconv.Itoa(i) + "\n")
	}
	const loop = `for i = 1, 100000 do print("line " .. i) end`

	// (a) A cell that prints past its bound.
	fs, end := outputOf(w, "a", boundedEval("a", loop+" return 1", 100))
	endsOk(t, "a", end, "1")
	sent, omitted, marked := bytesOf(fs)
	if sent > 2*400+2*12 {
		t.Fatalf("a cell under limits.outputChars 100 sent %d bytes of output: the worker keeps and sends everything a cell prints", sent)
	}
	if len(fs) == 0 || fs[0].Text != "line 1\n" || !strings.HasSuffix(fs[len(fs)-1].Text, "line 100000\n") {
		t.Fatalf("a cell under limits.outputChars 100 sent %d frames, not its first line first and its last line last", len(fs))
	}
	if marked != 1 || sent+omitted != printed {
		t.Fatalf("a cell under limits.outputChars 100 sent %d bytes and %d frames saying omitted (%d bytes), of %d printed: the worker drops output it does not count", sent, marked, omitted, printed)
	}

	// (b) A cell under its bound sends what it printed, as before.
	fs, end = outputOf(w, "b", boundedEval("b", `print("a") print("b") return 2`, 65536))
	endsOk(t, "b", end, "2")
	if len(fs) != 2 || fs[0].Text != "a\n" || fs[1].Text != "b\n" || strings.Contains(fs[0].Raw+fs[1].Raw, "omitted") {
		t.Fatalf("a cell under its output bound sent %+v, want the frames a\\n and b\\n with no omitted member", fs)
	}

	// (c) What the worker keeps of multi-byte text is whole characters.
	fs, end = outputOf(w, "c", boundedEval("c", `for i = 1, 5000 do print(string.rep("\u{e9}", 40)) end return 3`, 100))
	endsOk(t, "c", end, "3")
	for _, f := range fs {
		if !utf8.ValidString(f.Text) {
			t.Fatalf("a bounded cell sent an output text that is not UTF-8: %q", f.Text)
		}
	}

	// (d) A cell that fails after printing past its bound sends its tail
	// before it ends.
	fs, end = outputOf(w, "d", boundedEval("d", loop+` error("boom")`, 100))
	if end.Status != "error" {
		t.Fatalf("cell d ended %s, want an error", end.Status)
	}
	if _, _, marked := bytesOf(fs); marked != 1 || len(fs) == 0 || !strings.HasSuffix(fs[len(fs)-1].Text, "line 100000\n") {
		t.Fatalf("a cell that failed under limits.outputChars 100 sent %d frames, %d saying omitted, before it ended: its tail did not leave", len(fs), marked)
	}
}
