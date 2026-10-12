// Package effra implements the managed execution boundary used by generated Go.
package effra

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Unit = struct{}
type Failure struct {
	Tag     string
	Payload any
}

// Cause preserves all failures, defects, and interruption reasons, including cleanup.
type Reason struct {
	Kind    string
	Failure *Failure
	Err     error
}
type Cause []Reason

func (c Cause) Error() string {
	parts := []string{}
	for _, r := range c {
		if r.Failure != nil {
			parts = append(parts, r.Failure.Tag)
		} else {
			parts = append(parts, fmt.Sprintf("%s: %v", r.Kind, r.Err))
		}
	}
	return strings.Join(parts, "; ")
}

// withoutFailures drops the ordinary typed failures of a cause. A
// cancellation-aborted owner abandons the work of the children it had not
// observed; defects, interruptions and cleanup failures stay.
func (c Cause) withoutFailures() Cause {
	out := Cause{}
	for _, r := range c {
		if r.Kind != "failure" {
			out = append(out, r)
		}
	}
	return out
}

// hasInterrupt reports whether the exit carries interruption, alone or with
// other reasons.
func (e Exit[A]) hasInterrupt() bool {
	for _, r := range e.Cause() {
		if r.Kind == "interrupt" {
			return true
		}
	}
	return false
}

func (c Cause) OnlyInterrupts() bool {
	if len(c) == 0 {
		return false
	}
	for _, r := range c {
		if r.Kind != "interrupt" {
			return false
		}
	}
	return true
}

type Exit[A any] struct {
	Value        A
	Failure      *Failure
	Defect       error
	Interrupted  bool
	InterruptErr error
	Additional   Cause
}

func Succeed[A any](value A) Exit[A]              { return Exit[A]{Value: value} }
func Fail[A any](tag string, payload any) Exit[A] { return Exit[A]{Failure: &Failure{tag, payload}} }
func Die[A any](err error) Exit[A]                { return Exit[A]{Defect: err} }
func Interrupt[A any](err error) Exit[A]          { return FromCause[A](Cause{{Kind: "interrupt", Err: err}}) }
func (e Exit[A]) IsFailure() bool {
	return e.Failure != nil || e.Defect != nil || e.Interrupted || len(e.Additional) > 0
}
func (e Exit[A]) Cause() Cause {
	out := Cause{}
	if e.Failure != nil {
		out = append(out, Reason{Kind: "failure", Failure: e.Failure})
	}
	if e.Defect != nil {
		out = append(out, Reason{Kind: "defect", Err: e.Defect})
	}
	if e.Interrupted {
		out = append(out, Reason{Kind: "interrupt", Err: e.InterruptErr})
	}
	return append(out, e.Additional...)
}
func FromCause[A any](cause Cause) Exit[A] {
	out := Exit[A]{}
	for _, r := range cause {
		switch {
		case r.Kind == "failure" && out.Failure == nil && out.Defect == nil && !out.Interrupted:
			out.Failure = r.Failure
		case r.Kind == "defect" && out.Failure == nil && out.Defect == nil && !out.Interrupted:
			out.Defect = r.Err
		case r.Kind == "interrupt" && out.Failure == nil && out.Defect == nil && !out.Interrupted:
			out.Interrupted = true
			out.InterruptErr = r.Err
		default:
			out.Additional = append(out.Additional, r)
		}
	}
	return out
}
func Propagate[B, A any](exit Exit[A]) Exit[B] { return FromCause[B](exit.Cause()) }
func withCleanup[A any](exit Exit[A], cleanup Cause) Exit[A] {
	if len(cleanup) == 0 {
		return exit
	}
	return FromCause[A](append(exit.Cause(), cleanup...))
}

type Effect[A any] func(*FiberContext) Exit[A]
type FiberContext struct {
	ctx context.Context
	// admission is set only on a layer constructor root. Its direct children
	// belong to the node, while evaluation may be interrupted during startup.
	admission    context.Context
	scope        *Scope
	driver       timerDriver
	turn         *TestScheduler
	continuation *schedulerContinuation
}

func (f *FiberContext) Context() context.Context { return f.ctx }
func (f *FiberContext) Scope() *Scope            { return f.scope }
func (f *FiberContext) Checkpoint() error        { return f.ctx.Err() }
func (f *FiberContext) timerDriver() timerDriver {
	if f.driver != nil {
		return f.driver
	}
	if f.scope != nil && f.scope.driver != nil {
		return f.scope.driver
	}
	return liveTimerDriver{}
}

