package kernelprobe_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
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

// TestWorkerTimersSurviveCellsAndARestart: kernel.after(ms) is a timer due
// at kernel.clock + ms and kernel.promise() a promise the cell settles once;
// both are program data. A timer made in one cell rings in a later one when
// the clock the host drives passes its deadline, with no wait, and awaiting
// it never moves the clock back. A snapshot stores a pending timer and a
// pending or settled promise; a second worker restores them, re-arms the
// timer from its deadline (awaited at clock 1040, the timer of deadline 1120
// rings and leaves kernel.clock at 1120 and os.time() at its second), keeps
// the pending promise pending until the cell resolves it and the settled one
// at its first value. A cell resting on a timer is not computing: with
// computeMs 120 it sleeps 200 ms of the clock and ends ok, while a cell that
// spins is cut at its limit; a cell asleep for an hour ends by name when its
// host cuts it, and the worker exits 0 when its host's input ends.
//
// It runs the built worker because the timers, the park on the host's
// condition variable (Heard), the compute account and the snapshot codec
// are the C++ Luau session's, which no Ergo test reaches; each worker runs
// under the kernel's memory bound (startWorker). The 200 ms the cell sleeps
// is the worker's wait for its timer, an event; the test waits on frames
// only.
func TestWorkerTimersSurviveCellsAndARestart(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	ends := func(w *liveWorker, id, frame, want string) {
		t.Helper()
		f := ended(w, id, frame, "a timer or a promise the cell awaits")
		if f.Status != "ok" || !sameJSON(valuesOf(f), want) {
			t.Fatalf("cell %s ended %s with %s (value %s), want ok with %s", id, f.Status, valuesOf(f), f.Value, want)
		}
	}

	// A timer rings in a later cell when the host's clock passes it.
	w := openWorker(t, bin)
	ends(w, "a", clockEval("a", "early = kernel.after(500) return early:done(), early:remaining(), early.deadline", 2000), "[false,500,2500]")
	ends(w, "b", clockEval("b", "return early:done(), early:remaining(), tools.await(early), kernel.clock", 2600), "[true,0,2500,2600]")
	ends(w, "c", clockEval("c", "local t = kernel.after(10) t:cancel() return t:done(), pcall(tools.await, t)", 0),
		`[true,false,"TimerCancelled: the timer was cancelled before it rang"]`)

	// A snapshot at clock 1000 stores a pending timer and two promises.
	ends(w, "d", clockEval("d", `due = kernel.after(120)
waiting = kernel.promise()
kept = kernel.promise()
return kept:resolve({ a = 1 }), kept:resolve(2), waiting:done(), due:remaining()`, 1000), "[true,false,false,120]")
	st, _ := askSnapshot(t, w, 0)
	var keep []map[string]any
	for _, b := range st.Bindings {
		var v any
		if err := json.Unmarshal(b.Value, &v); err != nil {
			t.Fatal(err)
		}
		keep = append(keep, map[string]any{"name": b.Name, "value": v})
	}
	if len(st.Omitted) != 0 || fmt.Sprint(bindingNames(st)) != "[due early kept waiting]" {
		t.Fatalf("the snapshot stored %v and omitted %v, want due early kept waiting stored", bindingNames(st), st.Omitted)
	}
	w.close()

	// A second worker restores them; the timer is re-armed from its deadline.
	w = openWorker(t, bin)
	restore, _ := json.Marshal(map[string]any{"type": "restore", "bindings": keep})
	w.send(string(restore))
	if r := w.next(); r.Type != "restored" || len(r.Names) != 4 {
		t.Fatalf("restore answered %+v, want 4 bindings restored", r)
	}
	ends(w, "e", clockEval("e", "return due:done(), due:remaining(), waiting:done(), kept:done(), kernel.clock", 1040), "[false,80,false,true,1040]")
	ends(w, "f", clockEval("f", "return tools.await(due), kernel.clock, os.time(), due:done()", 0), "[1120,1120,1,true]")
	ends(w, "g", clockEval("g", `local before = waiting:done()
return before, waiting:resolve(99), tools.await(waiting), tools.await(kept).a, kept:resolve(5), tools.await(kept).a`, 0), "[false,true,99,1,false,1]")

	// Resting on a timer is not compute; spinning is.
	f := ended(w, "rest", limitedEval("rest", "kernel.sleep(200) local n = 0 for i = 1, 200000 do n += 1 end return n, kernel.clock", 120), "a cell that rests past its compute limit")
	if f.Status != "ok" || valuesOf(f) != "[200000,1320]" {
		t.Fatalf("cell rest ended %s with %s (value %s), want ok with [200000,1320]: the time a cell rests on a timer was charged as compute", f.Status, valuesOf(f), f.Value)
	}
	atLimit(t, "spin", ended(w, "spin", limitedEval("spin", "while true do end", 120), "a spinning cell past its limit"))

	// A cell asleep for an hour ends by name when its host cuts it while it
	// sleeps: the cut is sent once the thread that ran the cell's loop rests
	// (a cut queued before the sleep is heard at a safepoint instead). A cell
	// asleep when the host's input ends leaves the worker exiting 0.
	w.close()
	w = openWorker(t, bin)
	call := waitsOnCall(t, w, "nap", "tools.echo({}) local n = 0 for i = 1, 200000000 do n += 1 end kernel.sleep(3600000)")
	w.send(resultOf(call))
	if !testwait.Until(t, func() bool { return restsAfterWork(t, w, 20) }) {
		t.Fatalf("the cell nap never rested on its timer after its loop")
	}
	w.send(`{"type":"cut","cell":"nap","reason":"idle"}`)
	settled(t, w, call)
	cutAnswered(t, w, "nap")
	w.close()
	gone := openWorker(t, bin)
	gone.send(limitedEval("nap", "kernel.sleep(3600000)", 3600000))
	gone.stdin.Close()
	exitsZero(t, gone, "its input ended while a cell slept")
}

// restsAfterWork is whether one of the worker's threads used at least ticks
// clock ticks of CPU and now sleeps (/proc/<pid>/task/<tid>/stat: state,
// then utime and stime): the thread that ran a cell's loop is parked.
func restsAfterWork(t *testing.T, w *liveWorker, ticks int) bool {
	t.Helper()
	tasks, err := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/stat", w.cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range tasks {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		s := string(b)
		fs := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
		if len(fs) < 13 {
			continue
		}
		user, err1 := strconv.Atoi(fs[11])
		sys, err2 := strconv.Atoi(fs[12])
		if err1 == nil && err2 == nil && user+sys >= ticks && fs[0] == "S" {
			return true
		}
	}
	return false
}
