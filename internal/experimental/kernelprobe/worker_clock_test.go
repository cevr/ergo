package kernelprobe_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// clockEval is an eval frame whose host clock is ms (none when ms is 0).
func clockEval(cell, code string, ms int64) string {
	f := map[string]any{"type": "eval", "cell": cell, "code": code, "tools": []any{}}
	if ms > 0 {
		f["clock"] = ms
	}
	b, _ := json.Marshal(f)
	return string(b)
}

// TestWorkerCellReadsItsEvalsClock: a cell reads the clock its eval gave
// as kernel.clock, and os.time() its whole seconds; an eval without a
// clock keeps the one the session had; os has nothing else, and os.time
// with an argument is refused with the words that say why. A second worker
// fed the same frames writes the same frames, line for line (W21: what a
// cell observes comes from the frames alone). It runs the built worker
// because the kernel table and os are the real Luau VM's session globals,
// which no Ergo test reaches (the Ergo law AnEvalCarriesItsClock covers the
// frame's reading); each worker runs under the kernel's memory bound
// (startWorker, session).
func TestWorkerCellReadsItsEvalsClock(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	const now = "return kernel.clock, os.time()"
	open := strings.Replace(openSession, `"clock":0`, `"clock":1765000000000`, 1)
	if open == openSession {
		t.Fatal("the open frame names no clock to replace")
	}
	cells := []struct{ id, frame, want, why string }{
		{"a", clockEval("a", now, 0), "[1765000000000,1765000000]", "a cell of an eval without a clock does not read the open's"},
		{"b", clockEval("b", now, 1765000090500), "[1765000090500,1765000090]", "a cell does not read the clock its eval gave"},
		{"c", clockEval("c", now, 0), "[1765000090500,1765000090]", "an eval without a clock does not keep the last one given"},
		{"d", clockEval("d", "return os.clock, os.date", 0), "[null,null]", "os has more than time"},
	}
	refusal := clockEval("e", "return pcall(os.time, {})", 0)
	w := startWorker(t, bin)
	w.send(open)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	frames := []string{open}
	for _, c := range cells {
		frames = append(frames, c.frame)
		f := ended(w, c.id, c.frame, c.why)
		if f.Status != "ok" || valuesOf(f) != c.want {
			t.Fatalf("cell %s ended %s with %s, want %s: %s", c.id, f.Status, valuesOf(f), c.want, c.why)
		}
	}
	frames = append(frames, refusal)
	e := ended(w, "e", refusal, "os.time with an argument")
	var refused bool
	var words string
	if e.Status != "ok" || len(e.Values) != 2 || json.Unmarshal(e.Values[0], &refused) != nil || json.Unmarshal(e.Values[1], &words) != nil || refused || !strings.Contains(words, "os.time takes no argument here: the time is kernel.clock, given by the host") {
		t.Fatalf("cell e ended %s with %s, want false and the refusal's words", e.Status, valuesOf(e))
	}
	w.close()

	first, _ := json.Marshal(session(t, bin, frames...))
	second, _ := json.Marshal(session(t, bin, frames...))
	if string(first) != string(second) {
		t.Fatalf("two workers fed the same frames wrote different frames:\n%s\n%s", first, second)
	}
}