func (f *FiberContext) turnScheduler() *TestScheduler {
	if f == nil {
		return nil
	}
	return f.turn
}

func (f *FiberContext) suspendScheduler() func() {
	if f == nil {
		return func() {}
	}
	return f.suspendSchedulerWith(f.continuation)
}

// suspendSchedulerWithoutContinuation hands off the serialized turn while a
// scope begins its protected close. The close boundary stays runnable until a
// nested managed operation explicitly parks it on an observed wait.
func (f *FiberContext) suspendSchedulerWithoutContinuation() func() {
	return f.suspendSchedulerWith(nil)
}

func (f *FiberContext) suspendSchedulerWith(continuation *schedulerContinuation) func() {
	if f == nil || f.turn == nil {
		return func() {}
	}
	f.turn.parkContinuation(continuation)
	resume := f.turn.suspend()
	return func() {
		resume()
		f.turn.unparkContinuation(continuation)
	}
}

// UseTestScheduler installs an explicit virtual timer driver for the current
// execution boundary and returns a restoration function for the provider
// boundary that installed it.
func (f *FiberContext) UseTestScheduler(scheduler *TestScheduler) func() {
	previous := f.driver
	if scheduler == nil {
		f.driver = liveTimerDriver{}
	} else {
		f.driver = scheduler
	}
	return func() { f.driver = previous }
}

// CurrentTestScheduler returns the virtual driver active at this execution
// boundary, when one is installed by a test harness or provider.
func CurrentTestScheduler(f *FiberContext) *TestScheduler {
	if f == nil {
		return nil
	}
	if scheduler, ok := f.timerDriver().(*TestScheduler); ok {
		return scheduler
	}
	return nil
}
func Invoke[A any](f *FiberContext, program Effect[A]) (exit Exit[A]) {
	defer func() {
		if panicValue := recover(); panicValue != nil {
			exit = Die[A](fmt.Errorf("panic: %v", panicValue))
		}
	}()
	if err := f.Checkpoint(); err != nil {
		return Interrupt[A](err)
	}
	exit = program(f)
	if err := f.Checkpoint(); err != nil && !exit.IsFailure() {
		return Interrupt[A](err)
	}
	return exit
}
func runScope[A any](scope *Scope, program Effect[A], admitted ...bool) Exit[A] {
	alreadyAdmitted := len(admitted) > 0 && admitted[0]
	return runScopeWithCompletion(scope, program, alreadyAdmitted, nil)
}

func runScopeWithCompletion[A any](scope *Scope, program Effect[A], admitted bool, complete func(Exit[A])) Exit[A] {
	return runScopeWithContinuation(scope, program, admitted, complete, nil)
}

func runScopeWithContinuation[A any](scope *Scope, program Effect[A], admitted bool, complete func(Exit[A]), rootContinuation *schedulerContinuation) Exit[A] {
	continuation := schedulerContinuationFromContext(scope.ctx)
	if rootContinuation != nil {
		continuation = rootContinuation
	}
	fc := &FiberContext{ctx: scope.ctx, scope: scope, driver: scope.driver, continuation: continuation}
	var finish func()
	if scheduler, ok := scope.driver.(*TestScheduler); ok {
		fc.turn = scheduler
		finish = scheduler.enter(admitted)
		defer finish()
	}
	exit := Invoke(fc, program)
	exit = withCleanup(exit, scope.closeWithContext(fc, exit.hasInterrupt()))
	if complete != nil {
		complete(exit)
	}
	return exit
}
func Run[A any](program Effect[A]) Exit[A] { return RunContext(context.Background(), program) }
func RunContext[A any](ctx context.Context, program Effect[A]) Exit[A] {
	return runScope(newScope(ctx, nil), program)
}

// RunContextWithScheduler executes a program with a fresh owner using the
// supplied virtual timer driver. The driver is inherited by nested scopes and
// owned fibers, so Sleep and Timeout share the same logical time.
func RunContextWithScheduler[A any](ctx context.Context, scheduler *TestScheduler, program Effect[A]) Exit[A] {
	if scheduler == nil {
		return Die[A](errors.New("nil test scheduler"))
	}
	continuation := schedulerContinuationFromContext(ctx)
	if continuation != nil && continuation.scheduler != scheduler {
		continuation = nil
	}
	maskedContext := withoutSchedulerContinuation(ctx)
	scope := newScopeWithDriver(maskedContext, nil, scheduler)
	return runScopeWithContinuation(scope, program, false, nil, continuation)
}
func Scoped[A any](program Effect[A]) Effect[A] {
	return func(fc *FiberContext) Exit[A] {
		scope := newScopeWithDriver(fc.ctx, fc.scope, fc.timerDriver())
		child := &FiberContext{ctx: scope.ctx, scope: scope, driver: scope.driver, turn: fc.turn, continuation: fc.continuation}
		exit := Invoke(child, program)
		return withCleanup(exit, scope.closeWithContext(child, exit.hasInterrupt()))
	}
}

