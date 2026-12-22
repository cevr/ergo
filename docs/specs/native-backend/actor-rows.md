# std/actor on the native runtime

How the `extern go` operations of `std/actor` reach `compiler/nativert/actor.{h,c}` on the native route, what the runtime lacks for them, which of the package's 35 laws each gap holds red, and the units that close the gaps. The Go route (`runtime/v1/actor.go`, `actor_host.go`, `actor_recover.go`, `wide.go`) is the oracle ([architecture](architecture.md#the-go-route-as-the-compliance-oracle)): the native route matches it first, then beats its cost where the semantics stay the same. Where this file and the Go route disagree, the Go route wins until an owner decision says otherwise.

Counts at 1e8ea898da. Measured: the `extern go` lines of `std/actor` (30: 3 types and 27 operations; 28 in `actor.ergo` and `beam.ergo`, 2 in `holdnative.ergo`), the laws (35), and the rows `std/native.externs` already has (3: `ActorNoTimer`, `ActorHoldPin`, `ActorHoldDepth`). From the planner, not run here: `nb2 gap` refuses 94 functions whose cause is `actor.Actor`.

## Extern to Runtime Map

Go lines are in `runtime/v1`. The native column names what serves the extern: a C function of `actor.h`, an Ergo body (a row in `std/native.externs`), or an nb2 intrinsic. An intrinsic is a lowering in `compiler/nb2/fromcheck` that emits `OExt` calls, as `tasks.ergo` does for `task.Go` and `externs.ergo` for `WidePush`. **Gap** means `actor.c` has nothing for it yet; the gap's number is its row in [What actor.c Lacks](#what-actorc-lacks).

