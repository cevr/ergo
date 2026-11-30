# Native Observability: Tracing, Allocations, Debugging and Measurement for Agents

Status: **design** (NB-OBSERVABILITY round 1, 2026-11-29). Built (OBS-API, 2026-11-29): the surface below (`compiler/obs`'s `Observe` with `obsapi`, `obscli`, `obsmcp`; `compiler/obs/host` binds it for both routes, the Go `ergo` through `internal/linked/obs`), the store's `obs` class (`compiler/obs/file`, the kind `obs object` of `internal/store`), the segment codec and the views `host` and `summary`. Built (NB-PROFILER, 2026-11-29): `ergo record PATH` (a package or module the native route builds, or any executable, a Go-route binary included: its samples then resolve by its symbol table or a stripped Go binary's `.gopclntab`, with no definition ids, Ergo positions or regions), std `profile` (`runtime/v1/profile`, `compiler/nativert/ergo_profile.c`), the views `hotspots` and `regions` with their `a..b` diffs, and the export `pprof`; a native program's `profile.Region` waits on the native route lowering std calls. Every other view and command answers `NotRecorded` naming its unit. The units that build it are in [units.md](units.md#observability-units-2026-11-29); the prior art is in [PRIOR_ART.md](../../../PRIOR_ART.md#strobe-and-effects-tracing-2026-11-29); the terms (**Recording**, **Trace store**, **Store id**, **Replay log**, **Replay**, **Stop**, **Counted replay**, **Observability view**, **Experiment**, **Live read**) are defined in [GLOSSARY.md](../../../GLOSSARY.md#observability) and only there.

Owner, 2026-11-29: "also important is observability, right? being able to provide tracing, and kind of an understanding of allocations, everything that one would need a debugger to do, but in a kind of mcp or [CLI] driven way so that agents can introspect, benchmark, hill climb, do everything they can via our [CLI]. i could look at effects, tracing store, i know we've done it already. also look at this project by a man named hona … it's called strobe" ([decision](../../decisions.md#owner-direction-2026-11-29)).

The design answers one question for every capability: what the compiler and the runtime must emit, and what that costs when nobody observes. The rule is the owner's (q311, 2026-11-22: "nothing should be slower … if it's something slower, then it's a bug"): **off is zero, or one predictable branch per executed site, stated as a counted bound and held by a law**. Everything heavier happens in a separate run that a person or an agent asked for.

## What exists, and what it becomes

| Today (Go route) | Where | On the native route |
| --- | --- | --- |
| Trace events with occurrence ids and links: task `start`/`body-exit`/`observe`, capability `call`/`call-exit`, `handler`, `deadline`, `release`, `panic` | `runtime/rt` tracer, `rttrace`, `ERGO_TRACE` JSON Lines ([traceability](../../research/traceability.md), [runtime.md](../../spec/runtime.md)) | The same vocabulary, raised by `runtime/native` and by emitted code; the store replaces the JSON Lines file (OBS-TRACE). |
| Machine events (`start`, `signal`, `decide` with the arm's position, `timer-*`, `work-*`, `child-*`, `stop`, `exit`) | `runtime/v1` actor runner, `rt.TraceMachine` | The same events from the native runner (OBS-TRACE). |
| `trace.Span` context value; `std/trace` fields, wide events, sinks; `std/metric` | std | Unchanged: they are Ergo source. |
| `--go-trace` (`runtime/obs`, Go's `runtime/trace` and pprof labels) | `cmd/ergo` | Deleted with Go (NB-7); the store, the sampler and the views replace it. |
| `ergo profile` (the compiler's own CPU and heap profile through Go's pprof), `internal/profmd` | `cmd/ergo/profile.go` | Replaced by `ergo record` of any native program, the compiler included (NB-PROFILER). |
| `--explore`, `--schedule TOKEN`, minimized schedules, `rt.NameHandle` handle names | `runtime/v1`, `sched` | `ErgoSchedHooks` (NB-5); a schedule token is the scheduler half of a **Replay log**. |
| Defect reports with Ergo frames from `//line` and the call table | `runtime/v1` `Main` | From the line table and the site table of `.ergo_obs` (OBS-SYMBOLS). |
| `internal/opcount` `Tree`, `internal/stage` regions, `scripts/buildcost native`, ratchets | NB-B0 | The counter half of NB-PROFILER and of `ergo bench`'s meter. |
| std `bench` (statistics, referee machine, receipt) | [bench.md](../bench.md) | The referee of `ergo bench` on both routes (BENCH-NATIVE builds the native meter). |
| `ergo dev` daemon | [tooling](../../tooling.md#ergo-dev) | Holds the store's index and runs long records and benches (OBS-API). |

## The surface: one Api, five commands, data with store ids

**One Api.** The observability surface is the operation type `Observe` in package `compiler/obs`, with its laws beside it. `ergo gen cli` and `ergo gen mcp` write `compiler/obs/obscli` and `compiler/obs/obsmcp` over its hub ([api.md](../../spec/api.md)), so a command and its MCP tool have one name, one argument record, one JSON answer and one dispatch, and the law `Agrees` holds each transport to the hub. `compiler/cmd/ergo` routes its five words to `obscli.Run`; `ergo mcp` lists `obsmcp.Tools()` beside its other tools; while Go lives, `cmd/ergo`'s command table gives the five words the fate `available` and calls the linked package. `query` is today a `removed` word ("semantic tooling returns on the new front end"); this is that return, and its fate changes in the same table.

**Five commands** (owner, 2026-11-29, MINIMAL FLAGS: "keep the flags as minimal as possible"). Each takes positional words; the only flags are std api's globals `--json` and `--yes`. A new question is a new **Observability view**, never a new command or flag.

| Command | Words | Answer |
| --- | --- | --- |
| `ergo record` | `[PATH] [-- ARGS…]`: the program (or `PATH`'s `main`) to run under the recorder | A `rec_…` id, how the run ended, a summary (events, tasks, top spans, allocations, instructions), warnings, `next`. |
| `ergo query` | `ID [VIEW] [WORDS…]`; `ID` is a store id, `ID..ID` (a diff), or an **Address** (a handle, `file:line:column` or short name) for the static views | The view as data. |
| `ergo replay` | `ID AT [CONDITION]`; `AT` is a position, a definition id, an occurrence (`#412`) or `end`; `CONDITION` is an Ergo `bool` expression in `AT`'s scope | A `pt_…` id: the **Stop**s it reached, each with its stack and typed locals. |
| `ergo bench` | `[PATH] [BASE]`: head is the work tree, base defaults to the merge base with `main` | An `exp_…` id and a verdict per series, or a refusal. |
| `ergo ps` | `[PID]` | The live task tree, each actor's machine and state, heap marks, of a running Ergo program; with no `PID`, the Ergo programs of this user. |

**Views.** `summary` (the default), `insights` (ranked suspects with the commands to run next), `events`, `spans`, `tree` (tasks and their parents), `causes` (the cause trace of an exit, along recorded links only), `waits` (who waited on whom, and the occurrence that woke it), `machines`, `actors`, `hotspots` (samples by Ergo function, with the resolved share), `regions` (counter regions), `allocs`, `rc`, `heap`, `why` (why a line allocates), `stack`, `locals`, `next`, `back`, `in`, `out` (stepping over a `pt_`), `host` (what this machine can measure, the store's bytes), and the exports `pprof`, `otlp`, `perfetto` (each writes a file in the store and answers its path). `a..b` diffs `hotspots`, `allocs`, `rc`, `heap`, `regions`, `events` and `summary`; an `exp_` id answers its verdicts and the diffs of its two attribution runs.

**Answers are data.** Every answer is one JSON object under `--json` and the same object as text without it: `id`, `kind`, the view's rows, `warnings`, `refusal` (or none) and `next` (the commands that drill in, as an agent would type them). An answer is the operation's value (`Answer`, no `refusal` key); a refusal is its typed failure `Refused`, with the same keys and `refusal`, so the exit status follows from the outcome (the CLI's policy, `compiler/obs/host.Code`). Each command takes one parameter, `words []string`: `ergo gen cli` reads a last `[]string` parameter as the remaining positional words ([api.md](../../spec/api.md#ergo-gen-cli)), so the five commands carry no flag of their own; `--json` and `--yes` may stand anywhere before `--`. Every row names code by its definition id and semantic hash (SEMANTIC-FUNC-HASH-V1) and by its position under its source revision, so an answer joins `ergo code`, `ergo inspect` and the diagnostics on one name ([Definition ID](../../../GLOSSARY.md#runtime-and-providers)).

**Exit codes** (strobe's, so the code says whether it measured, never who won): 0 answered (a slower verdict included), 1 the observed program or check failed, 2 usage (a `CONDITION` that does not check is a diagnostic, exit 2), 4 refused, 124 a deadline that named a hang, 130 stopped.

**Refusals** are a closed union every view and verdict matches: `NoCounter`, `Multiplexed`, `ClockUnsynced`, `PtraceDenied`, `NotOnThisOs`, `NoDebugFile` (no debug file for the binary's build id), `ReplayDiverged` (a replay's event sequence left the recording's), `ReplayForeignThread` (an `extern c` callback or thread the log could not order), `Lossy` (the recorder dropped events a cause trace needs), `DifferentInputs`, `DifferentToolchain`, and bench's own ([bench.md](../bench.md#verdicts-and-refusals)). A refusal carries its reason and its fix, never a number.

**Long work** runs in `ergo dev`, the one daemon per workspace and release (NB-11): a `record` or `bench` started by the CLI or by an MCP call keeps running when the caller detaches, and `ergo query ID summary` follows it. The CLI answers in process when no daemon serves it, as for `check`.

## The trace store

A recording, an experiment and a replay are objects of the one content-addressed store of [NB-12](units.md#nb-12-one-store-byte-cap), class `obs`, under its 10 GiB cap and its least-recently-used eviction; an object an experiment cites is held while the experiment is. A **Store id** is the kind's prefix and the first 12 base32 characters of the object's digest; a unique prefix names it.

A recording holds: a header (build id, source revision, the toolchain's digest, argv, the inputs' digest, the host, the clock's origin); event columns (kind, task, parent, definition, site, occurrence, link, monotonic time; fixed width, one column a field, as the compiler's flat tables are laid out); a string table of definition ids; the sample columns and counter readings; the **Replay log**; the counts of a **Counted replay** when one ran. A writer appends segments and never rewrites one; the query engine (`compiler/obs`, Ergo) maps them read-only, as `modules/atlas/stateimage` maps its image. A recorder keeps at most 1,000,000 events or 64 MiB a recording; past that it counts what it drops and marks the recording lossy, and `causes` refuses `Lossy` for a chain that crosses a drop. Files are owner-only; trace events carry no values ([traceability](../../research/traceability.md#privacy-and-budgets)); values exist only in the replay log and in a stop's answer.

## (a) Tracing

**Spans are values on the task.** A native task (`runtime/native`, NB-5) holds its context, where `with trace.Span(name)` binds a context value that every task started inside inherits (G1). The recorder reads the innermost span from the task's context when it stamps an event, so a span costs nothing beyond the `with` the program already wrote. A task's own word `rec` points at the recorder's per-worker buffer, or is 0.

**Spans by construction.** The checker knows every effect seam, so the compiler emits these events with no source change:

| Construct | Events | Raised by |
| --- | --- | --- |
| A task (`task.Go`, a `tasks.Set` member, `timeout.After`'s child, `main`) | `start`, `body-exit` with each reason's origin, `observe`, `cancel-request`, `interrupt`, `deadline` | `runtime/native` scheduler |
| A call of an operation of an operation type in a `needs` row (a capability), and an `extern c` call | `call`, `call-exit` with the outcome | emitted code |
| A `catch` arm | `handler`, linked to what it caught | emitted code |
| A `with` of a context value | none of its own: it is the span of every event inside | — |
| A machine step of an actor | the machine events of [runtime.md](../../spec/runtime.md) (`decide` names its arm's position) | the native runner |
| A release (`defer`, `Close`, a scope's exit) | `release`, `panic` | `runtime/native` |
| A law case and a test under `ergo test` | `obligation` (name, seed, case, schedule token), as a span around the case | the test runner |
| A `profile.Region(name) { … }` | `region` with the counter readings at both ends | `std/profile` (NB-PROFILER) |

Pure code makes no event: a pure function has no seam, and its cost shows in samples and counters instead.

**One clock.** Every timestamp of a recording, event, sample and counter reading is `CLOCK_MONOTONIC`: the runtime reads it through the vDSO, and the sampler asks the kernel for the same clock (`perf_event_attr.use_clockid = 1`, `clockid = CLOCK_MONOTONIC`), so a sample falls between the events around it on one axis. Program time (a `testing.VirtualClock`, a `time.Manual`) is a value the program sees, recorded as an attribute, never as a second timeline. Order is the occurrence id's partial order ([traceability, Causality](../../research/traceability.md#causality)); time is for durations. On macOS the clock is `mach_continuous_time`, and a source that cannot be mapped refuses `ClockUnsynced`.

**Emission.** Each event site in emitted code is `if task.rec != 0 → traced`, where the traced path is a copy of the call sequence with the `call` and `call-exit` stores, placed out of line (cold section). So a capability call pays one load of a word of the task (the task pointer is in its register) and one not-taken branch, and the traced copy costs code bytes only, which the size receipt counts. Runtime sites (spawn, exit, machine step, release, allocation) are the same one branch in C. The recorder writes fixed-width records into a per-worker ring with no lock; a worker's ring is drained to the store by the writer when it fills and at exit.

**Queryable after the run.** `ergo query rec_… causes` answers "why did this fail or time out" along recorded links; `spans` and `tree` the shape; `waits` the wake chain; `events DEF` every occurrence of a definition; `otlp` maps a task to a span with `code.function.name` its definition id and `code.file.path`/`code.line.number` its site ([traceability, OpenTelemetry mapping](../../research/traceability.md#opentelemetry-mapping)).

## (b) Allocations

| Fact | Source | Off cost |
| --- | --- | --- |
| Allocations and bytes per site (heap, arena, actor heap) | **Counted replay** (exact); the recorder's allocation event (one branch in `ergo_alloc`) | one branch per call of the runtime allocator; 0 for an inline arena bump |
| `dup`, `drop`, atomic operations, reuse hits and fallbacks per site | Counted replay | 0 |
| Arena high-water per scope, per-actor heap high-water and `Limits.Bytes` use | the arena's and the heap's own cursors, read at `pop` and at actor exit, recorded when `task.rec != 0` | the same one branch at `pop` and at exit |
| Why a line allocates | `compiler/perceus` facts, statically | 0 |

**Counted replay.** Per-site counters on the hottest paths would cost a load and an add at every `dup` and `drop`, which the off rule forbids. So the normal build has none. `ergo query rec_… allocs` (or `rc`, `heap`) builds the program once more with counters at every allocation, `dup`, `drop` and reuse site (the `ERGO_RT_STATS` counters of [NB-4E](units.md#nb-4e-rc-cost-receipt), indexed by site), and runs it under the recording's **Replay log**: the same inputs at every capability seam and the same schedule, so it is the same execution of the program. The counted run's event sequence must equal the recording's, or the answer is `ReplayDiverged`. The counts are exact, not sampled; two sides of an experiment compare them exactly (bench's exact counters).

**Why did this allocate.** `ergo query FILE:LINE why` needs no recording: for each allocation site on the line, `compiler/perceus` gives its reason as data: the value escapes (stored into a field, returned, captured by a closure, sent), it is not unique at the update (the other holder and its position), there is no reuse pair (the size or shape that differs), or it is not in an arena (the scope it outlives). With a recording, `ergo query rec_… why FILE:LINE` adds the counted replay's counts per site.

## (c) What a debugger does, without a debugger UI

Ergo programs are deterministic at the language level given their inputs and their schedule: values have no shared mutable memory, a cell or a mailbox is a runtime object, and every input crosses a capability seam. So a stop is a **Replay**, not a live attach.

**The replay log.** Under `ergo record` the program runs on the deterministic scheduler (`ErgoSchedHooks`, NB-5; one worker, picks recorded as a schedule token), and each capability call's result (its value or typed failure, by the type's derived codec) and each `extern c` call's results and the bytes it wrote through a `reads`/`in_buffer` slice are appended to the log. A run on the deterministic scheduler is one of the interleavings the parallel scheduler can produce, since the program is race-free by construction; any interleaving can be explored (`--explore`). An `extern c` callback or a foreign thread the log cannot order is refused (`ReplayForeignThread`). A failing `ergo test` case needs no log: its fakes are deterministic, so seed, case and schedule token are the replay; `ergo test` prints a `rec_…` for each failure, the recording being those three numbers and the build.

**Stops.** `ergo replay ID AT [CONDITION]` asks the resident compiler (NB-11) for the program with a probe compiled into the one function that holds `AT`: at the position, the probe evaluates `CONDITION` (checked by the checker in `AT`'s scope; one that does not check is a diagnostic), and when it holds, writes the frame's locals and the task's stack, typed, to the answer. Values print as Ergo literals, the way a refuted law prints its arguments, through each type's printer the compiler derives; a resource prints as its constructing call and its state. The patched program replays the log to the end (or to the 10,000th hit, then `lossy`), so every hit is a **Stop** in the `pt_…` object.

**Stepping.** The probe records every statement of the function that holds `AT`, so `ergo query pt_… next`, `back` and `out` read recorded points with no new run; `in` replays once more with probes in the callee. Back-stepping is a query, because the replay recorded forward.

**Tasks, machines and actors.** `ergo query rec_… tree` gives every task and its state at the end, `stack` at a stop gives the task's Ergo frames (from the frame chain and the line table), `machines` every actor's state variant after each `decide` from the trace, and `ergo replay rec_… #412` stops at an occurrence and prints the full state value of the actor that raised it.

| Replay (from a recording or a test's seed and token) | Live (a running process) |
| --- | --- |
| Stops at a position or condition, typed locals, stacks, stepping forward and back | The task tree, each task's state and what it waits on |
| Machine and actor states at any event, as full values | Each actor's machine and state variant, mailbox length, heap marks (`ergo ps`) |
| Exact allocation and RC counts per site (counted replay) | Hardware counters and samples of that execution: a replay re-measures, it cannot reproduce timing |
| A failing explored schedule, replayed to its failure | The world outside the seams after the recording ended |

**Live reads.** `ergo ps PID` attaches with `PTRACE_SEIZE`, stops the process with `PTRACE_INTERRUPT` (no signal reaches the program, so `--lib` hosts keep their handlers), reads the scheduler's and the actor registry's roots by their symbols and decodes them with the type-layout table (`ErgoHdr.type_id` indexes it), with `process_vm_readv`, then lets it go. One read is one stop of the process; the program carries no code for it. Yama's `ptrace_scope` or a missing capability refuses `PtraceDenied` with its fix; macOS refuses `NotOnThisOs` (its `task_for_pid` needs an entitlement) until a unit admits it.

## (d) Measure and compare

**Counters.** `instructions:u`, `cache-misses:u` (later branch misses and page faults) through `perf_event_open`, the tree form of `internal/opcount` `Tree` ported to `runtime/native/ergo_profile.c` (NB-PROFILER): inherited by the process tree, enabled at exec, read by the program itself for a region (`profile.Region`), and refused `Multiplexed` when the kernel shared the counter. Regions tile: a region's children sum to at most the region.

**Samples.** `PERF_SAMPLE_IP | PERF_SAMPLE_CALLCHAIN` on `instructions:u` for whole-run hotspots, unwound by the dev tier's frame-pointer chain; a release binary keeps no frame pointer, and its samples carry `PERF_SAMPLE_STACK_USER` and `PERF_SAMPLE_REGS_USER` and are unwound afterwards with `.eh_frame`, so the cost sits in the profiler, not in the program. Samples resolve to definition ids and positions through the symbol and line tables (part e); `hotspots` reports the share that resolved.

**Compare.** `ergo bench [PATH] [BASE]` is std `bench`'s referee ([bench.md](../bench.md)) on a native meter: paired fresh processes, alternating order, the counter tree around each block, Wilcoxon and Hodges-Lehmann, Pocock looks, verdicts `Better | Worse | Same | NoWorse | Unclear | Underpowered | Refused`. Its mode is decided by the counters' kinds, not by flags: exact claims are judged once, counted ones over pairs, timed ones never by the gate. `Underpowered` is the answer when noise is above the difference: no claim. Before the timed blocks it runs one attribution run per side (a recording, never timed): their capability-log input digests must be equal, or the experiment is refused `DifferentInputs` (another argv, environment, stdin or file read); their outputs and exits must be equal (`NotEquivalent`); and the sides' toolchain digests (runtime, linker, kernel, CPU model) must be equal unless the experiment's diff touches the toolchain, which the receipt then names (`DifferentToolchain`). The two attribution runs give `exp_… hotspots`, `allocs` and `regions` as diffs, so a verdict comes with its suspects.

**Hill-climbing** is the loop an agent runs with these answers: `ergo bench` (a verdict and a ranked list of the functions and sites that moved), `ergo query exp_… insights` (the suspects and the commands next), an edit, again. Exact counters (allocations, `dup`/`drop`, copies) decide with no pairs at all; counted ones decide in 8 to 40 pairs. The budget ratchets of NB-B0 (`scripts/buildcost native`, its ratchet file) are experiments whose base is the ratchet.

## (e) Symbols and debug info

`compiler/objfmt` writes, for the dev tier into the executable and for the release tier into a debug file keyed by the build id:

| Table | Content | Read by |
| --- | --- | --- |
| `.note.gnu.build-id` (Mach-O `LC_UUID`) | the digest of the linked image | everything: finds the debug file in the store |
| `.symtab` / `LC_SYMTAB` | `STT_FUNC` with `st_size` for every function, named by its definition id (`calc/ast.Parse`); C-ABI exports keep `ergo_<pkg>_<fn>` | perf, gdb, lldb, the sampler |
| `.debug_line` (DWARF 5) / `__DWARF,__debug_line` | address to `.ergo` file, line and column, with `is_stmt` at each statement | the sampler, the stack view, external tools |
| `.eh_frame` / `__TEXT,__eh_frame` | call frame information | the release tier's unwinding |
| `.ergo_obs` / `__ERGO,__obs` | the definition table (id, semantic hash, source revision, span), the site table (each capability, `extern c` and allocation site: its definition, position and operation), each machine's arm table, the type-layout table (field offsets and types by `type_id`), the runtime roots | the query engine, stops, live reads, defect reports |
| wasm: the name section, a custom section `ergo_obs` | the same tables | wasm hosts |

**Mapping.** An address maps to a function by the symbol table and to a position by the line table; a function maps to its definition id and semantic hash by `.ergo_obs`, and from there to the **Handle** and the **Address** of `ergo code`. An id in the store names a function by definition id and semantic hash, so a recording made before an edit still names the right function when the hash is unchanged, and a moved line is remapped by the span hash, as NB-11 remaps it. NB-11's patch in place rewrites the patched function's rows of the line and site tables with its code.

**Cost.** Zero instructions in every build. Bytes: the dev executable carries the tables; a release executable carries only its build id (36 bytes) and the debug file goes to the store, so the small-binary pillar pays nothing. The size receipt counts both.

## Cost when off

Every bound is counted, never timed. "Site" is an executed site; "sites" come from the counted replay of the same run.

| Capability | What the normal build contains | Off cost | Law (unit) |
| --- | --- | --- | --- |
| Task, capability, `catch`, release, machine events | `if task.rec != 0` at each site, traced copy out of line | one load and one not-taken branch per site | `OffCostIsOneBranchPerSite` (OBS-TRACE): for seeded programs, `instructions:u` of the build less that of the same program built with the sites removed is <= 2 × sites executed; allocations and system calls equal |
| Allocation events, arena and heap high-water | one branch in `ergo_alloc`, arena `pop` and actor exit | one branch per call | same law |
| Per-site allocation and RC counts | nothing | 0 | `CountedReplayIsTheRun` (OBS-ALLOC) |
| Regions (`profile.Region`) | one branch at each end | one branch per end | `DisabledProfilerCostsOneBranch` (NB-PROFILER) |
| Samples, counters | nothing in the program; the kernel counts | 0 | — |
| Replay log | the same capability-site branch | 0 more | `ReplayIsTheRun` (OBS-REPLAY) |
| Stops | nothing: probes exist only in the replayed build | 0 | `StopSeesWhatEvalSees` (OBS-STOP) |
| Live reads | nothing: read from outside | 0 | `PsSeesTheTrace` (OBS-LIVE) |
| Symbols and line tables | tables, not code | 0 instructions; release 36 bytes | `LineTableNamesEveryPc` (OBS-SYMBOLS) |

If a measured branch per site shows above the noise of a workload's referee run, the follow-up is a patchable site (a 5-byte no-op the recorder rewrites before `main` runs), which costs no branch; it is not built first because one branch is the bound the owner's rule allows and patching makes text writable at start.

## The Go route as oracle, while Go lives

| Capability | Go route can be the oracle? | How |
| --- | --- | --- |
| Tracing | Yes | For one schedule token, the native recording's event sequence (kind, task path, definition id, site, links; not times) equals the Go route's `ERGO_TRACE` events for the same program: `TestNativeAgreesWithGoRoute -explore` extended to events (NB-5's compliance gate already compares event sequences). |
| Allocations | No | Go's escape analysis and collector allocate differently. The oracle is `compiler/perceus`'s verifier: the counted replay's counts equal `VerifyStats` on the same path (NB-4E `RcCountsAgree`, per site). |
| Stops, locals, stacks | Partly | For pure code, `compiler/eval` is the oracle (`StopSeesWhatEvalSees`); for a test with a seed and a token, the locals the Go route's test binary sees at the same position, printed as Ergo literals, must be equal. Stacks: the native defect report's Ergo frames equal the Go route's ([runtime.md](../../spec/runtime.md) Entry 6). |
| Machines and actors | Yes | The traced runner's `decide` events (state variant, arm position) are equal for one token. |
| Measure and compare | No (a control, not an oracle) | Counts of different code are not comparable; the Go route is a `control` side of a bench case, and "slower is a bug" holds the native side to it. The referee is route-independent. |
| Symbols | Yes, for positions | The Go route's `//line` directives and call table name the position of each defect frame; the native line table must name the same. |

## The workspace seam

WORKSPACE-DEFAULTS designs how packages and modules connect and what a change affects across a monorepo. Its observability (the package graph, "why is X affected by Y", hot spots and trends over commits) writes into the same trace store, under the same kinds of store id, and answers through the same five commands as views of `ergo query` (its own views, which that unit names), naming packages and functions by the same definition ids and semantic hashes. A build or a test run is itself a recording of the compiler (its stage cells and counters), so "what did this landing build twice" is a query over recordings, not a second tool.
