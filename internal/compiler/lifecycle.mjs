// Effra ownership policy over Effect's scheduler, fibers, scopes and causes.
const __ef_owner = Context.Service("effra/runtime/Owner");
const __ef_causeOccurrence = Context.Service("effra/runtime/CauseOccurrence");
const __ef_causeCleanupReason = Context.Service("effra/runtime/CauseCleanup");
// Effect deduplicates equal reason values when combining Causes. A reason's
// occurrence is lifecycle identity, not public failure identity, so publish a
// private marker before the first coordinator merge and retain it thereafter.
const __ef_causeOccurrences = cause => Cause.fromReasons(cause.reasons.map(reason => {
  // Interrupt is cancellation control, not an independent typed failure
  // occurrence; retain Effect's structural interruption normalization.
  if (reason._tag === "Interrupt") return reason;
  if (reason.annotations.has(__ef_causeOccurrence.key)) return reason;
  return reason.annotate(Context.make(__ef_causeOccurrence, () => undefined), { overwrite: true });
}));
// Scope.close returns only finalizer failures. Mark them before combining with
// the body's cause so equal-valued body failures keep distinct provenance.
const __ef_causeCleanup = cause => Cause.fromReasons(cause.reasons.map(reason => {
  if (reason._tag === "Interrupt") return reason;
  let marked = reason;
  if (!marked.annotations.has(__ef_causeOccurrence.key)) {
    marked = marked.annotate(Context.make(__ef_causeOccurrence, () => undefined), { overwrite: true });
  }
  if (!marked.annotations.has(__ef_causeCleanupReason.key)) {
    marked = marked.annotate(Context.make(__ef_causeCleanupReason, () => undefined), { overwrite: true });
  }
  return marked;
}));
const __ef_autoScope = program => Effect.flatMap(Effect.serviceOption(__ef_owner), owner =>
  Option.isSome(owner) ? program : __ef_scoped(program));

const __ef_openOwner = Effect.gen(function* () {
  const parent = yield* Effect.serviceOption(__ef_owner);
  const resources = yield* Scope.make("sequential");
  return { open: true, parent: Option.getOrNull(parent), children: [], resources };
});
const __ef_useOwner = (owner, program) => Effect.provideService(
  Effect.provideService(program, Scope.Scope, owner.resources), __ef_owner, owner);

// An owner is cancellation-aborted when its body exit contains interruption or
// cancellation was already requested on its executing fiber. The request is
// read before close asks the children to stop, so the classification cannot
// change while the children shut down. A cancellation-aborted owner discards
// the ordinary typed failures of children nobody observed; defects and cleanup
// failures stay. A close that is not aborted raises them.
const __ef_cancelRequested = Effect.withFiber(fiber => Effect.succeed(fiber._interruptedCause !== undefined));
const __ef_withoutFailures = cause => Cause.fromReasons(cause.reasons.filter(reason =>
  reason._tag !== "Fail" || reason.annotations.has(__ef_causeCleanupReason.key)
));

// A layer node's owner closes after its construction ended, so the caller passes
// the construction's classification as constructionAborted.
const __ef_closeOwner = (owner, body, constructionAborted = false) => Effect.uninterruptible(Effect.gen(function* () {
  owner.open = false;
  const requested = yield* __ef_cancelRequested;
  const aborted = requested || constructionAborted || (Exit.isFailure(body) && body.cause.reasons.some(reason => reason._tag === "Interrupt"));
  // Request every cancellation before awaiting any child. Effect owns scheduling.
  yield* Effect.sync(() => { for (const child of owner.children) child.fiber.interruptUnsafe(); });
  let cause = Exit.isFailure(body) ? __ef_causeOccurrences(body.cause) : Cause.empty;
  for (const child of owner.children) {
    const exit = yield* Fiber.await(child.fiber);
    if (!child.observed && Exit.isFailure(exit)) {
      const kept = aborted ? __ef_withoutFailures(exit.cause) : exit.cause;
      if (kept.reasons.length > 0 && !Cause.hasInterruptsOnly(kept)) cause = Cause.combine(cause, __ef_causeOccurrences(kept));
    }
  }
  const cleanup = yield* Effect.exit(Scope.close(owner.resources, body));
  if (Exit.isFailure(cleanup)) cause = Cause.combine(cause, __ef_causeCleanup(cleanup.cause));
  owner.children.length = 0;
  return cause.reasons.length === 0 ? body : Exit.failCause(cause);
}));

const __ef_scoped = program => Effect.uninterruptibleMask(restore => Effect.gen(function* () {
  const owner = yield* __ef_openOwner;
  const body = yield* Effect.exit(restore(__ef_useOwner(owner, program)));
  return yield* (yield* __ef_closeOwner(owner, body));
}));

