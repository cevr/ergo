package effra

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// raceArms builds a winner and a loser whose cleanup blocks on a latch. The
// winner completes (with outcome) only after the loser has acquired its
// resource, so the loser always has cleanup to run when the winner is
// selected.
func raceArms(acquired, releasing, releaseGate chan struct{}, outcome Exit[int]) (winner Effect[int], loser Effect[int]) {
	winner = func(fc *FiberContext) Exit[int] {
		<-acquired
		return outcome
	}
	loser = func(fc *FiberContext) Exit[int] {
		resource := Invoke(fc, AcquireRelease("held", func(context.Context) (int, error) {
			close(acquired)
			return 1, nil
		}, func(int, context.Context) error {
			close(releasing)
			<-releaseGate
			return nil
		}))
		if resource.IsFailure() {
			return Propagate[int](resource)
		}
		<-fc.ctx.Done()
		return Interrupt[int](fc.ctx.Err())
	}
	return winner, loser
}

// raceCancelledDuringCleanup runs a race whose winner completes with outcome,
// cancels the parent while the loser cleans up, checks that the race does not
// publish before the cleanup (K2), and returns the observed exit.
func raceCancelledDuringCleanup(t *testing.T, winnerFirst bool, outcome Exit[int]) Exit[int] {
	t.Helper()
	acquired, releasing, releaseGate := make(chan struct{}), make(chan struct{}), make(chan struct{})
	winner, loser := raceArms(acquired, releasing, releaseGate, outcome)
	program := Race(winner, loser)
	if !winnerFirst {
		program = Race(loser, winner)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan Exit[int], 1)
	go func() { done <- RunContext(ctx, program) }()
	select {
	case <-releasing:
	case <-time.After(3 * time.Second):
		t.Fatal("the loser's cleanup never started")
	}
	// The winner has been selected; the parent is cancelled during the
	// loser's cleanup, then the cleanup is let through.
	cancel()
	// K2: the race publishes only after the loser's cleanup.
	select {
	case exit := <-done:
		t.Fatalf("race completed before the loser's cleanup: %+v", exit)
	case <-time.After(20 * time.Millisecond):
	}
	close(releaseGate)
	select {
	case exit := <-done:
		return exit
	case <-time.After(3 * time.Second):
		t.Fatal("the race did not complete")
	}
	return Exit[int]{}
}

func armOrders() []struct {
	name        string
	winnerFirst bool
} {
	return []struct {
		name        string
		winnerFirst bool
	}{{"winner-left", true}, {"winner-right", false}}
}

// TestRaceClassifiesItsOutcomeAtSelection is review 2's m7 probe: a race
// publishes a failing winner's exit when the winner was selected before any
// external cancellation, even when the parent is cancelled while the loser
// cleans up, and the arm order does not matter (K3, K4).
func TestRaceClassifiesItsOutcomeAtSelection(t *testing.T) {
	for _, order := range armOrders() {
		t.Run(order.name, func(t *testing.T) {
			exit := raceCancelledDuringCleanup(t, order.winnerFirst, Fail[int]("Boom", nil))
			if exit.Failure == nil || exit.Failure.Tag != "Boom" || exit.Interrupted {
				t.Fatalf("race exit = %+v, want the winner's Boom failure classified at selection", exit)
			}
		})
	}
}

// TestRaceSuccessfulWinnerOfACancelledParentIsObservedAsInterruption is
// review 3's Minor 4: the race classifies a successful winner at selection
// too, but the fiber boundary (Invoke, effect.go: a success followed by a
// cancelled checkpoint becomes Interrupt) turns it into an interruption when
// the parent was cancelled during the loser's cleanup. So K4 freezes failure
// classification and symmetry; a successful winner of a cancelled parent is
// observed as interruption, in both arm orders.
func TestRaceSuccessfulWinnerOfACancelledParentIsObservedAsInterruption(t *testing.T) {
	for _, order := range armOrders() {
		t.Run(order.name, func(t *testing.T) {
			exit := raceCancelledDuringCleanup(t, order.winnerFirst, Succeed(7))
			if !exit.Interrupted || exit.Failure != nil || exit.Defect != nil {
				t.Fatalf("race exit = %+v, want an interruption", exit)
			}
		})
	}
}

