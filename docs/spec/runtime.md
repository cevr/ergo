# Runtime rules

The runtime gives Effect's guarantees on Go's scheduler: structured tasks, cooperative interruption, release that always completes, and typed exits. Go supplies goroutines, the garbage collector and preemption; Ergo adds no scheduler of its own. Definitions are in the [glossary](../../GLOSSARY.md).

Status: **implemented**: `runtime/rt` implements the task tree, stop propagation, masks, scopes, the context store and defect propagation. `runtime/v1` adapts them to lowered frames and holds the Go bodies of the std packages `task`, `scope`, `queue` and `timeout` ([Tasks](#tasks), [Exit actions](#exit-actions), [Queues](#queues), [Timeouts](#timeouts)); their Ergo signatures check ([stdlib.md](stdlib.md#v1-packages-task-scope-queue-and-slice)), and `ergo build` lowers their calls (check-v1 stage D3b). Each section's status says what is lowered.

Lowered runtime semantics covers interruption points ([I1](#i1-interruption-points)), task-aware blocking waits, release masks ([I2](#i2-automatic-masks)), context cleanup and acquisition ([resources.md, Context ownership as built](resources.md#context-ownership-as-built)), context values ([G1](#g1-context-through-with)) and fork-tree defects ([G2](#g2-fork-tree-defects)). Bounds of v1:
- **Contexts.** A `with` owns the providers it builds from a named context (own or imported `b.W`, or embedded; 196b) or from an inline/local context with explicit provider expressions; a local context is built again at each `with` ([rows.md](rows.md#context), Context 9; [rows.md](rows.md#with)). Local resource providers move into the `with`; a package `let` provider is S108 ([resources.md](resources.md) R11). Lowering still refuses a provider whose `Close` is an operation of its type, generic, a std/extern function, or takes a pointer; a `with` owning a resource outside a function body; and constructors.
- **Context values.** A `with` of several operands (context values and contexts in any order) is their nesting ([rows.md](rows.md#with), With 7). Values are strings stored under the type's declaring package and protocol key.
- **Left for resource ownership.** A generated `Close`, and ownership of local/aggregate resources outside a `with` (I2 item 4).
- **Left for tooling.** Showing footprints, warning on uninterruptible pure loops, and `ergo ps` (G3). `timeout.After` lowers to `v1.After` ([Timeouts](#timeouts)).

Every other rule here is **designed, not yet implemented**.

## Tasks

Status: the task tree is **implemented** in `runtime/rt`; `task.Go`, `Wait` and `Stop` are **implemented** in `runtime/v1` (rules 7 to 12).

1. **Tree.** Every running task has a parent except `main`. Stopping a task stops its subtree subject to rule 7 shields. Before detaching, a finishing task transfers still-running children to its parent; a stop of that parent reaches adopted children even if requested before adoption.
2. **Starting.** `task.Go() { … }` starts a task and yields `Task[T, E]` (`T` value, `E` error row).
3. **Resource.** `Task[T, E]` and `tasks.Set` are resources ([resources.md](resources.md) R1): `Close` stops the task and waits until it ends. Hand-offs (`return`, fields, containers, queues, `own` parameters) and `Wait` move it; an unconsumed owner releases it at scope end. An owning `with`'s value holds no `Task` or `Set` (S108); a method value of `Wait` is S108 (R33).
4. **Consuming.** `t.Wait()` waits and returns `T` or fails `E`, re-raising defects in the waiter. `t.Stop()` interrupts and waits until `t` and its releases finish. Both consume `t`.
5. **Containers.** `Task`s may live in a slice, `Map`, or field; the container is a resource ([resources.md](resources.md#containers)) whose release stops and drains remaining tasks. Indexing lends; `slices.Take` and `Map.Take` move out before a fallible `Wait`.
6. **Captures.** `task.Go`'s block may not assign captured locals. Plain values copy. A resource is lent under structured-lend or moved otherwise ([resources.md](resources.md#structured-lend), R12): moves leave the sender on admission and release when the task's body ends before `Wait` returns; lends retain identity without a child owning entry and the keeper drains before root release. A restarting `tasks.Set` member owns moved captures at its root and lends them to each run; rejected admission (`tasks.Closed`) releases only moved captures. Shared handles use queues ([Queues](#queues)), `sync.Ref`, `sync.TxRef`, and actor handles.
7. **Start.** `task.Go() { … }` starts its block on a new goroutine as a child of the caller's task and returns `Task` immediately. The child starts interruptible, even inside an exit action (where the exit action's block owns it so the outer function's stop does not cascade into it, though the block's own drain stops it). Each task carries its definition and source site for defect task chains ([G2](#g2-fork-tree-defects)).
8. **Owner.** The enclosing function (declaration, function literal, `task.Go` block, or exit-action block) owns the `Task`. Unconsumed tasks and exit actions share one LIFO release list: returning stops and drains later tasks before running earlier exit actions (law R2; [Exit actions](#exit-actions) 5). **Return.** A returned `Task` moves to the caller ([resources.md](resources.md) R10): the returning frame keeps it until exit is known and the caller registers it on receipt; hand-off or release removes the entry so a frame holds only unconsumed tasks.
9. **Wait.** `t.Wait()` returns `T`, or `t`'s typed failure when that failure is `t`'s whole exit so `catch` handles it (law R6); defects (with task chain and Go stack) and interruptions re-raise in the waiter. `Wait` is an interruption point: stopping the waiter stops and drains `t`, and the waiter's exit is the interruption plus `t`'s defects with no value or typed failure delivered (law R4). A second `Wait`, or `Wait` after `Stop`, is a defect.
10. **Stop.** `t.Stop()` returns only after `t`'s exit actions ran (law R5). `t`'s interruption and abandoned typed failure are dropped (laws R3, R6); its defects raise in the caller. `Stop` after `Wait` or `Stop` does nothing.
11. **One waiter.** One owner waits for, stops, or releases a `Task`. Starting a task on an ended frame is a defect (law R9). Moving a `Task` transfers handle ownership, not tree parentage (rule 1). Ownership prevents a second waiter in checked code; a second `Wait` on a claimed handle is a defect.
12. **An unobserved failure is dropped.** Releasing an unconsumed task that ended with a typed failure drops the failure (observed as unobserved in traces); its defects raise in the releasing scope. A returned value holding a resource (including when stopped with a pending return, [Exit causes](#exit-causes) 5) is released by the `Task`'s release.
13. **Exit as a value.** `task.ExitOf(t)` waits and consumes `t`, returning `task.Exit[T, E]`: `Done{Value}`, `Failed{Error}` (sole typed failure), `Defected{Reason, Defect}` (the earliest defect's post-`panic: ` text and its read-only `task.Defect` view, when the waiter was not interrupted), or `Stopped` (stopped from outside unless the body returned before the stop, which gives `Done`). `task.OutcomeOf(t)` waits and consumes `t`, returning `task.Outcome[T, E]`, whose `OverSteps` distinguishes step-budget exhaustion from an external `Stopped`. The `task.Defect` view gives `Text`, `Position`, `Occurrence`, `CauseCount` and `DefectCount`, and `task.ReasonOf` and `task.ReasonAs` give the first `die` payload at its exact nominal type. A returned `Defected` contains the defect on both the Go and native runtimes (not raised by `ExitOf`, `OutcomeOf`, or release; any typed failure beside it is dropped); other joins still raise defects. Exit actions, resource `Close` calls, and counted frame drops finish before `ExitOf` or `OutcomeOf` returns. A waiter stop still interrupts and joins `t`'s defects; fatal runtime errors ([Exit causes](#exit-causes) 6) are not defects. `ExitOf` and `OutcomeOf` are join points visible to explorers and manual clocks.
14. **Stop after a span.** `task.StopAfter(t, d) Alarm needs Scheduler` arms one alarm on `Scheduler.Alarms` (`time.AfterFunc` on host, timeline alarm on `time.Manual`/`testing.VirtualClock`) that stops `t` after `d` without waiting or consuming `t` (`d <= 0` arms nothing). The alarm fires via `AlarmClock.AfterSettled` after every other event at `d` and its woken tasks settle. Firing after `t` ends or is consumed does nothing. `Alarm` is a resource whose `Close`/`Cancel()` disarms it and may outlive `t`. `timeout.After` uses the same alarm.
15. **Budgets.** `task.LimitSteps(n)` gives the running task a budget of `n` unmasked interruption points, shared by its child tasks; when it runs out the task is stopped, and `task.OutcomeOf` gives `OverSteps` where `ExitOf` gives `Stopped`. On the native route a step is a reduction, charged at the entry of every function that is not a leaf and at every loop back-edge ([architecture.md](../specs/native-backend/architecture.md), Native Reduction Counting), so the count of one program differs by route; on each route the budget is exact. A byte budget bounds the live heap bytes of a task and its unshielded child tasks: an allocation charges its cell (16 bytes plus the payload rounded up to 16, or a `Map`'s, `Queue`'s or `Arena`'s exact backing bytes), a free credits it, and the charge is checked before the allocation is made, on every enclosing budget, so the tightest wins. An allocation is not a reduction step. A charge that would pass a budget is not made: the task unwinds as a step overrun does, its exit actions masked (I2) under a bounded 64 KiB cleanup reserve, and `process.Run` gives `OverBytes` ([stdlib.md](stdlib.md#process) Process 3, 4). The Go route charges nothing in process.

## I1. Interruption points

Status: **implemented** for capability calls, loop back-edges, recursive/opaque impure frame entries, and task-aware blocking waits; loop and capability-call points are placed where no delivered value is in flight (rule 2).

1. Interruption is cooperative: a stopped task stops at its next interruption point.
2. The compiler inserts an interruption point before each capability call, queue operation, `Wait`, and `Sleep`, and at each loop back-edge in every frame with a non-empty footprint ([rows.md](rows.md#footprints)). Each point checks the frame's own task (`env.task.Check()`).
   - **Delivered values.** Compiler-inserted points never separate a step that delivers a value (`Values`, `Pop`, `Wait`, any call result) from the first statement receiving it: a stop arriving after delivery stays pending until the next point. Blocking primitives check before waiting so a stopped wait consumes nothing (rule 5). Frame entry of a callee receiving a delivered value is past hand-off. Explicit user capability calls between delivery and use keep their own points.
   - **Capability call.** The point precedes the call's operands (evaluated once, left to right) and operation, so `Sink.Put(try q.Pop())` stops before `Pop` or hands the popped value to `Put`. Checked `Close` is never a capability call ([resources.md](resources.md#context) R24), so no point precedes a release.
   - **Back-edge.** The point sits at the end of each iteration on every continuing path (`continue` jumps to a label before it), never at loop head. Only source loops emit Go loops.
   - **Quiet IR loops.** Loops whose calls, conversions, and releases do not use `Env` (returning a typed failure does not) share one back-edge counter across nested quiet loops and check every 1,024 counted back edges (`pollAmortLowering=each` disables).
   - **Back-edge through a callee.** A loop omits its back-edge point when every iteration reaching the back edge unconditionally evaluates on every top-level path (before any `continue`, including receivers, operands, composite elements, `try`/`catch` subjects, and left operands of `&&`/`||`, excluding `if`/`match`/`catch` arms and function literals) a plain call to a declared function with an entry poll (`Footprint.EntryPoll`, not a closed frame), passing no function value or trailing block (`pollLowering=every` restores).
   - **Frame entry.** An impure frame polls at entry when in a non-trivial SCC or self-recursive, or when its footprint is opaque (function value, `Seq`, or host call), per `Footprint.EntryPoll`. Pure recursion has none. Context builders and package initializers check the passed task.
   - **Known callbacks.** Calling a function with *known pure literals* (empty rows, no `Task` result, empty footprint, no frame scope) for all non-escaping callback parameters calls a specialized *known variant* taking plain `func(…) R` with no entry poll; frames opaque only via such calls (*closed*, non-recursive) also drop their entry poll (`callbackLowering=opaque` disables). Loop back-edges keep their points.
   - **Inlined calls.** Small bodies (no loop, capability, task, frame scope, witness, or recursion, within node cap; callbacks passed only known pure literals or named pure functions) inline at the call site as a block; bodies exceeding Go's inline budget (~80 units / 24 nodes) or Go-interface-returning leaves inline only on loop paths (`inlineLowering=call`, `inlineCostLowering=budget`). Operands evaluate once in order; defects, failures, and polls match the call.
   - **Tabulated calls.** Non-inlined pure deciding functions (`if`/`match`) over finite domains (<= 4096 argument tuples of enums, fieldless unions, `bool`, `byte`) returning no slice, Map, function, pointer, or operation value memoize lazily per entry via `v1.MemoFlag` (`tabLowering=call` disables). Defects leave the entry unfilled.
   - **Known constructors.** Matching (type tests, wildcards, `V as x`) a call returning a flat union inlines the call and jumps directly from each variant return to its arm without building the union or switching on tag; fallible calls, niche `Option`, and released subjects keep the switch (`foldLowering=off` disables).
   - **Build-time folds.** Calls with empty rows (`needs` and `fails`) and constant operands (transitively, including package functions as values and lazily folded package `let`s under `foldLetSteps` that need no host/Go/capability/task) fold at build time via the evaluator when builder and compiler share the pinned Go toolchain (`ERGO_GO`), emitting basic constants or constant composite literals (`foldLowering=off` disables). Calls reading locals, returning functions/pointers/maps/cells, raising failures/defects, or exceeding the step budget stay un-folded.
   - **Templates.** String templates with constant or fold-constant parts fold; non-constant args format directly into one `strings.Builder` without slice allocation or `Sprintf` (`foldLowering=off` disables).
3. An interruption point is one atomic load on the non-stopped path (`rt.Task.Check`); when stopped, it raises interruption.
4. A frame with an empty footprint has no interruption point at entry or in loops; pure loops run without polling.
5. Blocking runtime primitives wait on both their event and task stop so stopped tasks never stay blocked.

## I2. Automatic masks

Status: items 1–3 and item 4 for `with`-built providers are **implemented**; item 4 for other acquisitions and generated `Close` are **designed, not yet implemented**.

These run uninterruptibly, to completion:

1. a resource release and a generated or written `Close` ([resources.md](resources.md));
2. a `scope.OnExit` body;
3. context cleanup at the end of a `with`;
4. the step between a successful acquisition and its registration for release.

If acquisition succeeds, release runs. Blocking primitives inside a masked region wait uninterruptibly unless explicitly marked interruptible (`poll`). Masks nest; inner regions restore the outer mask state.

### Release masks as built

1. **Which `Close` is a release.** The checker marks `Info.Closes` on any `Close` whose sole parameter is its receiver (a named `Closer` or pointer to one) with no result or error row (R1, R2), and on calls/values resolving to it or an operation's `Close()`. Lowering reads `Info.Closes`, never the spelling alone.
2. **One boundary.** `runtime/v1` runs frame exit actions, owned-task drains, and checked `Close` bodies through `release` / `v1.Release(t, body)`, which masks `t`, runs via `rt.Release`, and unmasks in a `defer`. On the native runtime, `compiler/nativert` runs every frame exit action, resource `Close`, context restore, and C lock guard through the fiber's `ErgoExits` boundary under `f->mask > 0`, isolating each action in its own `ErgoUnwindFrame` so a defect inside an action increments the fiber's defect count and never skips earlier-registered releases.
3. **The mask is in the body.** Lowering wraps every checked `Close` body (including its frame scope, entry poll, and checkpoints) inside `Release(env.task, func() { … })`, covering direct, dot, operation, function-value, method-value, and `with`-cleanup calls. A capability's `Close` is refused ([resources.md](resources.md#context) R24). Release routes require `//ergo:release` in the runtime binding catalog.
4. **Inside the mask.** Stops arriving before or during release stay pending until the caller's next interruption point; blocking waits inside are uninterruptible; no poll precedes a checked `Close` call ([I1](#i1-interruption-points) 2).
5. **Causes.** Defects in a release join the caller's cause ([Exit causes](#exit-causes) 4) rather than converting to typed failures or masking earlier defects.

## Exit causes

Status: **partly implemented**.

1. A task ends with one exit: a success value, or a cause holding one or more of a typed failure, a defect, and an interruption.
2. **Interruption is not a typed error.** No error row names it, and every `catch` passes it on ([rows.md](rows.md#catch)). Even in functions with no error row, interruption propagates out of the frame (via `rt.Interrupted` panic recovered at task boundaries).
3. **Defects.** A Go panic in Ergo code (including `die payload` in a `defects` function producing `die at main.ergo:12:3: payload`, bounds faults, division by zero, and integer overflow, which is specified and not built yet: `panic: integer overflow at FILE:LINE:COL`, [types.md, Integer overflow](types.md#integer-overflow)) is a defect. Child defects re-raise in the parent on every join path except `task.ExitOf` (Tasks 13).
4. **Release defects.** A defect or interruption during release joins the cause beside the body's outcome; no cause is dropped.
5. **Stop wins.** If stopped while running, interruption overrides body success, and any returned value is released exactly once: `Task` owners release via `Task.Drain` (Tasks 12); `timeout.After`, `tasks.Race`, and `tasks.Transform` release masked via hidden result release; `rt.Scoped(t, release, body)` releases successful results on shutdown failure after scope releases, joining release defects.
6. **Entry.** When `main`'s exit is a cause, `Main` prints each reason on stderr and exits 2 if any reason is a defect, 130 if every reason is an interruption, and 1 otherwise: `error: VALUE`, `panic: VALUE` (plus task chain if below `main`, Ergo call chain innermost-first from `RegisterCalls` without Go runtime frames, and Go stack), and `interrupted`. Non-lowered boundaries (such as test runners) use `Capture` and `Raise` so causes pass unchanged. Package-level `let` initializers run inside `Main` in Go initialization order before `main`. **Fatal errors.** Stack overflow (`ergo_stack_overflow` or kernel stack guard page), host OOM (`mmap`/`ergo_alloc` returning nil), hardware fault signals (`SIGSEGV`, `SIGBUS`, `SIGILL`, `SIGFPE`, `SIGABRT`), internal runtime invariant corruption, and concurrent map writes are unrecoverable fatal errors (status 2; no exit actions run on an exhausted or corrupt stack). Byte-budget and step-budget exhaustion are not fatal: they unwind the fiber (Tasks 15) and report `OverBytes` or `OverSteps`. **Heap floor.** Before `main`, `Main` retains an unscanned 16 MiB ballast unless `GOGC` or `GOMEMLIMIT` is set. A program that chooses its own collector policy gets neither floor, whether it chooses by `GOGC` or `GOMEMLIMIT` in its environment or by a pace provider that sets the percent: the pacer (`rt.Pace`) stops at the next cycle after the program set its own percent, and its stop releases the ballast (`rt.OwnPace`).
7. **How exits cross lowered code.** Lowered functions return typed failures in their result (last Go result on the Go route; tagged union on the native route). On the Go route, interruptions, recorded exits, and fresh defects travel as Go panics recovered at task boundaries so `catch` never intercepts them (rule 2; [rows.md](rows.md#catch) 6), and boundaries record fresh defects with the faulting `//line` stack. On the native route, interruptions, budget overruns, and containable defects (`die` in a `defects` function, failed `assert` or `where` refinement, bounds and negative-length checks, software division by zero, and checked runtime contract violations) unwind the running fiber's stack frames via `ergo_unwind` using a static `.rodata` return-PC live-slot table up to the innermost `ErgoUnwindFrame` boundary (`task.Go`, `tasks.Set` member run, or individual exit action), running each frame's `ErgoExits` actions LIFO before dropping that frame's live counted stack slots at zero hot-path instruction cost on calls that do not unwind.
8. **`os.Exit`.** `os.Exit { Code os.Code, Message string }` ([stdlib.md](stdlib.md#os)) alters rule 6 when it is the sole reason of `main`'s cause:
   1. `Main` writes `Message` plus newline to stderr with no `error:` prefix (nothing if `Message` is empty) and exits with `Code`.
   2. `Code` has type `type Code int where (1 <= it && it <= 125) || (129 <= it && it <= 192)` (`os.ParseCode` fails `Unsatisfied` outside range; 130 + `"interrupted"` matches `os.Exit{Code: 130, Message: "interrupted"}`). Foreign Go callers hitting an invalid code print `Message` then `error: os.Exit code N is outside 1..125 and 129..192` and exit 1.
   3. Any defect in the cause wins (status 2).
   4. Beside any other reason, `os.Exit` prints as `error: os.Exit{Code:N Message:TEXT}` and exits 1 (or 2 under 3).

## Exit actions

Status: **implemented** in `runtime/v1` (`OnExit`, rule 5), masked.

1. `scope.OnExit() { … }` registers a block on the innermost enclosing function, running LIFO on every return path, masked ([I2](#i2-automatic-masks)).
2. Function declarations, function literals, `task.Go` blocks, and exit-action blocks are functions here; `with`, `if`, `match`, and loop bodies are not (an `OnExit` inside a loop registers once per iteration). Whether other call blocks (`timeout.After`, `sync.Atomically`) count is undecided.
3. Cleanup at `with` end is resource release, running before the enclosing function's exit actions ([resources.md, Context ownership as built](resources.md#context-ownership-as-built)). An `OnExit` inside a `with` runs at function return and cannot need a capability that `with` provides (S108).
4. The block reads its captured variables when it runs, unlike Go `defer`'s eager argument evaluation.
5. **What the runtime adds to `defer`.** Lowering gives any function registering an exit action or starting a task one frame scope ended by its first Go `defer`: each block runs masked ([I2](#i2-automatic-masks)), its defects join earlier reasons ([Exit causes](#exit-causes) 4), exit actions and owned tasks share one LIFO list (tasks started after an action drain before it runs, law R2), and each running block is its own frame whose tasks and nested exit actions finish before the outer frame continues.

An `OnExit` in a machine state's work sees the entry's opening state; to see the entry's last state use the state's exit action ([Machines and actors](#machines-and-actors) 12a). **Traced releases.** On `rt.TracedRoot`, `runtime/v1` reports each exit action and owned-task drain via `rt.Release` in causal order (panic event -> nested releases -> action's release event, closing any open release capability calls) with identical exit to an untraced run.

## Timeouts

Status: **lowered** (`v1.After`, taking `Scheduler` as hidden argument).

```go
let payment = try timeout.After(500ms) { Gateway.Authorize(order) }
```

```text
func After[T, E, R](d duration, body own func() T fails E needs R) T fails E | Expired needs Scheduler | R
```

The callback is escaping (it runs on a child task) and cannot capture caller-owned resources without admitted transport; a `tasks.Set` used inside is acquired inside the callback.

1. `timeout.After(d) { block }` needs `import "timeout"`, a `duration` (S108, non-fallible S105), and a block (S108).
2. It charges `Scheduler` plus the block's requirements ([rows.md](rows.md#capability-rows)).
3. The block is a function literal and failure target: `try` inside it escapes into `timeout.After`, giving error row `E | Expired`.
4. The block runs as a child task. If the deadline fires first, the child is stopped and drained before returning `timeout.Expired` (cleanup beats deadline punctuality). If the block returns before the stop ends it, that value is kept and never dropped.
5. An unmasked `timeout.After` stopped by an outer task stops and drains the child; any defect raises, and outer interruption wins over `Expired` (even if `timeout.After` is caught).
6. A defect of the body (or `Sleep`) raises in the caller and is never turned into `Expired`.
7. Inside a mask ([I2](#i2-automatic-masks)), only an unmasked child or `poll` is stopped at the deadline; a masked body completes before `timeout.After` returns.
8. **Deadline.** `After` arms one alarm on the `Scheduler`'s `AlarmClock` (via `rt.AfterSpan`: `time.AfterFunc` on host, timeline alarm on `time.Manual`/`testing.VirtualClock` acting after other events of its instant), disarms it, and drains the body before returning; only a `Sleeper` without `AlarmClock` falls back to a `Sleep(d)` child task.
9. **Lowering.** The block lowers as `func(*rt.Task) (T, error)` with a copy of the caller's environment; `timeout.Expired` is `v1.Expired`.
10. **PopWithin.** `timeout.PopWithin(q, d)` pops from `queue.Queue`, failing `Expired` if `d` elapses or `Closed` on an empty closed queue (`v1.PopWithin`, no child task). If immediately ready, no timer is armed; otherwise it parks via `rt.ParkEither`, re-checking the queue after fire so values arriving at deadline are taken or left untouched, and disarms before returning.
11. **Deadline.** `timeout.NewDeadline()` allocates a re-armable deadline on `Scheduler.Alarms` (`Arm(d)` arms host `time.AfterFunc` or virtual/manual timeline; no task/sleep); `timeout.PopBefore(q, dl)` waits until a value is taken (leaving the deadline armed) or `dl` fires (`Expired`, disarming it). Virtual-clock alarms track `running` callbacks so `Settle` and auto-clocks wait for woken tasks. A `Sleeper` without `Alarms` defects.

## Observability and supervision

Status: G1, G2, and G4 (immediate restart within lifetime budget; `supervise.Decide` adds windows/backoff in [stdlib.md, Tasks](stdlib.md#tasks) 18–20) are implemented; G3 is **designed, not yet implemented**.

### G1. Context through `with`

Status: implemented for string values.

1. `with` accepts context values as well as contexts: `with trace.Span("ingest") { with log.Annotate("region", "eu") { … } }`. Multiple operands nest left-to-right ([rows.md](rows.md#with)).
2. A value is a context value when its type defines `func contextKey(v T) string` and `func contextText(v T) string` with empty rows, same visibility as `T`. Contexts and context values share one namespace in a package (conflicts are S108; rejected protocol operands are S108; non-context variables stay S109 naming 196x).
3. The operand evaluates once in the enclosing frame before the region opens; failure/defect prevents opening. Values are stored under `(declaring package namespace, protocol key)` (`std:<path>` for std, import path for user packages); reads pass the declaring package as a hidden argument so user types cannot forge `trace`/`log` keys.
4. Inner bindings of the same key shadow outer ones and restore on every exit (normal, failure, defect, stop) in LIFO order. A context `with`'s `Close` sees outer bindings only.
5. Bindings are immutable and inherited by tasks started inside the block; tasks drop their bindings on finish. The region owns no task.
6. Restarted tasks inherit the values captured by their factory.
7. Reading a context value (`trace.Current`, `log.Annotation`) is effectful (impure footprint, empty rows; [rows.md](rows.md#footprints)); `with` adds the operand and protocol footprints.
8. v1 payloads are strings; typed/mutable payloads are follow-ups.
9. Dynamic-extent `with` bindings provide scoped values inherited by child tasks without explicit threading.

### G2. Fork-tree defects

Status: implemented for `task.Go` and `tasks.Set` members.

1. Each task records its number, parent while running, and fork site (`middle calls task.Go at main.ergo:12:11`, or `main` for root), preserved across `Task` moves.
2. A defect is recorded once on the panicking task's goroutine (or at its boundary if no frame catches) with panic value, Go stack, task chain, and context-value snapshot ([G1](#g1-context-through-with)), and travels untouched across joins and releases.
3. When `main` exits with a defect, exit status is 2 and stderr writes:

   ```text
   panic: runtime error: index out of range [3] with length 1
   	leaf at main.ergo:7
   	middle calls leaf at main.ergo:13:43
   	task #3 middle calls task.Go at main.ergo:12:11
   	  context std:trace.span="ingest" std:log.peer="10.0.0.4" std:log.region="inner"
   	task #2 main calls task.Go at main.ergo:22:12
   	task #1 main
   ```

   - First line: `panic: VALUE`, appending ` (in an exit action)` if raised in `OnExit` or `Close`.
   - Ergo frames follow, innermost first (`F at FILE:LINE`, then `F calls G at FILE:LINE:COL` relative to `ergo.mod` or source dir, collapsing recursion as `(N times)`; `OnExit` shows action frames then registering function at exit/panic site), stopping at the failing task's body with no Go runtime frames.
   - Task chain from failing task to `main` follows when > 1 task or context values exist.
   - `context` line under the failing task lists active unshadowed `PACKAGE.KEY="TEXT"` entries outermost first (`std:trace.span` for trace spans).
4. Every reason survives: `Stop`/drain drop child typed failures but keep defects; `Wait` keeps all reasons; release defects join; `catch` passes defects and interruptions through unchanged.
5. Ancestry retention is bounded to 32 tasks (deepest first), marking truncation with `... (the chain is cut at 32 tasks)`. Completed tasks clear parent links; defects store copied frames, not task pointers.
6. Each defect copies its own frames, fork-site chain, and context snapshot rather than holding live parent tasks.

### G3. `ergo ps <pid>`

1. `ergo ps <pid>` prints the live task tree (state, wait reason, span, restarts).
2. Served over a debug endpoint with identical CLI and MCP schema.
3. Spans map to checked definition identities linking to source and `ergo inspect`.

### G4. `tasks.Set`

1. `tasks.NewSet[E](policy)` owns tasks and drops finished ones ([stdlib.md, Tasks](stdlib.md#tasks) 11–17). It is a resource (`Close` = `Stop`, LIFO release, movable, single-task owner).
2. `policy` is `tasks.FailFast | tasks.LogFailures | tasks.Restart{Limit}`: `FailFast` stops the set on first failure/defect; `LogFailures` logs to stderr and drops; `Restart` re-runs defects up to `Limit` times per `Go` (typed failures and exhausted budgets act as `FailFast`).
3. `tasks.Go(set, body)` takes an escaping `body`, lending resource captures when the set drains before their roots ([resources.md](resources.md#closures) R31, R32) and moving otherwise (R12). Failed admission releases only moved captures; member roots release moved captures after the last run.
4. Each restart runs the same function value from its original captures and may only lend (never consume) root-owned resources (R30); per-run resources are acquired inside the run.
5. Supervision restarts from initial closures under a bounded intensity.

### G5. Go's tools

Status: **implemented** (`runtime/obs`).

1. `ergo build|run|test --go-trace` links `runtime/obs`, `runtime/trace`, and `runtime/pprof` (`-tags ergogotrace`); without the flag, none are linked.
2. `ERGO_GO_TRACE=FILE` traces `main`'s root to Go's tracer; `flight:FILE` keeps an in-memory flight recorder written to `FILE` on first defect. Can run alongside `ERGO_TRACE`.
3. Each Ergo task maps to a Go user task (`trace.NewTask`, named by its span) under its parent; each capability call is a task region, and defects log `ergo.defect`. Regions left unpaired by an unwind are dropped rather than ended on another goroutine.
4. Each task's goroutine carries the pprof label `ergo.def` set to its span (inherited by child goroutines) so `go tool pprof` groups samples by Ergo definition.
5. Traces and pprof labels inherit Go's runtime trace regions and task-label propagation.

<a id="channels"></a>

## Queues

Status: **implemented** in `runtime/v1` (`queue.go`), checked in `std/queue` ([stdlib.md](stdlib.md#v1-packages-task-scope-queue-and-slice)), with task-aware waits.

Ergo has no channels (`chan` and `select` are reserved), no nil queues, and no direction types. `queue.Queue[T]` is a fixed-capacity FIFO queue.

1. **New.** `queue.New[T](capacity)` creates an open empty queue (`0` is rendezvous; `< 0` defects).
2. **Push.** `q.Push(v)` appends `v`, blocking FIFO while full.
3. **Pop.** `q.Pop()` removes and returns the front element, blocking while open and empty, or failing `queue.Closed` (rule 5).
4. **End.** `q.End()` half-closes admission idempotently without waiting or failing; queued values remain readable. Because its release is not `Close`, `Queue` of plain values is not a resource ([resources.md](resources.md) R1).
5. **After End: `queue.Closed`.** `Push` on (or waiting during) a closed queue fails `queue.Closed` without enqueueing. `Pop` drains existing elements then fails `queue.Closed`. Closed is a protocol outcome in error rows, distinct from external stop interruption ([Exit causes](#exit-causes) 2).
6. **Values.** `q.Values()` returns `Seq[T]` (Go `iter.Seq[T]`), popping FIFO until closed and empty; early loop exit leaves remaining values queued.
7. **Delivery.** Each successful `Push` is taken once by `Pop`, `Poll`, or `Values` in FIFO order; failed `Push` values are never taken. Concurrent callers are safe (`Pop` wake order unspecified). Plain values copy; `queue.Queue[Res]` is a resource (`Push` takes `v`, [resources.md](resources.md) R1, R13) whose `Close` ends admission and releases remaining elements LIFO, while a failed/stopped `Push` releases its element.
8. **A stop reaches a waiting Push or Pop.** `Push`, `Pop`, and `Values` steps are interruption points ([I1](#i1-interruption-points)) taking the caller's task as hidden first argument. Stopping before or while waiting raises interruption (never `queue.Closed`) without inserting or consuming a value; inside a mask ([I2](#i2-automatic-masks)) waits are uninterruptible.
9. **Poll.** `q.Poll()` returns `Some{v}` if immediately available (or from the oldest waiting `Push` when capacity is 0) else `None`, never waiting and taking no task. `None` does not distinguish open from closed empty queues.
10. **Len.** `q.Len()` returns queued count `0..Cap` without waiting (excludes waiting `Push`es, so always 0 when capacity is 0).
11. **Offer and Cap.** `q.Offer(v)` enqueues immediately or fails `queue.Full` (including when capacity is 0 or a `Push` waits) or `queue.Closed`, never waiting and releasing taken resources on failure. `q.Cap()` returns capacity. `q.Slide(v)` atomically evicts the oldest element and appends `v`, returning `Option[T]` for the caller to own/release ([stdlib.md, PubSub and send strategies](stdlib.md#pubsub-and-send-strategies)).

## Runtime laws for task, scope and queue

The runtime laws in `runtime/v1` run under `go test -race`.

| Law | Contract | State |
| --- | --- | --- |
| R1 | Exit actions run LIFO; loop iterations run once per iteration. | tested |
| R2 | Function end drains unconsumed tasks before earlier exit actions; an action block drains its own tasks before the next action runs. | tested |
| R3 | Owner failure drops abandoned task typed failures and keeps defects; normal end drops unobserved typed failures. | partial (Tasks 12) |
| R4 | Completed `Wait` delivers exit; interrupted `Wait` delivers neither value nor typed failure. | tested |
| R5 | `Stop` and interrupted `Wait` return after the task's exit actions. | tested |
| R6 | All causes survive; only a sole typed failure reaches `catch`. | tested |
| R7 | `catch` runs in the failing function. | lowering |
| R8 | `timeout.After` takes deadline from caller's `Scheduler`, drains body before `Expired`, keeps body value if first, raises defects, drains on caller stop. | tested |
| R9 | Ended frames admit no tasks or returned `Task`s. | partial (Tasks 11) |
| R10 | Tasks link to owner before running, finish before owner returns, and frames hold only unconsumed tasks. | tested |
| R11 | Making a value runs nothing. | direct calls |
| R12, R13 | Provision and layer builds. | `with`/`context` lowering |
| R14 | Virtual time. | no clock in `runtime/v1` |
| R15 | Panics are defects and exit actions still run. | tested |

Queue interleaving, model, and stress suites verify FIFO delivery, `Len` bounds, closed/stop behavior, and zero goroutine leaks.

## Tests

Status: **implemented**. `ergo test FILE [--seed N] [--states N] [--law NAME] [--skip-law NAME] [--receipt FILE] [-work]` checks and builds the test binary (`build.ModeTest`, distinct emission cache module from `ergo run`) and runs it in a temp dir (SIGINT 130, SIGTERM 143).

1. **Order.** Tests run once in source order after package `let` initializers; `main` is not run or required.
2. **Verdicts.** Passing examples print `ok Name`. Properties run by the law rule ([types.md](types.md#laws) 10): listable parameter domains within caps (256 per type, 4096 combinations) exhaustively print `ok Name (proved: all N cases)` or stop at `FAIL Name (case K of N, every value: x = …): …`; otherwise 100 generated cases print `ok Name (100 cases)`. A law's pins ([types.md](types.md#laws) 16) run first, as its cases 1 to k in the clause's order, before the stored cases of `ergo.cases` and the listed or drawn ones, whose numbers and draws they leave as they are: a pin draws nothing, so drawn case K is still case K and a tape stored before the pin clause was added replays the same values. A law whose pins hold adds their count to its line: `ok law L (100 cases, 2 pins)`, `ok law L (proved: all 4 cases, 1 pin)`, `ok law L (100 cases, 2 pins, 1 extra case(s): digest changed)`. A refuting pin prints `FAIL law L (pin 2 of 2: b = 5787465302775143014, k = 1): …` and its replay line without a seed, `replay: ergo test <path> --law L` (the pins run first at any seed). A refuted drawn case prints, after its message, the pin that holds it, ready to paste into the clause: `pin (50, ""),`; the line is left out when a value has no exact literal (a function, a capability or operation type, a type parameter, a duration, a refined type, a pointer, an array, a NaN, an infinity or -0, a record with another package's unexported field). An over law's plan is its table ([types.md](types.md#laws) 17): every row runs, in order, each a case of its own, none drawn and none shrunk, whatever the case count (a table of 300 rows runs 300). Its evidence word is `vectors`, never `proved` (the law decides the listed rows and no other value): `ok law L (vectors: all 6 rows, RFC 4231 §4.2-4.8)` (`vectors: 1 row` for one). The first row that refutes prints `FAIL law L (row 3 of 6 of rfc4231: v = vector{…}): …` and its replay line without a seed; the run goes on to the next law. Failed `assert` prints `FAIL Name: assert failed at file:line:column: text` (plus `: left L, right R` and multi-line diff for shown comparisons); escaped failures print `FAIL Name: a failure escaped the test at file:line:column: text`. Both continue the run.
3. **A defect fails its test.** A body's defect (an exit action's included) prints `FAIL Name: defect: <reason> at <site>`; later tests run and the run exits 2. A package-init defect stops it ([decisions](../decisions.md), 2026-12-06).
4. **Summary and status.** Ends with `PASS (N tests)` (exit 0) or `FAIL (K of N tests)` (exit 1), appending `, S skipped` when skipped. `skip "reason"` (contextual keyword `skip` + non-blank uninterpolated string literal; S108 `"skip statements are only allowed in a test or law body"`, S001 on interpolation; allowed only directly inside a test or non-rewrite/non-reachability law) prints `skip Name: reason` (`skip law T.L for P: reason`) and counts as skipped. Unexpected skips fail `ergo test` with exit 1 (`FAIL: N unexpected skips`) unless listed in `expected-skips` beside `ergo.mod` (or package dir) with `# reason` comments; stale entries in `expected-skips` also fail. `--run REGEX` / `--law NAME` / `--skip-law NAME` select tests and laws (`--skip-law` requires `expected-skips` entry unless all laws are skipped or matched).
5. **Replay.** Unlisted properties draw 100 cases from `--seed N` (default 1) + test name; failures shrink by binary search and adjacent decrements on integer tape components (work-counter bounded, not timed) and print `replay: ergo test <path> --run NAME --seed N`.
6. **Generators.** Derived from types:
   - **Ties.** Two or more unconstrained parameters of identical type repeat an earlier value with probability 1/4 (`testgen.Stream.Tie`).
   - **Near variants.** A `where` parameter referencing an earlier same-type parameter tries a fresh draw (1/4) then deterministic single-bit/byte/±1/sign/field/element near variants, else falls back; non-referencing `where` parameters retry up to 100 times. Excluded cases do not run; ok line reports `(100 cases, K with distinct admitted values)`, or skips with `skip law …: no admitted case had a searched value distinct from its source within the near variants (100 cases); reach such values with a generator (func New…) or a law that names them`.
   - **Size.** Case `K` has size `N = K/4` (0..25), halving collection bounds at each nested level.
   - **Strings.** Half 0..5 units, half 0..N; half ASCII/UTF-8 runes, half quotes/backslashes/control bytes/DEL/invalid UTF-8/astral/BMP/printable ASCII.
   - **Integers.** 40% `-10..10`, 15% width edges (`0`, `±1`, `8/16/32/64`-bit bounds), 15% `-999999..999999`, 30% full 64-bit, wrapped to target width.
   - **Floats.** Half small half-integers, half finite values.
   - **Classes.** Licence runs test every named class of a parameter type before drawing (string lengths up to 4096+, 8 unit classes + truncated UTF-8; int edges; float signed zeros/infinities/NaN/subnormal/extremes; slice lengths; listable values).
   - **Constructors.** Named types with a rowless single-result `New<T>` (or `new<T>` for unexported) call it with generated args; otherwise fields are generated inside `T`'s package. `duration` generates nanoseconds.
   - **Capabilities.** Operation types with a rowless `New<I>` generate values; others use a declared `testing.Script[S]` or are skipped.
   - **Functions.** `func()` with empty rows and no type params generates `func() {}`; other function parameters use pure tables in licence runs.
7. **Laws.** After tests, runs each law over each declared provider and context ([types.md](types.md#laws) 10); `--law`/`--skip-law` filter by report title (`law T.L for P`). Reachability laws (`types.md` Laws 13) run BFS (`--states N`).
   - **The licence run.** Top-level rewrite laws run in the check-time evaluator against parameter classes (and pairs of classes) plus 1,000 drawn cases (0..25), evaluating each side twice across working dirs/env/TZ (`not a function of its arguments` on mismatch) and comparing by key equality (`the law is false: <lhs> gave …, and <rhs> gives …`). Prints `licence law L: <verdict>[: reason] [at (x = …)]; N cases; classes …`, records refuted cases in `ergo.cases`, and writes `law <pkg>.L <verdict> by eval h1:…`. Only `validated` licenses rewrites; laws over function parameters test pure function families at `int`.
8. **Law receipt.** `ergo test DIR --receipt FILE` writes schema-1 JSON (`schema`, `source`, `revision`, `seed`, `target`, `laws` with `run`, `status` [`proved`|`tested`|`refuted`|`skipped`], `cases`/`search`, `counterexample`, `why`, plus `"rewrite": true`, `admitted`, `instances` for rewrite laws). Defects write no receipt.
9. **At check time.** `ergo check FILE|DIR [--seed N] [--eval-steps N] [--eval-bytes N]` runs tests and laws in-process matching `ergo test` order/seed. Defects stop and exit 2; refutations exit 1. Package initializers run once under a 50,000,000-step bound separate from `--eval-steps` (1,000,000 default); hitting it marks obligations `incomplete` with `"the package initializers of P used the initializer bound of 50000000 steps (the bound of the initializers, not a law's budget)"`. Obligations hitting tasks, hosts, unsupported natives, or Go-backed providers report `skipped` or `native` without changing exit status.
10. **Law ledger.** Rewrites apply only from checked-in `ergo.laws` beside `ergo.mod`, sorted lines: `law <pkg>.<Type>.<Law> for <pkg>.<Provider> [at (c, …)] [under <build>] <verdict> [by <run>] [with <key>,…] h1:<digest>`, `law <pkg>.<Law> [under <build>] <verdict> [by <run>] [with <key>,…] h1:<digest>`, and `fact go <import path>.<Func> <fact> <param> <verdict> [by <run>] [with <key>,…] h1:<digest>`. `under` names `goexperiment.*` tags and differing platforms. `h1:<digest>` hashes `ergo-laws/2`, reached declarations' tokens, provider closure, instance, and foreign keys; comments/whitespace/unreached edits stay current.
    - **Switches.** `ergo build -rewrites=on|proved|off|canary[=N]` (`on` default; `off` disables; `canary` checks left side every `N`th call). `ergo test` shadows every matched site and defects on divergence.
    - **Shadow refutations.** Divergent shadow sites write `law <pkg>.<Law> refuted by shadow h1:…` and the failing case to `ergo.cases`.
    - **Writer.** Plain passing `ergo test` (with a `main` package, using the law verdict store to skip unchanged runs) updates module entries, keeps other binaries' live entries, drops removed declarations, and prints `ergo.laws: N entries changed`. `std/ergo.laws` is regenerated via `go run ./scripts/stdlaws`.
    - **Readers.** `ergo build|run` never run laws; stale/missing entries fall back to reference lowering and print `ergo.laws: main.Counter.Joins for main.Tally at (2, 3) is stale; run ergo test` (or `is missing`), while `--locked` refuses. `ergo inspect` reports each site's state.
    - **Producer record.** Binaries with rewrite laws embed `ergo producer: ergo.laws entries sha256:<hex>; rewrites applied N`.
11. **The test's ambient** ([rows.md](rows.md#tests-ambient)). Tests/laws building a context with `needs TestAmbient` get a fresh `TMPDIR` folder; confined hosts (`fs/exec/os.NewTestHost`) return `Denied` outside it (Linux sandboxes `exec.NewTestHost` to that folder). Recursive `ergo test DIR/... --receipt PATH` writes `PATH/<module>/<package>.json`; `--law` requires at least one matching package across the selection.

**Harnesses** (operation member `test H`, [grammar](grammar.md#declarations) 11):

1. `H` has the shape `func H(run R, body func() fails F needs D) fails F`. `R` is a record of `D`'s package whose fields are exactly `Name string, Seed uint64, Site string, Source string`. `F` is a record of the package with exactly the field `Message string`. `H` has no type parameters and an empty needs row. Any other shape is S108: `"test harness H of D must have the shape func H(run R, body func() fails F needs D) fails F, with R a record {Name string, Seed uint64, Site string, Source string} and F a record {Message string}, both of this package; "` followed by the part that differs.
2. A zero-parameter test, or a zero-parameter top-level law whose header names the capability (`law L() needs D { … }`, [grammar](grammar.md#declarations) 11), may call a capability with a harness as if a `with` provided it; other capabilities remain S102. Two harness capabilities in one test body are S102 `"a test body runs under one harness; …"`; a law's needs clause names exactly one, and any other needs clause is S108 at the word `needs`. Parameterized tests remain S102, and a law with no needs clause that calls a harnessed capability is S102 with its fix: `"…; say so in the header: law L() needs D"`. The self-hosted checker admits the law's header and still refuses it (S108 "… a law that takes a harness is not run yet …") until the runner runs a law under its harness; the Go route refuses every law's needs clause (S108 "a law's needs clause is not checked yet").
3. The checker rewrites the body to `H(R{Name: "T", Seed: <the run's --seed>, Site: "file:line", Source: <the source>}, func() fails F needs D { BODY }) catch { case F as failed: <report>(failed.Message) }`. Each `assert x` in `BODY` lowers to `if !(x) { return F{Message: "assert failed at file:line:col: x"} }`, appending `: left L, right R` (and string line diff) for shown comparisons (printable types evaluated once left-to-right). Failed harnesses fail with `FAIL T: <Message>`.

## Machines and actors

Status: **machine plan values, `Emit`, state timers, `machines` pure runs (items 8–10), and `actor.StartMachine` (item 11) are implemented; `actor.Start`, `StartAgent`, `Address`, and item 7 resource rules are not yet**.

A machine value `X` lowers to a zero-size Go plan value (`Initial()` computed once at start after package `let`s in init order if reached; `Step(s, e)` calls `step` directly, omitting `Env` when pure and `Env`-free) and converts to `Machine[S, E, O, F, R, W]`.

```go
type State = Closed | Open | HalfOpen
type Signal = Failure | Success | Retry

func step(s State, sig Signal) Decision[State, string] fails ProbeDown needs Probe {
	match (s, sig) {
	case (Closed, Failure):
		return Enter{Open{sig.Endpoint}}
	case (HalfOpen, Success):
		return Enter{Closed{0}}
	case (_, _):
		return Ignore{}
	}
}

type Breaker machine[State, Signal] {
	initial: Closed{0},
	step:    step,
}
```

1. **Machine.** `type X machine[S, E] { initial v; step f }` declares a machine over union/record `S` and `E` (tuples are refused). All entries (`initial`, `step`, `after`, `work`, `exit`) are expressions checked in closed context (only `step` may have rows); computed builder-literal entries specialize once at start. Type parameters are scoped across `S`, `E`, and entries.
2. **Decision.** Steps return `Enter{next}` (new entry, even on same variant), `Stay{next}` (keeps entry), `Emit{next, output}` (new entry + output), `Tell{next, output}` (keeps entry + output), `Ignore{}`, `Reject{}`, or `Done{output}` (terminal). Only first state, `Enter`, and `Emit` open an entry; `Stay` and `Tell` preserve timer, work, and children.
3. **Totality.** The step switch is total over `S × E`.
4. **Inspection.** `ergo inspect machine` draws the step's static graph (computed entries report `no graph: computed step`, etc.; pure-footprint helpers inline into the graph).
5. **Protocol.** A machine is a plan run by any lawful provider (such as std `actor`).
6. **Actors.** (owner: `"Let's see if we can make actor a library mechanism"`). An actor owns its state on its own task; `Send` waits only on a full inbox in admission order; `Stop` closes admission, interrupts, answers queued `Ask`s with `actor.Stopped`, releases queued messages and state, and returns any typed failure plus defects. `actor.StartMachine(m, capacity, sink)` runs a `Machine` (`Ask` returns decision or failure; `Send` step failure ends the actor); `actor.StartAgent(initial, capacity)` + `actor.Call(a, f)` borrow `*S` without escaping ([types.md](types.md#borrows) 1, 4; R17, R30, R33; `f` has empty `needs` but runs on the actor's task with I1 points); `actor.Supervise` restarts after defects within budget.
7. **Owner and address.** `actor.Actor[M, E]` is a resource (R1, R14; owner scope stops it, `Stop` consumes it); `actor.Address[M]` copies into tasks and fails `actor.Stopped` after end.
8. **Machine values and the pure run.** A fieldless machine's value is bare `X` (`X{}` is S108 `"a machine is written bare: X"`). `X` converts to `Machine[S, E, O, F, R, W]` ([types.md, Assignability](types.md#assignability) 6):
   - `machines.Run(m, signals)` folds `m` from `m.Initial`, returning `Finished{State, Output, Emitted}`, `Running{State, Emitted}`, `Rejected{At}`, or `step`'s error/needs failure; timers never fire.
   - `machines.From(m, initial, signals)` folds from `initial`.
   - Flat signal unions implement `ErgoVariant() string`, enabling static variant names and single-load dispatch.
   - `machines.Laws` provides standard algebraic step laws.
9. **State timers.** Optional `after: fn` (`func(s S) Option[machines.Timer[E]]` with empty rows, optional `Exit`/`Work`/`After` helpers) arms a timer per open entry:
   1. On entry open (first state, `Enter`, `Emit`), `after(s)` returning `Some{Timer{In, Signal}}` (`In <= 0` defects with `v1.MachineTimerDefect`) arms for `In`; `None` arms nothing.
   2. `Stay` and `Tell` keep the active timer unchanged.
   3. Entry end cancels its timer; stale timer signals carry an old epoch and are dropped (runner contract rule 6).
   4. Fired timer signals step normally, except `Reject` is treated as `Ignore`.
   5. **Order on a clock.** Signals arriving at a timer's deadline step before the timer fires; earlier due timers fire first.

   `machines.RunTimed(m, trace, end)` is the pure timed fold (`fails Rejected | F needs time.Clock | Scheduler | R`), advancing on `Scheduler` without wall time.
10. **A machine's input.** If `initial` is a rowless non-generic function `start(args…) S`, `X` converts to `InputMachine[I, S, E, O, F, R, W]` (converting to `Machine` is S108 naming `machines.Start`); `machines.Start(m, input)` produces `Machine`.
11. **The live machine runner.** `actor.StartMachine(m, capacity, sink)` (`sink` is `escaping`, [types.md](types.md#function-values) 2) runs `m` on a child task (`v1.MachineStart`). Runner contract:
    1. **Run to completion.** One task reads one signal at a time, steps, commits, arms timers, and answers before reading the next.
    2. **Order.** Signals enter one FIFO inbox of `capacity` (`0` rendezvous).
    3. **Commit.** `Enter`, `Stay`, `Emit`, `Tell` commit `Next`; `Ignore`, `Reject` keep state; `Done` outputs to `sink` and ends.
    4. **Entry.** First state, `Enter`, `Emit` open a new epoch; `Stay`, `Tell` keep entry, timer, work, and children (`Tell` emits to `sink` first); entry end runs exit actions (rule 18).
    5. **Exit before entry.** On entry end, timer child stops and ends (reusing one `rt.Carrier` goroutine), work stops and ends, exit action runs, then next entry arms.
    6. **No stale signal.** Stale timer/work signals carry an old epoch, are dropped, and increment `a.Dropped()`.
    7. **Timer.** `m.After` arms a sleep on caller's `Scheduler` before publishing the entry; `In <= 0` defects (`panic: a Machine built from parts: the timer of state Idle{n:1} has In 0s, which is not positive; a timer waits a positive duration`, answering `Ask`s with `actor.Stopped`).
    8. **End.** On `Done`, `Send`/timer failure, defect, or `Stop`, inbox closes, open entry's exit action runs, queued `Ask`s get `actor.Stopped`, queued `Send`s drop, and queued `State` gets last state.
    9. **Failure.** `Ask` step failures return to asker and keep running; `Send`/timer step failures and defects end the actor (`Stop` returns/raises them).
    10. **Reference.** Matches `machines.RunTimed` on virtual clocks, except `Reject` on an `Ask` keeps running.
    12. **Observers** and 13. **Drain**: item 13.
    14. **Children**: item 14 (children stop LIFO before timer, work, and next entry).
    18. **Exit actions**: item 12a (runs once per opened entry after children, timer, and work stop, before next entry).
    11. **Work.** Starts after commit and timer arm before publish; `send` stamps current epoch; entry end stops and drains work before next entry; work defects end actor.
    16. **A manual clock settles.** All actor waits (inbox, full `Send`, `Ask`/`State` replies, `Changes`, `ExitOf`, `Host.Get`, `Stop`/`Drain`, child start/stop handshakes) park in the clock's domain so manual clocks settle cleanly.
    15. **Output with its commit.** `Emit`, `Tell`, and `Done` deliver outputs to `sink` sequentially before answering `Ask` or ending; `sink` defects end the actor.

12. **State work.** Optional `work: fn` (`func(s S) Option[machines.Work[E, R]]`) starts async work per entry:
    1. `machines.Do(run)`: `run` returns `E` sent into the inbox.
    2. `machines.Attempt(run, onSuccess, onFailure)`: wraps fallible `run` into signals.
    3. `machines.Work{Start: func(send entry func(e E)) needs R { … }}`: streaming task (`entry` send is non-escaping and checks actor liveness; `Close`/`Wait`/`With` wait inside the entry's scope).
    4. Interruption on entry end sends nothing; defects end the actor; `Stay`/`Tell` keep running work.

**12a. Exit actions.** Optional `exit: fn` (`func(last S) Option[func() needs R]`) runs cleanup per ended entry:
    1. **Which state.** Receives `last`, the entry's last committed state (opening state or last `Stay`/`Tell`).
    2. **Which entries.** Every opened entry runs its exit action once on every end path.
    3. **Stay, Ignore, Reject** run no exit action.
    4. **Order.** Hosts close, children stop LIFO, timer stops, work stops and drains, exit action runs, then next entry opens.
    5. **How it runs.** Runs on runner's task with `StartMachine` context, masked via `release` (Release masks 2), as its own frame.
    6. **No send.** Receives no `send`.
    7. **Observers.** During exit action, `State`/`Changes` show old state; `Ask`/`ExitOf` wait until it finishes.
    8. **Defect.** Joins exit with ` (in an exit action)`; under `Supervise` ends the incarnation.
    9. **Durable actors.** Not journalled or replayed.
    10. **`scope.OnExit` in a work is unchanged**: it sees work's opening state; state exit actions see `last`.

13. **Observers, `Drain`, `Latest` and `Select`.**
    1. **Observers (rule 12).** `actor.Changes(a, room)` yields `Seq[S]` starting from current state and streaming new committed states until actor end (`Send`/`State`/`Changes`/`WaitFor` do not fail on end).
    2. **Waits.** `actor.WaitFor(a, pred) S fails Stopped` waits for `pred` or fails `Stopped`.
    3. **Drain (rule 13).** `a.Drain() fails F` closes admission, lets already-queued signals finish (and `Ask`s receive decisions), then ends the actor after exit actions.
    4. **Exit.** Actor's exit writes once on runner end; `actor.ExitOf(a)` waits and returns `task.Exit[S, F]` containing defects.
    5. **Latest and Select.** `actor.Latest(a) Option[D]` gives last committed decision; `actor.Select` maps projected state changes.

14. **Child machines.** `actor.Child(send, m, capacity, toParent)` starts a supervised child actor from a work:
    1. **Owner.** Only `entry func(e P)` sends from `Work.Start` (or `entry`-typed helper params) may start children; plain function values are S108. `ActorChildDefect` guards runtime misuse.
    2. **Identity.** Entries track children in start order by identity.
    3. **Outputs.** Child `Emit`/`Tell`/`Done` forward via `toParent` stamped with parent entry's epoch; late outputs are dropped (`Dropped`).
    4. **Lifetime.** On entry or parent end, children stop LIFO recursively before timer, work, and next entry; `Send`/`Ask` to ended child fail `Stopped`.
    5. **Ends.** Child typed failures end only the child; child defects push/raise up to the parent.

15. **Sources and `Can`.** `actor.Feed(a, source Seq[E]) fails Stopped` feeds `source` while `a` runs.
    1. **Owner.** `Feed` spawns a child task of the runner; `actor.OnEnd` runs masked end actions after sources stop.
    2. **Order.** FIFO in source order without entry epoch.
    3. **End.** Actor end closes admission and drains all sources; source defects end the actor.
    4. **`Can`.** `machines.Can(step, s, e)` and `actor.Can(a, step, e)` test whether `step` accepts `e`.
    5. **A fed value has no answer, by design.** Sources ask not `"what did the actor decide"` but `"when has the actor stepped what the source sent"` (use `a.Ask(v)` in a task when per-signal decisions are needed; `time.Manual` `Settle` settles fed signals via `Advance`).

16. **Hosts.** `actor.NewHost[A]()`, `actor.ChildIn(send, host, m, capacity, toParent)`, and `host.Get() A fails Stopped`:
    1. **Owner.** Created in a step, owned by the opened/kept entry (`Ignore`/`Reject`/`Done`/failure or non-step calls close immediately; `recover` hosts bind per 17.6).
    2. **Fill.** `ChildIn` fills an empty host of the same entry once; misuse defects with `actor.ChildIn at …: the host is not an empty host of this work's entry`.
    3. **Get.** Waits until filled or fails `Stopped` if owner entry ended.
    4. **Publish.** Entries with hosts publish after all hosts fill, work first waits, or work ends (`FillBeforePublish`).
    5. **End.** Entry end closes hosts first, then stops children.

    Model-checked by `models/host` (`"proved in this scope"`).

17. **Durable actors.** A durable actor keeps its committed transitions externally and recovers state by replaying signals with its pure step.
    1. **Hooks.** `actor.StartDurable(m, capacity, sink, recover, save)` runs `recover()` on start (`Some{s}` or initial state) and `save(prev, next, sig)` before committing `Enter`/`Stay`/`Emit`; `save` failure defects with `ActorSaveDefect` without committing. A reply a live durable step gives (`actor.Respond`, `actor.Fail`, or an answer to a reply it deferred) leaves only after that step's `save` returned, before the commit; when the step fails, defects or its `save` fails, the caller gets `NoReply` (the output gate, runtime/v1 `ActorHeld`; models/durable `RepliedIsSaved`).
    2. **Journal.** `journal.Journal[S, E]` (`Append`, `Snapshot`, `Load`, `Stale` on CAS mismatch); `journal.Start` replays `Log` (`Diverged{At}` on mismatch) and snapshots every `every` saves; providers `journal/memory` and `journal/file`.
    3. **Pure step.** Replay determinism is enforced statically by empty rows on `step`.
    4. **Dropped signals.** Stale timers/work from an ended entry are dropped before `save`.
    5. **Fold.** Replay matches `machines.From(m, s, signals)`.
    6. **Hosts in a durable state.** Replayed steps bind hosts to the recovered entry until live work fills or ends them.

18. **Supervised actors.** `actor.Supervise(m, capacity, sink, tasks.Restart{Limit})` and `actor.SuperviseDurable(...)`; `actor.Restarts(a)` counts restarts.
    1. **Budget.** Restarts on defect while `restarts < Limit`, not stopped, and admission open (`Limit < 0` defects).
    2. **Fresh state.** New incarnations start from `m.Initial` (or `recover()`, failing with `ActorFreshDefect`) on a fresh epoch.
    3. **The crash.** Ends the incarnation (answers `Ask`s `Stopped`, drops queued `Send`s, keeps admission and `Feed`s).
    4. **Final ends.** `Done`, `Stop`, `Drain`, and `Send`/timer typed failures never restart.
    5. **Checks.** Model-checked by `models/supervise` (`"proved in this scope"`).

15. **Inspection: the graph and the runner's events.**
    1. **Graph.** `ergo inspect machine FILE|DIR [--json]` renders each reachable machine's static transition graph.
    2. **Coverage.** `code.Reader.MachineOf` maps reachable arms and states.
    3. **Events.** Traced actors emit `rt.TraceMachine` events (`start`, `signal`, `timer-fired`, `decide`, `fail`, `timer-armed`, `work-*`, `child-*`, `dropped`, `stop`, `exit`) with variants and positions, never values.
    4. **The arm.** Static compile-time arm/timer tables are passed via hidden `v1.GraphOf` (omitted when two machines share `(S, E)` types or no actor starts; `graphLowering=registry` is the reference).
    5. **Cost and binding.** Guarded by `if t.Traced()` in cold helpers; `ERGO_TRACE=path` writes JSON Lines.
    6. **Not yet.** Live `ergo ps` ([G3](#g3-ergo-ps-pid)) pending; use last trace `decide`/`start`.
    7. **Scene steps.** `std/ui` `Play` emits `rt.TraceStep` events when `ERGO_TRACE` is set (`ergo test --trace`).

## Explored schedules

Status: **seam and strategies implemented** ([stdlib.md, Explored schedules](stdlib.md#explored-schedules)).

`ergo test FILE --explore` links the same lowered module with `-tags ergoexplore` (`ergo test --explore -work` shares the module of `ergo test -work`).

1. **The baton.** Root runs as task `0`; one baton runs at a time, yielded at each scheduling point so the strategy selects the next enabled task.
2. **Scheduling points.** Placed before `spawn`, `start`, task end, `join`/`Stop`, `Sleep`/`Advance`, queue/inbox `Push`/`Pop`/`Poll`/`Close`, `sync.Ref` ops, clock-parked waits (`resume`), and handshake waits (`await`).
3. **Enabled tasks.** Non-ended tasks neither parked in a clock domain nor waiting on a handshake; auto-clocks advance only when all domain members are parked.
4. **Names.** Spawn paths `0` and `p.k` depend solely on the schedule; handles record their Ergo creation site via `rt.NameHandle` when `rt.Exploring`.
5. **Defects.** No enabled task with unfinished tasks is a deadlock defect naming each task and wait operation (exit 2); waking outside the baton defects.
6. **The host.** Tests reach no host `Ambient`/`go.Foreign` (S102); `TestAmbient` (Tests 11) provides confined disk/exec waits outside the explored scheduler.
7. **Cost.** Without `ergoexplore`, hooks are empty or behind constant `false` `rt.Exploring`.
8. **Runtime model conformance and schedule minimization.** Explored runs trace machine events and check conformance against `models/children` (*ChildInsideEntry*, *NoLateChildOutput*, *ChildrenStopFirst*), failing with `explore: models/children conformance mismatch (law NAME broken): …` and delta-debugging failing preemptive picks (`sched.Minimize`). Entry exit and `tasks.Set` spawn handshakes yield via `await`, never holding locks across scheduling points.

## Host and lowering notes

These notes are non-normative and record `internal/stage0/lower` (lower-v1). `ergo build` and `ergo run` lower from checker `Info` alone.

- **Module layout.** Emits one Go module (`ergo.local/program`) copying `runtime/v1` and `runtime/rt` from `runtimefiles.Files("runtime/v1")`.
- **Capabilities.** Impure functions, literals, values, builders, and initializers take a hidden `*Env` holding capabilities and `task *rt.Task`; pure functions omit `*Env`. `main` builds `Env` inside `v1.Main` (unsupported host capabilities are S109). Operations take the running task first; `with` copies `Env` and builds overridden entries once in dependency order.
- **Rows.** Error-returning functions return `error` last; typed failures are structs with `Error()`, `try` propagates, `catch` type-switches, and `main` exits 1 printing `error: VALUE`. Derived error text prints type and fields (no 196m user `String`/`Error`; unsupported field types like `Map` are S109).
- **Defects.** Go panics; `Main` recovers and reports exit 2 with Ergo call chains (Exit causes 6–7).
- **Order.** Operands run left-to-right once (mutated targets bound to temporaries); assignment places evaluate before values; `*T` calls on `T` places take addresses.
- **Names.** Package-scope Go names are assigned by a pre-pass from checker `Info`.
- **Extern bodies.** Std/prelude externs map to bound Go bodies; user externs call Go targets directly with typed arguments and an unreachable `if false { defer f(…) }` guard so Go type-conversions fail `go build` ("defer requires function call, not conversion"). User externs require basic types, empty rows, no type params, <= 1 result, and Go stdlib outside `unsafe` (S108). Host calls are not interruption points.
- **Numbers.** Fixed-width Go integer arithmetic (`int`/`uint`/`uintptr` are 64-bit); float-to-int conversions saturate via `runtime/v1` `FloatTo…` helpers.
- **Values.** Records are named structs; a union is a sealed interface with an unexported marker method; a 196m same-name function on a local record is a Go method; operations values use Go interfaces (with adapters when needed); function values share `func(*Env, params) (result, error)` (adding `*v1.Scope` when returning `Task`).
- **Match.** Pattern matches and `catch` blocks lower to minimal decision trees (falling back to flat `switch` above `max(64, 4 × nodes)`).
- **Actors (MU18).** Machine actors use `runtime/v1` ring-buffer mailboxes with reused wake/reply channels fitting 2 KB stacks (`ERGO_ACTOR_REFERENCE=1` selects the queue reference).
- **Queues (DEADLINE).** Warm `queue.Queue` waits reuse per-waiter wake channels without allocation; unbuffered rendezvous transfers in one wait via `waitOr`.
- **Packages (196b).** Programs lower to one Go package, tree-shaking declarations unreachable from `main` (test builds lower all own-package declarations; std packages lower only reached functions/lets). Constant integer/bool/string `let`s become Go `const` read through `v1.Let`; floats stay variables.
- **Not yet lowered.** S109 refuses error text with non-printable fields and indexed slice literals ([diagnostics.md](diagnostics.md#s109-owned-by-another-ticket)).
- **Source positions.** `//line` directives and tables use paths relative to `ergo.mod` (or source dir); call tables pack 5 `uint32` indices per site (`callLowering=wide` selects wide tables). Invalid directive characters are refused.
- **Emission cache.** `ROOT/modules/KEY` stages in `staging/` (or process-private `private/`), verifies manifests under shared `flock`, trims stale entries under `trim.txt` cursors/locks (24h unused, 1h staging, 2048-entry cap), and links via Go's action cache (`-work` prints `WORK=DIR`). Follows the "erase to idiomatic host code" goal.
