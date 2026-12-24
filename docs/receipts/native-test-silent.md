# Receipt: the twelve silent packages under native test (SWEEP7 N9)

Measured 2026-12-24 at `30c71252d6` on the lane's Linux/amd64 box (8 cores, 14 GB memory scope, `-j 1 --fresh`). Every one of the twelve packages cut at 600 s in SWEEP7 that no other row names was run:

1. On the Go route (`bin/ergo test --fresh -j 1 <pkg>`) to list all declared obligations in order.
2. Whole-package on the self-hosted runner (`bin/ergo-self test --fresh -j 1 <pkg>`) under a 600 s bound with line-by-line elapsed timestamps, a fresh `ERGO_CACHE` per package (to detect `ergo-test-*` created by `testCmdPastTheBudget` when entering the compiled tier), and `timeout -s QUIT` (dumping the active Go goroutine stack of `bin/ergo-self` at the 600 s cut).
3. One obligation at a time (`bin/ergo-self test --fresh -j 1 -k '^<LAW>$' <pkg>`) under a 600 s bound (and cumulative prefix `-k` runs for the cumulative-cost packages `std/exec` and `modules/git/revisions`) to measure each stopping law's own time or bound and confirm its tier.

All twelve packages still hit the 600 s cut as whole packages at `30c71252d6`.

## Summary (PACKAGE: LAW, TIME, TIER)

compiler/nativert: FreestandingScriptOpsHoldReleaseAndReport, 200 s, interpreter
compiler/nb2/cmd/nb2rccost: UnwindZeroHotPathOverhead, over 600 s, compiled
modules/atlas/api/apicli: ArgsRoundTrip, over 600 s, interpreter
modules/atlas/api/apimcp: Agrees, over 600 s, compiled
modules/atlas/experiment: ExperimentStep.NoKeepUnderTheBarWithoutConfirm, over 600 s, evaluator
modules/board/models/subscriptions: Design.NoLeak, 303 s, evaluator
modules/cells/host: MultilineReturnInsertsALine, over 600 s, interpreter
modules/git/revisions: os.Process.GetenvIsStable, 56 s, interpreter
modules/orchestrate/orchestrate/orchestraterpc: Agrees, over 600 s, interpreter
std/exec: Runner.EnvIsExact, 103 s, interpreter
std/http: nativeDeliverCheck.SendIntoDeliversTheBodyInOrderAsGo, over 600 s, interpreter
std/net: confineUnixCase.ConfineUnixAgreesWithGo, over 600 s, interpreter

## Shared shapes for follow-up rows

### 1. Uncached `load.TypeAt` re-typechecking in `nb2/laws` (4 packages)

`compiler/nb2/laws/laws.ergo` calls `load.TypeAt(loaded.Program, depIdx)` inside `buildParamRef` (`laws.ergo:517`) on every cross-package record/union recursion without caching, and `collectCandidates` (`laws.ergo:1345,1356`) runs `selectLaws` across every law in the package before `-k` filtering — and runs it a second time when `JudgeNative` enters the `compiled` tier. `compiler/nb2/fromcheck/types.ergo:1191` likewise calls `load.TypeAt` uncached during lowering.

