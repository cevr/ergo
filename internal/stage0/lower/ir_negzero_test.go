package lower

import (
	"go/ast"
	"go/token"
	"go/types"
	"runtime"
	"testing"

	"github.com/cevr/ergo/internal/toolchain"
)

const negZeroProbeSource = `func zero(n int) float64 { float64(n - n) }
func one(n int) float64 { float64(n / n) }
func negOne(n int) float64 { -float64(n / n) }
func negZero(n int) float64 { -float64(n - n) }

func negZeroCall() float64 { -zero(2) }
func mulFoldNeg() float64 { zero(2) * -1.0 }
func negSubFold() float64 { -(one(2) - one(2)) }
func subFold() float64 { one(2) - one(2) }
func divUnderflow() float64 { negOne(2) / 1e308 / 1e308 }
func foldNegZeroCall() float64 { negZero(2) }
func negZero32() float32 { -float32(zero(2)) }
func divNegZero() float64 { zero(2) / -2.0 }
func convUnderflow() float32 { float32(negOne(2) / 1e100) }

func main() needs Console {
	let z = zero(2)
	let nz = -zero(2)
	let m = mulFoldNeg()
	let ns = negSubFold()
	let s = subFold()
	let d = divUnderflow()
	let f = foldNegZeroCall()
	let f32 = negZero32()
	let dz = divNegZero()
	let cu = convUnderflow()
	Console.Println("\(1.0 / nz) \(1.0 / (-z)) \(1.0 / (0.0 - z)) \(1.0 / m) \(1.0 / ns) \(1.0 / s) \(1.0 / d) \(1.0 / f) \(float32(1.0) / f32) \(1.0 / dz) \(float32(1.0) / cu)")
}
`

func lowerNegZeroProbeIRText(t *testing.T) *lowered {
	t.Helper()
	defer SetConstFoldBuildGoForTest(toolchain.Version)()
	defer SetConstFoldCompilerGoForTest(toolchain.Version)()
	u := factsUnit(t, negZeroProbeSource)
	files, report, err := LowerIR(u)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Fallback) != 0 {
		t.Fatalf("unexpected fallback: %v", report.Fallback)
	}
	imp, err := goExportImporter(t, token.NewFileSet(), []string{runtimeImport, taskImport})
	if err != nil {
		t.Fatal(err)
	}
	printed, err := IRGoText(files, imp)
	if err != nil {
		t.Fatal(err)
	}
	return &lowered{name: "negzero_probe", src: negZeroProbeSource, files: printed}
}

// TestIRNegZeroNotAConstant checks in process that lowering a float negation
// or signed-zero operation over a folded call on the IR path does not fold
// the result into a Go constant expression whose value is +0.0 (mutants:
// ir-opfold-neg-zero, ir-opfold-mul-neg-zero, ir-opfold-underflow-neg-zero,
// ir-gotext-neg-zero-const, eval-fold-neg-zero).
func TestIRNegZeroNotAConstant(t *testing.T) {
	lo := lowerNegZeroProbeIRText(t)
	infos := map[string]*types.Info{}
	parsed := map[string]*ast.File{}
	failed, err := typecheckFiles(t, []*lowered{lo}, runtime.GOARCH, infos, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if len(failed) != 0 {
		t.Fatalf("go/types failed: %v\n%s", failed, lo.mainGo())
	}
	info := infos[lo.name]
	file := parsed[lo.name]
	wantConst := map[string]bool{
		"negZeroCall":     false,
		"mulFoldNeg":      false,
		"negSubFold":      false,
		"subFold":         true,
		"divUnderflow":    false,
		"foldNegZeroCall": false,
		"negZero32":       false,
		"divNegZero":      false,
		"convUnderflow":   false,
	}
	seen := map[string]bool{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		isConstWant, ok := wantConst[fn.Name.Name]
		if !ok {
			continue
		}
		seen[fn.Name.Name] = true
		var retExpr ast.Expr
		for _, s := range fn.Body.List {
			if r, ok := s.(*ast.ReturnStmt); ok && len(r.Results) == 1 {
				retExpr = r.Results[0]
			}
		}
		if retExpr == nil {
			t.Fatalf("%s: no return expression\n%s", fn.Name.Name, lo.mainGo())
		}
		tv, ok := info.Types[retExpr]
		if !ok {
			t.Fatalf("%s: return expression has no type info", fn.Name.Name)
		}
		isConstGot := tv.Value != nil
		if isConstGot != isConstWant {
			t.Errorf("%s: constant=%v (val=%v), want constant=%v\n%s", fn.Name.Name, isConstGot, tv.Value, isConstWant, lo.mainGo())
		}
	}
	for name := range wantConst {
		if !seen[name] {
			t.Errorf("missing lowered function %s\n%s", name, lo.mainGo())
		}
	}
}

// TestIRNegZeroRunsNegativeInf runs the lowered probe and checks that IEEE
// negative zero is preserved (-Inf for 1/(-zero(2)), 1/(-z), 1/(0.0-z) = +Inf).
//
// It builds Go because the value of a signed zero is only observable by running.
func TestIRNegZeroRunsNegativeInf(t *testing.T) {
	needsBuild(t)
	lo := lowerNegZeroProbeIRText(t)
	exes := buildAll(t, []*lowered{lo}, true)
	stdout, stderr, code := runExe(t, exes[lo.name])
	want := "-Inf -Inf +Inf -Inf -Inf +Inf -Inf -Inf -Inf -Inf -Inf\n"
	if code != 0 || stdout != want {
		t.Fatalf("exit %d, stdout %q, want %q\nstderr:\n%s\nGo:\n%s", code, stdout, want, stderr, lo.mainGo())
	}
}
