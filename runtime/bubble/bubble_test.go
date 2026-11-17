package bubble

import "testing"

// TestBubbleChoice: a test build runs in a bubble unless ERGO_TEST_CLOCK
// selects the reference "rt", the build explores (its scheduler decides
// every step) or the process is already a go test binary (a bubble would
// nest). The rows are the rule's every input; the end-to-end legs (the
// corpus under both clocks, runtime/v1 TestVirtualClockSeesGoWaits) run in
// a test build, which this go test process is not. Mutants
// bubble-env-ignored, bubble-explore-bubbled and bubble-gotest-bubbled.
func TestBubbleChoice(t *testing.T) {
	for _, c := range []struct {
		exploring, goTest bool
		clock             string
		want              bool
	}{
		{clock: "", want: true},
		{clock: "synctest", want: true},
		{clock: "rt", want: false},
		{exploring: true, want: false},
		{goTest: true, want: false},
	} {
		if got := choose(c.exploring, c.goTest, c.clock); got != c.want {
			t.Errorf("choose(exploring %v, go test %v, %s=%q) = %v, want %v", c.exploring, c.goTest, Env, c.clock, got, c.want)
		}
	}
}
