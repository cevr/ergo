# PLANNER M: Luau as the only kernel, measured against the psychoscript bar (2026-12-13)

Base of every unit: `9c43e05c0b68481766c3245670f4c9dbcae7a809` (main 517, lane `/workspaces/.work/ergo/plan-m`, clean before and after).
Worker binary measured: `/tmp/opencode/plan-m/worker/atlas-kernel` (5,465,392 bytes), built from `9c43e05c0b` by `internal/experimental/kernelprobe/native/build_worker.sh` against pinned Luau `5d0e79e61d11ac01888802afabf2476d4e18a0f4`.
7 units in `units.json`, every `done_cmd` run red at main 517 under `waitload5.sh`, every `done_cmd` and `accept_cmds` line checked with `sh -n`. Zero new `.go` files are added by this plan.

---

## 1. What is on main 517 (all 21 units of LUAU-ONLY-1211)

Every `done_cmd` from `LUAU-ONLY-1211/units.json` was run verbatim at `9c43e05c0b` under `SLOTS="9 10 11 12 13 14" sh /tmp/opencode/waitload5.sh timeout 2700s ...`, one at a time, and every accepted hash from `wf10-hel/state.md` was checked with `git merge-base --is-ancestor <hash> HEAD` (0 = ancestor of main 517):

| # | Unit | Accepted head (`state.md`) | Done at main 517 | Line seen |
|---|---|---|---|---|
| 1 | `ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME` | `420be2886a` (`is-ancestor` = 0) | green (exit 0, 76.9s) | `ok law ARestoreComesOnlyBeforeTheFirstCell (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerKeepsNoHostFrame (38.01s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	38.090s` |
| 2 | `ATLAS-KERNEL-WORKER-MAIN-CHOOSES-NO-HEAP-FLOOR` | `46efa3797b` (`is-ancestor` = 0) | RED (exit 1, 0.2s) | `missing ReleaseHeapFloor in runtime/v1` |
| 3 | `ATLAS-KERNEL-WORKER-MALLOC-HAS-ONE-ARENA` | `678e8720cd` (`is-ancestor` = 0) | green (exit 0, 32.2s) | `--- PASS: TestWorkerMallocHasOneArena (30.81s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	30.907s` |
| 4 | `ATLAS-KERNEL-SNAPSHOT-WRITES-TEXT-NOT-A-TREE` | `4a8319e830` (`is-ancestor` = 0) | RED (exit 1, 4.5s) | `missing TestWorkerSnapshotBuildsNoTree in internal/experimental/kernelprobe` |
| 5 | `ATLAS-KERNEL-RESTORE-READS-TEXT-NOT-A-TREE` | `70f066ea4b` (`is-ancestor` = 0) | green (exit 0, 32.1s) | `--- PASS: TestWorkerRestoreBuildsNoTree (30.82s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	30.977s` |
| 6 | `ATLAS-KERNEL-SNAPSHOT-NAMES-UNCHANGED-GLOBALS` | `8b5e73b752` (`is-ancestor` = 0) | green (exit 0, 33.2s) | `ok law ASnapshotSinceMergesToTheFullOne (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerSnapshotSinceSendsOnlyWhatChanged (29.87s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	29.958s` |
| 7 | `ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT` | `8adeae12c5` (`is-ancestor` = 0) | green (exit 0, 50.4s) | `ok law AnEvalCarriesItsComputeLimit (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerCellEndsAtItsComputeLimit (30.05s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	30.139s` |
| 8 | `ATLAS-KERNEL-COMPUTING-CELL-HEARS-ITS-HOST` | `e19a361cd6` (`is-ancestor` = 0) | green (exit 0, 31.5s) | `ok law ACutEndsACellTheHostInterrupted (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerComputingCellHearsItsHost (26.69s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	26.755s` |
| 9 | `ATLAS-KERNEL-SESSION-VM-HAS-A-HEAP-LIMIT` | `b3bb0337e8` (`is-ancestor` = 0) | green (exit 0, 25.0s) | `--- PASS: TestWorkerCellStopsAtTheHeapLimit (24.15s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	24.209s` |
| 10 | `ATLAS-KERNEL-CELL-MAKES-AT-MOST-4096-CALLS` | `ba4cdb460a` (`is-ancestor` = 0) | green (exit 0, 1.5s) | `ok law ACellMakesAtMostMaxCallsPerCell (100 cases) ; PASS (1 tests)` |
| 11 | `ATLAS-KERNEL-CELL-OUTPUT-KEEPS-HEAD-AND-TAIL` | `0861c41e3c` (`is-ancestor` = 0) | green (exit 0, 22.4s) | `--- PASS: TestWorkerCellOutputKeepsHeadAndTail (21.61s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	21.680s` |
| 12 | `ATLAS-KERNEL-EVAL-GIVES-THE-CELL-ITS-CLOCK` | `981470739d` (`is-ancestor` = 0) | green (exit 0, 25.2s) | `ok law AnEvalCarriesItsClock (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerCellReadsItsEvalsClock (22.44s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	22.500s` |
| 13 | `ATLAS-KERNEL-CELL-SEES-ITS-TOOL-LISTING` | `35f30a3c47` (`is-ancestor` = 0) | green (exit 0, 31.5s) | `ok law AToolNotListedFailsWithItsReason (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerCellReadsItsToolListing (28.23s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	28.301s` |
| 14 | `ATLAS-KERNEL-HELD-CALL-FAILS-WITH-ITS-HANDLE` | `04fee0222d` (`is-ancestor` = 0) | green (exit 0, 35.5s) | `ok law AHeldResultFailsItsCallWithTheHandle (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerHeldCallFailsWithItsHandle (30.14s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	30.221s` |
| 15 | `ATLAS-KERNEL-SHELL-AND-SUBAGENT-CALLS-GIVE-HANDLES` | `f71ac93c71` (`is-ancestor` = 0) | green (exit 0, 30.0s) | `--- PASS: TestWorkerShellAndSubagentCallsGiveHandles (28.18s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	28.250s` |
| 16 | `ATLAS-KERNEL-CELL-ATTACHES-FILES` | `25089b2776` (`is-ancestor` = 0) | green (exit 0, 27.2s) | `ok law AttachedPathsAreAbsoluteEachOnceInOrder (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerCellAttachesFiles (24.51s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	24.570s` |
| 17 | `ATLAS-KERNEL-TOOLS-MAP-SETTLES-EACH-ITEM` | `fd5b402d76` (`is-ancestor` = 0) | green (exit 0, 24.6s) | `--- PASS: TestWorkerToolsMapSettlesEachItem (23.71s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	23.772s` |
| 18 | `ATLAS-KERNEL-CELL-READS-ITS-CUT-RECORD` | `bf60ff1808` (`is-ancestor` = 0) | green (exit 0, 24.2s) | `ok law ACutNamesTheMapsItStopped (100 cases) ; PASS (1 tests) ; --- PASS: TestWorkerCellReadsItsCutRecord (21.81s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	21.867s` |
| 19 | `ATLAS-KERNEL-FUNCTIONS-RETURN-AFTER-A-RESTART` | `3c771d150c` (`is-ancestor` = 0) | green (exit 0, 22.9s) | `--- PASS: TestWorkerFunctionsReturnAfterARestart (20.84s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	20.911s` |
| 20 | `ATLAS-KERNEL-CELL-LISTS-ITS-BINDINGS` | `1ed03d28c0` (`is-ancestor` = 0) | green (exit 0, 21.4s) | `--- PASS: TestWorkerCellListsItsBindings (20.76s) ; ok  	github.com/cevr/ergo/internal/experimental/kernelprobe	20.819s` |
| 21 | `ATLAS-KERNEL-DELETES-THE-OP-WIRE-ENGINE` | `264ac46726` (`is-ancestor` = 0) | green (exit 0, 28.6s) | `(exit 0; no stdout)` |

