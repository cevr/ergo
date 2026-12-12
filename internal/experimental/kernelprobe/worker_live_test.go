package kernelprobe_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// liveWorker is a worker process that stays alive between frames, so a test
// can read its memory between cells.
type liveWorker struct {
	t     *testing.T
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Reader
	done  bool
	// waiting says which frame next waits for, for the failure of a hung
	// test; next waits for "the next frame" when it is empty.
	waiting string
	hung    atomic.Bool
	// last is the line of the frame next read last.
	last []byte
}

// startWorker starts bin under the bound runBounded computes, with the
// environment of this process less GOGC and GOMEMLIMIT, plus env.
func startWorker(t *testing.T, bin string, env ...string) *liveWorker {
	t.Helper()
	limit, err := boundOf(proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOGC=") || strings.HasPrefix(kv, "GOMEMLIMIT=") {
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	cmd.Env = append(cmd.Env, env...)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Start(cmd, limit); err != nil {
		t.Fatalf("worker: %v", err)
	}
	w := &liveWorker{t: t, cmd: cmd, stdin: stdin, out: bufio.NewReaderSize(stdout, 64<<20)}
	t.Cleanup(func() {
		if !w.done {
			w.stdin.Close()
			_, _ = io.Copy(io.Discard, w.out)
			_ = w.cmd.Wait()
		}
	})
	return w
}

func (w *liveWorker) send(line string) {
	w.t.Helper()
	if _, err := io.WriteString(w.stdin, line+"\n"); err != nil {
		w.t.Fatalf("write to the worker: %v", err)
	}
}

// next is the worker's next frame; the end of its output fails the test.
// A frame that has not come by the test's deadline (testwait) kills the
// worker, so a hung worker fails the test naming the frame it waited for
// rather than running into the test's timeout.
func (w *liveWorker) next() workerFrame {
	w.t.Helper()
	stop := testwait.AfterFunc(w.t, func() {
		w.hung.Store(true)
		_ = w.cmd.Process.Kill()
	})
	line, err := w.out.ReadBytes('\n')
	stop()
	if err != nil {
		if w.hung.Load() {
			waiting := w.waiting
			if waiting == "" {
				waiting = "the next frame"
			}
			w.t.Fatalf("hung: the worker sent no frame by the test's deadline; it was killed waiting for %s", waiting)
		}
		w.t.Fatalf("the worker's output ended: %v", err)
	}
	var f workerFrame
	if err := json.Unmarshal(line, &f); err != nil {
		w.t.Fatalf("a frame is not JSON: %v: %.200s", err, line)
	}
	w.last = line
	return f
}

// cell runs one cell: it sends the eval, answers each call frame with
// answer, and returns the cell's ended frame. An error frame fails the test.
func (w *liveWorker) cell(id, code string, tools []string, answer func(workerFrame) string) workerFrame {
	w.t.Helper()
	w.send(evalFrame(id, code, tools...))
	w.waiting = "the ended frame of cell " + id
	defer func() { w.waiting = "" }()
	for {
		f := w.next()
		switch f.Type {
		case "error":
			w.t.Fatalf("cell %s: the worker refused: %s", id, f.Message)
		case "call":
			w.send(answer(f))
		case "ended":
			if f.Cell == id {
				return f
			}
		}
	}
}

// privateKB is the worker's private memory (Private_Clean + Private_Dirty
// of /proc/<pid>/smaps_rollup), in kB.
func (w *liveWorker) privateKB() int {
	w.t.Helper()
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", w.cmd.Process.Pid))
	if err != nil {
		w.t.Fatal(err)
	}
	kb := 0
	for _, line := range strings.Split(string(b), "\n") {
		fs := strings.Fields(line)
		if len(fs) >= 2 && (fs[0] == "Private_Clean:" || fs[0] == "Private_Dirty:") {
			n, err := strconv.Atoi(fs[1])
			if err != nil {
				w.t.Fatalf("smaps_rollup: %q", line)
			}
			kb += n
		}
	}
	return kb
}

// close sends the close frame, closes stdin and waits for the worker to
// exit with status 0.
func (w *liveWorker) close() {
	w.t.Helper()
	w.send(`{"type":"close"}`)
	w.stdin.Close()
	_, _ = io.Copy(io.Discard, w.out)
	w.done = true
	if err := w.cmd.Wait(); err != nil {
		w.t.Fatalf("the worker did not exit cleanly: %v", err)
	}
}

// TestWorkerKeepsNoHostFrame: the worker keeps nothing of a host frame it
// has answered, so cells that keep no global, each given one large result,
// do not grow its memory by a result a cell. It builds and runs the worker
// because the question is the resident memory of the real process (the Go
// heap, the C++ shim and the Luau VM), which no in-process check reaches.
func TestWorkerKeepsNoHostFrame(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	// GOGC=100, so that the runtime's heap floor does not hide the growth.
	w := startWorker(t, bin, "GOGC=100")
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	rows := make([]string, 100)
	for i := range rows {
		rows[i] = fmt.Sprintf("file%03d.go:%d: %s", i, i, strings.Repeat("p", 190))
	}
	value, err := json.Marshal(map[string]any{"rows": rows})
	if err != nil {
		t.Fatal(err)
	}
	if len(value) < 20000 {
		t.Fatalf("the result is %d bytes, want at least 20000", len(value))
	}
	answer := func(f workerFrame) string {
		var b bytes.Buffer
		b.WriteString(`{"type":"result","call":`)
		id, _ := json.Marshal(f.Call)
		b.Write(id)
		b.WriteString(`,"ok":true,"value":`)
		b.Write(value)
		b.WriteString("}")
		return b.String()
	}
	const code = `local r = tools.grep({ pattern = "p", rows = 100 }) return #r.rows`
	run := func(from, n int) {
		for i := from; i < from+n; i++ {
			id := "c" + strconv.Itoa(i)
			if e := w.cell(id, code, []string{"grep"}, answer); e.Status != "ok" || string(e.Value) != "100" {
				t.Fatalf("cell %s ended %s with %s, want ok with 100", id, e.Status, e.Value)
			}
		}
	}
	run(0, 200)
	a := w.privateKB()
	const cells = 400
	run(200, cells)
	b := w.privateKB()
	if b-a >= cells*20 {
		t.Fatalf("after %d cells that keep no global, each given one %d-byte result, private memory grew %d kB (%.1f kB a cell): the worker keeps at least one result's bytes per cell (an answered host frame is held: State.History, or a settled result in the VM)", cells, len(value), b-a, float64(b-a)/cells)
	}
	t.Logf("private memory %d kB after 200 cells, %d kB after %d more (%.1f kB a cell)", a, b, cells, float64(b-a)/cells)
	w.close()
}
