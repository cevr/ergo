package compiler

import "testing"

// A cancellation-aborted owner discards the ordinary typed failures of the
// children it had not observed, and a deadline which wins abandons the timed
// work (design R6 X1). The JS owner must classify an owner as aborted when
// its body exit contains interruption or cancellation was already requested
// on its fiber, exactly as the Go runtime does (runtime/effra
// cancellation_abort_test.go).
func TestJSCancellationAbortedOwnerDiscardsChildFailures(t *testing.T) {
	output := runJS(t, layerApplicationSource, `
const tags = exit => Exit.isFailure(exit) ? exit.cause.reasons.map(r => r._tag) : ['Success'];
const failing = Effect.fail({ _tag: 'Boom' });
const settled = child => Fiber.await(child.fiber);
const results = {};

// b1: the body ends by interruption (it joined a cancelled sibling) although
// the owner was never asked to cancel.
results.b1 = tags(await Effect.runPromiseExit(__ef_scoped(Effect.gen(function* () {
  const g = yield* __ef_fork(failing);
  const p = yield* __ef_fork(Effect.never);
  yield* settled(g);
  yield* __ef_cancel(p);
  return yield* __ef_join(p);
}))));

// A normal close raises the unobserved child failure.
results.normal = tags(await Effect.runPromiseExit(__ef_scoped(Effect.gen(function* () {
  const g = yield* __ef_fork(failing);
  yield* settled(g);
  return 'done';
}))));

// w2: the outer owner closes normally and cancels the slow fiber, an aborted
// owner of the failing grandchild.
results.nested = tags(await Effect.runPromiseExit(__ef_scoped(Effect.gen(function* () {
  let notify;
  const grandchildFailed = new Promise(done => { notify = done; });
  yield* __ef_fork(Effect.gen(function* () {
    const g = yield* __ef_fork(failing);
    yield* settled(g);
    notify();
    return yield* Effect.never;
  }));
  yield* Effect.promise(() => grandchildFailed);
  return 'done';
}))));

// A request on the owner's fiber classifies the close as aborted although the
// body exit is a success.
const requested = await Effect.runPromiseExit(Effect.gen(function* () {
  const fiber = yield* Effect.forkChild(__ef_scoped(Effect.gen(function* () {
    const g = yield* __ef_fork(failing);
    yield* settled(g);
    yield* Effect.uninterruptible(Effect.sleep(80));
    return 'done';
  })));
  yield* Effect.sleep(20);
  yield* Fiber.interrupt(fiber);
  return yield* Fiber.await(fiber);
}));
results.requested = Exit.isSuccess(requested) ? tags(requested.value) : tags(requested);

// m1: a deadline which fails while the work also fails keeps the deadline's
// cause and the work's defect, not the work's typed failure.
const scheduler = { sleep: () => Effect.fail({ _tag: 'TimerBroken' }), advance: () => Effect.void, awaitRegistration: () => Effect.void };
const slowFail = Effect.gen(function* () { yield* Effect.sleep(5); return yield* Effect.fail({ _tag: 'Boom' }); });
const deadline = await Effect.runPromiseExit(Effect.provideService(__ef_timeout(Effect.uninterruptible(slowFail), 1n), __ef_service_Scheduler, scheduler));
results.deadline = Exit.isFailure(deadline) ? deadline.cause.reasons.filter(r => r._tag === 'Fail').map(r => r.error._tag) : ['Success'];

console.log(JSON.stringify(results));
`)
	want := `{"b1":["Interrupt"],"normal":["Fail"],"nested":["Success"],"requested":["Interrupt"],"deadline":["TimerBroken"]}` + "\n"
	if output != want {
		t.Fatalf("got  %swant %s", output, want)
	}
}
