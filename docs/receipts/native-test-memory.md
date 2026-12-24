# Native test memory holders (four OOM packages)

Measured on 2026-12-24 at commit `af9169ed74f5b735747fc2cbab117788225befa7` (which includes `fb70358950`, `NB2-INTERP-AN-ELEMENT-SET-DOES-NOT-COPY-THE-WHOLE-SLICE-AT-EVERY-SET` / commit `66193bf9a7`), on Linux x86_64 (`6.18.60-instabox`, 16 GB RAM, `GOMAXPROCS=6`, `MemoryMax=12G`, `MemorySwapMax=0`).

## Summary

Each line names the law that fills the 12 GB scope under `bin/ergo-self test --fresh -j 1 -k '^<LAW>$'`, its peak RSS (MiB), and the allocation site holding the live heap:

examples/station-stats/weather: ParallelSummarizeMatchesSequentialWorkers, 11802 MB, compiler/nb2/interp/interp.ergo:960 (interpMaterialize -> Machine.cells) + compiler/nb2/interp/interp.ergo:203 (interpNewSliceVer -> Machine.slices)
modules/cells/faketerm: TerminalPeer.SyncFrameUpdatesAtomically, 11821 MB, compiler/nb2/interp/interp.ergo:193 (interpNewSliceBuf / interpSliceBufPush:180 -> Machine.slices)
modules/atlas/direct: TheSpillHoldsEveryByteTheToolProduced, 11819 MB, compiler/nb2/interp/interp.ergo:180 (interpSliceBufPush via interpBytesAppendStr:787 -> Machine.slices)
modules/atlas/api/apiapi: ClientIsCall, 11800 MB, compiler/nb2/interp/interp.ergo:2296 (enter via OBranch:1633 deep-cloning 51x51x51 OClosure Client V trees in ls)

All four headline laws climbed monotonically into the 12 GB scope inside `bin/ergo-self` itself (0 MB in child processes) and were stopped by an 11,800 MB `SIGQUIT` safety tripwire inside the 12 GB scope so the supervisor stayed alive and captured goroutine stacks; running `ParallelSummarizeMatchesSequentialWorkers` without the tripwire hit the full 12,288 MB `MemoryMax=12G` cgroup kill (`Terminated`, exit 143).

## Method

1. **Per-law sweep (unmodified `bin/ergo-self`)**: Every obligation of each package was listed with `bin/ergo-self test --run __list_all__ <pkg>` (49 obligations total across the four packages) and run individually via `/usr/bin/time -v bin/ergo-self test --fresh -j 1 -k '^<escaped-law>$' <pkg>` inside a 12 GB cgroup scope (`MemoryMax=12G`, `MemorySwapMax=0`, `GOMAXPROCS=6`, `GOTRACEBACK=all`), never running a whole package at once. Peak RSS was taken as `max(/usr/bin/time Maximum resident set size, /proc/<pid>/status VmHWM, process-tree sum VmRSS)` in MiB (`kB / 1024`). A process crossing 11,800 MB RSS received `SIGQUIT` to dump Go stacks cleanly before the scope's 12,288 MB OOM policy killed the runner.
2. **Exact live-heap attribution (`go tool pprof -inuse_space`)**: To distinguish the retained live-heap holder from transient allocation traffic, `bin/ergo build -go-text` emitted the exact Go text of `compiler/cmd/ergo` into a scratch directory outside the repository, added a `runtime/pprof` heap-dump hook (`SIGUSR1` at 9,500 MB RSS plus snapshots every 512 MB of `HeapInuse`, including a 2 GB baseline for `pprof -base`), and profiled each headline law (plus high-RSS runner-ups) with `go tool pprof -top -lines -inuse_space`, `-top -cum -inuse_space`, and `-base heap-2g.pprof`. Unmodified `bin/ergo-self` `SIGQUIT` stacks matched the `pprof` frames directly.

## Distinct root holders (candidate follow-up rows)

Even after `66193bf9a7` (versioned `OSetIndex` slices), all four packages still OOM inside `compiler/nb2/interp`, driven by four distinct retention mechanisms:

