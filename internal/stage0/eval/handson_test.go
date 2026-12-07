package eval

import "testing"

// TestHandsOnStopsAtFirstUndecided is the growth guard for Budget.HandsOn:
// on a two-law program whose first law exhausts its budget, HandsOn stops
// after that law (the second is NotRun) instead of spending another budget on
// the second law. Mutant: handson-stop-missing.
func TestHandsOnStopsAtFirstUndecided(t *testing.T) {
	pkg := checked(t, `law First(n int) {
	let mut i = 0
	for i >= 0 {
		i = i + 1
	}
	i >= 0
}

law Second(n int) {
	let mut i = 0
	for i >= 0 {
		i = i + 1
	}
	i >= 0
}
`)
	b := Budget{Steps: 5_000, Depth: 8, HandsOn: true}
	rep, err := Run(pkg, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 2 || rep.Results[0].Status != Incomplete || rep.Results[1].Status != NotRun {
		t.Fatalf("results %+v, want [Incomplete, NotRun]", rep.Results)
	}
	if rep.Steps > b.Steps+100 {
		t.Fatalf("HandsOn spent %d steps across two laws, want <= %d (stopped after first undecided)", rep.Steps, b.Steps+100)
	}
}

// twoCaseBody runs work only on the false branch of a two-case listed bool
// test, so one case exceeds a 3/4-case step budget while both cases fit in
// the two-case pool (2 * budget).
const twoCaseSrc = `func spin(n int) int {
	let mut s = 0
	for i in 0..n {
		s = s + i % 3
	}
	s
}

test TwoCases(x bool) {
	if !x {
		assert spin(800) >= 0
	} else {
		assert true
	}
}
`

// TestHandsOnCapsEachCase guards that Budget.HandsOn caps each case of a
// multi-case obligation at one case's share (Budget.Steps).
// Mutant: handson-cap-missing.
func TestHandsOnCapsEachCase(t *testing.T) {
	one := checked(t, `func spin(n int) int {
	let mut s = 0
	for i in 0..n {
		s = s + i % 3
	}
	s
}

test OneCase {
	assert spin(800) >= 0
}
`)
	baseRep, err := Run(one, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	caseSteps := baseRep.Results[0].Steps
	pkg := checked(t, twoCaseSrc)
	b := Budget{Steps: caseSteps * 3 / 4, Depth: 8, HandsOn: true}
	rep, err := Run(pkg, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Status != Incomplete {
		t.Fatalf("results %+v, want Incomplete under per-case cap (caseSteps=%d, limit=%d)", rep.Results, caseSteps, b.Steps)
	}
	if rep.Steps > b.Steps+100 {
		t.Fatalf("spent %d steps under per-case cap %d", rep.Steps, b.Steps)
	}
}

// TestCapAppliesOnlyUnderHandsOn guards that the per-case cap does not apply
// when Budget.HandsOn is false (such as ergo check's envelope): a multi-case
// obligation whose one heavy case exceeds Budget.Steps still passes inside the
// p.Count * Budget.Steps pool. Mutant: handson-cap-applies-without-tier.
func TestCapAppliesOnlyUnderHandsOn(t *testing.T) {
	one := checked(t, `func spin(n int) int {
	let mut s = 0
	for i in 0..n {
		s = s + i % 3
	}
	s
}

test OneCase {
	assert spin(800) >= 0
}
`)
	baseRep, err := Run(one, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	caseSteps := baseRep.Results[0].Steps
	pkg := checked(t, twoCaseSrc)
	b := Budget{Steps: caseSteps * 3 / 4, Depth: 8, HandsOn: false}
	rep, err := Run(pkg, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Status != Passed {
		t.Fatalf("results %+v, want Passed without HandsOn (caseSteps=%d, limit=%d)", rep.Results, caseSteps, b.Steps)
	}
}

// TestHandsOnSkipsMapDescendingWhenUndecided guards that Budget.HandsOn skips
// the Map-descending rerun once the ascending pass already ended undecided.
// Mutant: handson-undecided-reruns-map-descending.
func TestHandsOnSkipsMapDescendingWhenUndecided(t *testing.T) {
	pkg := checked(t, `test UsesMap {
	let mut s = 0
	let m = Map[int, int]{1: 10, 2: 20}
	for k, _ in m {
		s = s + k
	}
	assert s == 3
}

law NeverEnds(n int) {
	let mut i = 0
	for i >= 0 {
		i = i + 1
	}
	i >= 0
}
`)
	b := Budget{Steps: 5_000, Depth: 8, HandsOn: true}
	rep, err := Run(pkg, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 2 || rep.Results[0].Status != Passed || rep.Results[1].Status != Incomplete {
		t.Fatalf("results %+v, want [Passed, Incomplete]", rep.Results)
	}
	wantMax := rep.Results[0].Steps + rep.Results[1].Steps
	if rep.Steps > wantMax {
		t.Fatalf("HandsOn ran descending pass despite undecided obligation: total steps %d > ascending %d", rep.Steps, wantMax)
	}
}

// TestRunCountsDescendingMapPassSteps guards that eval.Run adds the
// Map-descending pass's steps to Report.Steps so eval_steps reflects both
// passes. Mutant: eval-run-drops-descending-steps.
func TestRunCountsDescendingMapPassSteps(t *testing.T) {
	pkg := checked(t, `test MapPass {
	let mut s = 0
	let m = Map[int, int]{1: 10, 2: 20}
	for k, _ in m {
		s = s + k
	}
	assert s == 3
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 || rep.Results[0].Status != Passed {
		t.Fatalf("results %+v, want [Passed]", rep.Results)
	}
	if rep.Steps < 2*rep.Results[0].Steps {
		t.Fatalf("Report.Steps = %d < 2 * %d (ascending pass only): descending pass steps dropped", rep.Steps, rep.Results[0].Steps)
	}
}
