# Atlas — Ordered Build Units

Builds cleanly upward from the verified machine models in [models/](models/) (14 models including `cutover` and `restart`), the foundational modules already landed on Ergo `main` (`modules/sqlite`, `modules/orchestrate`, `modules/board`, `std/actor`, `std/machines`, `std/journal`, `std/tasks`, `std/mcp/httpmcp`, `std/llm`, `std/ui`, `hosts/opentui`), and the audited stdlib/runtime prerequisites below.

> **First units immediately after `HARNESS-SPEC r2`:** **`KERNEL-ENGINE-PROBE`** (K1 engine selection) alongside the four audited **Ergo Stdlib/Runtime Prerequisites** (`P1`–`P4`) needed for BEAM/OTP actor durability and live server-to-server handle/FD cutover.

## Dependency Graph

```
HARNESS-SPEC r2 (done: spec + 14 checked Ergo models incl. cutover & restart)
       |
       +---------------------------------------+---------------------------------------+
       v                                       v                                       v
0. KERNEL-ENGINE-PROBE                  P1. std-net-unix-fd                     P3. std-actor-durable-supervision
   (KernelEngine iface;                    (Unix sockets + SCM_RIGHTS              (atomic SQLite/outbox commit hook,
    psychoscript -> Luau ->                 FD passing for listeners/FDs)           dynamic actor supervisor, deadline
    ergoscript spike; 7 checks)                |                                    recovery, bidirectional Link)
       |                                       v                                       |
       |                                P2. std-exec-pty-reattach                      |
       |                                   (PTY alloc/resize, live Detach,             |
       |                                    FD reattach, detached exit collect)        |
       |                                       |                                       |
       |                                P4. std-signal-reload (USR1/USR2 cutover sig)  |
       |                                       |                                       |
       +-------------------+-------------------+---------------------------------------+
                           v
1. atlas-core (Thread/Subagent/Turn/Capabilities/BootReconcile/Cutover deciders)
       |
       v
2. atlas-store (modules/sqlite WAL tx store + cutover/crash ledger)
       |
       v
3. atlas-api (atlas.Api, /mcp tokens, HostCapacity via std/host, WellnessReport)
       |
       +--------------------+--------------------+
       v                    v                    v
4. atlas-pool      5. atlas-kernel-wake   6. atlas-direct-loop
(fleet pace,       (chosen probe engine,   (std/llm loop, tools,
 holds, resets,     cuts, DELIVERS,         guard safety rules,
 exact-open wake)   ask_user_async, queue)  compact, subagents)
       |                    |                    |
       +----------+---------+         +----------+
                  v                   v
           8. atlas-serve-core   7. atlas-provider-direct
           (atlas serve daemon,   (Codex sub, Console, Go,
            live cutover P1-P4,    Anthropic subs; Gemini gated off)
            BootReconcile)
                  |
     +------------+------------+------------+
     v            v            v            v
9. meta-claude 10. meta-codex 11. meta-agy 12. atlas-multi-host
                                             (tailnet sync, board)
                  |
                  v
           13. atlas-tui (std/ui + hosts/opentui; Prime + FX; click parity)
                  |
                  v
           14. atlas-importers-cutover (history import + dotfiles mods retirement)
```

---

## Audited Ergo Stdlib & Runtime Status (Baseline `e760a9bbc`)

Direct source audit of `std/{actor,machines,journal,net,exec,process,os,signal,tasks}`, `runtime/v1/`, and [`docs/research/actor-model-and-durability.md`](../../research/actor-model-and-durability.md):

### What Already Exists on `main`

