# Planner I — Milestone R1: The Native Compiler Lowers Everything

Base commit: `bd51a4b56048e4c6c5e384191411713e5f3e8f47` (lane `/workspaces/.work/ergo/gap506`).
Pre-measured inputs: `/tmp/opencode/gap506/gap.log` (`loaded: packages 115 functions 15000 lowered 14630 refused 370`, `Wide lowering refusals (336)`, `Wide emission refusals (6)`, `Wide uninstantiated generics (91)`, `UNSOUND (6)`), `/tmp/opencode/gap506/self.log`, and `/tmp/nb2agree-g505/outcomes.txt` (`agree 748 refused 11 disagree 0 of 775`).

## Units in Order (30 units, one line each)

1. `NB2-CONSTRAINT-MEMBER-CALL-ON-GENERIC-NAMED-TYPE-LOWERS` — OPUS | base `bd51a4b560` | bump=true | 65m | frees 8: `compiler/nb2/fromcheck/selflaws.ergo` lowers constraint member calls whose concrete receiver is an instantiated generic named type (`cmp.Natural[int]`, `cmp.Reverse[int, cmp.Natural[int]]`)
2. `NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER` — OPUS | base `bd51a4b560` | bump=true | 110m | frees 6 (depends_on: NB2-QUEUE-PUSH-AND-POP-PARK-THE-FIBER): `compiler/nb2/fromcheck/caps.ergo` and `compiler/nativert` lower `testing.Script[S]` and its `testing.Op[A, F]` handle + `testing.Unanswered`
3. `NB2-BUILTIN-DECODE-WIRE-OMITTABLE-AND-NULLABLE-LOWER` — OPUS | base `bd51a4b560` | bump=true | 75m | frees 4: `compiler/nb2/fromcheck/codec.ergo` lowers `WireOmittable` fields/values and `WireNullable` values in builtin `decode`
4. `NB2-BUILTIN-CODEC-BY-NAME-WIRE-PAIR-LOWERS` — OPUS | base `bd51a4b560` | bump=true | 80m | frees 4: `compiler/nb2/fromcheck/codec.ergo` lowers by-name `Wire` / `Parse<Name>` pairs (`Raw`) in builtin `encode` and `decode`
5. `NB2-BUILTIN-EMBED-FILE-OF-A-TREE-LOWERS` — OPUS | base `bd51a4b560` | bump=true | 95m | frees 4: `compiler/check/load`, `compiler/nb2/fromcheck/builtins.ergo`, and `std/embed` lower `embed.File[embed.FS]` and `embed.NewEmpty`
6. `NB2-BUILTIN-ENCODE-MAP-SORTS-KEYS-AND-WRITES-ENTRIES` — OPUS | base `bd51a4b560` | bump=true | 80m | frees 3: `compiler/nb2/fromcheck/codec.ergo` lowers `Map[K, V]` in builtin `encode` by sorting wire key texts and writing `BeginObject`/`Key`/value/`EndObject`
7. `NB2-DERIVED-FUNC-PROVIDER-FIELD-TYPES-AND-LOWERS` — OPUS | base `bd51a4b560` | bump=true | 90m | frees 2: `compiler/check/expr` types standalone derived-provider operation fields (`p.Do`) and `compiler/nb2/fromcheck/caps.ergo` lowers `FuncProvider[S]`
8. `CHECK-ELIDED-ROW-TYPE-ARGUMENT-BINDS-IN-GENERIC-CALL` — OPUS | base `bd51a4b560` | bump=true | 85m | frees 2: `compiler/check/types/kinds.ergo` and `compiler/check/infer/unify.ergo` infer row parameters passed to generic operation types whose claimant elided the empty row
9. `NB2-QUEUE-OF-CLOSER-RELEASES-REJECTED-AND-DRAINED` — OPUS | base `bd51a4b560` | bump=true | 85m | frees 2: `compiler/nb2/fromcheck/handles.ergo` and `control.ergo` run `Close` on `Closer` values rejected by `Push`/`Offer`/`Slide` or left in a queue at scope exit
10. `NB2-EXTERN-ERGO-ROW-FORWARDS-CALLER-CAPABILITY-ROW` — DEEPSEEK | base `bd51a4b560` | bump=true | 65m | frees 2: `compiler/nb2/fromcheck/externs.ergo` forwards the extern wrapper's bound capability/row parameters to its `native.externs` Ergo row function
11. `NB2-ASSERT-LITERAL-TEXT-WRITES-UNIONS-AND-NESTED-SLICES` — DEEPSEEK | base `bd51a4b560` | bump=true | 65m | frees 2: `compiler/nb2/fromcheck/control.ergo` writes `assert` operand literal text for unions (`Cause`) and nested slices (`[][]bool`)
12. `CHECK-TUPLE-RESULT-FUNC-LITERAL-BINDS-GENERIC-TYPE-PARAM` — OPUS | base `bd51a4b560` | bump=true | 55m | frees 1: `compiler/check/infer/unify.ergo:nifySig` binds a single result type parameter `U` when unified against a tuple result `(A, B)`
13. `CHECK-WIRED-OF-GENERIC-INSTANCE-ADMITS-FUNCTION-DECL` — OPUS | base `bd51a4b560` | bump=true | 70m | frees 1: `compiler/check/types/resolve.ergo` admits `wired[option.Option[T]]` in `wireReach` and `rowElems` so `codec.many` is loaded and resolved
14. `NB2-CAPABILITY-PROVIDER-ALREADY-AT-INTERFACE-TYPE-LOWERS` — DEEPSEEK | base `bd51a4b560` | bump=true | 50m | frees 1: `compiler/nb2/fromcheck/caps.ergo` passes a capability provider expression unchanged when its MIR type is already the target capability interface
15. `NB2-TEST-HARNESS-CAPABILITY-BINDS-AND-RUNS` — OPUS | base `bd51a4b560` | bump=true | 90m | frees 1: `compiler/nb2/fromcheck` and `compiler/nb2/laws/asserts.ergo` bind and run a parameterless `test`'s harnessed capability (`gen.Draws` via `gen.Property`)
16. `NB2-CATCH-MATCHES-FAILURE-TYPES-BY-PACKAGE-QUALIFIED-KEY` — DEEPSEEK | base `bd51a4b560` | bump=true | 60m | frees 1: `compiler/nb2/fromcheck/failures.ergo` matches `catch` arms by package-qualified MIR type key instead of bare `.Name`
17. `NB2-BUILD-CLOSURE-OMITS-PRELUDE-ALIAS-FUNCTIONS` — DEEPSEEK | base `bd51a4b560` | bump=true | 50m | frees 3: `compiler/nb2/backend/closure.ergo` skips `// ergo:alias` prelude-forwarding functions just as `score.ergo` does
18. `NB2-SELF-SCORE-NATIVE-BODIES-WALKS-ERGO-EXTERN-TYPE-METHODS` — DEEPSEEK | base `bd51a4b560` | bump=true | 60m | frees 6: Seed member methods of Ergo-bodied native.externs type rows in nativeBodies so sha256.* is sound and ergo-nb2 self exits 0
19. `NB2-EMIT-MAP-EQUALITY-COMPARES-LEN-KEYS-AND-VALUES` — OPUS | base `bd51a4b560` | bump=true | 75m | frees 4: Emit MIR KMap equality in ensureEqFn and emitAggregateEq over nativert map helpers
20. `NB2-EMIT-CLOSURE-ADAPTS-INFALLIBLE-AND-MULTI-SITE-FAILSETS` — OPUS | base `bd51a4b560` | bump=true | 80m | frees 2: Emit fallible closure values at their canonical FuncFails ABI and adapt infallible producers
21. `NB2-SCORE-EXCLUDES-INLINE-INTRINSICS-FROM-UNINSTANTIATED` — DEEPSEEK | base `bd51a4b560` | bump=true | 55m | frees 22: Exclude inline compiler intrinsics and compile-time WireForm markers from Wide uninstantiated generics
22. `NB2-SCORE-AND-LAWS-INSTANTIATE-GENERIC-TOP-LEVEL-LAWS` — OPUS | base `bd51a4b560` | bump=true | 85m | frees 8: Instantiate generic top-level law declarations at int in score and nb2 laws
23. `NB2-SCORE-INSTANTIATES-GENERIC-AND-EXTERN-MEMBER-LAW-CLAIMS` — OPUS | base `bd51a4b560` | bump=true | 95m | frees 18 (depends_on: NB2-BUILTIN-EMBED-FILE-OF-A-TREE-LOWERS): Instantiate member laws on slice/map function claims, generic containers, transitive role claims, and native-bodied extern types
24. `NB2-EMIT-DELETES-DEAD-UNCALLED-GENERIC-HELPERS` — MAC | base `bd51a4b560` | bump=true | 35m | frees 3: Delete dead uncalled generic functions EmitGlobalAddr, EmitRcOp, and callRt in compiler/nb2/emit
25. `STD-CORE-PACKAGES-HAVE-LAWS-FOR-UNINSTANTIATED-GENERICS` — MAC | base `bd51a4b560` | bump=true | 85m | frees 11: Write pure-Ergo bodies for strings.FieldsFunc/TrimFunc and add in-package laws for 11 core std generics
26. `STD-CONCURRENCY-AND-WIRE-GENERICS-HAVE-IN-PACKAGE-LAWS` — MAC | base `bd51a4b560` | bump=true | 85m | frees 9: Add drawn-input in-package laws in std/{task,trace,testing,rpc,http} instantiating 9 pure-Ergo generics
27. `NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE` — OPUS | base `bd51a4b560` | bump=true | 85m | frees 1: Model ergo_qended, virtual timelines, deadlines, and machine firing flags in compiler/nb2/interp
28. `NB2-INTERP-MODELS-HOST-RAND-AND-EXEC-RUN-ON-TAPE` — OPUS | base `bd51a4b560` | bump=true | 85m | frees 2: Model ergo_rand_u64, ergo_rand_bytes, ergo_exec_run, and ergo_exec_run_in on compiler/nb2/interp's host tape
29. `NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP` — OPUS | base `bd51a4b560` | bump=true | 95m | frees 4: Model host FS stat, confine, writes, clone, and bounded Mapped operations on compiler/nb2/interp's host tape
30. `NB2-INTERP-MODELS-HOST-FS-ENTRIES-LOCKS-OWNERSHIP-AND-ROOT` — OPUS | base `bd51a4b560` | bump=true | 95m | frees 4 (depends_on: NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP): Model host FS entries, dir pages, symlinks, ownership, file locks, and HostRoot handles in compiler/nb2/interp

