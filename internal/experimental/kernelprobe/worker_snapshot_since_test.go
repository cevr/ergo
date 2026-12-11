package kernelprobe_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// sinceBinding is one binding of a stored frame, its value as its text.
type sinceBinding struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// sinceStored is a stored frame as a host that asks since reads it.
type sinceStored struct {
	Seq      int            `json:"seq"`
	Type     string         `json:"type"`
	Bindings []sinceBinding `json:"bindings"`
	Omitted  []struct {
		Name string `json:"name"`
	} `json:"omitted"`
	Same []string `json:"same"`
}

// askSnapshot sends a snapshot frame (since, when it is not 0) and returns
// the stored frame that answers it and the line's length in bytes. A frame
// that has not come by the test's deadline kills the worker.
func askSnapshot(t *testing.T, w *liveWorker, since int) (sinceStored, int) {
	t.Helper()
	if since == 0 {
		w.send(`{"type":"snapshot"}`)
	} else {
		w.send(fmt.Sprintf(`{"type":"snapshot","since":%d}`, since))
	}
	stop := testwait.AfterFunc(t, func() { _ = w.cmd.Process.Kill() })
	line, err := w.out.ReadBytes('\n')
	stop()
	if err != nil {
		t.Fatalf("the worker's output ended (or it was killed, hung, waiting for the stored frame): %v", err)
	}
	var st sinceStored
	if err := json.Unmarshal(line, &st); err != nil || st.Type != "stored" {
		t.Fatalf("snapshot since %d: got %.200s, want a stored frame", since, line)
	}
	if st.Same == nil {
		t.Fatalf("snapshot since %d: the stored frame has no same member: %.200s", since, line)
	}
	return st, len(line)
}

// merge is the host's store after it keeps st: the globals of store st names
// in same, then st's bindings.
func merge(store map[string]string, st sinceStored) map[string]string {
	out := map[string]string{}
	for _, name := range st.Same {
		if v, ok := store[name]; ok {
			out[name] = v
		}
	}
	for _, b := range st.Bindings {
		out[b.Name] = string(b.Value)
	}
	return out
}

func bindingNames(st sinceStored) []string {
	var names []string
	for _, b := range st.Bindings {
		names = append(names, b.Name)
	}
	return names
}

// TestWorkerSnapshotSinceSendsOnlyWhatChanged: a host that asks each
// snapshot since the last stored frame it kept is sent only the globals that
// are new or changed, and names the rest same: after 50 cells that each bind
// one new global of over 20 kB, the stored frame is shorter than twice the
// first one; a change in place inside one old global, which keeps its
// text's length, is sent; the merged store equals a whole snapshot, text by
// text; and a worker's first snapshot after a restore is whole, though the
// host asks since its last stored frame. It runs the built worker because
// the real encoder and its digests (luau_c.cpp) are the question; the law
// ASnapshotSinceMergesToTheFullOne runs the scripted VM, which has neither,
// and an Ergo test cannot build and drive the worker binary. Each worker
// runs under the kernel-enforced bound startWorker gives it.
func TestWorkerSnapshotSinceSendsOnlyWhatChanged(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := startWorker(t, bin)
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	// Each row's line is a two-digit number, so the cell below that sets
	// one to -1 keeps the global's text the same length.
	rows := make([]map[string]any, 100)
	for i := range rows {
		rows[i] = map[string]any{"file": fmt.Sprintf("src/file%03d.go", i), "line": 10 + i%90, "text": strings.Repeat("p", 170)}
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
	const cells = 50
	store := map[string]string{}
	since := 0
	first, last, lastLen := 0, sinceStored{}, 0
	for i := 1; i <= cells; i++ {
		id := fmt.Sprintf("c%d", i)
		code := fmt.Sprintf(`rows_%d = tools.grep({ pattern = "p%d", rows = 100 }).rows return #rows_%d`, i, i, i)
		if e := w.cell(id, code, []string{"grep"}, answer); e.Status != "ok" || string(e.Value) != "100" {
			t.Fatalf("cell %s ended %s with %s, want ok with 100", id, e.Status, e.Value)
		}
		st, n := askSnapshot(t, w, since)
		if i == 1 {
			if len(st.Bindings) != 1 || len(st.Same) != 0 {
				t.Fatalf("the first snapshot sent bindings %v and same %v, want rows_1 alone and no same", bindingNames(st), st.Same)
			}
			first = n
		}
		store, since, last, lastLen = merge(store, st), st.Seq, st, n
	}
	if lastLen >= 2*first || len(last.Same) != cells-1 {
		t.Fatalf("the snapshot sent %d bytes for a cell that bound one global of %d bytes: unchanged globals are sent again (same names %d globals, want %d)", lastLen, first, len(last.Same), cells-1)
	}
	if e := w.cell("c-edit", `rows_7[1].line = -1 return 1`, nil, nil); e.Status != "ok" {
		t.Fatalf("the edit cell ended %s with %s, want ok", e.Status, e.Value)
	}
	st, _ := askSnapshot(t, w, since)
	if names := bindingNames(st); len(names) != 1 || names[0] != "rows_7" || len(st.Same) != cells-1 {
		t.Fatalf("after a change in place inside rows_7 the snapshot sent %v and named %d same, want rows_7 alone and %d same: a change that keeps the text's length is missed", names, len(st.Same), cells-1)
	}
	store, since = merge(store, st), st.Seq
	whole, _ := askSnapshot(t, w, 0)
	if len(whole.Bindings) != cells || len(whole.Same) != 0 {
		t.Fatalf("a snapshot without since sent %d bindings and %d same, want %d and none", len(whole.Bindings), len(whole.Same), cells)
	}
	for _, b := range whole.Bindings {
		if store[b.Name] != string(b.Value) {
			t.Fatalf("the merged store's %s is not the whole snapshot's (%d bytes against %d)", b.Name, len(store[b.Name]), len(b.Value))
		}
	}
	if len(store) != cells {
		t.Fatalf("the merged store holds %d globals, want %d", len(store), cells)
	}
	w.close()

	// A second worker restores the merged store, twice before its first
	// cell; each first snapshot after a restore is whole.
	var list []sinceBinding
	for name, v := range store {
		list = append(list, sinceBinding{Name: name, Value: json.RawMessage(v)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	restore, err := json.Marshal(map[string]any{"type": "restore", "bindings": list})
	if err != nil {
		t.Fatal(err)
	}
	r := startWorker(t, bin)
	r.send(openSession)
	if f := r.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	seq := 0
	for round, ask := range []bool{false, true} {
		r.send(string(restore))
		if f := r.next(); f.Type != "restored" || len(f.Names) != cells {
			t.Fatalf("restore %d: got %s naming %d, want restored naming %d", round+1, f.Type, len(f.Names), cells)
		}
		since := 0
		if ask {
			since = seq
		}
		st, _ := askSnapshot(t, r, since)
		if len(st.Bindings) != cells || len(st.Same) != 0 {
			t.Fatalf("the snapshot after restore %d (since %d) sent %d bindings and named %d same, want all %d sent: a restored worker answers by what it answered before the restore", round+1, since, len(st.Bindings), len(st.Same), cells)
		}
		seq = st.Seq
	}
	r.close()
}
