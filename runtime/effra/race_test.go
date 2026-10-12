package effra

import (
	"context"
	"errors"
	"testing"
	"time"
)

// raceArms builds a failing winner and a loser whose cleanup blocks on a
// latch. The winner fails only after the loser has acquired its resource, so
// the loser always has cleanup to run when the winner is selected.
func raceArms(acquired, releasing, releaseGate chan struct{}) (winner Effect[int], loser Effect[int]) {
	winner = func(fc *FiberContext) Exit[int] {
		<-acquired
		return Fail[int]("Boom", nil)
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

// TestRaceClassifiesItsOutcomeAtSelection is review 2's m7 probe: a race
// publishes the winner's exit when the winner was selected before any
// external cancellation, even when the parent is cancelled while the loser
// cleans up, and the arm order does not matter (K3, symmetric).
func TestRaceClassifiesItsOutcomeAtSelection(t *testing.T) {
	for _, winnerFirst := range []bool{true, false} {
		name := "winner-left"
		if !winnerFirst {
			name = "winner-right"
		}
		t.Run(name, func(t *testing.T) {
			acquired, releasing, releaseGate := make(chan struct{}), make(chan struct{}), make(chan struct{})
			winner, loser := raceArms(acquired, releasing, releaseGate)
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
			var exit Exit[int]
			select {
			case exit = <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("the race did not complete")
			}
			if exit.Failure == nil || exit.Failure.Tag != "Boom" || exit.Interrupted {
				t.Fatalf("race exit = %+v, want the winner's Boom failure classified at selection", exit)
			}
		})
	}
}

// TestRaceCancelledBeforeSelectionAbandonsBothArms: a parent cancelled before
// either arm completes is an interruption in either arm order.
func TestRaceCancelledBeforeSelectionAbandonsBothArms(t *testing.T) {
	never := func(fc *FiberContext) Exit[int] {
		<-fc.ctx.Done()
		return Interrupt[int](fc.ctx.Err())
	}
	for _, program := range []Effect[int]{Race(never, never)} {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan Exit[int], 1)
		go func() { done <- RunContext(ctx, program) }()
		cancel()
		select {
		case exit := <-done:
			if !exit.Interrupted || !errors.Is(exit.InterruptErr, context.Canceled) {
				t.Fatalf("race exit = %+v, want an interruption", exit)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("the race did not complete")
		}
	}
}