- **`std/actor`, `std/machines`, `std/journal`, `std/tasks`**: Bounded mailbox `Actor[S, E, D, F]`, `StartMachine` / `Supervise` / `SuperviseDurable` / `SuperviseDurableWith`, entry-scoped child trees (`NewHost` + `ChildIn`), Erlang-style `Watch` exit monitors, `Registry`, fenced `Journal[S, E]` (`Append` + `Stale` conflict error, `Snapshot`, pure `replay`), and `OneForOne` / `AllForOne` / `RestForOne` supervision strategies.
- **`modules/sqlite`, `modules/orchestrate`, `examples/orchestrate`**: `BEGIN IMMEDIATE` WAL SQLite driver, `schema_version` fence, commitments/verdicts ledger (`ORCH-1`–`ORCH-4`).
- **`modules/board`, `std/llm`, `std/mcp/httpmcp`, `std/ui`, `hosts/opentui`**: Live board over HTTP MCP, streaming LLM gateway (`examples/gent`), terminal UI + focus/mouse primitives.
- **`std/host`** (sibling host unit): Target source for `HostCapacity` metrics (`nproc`, 1-min loadavg, `MemAvailable`, disk free).

### Audited Stdlib / Runtime Gaps Required Before `atlas-serve-core` & Cutover

1. **`P1. std-net-unix-fd` (`std/net` + `runtime/v1/net`):** `std/net/net.ergo` accepts only `"host:port"` TCP addresses (`ListenFailed` rejects non-`host:port`). Meanwhile `runtime/v1/exec/exec_sandbox_linux.go` already passes FDs across `*net.UnixConn` via `syscall.UnixRights` / `ParseUnixRights`, proving kernel mechanics exist internally. Missing: public `UnixNetwork` (`ListenUnix`, `DialUnix`) and `SCM_RIGHTS` FD transfer (`SendFDs`, `RecvFDs`) needed for passing listeners, MCP sockets, and harness/PTY FDs during live `atlas` cutover.
2. **`P2. std-exec-pty-reattach` (`std/exec` + `std/term` + `runtime/v1/exec`):** `std/exec/exec.ergo` `Detached` carries only `{ Pid, Start, Name }` with `Alive` and `Kill` (`ToCaller` fails `Spawn` with `"no caller outlives the program to read it"`). Missing: PTY allocation/resize (`std/term` handles current process terminal only), live `Detach` transition from a supervised child, reattaching transferred pipe/PTY FDs across server replacement, and exit-status waiting/collection on reattached PIDs.
3. **`P3. std-actor-durable-supervision` (`std/actor` + `std/journal` + `runtime/v1/actor*`):**
   - **SQLite/outbox atomic step commit:** Bridge `std/actor`'s transition save hook (`Save(prev, next, sig, outbox)`) with `modules/sqlite` (`BEGIN IMMEDIATE`) so machine state, leased incarnation fence, and outbox wakes commit in one transaction rather than JSON/text `journal/file` alone.
   - **Dynamic actor supervision tree (`DynamicSupervisor` / `SuperviseSet` for actors):** `ChildIn` binds child actors to one parent state entry (`Actor.ergo`: `Host` closes on state change, so snapshotting machines with hosts is forbidden). Long-lived session/subagent trees need OTP-style dynamic supervision of sibling actors (`OneForOne`/`RestForOne`/`AllForOne`) plus lightweight bidirectional `Link` alongside `Watch`.
   - **Monotonic deadline preservation on restart:** `std/time` tracks `HasMono` / `TimeHostMono`, whereas `runtime/v1/actor.go` restarts actor timers via relative `timerSpan` without persisting/re-arming target deadlines across `SuperviseDurable` crashes or server upgrades (causing backoff/hold timers to drift or repeat full duration on recovery).
4. **`P4. std-signal-reload` (`std/signal` + `runtime/v1/signal.go`):** `std/signal/signal.ergo` `Stop` covers only `SIGINT`, `SIGTERM`, `SIGHUP`. Missing: graceful reload signal (`USR1` / `USR2`) to trigger live cutover handover cleanly.

---

## Unit Specifications

### `P1`–`P4` (Prerequisite Ergo Stdlib & Runtime Foundations)
Built first on their own package tests and Ergo provider laws (`std/net`, `std/exec`, `std/actor`, `std/journal`, `std/signal`, `runtime/v1/`). Unblock live server-to-server FD/PTY handover (`atlas-serve-core`) and crash/restart timer + supervision durability.