1. **Append-only `Machine.slices` / `Machine.sliceVers` / `Machine.cells` never reclaimed across cases or completed tasks**: `compiler/nb2/laws/laws.ergo:1939` reuses `mPre` and `mSsa` across all 100 cases of a law, and `runInterpCase` (`laws.ergo:1464`) / `lawsHostCase` (`laws.ergo:1483`) never clear `m.slices`, `m.sliceVers`, or `m.cells`; nor are dead slice buffers or finished task cells reclaimed within a run. This drives `faketerm` (`interpNewSliceBuf`), `direct` (`interpSliceBufPush`), and half of `weather` (`interpNewSliceVer`).
2. **Double-retained 32,768-element `Slot` tables across worker fiber returns (`weather`)**: In `weather/table.ergo:40`, every `Scan` allocates `Slots = 32768`. On the first `OSetIndex`, `interpSliceSet` -> `interpNewSliceVer` (`compiler/nb2/interp/interp.ergo:203`) appends a 32,768-element `[]V` into `Machine.slices` (40.8% of live heap). When each worker fiber returns `Counted{Slots, Used}` at `hostDepth == 0`, `ORet` (`interp.ergo:1649`) -> `interpFinishResult` (`interp.ergo:1022`) -> `interpMaterialize` (`interp.ergo:960-962`) deep-clones all 32,768 `Slot` records into a second live `sharedV` (42.5% of live heap), which `extStep` (`compiler/nb2/interp/fiber.ergo:469`) stores in `Machine.cells` via `tasksNewTaskCellPlain` (`compiler/nb2/interp/tasks.ergo:217-219`). Both copies stay live forever, which also raised `OpenReadingsFaultsPropagate` from 6,129 MB before `66193bf9a7` to 11,525 MB after it.
3. **Byte slices stored as boxed `[]interp.V` in `Machine.slices` (`direct`)**: `interpBytesAppendStr` (`compiler/nb2/interp/interp.ergo:787`) pushes each byte of a `strings.Builder` into `Machine.slices[id]` via `interpSliceBufPush` (`interp.ergo:180`) as a full `interp.V` struct plus a cloned `Box` map (`ergo__CloneV` -> `maps.clone`). A single 1 MiB string (`tools.MaxToolResultBytes() = 1048576`) expands to >100 MB in `Machine.slices` and accumulates across cases.
4. **Unshared `OClosure` capture trees deep-cloned on SSA `enter` edges (`apiapi`)**: `OClosure` (`compiler/nb2/interp/poly.ergo:24-31`) copies captured `V`s inline into `Xs`. In `ClientIsCall`, `scripted(g, sent)` builds a 51-closure `Client` capturing 51-field `Given.Values`, and `NewClient(inner)` builds a second 51-closure `Client` capturing `inner` (52-slot `api.Api` interface) — a `51 x 51 x 51` deep value tree (~120+ MB per `Client` value). When `mSsa` (`f.SSA == true`) executes `Call(r)`'s 51-arm match chain on case 1, each `OBranch` calls `enter` (`compiler/nb2/interp/interp.ergo:1633` -> `2296`), deep-cloning live block arguments (`ergo__CloneV` -> `ergo__CloneSlice_322` + `maps.clone`) into distinct SSA local slots in `ls` that stay live until the frame returns (3.24 GB live in `enter`, exploding from 1.4 GB to 9.9 GB RSS in 15 s).

## Per-package measurements

### 1. `examples/station-stats/weather` (10 obligations)

