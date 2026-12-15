package lower

import (
	"go/token"
	"strings"
	"testing"
)

// operandConstSource is the smallest repro of the flag 1e6dc8c48 left set
// across an operand: a float multiply whose right operand is not a
// constant but ends in one, a call whose last argument is a constant
// (math.Pow's 1.0/2.4; std/color/space.ergo toGamma, examples/render), an
// index by a constant and a field of a literal whose last field is a
// constant. None is a Go constant expression, so 1.055 is not one of a
// multiply's two constant operands.
const operandConstSource = `import math

type Pt { A float64, B float64 }

func toGamma(v float64) float64 {
	1.055*math.Pow(v, 1.0/2.4) - 0.055
}

func idx(xs []float64) float64 {
	1.055 * xs[0]
}

func fld(v float64) float64 {
	1.055 * (Pt{A: v, B: 2.0}).B
}

func main() needs Console {
	if toGamma(2.0)+idx([]float64{1.0, 2.0})+fld(1.0) > 0.0 {
		Console.Println("pos")
	}
}
`

// TestGoTextPlantsOnlyAConstant checks in process that the text of a
// float multiply whose right operand is a call, an index or a field stays
// the literal times that operand: none is a constant, so the left operand
// must not be planted as func(v float64) float64 { return v }(1.055), a
// call the Go compiler inlines where the IR build keeps the literal
// (mutant gotext-operand-lastconst-leak).
func TestGoTextPlantsOnlyAConstant(t *testing.T) {
	u := factsUnit(t, operandConstSource)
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
	typecheckGo(t, []*lowered{{name: "operandconst", src: operandConstSource, files: printed}})
	var text strings.Builder
	for _, f := range printed {
		text.Write(f.Data)
	}
	if plant := "func(v float64) float64 { return v }(1.055)"; strings.Contains(text.String(), plant) {
		t.Errorf("the text plants a constant operand whose other operand is not a constant (%q)\n%s", plant, text.String())
	}
	for _, want := range []string{"1.055*math__Pow(", "1.055 * xs[0]", "1.055 * Pt{A: v, B: 2.0}.B"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("the text does not spell the multiply as %s:\n%s", want, text.String())
		}
	}
}

// frameNamedResultsSource is the smallest Ergo source whose IR holds a
// framed function literal with no value: a literal that opens a scope
// (scope.OnExit) is a frame, and the emitter types it with named results
// (ir_closure.go frameSigType: "func(*Env) (_ struct{}, ergoFrameErr
// error)"). std/supervise's spawnMember and board's Serve hold literals of
// this shape, and the Go text view could not resolve the named result
// ("_ struct{}" is not a type).
const frameNamedResultsSource = `import scope

func spawn() {
	let f = func() {
		scope.OnExit() {}
	}
	f()
}

func main() needs Console {
	spawn()
}
`

// TestGoTextFrameLiteralSignature checks in process that IRGoText prints a
// framed function literal whose IR type names its results, and that the
// printed Go type-checks. An Ergo test cannot reach it: the Go text is a
// view the build never compiles, produced by the printer, and a built
// binary would only show it through -go-text (mutant
// go-text-blank-struct-frame-result).
func TestGoTextFrameLiteralSignature(t *testing.T) {
	u := factsUnit(t, frameNamedResultsSource)
	u.NoFallback = true
	files, report, err := LowerIR(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fallback) != 0 {
		t.Fatalf("want every body on the IR, fallback %v", report.Fallback)
	}
	imp, err := goExportImporter(t, token.NewFileSet(), []string{runtimeImport, taskImport})
	if err != nil {
		t.Fatal(err)
	}
	printed, err := IRGoText(files, imp)
	if err != nil {
		t.Fatal(err)
	}
	typecheckGo(t, []*lowered{{name: "framenamedresults", src: frameNamedResultsSource, files: printed}})
}
