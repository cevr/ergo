package eval

import (
	"strings"
	"testing"
)

func TestUnreachableEvaluatesReasonOnce(t *testing.T) {
	const src = `import sync

func reason(c sync.Ref[int]) string {
	c.Update(func(n int) int { n + 1 })
	"attempt \(c.Get())"
}

test DefectAtKeyword {
	let count = sync.NewRef(0)
	unreachable reason(count)
}
`
	run := func(src string) Result {
		t.Helper()
		rep, err := Run(checked(t, src), DefaultBudget())
		if err != nil {
			t.Fatal(err)
		}
		if len(rep.Results) != 1 || rep.Results[0].Status != Defect ||
			!strings.HasSuffix(rep.Results[0].Reason, ":10:2: attempt 1") {
			t.Fatalf("want one positioned defect with the first reason: %+v", rep.Results)
		}
		return rep.Results[0]
	}
	got := run(src)
	old := run(strings.Replace(src, "unreachable reason(count)", "Unreachable(reason(count))", 1))
	// Preflight visits the old call's callee name, a node the keyword
	// does not have. The total fuel may fall, but must not increase.
	if got.Steps > old.Steps {
		t.Fatalf("keyword charged %d steps; the compatibility call charged %d", got.Steps, old.Steps)
	}
	t.Logf("evaluator steps: keyword %d, compatibility call %d", got.Steps, old.Steps)
}