// solitaryFailure reports whether exit fails only with the typed tag.
// Defects, interruption and any additional reason, including a cleanup
// failure, keep the complete cause outside ordinary selective recovery.
func (e Exit[A]) solitaryFailure(tag string) bool {
	return e.Failure != nil && e.Failure.Tag == tag && e.Defect == nil && !e.Interrupted && len(e.Additional) == 0
}

func Catch[A any](program Effect[A], tag string, fallback func() A) Effect[A] {
	return func(fc *FiberContext) Exit[A] {
		out := Invoke(fc, program)
		if out.solitaryFailure(tag) {
			return Succeed(fallback())
		}
		return out
	}
}

// Recover runs handler with the typed payload of a solitary tag failure.
// The handler's recipe executes under the same fiber, so interruption and
// its cleanup follow ordinary Invoke semantics.
func Recover[A, P any](program Effect[A], tag string, handler func(P) Effect[A]) Effect[A] {
	return func(fc *FiberContext) Exit[A] {
		out := Invoke(fc, program)
		if !out.solitaryFailure(tag) {
			return out
		}
		payload, ok := out.Failure.Payload.(P)
		if !ok && out.Failure.Payload != nil {
			return Die[A](fmt.Errorf("failure %s carries payload %T", tag, out.Failure.Payload))
		}
		return Invoke(fc, handler(payload))
	}
}
func normalizeTimerDriver(driver timerDriver) timerDriver {
	if driver == nil {
		return liveTimerDriver{}
	}
	if scheduler, ok := driver.(*TestScheduler); ok && scheduler == nil {
		return liveTimerDriver{}
	}
	return driver
}

func Sleep(milliseconds int64) Effect[Unit] {
	return sleepWithDriver(func(fc *FiberContext) timerDriver { return fc.timerDriver() }, milliseconds)
}

// SleepWithDriver is the explicit provider boundary used by generated Clock
// implementations. A nil driver means the live process timer; a test
// scheduler is scoped to this operation and does not retarget other services.
func SleepWithDriver(driver timerDriver, milliseconds int64) Effect[Unit] {
	return sleepWithDriver(func(*FiberContext) timerDriver { return normalizeTimerDriver(driver) }, milliseconds)
}

func sleepWithDriver(resolve func(*FiberContext) timerDriver, milliseconds int64) Effect[Unit] {
	return func(fc *FiberContext) Exit[Unit] {
		if milliseconds < 0 || milliseconds > maxMilliseconds {
			return Die[Unit](fmt.Errorf("invalid millisecond duration"))
		}
		driver := normalizeTimerDriver(resolve(fc))
		timer := driver.newTimer(time.Duration(milliseconds) * time.Millisecond)
		defer timer.Stop()
		resume := fc.suspendScheduler()
		select {
		case <-timer.C():
			resume()
			if scheduler, ok := driver.(*TestScheduler); ok {
				scheduler.resumeWait(timer.(*virtualTimer))
			}
			timer.acknowledge()
			return Succeed(Unit{})
		case <-fc.ctx.Done():
			resume()
			if scheduler, ok := driver.(*TestScheduler); ok {
				scheduler.resumeWait(timer.(*virtualTimer))
			}
			return Interrupt[Unit](fc.ctx.Err())
		}
	}
}

func Timeout[A any](program Effect[A], milliseconds int64) Effect[A] {
	return func(fc *FiberContext) Exit[A] {
		if milliseconds < 0 || milliseconds > maxMilliseconds {
			return Die[A](fmt.Errorf("invalid millisecond duration"))
		}
		return TimeoutWithEffect(program, Sleep(milliseconds))(fc)
	}
}

