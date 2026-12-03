package eval

import (
	"strings"
	"testing"
)

// TestTransformDecidesOnlyWhatNoScheduleChanges holds the check-time
// tasks.Transform to its doc (std tasks: "Transform fails with that
// failure", the call that ends first): the results in the order of xs, a
// failure where no schedule gives another (one call at a time: the first
// failing element; one element), and a skip where another schedule could
// end another failing call first (two fail, or calls were stopped or never
// started that might fail). Mutants only it kills
// (testdata/mutants.json): eval-transform-any-failure-decided,
// eval-transform-limit-ignored.
func TestTransformDecidesOnlyWhatNoScheduleChanges(t *testing.T) {
	pkg := checked(t, `import tasks

type Odd { n int }

func half(x int) int fails Odd {
	if x%2 == 1 {
		fail Odd{n: x}
	}
	x / 2
}

func failure(xs []int, limit int) int {
	let ys = tasks.Transform(xs, limit, func(x int) int fails Odd { try half(x) }) catch {
	case Odd as o:
		return o.n
	}
	0 - ys.Len()
}

test InOrder {
	let ys = tasks.Transform([]int{2, 8, 4, 6}, 3, func(x int) int fails Odd { try half(x) }) catch {
	case Odd:
		return
	}
	assert ys.Len() == 4 && ys[0] == 1 && ys[1] == 4 && ys[2] == 2 && ys[3] == 3
}

test OneAtATime {
	assert failure([]int{2, 3, 5, 7}, 1) == 3
}

test OneElement {
	assert failure([]int{5}, 3) == 5
}

test MayFailLater {
	assert failure([]int{2, 4, 5, 6}, 3) == 5
}

test TwoFail {
	assert failure([]int{3, 5}, 2) == 3
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Status{"InOrder": Passed, "OneAtATime": Passed, "OneElement": Passed, "MayFailLater": Skipped, "TwoFail": Skipped}
	for _, res := range rep.Results {
		w, ok := want[res.Name]
		if !ok {
			continue
		}
		delete(want, res.Name)
		if res.Status != w {
			t.Errorf("%s: %s (%s), want %s", res.Name, res.Status, res.Reason, w)
		}
		if w == Skipped && !strings.Contains(res.Reason, "which call ends first") {
			t.Errorf("%s: skipped for %q, want the schedule's choice", res.Name, res.Reason)
		}
	}
	if len(want) > 0 {
		t.Errorf("no result for %v in %+v", want, rep.Results)
	}
}
