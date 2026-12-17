package eval

import (
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestHostLinesFailedEndsTheRun: io.hostLinesFailed, std io's end of a
// Lines read failure in a Seq's body (runtime/v1's IOLinesFailed panics),
// ends the evaluation with a defect carrying its text unchanged; it never
// returns normally. The bug it is the smallest repro of: the evaluator's
// native returned a value, so check-time evaluation ran on past the panic
// a build has. The function is io's own, so the test calls it in io's
// checked package rather than through a user package, where it is
// unexported.
//
// Mutants only it kills (testdata/mutants.json):
// eval-native-io-lines-failed-returns.
func TestHostLinesFailedEndsTheRun(t *testing.T) {
	pkg, err := check.Std.Import("io")
	if err != nil {
		t.Fatalf("check.Std.Import(\"io\"): %v", err)
	}
	var fail *check.Func
	for _, f := range pkg.Funcs {
		if f.Name == "hostLinesFailed" {
			fail = f
		}
	}
	if fail == nil {
		t.Fatal("std io declares no hostLinesFailed")
	}
	in := &interp{budget: DefaultBudget(), root: pkg, files: map[syntax.Decl]*syntax.File{}, initials: map[*check.TypeName]Value{}, host: &host{}}
	if f := in.initialize(pkg); f != nil {
		t.Fatalf("initializers: %s", f.reason)
	}
	fr := in.newFrame(pkg, fail.Decl)
	const text = "io.Stdin.Lines: read /dev/stdin: input/output error"
	v, ab := in.call(fr, nil, fail, nil, []Value{text})
	if ab == nil {
		t.Fatalf("hostLinesFailed(%q) = %v; want a defect", text, v)
	}
	if ab.kind != ctlDefect || ab.msg != text {
		t.Fatalf("hostLinesFailed(%q) ends as kind %d, %q; want the defect %q", text, ab.kind, ab.msg, text)
	}
}
