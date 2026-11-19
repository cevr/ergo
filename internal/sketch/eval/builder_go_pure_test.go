package eval

import "testing"

// TestStdBuilderRunsAtCheckTime: a law over std strings' Builder runs at
// check time. Its writes are the []byte operations AppendString,
// AppendBytes, AppendFrom and Grow, which the evaluator runs as std
// strings' builder natives (collNatives). Before EVAL-GO-PURE every such
// law was skipped with "a Go function (AppendString), even a pure one",
// as were std llm's 32. TestNativesAgreeWithRuntime holds each native to
// runtime/v1; this test holds the operation to its native, which that
// test cannot see, since it reads the natives table directly. It kills
// egp-appendstring-unmapped, egp-appendbytes-unmapped,
// egp-appendfrom-unmapped and egp-grow-unmapped (testdata/mutants.json).
func TestStdBuilderRunsAtCheckTime(t *testing.T) {
	pkg := checked(t, `import strings

law WritesAreTheText(s string, u string) {
	let mut b = strings.NewBuilder()
	b.Grow(len(s))
	b.WriteString(s)
	b.WriteBytes(u.Bytes())
	b.WriteFrom(0, 0)
	b.String() == s + u
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, r := range rep.Results {
		if r.Name != "law WritesAreTheText" {
			continue
		}
		seen++
		if r.Status != Passed {
			t.Errorf("%s: %s (%s), want passed", r.Name, r.Status, r.Reason)
		}
	}
	if seen != 1 {
		t.Errorf("law WritesAreTheText did not report: %+v", rep.Results)
	}
}
