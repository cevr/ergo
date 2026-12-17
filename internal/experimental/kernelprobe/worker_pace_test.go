package kernelprobe_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// TestWorkerCollectsBelowTheHeapFloors: the worker's main chooses its own
// pacing (pace.NewAtEdges, which sets the percent off), so the runtime
// drops both of its heap floors: with no GOGC or GOMEMLIMIT in its environment, cells that keep
// no global, each given one 20 kB result, leave its private memory less
// than 16 MiB (the ballast's size) above its reading at ready. It builds and
// runs the worker because the question is the resident memory of the real
// process under the pace its own main chose, which no in-process check
// reaches.
//
// Mutant it kills (modules/atlas/testdata/mutants.json):
// atlas-kernel-worker-main-keeps-the-heap-floor.
func TestWorkerCollectsBelowTheHeapFloors(t *testing.T) {
	needsBuild(t)
	bin := builtWorker(t)
	w := startWorker(t, bin)
	w.send(openSession)
	if f := w.next(); f.Type != "ready" {
		t.Fatalf("open: got %+v, want ready", f)
	}
	a := w.privateKB()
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
	const cells = 200
	for i := 0; i < cells; i++ {
		id := "c" + strconv.Itoa(i)
		if e := w.cell(id, code, []string{"grep"}, answer); e.Status != "ok" || string(e.Value) != "100" {
			t.Fatalf("cell %s ended %s with %s, want ok with 100", id, e.Status, e.Value)
		}
	}
	b := w.privateKB()
	if b-a >= 16<<10 {
		t.Fatalf("after %d cells that keep no global the worker holds %d kB more than at ready: 16 MiB or more is a heap floor of the runtime still in force (the 64 MiB pacing floor holds 47 MB there, the 16 MiB ballast alone 22 MB, neither 7 MB)", cells, b-a)
	}
	t.Logf("private memory %d kB at ready, %d kB after %d cells (+%d kB)", a, b, cells, b-a)
	w.close()
}