## Why `/tmp/opencode/gap506/self.log` Exited 1 (`self exit 1`) Despite Linking (`111016448 bytes`)

In `compiler/cmd/ergo-nb2/main.ergo:383-386`, `runSelf` with `-by-cause` writes the linked self-built binary (`/tmp/opencode/gap506/ergo-nb2`, `111016448 bytes`) and then exits with `if backend.Unsound(build) { 1 } else { 0 }`. `backend.Unsound(build)` (`compiler/nb2/backend/tier.ergo:329`) is `true` solely because `build.Tier.Reach.Outside` is non-empty: it holds the 6 `sha256` functions (`sha256.compressBytes`, `sha256.compressStr`, `sha256.compressWords`, `sha256.digest`, `sha256.write`, `sha256.writeCount`) printed at `self.log` lines 651–658 (`UNSOUND: reached functions outside the build closure and the native-route bodies (6)`).

Root cause: `std/native.externs` binds `github.com/cevr/ergo/runtime/v1/digest.Hasher\tsha256\thasher`, where column 3 (`hasher`) is an Ergo-bodied `type` declaration implementing `Hasher`, not a `func`. `nativeNames` and `nativeBodies` (`compiler/nb2/backend/tier.ergo:1007-1056`) match `r.Package + "." + r.Function` (`"sha256.hasher"`) only against `decls` (function names), so `hasher`'s member methods (`sha256.write`, `sha256.digest`) and their 4 private callees are never seeded into `nativeBodies` and are misclassified as `Outside` (`UNSOUND`). Unit 18 (`NB2-SELF-SCORE-NATIVE-BODIES-WALKS-ERGO-EXTERN-TYPE-METHODS`) fixes `nativeBodies`, removing all 6 `UNSOUND` lines and making `ergo-nb2 self -by-cause` exit 0.

