package lower

import (
	"go/token"
	"testing"
)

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