| Law | Exit | Time (s) | Peak RSS (MB) | Verdict / notes |
| --- | ---: | ---: | ---: | --- |
| `ParallelSummarizeMatchesSequentialWorkers` | 137 (cut) | 46.60 | 11802 | Soft-cut at 11,800 MB inside 12G scope (uncapped 12G run: OOM kill, exit 143 at 12,288 MB) |
| `OpenReadingsFaultsPropagate` | 0 | 48.80 | 11525 | `ok` (proved: 1 case); same two holders as `ParallelSummarize` |
| `Readings.Repeatable` | 0 | 25.76 | 1197 | `ok` (100 cases) |
| `MeanIsHalfUp` | 0 | 22.81 | 1064 | `ok` (100 cases, evaluated) |
| `EmptyIsIdentity` | 0 | 23.17 | 1025 | `ok` (100 cases, evaluated) |
| `MergeCommutative` | 0 | 23.27 | 1014 | `ok` (100 cases, evaluated) |
| `MergeAssociative` | 0 | 23.11 | 1012 | `ok` (100 cases, evaluated) |
| `AddIsMergeOfOne` | 0 | 23.54 | 993 | `ok` (100 cases, evaluated) |
| `SummarizeMatchesReference` | 2 | 32.82 | 983 | `REFUSED`: step budget spent; native child (32 MB): `fatal error: nbN: cannot map a task's stack` (no `ulimit -v`) |
| `TenthsSometimesFormatsNegative` | 0 | 21.31 | 922 | `ok` (1 case, evaluated) |

**Heap profile — `ParallelSummarizeMatchesSequentialWorkers`** (at 9,578 MB RSS, `HeapAlloc=8818 MB`, `HeapInuse=9258 MB`, `TotalAlloc=96137 MB`, `NumGC=520`, 77.98M live objects; post-GC `pprof inuse_space` = **3,850 MB**, growth from 2 GB = **2.74 GB**):

- Flat `inuse_space`: `ergo__CloneSlice_322` (`[]interp.V`, 1.96 GB / 52.2%) + `maps.clone` (`Map[int, interp.V]`, 1.28 GB / 34.0%) + `interpMaterialize` (`interp.ergo:960`, 0.10 GB / 2.7%).
- Cumulative `inuse_space` (`Machine.Run`, 3,466 MB / 90.0%; 98.7% of growth past 2 GB):
  - `compiler/nb2/interp/interp.ergo:960-962` (`interpMaterialize` <- `interpFinishResult:1022` <- `ORet:1649`): **1,637 MB (42.5% total; 47.0% of growth past 2 GB)** — materialized worker `Counted.Slots` stored in `Machine.cells` (`tasksNewTaskCellPlain`).
  - `compiler/nb2/interp/interp.ergo:203` (`interpNewSliceVer` <- `interpSliceSet:284` <- `OSetIndex:1585`): **1,571 MB (40.8% total; 43.8% of growth past 2 GB)** — versioned 32,768-element `slots` buffers retained in `Machine.slices`.
- Runner-up `OpenReadingsFaultsPropagate` (at 9,666 MB RSS, 4.38 GB post-GC live heap) shows the exact same split: `interpMaterialize` 45.5% + `interpNewSliceVer` 44.5% (90.0% combined).

### 2. `modules/cells/faketerm` (3 obligations)

| Law | Exit | Time (s) | Peak RSS (MB) | Verdict / notes |
| --- | ---: | ---: | ---: | --- |
| `TerminalPeer.SyncFrameUpdatesAtomically` | 137 (cut) | 96.99 | 11821 | Soft-cut at 11,800 MB inside 12G scope (`self=11819 MB`, `child=0`) |
| `TerminalPeer.ResizeCoalescesToLatestSize` | 2 | 58.44 | 7959 | `REFUSED`: step budget spent; native child (148 MB): `fatal error: runtime: out of memory` |
| `TerminalPeer.MouseAndKittyKeysRoundTrip` | 1 | 13.80 | 1389 | `FAIL` (`k=Escape{}`, `MouseWheelDown`, `Meta: true`) |

**Heap profile — `TerminalPeer.SyncFrameUpdatesAtomically`** (at 9,501 MB RSS, `HeapAlloc=8852 MB`, `HeapInuse=9198 MB`, `TotalAlloc=127083 MB`, `NumGC=451`, 75.06M live objects; post-GC `pprof inuse_space` = **4,598 MB**):