## Complete Accounting of `gap.log` (370 Refused), `self.log`, 6 Emission Refusals, 91 Uninstantiated Generics, and 11 Agreement Refusals

### 1. Lowering Refusals (`gap.log`: 370 functions; `self.log` build closure: 3 functions)
- **44 functions in Planner I (Units 1–16)**, ordered largest cause first:
  - Unit 1 (`NB2-CONSTRAINT-MEMBER-CALL-ON-GENERIC-NAMED-TYPE-LOWERS`): **8** (`cmp.Max`, `Min`, `Clamp`; `slices.Max`, `Min`, `IsSorted`, `Sort`, `BinarySearch` — `gap.log` lines 120–122, 124–128).
  - Unit 2 (`NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER`): **6** (`testing.Unanswered`, `NewScript`, `scriptNext`, `Steps`, `ScriptCallsInOrder`, `ScriptUnansweredIsTerminal` — `gap.log` lines 278, 282–286; `depends_on: ["NB2-QUEUE-PUSH-AND-POP-PARK-THE-FIBER"]`).
  - Unit 3 (`NB2-BUILTIN-DECODE-WIRE-OMITTABLE-AND-NULLABLE-LOWER`): **4** (`json.Decode`, `DecodeLimits`, `config.FromJSON`, `api.handleText` — `gap.log` lines 137–139, 142).
  - Unit 4 (`NB2-BUILTIN-CODEC-BY-NAME-WIRE-PAIR-LOWERS`): **4** (`json.EncodePretty`, `AppendLine`, `RawRoundTrips`, `RawRejectsInvalid` — `gap.log` lines 134, 136, 140–141).
  - Unit 5 (`NB2-BUILTIN-EMBED-FILE-OF-A-TREE-LOWERS`): **4** (`embed.NewEmpty`, `embed.FS` x3: `embed.EmptyHasNoFiles`, `compiler/nativert.PrebuiltLinuxAmd64`, `compiler/nativert.PrebuiltObjectsHaveELFMagic` — `gap.log` lines 32–33, 129–130).
  - Unit 6 (`NB2-BUILTIN-ENCODE-MAP-SORTS-KEYS-AND-WRITES-ENTRIES`): **3** (`json.Encode`, `EncodeLine`, `MapKeysAreSorted` — `gap.log` lines 132, 133, 135).
  - Unit 7 (`NB2-DERIVED-FUNC-PROVIDER-FIELD-TYPES-AND-LOWERS`): **2** (`testing.FuncProviderRunsItsOperations`, `FuncProviderUnsetPanicsNamingOperation` — `gap.log` lines 276–277).
  - Unit 8 (`CHECK-ELIDED-ROW-TYPE-ARGUMENT-BINDS-IN-GENERIC-CALL`): **2** (`testing.ExploreTransportsFindsFaultDifference`, `api.CounterHoldsAndPersists` — `gap.log` lines 281, 297).
  - Unit 9 (`NB2-QUEUE-OF-CLOSER-RELEASES-REJECTED-AND-DRAINED`): **2** (`queue.CloserQueueClosesRejectedAndRemaining`, `OpenCloserQueueClosesRemaining` — `gap.log` lines 266–267).
  - Unit 10 (`NB2-EXTERN-ERGO-ROW-FORWARDS-CALLER-CAPABILITY-ROW`): **2** (`rpc.exits`, `rpc.exitLines` — `gap.log` lines 293–294).
  - Unit 11 (`NB2-ASSERT-LITERAL-TEXT-WRITES-UNIONS-AND-NESTED-SLICES`): **2** (`compiler/cases.RuleIdsFollowFormat`, `compiler/nb2/emit.CfgPredsAndRpoAgreeWithEdges` — `gap.log` lines 31, 34).
  - Unit 12 (`CHECK-TUPLE-RESULT-FUNC-LITERAL-BINDS-GENERIC-TYPE-PARAM`): **1** (`compiler/nb2/fromcheck. dropUncalled` / `fromcheck` tuple-result generic inference — `gap.log` line 35).
  - Unit 13 (`CHECK-WIRED-OF-GENERIC-INSTANCE-ADMITS-FUNCTION-DECL`): **1** (`json.many` — `gap.log` line 143).
  - Unit 14 (`NB2-CAPABILITY-PROVIDER-ALREADY-AT-INTERFACE-TYPE-LOWERS`): **1** (`fs.CheckSymlinkLoops` — `gap.log` line 131).
  - Unit 15 (`NB2-TEST-HARNESS-CAPABILITY-BINDS-AND-RUNS`): **1** (`gen.PropertyShrinksToThreshold` — `gap.log` line 292).
  - Unit 16 (`NB2-CATCH-MATCHES-FAILURE-TYPES-BY-PACKAGE-QUALIFIED-KEY`): **1** (`config.LoadFromReadsJSONAndTOML` — `gap.log` line 352).
