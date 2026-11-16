package irspike

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIROwnedParamsMatchSource is the seeded property over owned
// parameters (GenerateOwnedParam, IR-OWN): the owned body is an IR body,
// an owned call calls it with the copies the value rule decides, and a
// call of the function as a value calls its wrapper, which copies; each
// program prints the same under both lowerings. A failing seed prints the
// Ergo source, both outcomes and its replay command.
//
// It builds Go because an owned argument written in place shows only as a
// caller's Map that changed when the program runs.
func TestIROwnedParamsMatchSource(t *testing.T) {
	src, ir := needsBuild(t)
	first, count := envInt("ERGO_IRSPIKE_SEED", 1), envInt("ERGO_IRSPIKE_SEEDS", 4)
	for seed := first; seed < first+count; seed++ {
		text := GenerateOwnedParam(seed)
		replay := "replay: ERGO_IRSPIKE_SEED=" + itoa(seed) + " ERGO_IRSPIKE_SEEDS=1 go test -run TestIROwnedParamsMatchSource ./internal/experimental/irspike"
		dir := t.TempDir()
		u := loadText(t, dir, text)
		sb, ib, rep := both(t, u, src, ir, dir, BuildOptions{})
		a, b := run(t, sb), run(t, ib)
		if a != b {
			t.Fatalf("the paths differ\nsource: %+v\nir:     %+v\n%s\n%s", a, b, replay, text)
		}
		for _, f := range []string{"putOwned", "grow", "fork", "through", "retOwned", "tailOwned", "paramOwned", "keptOwned"} {
			if !slices.Contains(rep.IR, f) {
				t.Errorf("seed %d: %s has no IR body (IR bodies: %v, fallbacks: %v)\n%s", seed, f, rep.IR, rep.Fallback, text)
			}
		}
	}
}

// TestIROwnedCallsCallOwnedBody checks the fact an owned call promises
// (V5, IR-OWN): grow's rebinding m = put(m, k) hands m over, so its IR
// calls put's owned body, which takes m as it is, never the wrapper that
// copies it on every call (the cost of std cache's Modify). Both calls
// print the same, so only the IR tells them apart. It reads LowerIR's IR
// in process. Mutant ir-own-call-wrapper: an owned call calls the wrapper.
func TestIROwnedCallsCallOwnedBody(t *testing.T) {
	text := GenerateOwnedParam(1)
	files, _, err := lower.LowerIR(loadText(t, t.TempDir(), text))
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
	// calls are each function's callees.
	calls := map[string]map[string]bool{}
	var walk func(fn string, v any)
	walk = func(fn string, v any) {
		switch v := v.(type) {
		case map[string]any:
			if v["k"] == "call" {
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
		calls[fn.Name] = map[string]bool{}
		walk(fn.Name, fn.Body)
	}
	if !calls["grow"]["putOwned"] {
		t.Fatalf("grow's IR does not call put's owned body (its calls: %v)\n%s", calls["grow"], text)
	}
}

// loadText checks the Ergo program text, written to dir.
func loadText(t *testing.T, dir, text string) lower.Unit {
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
