package lower

import (
	"go/token"
	"strings"
	"testing"
)

// callConstSource is the smallest repro of the flag 1e6dc8c48 left set
// across a call: a float multiply whose right operand is a call whose
// last argument is a constant (math.Pow's 1.0/2.4). A call is never a Go
// constant expression, so 1.055 is not one of the multiply's constant
// operands (std/color/space.ergo toGamma, examples/render).
const callConstSource = `import math

func toGamma(v float64) float64 {
	1.055*math.Pow(v, 1.0/2.4) - 0.055
}

func main() needs Console {
	if toGamma(2.0) > 0.0 {
		Console.Println("pos")
	}
}
`

// TestGoTextCallIsNotAConstant checks in process that the text of a float
// multiply whose right operand is a call stays a literal times the call:
// a call is not a constant, so the left operand must not be planted as
// func(v float64) float64 { return v }(1.055), a call the Go compiler
// inlines (the IR build keeps the literal; mutant
// gotext-call-lastconst-leak).
func TestGoTextCallIsNotAConstant(t *testing.T) {
	u := factsUnit(t, callConstSource)
	u.NoFallback = true
	files, report, err := LowerIR(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fallback) != 0 {
		t.Fatalf("want every body on the IR, fallback %v", report.Fallback)
	}
	imp, err := goExportImporter(t, token.NewFileSet(), []string{runtimeImport, taskImport, "math"})
	if err != nil {
		t.Fatal(err)
	}
	printed, err := IRGoText(files, imp)
	if err != nil {
		t.Fatal(err)
	}
	typecheckGo(t, []*lowered{{name: "callconst", src: callConstSource, files: printed}})
	var text strings.Builder
	for _, f := range printed {
		text.Write(f.Data)
	}
	if plant := "func(v float64) float64 { return v }(1.055)"; strings.Contains(text.String(), plant) {
		t.Fatalf("the text plants a call's constant operand: a call is not a constant (%q)\n%s", plant, text.String())
	}
	if want := "1.055*math__Pow("; !strings.Contains(text.String(), want) {
		t.Fatalf("the text does not spell the multiply as %s:\n%s", want, text.String())
	}
}