// TimeoutWithEffect races managed work against an explicit Scheduler effect.
// This keeps timeout authority at the Scheduler service boundary: custom
// schedulers either control the deadline through their effect or return their
// own failure, while Clock providers remain independent.
func TimeoutWithEffect[A any](program Effect[A], deadline Effect[Unit]) Effect[A] {
	return raceWith(program, deadline, func(child Exit[A], timer Exit[Unit]) Exit[A] {
		return withCleanup(child, nonInterruptCause(timer.Cause()))
	}, func(timer Exit[Unit], retained Cause) Exit[A] {
		if timer.IsFailure() {
			return FromCause[A](append(timer.Cause(), retained...))
		}
		return FromCause[A](append(Cause{{Kind: "failure", Failure: &Failure{Tag: "Timeout"}}}, append(retained, nonInterruptCause(timer.Cause())...)...))
	}, nonInterruptCause)
}

// Race publishes the exit of whichever recipe completes first (spike #134
// race kernel, behind option H's race block). The loser is cancelled and its
// cleanup awaited before the race completes; the loser's ordinary failures
// are abandoned, its defects and cleanup failures are kept. Under external
// cancellation both sides are abandoned alike (K3, K4).
func Race[A any](left Effect[A], right Effect[A]) Effect[A] {
	return raceWithPolicy(true, left, right, func(winner Exit[A], loser Exit[A]) Exit[A] {
		return withCleanup(winner, nonInterruptCause(loser.Cause().withoutFailures()))
	}, func(winner Exit[A], retained Cause) Exit[A] {
		return withCleanup(winner, retained)
	}, func(c Cause) Cause {
		return nonInterruptCause(c.withoutFailures())
	})
}

func nonInterruptCause(c Cause) Cause {
	retained := Cause{}
	for _, reason := range c {
		if reason.Kind != "interrupt" {
			retained = append(retained, reason)
		}
	}
	return retained
}

// raceWith runs program and other under sibling scopes and publishes the
// first completion through workWon or otherWon after the loser's cleanup.
// otherAbandoned selects what the other side keeps when an external
// cancellation abandons it: a timeout keeps its timer's failures, a race
// discards ordinary failures on both sides.
func raceWith[A, B any](program Effect[A], deadline Effect[B], workWon func(Exit[A], Exit[B]) Exit[A], otherWon func(Exit[B], Cause) Exit[A], otherAbandoned func(Cause) Cause) Effect[A] {
	return raceWithPolicy(false, program, deadline, workWon, otherWon, otherAbandoned)
}

