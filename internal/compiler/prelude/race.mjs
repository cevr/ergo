// Spike #134 option P race kernel: the first exit wins, success or failure.
// The loser is interrupted and its cleanup awaited before the race
// completes; its ordinary typed failures are abandoned, while defects and
// typed cleanup failures are kept (the same rule as a won deadline).
const __ef_race = (left, right) => __ef_scoped(Effect.uninterruptibleMask(restore => Effect.gen(function* () {
  const a = yield* __ef_fork(left);
  const b = yield* __ef_fork(right);
  const winner = yield* restore(Effect.raceFirst(
    Effect.map(Fiber.await(a.fiber), exit => ({ left: true, exit })),
    Effect.map(Fiber.await(b.fiber), exit => ({ left: false, exit }))));
  a.observed = b.observed = true;
  yield* Effect.sync(() => { a.fiber.interruptUnsafe(); b.fiber.interruptUnsafe(); });
  const leftExit = yield* Fiber.await(a.fiber);
  const rightExit = yield* Fiber.await(b.fiber);
  let cause = Exit.isFailure(winner.exit) ? __ef_causeOccurrences(winner.exit.cause) : Cause.empty;
  cause = __ef_abandoned(cause, winner.left ? rightExit : leftExit);
  if (cause.reasons.length > 0) return yield* Effect.failCause(cause);
  return yield* winner.exit;
})));