- **3 build-closure functions in `self.log` lines 31, 226–228, 315–317**:
  - Unit 17 (`NB2-BUILD-CLOSURE-OMITS-PRELUDE-ALIAS-FUNCTIONS`): **3** (`os.TestFolder`, `os.TestFolderHandle`, `time.NewLiveScheduler` — `closure: function not loaded`).
- **326 functions NOT written here (held by Planners H and J per brief)**:
  - **201** held by Planner H (`exec.Running` as a native handle: 197 `type: an extern go type (...exec.Running)` functions + 4 `ExecStart`/`ExecStartIn`/`ExecWaitFor`/`ExecReplay` externs).
  - **125** held by Planner J (`std` externs without a native row: 87 non-`embed` `type: an extern go type` functions across `exec.{memSessions,PTY,Pipe}`, `net.{Listener,FD,Conn,UnixConn,UnixListener}`, `http.{Exchange,BodyFile}`, `task.Alarm` + 38 missing `native.externs` function rows across `std/{exec,http,net,testing,profile,rpc,tasks,task}`).
  - Checksum: `44 + 201 + 125 = 370`.

### 2. Six `UNSOUND` Reaches & Six Wide Emission Refusals
- Unit 18 (`NB2-SELF-SCORE-NATIVE-BODIES-WALKS-ERGO-EXTERN-TYPE-METHODS`): **6** `UNSOUND` reaches (`sha256.{compressBytes,compressStr,compressWords,digest,write,writeCount}`).
- Unit 19 (`NB2-EMIT-MAP-EQUALITY-COMPARES-LEN-KEYS-AND-VALUES`): **4** Wide emission refusals (`eq: equality on Map (kind N)`).
- Unit 20 (`NB2-EMIT-CLOSURE-ADAPTS-INFALLIBLE-AND-MULTI-SITE-FAILSETS`): **2** Wide emission refusals (`closure: function failset differs from the value's type`).