### 0. `KERNEL-ENGINE-PROBE` (FIRST `atlas` UNIT — Settling `K1`)
- **Goal:** Define `atlas`'s minimal Go/Ergo `KernelEngine` interface (`Eval`, `Restore`, `Snapshot`, `Cut`, `Kill`, `BindTool`, `OnAsyncSettle`) and benchmark **exactly three candidate engines** behind it before writing any production kernel logic.
- **Candidates (exact list and order):**
  1. **`psychoscript`** (`https://github.com/anomalyco/psychoscript`): read first, build bindings from Go; **probe starts with this engine**.
  2. **`Luau`**: embedded Luau runtime behind `KernelEngine`.
  3. **`ergoscript`**: an interpreted Ergo with Ergo's static guarantees — **short design note and smallest-possible spike only** inside this unit.
  *(Bun remains a deferred comparison only on real workload numbers after an embedded engine is running.)*
- **Mandatory 7 measurements (recorded per candidate on the identical cell suite):**
  1. Cold start latency (ms)
  2. Time per cell execution (us/ms across trivial & tool-calling cells)
  3. State persistence kept across successive cells (`restore` + `snapshot` cost)
  4. Async settle waking the session when an external call finishes after cell return/cut
  5. Added binary size overhead (MiB)
  6. Build complexity (`cgo` required vs pure Go; cross-compile impact)
  7. First-try model reliability: run the **10 real-workflow cell tasks** derived from workbox + MacBook OpenCode sessions in [eval-from-sessions.md](eval-from-sessions.md) §4 through a **Hydrogen** worker per candidate language and count first-try passing cells
- **Acceptance:** Benchmark report + winning engine recommendation committed under `docs/specs/atlas/` with reproducible probe scripts and raw timings for all three candidates.

### 1. `atlas-core`
- **Owns:** `modules/atlas` pure domain packages (`thread`, `session`, `turn`, `subagent`, `adapter`, `handle`, `reconcile`, `cutover`).
- **Scope:** Shared `Thread`/`Session`/`Turn` state transitions across `Meta` and `Direct`, recursive parent-child subagent invariants (`parentThreadID`, zero child final hand-back while holding open handles), `Adapter.Capabilities` (never emulate), `BootReconcile` & live `Cutover` state machines matching checked Ergo models (`turn`, `session`, `request`, `direct`, `restart`, `cutover`).
- **Waits on:** `HARNESS-SPEC r2` (`KERNEL-ENGINE-PROBE` and `P1`–`P4` run ahead/beside).

### 2. `atlas-store`
- **Owns:** `modules/atlas/sqlite` + `modules/atlas/memory`.
- **Scope:** Event-sourced `modules/sqlite` store implementing `Decide -> Commit -> Act` in single transactions: command idempotency table, threads & branch edges, recursive subagent tree, handles (`DELIVERS`), wakes/holds, `ask_user_async` questions, prompt queue, pool windows/starts/pushes, kernel cell snapshots/journals, fenced server ownership leases, and boot recovery queries (`openOwners`, pending unsettled deliveries). Linearizability & crash-reopen parity laws (`SqliteAgreesWithMemory`).
- **Waits on:** Unit 1.

### 3. `atlas-api`
- **Owns:** `modules/atlas/api`, `examples/atlas` skeleton, per-thread `/mcp` handler.
- **Scope:** `atlas.Api` typed RPC/CLI/MCP surface (`ergo gen`), per-thread SHA-256-hashed bearer `/mcp` tokens (D11–D13), non-blocking `HostCapacity` port wired to `std/host`, and periodic non-spawning `WellnessReport` checks (q210).
- **Waits on:** Unit 2.