- Flat `inuse_space`: `ergo__CloneSlice_322` (2,243 MB / 48.8%) + `maps.clone` (1,683 MB / 36.6%) + `interpSliceBufPush` (`interp.ergo:180`, 289 MB / 6.3%).
- Cumulative `inuse_space` (`Machine.Call`, 4,242 MB / 92.3%):
  - `compiler/nb2/interp/interp.ergo:1598` (`OAppend` -> `interpSliceAppend`): **3,831 MB (83.3% of total live heap)**, split into `interpNewSliceBuf` (`interp.ergo:193`, **2,559 MB / 55.7%**) and `interpSliceBufPush` (`interp.ergo:180`, **1,333 MB / 29.0%**), appending 80x24 `grid.Cell` slices from `faketerm/vt.ergo` (`vtClone` / `vtNewVisual`) into `Machine.slices`, which is never cleared between the 100 cases of `judgeInterp`.
- Runner-up `TerminalPeer.ResizeCoalescesToLatestSize` (at 7,909 MB RSS, 3.47 GB post-GC live heap before hitting the step budget) has the exact same holder: `OAppend` `interp.ergo:1598` holds **3.13 GB (90.2%)** via `interpNewSliceBuf` `interp.ergo:193` (60.8%) and `interpSliceAppend` `interp.ergo:754` (28.0%).

### 3. `modules/atlas/direct` (28 obligations)

| Law | Exit | Time (s) | Peak RSS (MB) | Verdict / notes |
| --- | ---: | ---: | ---: | --- |
| `TheSpillHoldsEveryByteTheToolProduced` | 137 (cut) | 86.40 | 11819 | Soft-cut at 11,800 MB inside 12G scope (`self=11811 MB`, `child=0`) |
| `SessionPrefixPolicy.SessionPrefixStaysFrozenAcrossTurnsAndSubagents` | 0 | 72.01 | 2901 | `ok` (proved: 1 case) |
| `ALoopsNextRequestCarriesTheReplysReasoning` | 0 | 97.74 | 2812 | `ok` (100 cases) |
| `time.Clock.ElapsedIsNowSub` | 0 | 74.72 | 2596 | `ok` (100 cases) |
| `time.Clock.HostElapsedWallIsNowSub` | 0 | 64.33 | 2544 | `ok` (100 cases) |
| `time.Clock.NowNeverFalls` | 0 | 62.68 | 2539 | `ok` (100 cases) |
| Remaining 22 obligations (all pass) | 0 | 50.48–74.71 | 1243–1830 | All 22 `ok` (`ARunsLoopSpendsOneBudget` 1749 MB, `AKeptTurnKeepsOnlyTheReasoningACutLeavesValid` 1736 MB, `CompactionPreservesValidTranscriptLaw` 1625 MB, `DirectMutantChecksRefuteBugs` 1800 MB, `DirectParallelBatchBarrierAndCompactionLaw` 1821 MB, `DirectRetryAndNoRetryAfterDeltaLaw` 1733 MB, `DirectSubagentAndDriverGateLaw` 1782 MB, `ReasoningCountsTowardTheCompactionBudget` 1394 MB, `TheSpillBudgetBoundsARun` 1765 MB, `TheSpillHoldsTheWholeResult` 1641 MB, 9 `DirectLoopModel.*` 1359–1830 MB, 3 `LoopCoordinationModel.*` 1243–1530 MB) |

**Heap profile — `TheSpillHoldsEveryByteTheToolProduced`** (at 9,533 MB RSS, `HeapAlloc=7764 MB`, `HeapInuse=7890 MB`, `TotalAlloc=230486 MB`, `NumGC=682`, 52.57M live objects; post-GC `pprof inuse_space` = **4,933 MB**, growth from 2 GB = **3.73 GB**):

- Flat `inuse_space`: `interpSliceBufPush` (`compiler/nb2/interp/interp.ergo:180`, **2,551 MB / 51.7%**) + `maps.clone` (1,564 MB / 31.7%).
- Cumulative `inuse_space`: one single call chain — `callFrameOwned` (`interp.ergo:1687`) -> `stepSeq` `OBytesAppendStr` (`compiler/nb2/interp/seq.ergo:187`) -> `interpBytesAppendStr` (`interp.ergo:787`) -> `interpSliceBufPush` (`interp.ergo:180`) — holds **4,107 MB (83.3% of total live heap; 3.51 GB / 94.2% of growth past 2 GB)**.
- `spill.ergo:186` constructs `toolBytes(n)` up to `tools.MaxToolResultBytes() + 1 = 1048577` bytes via `strings.Builder`; `interpBytesAppendStr` pushes each byte as a boxed `interp.V` (with a cloned `Box` map) into `Machine.slices[id]`, which is never reclaimed across cases.

