//go:build ergoexplore

package v1_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/report"
	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketchfront"
	v1 "ergo.local/prototype/runtime/v1"
)

// TestChildrenConformerAgreesWithModel holds the explorer's conformer
// (explore_conform.go, stepChildrenModel) to models/children itself: on
// seeded runs of the model's actions, the first action the conformer
// does not take is the first line `ergo conform` (explore.Taken, the
// model's Design and its law Safe) does not explain, and a run it takes
// whole conforms. Each run is drawn mostly from the actions the conformer
// takes, so a run reaches deep states, and ends at the first it does not;
// the model judges every run in one evaluation of the package with a
// driver file added. A failing seed prints the run, both answers and
// ERGO_CHILDREN_SEED to replay it.
//
// Mutant it kills that no other test does: conform-go-reenter-closing-stutter (the
// conformer's re-entry of an actor whose entry already closes keeps the
// state), and any rule of stepChildrenModel that drifts from the model's.
func TestChildrenConformerAgreesWithModel(t *testing.T) {
	t.Setenv("ERGO_LAWCACHE", "off")
	seed := int64(1)
	if s := os.Getenv("ERGO_CHILDREN_SEED"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seed = n
	}
	r := rand.New(rand.NewSource(seed))
	const runs = 200
	traces := make([][]v1.ChildrenAction, runs)
	for i := range traces {
		traces[i] = v1.DrawChildrenActions(r, 1+r.Intn(14))
	}
	got := childrenModelVerdicts(t, traces)
	for i, tr := range traces {
		want := v1.ChildrenGoRejects(tr)
		if got[i] != want {
			t.Fatalf("seed %d run %d: models/children first refuses action %d, the conformer action %d (from 0; -1: none)\nrun: %s\nreplay: ERGO_CHILDREN_SEED=%d go test -tags ergoexplore -run TestChildrenConformerAgreesWithModel ./runtime/v1",
				seed, i, got[i], want, childrenJSONL(tr), seed)
		}
	}
}

func childrenJSONL(tr []v1.ChildrenAction) string {
	node := func(n int) string { return `{"_tag":"N` + strconv.Itoa(n) + `"}` }
	var b strings.Builder
	for _, a := range tr {
		switch a.Kind {
		case "Start":
			fmt.Fprintf(&b, `{"signal":"Start","args":{"p":%s,"c":%s}}`+"\n", node(a.P), node(a.C))
		case "Emit":
			fmt.Fprintf(&b, `{"signal":"Emit","args":{"c":%s}}`+"\n", node(a.C))
		default:
			fmt.Fprintf(&b, `{"signal":%q,"args":{"p":%s}}`+"\n", a.Kind, node(a.P))
		}
	}
	return b.String()
}

func childrenModelVerdicts(t *testing.T, traces [][]v1.ChildrenAction) []int {
	src, err := os.ReadFile(filepath.Join("..", "..", "models", "children", "children.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "children")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var sigs []string
	for _, k := range []string{"Start"} {
		for p := range 3 {
			for c := range 3 {
				sigs = append(sigs, fmt.Sprintf("%s{P: N%d, C: N%d}", k, p, c))
			}
		}
	}
	for _, k := range []string{"Emit"} {
		for c := range 3 {
			sigs = append(sigs, fmt.Sprintf("%s{C: N%d}", k, c))
		}
	}
	for _, k := range []string{"Take", "Reenter", "SelfEnd", "StopNext", "EndNode", "Open"} {
		for p := range 3 {
			sigs = append(sigs, fmt.Sprintf("%s{P: N%d}", k, p))
		}
	}
	var texts []string
	for _, tr := range traces {
		texts = append(texts, strconv.Quote(childrenJSONL(tr)))
	}
	driver := `import explore

func ergoChildrenAgree() string {
	let g = explore.Taken(Design{}, []Act{` + strings.Join(sigs, ", ") + `})
	let laws = []explore.Invariant[World]{explore.Invariant[World]{Name: "Safe", Holds: safe}}
	let mut out = ""
	for text in []string{` + strings.Join(texts, ", ") + `} {
		let tr = explore.ReadTrace(text) catch {
		case explore.TraceError:
			return "trace error"
		}
		let line = match explore.Conform(g, tr, explore.Options{Hidden: 0, Stutter: false, Limit: 0}, laws) {
		case explore.Conforms:
			0
		case explore.Mismatch as m:
			m.Line
		case explore.Broken as b:
			b.Line
		case _:
			-1
		}
		out = out + "\(line)\n"
	}
	out
}
`
	for name, text := range map[string]string{"children.ergo": string(src), "zz_agree.ergo": driver} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := sketchfront.CheckDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res := a.Result(a.Text(), report.Target); !res.Checked {
		t.Fatalf("models/children with the driver does not check: %+v", res.Diagnostics)
	}
	b := eval.DefaultBudget()
	b.Steps = 1 << 40
	out, err := eval.RunEntry(a.Root().Package, "ergoChildrenAgree", b, eval.Process{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Incomplete != "" || out.Skipped != "" || out.Status != 0 {
		t.Fatalf("the driver did not finish: %+v", out)
	}
	lines := strings.Fields(out.Stdout)
	if len(lines) != len(traces) {
		t.Fatalf("the driver gave %d verdicts for %d runs: %q", len(lines), len(traces), out.Stdout)
	}
	verdicts := make([]int, len(lines))
	for i, l := range lines {
		n, err := strconv.Atoi(l)
		if err != nil || n < 0 {
			t.Fatalf("run %d: verdict %q", i, l)
		}
		verdicts[i] = n - 1
	}
	return verdicts
}