### 4. `atlas-pool`
- **Owns:** `modules/atlas/pool`.
- **Scope:** Moves `mods/pool` into `atlas`: account registry, `5h` / `7d` / model-scoped windows, shared fleet pace line (99% weekly target + 5% leeway), soonest-resetting under-line placement preference, fleet unsettled-start accounting (`inflightSpend`), door refusal naming concrete `retryAt`, atomic held-turn single-wake (`wakeDeliveryId(threadID, retryAt)` blocking double-wake at `now == retryAt` and gone-child phantom wakes), one-claim exhaustion resets, and time-boxed owner pushes. Proven against [models/pool/pool.ergo](models/pool/pool.ergo), [limit](models/limit/limit.ergo), and [rotation](models/rotation/rotation.ergo).
- **Waits on:** Unit 3.

### 5. `atlas-kernel-wake`
- **Owns:** `modules/atlas/kernel`, `modules/atlas/handles`, `modules/atlas/questions`, `modules/atlas/queue`.
- **Scope:** Wires the engine selected in `KERNEL-ENGINE-PROBE` behind `KernelEngine` and folds in [kernel/spec.md](kernel/spec.md): `120s` wait / `30s` compute / `10m` asking bounds, `cut.started` / `cut.calls` / `cut.maps`, `Unfinished` -> `Handed` terminal hand-off, `DELIVERS` total single-deliverer registry, `2s` burst coalesced wake letter (`<=2000 chars`), lost-bindings notice only when lost (`<=160 chars`), 32-worker role slot queue (roots never wait), hourly >15% per-root cell flag, async-only `ask_user_async` across every role (no blocking `question`), and persistent prompt FIFO queue. Proven against [models/kernel/kernel.ergo](models/kernel/kernel.ergo) and [wake](models/wake/wake.ergo).
- **Waits on:** Unit 0 (`KERNEL-ENGINE-PROBE`) and Unit 3.

### 6. `atlas-direct-loop`
- **Owns:** `modules/atlas/direct`, `modules/atlas/tools`, `modules/atlas/guard`.
- **Scope:** Native in-process agent loop on `std/llm`: `NoRetryAfterFirstDelta`, parallel read batching, surgical core tools (`read`, `edit`, `shell`, `search`, `handles`, `kernel`, `subagent`, `ask_user_async`, `job`), explicit permission modes (`ask` | `auto_edit` | `yolo`), recursive zero-spin subagent spawning & settlement, branch-preserving compaction, and **ported `mods/guard` shell safety refusals** (`Destructive`, `FullCopy`, server-PID kill guard, `work gc` guard, subagent long `sleep`, Chrome mock-keychain check; **excluding** removed `host-admit`/`light.sh`/`nice`).
- **Waits on:** Unit 3 (and integrates Unit 5 hooks for `kernel` / `ask_user_async`).

### 7. `atlas-provider-direct`
- **Owns:** `modules/atlas/providers/direct`.
- **Scope:** Direct subscription/API clients for **Codex subscription**, **OpenCode Console**, **OpenCode Go**, and **Anthropic subscriptions**. Antigravity / Gemini direct stays **explicitly gated false unless officially supported** and strictly honors §0 (never proxy, never account rotation).
- **Waits on:** Units 4 and 6.

### 8. `atlas-serve-core`
- **Owns:** `modules/atlas/serve`, `examples/atlas` runtime binary.
- **Scope:** BEAM/OTP-modeled daemon supervision over `std/actor` (`P3`) and `std/tasks`, live server-to-server **cutover & FD/PTY transfer** (`P1`, `P2`, `P4`, [models/cutover/cutover.ergo](models/cutover/cutover.ergo)), cold crash `BootReconcile` ([models/restart/restart.ergo](models/restart/restart.ergo)), pool-hold resume scheduling, Rex pane helper integration, and clean shutdown.
- **Waits on:** Units `P1`–`P4`, 4, 5, and 6.
- **Built (r6): the state image rides the cutover.** At the signalled cutover (`atlas serve --control`, SIGUSR1) the old daemon writes its handover machine's state with `stateimage` beside the control socket and sends the open file as one more descriptor on the control socket (`serve.WithImage`, manifest line `image`; `net.OpenFileFD` in std). The successor maps it through `/dev/fd/N` (`stateimage.Images.Open`) and resumes from the mapped state, not from `FirstHandoverWorld`. A refused image (cut, flipped bit, unknown version) makes it decline before the commit (`serve.SuccessorOnImage`, law `ARefusedImageKeepsTheOldServing`), and the old daemon rolls back and keeps serving. Cases `serve-usr1-terminal-handover` (resumes) and `serve-usr1-refused-image-keeps-old` (`--spoil-image` flips the image's last byte).

