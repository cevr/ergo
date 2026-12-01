package check_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// genericDefaultSwitch writes the reviewer's round-6 M5 family: k generic
// variants Vj[T], one union U[T] of them, n distinct argument types Ai, and
// a function whose subjects xi have type U[Ai] and whose match has only
// case _. With noSwitch, the function returns without a match (the
// control).
func genericDefaultSwitch(n, k int, noSwitch bool) string {
	var b strings.Builder
	for j := range k {
		fmt.Fprintf(&b, "type V%d[T] {}\n", j)
	}
	b.WriteString("type U[T] = ")
	for j := range k {
		if j > 0 {
			b.WriteString(" | ")
		}
		fmt.Fprintf(&b, "V%d[T]", j)
	}
	b.WriteString("\n")
	for i := range n {
		fmt.Fprintf(&b, "type A%d {}\n", i)
	}
	b.WriteString("func F(")
	subjects := make([]string, n)
	for i := range n {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "x%d U[A%d]", i, i)
		subjects[i] = fmt.Sprintf("x%d", i)
	}
	b.WriteString(") int {\n")
	if !noSwitch {
		b.WriteString("\t" + matchHead(subjects) + "\n\tcase _:\n\t\treturn 0\n\t}\n")
	}
	b.WriteString("\treturn 0\n}\n")
	return check.Decided(b.String())
}

// TestGenericDefaultSwitchLinear: a default-only switch over n subjects of
// distinct instantiations of a k-variant generic union creates no variant
// instance: it reads the origin's union shape, and substitutes a variant
// only when a case or a binding needs it. The generic instances the whole
// check creates equal the no-switch control's, so they grow as n + k, not
// n × k (round-6 M5; D16: nothing before the counters is superlinear).
// Round 6 created n × k variant instances here. Counted, not timed.
func TestGenericDefaultSwitchLinear(t *testing.T) {
	counts := map[int]int{}
	for _, n := range []int{60, 240} {
		with, d := check.InstancesMade(genericDefaultSwitch(n, n, false))
		if len(d) > 0 {
			t.Fatalf("n=k=%d: diagnostics %s", n, describe(d))
		}
		without, d := check.InstancesMade(genericDefaultSwitch(n, n, true))
		if len(d) > 0 {
			t.Fatalf("n=k=%d control: diagnostics %s", n, describe(d))
		}
		ops, _ := check.VariantOps(genericDefaultSwitch(n, n, false))
		ts, us, _ := check.SolverSteps(genericDefaultSwitch(n, n, false))
		t.Logf("n=k=%d: %d instances with the switch, %d without; %d variant operations; steps %v/%v", n, with, without, ops, ts, us)
		if with != without {
			t.Errorf("n=k=%d: the default-only switch created %d instances beyond the control", n, with-without)
		}
		if with > 4*(n+n) || ops != 0 || ts[0] > 8*n || us[0] > 8*n {
			t.Errorf("n=k=%d: %d instances (want at most %d), %d variant operations, steps %v/%v (want at most %d each)", n, with, 4*(n+n), ops, ts, us, 8*n)
		}
		counts[n] = with
	}
	if ratio := float64(counts[240]) / float64(counts[60]); ratio > 4.5 {
		t.Errorf("4x n and k create %.2fx the instances; the check is superlinear", ratio)
	}
}
