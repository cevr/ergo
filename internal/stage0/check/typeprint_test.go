package check_test

import (
	"strings"
	"testing"
)

// TestDiagnosticWritesTypesAsSource: a type in a diagnostic is written as
// its source would write it. A machine's empty F, R and W rows are not
// written (it printed Machine[int, int, int, , , ]), and a taken
// parameter of a function type is written own (both sides of the takes
// refusal printed func(workflow.Claimed), so the message named one type
// twice). The smallest repro of the TestStdMatchBodiesLowerInAnyProgram
// red (explore.Taken, workflow.Work).
func TestDiagnosticWritesTypesAsSource(t *testing.T) {
	const src = `import machines
import workflow

func run(m machines.Machine[int, int, int]) {}

func hold(f func(c own workflow.Claimed)) {}

func keep(c workflow.Claimed) {}

func main() {
	run(1)
	hold(keep)
}
`
	want := map[string]string{
		"11:6": "cannot use int as Machine[int, int, int] in argument",
		"12:7": "cannot use func(workflow.Claimed) as func(own workflow.Claimed)",
	}
	diags := checkOne(t, src)
	for at, text := range want {
		found := false
		for _, d := range diags {
			if strings.HasPrefix(d.String(), at+": ") && strings.Contains(d.Message, text) {
				found = true
			}
		}
		if !found {
			t.Errorf("want at %s a diagnostic containing %q, got:\n%v", at, text, diags)
		}
	}
}