// raceWithPolicy is raceWith with the abandonment policy made explicit. A
// symmetric race (review 2, m7) classifies the outcome once, when the winner
// is selected: if the parent was already cancelled then, both sides are
// abandoned; otherwise the winner's exit is published, whichever side won and
// whatever happens to the parent while the loser cleans up. A timeout keeps
// its timer policy, which re-checks the parent after the loser's cleanup.
func raceWithPolicy[A, B any](symmetric bool, program Effect[A], deadline Effect[B], workWon func(Exit[A], Exit[B]) Exit[A], otherWon func(Exit[B], Cause) Exit[A], otherAbandoned func(Cause) Cause) Effect[A] {
	return func(fc *FiberContext) Exit[A] {
		ctx, cancel := context.WithCancel(fc.ctx)
		defer cancel()
		driver := fc.timerDriver()
		childScope := newScopeWithDriver(ctx, fc.scope, driver)
		timerScope := newScopeWithDriver(ctx, fc.scope, driver)
		childDone := newManagedResult[Exit[A]]()
		timerDone := newManagedResult[Exit[B]]()
		scheduler, virtual := driver.(*TestScheduler)
		if virtual {
			scheduler.reserve()
			scheduler.reserve()
		}
		go func() {
			runScopeWithCompletion(childScope, program, virtual, childDone.publish)
		}()
		go func() {
			runScopeWithCompletion(timerScope, deadline, virtual, timerDone.publish)
		}()
		childWaiter, _ := childDone.signal.register(scheduler)
		timerWaiter, _ := timerDone.signal.register(scheduler)
		childReady := childDone.signal.done
		if childWaiter != nil {
			childReady = childWaiter.done
		}
		timerReady := timerDone.signal.done
		if timerWaiter != nil {
			timerReady = timerWaiter.done
		}
		suspend := fc.suspendScheduler()
		nonInterrupt := func(c Cause) Cause {
			retained := Cause{}
			for _, reason := range c {
				if reason.Kind != "interrupt" {
					retained = append(retained, reason)
				}
			}
			return retained
		}
		// A timeout caller waits for each producer independently. Each losing
		// scope gets its own cleanup continuation before cancellation when it is
		// still open; an already-closing scope keeps the continuation it created.
		var waitContinuation *schedulerContinuation
		prepareWait := func() func() {
			waitContinuation = fc.continuation
			if scheduler == nil || waitContinuation != nil {
				return func() {}
			}
			waitContinuation = scheduler.reserveContinuation()
			return func() { scheduler.completeContinuation(waitContinuation) }
		}
		waitFor := func(ready <-chan struct{}, consume func()) {
			if scheduler == nil {
				<-ready
				consume()
				return
			}
			resume := fc.suspendSchedulerWith(waitContinuation)
			<-ready
			resume()
			consume()
		}
		waitForAny := func() bool {
			if scheduler == nil {
				select {
				case <-childReady:
					childDone.signal.consume(childWaiter)
					return true
				case <-timerReady:
					timerDone.signal.consume(timerWaiter)
					return false
				}
			}
			resume := fc.suspendSchedulerWith(waitContinuation)
			childFirst := false
			select {
			case <-childReady:
				childFirst = true
			case <-timerReady:
			}
			resume()
			if childFirst {
				childDone.signal.consume(childWaiter)
			} else {
				timerDone.signal.consume(timerWaiter)
			}
			return childFirst
		}
		bindProducer := func(scope *Scope) *schedulerContinuation {
			if scheduler == nil {
				return nil
			}
			continuation := scheduler.reserveContinuation()
			if scope.bindCleanupContinuation(continuation) {
				return continuation
			}
			scheduler.completeContinuation(continuation)
			return nil
		}
		completeProducer := func(continuation *schedulerContinuation) {
			if continuation != nil {
				scheduler.completeContinuation(continuation)
			}
		}
		select {
		case <-childReady:
			suspend()
			childDone.signal.consume(childWaiter)
			abortedAtSelection := fc.ctx.Err()
			finishWait := prepareWait()
			defer finishWait()
			producerContinuation := bindProducer(timerScope)
			cancel()
			childScope.cancel()
			timerScope.cancel()
			waitFor(timerReady, func() { timerDone.signal.consume(timerWaiter) })
			completeProducer(producerContinuation)
			child := childDone.get()
			timer := timerDone.get()
			if symmetric && abortedAtSelection != nil {
				retained := append(nonInterrupt(child.Cause().withoutFailures()), otherAbandoned(timer.Cause())...)
				return FromCause[A](append(Cause{{Kind: "interrupt", Err: abortedAtSelection}}, retained...))
			}
			return workWon(child, timer)
		case <-timerReady:
			suspend()
			timerDone.signal.consume(timerWaiter)
			abortedAtSelection := fc.ctx.Err()
			finishWait := prepareWait()
			defer finishWait()
			producerContinuation := bindProducer(childScope)
			cancel()
			childScope.cancel()
			timerScope.cancel()
			waitFor(childReady, func() { childDone.signal.consume(childWaiter) })
			completeProducer(producerContinuation)
			child := childDone.get()
			timer := timerDone.get()
			// The timer won: the timed computation is abandoned, so its ordinary typed
			// failures are discarded; defects and cleanup failures stay.
			retained := nonInterrupt(child.Cause().withoutFailures())
			timerRetained := otherAbandoned(timer.Cause())
			if symmetric {
				if abortedAtSelection != nil {
					return FromCause[A](append(Cause{{Kind: "interrupt", Err: abortedAtSelection}}, append(retained, timerRetained...)...))
				}
				return otherWon(timer, retained)
			}
			if err := fc.ctx.Err(); err != nil {
				return FromCause[A](append(Cause{{Kind: "interrupt", Err: err}}, append(retained, timerRetained...)...))
			}
			return otherWon(timer, retained)
		case <-fc.ctx.Done():
			suspend()
			finishWait := prepareWait()
			defer finishWait()
			childContinuation := bindProducer(childScope)
			timerContinuation := bindProducer(timerScope)
			cancel()
			childScope.cancel()
			timerScope.cancel()
			childFirst := waitForAny()
			if childFirst {
				completeProducer(childContinuation)
				waitFor(timerReady, func() { timerDone.signal.consume(timerWaiter) })
				completeProducer(timerContinuation)
			} else {
				completeProducer(timerContinuation)
				waitFor(childReady, func() { childDone.signal.consume(childWaiter) })
				completeProducer(childContinuation)
			}
			child := childDone.get()
			timer := timerDone.get()
			retained := append(nonInterrupt(child.Cause().withoutFailures()), otherAbandoned(timer.Cause())...)
			return FromCause[A](append(Cause{{Kind: "interrupt", Err: fc.ctx.Err()}}, retained...))
		}
	}
}