### Findings on Slice 1

1. **All 21 accepted heads landed on main 517** (`git merge-base --is-ancestor <hash> HEAD` exited `0` for all 21). The two units with no merge commit named for them — **7. `ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT`** (`8adeae12c5`) and **14. `ATLAS-KERNEL-HELD-CALL-FAILS-WITH-ITS-HANDLE`** (`04fee0222d`) — both landed through stacked child branches (`luau-base-507` `a23f040f1b`, `state.md:5276`) and **both are GREEN at main 517** (exit 0).
2. **Unit 2 (`ATLAS-KERNEL-WORKER-MAIN-CHOOSES-NO-HEAP-FLOOR`, `46efa3797b`) — landed and GREEN under its round-2 spelling (no unit needed):**
   - `units.json`'s pre-ruling `done_cmd` exited 1 on `missing ReleaseHeapFloor in runtime/v1`.
   - Why: in round 2 (`a88ac6473b..46efa3797b`, `state.md:5251-5252, 5263`), the orchestrator ruled on Planner G's Owner Question 2 that `pace.NewPercent` itself drops both heap floors (`runtime/v1/heap.go`, `runtime/rt/pace.go`), and `examples/atlas/cmd/atlas-kernel/main.ergo:32` binds `pace.NewPercent(100)`.
   - Verified on main 517: `go test -count=1 -v -run '^TestWorkerCollectsBelowTheHeapFloors$' ./internal/experimental/kernelprobe` exited `0` (`--- PASS: TestWorkerCollectsBelowTheHeapFloors (22.07s)`). All four mutant rows are intact.