### 9. `atlas-meta-claude`
- **Owns:** `modules/atlas/providers/claude`.
- **Scope:** `claude-agent-sdk.query` managed process group, `CLAUDE_CONFIG_DIR` isolation, `priority: "next"` steer, `canUseTool` permission/ask bridge, HTTP `/mcp` injection, native `fork` & `resume`, usage probes, plus reattachable subprocess supervision across server cutovers (`P2`).
- **Waits on:** Unit 8.

### 10. `atlas-meta-codex`
- **Owns:** `modules/atlas/providers/codex`.
- **Scope:** Shared `codex app-server` JSON-RPC instance per home, `CODEX_HOME` shadow overlay for continuation keys, `turn/start` & `turn/steer`, per-thread `mcp_servers` overrides, `account/rateLimits/read` & updates (D47–D56), plus reattachable stdio FD transfer across cutovers (`P1`, `P2`).
- **Waits on:** Unit 8.

### 11. `atlas-meta-agy-acp`
- **Owns:** `modules/atlas/providers/antigravity`, `modules/atlas/providers/acp`.
- **Scope:** Antigravity `agy acp` stdio CLI (`>=1.5.0`) strictly bounded to T3 Code D20–D35 (`GEMINI_HOME`, `SSH_CONNECTION`, read-only SQLite usage errors, HTTP quota summary only where T3 already does it, no spawn health check), strict generic ACP adapter, and minimal pane fallback.
- **Waits on:** Unit 8.

### 12. `atlas-multi-host`
- **Owns:** `modules/atlas/peer`, `modules/atlas/board`.
- **Scope:** Tailnet host identity verification, cross-host quota pool reading & unsettled-start synchronization (q208), read-only remote transcript streaming & `linkOrigin` fencing with namespaced idempotency keys (D57–D65), `modules/board` synchronization ([models/boardhost/boardhost.ergo](models/boardhost/boardhost.ergo)), and multi-host `std/host` wellness aggregation.
- **Waits on:** Units 4 and 8.

### 13. `atlas-tui`
- **Owns:** `modules/atlas/tui`.
- **Scope:** Ergo terminal client on `std/ui` and `hosts/opentui` rendering Prime visual language (`#7c6faf`, `◆ ◇ ◈`, breadcrumb, dock, 6-row scrolling subagent strip, composer tabs, `Executing · Ns`) + `fx` transcript hierarchy (`┃` user rail, `●`/`├`/`└` call and `thinking` tree) with strict mouse-click parity (`MouseUp` without drag-select matches keyboard focus target activation across rows, file paths, tool calls, sessions, options, and links) verified by [models/tui/tui.ergo](models/tui/tui.ergo).
- **Waits on:** Units 8 and 12.

### 14. `atlas-importers-cutover`
- **Owns:** `modules/atlas/import`, migration verification.
- **Scope:** Idempotent `atlas import` commands for existing Claude, Codex, and OpenCode session histories; documented cutover retiring dotfiles `mods/pool`, `mods/kernel`, `mods/wake`, `mods/questions`, `mods/queue`, and `mods/guard` (plus `mods/prime` UI overrides) in favor of `atlas`, while keeping commitments in `modules/orchestrate` and boards in `modules/board`.
- **Waits on:** Units 9, 10, 11, 12, and 13.

