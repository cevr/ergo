# The direct backend

This page is the road to the native backend from 2026-12-01 on. It supersedes the route parts of [units.md](units.md)'s NB-4 to NB-7 entries, as their pointer lines say. Every idea behind it, with its source, status and owning unit, is a row of [register.md](register.md).

## What the owner said

- 2026-12-01T19:02:27Z, q409 (verbatim): "Yes, split it". q410 (verbatim): "Pause all of it".
- 2026-12-01T20:29:09Z, q411 (verbatim): "I mean, basically the goal is that we have a native background, a native backend. Whatever gets us to that goal faster, I mean, it doesn't have to be a clean slate"
- 2026-12-01T20:47:45Z (verbatim): "Yeah, I want to do direct backend so that we can have our own back-end and forget number one and number two and I guess using Go as an Oracle we could make like comparable Go programs unless we really want to make Unless we want to compile down to Go and then have Go build these programs or whatever. I don't really see the point of an ergo written lowering"
- 2026-12-01T20:57:35Z (verbatim): "Alright, let's make sure we encoded all the things that NEON has told us and that we've thought about in terms of speed improvements, laws and capabilities, and all the things that our compiler can kind of keep in mind. Let's encode that into our plans and our lane so that we don't lose sight of these things."

"Number one" is road 1, Go's IR file fed to nativelower (deleted 2026-12-08). "Number two" is road 2, the Ergo-written compiler/lower producing the Go-shaped IR. Both are dropped.

## The pipeline

```text
compiler/syntax -> compiler/check (the checker's result: types, resolved calls, patterns, rows)
  -> compiler/nb2 fromcheck -> mir (SSA, block arguments, byte layout table, fact table)
       -> mir interpreter (the reference; first judge)
       -> RC planned once on mir (perceus on block arguments) -> post-RC mir
       -> compiler/nb2/emit -> compiler/objfmt (encoder, object writer, linker) + compiler/nativert (runtime)
```

The emitter reads mir directly and drives objfmt's emitter. It imports none of nativeobj, nativeplan or nativelower. The first emitter keeps every value in a frame slot at byte offsets from mir's layout table, behind a HomeOf seam (Stack, Imm, later Reg). It carries NB-7a. One optimised route, using ssaopt's allocator behind an input contract, is built after the memory-only emitter crosses stage 2 equals stage 3. Until NB-7a the failure return is an ordinary tagged union; the flag ABI and cold text come after. (Orchestrator's ruling, 2026-12-01T21:42:35Z, final, from backhalf-rebuttal.md and Neon's nb2 plan round 2.)

## Native tiers