### 3. All 91 Wide Uninstantiated Generics by Cause
- **11** instantiated directly when Units 1, 2, 7, 8 fix their callers: `cmp.Compare` (1, Unit 1); `testing.newOp` (1, Unit 2); `testing.{Set,NewFuncOp,Call,Play}` (4, Unit 7); `testing.{CarryTransport,ExploreTransports,ExploreApi}`, `api.{Agrees,rpcText}` (5, Unit 8).
- **22** inline compiler intrinsics & compile-time `WireForm` markers that `fromcheck` lowers inline without queuing a `mir.Func` (`core`'s 18 slice/map intrinsics, `maps.Hash`, `embed.File`, `json.WireForm` x2): Unit 21 (`NB2-SCORE-EXCLUDES-INLINE-INTRINSICS-FROM-UNINSTANTIATED`).
- **8** generic top-level `law` declarations skipped by `score.ergo:364` (`collections.{SliceMapFuses,SliceFoldOfMap}`, `slices.{TransformFuses,TransformThenFilter,FilterFuses,FilterThenTransform}`) plus `slices.{TransformFilter,FilterTransform}` called only from those laws: Unit 22 (`NB2-SCORE-AND-LAWS-INSTANTIATE-GENERIC-TOP-LEVEL-LAWS`).
- **18** member laws on built-in `[]T`/`Map[K,V]` claimants (`core`, 11), generic container claimants (`collections`, 4), transitive embedded role claims (`time.AdvanceMovesRead`, 1), and Ergo-bodied extern types (`rand.IntNInRange`, `embed.ReadIsRepeatable`, 2): Unit 23 (`NB2-SCORE-INSTANTIATES-GENERIC-AND-EXTERN-MEMBER-LAW-CLAIMS`).
- **3** dead zero-caller generic functions in `compiler/nb2/emit` (`EmitGlobalAddr`, `EmitRcOp`, `callRt`): Unit 24 (`NB2-EMIT-DELETES-DEAD-UNCALLED-GENERIC-HELPERS`).
- **20** pure-Ergo `std` library generics lacking an in-package Ergo `law` caller: **11** in Unit 25 (`STD-CORE-PACKAGES-HAVE-LAWS-FOR-UNINSTANTIATED-GENERICS`, including replacing `import go strings` in `strings.FieldsFunc` and `strings.TrimFunc` with pure-Ergo rune loops) + **9** in Unit 26 (`STD-CONCURRENCY-AND-WIRE-GENERICS-HAVE-IN-PACKAGE-LAWS`).
- **9** NOT written here because their callers are refused exclusively on Planner H's and Planner J's `std` extern handles and instantiate automatically once H and J land:
  - **2** waiting on Planner H (`exec.Running` in `compiler/objfmt/debug/exec_test.ergo:149`): `compiler/objfmt/debug.{reportRegsOf,framesReport}`.
  - **7** waiting on Planner J (`task.Alarm`, `http.Exchange`/`BodyFile`/`net.Listener`, `time.Sleep`): `task.StopAfter` (1), `http.{Serve,serve,IntoFile}` (3), `rpc.Serve` (1), `time.{Asleep,timeAsleep}` (2).
- Checksum: `11 + 22 + 8 + 18 + 3 + 20 + 9 = 91`.

### 4. All 11 Agreement Run Refusals (`agree 748 refused 11 disagree 0 of 775`)
All 11 programs already pass on `native` and `rcnative` and refuse solely in `compiler/nb2/interp`:
- Unit 27 (`NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE`): **1** (`timeoutscope`).
- Unit 28 (`NB2-INTERP-MODELS-HOST-RAND-AND-EXEC-RUN-ON-TAPE`): **2** (`randhost`, `execrun`).
- Unit 29 (`NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP`): **4** (`fswrites`, `fsedges`, `fsclone`, `mapbounded`).
- Unit 30 (`NB2-INTERP-MODELS-HOST-FS-ENTRIES-LOCKS-OWNERSHIP-AND-ROOT`): **4** (`fsentries`, `fslocks`, `fsownership`, `fsroot`; `depends_on` Unit 29).
- Checksum: `1 + 2 + 4 + 4 = 11`.

## What Was Not Written and Why

1. **`exec.Running` as a native handle (201 `gap.log` refusals + 2 uninstantiated generics in `compiler/objfmt/debug`)**: Explicitly excluded by brief (`NOT yours: exec.Running as a native handle`; held by Planner H Class 3 item 12).
2. **Fiber scheduler & blocking queue park/wake (`compiler/nativert` scheduler units)**: Explicitly excluded by brief (`NOT yours: tasks on fibers (compiler/nativert scheduler units)`; held by Planner F in `ROADMAP.md`, referenced via `depends_on: ["NB2-QUEUE-PUSH-AND-POP-PARK-THE-FIBER"]` on Unit 2).
3. **The allocator translation unit**: Explicitly excluded by brief (`NOT yours: the allocator`; held by Planner H Class 3 item 13).
4. **Non-`embed` `std` extern handles and missing `std/native.externs` rows (125 `gap.log` refusals + 7 uninstantiated generics in `task`, `http`, `rpc`, `time`)**: Explicitly excluded by brief (`NOT yours: std externs without a native row (planner J)`; held by Planner J item 3). Note: `embed.FS` / `embed.NewEmpty` (4 functions, compile-time `// ergo:builtin embedded` lowered by `compiler/nb2/fromcheck/builtins.ergo`) and `testing.Unanswered` (1 function, tightly coupled to `testing.Script[S]` derived provider lowering) ARE included in Units 5 and 2 so neither cause falls between slices; coordinate overlap on `std/embed` / `std/testing` if Planner J also touches them.
5. **Deleting Go files / stage0 removal**: Explicitly excluded by brief (`NOT yours: anything that deletes Go (planner K)`).
6. **Unreproduced causes**: **None** — every single refusal cause in `gap.log`, `self.log`, Wide emission refusals, Wide uninstantiated generics, `UNSOUND`, and the 11 `nb2agree` refusals was reproduced and traced to exact `file:line` root causes on `bd51a4b560`.