### 4. `modules/atlas/api/apiapi` (8 obligations)

| Law | Exit | Time (s) | Peak RSS (MB) | Verdict / notes |
| --- | ---: | ---: | ---: | --- |
| `ClientIsCall` | 137 (cut) | 592.81 | 11800 | Soft-cut at 11,800 MB inside 12G scope (`self=11799 MB`, `child=0`) |
| `api.Api.ApiUnitSteerOutcomes` | 0 | 587.83 | 4574 | `PASS (0 tests)` (no provider runs member law; check + eval compile only) |
| `api.Api.ApiHoldIsTheOwners` | 0 | 569.40 | 4570 | `PASS (0 tests)` |
| `api.Api.ApiSubagentTreeHandlesAndQuestions` | 0 | 539.44 | 4483 | `PASS (0 tests)` |
| `api.Api.ApiThreadTurnQueueAndTokenLifecycle` | 0 | 592.06 | 4412 | `PASS (0 tests)` |
| `ReplyFitsItsSchema` | 0 | 583.28 | 2696 | `ok` (100 cases) |
| `CallIsTheOperation` | 0 | 569.32 | 2577 | `ok` (100 cases) |
| `api.Api.ApiPoolKernelLeaseHostAndWellness` | 124 (timeout) | 602.03 | 2181 | Still in `check/expr/typer.ergo:2801` at 600 s timeout (same providerless member law as the other four `api.Api.*` rows) |

**Heap profile — `ClientIsCall`** (at 9,935 MB RSS, `HeapAlloc=8355 MB`, `HeapInuse=8697 MB`, `TotalAlloc=1625854 MB`, `NumGC=3886`, 76.28M live objects; post-GC `pprof inuse_space` = **5,062 MB**, growth from 2 GB = **4.95 GB**):

- For the first 644 s (type-checking and evaluator compile of 6,500-line `api.ergo`), RSS stays in 1.2–2.8 GB (`CallIsTheOperation` and `ReplyFitsItsSchema` finish at 2,577–2,696 MB). Once `ClientIsCall` enters `nb2/interp` at 644 s, `mPre` completes case 1 and `mSsa` (`f.SSA == true`) climbs from 1.9 GB to 9.9 GB RSS (80.9M live objects) in 15 seconds.
- Flat `inuse_space`: `ergo__CloneSlice_322` (`[]interp.V`, **2,449 MB / 48.4%**) + `maps.clone` (`Map[int, interp.V]`, **1,476 MB / 29.2%**) = **3,924 MB (77.5%)** inside `ergo__CloneV`. (The remaining ~907 MB / 17.9% is the checked `apiapi` program in `CloneProgram` / `ClonePkg`.)
- Cumulative `inuse_space` (`Machine.Run`, 3,912 MB / 77.3%):
  - `compiler/nb2/interp/interp.ergo:2296` (`enter`, called from `OBranch` at `interp.ergo:1633`): **3,243 MB (64.1% of total live heap)**, with additional `ergo__CloneV` retention at `callFrameOwned` `ORet` (`interp.ergo:1649`), `OMove` (`interp.ergo:1338`), `ls[ins.D] = got.V` (`interp.ergo:1285`), and `polyStep` (`interp.ergo:1725`).
- Goroutine stacks at peak confirm the nested slice lengths inside `ergo__CloneSlice_322`: `0x33` (51 closures of outer `Client` from `NewClient`) -> `0x1` (capture `inner`) -> `0x34` (52-slot `api.Api` interface) -> `0x33` (51 closures of inner `Client` from `scripted`) -> `0x2` (captures `g, sent`) -> `0x3` (`Given`) -> `0x33` (51 fields of `Given.Values`). Because `OClosure` (`compiler/nb2/interp/poly.ergo:24-31`) stores captures by deep value copy rather than sharing, one `outer` value is a ~120+ MB tree; every SSA `OBranch` -> `enter` deep-clones live locals into new SSA slots of `ls` while prior slots remain live for the frame's lifetime.
