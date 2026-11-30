package check_test

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
)

// TestInferErrorRowNamesTheCause is INFER-IMPORT-ROW's repro: an error row
// parameter (F of `func one[F](f F) int fails F`) binds only to an error
// type (types.md, Error types 1). A type that no error row or catch arm of
// the caller's package names is no error type there, and the diagnostic
// names that cause, not a bare mismatch. Since ROW-PARAM, writing
// ui.Async[int, Oops] names Oops in Async's slot row, so the ui.Await
// calls are the controls and check clean: the type named by that type
// argument, in a row of the package, or the type arguments written (a row
// argument names the type in a row, Error types 4).
//
// Mutant: inf-row-not-error-unnamed (the bare mismatch message).
func TestInferErrorRowNamesTheCause(t *testing.T) {
	const caught = "\tlet x = ui.Await(a) catch {\n\tcase Oops:\n\t\t-1\n\tcase ui.Pending:\n\t\t-2\n\t}\n\tx\n}\n"
	// No row and no catch arm names Oops: the catch's one arm is `_`. A
	// type argument of Async's slot row names it (ROW-PARAM; Error types
	// 1), so the refusal binds the row parameter itself.
	refused := "type Oops { V int }\n\nfunc one[F](f F) int fails F { 0 }\n\nfunc f() int {\n\tlet x = one(Oops{V: 1}) catch {\n\tcase _:\n\t\t-1\n\t}\n\tx\n}\n"
	_, d := check.CheckSource(refused)
	want := "Oops binds an error row parameter, and no error row or catch arm of this package names Oops, so it is no error type here"
	if len(d) != 1 || !strings.Contains(d[0].Message, want) {
		t.Errorf("want one diagnostic holding %q, got %v", want, d)
	}
	for _, ok := range []string{
		// The catch arm `case Oops` names it (INFER-CATCH; Error types 1).
		"import ui\n\ntype Oops { V int }\n\nfunc f(a ui.Async[int, Oops]) int {\n" + caught,
		"import ui\n\ntype Oops { V int }\n\nfunc g() fails Oops { Oops{V: 1} }\n\nfunc f(a ui.Async[int, Oops]) int {\n" + caught,
		"import ui\n\ntype Oops { V int }\n\nfunc f(a ui.Async[int, Oops]) int {\n" + strings.Replace(caught, "ui.Await(a)", "ui.Await[int, Oops](a)", 1),
		// The type argument of Async's slot row alone names it (ROW-PARAM).
		"import ui\n\ntype Oops { V int }\n\nfunc f(a ui.Async[int, Oops]) int {\n\tlet x = ui.Await(a) catch {\n\tcase _:\n\t\t-1\n\t}\n\tx\n}\n",
	} {
		if _, d := check.CheckSource(ok); len(d) > 0 {
			t.Errorf("want no diagnostic, got %v\n%s", d, ok)
		}
	}
}
