# Inlining on the native and WASM routes

Status: **built** (NB-INLINE round 1, 2026-11-30). The pass is `ssaopt.Inlined` (compiler/ssaopt/inline.ergo). It runs on the nativeobj IR of one package after `nativelower.Dispatched` and before coalescing, promotion, the reference plan (PlanRC), bounds-check elimination and the register allocator, on both routes: `nativelower` (amd64, two call sites in irfront.ergo and lower.ergo) and `wasmlower`. It replaced `compiler/nativelower/inline.ergo`, which inlined only straight-line callees of at most 16 ops.

The owner's rule binds it (q311, 2026-11-22): "nothing should be slower … if it's something slower, then it's a bug". A call stays a call wherever inlining was measured to cost more than the call; each such rule is named below with its law and the measurement behind it.

## The rule

- **Which calls.** A `Call` whose target is a function of the same package.
- **No recursion.** Functions are inlined bottom-up over the strongly connected components of the package's call graph (Tarjan). A function becomes a callee only once its whole component is done, so a function is never copied into a member of its own component.
- **Budget.** A callee may be inlined when its cost, counted after its own calls are inlined, is at most `InlineBudget` = 80. The cost is its number of ops, labels excluded. Loops are allowed.
- **Never inlined.** A closure body (`ClosureEnv` first); a function that opens a scope or starts a task (a call of `ergo_scope_*` or `ergo_task_*`: their ABI keeps the caller's frame); a function whose `Return` arity differs from its results; a function with results that can fall off its end. An empty function with no results (the task's poll) inlines to nothing.
- **Capability rows.** The spec's "a capability row the caller lacks" cannot occur on the IR: the checker has already proved that each caller provides the callee's row, so the IR inliner has no row to compare.
- **Cost rules: where a call is cheaper.**
  - `loopsOverCounted` (law InlineKeepsCountedFrames): a looping callee that the call gives a pointer to a counted slot of the caller. The reference plan then copies that slot twice and drops it at each exit of the caller (sc2's task body). A counted slot the callee gets by value is left to promotion: genb's pick inlined into main costs 80.8M instructions, against 94.1M when it was left a call.
  - An earlier rule, `pinsArgument`, is gone. It left a looping callee a call when the caller held the argument in an address-taken slot, because that slot then stayed in frame memory. Promotion now keeps such slots in registers (Landing 241), so the rule changed decisions only for the worse.
  - `ownsCounted` (law InlineLeavesCountedOwners): a callee that keeps a counted reference in an address-taken slot of its own.
  - `mergesCounted` (law InlineLeavesMergedCountedResults): a callee that returns a counted reference from two or more `Return`s. The merge costs a copy and drops on each path; on WASM this measured slower than the call.
  - The **written-form fallback** (law InlineFallsBackToTheWrittenBody). When a callee's inlined form is refused (over budget, or by a cost rule), its body as written is inlined instead, if that fits. Its own calls then stay calls: work's loop stays a call while the closure around it is inlined.
- **The splice.**
  - A parameter is the argument slot itself, unless the body writes it or takes its address, the types differ, or a pointer to the argument leaves the caller's own loads and stores (`addressLeaves`). In those cases it is a `Convert` copy.
  - A returned slot lands in the call's result slot directly (`resultsInto`, law InlineResultsLandInPlace), unless an argument the body reads or a pointer of the caller reaches that slot.
  - Every other slot is a new slot of the caller. Slots the body may read before writing are zeroed at entry (law InlineZeroesWhatTheBodyReadsFirst), because a frame starts at zero.
  - Labels are renumbered. Each `Return` copies into the call's results and jumps past the body. Results that land in each other's slots go through temporaries (law InlineCopiesCrossedResults).

The laws InlineAgreesWithCalls and InlinedCallsLeaveNoCall run seeded IR packages (branches, loops, returns, recursion) through the reference interpreter. The interpreter is `interp` in inline.ergo; it counts work, keeps a trace digest, counts calls and records frames. InlineAgreesWithCalls requires the same results, defects and frames with inlining on and off. InlinedCallsLeaveNoCall requires that no call remains to a callee within budget. InlineBudgetIsTheBound holds the budget edge.

## The inline record: why the file-tag form

An inlined op keeps its own line and column. Its file is a name in the package's file table, `FILE#ergo-inline-SITE>SITE…`, holding the call sites from the outermost one inward (`debug.InlineTag`; each site is `FILE@LINE.COL`).

- **Why this form.** The line table is the one table that every reader already resolves a pc through: the defect walk (`debug.DefectFrames` through `debug.FramesAt`) and the profiler (`compiler/obs` `frameLocs`).
- **Fewer formats to keep in step.** The Go route and this pass write the same form, so one decoder (`debug.InlineFrames`) expands it into the frames the calls would have had. A separate inline tree (Go's pclntab funcdata, DWARF `DW_TAG_inlined_subroutine`) would be a second table with its own encoder and decoder, and the line table already names the leaf.
- **Laws.** Defect frames with inlining on equal those with inlining off: InlineAgreesWithCalls over seeds, the fixtures in internal/selfhostcheck/native_frames_test.go, and InlineFramesReadTheSites in objfmt/debug. A sample in an inlined body is attributed to the callee: InlinedSamplesCountForTheCallee in compiler/obs.

## Recompilation rule

Editing function f recompiles f's package. f's body is copied into each caller it is inlined into, so the edit recompiles those callers as well, and all of them are in f's own package: the pass inlines only within a package. With k inlining sites, the extra work is at most k × InlineBudget ops of lowering and allocation on top of the package's own. A package that calls f through another package's export recompiles only if the export's signature changed, because inlining never crosses packages.

## Numbers

NUMBERS

## Differs from Go on purpose

| Rule | Go (cmd/compile/internal/inline) | Here | Why | Law | Cost |
| --- | --- | --- | --- | --- | --- |
| Budget unit | 80 nodes of the AST, a call costs 57 + its arguments | 80 IR ops, labels excluded, a call costs 1 | The IR is the form every later pass sees, so an op is the unit its cost is paid in. A call costs one op because the inlined callee's calls are already counted inside it: the cost is taken after bottom-up inlining. | InlineBudgetIsTheBound | the 40/80/160 curve below |
| Big-function cutoff | the budget drops to 20 in a caller over 5000 nodes | none | No caller in the corpus comes near it; compile cost is held by the corpus budget instead | none | measured below |
| Cost rules | none: Go has no reference counts to plan | loopsOverCounted, ownsCounted, mergesCounted | The reference plan copies and drops more in these inlined shapes than across a call, so the call is cheaper there | their laws, above | each removed when the pass behind it handles the slot |
| Written-form fallback | none (Go inlines the already-inlined body or nothing) | an inlined form that does not fit falls back to the body as written | keeps the call around a loop going when the loop itself must stay a call | InlineFallsBackToTheWrittenBody | one extra callee form, built once for each changed function |
| Inline record | pclntab inline tree, DWARF `inlined_subroutine` | a file tag in the line table | one table, one decoder, the same form on both routes | InlineFramesReadTheSites, InlineAgreesWithCalls | one file-table entry per inlined site chain |