### 15. `ATLAS-ONE-MACHINE`
- **Owner rule (2026-11-28, verbatim):** "get rid of planning and the different kind of state machines that we have right now in our orchestrator, it'll only be one state machine. orchestrator goes straight into verifying. we simplify it and we don't need to do the planning. the orchestrator will take care of planning out the unit of work."
- **Rule:** atlas has no planner role and one unit machine: implement -> verify (by running) -> land. The orchestrator writes each unit's goal and Done line itself; no planning state, no planner session, no second unit machine. The roles a unit runs are `implementor` and `verifier`, under a `root` orchestrator; a `worker` stays a helper inside a role, not a unit state.
- **Owns:** `modules/atlas/subagent`, and the role cases in `modules/atlas/{api,kernel,questions,guard,tools}`.
- **Scope (code that still models a planner or a role outside the one machine, to remove in this unit):** `modules/atlas/subagent/tree.ergo` (`RolePlanner`, `RoleReviewer` in `AgentRole`); `modules/atlas/api/messages.ergo` (`FormatAgentRole`, the role parser: `"planner"`, `"reviewer"`); `modules/atlas/kernel/limits.ergo`, `modules/atlas/kernel/slots_usage.ergo` (role cases and the `RolePlanner` slot request in its test); `modules/atlas/questions/questions.ergo` (the role list and a `TargetRole: RolePlanner` row); `modules/atlas/guard/guard.ergo` (role case); `modules/atlas/tools/ops_runtime.ergo` (the `"planner"` and `"reviewer"` role parse).
- **Waits on:** none (docs landed with `atlas-serve-core` r3; the code removal is its own round).
- **Built (r4 of `atlas-serve-core`):** `RolePlanner` and `RoleReviewer` are gone from `AgentRole`; `subagent.UnitLifecycle` is the one unit machine (`UnitImplementing -> UnitVerifying -> UnitLanded`, a failed run back to the implementor) with laws `LandsOnlyAVerifiedHead`, `OnlyImplementorVerifierRoot` and one per transition. A request naming `planner` or `reviewer` (the API's role fields, the `subagent` tool's `role`) is refused with `memory.InvalidInput` / `BadToolArgs` and `subagent.RetiredRoleReason`. A store written before reads its `{"_tag":"RolePlanner"}` and `{"_tag":"RoleReviewer"}` nodes as `RoleWorker` (`sqlite.readableRoles`, law `RetiredRolesStayReadable`).
- **Ruling on a blocked verify (ATLAS-RUNS-ONE-REAL-ERGO-UNIT-IN-A-LANE-WORKSPACE r2):** a verifier round that blocks the run posts one question to the orchestrator, `<run>/verifier/r<N>/ruling` (`unitrun.RulingsOf`), unless the verifier has used the brief's rounds (`maxRounds`). The answer is the orchestrator's ruling. "the hand-back stands" (`memory.RulingStands`, the question's assumption) closes the question, and the run stays blocked. Any other ruling gives the verifier one more round on the same head, with the ruling in its prompt and no implementor round, up to `maxRounds`; the run then hands back that round's verdict. The ledger admits exactly that round after the blocked hand-back: the verifier's turn of the next round, then its hand-back (`memory.rulingAdmits`, law `ARulingOpensOneVerifierRound`). A daemon's work pass takes the run up again (`unitrun.RuledRuns`), although the ledger lists it as ended.

### 16. `ATLAS-REFUSAL-STEERING`
- **Owner rule (2026-11-29, verbatim):** "We should also be able to detract refusals and allow kind of the orchestrator or the owner of the orchestrator to message the orchestrators for kind of a steering and say, hey, actually, I don't want that."
- **Rule:** when a provider refuses or holds a start, or runs it on another model than asked, the session AND its orchestrator each get one plain event: model asked, model given, reason, on how many accounts, until when. An owner or orchestrator steers a held session from outside, without that session taking a turn: cancel its waiting start, change its model, or say "not that" (a cancel with a note).
- **Owns:** `modules/atlas/refusal`.
- **Machine:** `refusal.HeldStartLifecycle` (`StartAsked -> StartHeld -> StartSteered | StartCancelled | StartResumed -> StartRan`). Laws: `SteerReachesHeldStartOnce`, `CancelledStartNeverResumes`, `RefusalNeverSilent`, `ModelUsedIsModelReported`; one law per transition; fault machines for a silent substitution, a silent hold, a double steer and a resume after cancel. The desk (`refusal.Desk`: `Answer`, `SteerStart`, `AwaitHeld`) uses the machine's decisions (`MustTell`, `ReportedModel`, `AcceptsSteer`, `MayResume`); a held start waits on a queue, so a steer wakes it (an event, not a poll).
- **Test story (2026-11-29):** a start asked for one model, was silently given another, the refusal held every account, and nobody could cancel it from outside. Case `examples/atlas/cases/refusal-told-and-cancelled-from-outside` plays it.
- **Requirements from the 2026-11-29 pool incident** (`research/ATLAS-LEARNINGS-1129/learnings-1129.md`; each with its evidence):
  - **R16.1 Narrowest scope.** A refusal holds the narrowest scope its evidence supports: request < model on a login < login < pool. Only "the account's own window is rejected" holds a login; a refusal with no end holds nothing; one request's failover never writes holds on the logins it walks. Evidence: a 429 for one model held the whole login for every model for 5 min, its failover then held all eight logins, and the holds survived a restart (learning 1).
  - **R16.2 The class, not the path.** Every writer of a hold is under one law, not the one path an incident showed. Evidence: the same freeze came back through a bare 429 on plain Opus minutes after the first fix (learning 2).
  - **R16.3 No herd.** Waiters on a hold are admitted a few at a time and never share an expiry time. Evidence (inferred): ~30 waiters fired in the same 5 s, some were refused, and the pool re-held itself every 5 min (learning 3).
  - **R16.4 A cause on every line.** Every hold and refusal record carries request kind, model, status, provider error type, the scope decided and header NAMES (never values or secrets). Evidence: a hold could not be explained from the log; diagnosis took an hour (learning 4).
  - **R16.5 No silent reroute.** A start runs on the model it names or is refused with the reason; it is never quietly moved to another provider. The handle names the model it really runs on, and the caller is told when that differs (`ModelUsedIsModelReported`, `MustTell`). Evidence: "Codex never implements" turned a start naming openai/gpt-6.2-sol-fast into Claude Opus fast, which the provider refused, and the asking orchestrator never knew (learning 5).
  - **R16.6 Steer from outside.** An owner or parent cancels or re-models a waiting start and delivers a steering message without the target taking a model turn (`SteerStart`, `AwaitHeld`). Evidence: a latched start could only be cancelled by its own session, which was itself held (learning 6).
- **Built (r5 of `atlas-serve-core`):**
  - `refusal.Answer` is the only path for a refused or held start. It covers admission holds (`AdmitPinnedSessionTurn`), usage-limit failures (`SettlePoolOnFailure`) and model mismatches (`StartOnPool`).
  - Holds live in `refusal.Holds`, which has unexported fields; its writer `place` has one caller, `Answer` (`ergo code --in refusal references --of place`). `AccountEntry.HoldUntilMs` and `pool.SetAccountHold` are gone. A usage limit no longer marks its login rate-limited.
  - R16.1 is `NarrowestScope` (laws `ScopeIsNarrowest`, `AnswerHoldsTheNarrowestScope`, `FailoverHoldsOnlyItsLogin`, `UsageLimitHoldsOnlyItsModel`).
  - R16.3 is `SpreadMs` (law `HoldsNeverEndTogether`).
  - R16.4 is `DescribeCause` on every notice.
  - R16.5: `StartOnPool` refuses a client bound to another model (law `StartRunsOnTheModelItNames`), and `Answer` refuses a swap (`SwapIsRefusedNeverRun`). The machine gives `StartRefused` (`NoSwapEverRuns`, fault machine `HeldStartRunsSwap`).
  - R16.6: `Api.StartSteer` (cancel, model, not-that), generated to RPC, CLI and MCP (`ergo task gen`).
  - Case `pool-refusal-steered-from-second-process`: `atlas pool-daemon` runs two fake providers. Login L1 refuses one model and serves the other. A second process steers the held start with `atlas remote URL start-steer`.
  - Holds are no longer written to `PoolAccount.LimitedUntilMs`.
- **Built (r6 of `atlas-serve-core`):**
  - Durable desk (invariant 3). `refusal.OpenDesk(store, now)` reopens the holds and held starts the store's refusal ledger keeps (`memory.CmdRecordRefusal`, SQLite table `refusal_ledger`, schema version 2; a version 1 store opens and gains the table, law `PersistenceChecks.VersionOneStoreOpensAndKeepsRefusals`). The ledger is written only by the desk's `record`, which `Answer` and `SteerStart` call; a store that refuses the write leaves the start unheld and says why. Laws `RestartThenReadEqualsBefore`, `ExpiredHoldNotResurrected` (a hold ended before the restart is not restored) and `TheLedgerHoldsWhatAnswerPlaced`. Case `refusal-hold-survives-daemon-restart`: `pool-daemon` holds a start and is killed with SIGKILL; `pool-held` on the same store finds the hold and the start; past the hold's end one admit event lets the start go.
  - No herd (R16.3's second half). Learning 3: about 30 waiters fired in the same 5 s when a hold ended, some were refused, and the pool re-held itself every 5 min. The owner: "start a few at a time, never a herd at one instant". `refusal.AdmitEnded(desk, AdmitRate{PerEvent: K}, now)` is one admit event: it releases at most K of the starts whose hold has ended, oldest first. The rate is data, and the caller's event drives it (no poll, no sleep). Machine `EndedHoldAdmission`: laws `AtMostKPerEvent` and `NoWaiterStarves` (a waiter at position p goes within p/K + 1 events, so W waiters within ceil(W/K)); fault machines `EndedHoldAdmitsAllAtOnce` (the herd) and `EndedHoldAdmitsNewestFirst` (a starving waiter). Desk law `AdmitsFewAtATime`. Case `refusal-hold-end-admits-few-at-a-time`: five starts on one hold leave 2, 2, 1.
- **Waits on:** none.

### 17. `ATLAS-CONTEXT-ECONOMY` (small)
- **Owner (2026-11-29, verbatim):** "i wonder if we can kind of integrate this into atlas as well, this kind of ast reader, so that we can reduce the amount of context coming in and out while keeping it as intelligent as possible so without hamstreaming it. i know we have i know ergo has has a lot of these tools like ast and graph and all sorts of code niceties with its mp mcp, but it might be interesting to develop this a tree sitter or whatever kind of third party thing as well".
- **Rule, in order:** (1) measure first, per thread and per host: cache breaks per hour, uncached input tokens per hour, bytes in per tool kind; (2) then one code reader with two backends behind one operation type: Ergo's own index (the MCP's AST and graph) for `.ergo`, Tree-sitter for other languages. It returns exact line ranges and symbol traces in one batched call. It is offered to an agent, never forced: the plain file read stays.
- **Evidence:** the quoted post (its author's numbers, on Gemini, not ours): cache breaks 46.6/h -> 8.5/h, uncached input 17.73M/h -> 3.54M/h with a Tree-sitter MCP daemon, inline tool output capped at ~8.5 KB; no claim of better code (`research/ATLAS-LEARNINGS-1129/owner-ask.md`).
- **Done line:** the three measures recorded for one real day of atlas threads, then the reader's operation type with laws and both backends, measured against the same day.
- **Waits on:** a direct-path thread that records its token and cache counters.

### 18. `ATLAS-AUTOLITH-STUDY` (small)
- **Owner (2026-11-29):** "this kind of self-modifiable runtime might be interesting".
- **Scope:** a study of Autolith (https://github.com/lambda-symbolics/autolith; an agent in a live Common Lisp image) on three points, each against the Luau engine choice (`kernel/`): checkpoint-and-recover around self-modification; tool call = evaluation (the prompt as a REPL); persistent agents coordinated through channels.
- **Done line:** a dated section in `prior-art.md` with adopt / have / reject for each point and the reason. No code.
- **Waits on:** none.
