package lower

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// TestRunnerTextIsIR is DTF4's check: on the IR path a test build's
// runner text (a failed assert's operands, a refuted property's arguments)
// is written by the IR text functions (ir_literal.go, runner mode), the
// same functions literal(v) uses, and the lowered Go text declares no
// per-type ergoLit function of the emitter's (literal.go litFunc). Only the
// harness's own leaf helpers ($LitFloat, $LitComplex, $LitDuration,
// $LitEntries) stay in its text. An array, which the emitter has no text
// for, is shown (types.md, Arrays 7). A body the IR builder keeps as
// source (== on a record) shows its operands through the same functions:
// the emitter's assert calls them too.
//
// Mutant it kills (testdata/mutants.json): dtf-runner-keeps-helper (the
// runner's text still calls the emitter's litFunc).
func TestRunnerTextIsIR(t *testing.T) {
	src := printDecls + `
type Grid [2]int

test Records {
	let p = Point{X: 1, Y: "a"}
	assert p == Point{X: 2, Y: "a"}
}

test Holders {
	let h = Holder{Label: "a", Shape: Empty, At: Point{X: 1, Y: "b"}}
	assert h != h
}

test Arrays {
	let a = [2]int{1, 2}
	assert a == [2]int{1, 3}
	let g = Grid([2]int{1, 2})
	assert g != g
}

test ShowBox(x Box[int]) {
	assert x != x
}

test ShowPair(x Pair, m Map[string, Celsius]) {
	assert len(m) < 0
}
`
	files, report, err := LowerIRTests(factsUnit(t, src))
	if err != nil {
		t.Fatalf("LowerIRTests: %v", err)
	}
	var code strings.Builder
	var ir struct {
		Funcs []struct{ Name string } `json:"funcs"`
	}
	for _, f := range files {
		if f.Path == IRFileName {
			if err := json.Unmarshal(f.Data, &ir); err != nil {
				t.Fatalf("%s: %v", IRFileName, err)
			}
			continue
		}
		code.Write(f.Data)
	}
	inIR := map[string]bool{}
	for _, f := range ir.Funcs {
		inIR[f.Name] = true
	}
	for _, want := range []string{"ergoTextPoint", "ergoTextHolder", "ergoTextShape", "ergoTextBox", "ergoTextArray", "ergoTextGrid", "ergoTextPair", "ergoTextMap"} {
		if !inIR[want] {
			t.Errorf("the IR file has no %s; IR functions %v", want, report.IR)
		}
	}
	harness := map[string]bool{"Float": true, "Complex": true, "Duration": true, "Entries": true}
	for _, m := range regexp.MustCompile(`(?m)^func ergoLit(\w*)\(`).FindAllStringSubmatch(code.String(), -1) {
		if !harness[m[1]] && !strings.HasPrefix(m[1], "eral") {
			t.Errorf("the lowered Go text declares ergoLit%s, the emitter's text function", m[1])
		}
	}
}