3. **Unit 4 (`ATLAS-KERNEL-SNAPSHOT-WRITES-TEXT-NOT-A-TREE`, `4a8319e830`) — landed, and its C++ shim guard was broken by `3ee13002fc` (actioned as Unit 6):**
   - `units.json`'s `done_cmd` exited 1 on `missing TestWorkerSnapshotBuildsNoTree in internal/experimental/kernelprobe`.
   - Why: commit `3ee13002fc` (`merge: off-go-modules-atlas-kernel-worker-worker-snapshot-text` `75f7639d7e`, 2026-12-12) ported the Ergo worker-side row `atlas-kernel-snapshot-value-built-as-a-tree-in-the-worker` to the allocation-counting law `SnapshotFrameAllocationsDoNotScaleWithValueMembers` (verified green at main 517: `ok law SnapshotFrameAllocs.SnapshotFrameAllocationsDoNotScaleWithValueMembers under onSnapshotFrameAllocs (100 cases)`, exit 0), **deleted** `worker_snapshot_text_test.go` (`TestWorkerSnapshotBuildsNoTree`), and left the C++ shim row `atlas-kernel-snapshot-value-built-as-a-tree-in-the-shim` (`modules/atlas/testdata/mutants.json:5541-5549`, on `internal/experimental/kernelprobe/native/luau_c/luau_c.cpp`) with `"killers": []` and the false `"gap": "go-tree: internal/experimental/kernelprobe/native/luau_c/luau_c.cpp; goes with the Go"`. `luau_c.cpp` is the live C++ Luau VM shim linked into `atlas-kernel`, not Go code going away with Go.
   - Closed by **Unit 6 (`ATLAS-KERNEL-SNAPSHOT-SHIM-ROW-AND-RESTORE-TEXT-LAW`)**, which restores `TestWorkerSnapshotBuildsNoTree` inside existing `worker_snapshot_test.go` (0 new `.go` files), removes the false `"gap"`, and also ports `luauvm.ergo`'s flaky RSS-killed sibling row `atlas-kernel-restore-value-built-as-a-tree-in-the-worker` (`ROADMAP.md:75`) to a deterministic Ergo allocation-counting law.

---

## 2. The psychoscript bar (`2026-12-11-psychoscript-bar.md`), measured on main 517

Every numbered line and sub-item was measured against `/tmp/opencode/plan-m/worker/atlas-kernel` via `/tmp/opencode/luau-red.sh` (`mods@3418002004`) and `/tmp/opencode/plan-m/measure_bar.py`:

