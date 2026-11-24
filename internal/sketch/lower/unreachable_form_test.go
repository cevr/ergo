package lower

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/eval"
)

// Compare the two source spellings at the emitted IR boundary. The keyword
// must terminate a value arm, not supply a value or fall through to its peer.
func TestUnreachableFormKeepsPositionedDefect(t *testing.T) {
	const src = `func pick(n int) int {
	let result = match n {
	case 0:
		unreachable "zero: \(n)"
	case _:
		n + 1
	}
	result
}

func main() needs Console {
	Console.Println("\(pick(1))")
}
`
	irOf := func(src string) irFile {
		t.Helper()
		u := factsUnit(t, src)
		u.NoFallback = true
		files, report, err := LowerIR(u)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("IR bodies: %d; fallback: %v", len(report.IR), report.Fallback)
		var ir irFile
		for _, f := range files {
			if f.Path == IRFileName {
				if err := json.Unmarshal(f.Data, &ir); err != nil {
					t.Fatal(err)
				}
				return ir
			}
		}
		t.Fatal("IR is missing")
		return ir
	}
	old := strings.Replace(src, `unreachable "zero: \(n)"`, `Unreachable("zero: \(n)")`, 1)
	got, want := irOf(src), irOf(old)
	if !reflect.DeepEqual(got, want) {
		j, _ := json.Marshal(got)
		k, _ := json.Marshal(want)
		t.Fatalf("IR changes when the compatibility call becomes the keyword:\nnew: %s\nold: %s", j, k)
	}
}

// TestUnreachableFormInExistingFallback checks the same defect with and
// without the statement that currently keeps halt on the text path. The
// evaluator supplies the independently observed reason and site. The IR and
// text checks read the terminating operation, not the bodies' formatting.
func TestUnreachableFormInExistingFallback(t *testing.T) {
	const src = `import slices

func halt() {
	let xs = []int{3}
	let ys = []int{4}
	let zs = slices.AppendAll(xs, ys)
	unreachable "length \(len(zs))"
}

test Halts {
	halt()
}
`
	legacy := strings.Replace(src, `unreachable "length \(len(zs))"`, `Unreachable("length \(len(zs))")`, 1)
	// The first line becomes blank so all three defects have the same site.
	pureIR := strings.NewReplacer(`slices.AppendAll(xs, ys)`, `xs.Append(ys[0])`, `import slices`, ``).Replace(src)
	var oldFallback map[string]int
	for _, tc := range []struct {
		label, src string
		text       bool
	}{
		{"old text", legacy, true},
		{"keyword text", src, true},
		{"keyword IR", pureIR, false},
	} {
		u := factsUnit(t, tc.src)
		rep, err := eval.Run(u.Package, eval.DefaultBudget())
		const where = "main.ergo:7:2"
		if err != nil || len(rep.Results) != 1 || rep.Results[0].Status != eval.Defect ||
			!strings.HasSuffix(rep.Results[0].Reason, ":7:2: length 2") {
			t.Fatalf("%s: evaluator: %+v, %v", tc.label, rep.Results, err)
		}
		u.NoFallback = !tc.text
		files, report, err := LowerIRTests(u)
		if err != nil {
			t.Fatalf("%s: %v", tc.label, err)
		}
		t.Logf("%s: IR bodies: %d; fallback: %v", tc.label, len(report.IR), report.Fallback)
		switch tc.label {
		case "old text":
			oldFallback = report.Fallback
		case "keyword text":
			if !reflect.DeepEqual(report.Fallback, oldFallback) {
				t.Fatalf("fallback changed: old %v, keyword %v", oldFallback, report.Fallback)
			}
		}
		if tc.text && len(report.Fallback) == 0 {
			// Once SL2 reaches IR, exercise the reference directly
			// rather than keeping an unrelated fallback alive.
			files, err = LowerTests(u)
			if err != nil {
				t.Fatalf("%s: %v", tc.label, err)
			}
		}
		found := false
		for _, f := range files {
			text := string(f.Data)
			if tc.text && strings.HasSuffix(f.Path, ".go") {
				for _, line := range strings.Split(text, "\n") {
					found = found || strings.Contains(line, "panic(") &&
						strings.Contains(line, "UnreachableAt(") && strings.Contains(line, where)
				}
			}
			if !tc.text && f.Path == IRFileName {
				var ir irFile
				if err := json.Unmarshal(f.Data, &ir); err != nil {
					t.Fatal(err)
				}
				// The IR node names the panic, the runtime operation, and
				// the same position the evaluator reports.
				for _, fn := range ir.Funcs {
					for _, stmt := range fn.Body {
						found = found || stmt.K == "panic" && stmt.X != nil && stmt.X.Name == "UnreachableAt" &&
							len(stmt.X.Args) == 2 && stmt.X.Args[1].V == where
					}
				}
			}
		}
		if !found {
			t.Fatalf("%s: no terminating operation at %s", tc.label, where)
		}
	}
}
