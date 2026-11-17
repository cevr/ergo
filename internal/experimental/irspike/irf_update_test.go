package irspike

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRFUpdateMatchSource is the seeded property over the update form
// (GenerateIRFUpdate, IR-FORMS IRF-4): with the form on, a same-place
// update stores its fields and a rebinding s = sameK(s, i) calls sameK's
// pointer worker; each program prints what the source lowering prints. A
// failing seed prints the Ergo source, both outcomes and its replay
// command.
//
// It builds Go because a store into the wrong record, or a value read
// after its field was written, shows only as a printed record when the
// program runs.
func TestIRFUpdateMatchSource(t *testing.T) {
	src, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 6)
	for seed := first; seed < first+count; seed++ {
		text := GenerateIRFUpdate(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run TestIRFUpdateMatchSource ./internal/experimental/irspike"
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
		for i := 0; strings.Contains(text, fmt.Sprintf("func same%d(", i)); i++ {
			if !strings.Contains(text, fmt.Sprintf("\ts = same%d(", i)) {
				continue // no rebinding calls it: no worker
			}
			want := fmt.Sprintf("same%dInPlace", i)
			if !strings.Contains(strings.Join(rep.IR, " "), want) {
				t.Fatalf("seed %d: no IR worker %s (IR %v, fallback %v)\n%s\n%s", seed, want, rep.IR, rep.Fallback, replay, text)
			}
		}
	}
}

// TestIRFUpdateTakesTheWorker checks the facts the update form promises,
// which the outputs cannot tell apart: main's rebindings call the
// same-place workers, and each worker's body stores fields, never calling
// the function it stands for (the worker that does is f's own cost). It
// reads LowerIR's IR in process. Mutants: irf-update-call-plain (a
// rebinding calls f), irf-update-worker-calls-f (every worker calls f).
func TestIRFUpdateTakesTheWorker(t *testing.T) {
	text := GenerateIRFUpdate(1)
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
	// kinds are the node kinds of each function's body, and calls the
	// names it calls.
	kinds, calls := map[string]map[string]bool{}, map[string]map[string]bool{}
	var walk func(fn string, v any)
	walk = func(fn string, v any) {
		switch v := v.(type) {
		case map[string]any:
			k := fmt.Sprint(v["k"])
			kinds[fn][k] = true
			if k == "call" || k == "mcall" {
				calls[fn][fmt.Sprint(v["name"])] = true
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
	for _, fn := range ir.Funcs {
		kinds[fn.Name], calls[fn.Name] = map[string]bool{}, map[string]bool{}
		walk(fn.Name, fn.Body)
	}
	workers := 0
	for name := range kinds {
		short := name[strings.LastIndex(name, ".")+1:]
		f, isWorker := strings.CutSuffix(short, "InPlace")
		if !isWorker {
			continue
		}
		workers++
		if calls[name][f] || !kinds[name]["store"] && !kinds[name]["ret"] {
			t.Errorf("the worker %s calls %s or stores nothing (calls %v)\n%s", name, f, calls[name], text)
		}
		if strings.Contains(text, "s = "+f+"(") && !calls["main_1"][short] && !calls["main"][short] {
			t.Errorf("main does not call the worker %s (its calls: %v %v)\n%s", short, calls["main_1"], calls["main"], text)
		}
	}
	if workers == 0 {
		t.Fatalf("no worker in the IR\n%s", text)
	}
}

// irfLoad checks the Ergo program text, written to dir.
func irfLoad(t *testing.T, dir, text string) lower.Unit {
	t.Helper()
	file := filepath.Join(dir, "p.ergo")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	u, err := Load(file)
	if err != nil {
		t.Fatalf("the program does not check: %v\n%s", err, text)
	}
	return u
}