const __ef_fork = program => Effect.uninterruptibleMask(() => Effect.gen(function* () {
  const owner = yield* __ef_owner;
  if (!owner.open) return yield* Effect.die(new Error("scope is closing"));
  const fiber = yield* Effect.forkDetach(__ef_scoped(program), { uninterruptible: false });
  const child = { fiber, owner, observed: false };
  owner.children.push(child);
  return child;
}));

const __ef_checkChild = child => Effect.gen(function* () {
  let owner = yield* __ef_owner;
  while (owner && owner !== child.owner) owner = owner.parent;
  if (!owner || !owner.open) return yield* Effect.die(new Error("fiber owner is closed or not an ancestor"));
});
const __ef_join = child => Effect.gen(function* () {
  yield* __ef_checkChild(child);
  const exit = yield* Fiber.await(child.fiber);
  child.observed = true;
  return yield* exit;
});
const __ef_cancel = child => Effect.sync(() => child.fiber.interruptUnsafe());
const __ef_interrupt = child => Effect.uninterruptibleMask(() => Effect.gen(function* () {
  yield* __ef_checkChild(child);
  yield* __ef_cancel(child);
  const exit = yield* Fiber.await(child.fiber);
  child.observed = true;
  if (Exit.isFailure(exit) && !Cause.hasInterruptsOnly(exit.cause)) return yield* exit;
}));

// The deadline won: the timed computation is abandoned. Its ordinary typed
// failures are discarded; defects and typed cleanup failures are kept.
const __ef_abandoned = (cause, workExit) => {
  if (!Exit.isFailure(workExit)) return cause;
  for (const reason of workExit.cause.reasons) {
    if (reason._tag === "Die" || (reason._tag === "Fail" && reason.annotations.has(__ef_causeCleanupReason.key))) {
      cause = Cause.combine(cause, __ef_causeOccurrences(Cause.fromReasons([reason])));
    }
  }
  return cause;
};

const __ef_timeout = (program, ms) => Effect.suspend(() => {
  if (ms < 0n || ms > 2147483647n) return Effect.die(new Error("invalid millisecond duration"));
  return __ef_scoped(Effect.uninterruptibleMask(restore => Effect.gen(function* () {
    const work = yield* __ef_fork(program);
    const timer = yield* __ef_fork(__ef_call(__ef_service_Scheduler, "sleep", [ms]));
    const winner = yield* restore(Effect.raceFirst(
      Effect.map(Fiber.await(work.fiber), exit => ({ work: true, exit })),
      Effect.map(Fiber.await(timer.fiber), exit => ({ work: false, exit }))));
    work.observed = timer.observed = true;
    yield* Effect.sync(() => { work.fiber.interruptUnsafe(); timer.fiber.interruptUnsafe(); });
    const workExit = yield* Fiber.await(work.fiber);
    const timerExit = yield* Fiber.await(timer.fiber);
    if (winner.work) {
      let cause = Exit.isFailure(winner.exit) ? __ef_causeOccurrences(winner.exit.cause) : Cause.empty;
      if (Exit.isFailure(timerExit)) {
        for (const reason of timerExit.cause.reasons) {
          if (reason._tag === "Fail" || reason._tag === "Die") cause = Cause.combine(cause, __ef_causeOccurrences(Cause.fromReasons([reason])));
        }
      }
      if (cause.reasons.length > 0) return yield* Effect.failCause(cause);
      return yield* winner.exit;
    }
    if (Exit.isFailure(winner.exit)) {
      let cause = __ef_causeOccurrences(winner.exit.cause);
      cause = __ef_abandoned(cause, workExit);
      return yield* Effect.failCause(cause);
    }
    let cause = __ef_causeOccurrences(Cause.fail({ _tag: "Timeout" }));
    cause = __ef_abandoned(cause, workExit);
    return yield* Effect.failCause(cause);
  })));
});

// Unlike Effect.catchTag, which selects the first Fail reason of a cause,
// recovery admits only a solitary typed failure. Defects, interruption and
// cleanup failures keep the complete composite cause.
const __ef_recover = (program, tag, handler) => Effect.uninterruptibleMask(restore =>
  Effect.flatMap(Effect.exit(restore(program)), exit => {
    if (Exit.isSuccess(exit)) return exit;
    const cause = exit.cause, reason = cause.reasons[0];
    return cause.reasons.length === 1 && reason._tag === "Fail" && reason.error?._tag === tag
      ? restore(Effect.suspend(() => handler(reason.error))) : Effect.failCause(cause);
  }));
const __ef_catch = (program, tag, fallback) => __ef_recover(program, tag, () => Effect.sync(fallback));