| # | std/actor extern (file:line) | Go body (runtime/v1) | Native | Unit |
|---|---|---|---|---|
| 1 | `type Stopped` (actor.ergo:30) | `ActorStopped` actor.go:355 | `ERGO_SEND_STOPPED` as a status; a type row (`t`) for the failure value | AR-4 |
| 2 | `type Actor[S, E, D, F]` (actor.ergo:110) | `Actor` actor.go:168-310 | `ErgoActor *` handle (type row `t`, one RC reference: `ergo_actor_retain`/`release`) | AR-4 |
| 2a | `Send` | `(*Actor).Send` actor.go:1697-1702 | `ergo_actor_send`; capacity 0 is gap G1 | AR-4 |
| 2b | `Ask` | `(*Actor).Ask` actor.go:1711-1721 | `ergo_actor_ask` (OK, FAILED with the step's failure, STOPPED) | AR-4 |
| 2c | `State` | `(*Actor).State` actor.go:1780-1794 | `ergo_actor_live_state`; the borrowed words are gap G4 | AR-4 |
| 2d | `Stop` | `(*Actor).Stop` actor.go:1878-1885 | `ergo_actor_stop`, then `ergo_actor_wait`; a FAILED exit is Stop's failure | AR-4 |
| 2e | `Dropped` | `(*Actor).Dropped` actor.go:2124 | `Ext.stale` counts the drops; no reader (G3) | AR-2 |
| 2f | `LatestChanges` | `(*Actor).LatestChanges` actor.go:2190-2198 | gap G8 | AR-8 |
| 2g | `Held` | `(*Actor).Held` actor.go:2132-2136 | gap G8 | AR-8 |
| 2h | `Drain` | `(*Actor).Drain` actor.go:1918-1926 | `ergo_actor_drain` | AR-4 |
| 3 | `start` (MachineSupervise, actor.ergo:216) | `MachineSupervise` actor.go:388-405 | intrinsic: one `ErgoActorSpec` per machine site, then `ergo_actor_spawn` (limit 0) or `ergo_actor_supervise` ([Spec and State Layout](#spec-and-state-layout)) | AR-4, AR-6, AR-7, AR-9 |
| 4 | `noTimer` (actor.ergo:315) | `ActorNoTimer` actor.go:1430 | Ergo row `holdnative.noTimerBody` (exists); the after hook maps it to `ERGO_NO_TIMER` | done |
| 5 | `Restarts` (actor.ergo:730) | `ActorRestarts` actor.go:422 | `ergo_actor_restarts` | AR-9 |
| 6 | `recovering` (actor.ergo:830) | `ActorRecovering` actor_recover.go:96-114 | Ergo body over a task slot (as the reply hold is), plus G10's unbound hosts | AR-10c |
| 7 | `keep` (actor.ergo:1222) | `ActorKeep` actor.go:475-479 | Ergo body: `save` with its failure turned into a defect (`ActorSaveDefect`'s text); no runtime | AR-1 |
| 8 | `child` (MachineChild, actor.ergo:1228) | `MachineChild` actor.go:438-465 | intrinsic over `ergo_actor_child`; `out`'s `deliver` is `to_parent`; host filling is gap G10 | AR-10b |
| 9 | `type Host[A]` (actor.ergo:1261) and `Get` | `Host` actor_host.go:27-35, `Get` :85 | gap G10 | AR-10a |
| 10 | `NewHost` (actor.ergo:1278) | `NewHost` actor_host.go:71-78 | gap G10 | AR-10a |
| 11 | `noHost` (actor.ergo:1281) | `ActorNoHost` actor_host.go:180 | the null host handle; Ergo row | AR-10a |
| 12 | `feed` (actor.ergo:1358) | `ActorFeed` actor.go:1507-1526 | `ergo_actor_feed`; `run`'s `send` is `ergo_actor_send` on the source's fiber | AR-6 |
| 13 | `OnEnd` (actor.ergo:1433) | `ActorOnEnd` actor.go:2063-2071 | gap G6 (a monitor runs too late) | AR-5 |
| 14 | `live` (actor.ergo:1486) | `ActorLiveState` actor.go:1582-1592 | `ergo_actor_live_state` (STOPPED is the failure) and G4 | AR-4 |
| 15 | `changesOf` (actor.ergo:1638) | `ActorChanges` actor.go:2168-2179 | gap G8 | AR-8 |
| 16 | `Ended` (actor.ergo:1843) | `ActorEnded` actor.go:2050-2054 | `ergo_actor_exit_of` != `ERGO_EXIT_NONE`; it never waits | AR-5 |
| 17 | `halt` (actor.ergo:1849) | `ActorHalt` actor.go:1904-1906 | `ergo_actor_stop` + `ergo_actor_wait` | AR-5 |
| 18 | `exitKind` (actor.ergo:2322) | `ActorExitKind` actor.go:1961-1966 | `ergo_actor_wait` (its kinds are std's exit codes 1 to 4) | AR-5 |
| 19 | `final` (actor.ergo:2324) | `ActorFinal` actor.go:1990-1994 | FINISHED's exit value from `ergo_actor_exit_of`, owned per G4 | AR-5 |
| 20 | `failure` (actor.ergo:2326) | `ActorFailure` actor.go:2036-2043 | FAILED's exit value | AR-5 |
| 21 | `defectOf` (actor.ergo:2329) | `ActorDefectReason` actor.go:2002-2006 | gap G7 (no text of the defect) | AR-5 |
| 22 | `exitDefect` (actor.ergo:2332) | `ActorDefect` actor.go:2012-2016 | gap G7 (the `task.Defect` view) | AR-5 |
| 23 | `hasLatest` (actor.ergo:2334) | `ActorHasLatest` actor.go:2077-2081 | gap G5 | AR-3 |
| 24 | `latest` (actor.ergo:2336) | `ActorLatest` actor.go:2099-2103 | gap G5 | AR-3 |
| 25 | `shown` (actor.ergo:2339) | `ActorShown` actor.go:2088-2092 | gap G5 (version) and G8 | AR-8 |
| 26 | `gated` (beam.ergo:170) | `ActorHeld` actor.go:513-535 | Ergo body `holdnative.holdFrame(holdOpen(), body)`; no row yet | AR-1 |
| 27 | `pin` (beam.ergo:175) | `ActorHoldPin` actor.go:544-557 | Ergo row `holdnative.pinBody` (exists) | done |
| 28 | `holdDepth` (beam.ergo:179) | `ActorHoldDepth` actor.go:564-572 | Ergo row `holdnative.holdDepthBody` (exists) | done |
| 29 | `widePush` (holdnative.ergo:26) | `WidePush` wide.go:16-19 | nb2 intrinsic (`fromcheck/externs.ergo` wideFunc) | done |
| 30 | `wideGet` (holdnative.ergo:28) | `WideGet` wide.go:26-40 | nb2 intrinsic | done |

`std/actor/supervise.ergo` (DynamicSupervisor) declares no extern: it is Ergo over rows 2 to 18, so it serves both routes and needs no `ergo_sup_*` call (AR-12).

## Spec and State Layout

**One spec per machine site, not 13 closures per actor.** The Go actor holds `MachineSupervise`'s 13 function values (`fresh`, `decide`, `step`, `fire`, `delay`, `workOf`, `hasWork`, `work`, `hasExit`, `leave`, `kind`, `next`, `out`) as 13 words in every `Actor`, besides `initial`, `limit` and `capacity`. The native route emits one static `ErgoActorSpec` per `start` call site, monomorphized on `S, E, D, W`, whose hooks are trampolines the lowering writes. The closures' captured values go into one machine environment, made once per spawn. This lowers the floor: an idle actor costs its 192-byte record, no stack and no per-actor function table.

**The two state words.** `ErgoActor.state[2]` (actor.c:153) carries:

- `state[0]`: S. A scalar of at most 8 bytes is stored inline. Any other S is a pointer to an RC box on the program's RC heap. It may not live on the actor heap: `finish` and `crash` call `heap_free` (actor.c:1325, :1416), and the last state must outlive the end (`State` on an ended actor, `ergo_actor_state`).
- `state[1]`: `MachineEnv *`, an immutable RC box holding the 13 closures' environments (captured values only; the code is in the trampolines). The spawn's caller owns one reference and hands it to the actor. It is the same across restarts: `fresh(self, state)` gets the words in place (actor.c:1427) and writes only `state[0]`.

**The hooks against the 13 parameters.**

| ErgoActorSpec field (actor.h:111-127) | From MachineSupervise | Trampoline |
|---|---|---|
| `step` | `step`, `fire`, `kind`, `next`, `out` | Runs `step(s, e)`, or `fire(at, s)` for a timer message (a tagged message carrying `at`), under the native defect frame. Then `k = kind(d)`. Stay and Tell: Tell runs `out(d)` first (rule 17), then `state[0] = next(s, d)`, returning CONTINUE. Ignore and Reject return CONTINUE with the state unchanged. Enter and Emit: Emit runs `out(d)`, then `next`, returning ENTERED. Done runs `out(d)` and returns FINISHED. `*out = box(d)` in every case, so an Ask is answered with the decision (Reject included) and FINISHED's exit value is `final`. A typed failure returns FAILED with `*out` the failure. A caught defect returns DEFECTED with `*out` the `ErgoDefect`. Since `out` runs inside the step, it runs before the runner publishes the state, as Go's rule 17 orders it. |
| `drop`, `drop_out` | none (Go's GC) | The RC release of an E message and of a boxed D |
| `capacity` | `capacity` | Go's 0 is a rendezvous; native's 0 is unbounded (G1). A negative capacity is a defect at the call, as on Go |
| `limit_bytes` | none | 0 (no std surface sets an actor heap limit) |
| `after` | `delay` | `d = delay(s)`. `noTimer` (MinInt64) gives `ERGO_NO_TIMER`. Go's `expiredTimer` gives 0 (fire now). Any other `d <= 0` is `MachineTimerNotPositive`, a defect the hook has no way to report (G2). `*signal` = timer message {at: s} |
| `work_of`, `work_run` | `workOf`, `hasWork`, `work` | `work_of`: `w = workOf(s)`, then `hasWork(w) ? box{env, w} : NULL`. `work_run`: `work(w, send)` with `send = ergo_actor_work_send(wk, ·)`; a defect gives `ERGO_STEP_DEFECTED` |
| none (G9) | `hasExit`, `leave` | A new `leave` hook: `hasExit(s) ? leave(s)` when an entry ends, masked, on the runner |
| `fresh` | `fresh` | `state[0] = fresh()`. A typed failure returns nonzero, which is `ERGO_REASON_FRESH` (Go's `ActorFreshDefect`) |
| `decide` (with `decide_ctx` = env) | `decide`, `limit` | Limit 0 spawns with `ergo_actor_spawn`, so fresh and decide never run (actor.go:396-399). Otherwise `ergo_actor_supervise` with `decide` returning `decide()` in nanoseconds, negative to give up. A negative limit is a defect at the call |

`initial` gives the spawn's `s0` (`state[0]`), and `s1` is the env. `MachineChild` uses the same spec without `fresh` and `decide` (a child is never supervised: `Ext` shares `decide_ctx` and `up`, actor.c:116-131). Its `out(d, deliver)` gives `to_parent`: the trampoline makes the parent's message from `d`, or NULL.

**The closure form, as built (AR-4b part 1; the ruling of 2026-12-21).** C enters Ergo only through a closure cell's boxed entry, word 1, which is how ergo_call_closure calls it: `int64_t fn(void *clo, const void *arg, void *out)` (ergo_rt.h). So the "trampolines the lowering writes" are closures that the lowering writes. The spec's hooks are generic C in `compiler/nativert/actor_clo.c`, and there is no per-site machine code. The parts:

- **One spec per mailbox capacity.** It is made at the first start with that capacity and never freed, because a spec outlives its actors. The hooks: `step` is `clo_step`; `drop` and `drop_out` are the box's drop; `dup_out` is the box's dup; `dup_state` and `drop_state` are the box's dup and drop over `state[0]`. `after`, `work_of`, `fresh` and `decide` are NULL. A per-site static spec is a later performance row.
- **Words.** A message, an output, a failure and a state each cross as one word, a box: an RC cell, shared, whose payload is the value's `ErgoTypeDesc *` and then the value at byte 8 (`ergo_actor_box_new`, `_value`, `_dup`, `_drop`). Every hook drops or retains a word from the box alone, whatever the site's types. There is no unboxed scalar path yet; that is a later performance row.
- **`state[0]`** is the S box, one reference that the actor holds. **`state[1]`** is the machine environment: an RC cell, shared, that holds the step closure (one reference) and is made by `ergo_actor_clo_start`. A monitor that the start registers drops it once, when the actor has ended. `finish` drops the unstepped messages by `spec->drop` (actor.c:1906 to :1946) before it tells the monitors (:1981), so no hook reads the environment after the drop. A State read copies `state[1]` (actor.c:1553, :2332); the reader must not use that word. Supervision is not built in this form: the start spawns with `ergo_actor_spawn` only, because restarts would keep the environment across incarnations.
- **The exit value** of a Finished or Failed end is the record's. The record's release drops it with `drop_out`. A finishing Ask's answer is the asker's own reference, because the spec has `dup_out` (actor.c's `ergo_actor_release` and the FINISHED case of the step).

The contract that the lowering builds (part 2):

| Piece | Layout | Ownership |
|---|---|---|
| The step closure's argument, `ErgoActorTurn` | `{ void *state; void *msg; }` | The closure takes both over: one reference to the state box (the hook takes it for the turn) and the message box |
| Its value at out, `ErgoActorTurnOut` (tag 0) | `{ int64_t kind; void *next; void *out; }`. `kind` is std actor's decision kind: Enter 0, Stay 1, Emit 2, Ignore 3, Reject 4, Done 5, Tell 6 | `next` and `out` are owned, or NULL. Stay and Tell commit `next` (CONTINUE); Enter and Emit commit it (ENTERED). Ignore and Reject commit nothing (KEPT), and the hook drops `next`. Done gives FINISHED, and the hook drops `next`. A next that is the state box itself gives back the turn's reference. Any other kind, or a commit with a NULL next, is DEFECTED. `out(d)` runs inside the closure, before the commit (rule 17) |
| Its failure at out (tag 1) | out's first word is the F box | Owned. An Ask's step gives it to the asker (FAILED) and the actor goes on; a Send's step ends the actor Failed with it as the exit value |
| `ergo_actor_clo_start(step, s0, capacity)` | The step closure cell, the S box, the capacity (0 is a rendezvous) | Takes `step` and `s0` over. Gives a handle: a counted cell whose payload starts with its drop routine (`ergo_handle_drop`) and holds one actor reference |
| `_send(h, msg)` | Gives OK or STOPPED | Takes `msg` over; it is dropped when STOPPED |
| `_ask(h, msg, &answer)` | Gives OK, FAILED or STOPPED | Takes `msg` over. The answer (the output, or the failure on FAILED) is the caller's; NULL on STOPPED |
| `_state(h, &s)` | Gives OK, or STOPPED once the actor has ended | `s` is the caller's (dup_state) |
| `_stop(h, &failure)`, `_drain(h, &failure)` | Give OK, or FAILED | On FAILED, `failure` is the caller's own reference to the exit's failure |

**The lowering of the closure form (AR-4b part 2; the root's ruling of 2026-12-21: one form of an actor's step for both tiers).** One MIR serves the interpreter tier and the compiled tier, so the step is written once, as the turn closure, and the mailbox loop is written twice: once in C (`actor.c` with `actor_clo.c`'s hooks) and once in the interpreter's model of it (`interp/actor.ergo`). There is no runner task in the MIR.

- **The turn** (`fromcheck/actorclo.ergo`, one function per start instance, over start's `step`, `kind`, `next`, `out`, `delay`, `workOf`, `hasWork`, `hasExit`, `leave`, `fire`, `work` and its capabilities): it takes `ErgoActorTurn` (a pair of words, both owned), reads S and E out of their boxes and drops the boxes, runs `step(s, e)`, then `kind(d)`, runs `out(d)` for an Emit, a Tell and a Done before it answers (rule 17), and answers `ErgoActorTurnOut` `{kind, next box or 0, box of d}`. A failing step answers at tag 1 with the box of its F. Whatever the turn does not lower yet it answers with kind 7 and the box of the refusal's text (`fromcheck.ActorTurnRefusals`): `actor_clo.c` ends the actor DEFECTED with that box as its exit value, and the end's notice ends the run refused (`ergo_actor_clo_refuse`: `refused: <text>` on stderr, exit 1, the interpreter tier's words); the interpreter ends the run refused by that text. Any other kind is a defect whose value is the box of `actor: the turn answered kind <n>`. The refusals in the turn by name: a timer or a work on the next state where the runtime opens no entry (`ergo_actor_clo_opens` answers no: the compiled tier; start refuses such a first state the same way), and a state with an exit action where the runtime's end does not call the end probe (`ergo_actor_clo_end` answers no: the compiled tier; start refuses such a first state the same way). Exit actions (AR-7) run in the turn as the Go route's leaveEntry does: the turn marks before the step whether the open entry owes one (`ergo_actor_clo_owe` on `ergo_actor_clo_owner` of the state box: a step's defect that leaves it owed is refused by name), runs it at an Enter or an Emit after the output and before next, and the end probe runs it at the end. `ergo_actor_clo_msg` gives the kind of a message box: 0 a signal, 1 a timer's (the box holds the state its entry opened in, which the turn gives to `fire(at, s)` in place of `step`), 2 the first entry's opening, which the loop asks for before its first take and which commits nothing. An entry opens before the turn answers, as the Go route's `open` arms and starts before it publishes. A message word of 0 is the end probe: the interpreter's loop runs it once at every end (a Done after its answer, a failed step's end, a Stop, a drained queue), before the OnEnd actions; actor.c never sends it (G9: its end has no hook; the nativert row's first line).
- **Words in the MIR** are `int` locals, and the MIR moves each one by hand: `ergo_actor_box_new(desc, v)` makes one (the emitter duplicates `v`'s references, because an `OExt` borrows), `ergo_actor_box_value(b)` reads the value out (a new reference: the emitter copies it from byte 8 and duplicates it), and `ergo_actor_box_drop(b)` drops one. rc.Insert never sees a word.
- **Out parameters.** `_ask`, `_state`, `_stop` and `_drain` give a pair `(word, status)` in the MIR: the emitter passes the pair's address as the out parameter and stores the status register into its second field.

| Operation (the MIR at the base) | In the closure form | Interpreter tier | Compiled tier |
|---|---|---|---|
| start (`m_new`, the runner task, `m_bind`) | `OClosure` of the turn, `ergo_actor_clo_start(turn, box of s0, capacity)` | The cell, and a runner fiber whose body is the model's loop (take, the turn, its decision, the end's actions, the end) | `ergo_actor_clo_start` |
| Send (`m_send`) | `ergo_actor_clo_send(h, box of e)` | the model's Send | `_send` |
| Ask (`m_ask`) | `ergo_actor_clo_ask(h, box of e)`: (answer box, status); FAILED fails F | the model's Ask; a failing step answers FAILED | `_ask` |
| State, live (`m_state`, `m_live`) | `ergo_actor_clo_state(h)`: (state box, status); State reads the box either way, live fails Stopped on STOPPED | the model's read envelope; after the close, the last state once ended, STOPPED | `_state` |
| Stop, halt, Drain (`m_stop`, `m_drain`) | `ergo_actor_clo_stop`, `ergo_actor_clo_drain`: (failure box, status); FAILED fails F (halt drops it) | the model's Stop and Drain, FAILED when a Send's step failed | `_stop`, `_drain` |
| The runner's take, signal, get, commit, answer, end, refuse | gone from the MIR: the loop | the model's loop | actor.c's mailbox and `clo_step` |
| A step's decision and `out` | inside the turn | the turn | the turn, called by `clo_step` |
| The end's OnEnd actions, `final_set`, `end_take`, `end_next` | the loop | the model's loop | waits on AR-5's C rows (`ergo_actor_monitor` with a closure hook): emit refuses `ergo_actor_m_onend` by name |
| The exit readers (AR-5: `m_ended`, `m_exit_kind`, `m_final`, `m_defect_text`, `m_defect`) and OnEnd (`m_onend`) | unchanged, on the handle | the model | refused by name: no `ergo_actor_clo_*` entry reads an exit (`ergo_actor_exit_of` gives actor.c's kinds and a borrowed word); they wait on an `ergo_actor_clo_exit` row (AR-5's C half) |
| Changes and Held (AR-8: `m_changes_open`, `m_changes_next`, `m_changes_close`, `m_held`, `m_shown`) | unchanged, on the handle | the model | refused by name: actor.c has no change stream (G8) |
| Timers and work (AR-6) | the turn that makes the state opens its entry before it answers (`ergo_actor_clo_epoch`, `_timer_bind`, `_work_bind`; the pushes `_fire` and `_tell` carry the epoch) and leaves it with `ergo_actor_clo_quit` before its exit action; the first entry opens in a turn of its own | run (`interp/actor_work.ergo`) | refused by name: `ergo_actor_clo_opens` answers no |
| Feed (AR-6) | `ergo_actor_clo_feed(h, run)`: status; the source's sends are `ergo_actor_clo_fsend(h, box of e)` | the loop starts the source at its take, with no turn, and stops it after the end probe and before the OnEnd actions | refused by name |
| Exit actions (AR-7) | in the turn at an Enter or an Emit; at every end in the end probe | run (the model loop calls the end probe at every end) | a state with an exit action refused by name (`ergo_actor_clo_end` answers no; kind 7 at a commit, `ergo_actor_clo_refuse` at the start); the end probe waits on G9's hook |

On darwin/arm64 every `ergo_actor_clo_*` and `ergo_actor_box_*` symbol is refused by name, because `actor_clo.c` is in `nativert.DarwinAbsent()` until the darwin sitting.

The laws are in `compiler/nativert/actor_clo_test.c`, which make test-actor, test-actor-asan and test-actor-tsan run; actor.h declares the entries; nativeabi/actor.ergo has their ABI rows.

**Prior art.**

- Gleam's `gleam_otp` actor is a record of an initial state and one `on_message` handler that returns `actor.continue(state)` or `actor.stop()`. The handler is a closure over a BEAM process; selectors and `Subject`s type the mailbox. One handler per actor, with the decision kind in its return value, is the shape the step trampoline gives to `step`+`kind`+`next`.
- Elixir's `GenServer` is a callback module (`init`, `handle_call`, `handle_cast`, `handle_info`, `terminate`): a static table shared by every process of the module, with the state in the process. That is `ErgoActorSpec` plus the state words. `terminate/2` runs only when the process traps exits, whereas Ergo's `leave` runs on every entry end (rule 18), which is why the hook must be the runtime's and not left optional.
- On BEAM, `call` (Ask) carries a monitor and a reference per request, and `:sys.get_state` is a system message queued behind the mailbox. Native's `K_STATE` envelope is the same ordering, with no extra process.

## What actor.c Lacks

| Gap | What the Go route does | What actor.c has | What to add |
|---|---|---|---|
| G1 | Capacity 0 is a rendezvous: a Send waits until the runner takes the signal (mailbox.go:12-13; StartMachine's doc, actor.ergo:317-318) | Capacity 0 means unbounded (actor.h:115-116; actor.c:687, :835) | Go's rendezvous for 0, by the models/mailbox Admission rule. Unbounded becomes a flag nothing in std sets |
| G2 | A delay that is not positive (other than noTimer and expiredTimer) is a defect that ends the actor (actor.go:1335-1347) | `ErgoActorAfter` returns only a delay | A status from `after` (`ERGO_TIMER_DEFECT` plus the defect in `*signal`) that ends the actor Defected |
| G3 | `Dropped()` | `Ext.stale` counts the drops (actor.c:1475) and nothing reads it | `ergo_actor_dropped` (0 without an Ext) |
| G4 | `State` and `live` give an S the reader keeps | `ergo_actor_live_state` gives borrowed words (actor.h), and the next step may release the box | Spec hooks `dup_state`/`drop_state`: K_STATE retains the S it copies for the reader, and the commit releases the S it replaces |
| G5 | `latest`/`hasLatest` (rule 12), `final`, the version count | none | One word in `Ext` for the last decision box (taken at the first step, counted in `extra_bytes`), a has-latest bit in `flags`, a version counter |
| G6 | `OnEnd` runs f once, masked, on the runner, after the sources stopped and before the end is published. It fails Stopped once the end took its actions (actor.go:2063-2071) | Monitors notify after `ST_DEAD` is stored (actor.c:1338-1351), which is too late | `ergo_actor_on_end(a, fn, ctx)`, run in `finish` after `stop_feeds` and before the status store; STOPPED once taken |
| G7 | `defectOf` gives the report's text; `exitDefect` gives the `task.Defect` view | `exit_value` + `reason`, with no text | DEFECTED's exit value is the `ErgoDefect` (nativeabi/defects.ergo). LINKED and CHILD reasons get the Go route's text (`defectReason`, actor.go:2019) |
| G8 | Changes subscriptions with room and overflow counts, LatestChanges, Held, shown (actor.go:2159-2330) | none | A subscriber list in `Ext`. Each commit offers the state to every subscriber: a ring of `room`, counting overflow, and a latest-only slot for LatestChanges. `ergo_actor_subscribe`/`next_change`/`unsubscribe`/`held`/`shown`; a subscriber parks as a Waiter |
| G9 | `hasExit`/`leave` run when an entry ends, at Enter, Emit, crash and end (rule 18, actor.go:1313-1333) | no hook | `ErgoActorLeave leave` in the spec, called where `open_entry` closes the old entry and in `finish`/`crash`, after the children and the work stop |
| G10 | Hosts: made in a step, bound to the entry it enters, filled by ChildIn, closed when the entry ends. The runner publishes an entry only after its work filled its hosts (`settle`) | none | An `ErgoHost` RC record {state, owner, epoch, child, waiters}. The step trampoline binds or closes the step's new hosts by kind. Entry end closes them. A settle gate holds `open_entry`'s publication until the work has filled, waited or ended |
| G11 | Durable timers (`timerAlarm`, `expiredTimer`, actor.go:1348+) | none | Rides on G2's after status; only the durable start uses it (AR-11) |

## Laws That Must Hold Natively

All 35 are refused natively today: no `start` lowers. "Native" means nb2's native tier on `./std/actor` (`compiler/nb2/nb2laws.sh`). Each law turns green in the unit named.

| Law (file:line) | Needs | Unit |
|---|---|---|
| HoldPinAndDepthAgreeWithGo (holdnative.ergo:118) | task slots, `task.Go` | AR-1 |
| RejectKeepsState (actor.ergo:34) | step, Ask | AR-4 |
| DoneIsFinal (actor.ergo:75) | FINISHED, Send after the end | AR-4 |
| StopIsFinal (actor.ergo:157) | Stop, Send | AR-4 |
| SendsStepInOrder (actor.ergo:347) | Send, State | AR-4 |
| SinkGetsEachOutput (actor.ergo:414) | `out` before the commit | AR-4 |
| CanIsTheStep (actor.ergo:1503) | State, step | AR-4 |
| RespondIsAtOnceOutsideDurable (beam.ergo:83) | beam Start over Ask, holdDepth | AR-4 |
| FailedIsExit (actor.ergo:1725) | FAILED, exitKind, failure | AR-5 |
| ExitIsShared (actor.ergo:1776) | Drain, the exit readers | AR-5 |
| EndedIsMonotone (actor.ergo:1853) | Ended | AR-5 |
| EndedAgreesWithExit (actor.ergo:1878) | Ended, exitKind | AR-5 |
| OnEndRunsOnce (actor.ergo:1439) | G6 | AR-5 |
| WatchSeesTheEnd (actor.ergo:1940) | OnEnd, Send to the watcher | AR-5 |
| LookupFromOwnStep (actor.ergo:2065) | Ended from the actor's own step | AR-5 |
| RegistryDropsTheEnded (actor.ergo:2104) | OnEnd | AR-5 |
| FeedStepsInOrder (actor.ergo:1381) | feed | AR-6 |
| EveryFiresWithTheReading (pacer.ergo:60) | after, fire, G2, a native time.Manual | AR-6 |
| ActorStageAgreesWithFold (actor.ergo:465) | timers and work against the fold | AR-6 |
| ExitSeesLastState (pacer.ergo:220) | G9 | AR-7 |
| ExitRunsOncePerEntry (pacer.ergo:228) | G9 | AR-7 |
| LatestChangesStops (actor.ergo:171) | G8 | AR-8 |
| ChangesCountsWhatItDrops (actor.ergo:1553) | G8 | AR-8 |
| ActorChangesStops (actor.ergo:1608) | G8 | AR-8 |
| VersionCountsCommits (actor.ergo:2197) | G5, G8 | AR-8 |
| SelectOncePerChange (actor.ergo:2245) | Changes | AR-8 |
| SelectStops (actor.ergo:2270) | Changes | AR-8 |
| SelectByStops (actor.ergo:2314) | Changes | AR-8 |
| RestartIsFresh (actor.ergo:655) | fresh, decide, Restarts | AR-9 |
| RestartRecovers (actor.ergo:1004) | recovering, unbound hosts | AR-10c |
| HoldEndsWithItsStep (actor.ergo:1104) | gated in a durable step | AR-11 |
| SinkWaitsForSave (outbox.ergo:109) | keep, gated | AR-11 |
| RespondWaitsForSave (outbox.ergo:205) | keep, gated | AR-11 |
| RespondAfterSave (outbox.ergo:213) | keep, gated | AR-11 |
| DeferWaitsForSave (outbox.ergo:280) | keep, gated | AR-11 |

The Host extern is law-exempt (actor.ergo:1260). Its rules are held natively by AR-10a's port of the model check that `TestActorHostAgreesWithModel` runs on Go.

## Implementation Units

Each unit is under 90 minutes. Each has a red check at its base, quoted in its request. No unit adds a `.go` file under `runtime/v1`. A unit that adds a test names the mutant it kills that nothing kills today, and writes that mutant's row in the package's ledger (`compiler/nativert/testdata/mutants.json`, `compiler/nb2/.../mutants.json`, `std/actor`'s ledger). Laws come first. The command `LAWS` below is `sh compiler/nb2/nb2laws.sh "$(mktemp -d /tmp/opencode/al.XXXXXX)" ./std/actor`, judged on the unit's laws in its native line.

- **AR-1, the Ergo bodies of keep and gated** (`std/actor/holdnative.ergo`, `std/native.externs`, `std/native.laws`). Add a `keepBody` and a `gatedBody` (`holdFrame(holdOpen(), body)`), their rows, and `KeepAgreesWithGo`. Mutant: a keepBody that drops the save's failure. Red: `grep -c 'v1.ActorKeep\|v1.ActorHeld' std/native.externs` prints 0. Green: `go test ./std -run TestNativeExternRowsResolve` and `ergo test ./std/actor`, with HoldPinAndDepthAgreeWithGo native in `LAWS`.
- **AR-2, admission and timers in actor.c** (G1, G2, G3; `actor.h`, `actor.c`, `actor_test.c`, `compiler/nativeabi/actor.ergo`). Red: an `actor_test.c` case in which a capacity-0 send returns before the runner took its message (it does today). Mutants: capacity 0 back to unbounded; `after`'s defect status ignored.
- **AR-3, owned state and the last decision** (G4, G5; `actor.{h,c}`). Red: an `actor_test.c` case under the RC checker (`ergo_rc_check.h`) where a live-state read then two steps reads a released S box. Mutant: K_STATE without `dup_state`.
- **AR-4, lower `start` and the Actor handle** (`compiler/nb2/fromcheck/actors.ergo` new, `interp` model, `emit/extern.ergo`, type and method rows). Covers limit 0 with no work, no timer and no exit: the spec emission, the env, the step trampoline, and Send/Ask/State/Stop/Drain/live. Red: `LAWS` refuses RejectKeepsState. Green: the 7 AR-4 laws in `LAWS`. Probably the longest unit. If it runs past 90 minutes, it splits at the interp model (AR-4a) and the C emission (AR-4b).
- **AR-5, the exit readers and OnEnd** (G6, G7; C rows for rows 13 and 16 to 22; `actor.{h,c}`). Red: `LAWS` refuses FailedIsExit. Green: the 8 AR-5 laws.
- **AR-6, timers, work and Feed in the lowering** (the after, work_of and work_run trampolines; the feed intrinsic). Red: `LAWS` refuses FeedStepsInOrder. Green: the 3 AR-6 laws.
- **AR-7, exit actions** (G9 in `actor.{h,c}` and the leave trampoline). Red: `LAWS` refuses ExitRunsOncePerEntry. Green: both pacer exit laws.
- **AR-8, Changes** (G8 and the version in G5; `actor.{h,c}`, rows 2f, 2g, 15 and 25). Red: `LAWS` refuses ActorChangesStops. Green: the 7 AR-8 laws. A growth guard counts `held` at a few rooms; it never times.
- **AR-9, supervision** (fresh, decide, limit, Restarts through `ergo_actor_supervise`). Red: `LAWS` refuses RestartIsFresh.
- **AR-10a, hosts** (G10's `ErgoHost`, NewHost/noHost/Get, step binding by kind, entry-end close; a C port of models/host's check). Red: an `actor_test.c` case where Get of a host whose entry ended answers a child.
- **AR-10b, children with hosts** (the `child` intrinsic over `ergo_actor_child` and the settle gate). Red: an `actor_test.c` case where a reader of the new entry finds its host unfilled before the work waited.
- **AR-10c, recovering** (`recovering`'s Ergo body over a task slot). Red: `LAWS` refuses RestartRecovers.
- **AR-11, durable steps** (keep and gated in StartDurable; G11). Red: `LAWS` refuses SinkWaitsForSave. Green: the 5 AR-11 laws.
- **AR-12, sup.c**. std's DynamicSupervisor is Ergo over the actor rows, so `ergo_sup_*` (`compiler/nativert/sup.c`) has no caller in the lowering. Delete `sup.c` and its header block and surface-test cases, or name the caller that keeps them. Red: `grep -rl ergo_sup_ compiler/nb2` is empty while `sup.c` exists.

Order: AR-1 and AR-2/3 run in parallel; AR-4 waits on AR-2 and AR-3; AR-5 to AR-9 wait on AR-4; AR-10a/b/c wait on AR-6; AR-11 waits on AR-1, AR-10c; AR-12 after AR-4.