- **`modules/orchestrate/orchestrate/orchestraterpc`** (Go route: exit 0, 1 ok, 41 s). Sole law `Agrees(r Request, g orchestrateapi.Given)`. Whole-package cut at 600 s with 0 ok in `interpreter` (`test_cmd.ergo:793 -> runner.ergo:426 JudgeOnHost -> laws.ergo:2698 RunLoadedInterp -> laws.ergo:1356 collectCandidates -> laws.ergo:655 selectLaws -> laws.ergo:517 buildParamRef -> check/load/program.ergo:562`). No `ergo-test-*` directory created.
- **`modules/atlas/api/apicli`** (Go route: exit 0, 6 ok, 165 s). Whole-package cut at 600 s with 0 ok in `interpreter` at the same `selectLaws -> buildParamRef -> load.TypeAt` stack (recursion depth 5 walking `ArgsRoundTrip`'s 51-field `Flags` struct and cross-package `ergoapi.Flag` / `option.Option[flag.ShortName]`). Alone with `-k '^ArgsRoundTrip$'`: cut at 600 s in `interpreter` at the same `laws.ergo:517` frame.
- **`modules/atlas/api/apimcp`** (Go route: exit 0, 3 ok, 157 s). Whole-package: `ArgumentsRoundTrip` and `ArgumentsFitTheSchema` finish in `interpreter` at +435 s; `Agrees` is handed on to `compiled` (`ergo-test-1` created) and cut at 600 s inside `test_cmd.ergo:823 -> runner.ergo:651 JudgeNative -> laws.ergo:2642 RunLoaded -> collectCandidates -> selectLaws -> buildParamRef:517 -> check/load/program.ergo:562`. Alone with `-k '^Agrees$'`: cut at 600 s with `ergo-test-1` created, at the same `compiled` `JudgeNative -> buildParamRef:517` stack.
- **`compiler/nb2/cmd/nb2rccost`** (Go route: exit 0, 11 ok, 118 s). Whole-package: 8 top-level laws finish in `evaluator` at +368 s and 2 `fs.Files` member laws finish in `interpreter` at +512 s; the sole remaining law `UnwindZeroHotPathOverhead` is handed on to `compiled` (`ergo-test-1` created) and cut at 600 s in `JudgeNative -> laws.ergo:2658 -> fromcheck/types.ergo:1191 -> check/load/program.ergo:562`. Alone with `-k '^UnwindZeroHotPathOverhead$'`: cut at 601 s with `ergo-test-1` created, in `JudgeNative -> laws.ergo:2642 -> laws.ergo:1345 -> check/load/program.ergo:562`.

### 2. Large-graph machine laws in `evaluator` (2 packages)

`compiler/testexec/machinelaws.ergo` explores the machine state graph from scratch per invariant law inside `compiler/eval`.

- **`modules/board/models/subscriptions`** (Go route: exit 0, 15 ok, 11 s). Whole-package runs machine laws alphabetically in `evaluator`: `CommitBeforeSend.Breaks` (+20 s), `Design.AtLeastOnceAcrossARestart` (+21 s), `Design.CursorOnlyAdvances` (+344 s; 242,965 states, 3,158,545 edges, 323 s), `Design.EndDropsPendingBatch` (+344 s), then cut at 600 s (+256 s into the 5th sorted law, `Design.NoLeak`) in `testexec/machinelaws.ergo:1000 -> eval/vm.ergo:1107`. Alone with `-k '^Design\.NoLeak$'`: exit 0 in **303 s** (`ok law Design.NoLeak (proved: 242965 states, 3158545 edges, longest shortest run 33)`), tier `evaluator`. Four invariants each re-explore the same 242,965-state graph independently (~303–323 s each).
- **`modules/atlas/experiment`** (Go route: exit 0, 35 ok, 98 s). Whole-package decides 7 top-level laws (+85 s) and 5 short machine laws (+91–92 s: through `ExperimentStep.ALaterSegmentKeeps`) in `evaluator`, then cuts at 601 s (+509 s into the 6th sorted machine law, `ExperimentStep.NoKeepUnderTheBarWithoutConfirm`) in `testexec/machinelaws.ergo:1000 -> std/explore/search.ergo:363 -> machinelaws.ergo:950`. Alone with `-k '^ExperimentStep\.NoKeepUnderTheBarWithoutConfirm$'`: cut at 600 s in `evaluator` at the same `machinelaws.ergo:1000` frame.

### 3. Single law exceeding 600 s in `interpreter` (3 packages)

- **`std/http`** (Go route: exit 0, 81 ok, 8 s). Whole-package decides 41 obligations in `evaluator` by +18 s, then cuts at 600 s in `interpreter` (`JudgeOnHost -> RunLoadedInterp -> judgeCached -> judgeInterp -> nb2/interp/host.ergo:524 -> cmd/ergo/test_cmd.ergo:289 -> host.ergo:529`, nested `driveHost` inside `ergo_root_open`) on `nativeDeliverCheck.SendIntoDeliversTheBodyInOrderAsGo[under nativeDeliverOnCheck]`. Alone with `-k '^nativeDeliverCheck\.SendIntoDeliversTheBodyInOrderAsGo$'`: cut at 600 s in `interpreter` at the identical recursive `host.ergo:524/529` stack.
- **`std/net`** (Go route: exit 0, 23 ok, 3 s). Whole-package decides 3 laws in `evaluator` by +5 s, then cuts at 600 s in `interpreter` (`JudgeOnHost -> RunLoadedInterp -> judgeCached -> judgeInterp -> nb2/interp/host.ergo:510`) on `confineUnixCase.ConfineUnixAgreesWithGo[under confineUnixOnCase]`. Alone with `-k '^confineUnixCase\.ConfineUnixAgreesWithGo$'`: cut at 600 s in `interpreter` at the identical `host.ergo:510` stack.
- **`modules/cells/host`** (Go route: exit 0, 22 ok, 42 s). Whole-package decides 3 laws in `evaluator` by +142 s (`EditOfIsTheTable`, `TabCyclesAll`, `CellsAreMonotone`), then cuts at 600 s in `interpreter` (`JudgeOnHost -> RunLoadedInterp -> judgeCached -> judgeInterp -> interp/fiber.ergo:288 -> interp/interp.ergo:907`) on `MultilineReturnInsertsALine`. Alone with `-k '^MultilineReturnInsertsALine$'`: cut at 601 s in `interpreter` at the identical `interp.ergo:907` stack. (Other same-length candidates finish inside the bound: `MouseDragScrollsVirtualRows` refused in 171 s, `HostFrameIsTheWholeDiff` refused in 265 s.)

### 4. Cumulative `interpreter` time across many host-exercising obligations (3 packages)

- **`compiler/nativert`** (Go route: exit 0, 70 ok, 217 s). Whole-package decides 3 obligations in `evaluator` by +99 s (`PrebuiltTablesAreBuiltByTheirPinnedCompiler`, `FreestandingFlagsForPinsSeedAndPrefixMap`, `ScopeTypesLayTheABIsScope`), then runs the remaining 21 plain tests sequentially in `interpreter` (`JudgeOnHost -> runner.ergo:459 -> asserts.ergo:355 RunAsserts -> asserts.ergo:136 runOneAssert -> interp/host.ergo:510`), reaching `FreestandingScriptOpsHoldReleaseAndReport` at 600 s. Alone with `-k '^FreestandingScriptOpsHoldReleaseAndReport$'`: exit 0 in **200 s** in `interpreter`.
- **`std/exec`** (Go route in box: exit 1, 121 ok, 2 fail [`StartWithPTYEchoesAsGo`, `runRecordedHeld.SpawnAgreesWithRecordedGo`], 32 s; Go verdict on hel not re-run here). Whole-package decides 12 laws in `evaluator` by +13 s, then runs 111 undecided obligations sequentially in `interpreter` (`JudgeOnHost -> RunLoadedInterp -> judgeInterp -> interp/host.ergo:510`). Cumulative prefix timings in `interpreter`: 21 undecided top-level laws 108 s (16 ok, 5 refused); through `confinedHeld`/`execHostStarts`/`hostrunBodies` 299 s (29 ok, 6 refused); through `Runner.StartAgreesWithRun` 429 s (35 ok, 6 refused); through `Runner.StartMergedInterleavesRun` and `Runner.ShellRunsAsWritten` 546 s (47 ok, 6 refused); adding `Runner.NotFoundNamesTheProgram` and `Runner.EnvIsExact` cuts at 601 s inside `Runner.EnvIsExact` (`under onTestHost` in the prefix run; `under onTestHostWithPath` / `onObservedTestHost` at the whole-package 600 s cut). Alone with `-k '^Runner\.EnvIsExact$'`: exit 0 in **103 s** (6 instances, all ok) in `interpreter`.
- **`modules/git/revisions`** (Go route: exit 0, 77 ok, 14 s). Whole-package decides 0 obligations in `evaluator`, runs 2 plain tests in `RunAsserts` (refused on step budget: 45 s and 39 s alone), then runs 75 member laws in `interpreter` (`RunLoadedInterp`). At the 600 s cut it is inside `laws.ergo:2440` (`lawsPatternWhere(loaded.Program, ...)`, which passes `loaded.Program` by value and clones the entire checked program on every member law before returning `option.None` when `cand.fnIdx != whereLawFn`) on `os.Process.GetenvIsStable[under onOracleSha256]`. Cumulative prefix timings in `interpreter`: 2 tests + `exec.Runner.(StartAgrees..LookupUsesChildPath)` 391 s; through `fs.Files.*` 527 s; through `fs.Writes.MkdirThenExists` 537 s; through all `fs.Writes.*` 564 s (45 ok, 2 refused); adding `os.Process.GetenvIsStable` cuts at 600 s inside `os.Process.GetenvIsStable`. Alone with `-k '^os\.Process\.GetenvIsStable$'`: exit 0 in **56 s** (3 instances, all ok) in `interpreter`.
