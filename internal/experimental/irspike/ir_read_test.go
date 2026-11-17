package irspike

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRReadMatchSource is the seeded property over the read worker
// (GenerateIRRead, REUSE RU9): with the worker on, a call that passes a
// local or a borrow's target to a read-only record parameter passes its
// address; each program prints what the source lowering, which copies,
// prints. A failing seed prints the Ergo source, both outcomes and its
// replay command.
//
// It builds Go because a callee that sees a write made during its call
// shows only as a printed value when the program runs.
func TestIRReadMatchSource(t *testing.T) {
	src, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 6)
	for seed := first; seed < first+count; seed++ {
		text := GenerateIRRead(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run TestIRReadMatchSource ./internal/experimental/irspike"
		dir := t.TempDir()
		u := irfLoad(t, dir, text)
		sb, ib, rep := both(t, u, src, ir, dir, BuildOptions{})
		a, b := run(t, sb), run(t, ib)
		if a != b {
			t.Fatalf("seed %d: the paths differ\nsource: %+v\nir:     %+v\n%s\n%s", seed, a, b, replay, text)
		}
		if !slices.Contains(rep.IR, "main_1") {
			t.Fatalf("seed %d: main has no IR body (fallback %v)\n%s\n%s", seed, rep.Fallback, replay, text)
		}
	}
}

// TestIRReadTakesTheWorker checks the facts the read worker promises,
// which the outputs cannot tell apart: main passes w's address to a read
// worker, a read worker's body reads through its pointer instead of
// calling the function it stands for, a record under the size bound gets
// no worker, and a call whose callee could write the record during the
// call (apply runs h, a closure that writes u) calls the function itself.
// It reads LowerIR's IR in process. Mutants: read-call-off (no call takes
// a worker), read-worker-calls-f (every worker calls f), read-small (the
// size bound ignored), read-unguarded (readSafe admits every call).
func TestIRReadTakesTheWorker(t *testing.T) {
	text := GenerateIRRead(1)
	files, _, err := lower.LowerIR(irfLoad(t, t.TempDir(), text))
	if err != nil {
		t.Fatal(err)
	}
	var ir struct {
		Funcs []struct {
			Name string `json:"name"`
			Body []any  `json:"body"`
		} `json:"funcs"`
	}
	for _, f := range files {
		if f.Path == lower.IRFileName {
			if err := json.Unmarshal(f.Data, &ir); err != nil {
				t.Fatal(err)
			}
		}
	}
	// calls are the names each function calls; addr the names it calls
	// with an address operand (a receiver or an argument).
	calls, addr := map[string]map[string]bool{}, map[string]map[string]bool{}
	isAddr := func(v any) bool {
		m, ok := v.(map[string]any)
		return ok && m["k"] == "addr"
	}
	var walk func(fn string, v any)
	walk = func(fn string, v any) {
		switch v := v.(type) {
		case map[string]any:
			if k := v["k"]; k == "call" || k == "mcall" {
				name := fmt.Sprint(v["name"])
				calls[fn][name] = true
				args, _ := v["args"].([]any)
				if isAddr(v["x"]) || slices.ContainsFunc(args, isAddr) {
					addr[fn][name] = true
				}
			}
			for _, w := range v {
				walk(fn, w)
			}
		case []any:
			for _, w := range v {
				walk(fn, w)
			}
		}
	}
	workers := map[string]string{}
	for _, fn := range ir.Funcs {
		calls[fn.Name], addr[fn.Name] = map[string]bool{}, map[string]bool{}
		walk(fn.Name, fn.Body)
		short := fn.Name[strings.LastIndex(fn.Name, ".")+1:]
		if f, ok := strings.CutSuffix(short, "Read"); ok {
			workers[fn.Name] = f
		}
	}
	if !addr["main_1"]["read0Read"] {
		t.Errorf("main does not pass w's address to read0Read (calls %v)\n%s", calls["main_1"], text)
	}
	for name, f := range workers {
		if f == "small" {
			t.Errorf("S is under the size bound, yet small has the worker %s\n%s", name, text)
		}
		if strings.HasPrefix(f, "read") && calls[name][f] {
			t.Errorf("the worker %s calls %s\n%s", name, f, text)
		}
	}
	if calls["main_1"]["applyRead"] || !calls["main_1"]["apply"] {
		t.Errorf("apply runs h, which writes u, yet main passes u to it by address (calls %v)\n%s", calls["main_1"], text)
	}
	if len(workers) == 0 {
		t.Fatalf("no read worker in the IR\n%s", text)
	}
}
