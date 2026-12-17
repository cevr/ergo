package check_test

import (
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/fixtures"
)

// TestTopLevelLawMessages pins the text of the new diagnostics (the fix
// text the S108 gives, the namespace messages and the S001 at the bracket).
func TestTopLevelLawMessages(t *testing.T) {
	for _, tc := range []struct{ src, msg string }{
		{fixtures.LawWrapperProbe, "MoneyLaws has laws and no operations; write it as a top-level law: law AddCommutes(…) { … }"},
		{"law A() { true }\n\nlaw A() { true }\n", "law A is declared twice"},
		{"law A() { true }\n\ntest A {\n\tassert true\n}\n", "test A is named like law A"},
		{"test A {\n\tassert true\n}\n\nlaw A() { true }\n", "law A is named like test A"},
		{"law L[T](x T) { true }\n", "only a rewrite law over functions has type parameters, law L[T](x T) { f(g(x)) } == { x }; state a property at concrete types, or as a member of the protocol's operation type"},
	} {
		_, diags := check.CheckSource(tc.src)
		if len(diags) != 1 || diags[0].Message != tc.msg {
			t.Errorf("%q: want one diagnostic %q, got\n\t%s", tc.src, tc.msg, describe(diags))
		}
	}
	// The S001 stands at the bracket.
	_, diags := check.CheckSource("law L[T](x T) { true }\n")
	if len(diags) != 1 || diags[0].Column != 6 || diags[0].Length != 1 {
		t.Errorf("want the S001 at column 6, length 1, got\n\t%s", describe(diags))
	}
}