// TestRaceCancelledBeforeSelectionAbandonsBothArms: a parent cancelled after
// both arms have started and before either completes is an interruption in
// either arm order, whether the arms would never complete or would complete
// with a success or a failure after the cancellation (review 3, Minor 6).
// Review 4, Minor 1: the race is entered and both arms are running before
// the cancellation (an ordering point, not a pre-cancelled context, which
// Invoke's first checkpoint refuses before the program runs). The test
// counts race entries, arm starts and arm completions, and checks that the
// race publishes only after every arm has finished (K2).
func TestRaceCancelledBeforeSelectionAbandonsBothArms(t *testing.T) {
	type counters struct {
		raceEntered, armsStarted, armsFinished atomic.Int32
		started                                chan struct{}
	}
	never := func(c *counters) Effect[int] {
		return func(fc *FiberContext) Exit[int] {
			defer c.armsFinished.Add(1)
			c.armsStarted.Add(1)
			c.started <- struct{}{}
			<-fc.ctx.Done()
			return Interrupt[int](fc.ctx.Err())
		}
	}
	// gated arms ignore cancellation and complete only when the gate opens,
	// which happens after the parent is cancelled.
	gated := func(c *counters, gate chan struct{}, outcome Exit[int]) Effect[int] {
		return func(fc *FiberContext) Exit[int] {
			defer c.armsFinished.Add(1)
			c.armsStarted.Add(1)
			c.started <- struct{}{}
			<-gate
			return outcome
		}
	}
	cases := []struct {
		name  string
		gated bool
		build func(c *counters, gate chan struct{}) (Effect[int], Effect[int])
	}{
		{"never-never", false, func(c *counters, _ chan struct{}) (Effect[int], Effect[int]) { return never(c), never(c) }},
		{"success-never", true, func(c *counters, g chan struct{}) (Effect[int], Effect[int]) {
			return gated(c, g, Succeed(1)), never(c)
		}},
		{"never-success", true, func(c *counters, g chan struct{}) (Effect[int], Effect[int]) {
			return never(c), gated(c, g, Succeed(1))
		}},
		{"failure-never", true, func(c *counters, g chan struct{}) (Effect[int], Effect[int]) {
			return gated(c, g, Fail[int]("Boom", nil)), never(c)
		}},
		{"never-failure", true, func(c *counters, g chan struct{}) (Effect[int], Effect[int]) {
			return never(c), gated(c, g, Fail[int]("Boom", nil))
		}},
		{"success-failure", true, func(c *counters, g chan struct{}) (Effect[int], Effect[int]) {
			return gated(c, g, Succeed(1)), gated(c, g, Fail[int]("Boom", nil))
		}},
		{"failure-success", true, func(c *counters, g chan struct{}) (Effect[int], Effect[int]) {
			return gated(c, g, Fail[int]("Boom", nil)), gated(c, g, Succeed(1))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &counters{started: make(chan struct{}, 2)}
			gate := make(chan struct{})
			left, right := tc.build(c, gate)
			program := func(fc *FiberContext) Exit[int] {
				c.raceEntered.Add(1)
				return Race(left, right)(fc)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan Exit[int], 1)
			go func() { done <- RunContext(ctx, program) }()
			for i := 0; i < 2; i++ {
				select {
				case <-c.started:
				case <-time.After(3 * time.Second):
					t.Fatalf("arm %d never started", i+1)
				}
			}
			// Ordering point: the race is entered and both arms run.
			if c.raceEntered.Load() != 1 || c.armsStarted.Load() != 2 || c.armsFinished.Load() != 0 {
				t.Fatalf("before cancellation: race entered %d, arms started %d, finished %d; want 1, 2, 0",
					c.raceEntered.Load(), c.armsStarted.Load(), c.armsFinished.Load())
			}
			cancel()
			if tc.gated {
				// K2: a gated arm ignores cancellation, so the race cannot
				// publish before it finishes.
				select {
				case exit := <-done:
					t.Fatalf("race completed before its gated arm finished: %+v", exit)
				case <-time.After(20 * time.Millisecond):
				}
			}
			close(gate)
			select {
			case exit := <-done:
				if !exit.Interrupted || !errors.Is(exit.InterruptErr, context.Canceled) || exit.Failure != nil {
					t.Fatalf("race exit = %+v, want an interruption", exit)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("the race did not complete")
			}
			if c.raceEntered.Load() != 1 || c.armsStarted.Load() != 2 || c.armsFinished.Load() != 2 {
				t.Fatalf("after the race: race entered %d, arms started %d, finished %d; want 1, 2, 2",
					c.raceEntered.Load(), c.armsStarted.Load(), c.armsFinished.Load())
			}
			t.Logf("race entered %d, arms started %d, arms finished %d", c.raceEntered.Load(), c.armsStarted.Load(), c.armsFinished.Load())
		})
	}
}
