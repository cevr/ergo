package eval

import (
	"strings"
	"testing"
)

func TestUnreachableEvaluatesReasonOnce(t *testing.T) {
	pkg := checked(t, `import sync

func reason(c sync.Ref[int]) string {
	c.Update(func(n int) int { n + 1 })
	"attempt \(c.Get())"
}

test DefectAtKeyword {
	let count = sync.NewRef(0)
	unreachable reason(count)
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Status != Defect ||
		!strings.HasSuffix(rep.Results[0].Reason, ":10:2: attempt 1") {
		t.Fatalf("want one positioned defect with the first reason: %+v", rep.Results)
	}
}