| Bar line | Item | Verdict at main 517 | Measured line seen | Closed by |
|---|---|---|---|---|
| **1** | Contract W1..W24 (`conformance.test.ts` & `line-json-workers.test.ts` at `mods@3418002004`) | **not met (host fixture + worker W13 rewording)** | `conformance: 71 pass 1 fail` (`(fail) the luau worker (line-json) > W13 ... error: the live binding is omitted, not stored`); `line-json: 38 pass 1 fail` (`Received: ["kept", "live"]` — `engines.ts:125` uses `live = function() end`, now stored by unit 19). Direct probe of W12 & W15 on worker: `attached: ["/tmp/a.png","/var/tmp/b.png"]`; `StillRunning` with `handle.id = "h_held"`. | Host's half (`engines.ts:125`, `line-json.ts` caps) + **Unit 1** (reworded W13) |
| **1 (reworded W13)** | *"a restart names every binding the agent can no longer use: not carried, OR carried but dead"* | **not met** | `stored_names: ["call_h","plain","sh_h","sub_h","top_add"]`, `omitted` names none of `sh_h, sub_h, call_h`, `kernel.bindings()` sets `unkept = nil`; after restore `sh_h:wait(100)` fails with `cell:1: attempt to call missing method 'wait' of table` (carried, dead, and unnamed). | **Unit 1** (`ATLAS-KERNEL-HANDLES-STAY-LIVE-AFTER-A-RESTART`) |
| **2.1** | Liveness after restart: plain data (Map-like arbitrary keys, buffers with NUL, vectors, cycles, shared refs, `kernel.clock`) + top-level function | **met** | `plain_and_topfn_after_restore: {"status":"ok","value":true}` (`plain.self == plain`, `plain.a == plain.b`, `buffer.tostring(plain.buf)`, `vector.create(1,2,3)`, `top_add(5) == 15`). | On main (units 4, 5, 19) |
| **2.2** | Liveness after restart: a closure over a counter | **not met** | `omitted: {"name":"inc_counter","reason":"function"}` (`kernel.bindings`: `unkept: "function"`). | **Unit 3** (`ATLAS-KERNEL-CLOSURES-AND-METATABLES-SURVIVE-A-RESTART`) |
| **2.3** | Liveness after restart: a class instance with a getter and a method (Luau metatable table) | **not met** | `omitted: {"name":"box_inst","reason":"unsupported"}` (`SnapEncoder::table` `luau_c.cpp:2891-2913` rejects user metatables). | **Unit 3** (`ATLAS-KERNEL-CLOSURES-AND-METATABLES-SURVIVE-A-RESTART`) |
| **2.4** | Liveness after restart: a generator half read (`coroutine.create` / `coroutine.wrap`) | **not met** | `omitted: {"name":"gen_co","reason":"live"}, {"name":"gen_wrap","reason":"function"}`. | **Unit 5** (`ATLAS-KERNEL-COROUTINES-SURVIVE-A-RESTART`) |
| **2.5** | Liveness after restart: a settled call handle / promise (`tools.start.<tool>` after `tools.await`) | **not met** | `omitted: {"name":"settled_h","reason":"live"}` (`SnapEncoder::table` `luau_c.cpp:2906-2912` rejects `Handle` even when `h.done == true`). | **Unit 2** (`ATLAS-KERNEL-INFLIGHT-CALL-RESTORES-AS-CALLLOST`) + **Unit 4** (`kernel.promise()`) |
| **2.6** | Liveness after restart: a promise/handle pending on a timer (rings after restore) | **not met** | `kernel = ["bindings","clock","seed","session"]`, `os = ["time"]`: no timer handle or `sleep`/`after` API exists in the VM. | **Unit 4** (`ATLAS-KERNEL-TIMERS-SURVIVE-CELLS-AND-A-RESTART`) |
| **2.7** | Liveness after restart: an async iterator half read (coroutine awaiting host calls/timers between `coroutine.yield`s) | **not met** | `co_tool_err: "prelude:38: HostCallOutsideCell: a host call is awaited only from the cell's own code, not from inside a coroutine"`, and `LUA_TTHREAD` is omitted as `"live"`. | **Unit 5** (`ATLAS-KERNEL-COROUTINES-SURVIVE-A-RESTART`) |
| **2.8** | Liveness after restart: a live shell handle (`wait` reaches the tool again), plus subagent & held-call handles | **not met** | `shell_handle_after_restore: [false, "cell:1: attempt to call missing method 'wait' of table"]`; `subagent_handle_after_restore: [false, "cell:1: attempt to call missing method 'refresh' of table"]`; `call_handle_after_restore: [false, "cell:1: attempt to call missing method 'wait' of table"]`. | **Unit 1** (`ATLAS-KERNEL-HANDLES-STAY-LIVE-AFTER-A-RESTART`) |
| **2.9** | Liveness after restart: a closure over a shell handle | **not met** | `omitted: {"name":"poll_sh","reason":"function"}` (and `sh_h` loses its metatable without Unit 1). | **Unit 1** + **Unit 3** |
| **2.10** | Liveness after restart: a promise pending on nothing (pending as before) | **not met** | `kernel` has no user-creatable deferred promise handle (`kernel.promise()`), and unsettled `Handle` is omitted as `"live"`. | **Unit 4** (`ATLAS-KERNEL-TIMERS-SURVIVE-CELLS-AND-A-RESTART`) |
| **2.11** | Liveness after restart: carried and failing clearly — a handle awaiting a host call in flight at save ends with `CallLost` | **not met** | `snap_while_yielded: {"stored":[],"omitted":[{"name":"inflight","reason":"live"}]}`; `snap_after_cut: {"stored":[],"omitted":[{"name":"inflight","reason":"live"}]}` (`inflight` is `nil` after restore instead of raising `CallLost`). | **Unit 2** (`ATLAS-KERNEL-INFLIGHT-CALL-RESTORES-AS-CALLLOST`) |
| **2.12** | Liveness after restart: carried-but-dead kinds (psychoscript has 1: unread `fetch` stream) | **not met today (0 after Unit 1)** | Luau has no host stream type, but `sh_h`, `sub_h`, `call_h` are currently carried-but-dead; once Unit 1 restores their metatables, Luau has **0** carried-but-dead kinds (beating psychoscript). | **Unit 1** (`ATLAS-KERNEL-HANDLES-STAY-LIVE-AFTER-A-RESTART`) |
| **3.1** | Limits: wait on a host call is not charged | **met** | 120 ms `limits.computeMs` with a 350 ms host reply delay ended `{"status":"ok","value":"awake"}`. | On main (unit 7) |
| **3.2** | Limits: busy loop is cut at the limit with state kept | **met** | 200 ms `limits.computeMs` stopped `while true do end` in `200.6 ms` with `"ComputeLimit: the cell used its 200 ms of compute"`, and `kept_before_loop` read back as `42`. | On main (unit 7) |
| **3.3** | Limits: allocation runaway stopped by exact counting allocator (no RSS watchdog interval) | **met** | Under 32 MiB `limits.heapBytes`, `buffer.create(65536)` runaway stopped in `17.7 ms` (local) / `4.4 ms` (global) with `"HeapLimit: the session's VM is at its 32 MiB limit"`; worker stayed alive and `before_oom == "safe"`. | On main (unit 9) |
| **3.4** | Limits: interrupt (`cut`) and host death stop a computing cell | **met** | `cut` during `while true do end` answered `{"type":"cut","open":[],"maps":[]}` in `0.4 ms`; host closing stdin during `while true do end` exited `0` in `9.8 ms`. | On main (unit 8) |
| **4.1** | Restart: timers are program data re-armed from their deadlines | **not met** | No timer data type or deadline re-arming exists in `luau_c.cpp`. | **Unit 4** (`ATLAS-KERNEL-TIMERS-SURVIVE-CELLS-AND-A-RESTART`) |
| **4.2** | Restart: awaited calls live in a registry and fail as `CallLost` on restore | **not met** | `Handle` in `byCell` is omitted as `"live"` on snapshot instead of restoring as `CallLost`. | **Unit 2** (`ATLAS-KERNEL-INFLIGHT-CALL-RESTORES-AS-CALLLOST`) |
| **5** | Tools surface (Luau's own worker contract surface) | **met (worker half)** | `listed_count: 1`, `doc_id: "fs.read"`, `withheld_err: "tools.secret is not offered to this agent: denied for worker. Tools: tools.fs.read"`, `unknown_err: "tools.unknown is not a tool here. Tools: tools.fs.read"`, `mapped: [{ok:true,value:10},{ok:false,error:"bad2"},{ok:true,value:30}]`, `json_rt: "{\"a\":[true,\"x\"],\"b\":1}"`, `tbl_str: "table: #1"`, `cut_rec`, `os_time: 1765000000`. | On main (units 11-20); prompt text in `mods` is host's half |
| **6** | Memory: psychoscript 99 MB idle, Bun 59 MB, Luau worker ~5.4-7 MB | **met** | Static binary `5.47 MB`; idle session at `ready` (with no `GOGC` env override): `7,036 kB` private (`7,044 kB` RSS); after 1 cell: `7,432 kB` private (`7,440 kB` RSS) — 8x under Bun and 14x under psychoscript. | On main (units 1-6) |

---

## 3. The units left, in order ("blocks an evaluation first")

1. **`ATLAS-KERNEL-HANDLES-STAY-LIVE-AFTER-A-RESTART`** (OPUS, base `9c43e05c0b`, bump `false`, deps: none (startable now), unblocks_eval: `orchestrator, implementor, verifier, worker`) — Shell, subagent and held-call handles keep their metatables across snapshot and restore, so their methods reach the host again. Red at base (exit 1): `missing TestWorkerHandlesStayLiveAfterARestart in internal/experimental/kernelprobe/worker_handles_test.go: handles lose their metatables on restore`.
2. **`ATLAS-KERNEL-INFLIGHT-CALL-RESTORES-AS-CALLLOST`** (OPUS, base `9c43e05c0b`, bump `false`, deps: `ATLAS-KERNEL-HANDLES-STAY-LIVE-AFTER-A-RESTART`, unblocks_eval: `orchestrator, implementor, verifier, worker`) — A settled tools.start handle restores with its outcome; an in-flight one restores and fails tools.await with CallLost. Red at base (exit 1): `missing TestWorkerInflightCallRestoresAsCallLost in internal/experimental/kernelprobe/worker_held_test.go: Handle is omitted as live instead of restoring settled or CallLost`.
3. **`ATLAS-KERNEL-CLOSURES-AND-METATABLES-SURVIVE-A-RESTART`** (OPUS, base `9c43e05c0b`, bump `false`, deps: `ATLAS-KERNEL-INFLIGHT-CALL-RESTORES-AS-CALLLOST`, unblocks_eval: `orchestrator, implementor, verifier, worker`) — Luau closures (with shared mutable upvalues and folded locals) and user metatable tables survive snapshot and restore. Red at base (exit 1): `missing TestWorkerClosuresAndMetatablesSurviveARestart in internal/experimental/kernelprobe/worker_functions_test.go: closures and user metatables are omitted on snapshot`.
4. **`ATLAS-KERNEL-TIMERS-SURVIVE-CELLS-AND-A-RESTART`** (OPUS, base `9c43e05c0b`, bump `false`, deps: `ATLAS-KERNEL-CLOSURES-AND-METATABLES-SURVIVE-A-RESTART`, unblocks_eval: `orchestrator, implementor`) — kernel.after, kernel.sleep and kernel.promise work across cells and survive a restart as program data re-armed from deadlines. Red at base (exit 1): `missing TestWorkerTimersSurviveCellsAndARestart in internal/experimental/kernelprobe/worker_clock_test.go: kernel has no timers or program-data promises`.
5. **`ATLAS-KERNEL-COROUTINES-SURVIVE-A-RESTART`** (OPUS, base `9c43e05c0b`, bump `false`, deps: `ATLAS-KERNEL-TIMERS-SURVIVE-CELLS-AND-A-RESTART`, unblocks_eval: `orchestrator, implementor, verifier, worker`) — Coroutines and coroutine.wrap iterators can await host calls and timers, and survive snapshot and restore from their yield points. Red at base (exit 1): `missing TestWorkerCoroutinesSurviveARestart in internal/experimental/kernelprobe/worker_functions_test.go: coroutines cannot await host calls or survive a restart`.
6. **`ATLAS-KERNEL-SNAPSHOT-SHIM-ROW-AND-RESTORE-TEXT-LAW`** (OPUS, base `9c43e05c0b`, bump `false`, deps: none (startable now), unblocks_eval: `none`) — Restore TestWorkerSnapshotBuildsNoTree for luau_c.cpp's SnapEncoder row, and kill luauvm's restore-text row by an Ergo alloc law. Red at base (exit 1): `atlas-kernel-snapshot-value-built-as-a-tree-in-the-shim still carries the false go-tree gap`.
7. **`ATLAS-KERNEL-WORKER-UNEXPORTS-UNCALLED-NAMES`** (DEEPSEEK, base `9c43e05c0b`, bump `false`, deps: none (startable now), unblocks_eval: `none`) — Unexport HeardFrames, SearchCall, ToolPath, SnapshotFrameAllocs and RestoreFrameAllocs in modules/atlas/kernel/worker. Red at base (exit 1): `modules/atlas/kernel/worker still exports uncalled names among HeardFrames, SearchCall, ToolPath, SnapshotFrameAllocs, RestoreFrameAllocs`.

### Parallelism and stack DAG

- **Startable immediately in parallel on `9c43e05c0b` (3 units):**
  - `ATLAS-KERNEL-HANDLES-STAY-LIVE-AFTER-A-RESTART` (root of the 5-unit `luau_c.cpp` liveness stack: `1 -> 2 -> 3 -> 4 -> 5`)
  - `ATLAS-KERNEL-SNAPSHOT-SHIM-ROW-AND-RESTORE-TEXT-LAW` (independent: touches `worker_snapshot_test.go`, `luauvm.ergo`, `mutants.json`)
  - `ATLAS-KERNEL-WORKER-UNEXPORTS-UNCALLED-NAMES` (independent: touches `worker/frames.ergo`, `worker/step.ergo`, `mutants.json`)
- **The `luau_c.cpp` liveness chain (`1 -> 2 -> 3 -> 4 -> 5`):** all five edit `SESSION_PRELUDE`, `SnapEncoder`, `SnapReader` and `SnapDecoder` in `internal/experimental/kernelprobe/native/luau_c/luau_c.cpp`, and each builds directly on the previous codec tag (closures in 3 close over live `ShellHandle`s from 1 and `CallLost` handles from 2; coroutines in 5 serialize `coroutine.wrap` via 3's closure codec and await 4's timers).

---

## 4. The host's half (`mods` repository on the Mac, not this tree)

Each item below is already implemented and answered by `atlas-kernel` on main 517; the host side in `mods` only needs to send/read it or update its contract fixture:

1. **Stale W13 & `line-json-workers.test.ts` law (c) fixture (`mods/kernel/contract/engines.ts:125` `LUAU_KEPT` + `obligations.ts:310` W13 wording):**
   - `LUAU_KEPT` currently binds `live = function() end` expecting it in `omitted`; since Unit 19 the worker answers `{"type":"snapshot"}` with `{"name":"live","value":{"code":"live = function() end","t":"fn"}}` in `stored.bindings`. (After Unit 3, Luau closures and user metatables are carried too; after Unit 5, suspended Luau coroutines are carried too.)
   - Change `LUAU_KEPT`'s unkept binding to a dynamic C iterator `live = string.gmatch("a", ".")` (which the worker answers in `stored.omitted` as `{"name":"live","reason":"function"}`) or `live = newproxy()` (`{"name":"live","reason":"unsupported"}`), and apply the Mac root's W13 rewording (*"a restart names every binding the agent can no longer use: not carried, OR carried but dead"*).
2. **W12 `attach` capability (`mods/kernel/contract/line-json.ts:13`, `engines.ts:200`, and removing `withAttachRefused` in `mods/kernel/line-json.ts:28`):**
   - On `open`, the worker already answers: `{"seq":1,"cell":"","type":"ready","session":"s_mem","snapshot":true,"attach":true}`.
   - On `attach("a.png", "/var/tmp/b.png", "a.png")` in `/tmp`, the worker already answers: `{"seq":3,"cell":"c_att","type":"ended","status":"ok","value":"done","values":["done"],"bindings":[],"lost":[],"attached":["/tmp/a.png","/var/tmp/b.png"]}`.
3. **W15 `held` capability (`mods/kernel/contract/line-json.ts:13`, `engines.ts:202`, and `result.handle` in `mods/kernel/line-json.ts:44` & `worker/line-json-workers.ts`):**
   - On `{"type":"result","call":"k1","ok":false,"error":"still running","handle":"h_held"}`, the worker already answers `{"seq":7,"cell":"c_held","type":"settled","call":"k1"}` and fails the awaiting call in the cell with `StillRunning` carrying live `handle = { id = "h_held", state = "running", ... }`.
4. **Delta snapshots (`snapshot.since` / `stored.same` in `mods/kernel/worker/line-json-workers.ts`):**
   - On `{"type":"snapshot","since":<last_stored_seq>}`, the worker already answers `{"seq":N,"cell":"","type":"stored","bindings":[<new_or_changed>],"omitted":[...],"same":["<unchanged_name>",...]}`.
5. **Computing orphan in W18 (`mods/kernel/contract/engines.ts:198`) and optional host fields (`open.limits.heapBytes`, `eval.clock`, `eval.tools[].input`, `eval.withheld`, `eval.cut` / `cut.maps`, `output.omitted`, `docs.search`, `mods/kernel/description.ts` `LUAU_MISSING`):**
   - The worker already exits 0 within ~10 ms on host stdin EOF during `while true do end` (`eof_busy: 9.8 ms, exit_code: 0`), answers `{"type":"cut","cell":"c","reason":"interrupt"}` during `while true do end` in `0.4 ms` with `{"seq":N,"cell":"c","type":"cut","open":[...],"maps":[...]}`, enforces `open.limits.heapBytes`, updates `kernel.clock`/`os.time()` from `eval.clock`, serves `tools.list()`/`tools.docs(id)`/`tools.docs.search(q)` (emitting `{"type":"call","name":"docs.search","args":{"query":q},"mode":"await"}`), refuses `eval.withheld` tools with their reason, emits `{"type":"output","text":"...","omitted":N}` under `limits.outputChars`, and exposes `eval.cut` as `kernel.cut`.

---

## 5. Slice 4: Harmony reading of `modules/atlas/kernel/worker`'s exported declarations

Importers of `modules/atlas/kernel/worker` across the entire repository: **2** (`examples/atlas/cmd/atlas-kernel/main.ergo` and `modules/atlas/kernel/luauvm/luauvm.ergo`).

- **Unexported by Unit 7 (`ATLAS-KERNEL-WORKER-UNEXPORTS-UNCALLED-NAMES`):**
  1. `HeardFrames` (`step.ergo:148`) -> `heardFrames` (0 external callers; named in `2026-12-12-carbon-1.md:45`).
  2. `SearchCall` (`step.ergo:544`) -> `searchCall` (0 external callers; named in `2026-12-12-carbon-1.md:45`).
  3. `SnapshotFrameAllocs` (`frames.ergo:43`) -> `snapshotFrameAllocs` (0 external callers; private alloc-counter test fixture operation type, like `std/fs/roots.ergo:65` `rootAgreement`; named in `2026-12-12-carbon-1.md:45`).
  4. `RestoreFrameAllocs` (`frames.ergo:115`) -> `restoreFrameAllocs` (0 external callers; private alloc-counter test fixture operation type; named in `2026-12-12-carbon-1.md:45`).
  5. `ToolPath` (`step.ergo:569`) -> `toolPath` (0 external callers; fifth zero-caller helper added in the same 505..517 range).
- **Called by importers (stay exported):**
  - `Serve` (`step.ergo:127`): called by `examples/atlas/cmd/atlas-kernel/main.ergo:33`.
  - `VM` (`vm.ergo:15`): bound by `examples/atlas/cmd/atlas-kernel/main.ergo:32` and implemented by `modules/atlas/kernel/luauvm/luauvm.ergo:15`.
  - `Given`, `Tool`, `Withheld` (`vm.ergo:87-95`): `Given` (and its field element types `Tool`, `Withheld`) is taken by `luauvm.Start` / `luauvm.GivenText` (`luauvm.ergo:22,30-45`).
  - `Stop`, `Stopped`, `StopEnded`, `StopFailed`, `StopWaiting`, `StopFault`, `StopInterrupted`, `VMCall` (`vm.ergo:103-112, 161`): constructed by `luauvm.ReadStop` (`luauvm.ergo:22,62,126-175`).
  - `Snapshot`, `Binding`, `Omission`, `Omitted`, `ReasonOf` (`vm.ergo:117-149`): constructed/consumed by `luauvm.Snapshot`, `luauvm.Restore`, `luauvm.ReadSnapshot` (`luauvm.ergo:81-124`).
  - `Quote`, `Raw` (`frames.ergo:379,382`): called by `luauvm.GivenText`, `luauvm.Settle`, `luauvm.Restore` (`luauvm.ergo:39,43,55,89`).
- **Pre-505 pure wire / step / scripted-VM surface (stays exported, with reason):**
  - `HostFrame` (+ variants), `Event` (+ variants), `Frame`, `ReadHost`, `Line` (`frames.ergo:21-38, 94, 336`), `State`, `OpenCall`, `Pending`, `NewState`, `Replay`, `Reset`, `OnHost`, `MaxOpenCalls`, `MaxCallsPerCell` (`step.ergo:16-113, 226`), `NothingGiven`, `ReasonWord`, `Scripted`, `NewScripted` (+ `Scripted`'s `VM` provider methods `Open`, `Start`, `Settle`, `SettleHeld`, `Resume`, `Cut`, `Interrupt`, `Close`, `Snapshot`, `Restore`, `ScriptedDepth`, `ScriptedBytes` in `vm.ergo`): this is the pure line-JSON wire codec and deterministic step machine reserved for Atlas's own in-repo live-worker `KernelPort` engine (`wf10-hel/state.md:4777`, noted in `LUAU-ONLY-1211/planner.md` item 21). Note `Count` on `snapshotAllocHost` and `restoreAllocHost` (`frames.ergo:78,153`) has an unexported receiver type and is already excluded from exports by `DAILY-RIFF/harmony.sh`.

---

## 6. What I did not write and why

- **The 19 green units of `LUAU-ONLY-1211` + Unit 2 (`ATLAS-KERNEL-WORKER-MAIN-CHOOSES-NO-HEAP-FLOOR`):** all 20 are on main 517 and green (Unit 2 via `pace.NewPercent(100)` and `TestWorkerCollectsBelowTheHeapFloors`, exit 0); excluded by the brief (*"NOT yours: ... any unit of the first round that is green on main"*).
- **The `mods` repository changes:** excluded by the brief (*"NOT yours: the mods repository"*); listed in Section 4 with the exact protocol lines `atlas-kernel` already answers.
- **Replacing `modules/atlas/kernel/luauvm/shim` (`cgo`) with `extern c`:** excluded by the brief (*"NOT yours: ... the native backend"*) and already planned in `roadmap/K/units.json` as `MODULES-ATLAS-LUAUVM-BINDS-C-WITHOUT-THE-GO-SHIM`.
- **Render roadmap rows `ATLAS-KERNEL-FAILED-CELL-RESTORES-ITS-BINDINGS` and `ATLAS-KERNEL-CALLS-THE-RENDER-API-IN-PROCESS` (`ROADMAP.md:396-397`):** neither is a gap of Slice 1, the psychoscript bar (Slice 2), or the harmony reading (Slice 4); moreover, contract obligation W5 explicitly requires a failed cell to *keep* bindings written before the error, so any atomic rollback mode for Render requires an explicit opt-in `eval` protocol flag agreed with the host first.

## 7. Owner questions

None. Every gap of the psychoscript bar is solvable inside the worker's existing opaque snapshot encoding and read-only `kernel` table without breaking W1..W24 determinism or changing the line-JSON wire envelope.

## 8. Checks run, with exit codes

- `git merge-base --is-ancestor <hash> HEAD` on all 21 accepted hashes from `wf10-hel/state.md`: exit 0 (21/21 on main 517).
- 21 x `done_cmd` of `LUAU-ONLY-1211/units.json` at `9c43e05c0b` under `waitload5.sh`: 19 x exit 0, 2 x exit 1 (unit 2 pre-ruling symbol name, unit 4 deleted Go test file).
- Follow-up checks on units 2 and 4 at `9c43e05c0b`: `go test -count=1 -v -run '^TestWorkerCollectsBelowTheHeapFloors$' ./internal/experimental/kernelprobe` exit 0 (22.07s); `bin/ergo test --fresh -k '(^|[.])SnapshotFrameAllocationsDoNotScaleWithValueMembers$' ./kernel/worker` exit 0 (100 cases).
- Worker build `internal/experimental/kernelprobe/native/build_worker.sh /tmp/opencode/plan-m/worker`: exit 0 (5,465,392-byte static `atlas-kernel`).
- Contract runner `/tmp/opencode/luau-red.sh /tmp/opencode/plan-m/worker/atlas-kernel` (`mods@3418002004`): script exit 0 (`conformance.test.ts` exit 1: 71 pass, 1 fail on W13 stale `live = function() end`; `line-json-workers.test.ts` exit 1: 38 pass, 1 fail on law (c) stale `live = function() end`).
- Live bar probe `python3 /tmp/opencode/plan-m/measure_bar.py` against `/tmp/opencode/plan-m/worker/atlas-kernel`: exit 0.
- 7 x new `done_cmd` of `LUAU-BAR-1213/units.json` at `9c43e05c0b` under `waitload5.sh`: exit 1 each (7/7 red for their own named cause).
- `sh -n` on all 7 `done_cmd`s and all 41 `accept_cmds` lines: exit 0.
- Schema validation of `LUAU-BAR-1213/units.json` (JSON parse, 7 objects, exact 24 keys in model order, every `id` <= 60 chars, zero occurrences of the banned word, no `| tail`, no pinned totals): exit 0.
- Workspace cleanliness `git status --short` in `/workspaces/.work/ergo/plan-m`: exit 0 (empty; HEAD `9c43e05c0b68481766c3245670f4c9dbcae7a809`).