The native executable is the counted one: rc.Insert writes the program's reference counts and emit.Native links it, so it frees what it allocates and writes in place a block it alone holds (ergo_rc_is_unique), as Go's append and index store do. `nb2 build` and `ergo-nb2 build` write it, and the self build links it ("self build: links …, undefined symbols N (counted native)"). The leak check is a mode of that tier (emit.LinkedRC with checkLeak: at a non-defect exit it drops Main's result and the counted globals and asserts 0 live blocks), not a tier; nb2agree's "rc native" line runs it.

Per-fiber unwinding shares the counted tier's zero-leak invariant: `rc.Insert` records the bitset of caller-owned counted stack slots live across each call and defect helper, `emit` writes those bitsets into static `.rodata` unwind tables (`ErgoUnwindFunc`, `ErgoUnwindSite`, `ErgoDropSlot`) with zero instructions added to normal calls or returns, and `ergo_unwind` walks a stopping or defecting fiber's frame-pointer chain up to its `ErgoUnwindFrame` (`task.Go`, `tasks.Set` member run, or individual exit action), running each frame's `ErgoExits` actions (`scope.OnExit`, resource `Close`, context restore, C lock guards) LIFO before dropping its live counted slots. When a child fiber defects and its parent contains the defect (`task.ExitOf`, `task.OutcomeOf`, or a `tasks.Set` policy), `checkLeak` at `Main`'s exit still observes 0 live blocks.

Until EMIT-PLAIN-TIER deletes it, the emitter keeps an uncounted tier (emit.Linked; nb2agree's "native" line): it copies the whole slice on every Append and every index store and frees nothing. A fill of 10,000 ints by Append peaks at 468,736 KB and one of 40,000 runs out of 4 GiB, where Go and the counted tier stay under 2 MB (units/NB2-FRONT-SEQ/found-7.md). Test NativeFillsInPlace (compiler/nb2/emit) runs both 40,000 fills, by Append and by index store, as the default build writes them, under a 64 MiB bound.

**The Go route is the oracle only.** Stage 0 compiles the same Ergo program through Go and runs it; outputs are compared on whole values (TestNativeAgreesWithGoRoute and its kinds). Nothing compiles down to Go to ship.

## What is frozen and what is live

| Group | Packages | Rule |
| --- | --- | --- |
| Frozen | compiler/lower, compiler/ir (native, nativeobj, nativeplan and nativelower were deleted on 2026-12-08, [decision](../../decisions.md#retired-2026-12-08)); Stage 0 (internal/stage0, internal/stage0front, cmd/, runtime/, toolchain/, internal/linked) | No more work. They stay in the tree; Stage 0 stays as the oracle, and internal/linked is the pin that lags compiler/ and std/ (STAGE0-FREEZE, option (a′)). Deleting them is a later unit, at NB-7b at the earliest. |
| Live, kept | compiler/objfmt (with debug), compiler/nativert, compiler/nativeabi, compiler/perceus, ssaopt's allocator, moves and divconst (now compiler/regalloc and compiler/nb2/emit) | Kept as they are, with the changes the register names: one weak type descriptor per type, a map in the runtime, the allocator decoupled behind an input contract. |
| Live, new | compiler/nb2 (mir, layout table, fact table, verifier, interpreter, fromcheck, rc, emit), compiler/cmd/ergo-nb2 | The road. bce and dse are rewritten on mir later; inline is rewritten on mir. |

## Milestones

- **NB-7a.** The compiler builds itself natively on linux/amd64 and reproduces itself: with no Go on PATH, stage 1 builds stage 2 and stage 2 builds stage 3, and stage 2 equals stage 3 byte for byte. Daily work moves to that binary. Go stays frozen as the oracle. The first target is the lean bootstrap binary compiler/cmd/ergo-nb2; the full CLI's groups fold in after.
- **NB-7b.** Go is deleted: arm64 and Mach-O, the floors, and the six captures from Stage 0 (golden corpus, rewrite-law firing log, the Go checker's negative corpus, the stage-0-only lowerings with fixtures, performance receipts, a tagged last binary) come first.

The phases between them (0, A, B, C, D, E), the oracle layers L0 to L4 and Neon's dates are rows R-NB2-01 to R-NB2-24 of the register.

## Scoreboard

| Count | Today | Whose measurement |
| --- | --- | --- |
| Compiler-closure functions that lower, IR route (road 1, dropped) | 310 of 8,544 declared (8,234 refused) | S4-LOWER-CUTOVER-R5, selfhost-gap.md, main 4f844e3ca |
| Compiler-closure functions that lower, source route (road 2, dropped) | 295 built, 7,543 stopped | the same |
| Oracle programs agreeing natively on the old route | 145 of 337 | the run's ledger, 20:29:09Z |
| Lean-closure functions lowered to mir | 0 of about 3,000 (denominator from NB2-CLOSURE) | the merged plan, units/NB2/plan.md, 21:32:15Z |
| Full-closure functions lowered to mir | 0 of about 8,000 | the same |
| Oracle programs agreeing by the mir interpreter | 0 of 346 | the same |
| Oracle programs agreeing natively through nb2 | 0 of 346 | the same |
| Corpus compile on the Go-built compiler | about 2,983-2,987 M instructions against a 3,000 M budget | the orchestrator's measurement |

## The 19 constraints

Copied from the orchestrator's keep-in-mind list for every nb2 lane (units/NB2/keep-in-mind.md, 2026-12-01T20:57:35Z). A head that would close one of these doors says so before it is pushed.

### Representation (decide once, in mir; expensive to change later)
1. LAYOUTS ARE IN BYTES. No "every slot is 8 bytes". A []uint8 strides by 1 (the old route's wrong answer), records pack by field size, unions may overlap payloads and use niches (Option of a refined int, Option[bool] in 1 byte). Every size and offset comes from one layout function.
2. ONE TYPE DESCRIPTOR per type, reachable from an interface value's first word and from the RC header: drop, share, identity, methods. No per-package switch over type words (cross-package drop/share must be right by construction). Slices of counted records and maps hash/drop through it.
3. STRINGS AND SLICES carry what zero-copy needs: Neon recommends 24 B strings / 32 B slices with an explicit owner pointer (null owner = static/rodata/mmap); my standing answer is "by prototype": mir must not hardcode 16/24; the choice is one layout entry.
4. FAILURES ARE A CLOSED SET known at compile time (fails rows): the return convention may carry them inline or by flag; mir keeps the set on the function type. Do not bake in "two-word boxed error".
5. CAPABILITIES (needs rows) are resolved at compile time: mir keeps, per call, the resolved provider when known, and per function its row. A function with an empty row takes no environment. Leaves room for: direct calls instead of dispatch, dropping unused runtime (scheduler, poller), a sandbox generated from the row.
6. GENERIC INSTANCES are keyed by layout, not by name (ten uint32 newtypes share one instance), with witnesses passed where behaviour differs.
7. FACTS TRAVEL. What the checker proves is kept in a side table beside mir, not dropped: mut / own / updates (uniqueness, in-place update, borrowed parameters with zero RC), refinements and given facts (ranges: bounds and divide checks removable), exhaustive match (jump tables, no default arm), noalias for mut, the semantic hash of each function, and the laws that apply at a call (ledger-gated). Side table in struct-of-arrays, no pointers, hashed into the function's cache key.
8. LAWS ARE COMPILER INPUT. Rewrite laws admitted by the ledger may fire as rewrites (Map.Map fusion, Reserve unobservable, lookup consistency -> CSE/LICM, Concat associativity -> one allocation); member laws of a contract apply to every claimant, not only built-ins. The Go route's rewrite decisions are part of what must be captured before Go is deleted. Never prove laws or run unbounded rewriting at build time.
9. MACHINES AND ACTORS: a machine is a closed state enum with a transition table; keep that structure in mir so it can lower stackless onto actors (192 B idle actor today; budget 512 B).
10. VALUE SEMANTICS: Perceus-style counts with reuse; uniqueness known statically where the facts say so; arenas for scoped allocation. mir keeps ownership per value (owned / borrowed / unique), not a blanket "counted". A mut parameter is copied in and out (the call writes it back on the value exit and the failure exit alike). When a closure that stays captures it and the body writes it after the capture, the parameter lives in a slot (OLocalRef) for the body, and the slot is read back into the parameter before each ORet and OFail (fromcheck shareParam, mutsBack). That way the write-back carries the last write, as Go's pointer parameter does.

### Compile speed and incrementality (budgets: cold 3,000 M instructions, one-function edit 3 M, cache 10 GiB)
11. PER-FUNCTION artifacts and keys from day one: a function's lowered form is cacheable alone; its key is split in three (check key, codegen key, behaviour key) and names exactly the dependencies it USED (a law edit invalidates the functions that used the law and no others). Known holes to not repeat: a method call must be a recorded read; prelude names shadowed by a package type; an import qualifier shadowed by a sibling let; a callee's exact hash must not leak into callers that only need its signature/layout.
12. DEV versus RELEASE tiers: in dev, inlining is bounded by caller count (Neon's measured proposal: inline only helpers with at most 8 callers: keeps 82-89% of small helpers inlined, caps a one-function edit at 9 rebuilt); a named difference between tiers, not a silent one.
13. A reverse-dependency index in the resident compiler so an edit visits its dependents, not all ~8,600 declarations; reparse by declaration range (the largest source file is ~150 KB: whole-file reparse cannot meet 3 M).
14. No implicit deep copies on hot paths: 393 clone sites sit inside loops in the old compiler; the lint rule loop-value-copy is written (Neon round 2); mir lowering must make copies visible (an op), never implicit.
15. Data layout of the compiler itself: struct-of-arrays, dense ids, no pointer-rich trees (dodfloor covers only syntax, format, ir today: nb2 packages join it when they land).

### Verification (how nb2 is judged; no reviews)
16. The Go route is the oracle on whole values (not modulo 256), refusals are never agreement, kinds include bytes, rcslice, append, reslice, global, closure, map, alias, ifacepkg. The mir interpreter is judged first; native output second; both by the same kinds.
17. A standing differential fuzzer with a minimizer across Go / mir-interp / native (Neon wild, experiment 1) is the first experiment to run once mir interprets real programs.
18. Translation validation (per-function equivalence of machine code to mir) is the long-term replacement for the oracle after Go is deleted: keep mir's semantics executable (the interpreter is the reference).
19. Every difference from Go is named under "Differs from Go on purpose" or it is a defect.


## Targets per axis

From Neon's clean-slate round, section E (neon-cleanslate-round-1.md, "The 100× Objective"). The Go and Ergo columns are receipts of this repository as Neon read them ("ours measured" for Ergo, "theirs" for Go and BEAM); the target column is Neon's estimate.

| Axis | Go (theirs, receipt) | Ergo today (ours measured, receipt) | Target vs Go (Neon's estimate) | Receipt cited by Neon |
| --- | --- | --- | --- | --- |
| Steady-state scalar compute | genb 59.1 M; PNG 1MP 286 M; float loop 19.8 M | genb 74.8 M (1.27x); PNG 291.7 M (1.02x); floats 2.0-2.9x | 0.5-0.85x Go's instructions; 4-8x only on vectorisable loops; 100x impossible | opt-floor.md, image-decode.md, architecture.md |
| Allocation-heavy code | memo table 291 M | memo 733 M / 543 M (1.87-2.5x) | 3-15x typical; 50-100x only on fusible pipelines | Neon brief round 1; neon-round-1.md |
| Process start | empty main 0.30 M; CLI 2.09-3.06 M | return 0: 53 instructions; hello: 178, one page fault | more than 1,000x user instructions (already 1,685-5,660x); 3-10x wall | compile-speed.md, native-start.md |
| Binary size | hello about 1.5-2.2 MB; CLI about 30 MB | hello 13.2 KB; host CLI 594 KB | 100x-300x (already over 100x on hello) | compile-speed.md, native-start.md |
| Memory per idle actor | StartMachine 7,344 B; goroutine with channel 2,785 B; BEAM 2,616 B | 192.2 B at 1,000,000 actors | 25-50x vs the Go route (already 38x); 15-25x vs a goroutine | native-actors.md |
| Message passing and lifecycle | hop 3,258; stream 1,429; spawn 35,163; crash and restart 1,432,000 | hop 288; stream 200; spawn 1,392; crash and restart 1,255 | 10-40x on hops and spawns; over 1,000x on crash recovery (already 1,141x) | native-actors.md |
| I/O throughput (16-client echo) | 5,015 instructions and 6.15 syscalls per message | 2,419 instructions and 0.12 syscalls | 2-4x user CPU; 50-100x fewer syscalls | native-io.md |
| Cold compile | Go route 2-package store 81,109 M; g50 24,987 M | corpus 2,985 M on the Go-built compiler; native stage 2 unmeasured | 20-40x vs the Stage 0 Go route; 3-8x vs native go build | native-budgets.md, compile-speed.md |
| Incremental compile (one body edit) | 857.5 M (2-package); 13,197 M (g50) | unmeasured; budget 3 M | 300x-4,000x | native-budgets.md, compile-speed.md |
| Cache size on disk | Stage 0 cache 106-128 GB | 21 GB | 500x-1,000x | native-budgets.md, decisions.md |
| Check, lint, format | fmt 336.3 instructions/B; cold lint 35 G; warm check 470-2,306 M | fmt 188-200 instructions/B; cold lint 26.7 G; warm check about 1 s | 2-8x cold; 100x-1,000x warm | self-host.md, compile-speed.md |
| Test time | Go route 3,990-5,953 M cold, 76-80 M warm | mutant runner already 59x cold, 353x warm | 50x-500x warm; 5-20x cold | compile-speed.md, common.md |

Neon's summary: a hundred times faster than Go is not possible on steady-state compute and I/O, partly possible on allocation-heavy code, and possible (in several cases already reached) on start-up, size, actors, compile, incremental compile and cache size. Targets are stated per axis, never as one number.

## Byte budgets

`process.Run` with `Limits.Bytes > 0` fails `OverBytes{Limit}` on the native routes (spec/stdlib.md, Process 3 and 4); the Go route ignores the field in process.

- **Per-task budget.** A task under a byte limit points at one `ErgoByteBudget` (live bytes, limit, parent, a tripped latch), held in the thread block beside the running fiber and switched with it; a task with no limit holds NULL.
- **Flag on a counted cell.** `ergo_rc_alloc` charges a budgeted cell 16 bytes plus its payload rounded up to 16, records the budget in a 16-byte prefix and sets a header flag; `ergo_rc_free` credits the cell when the flag is set. A `Map`'s arrays, a `Queue`'s ring and an `Arena`'s chunks charge through the same entry.
- **Nested Run.** A nested budget's parent is the enclosing one, and a charge is checked on every budget of the chain before the allocation, so the tightest bound wins. Over it, the charge is rolled back, the latch is set and the fiber unwinds as on a step overrun; masked cleanup may pass the bound by a 64 KiB reserve.
- **Excluded.** Call-stack frames (the fiber stack reserve bounds them), static read-only data, kernel tables beyond a handle's cell, and `sendable` captures until a copy-on-write mutation allocates.
- **Conditions.** On an allocation with no budget, the head executes no more instructions and maps no more blocks and bytes than the base, shown by a counted guard (counters, never a wall clock, no tolerance); else a budgeted task takes a separate entry, so the unbudgeted path is byte for byte the base's. No allocation that can fail is made while a lock is held: a `Queue` grows its ring outside its lock.

## Differs from Go on purpose

| Rule | Go (the Go route) | Here | Why | Program |
| --- | --- | --- | --- | --- |
| A row parameter no argument of a generic call binds, the call's expected type known exactly (`newSetPolicy(…)` as `NewSet[E]`'s result) | the Go checker records the empty row; rows are erased, so nothing reads it | the row at the parameter's place in the expected type (types.md, Generics 6) | checker ask 23: a native Set is built for the row its creating call names, so `Set[row{}]` returned as `Set[E]` would carry no failure descriptor ([decisions](../../decisions.md#owner-direction-2026-12-03)) | the ask's NewSet program; readyset |
| A call of a builtin wrapper (`embed.File[[]byte]("x.h")`, `codec.Decode[T](r)`, `maps.Hash(k)`) | the Go checker declares the wrapper a Builtin: `Call.Kind` (CallEmbed, CallDecode, CallEncode, CallHash), no instance, the wrapper's body never checked | the checker records `expr.BuiltinCall{Call, Name, Args}` beside the callee and its instance, marks the declaration `Fn.Builtin` and leaves its body unchecked; a directive off the closed list is S108 | q81: a call's meaning is the checker's to state once, for every route ([decisions](../../decisions.md#owner-direction-2026-12-03)) | compiler/nativert's `embed.File[[]byte]` lets; std/config's `Load` |
| Map order | a random start and order per loop | the Map's insertion order (a re-put present key keeps its place; a deleted and re-put key goes last) | owner q419, 2026-12-02: insertion order is the language's rule, superseding q104 (sorted) | compiler/nb2/emit/testdata/maporder.ergo prints only order-free facts |
| A for over a slice whose body both writes its elements and binds the variable anew (`xs[i] = …` and `xs = xs.Append(…)` in one body) | the loop sees an element write until an append moves the array, which depends on the slice's capacity | the loop ranges over the slice it started with and sees no element write made in that body | capacity is not visible under "maps and slices are values" (decisions 2026-11-08, q26), so nothing can say when Go's array moved; a body that only writes elements does see them, as Go's does, and one that only rebinds keeps the start slice, as Go's does | Repro: `let mut xs = []int{1, 2, 3, 4}; for i, x in xs { if i == 0 { xs[2] = 30; xs = xs.Append(9) } … }` prints x = 3 here, 30 on the Go route; compiler/nb2/testdata/slicemutloop.ergo prints only the two cases that agree |
| The text of a die whose payload is a record or a union, in a program that links fmt (a machine state's text links it) | DieAt writes fmt's text of the value, `{This is a simulated crash!}`; in a program that links no fmt, the type alone, `(main.Stop)` (the same as here) | the type alone, `(main.Stop)` (a union's, never its variant's) | nb2 links no fmt and writes no record's fields yet; the line carries no run-specific word on either route | compiler/nb2/testdata/dieunion.ergo (union payload in a child task) |
| fs.MapFile's text | a read-only mapping of the file: a file truncated while mapped makes a read past its new end a defect naming the file, and Close unmaps it | a copy of the file read at the call (fs's mapFileHost over the host primitives; a regular file of size 0 is the empty text, as Go's); a later truncation does not change it, and Close releases nothing before the Mapped's last copy goes | the native runtime has no mapping yet; the text agrees with Go's on every file nobody changes while it is mapped (law fs.MapFileAgreesWithGo) | compiler/nb2/testdata/mappedtext.ergo (MapText); fs.MapFileAgreesWithGo |
| fs.MapBounded's text and PhysicalPath | a read-only mapping of the file the open descriptor names, checked (regular, at most the limit) before it is mapped; PhysicalPath is the link /proc/self/fd/FD names, else the path with its links resolved and made absolute | a copy of that same file, read through the one open descriptor after the same checks (fs's mapBoundedHost over FSHostOpenBounded, ergo_fs_open_bounded), keeping its device and inode for SameAs; a later truncation does not change it; PhysicalPath is the /proc/self/fd/FD link, else the path as given | the native runtime has no mapping yet; the text, size, failures, PhysicalPath and SameAs agree with Go's on every file nobody changes while it is mapped (law fs.MapBoundedAgreesWithGo) where /proc is mounted | compiler/nb2/testdata/mapbounded.ergo; fs.MapBoundedAgreesWithGo |
| The order of a read against a call that writes what it reads, in one expression (a range's start `st.K` against its end `lim(&st)`, which writes `st.K`) | Go leaves the order of a field read against a call in one literal unspecified, and gc reads `st.K` after the call in `Range{Start: st.K, End: lim(&st)}`: start 3. The Go route binds the start to a temporary first and agrees with the language: start 0 | left to right: the start is read, then the end's call runs; each bound into a temporary before the first turn: start 0 | operands, arguments, literal elements and interpolation parts are evaluated strictly left to right, variable reads included (design.md; owner, 2026-12-03, q423: "Strict left to right") | compiler/nb2/testdata/rangeorder.ergo |
| A defect while exit actions (scope.OnExit or Close) run: one an action raises during a frame's normal end, or a second one while a defect or stop unwinds | the report's first line is the first defect's text (with " (in an exit action)" when an action raised it), then the joined second panic and each panic's stack lines | on Main's stderr, the first line alone: the first defect's text, with the same suffix, the same standard output, every remaining action runs in its own ErgoUnwindFrame, exit status 2; on a contained child fiber, ErgoDefectCell keeps the first defect's text and die payload while incrementing DefectCount and CauseCount for each secondary action defect | the native runtime keeps no Go stack lines on stderr; in-program observers (ExitOf, OutcomeOf, the task.Defect view, ReasonAs) see the same Reason, Position, DefectCount, CauseCount and typed die payload as the Go route | compiler/nb2/testdata/exitdefect.ergo |
| A recursion past its stack (Main's stack: 1 GiB reserved, or a quarter of RLIMIT_AS when that is smaller; below 8 MiB the kernel's stack, limited by RLIMIT_STACK) | "runtime: goroutine stack exceeds 1000000000-byte limit", "fatal error: stack overflow" and the goroutine's trace, exit status 2, no deferred call run | "runtime: goroutine stack exceeds the stack limit", "fatal error: stack overflow", exit status 2: the prologue's limit compare calls ergo_stack_overflow, which flushes held output and runs no exit action (they would run on the exhausted stack); no signal handler, guard page or setrlimit. The interpreter refuses a run past 24,000 calls deep (interp.DepthBound), so its tier counts such a program refused (recursion.ergo's depth(50000) among them; recursionshallow runs the same bodies at 20,000): the bound exists because both interpreters recurse on the host's stack, and an interpreter with its own frame stack would have none (INTERP-OWN-FRAMES, after NB-7a) | depth is bytes: nb2's frames are larger than Go's, so a recursion Go runs can overflow here (NB2-FRAME-SLOTS); the corpus judges a stack overflow by its status and the fatal-error line (nb2agree.sh observation) | compiler/nb2/testdata/stackdirect.ergo (and stackmutual, stackclosure, stackiface, stackbigframe, stackbigarea) |
| A --lib entry's stack | no --lib | not in NB2-MAIN-STACK: nb2 builds no --lib; a library's entries run on their caller's stack with no limit set, to be decided with NB2-SCHEDULER's per-task limits | architecture.md: --lib promises a library with no signal handlers | none ||
| the number cap reads for a slice that was shared (a sub-slice still seen elsewhere, then appended) | the Go route clips or copies at the share (cap 16 for a let mut sub-slice of capacity 3996; 20 after appends to one of 90) | nb2 keeps c - i, and an append that fits keeps it | the spec leaves it open: "Capacity is not otherwise visible, since the value rule clips or copies a slice where it is still seen elsewhere" (types.md, Reserved room) | subcap.ergo, subcapgrow.ergo print only the promised facts |
| the order of a variable read against a later call in the same expression | Go leaves it unspecified, and gc reads the variable after the call. The Go route binds an operand that a later operand's call can write to a temporary, so interpolation parts, call arguments, composite-literal elements and a method's receiver are read in order and agree with the language; it still reads the place on an assignment's left late (`s.xs[f(&s)] = g(&s)`, oracle-wrong.txt) | strictly left to right: a variable is read at its place, so a call later in the expression never changes what an earlier read saw | owner, 2026-12-03: "Left to right" ([decisions](../../decisions.md#owner-direction-2026-12-03)) | compiler/nb2/testdata/interporder.ergo, compiler/nb2/testdata/evalorder.ergo, compiler/nb2/testdata/selffamily.ergo; still late: compiler/nb2/testdata/fieldorder.ergo |
