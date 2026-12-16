implementor nativert-darwin-scheduler-runs-a-spawned-fiber r1: ready /Users/cvr/.local/state/opencode-ember/scratch-ergo-build-on-a-mac-runs-hello/REPORT.md
Digest: fixed darwin/arm64 scheduler spawned tasks by loading the ErgoThreadBlock pointer from its pthread TSD slot in a64TsdHead; exposed TaskLimitSteps to darwin emitted code and recorded a joined task fiber's OverSteps/Stopped status in the task cell; DarwinArm64SpawnedTaskRunsAndJoins is green (red at base), parent hello and batch 64 thread-block tests pass, three emit ledger rows are fresh killed; the shared status fix is the last commit on the branch for the Linux owner; linked is stale.
Head: 2c0b465bafcdbdac01999753334cbf5c07943168
Checks: BRIEF-66 Done base exit 1 (missing DarwinArm64SpawnedTaskRunsAndJoins in compiler/nb2/emit), head exit 0 (ok/PASS 1 tests); parent hello Done exit 0 (native exit 0, Go route exit 0); DarwinArm64PrologueReadsThreadBlockAndRuns exit 0; lint + fmt --check exit 0; mutants -check-apply exit 0; fresh rows exit 0 (mutants: 3 judged: 3 killed); nativert-prebuilt -check -target darwin/arm64 exit 1 only live digest (expected); residue exit 1 on pre-existing cmd-ergo dispatch duplicate (outside Writable)

## Merge round

Merged origin/wf10-keep/trial 2d04072226 into ember/ergo-build-on-a-mac-runs-hello (was 1a1246c335) as 54a3f806ea. Conflicts:
- compiler/testexec/plan.ergo: took the trial side whole: ValidatePlatform("") is `return try DefaultPlatform(os.Current())`; the old darwin special case is gone.
- compiler/objfmt/machoexec.ergo: took the trial side whole at the merge; carried over only what hello's Done needs, each in its own commit below.
- compiler/ergo.cases and compiler/cmd/ergo/testdata/mutants.json: union of both sides (our darwin row kept).
- The three derived files (compiler/nativert/prebuilt_darwin_arm64_live.ergo, internal/linked/generated.sum, internal/linked/obs/obs.go) did not conflict; after the merge each is byte-identical to the trial tip (git diff 2d04072226 -- <file> empty) and none was committed from this Mac. linked is stale.

DefaultPlatform value on this Mac: `DefaultPlatform(os.Current())` returns `darwin/arm64` (os.Current() is darwin/arm64; testexec DefaultPlatformIsTheHostsForEveryKnownHost and DefaultPlatformIsTheOneItRunsOn both pass). No red of 29fdee71b2.

Carried over onto trial's machoexec.ergo structure and names (its own commits, each naming the failing hello step):
- 136943c1d4 fix(objfmt): Mach-O link resolves bare runtime references against underscored definitions — hello link refused "import: input 0: undefined symbol ergo_rt_init is not one this linker binds from libSystem"; machoSymAlias lets undefined references, import classification and archive reachability fall back to the toggled spelling; defs stays exact for duplicate detection.
- e7e67912bd fix(objfmt): archive reachability keeps definitions of weak undefined symbols — hello link would encode a branch to weak ergo_sleep to address 0 (disp does not fit) because the new stack-grow runtime reaches ergo_std and the archive rule skipped weak references; it now keeps the defining input. This also restores trial law MachOPrebuiltRuntimeLinksWellFormedImage at the merge head.
- 196fca5ff4 fix(objfmt): mark MH_HAS_TLV_DESCRIPTORS so dyld initializes TLV descriptors — hello run aborted in _tlv_bootstrap_error during ergo_rt_init; header flag set when __thread_vars is present and descriptor key/offset words zeroed after relocations.
- 3d06d3c820 fix(objfmt): slide absolute data addresses through an LC_DYLD_INFO rebase stream — hello run segfaulted reading 0x100014000 (an unslid preferred data address); width-8 absolute relocations outside __thread_vars join a rebase stream at the head of __LINKEDIT, with LINKEDIT offsets shifted past its reserve and LC_SYMTAB symoff 8-aligned.
- f34e0fbbcc fix(objfmt): lay __DATA file-backed sections before zero-fill ones — file-backed data after a bss section landed at a vmaddr its bytes never mapped (hello segfaulted in ergo_rt_init reading the TLV descriptor as zero); file-backed sections lay out first with vmRel = fileRel, then zero-fill in vm space past the file end.
- e5325ba62d fix(objfmt): align __thread_vars to 8 in the Mach-O exec layout — clang writes align 1 but a TLVP pageoff ldr needs the descriptor 8-aligned.
- fcf21b6cdd fix(objfmt): bind libSystem imports before bare-namesake alias spellings — the start object's bare write stub and runtime _write aliased each other (recursion); libSystem imports bind at their stub before alias fallback, and an alias only counts as defined when the name is not a libSystem symbol.

Kept from the trial unchanged (not carried): trial's arm64 reloc names Arm64RelocTlvpLoadPage21 / Arm64RelocTlvpLoadPageOff12 and named section/kind constants (no bare 8); trial's machoExecRelaxLdrAdd relaxes GOT-loads of defined symbols to ADRP+ADD, and hello links and runs with that relaxed form, so no synthesized GOT slot was carried over and no symbol needed one.

Checks at merge head fcf21b6cdd:
- hello Done (BRIEF.md, Darwin-arm64, self-hosted $d/ergo build of examples/native-hello, codesign -v, native run vs bin/ergo run Go route): exit 0; "native exit 0, Go route exit 0"; both print "hello from native ergo", cmp clean.
- cd compiler && ../bin/ergo test --fresh ./objfmt ./testexec: exit 0; objfmt PASS (98 tests) including MachOPrebuiltRuntimeLinksWellFormedImage proved (all 2 cases); testexec 25 tests pass.
- BRIEF-64 Done law test: ../bin/ergo test --fresh -k "(^|[.])DarwinArm64PrologueReadsThreadBlockAndRuns$" ./nb2/emit: exit 0, "ok DarwinArm64PrologueReadsThreadBlockAndRuns", PASS (1 tests).
- ergo fmt --check compiler/objfmt/machoexec.ergo: already formatted.
Do NOT regenerate the darwin table this round: it was not regenerated; compiler/nativert/prebuilt_darwin_arm64.ergo is as at 1a1246c335 (linked is stale).

## Done

Parent Done (adapted script, scratch path under the unit scratch dir), base 473b5373179ee454d391d348b44fdd7e3ff809ec: exit 1. Last lines: "native exit 1, Go route exit 0"; codesign reported "code object is not signed at all" (empty platform resolved to linux/amd64; the Mach-O was never written).
Parent Done at head 32d66c310f: exit 0. Last lines: "native exit 0, Go route exit 0" and native stdout "hello from native ergo" (byte-identical to the Go route, cmp clean). The build in the Done passes no --platform, so the host default (plan.ergo) is what is proven.

BRIEF-64 Done (grep DarwinThreadBlockSymbol in compiler/nativeabi/thread.ergo, host Darwin-arm64, then the -k test line), base: grep count 0 at both 473b537317 and 821aa80d82 (measured with git show), so the law fails at the grep (exit 1) and the test did not exist. NOT SCREENED by the root at its base; measured here.
BRIEF-64 Done at head: exit 0. Last lines: "ok DarwinArm64PrologueReadsThreadBlockAndRuns", "PASS (1 tests)".

## Also green (exit codes at head unless noted)

Parent:
1. lint ./cmd/ergo && lint ./nb2/backend && lint ./nb2/emit && fmt --check ./cmd/ergo ./nb2/backend ./nb2/emit: exit 0 (full line measured 0; at head re-measured lint cmd/ergo+backend exit 0 and lint nb2/emit exit 0 after the test-file move).
2. test --fresh -j 2 ./cmd/ergo ./nb2/backend ./nb2/emit: exit 0 at head ("PASS (165 tests)" per package run, PARENT2HEAD:0). First run at 6850cd5d88^ was exit 1: law BuildWritesOnlyTheDirectBackendsImage refuted on this Mac because empty platform became darwin/arm64 while its verdict used Direct.Build (linux/amd64); fixed by making the verdict resolve the same host platform (6850cd5d88) and committing the new tapes (198db13a1c).
3. go run ./scripts/mutants -check-apply compiler/cmd/ergo: exit 0 ("0 rows do not apply").
4. fresh mutant cmd-ergo-darwin-: exit 0, "mutants: 1 judged: 1 killed", killed only by compiler/cmd/ergo:law:BuildPlatformPicksItsRuntimeAndMachine.
5. go run ./scripts/residue: exit 0 (after the objfmt row anchor repair below; first run found that row not applying).
6. Done line: exit 0 (above).

BRIEF-64:
1. lint ./nativeabi && lint ./objfmt && lint ./nb2/emit && fmt --check: exit 0.
2. test -k "(^|[.])(ThreadFormHolds|NativeForDarwinArm64IsASignedWellFormedImage|DarwinArm64PrologueReadsThreadBlockAndRuns)$" ./nativeabi ./nb2/emit: exit 0.
3. go run ./scripts/mutants -check-apply compiler/nb2/emit: exit 0.
4. go run ./scripts/residue: exit 0 (same run as parent 5).
Fresh emit mutant: exit 0, "mutants: 1 judged: 1 killed", emit-darwin-prologue-uses-linux-tpidr-el0 killed by compiler/nb2/emit:DarwinArm64PrologueReadsTPIDRROInBytes.
Fresh signature-row mutant (after anchor repair): exit 0, killed only by compiler/objfmt:law:MachOExecutableIsWellFormed.
go run ./scripts/linked: exit 0 after the last source commit; its rewrite committed as 6d4d16548c. (First linked run failed: entry.ergo referenced test-only testExeMode/onEmitHost; fixed by moving the darwin tests to darwin_test.ergo, e71efaad75.)

## Ledger rows added

- emit-darwin-prologue-uses-linux-tpidr-el0 — file compiler/nb2/emit/frame.ergo, decl limitInto, from the LoadThreadTSD darwin line to the LoadThread (TPIDR_EL0) line. Killers: compiler/nb2/emit:DarwinArm64PrologueReadsTPIDRROInBytes (fresh kill measured) and compiler/nb2/emit:DarwinArm64PrologueReadsThreadBlockAndRuns.
- cmd-ergo-darwin-links-the-linux-runtime — file compiler/nb2/backend/backend.ergo, decl prebuiltFor, from nativert.PrebuiltDarwinArm64() to nativert.PrebuiltLinuxArm64(). Killer: compiler/cmd/ergo:law:BuildPlatformPicksItsRuntimeAndMachine (fresh kill measured, killed only by it).

## Assumed (outside-Writable commits, each its own small commit, for root ruling)

- compiler/testexec/plan.ergo c324d129b6: empty platform maps to darwin/arm64 only on a darwin/arm64 host (os.Current OS/Arch); every other host keeps linux/amd64.
- compiler/cmd/ergo/build_cmd.ergo 0535e60709: BuildPlatformPicksItsRuntimeAndMachine gains the darwin/arm64 case (Mach-O magic + LC_BUILD_VERSION platform 1) and the refusal substring becomes "linux/amd64, linux/arm64, darwin/arm64 only, not windows/amd64".
- compiler/cmd/ergo/build_cmd.ergo 6850cd5d88: nativeVerdictOf (used only by BuildWritesOnlyTheDirectBackendsImage) builds its verdict for the platform ValidatePlatform("") resolves, via backend.BuildFor, so the law holds on darwin hosts too.
- compiler/objfmt/amd64model/model.ergo + emit.ergo 49030b4e64: model emitter records LoadThreadTSD/CountStepTSD as NotRun (it must implement the grown Emitter interface).
- compiler/nb2/emit/model_equiv_test.ergo f717b018c0: mutModelEmitter forwards both TSD ops.
- compiler/nativert/prebuilt_darwin_arm64_live.ergo: committed alongside prebuilt_darwin_arm64.ergo in each table regeneration (same script output; the pair must not disagree).
- compiler/objfmt/testdata/mutants.json 32d66c310f: pre-existing row objfmt-macho-executable-signature-before-sizeofcmds re-anchored to include the TLV-flags Put32 line this unit added between its from-lines; mutant semantics unchanged, fresh kill re-measured.
- compiler/ergo.cases 198db13a1c: tapes written by the green runs for the changed build laws.

## Trial merge and decode

Own decode.ergo commits were dropped and owner unit 00ee5b9d20 merged (5e915006b8); per the root's later change that was undone: rebased --onto 654d7c421e 5e915006b8 HEAD, force-pushed with lease, restored head then 6470bd821b. Nothing of that merge remains except through the trial merge below.
At the next clean point the lane was committed (head 7a7702620e), origin/wf10-keep/trial fetched and verified at 8f98ffff61d30738dcb9831c9f7f81d0c6f377f3 (merge-base --is-ancestor: AT_OR_PAST_TIP), and that tip merged once (1807418774). One conflict, only in compiler/objfmt/decode.ergo, machoRelocTypeValid: my lane had Arm64RelocUnsigned...Arm64RelocGotLoadPageOff12, rType == uint32(8), rType == uint32(9), Arm64RelocAddend in the flat chain; the trial restructured to an arm64 branch using Arm64RelocTlvpLoadPage21/Arm64RelocTlvpLoadPageOff12. Took the trial's decode.ergo whole file, as instructed. No other file conflicted; both new ledger rows survived the auto-merge. Post-merge: go run ./scripts/nativert-prebuilt -check -target darwin/arm64 exit 0, no regeneration needed.
d95eb6c055 (callC x8 sret) needed no separate merge: git merge-base --is-ancestor d95eb6c055 HEAD is true via the trial. The misbehaviour that had pointed at it — a spawning program's bump fiber never running on darwin/arm64 — persists with the x8 fix in tree (CLI taskspinstarter hangs on its spin; sample shows ergo_steps_trap cycling on the main thread, no bump progress), so it is a scheduler-on-darwin defect, not the call ABI; see Left.

## libSystem list derivation

The 108-name libSystemSymbols list in compiler/objfmt/machoexec.ergo is every undefined symbol of the prebuilt darwin/arm64 objects that no input defines and that is not _ergo_*: for each object, nm -u <obj> (undefineds) minus nm -g <obj> defined (T/S/D/B/C), sorted (script kept at scratch gen-libsystem.js).

## Prior art

Gleam compiles to Erlang/Javascript and ships native executables through the host Erlang toolchain (escript/release assembly), never by writing its own Mach-O.
ReScript compiles through OCaml (BuckleScript to JS, ocamlopt for native), so Mach-O signing and layout are the platform assembler's problem.
Elixir rides the BEAM: mix release copies the OTP runtime and delegates signing to OS tools (codesign/notarize), not to a hand-written linker.

## Batch 66 cause (measured before fix)

Cause sentence: on darwin/arm64 a task spawned with task.Go never runs because `a64TsdHead` in compiler/objfmt/arm64emit.ergo computes x16 = (TPIDRRO_EL0 & ~7) + _ergo_darwin_tb_offset, the address of the pthread TSD slot that holds the ErgoThreadBlock pointer, but never loads the block pointer through that slot (Go's load_g does `MOVD (R0)(R27), g` after adding the slot offset); every emitted CountStepTSD/LoadThreadTSD therefore reads the slot array instead of ErgoThreadBlock.sched (steps_remaining/stack_limit), the prologue step count reads a zero neighbouring slot word, decrements it to -1 and calls ergo_steps_trap before the function's Enter saves x30; x30 is clobbered, Enter then saves the trap return address as the frame's lr, and Leave returns into the middle of the routine's own prologue, so the wrapper re-enters its body and loops ergo_ref_new (via the clobbered return) without bound — millions of ref_new calls, about 12 GiB resident, the slot memory kill and this morning's OOM restart — and never reaches task.Go or the scheduler cell.

Evidence (probe source compiler/nb2/testdata/taskspinstarter.ergo, binary scratch-ergo-build-on-a-mac-runs-hello/probe28/spinbin built at d418d004f0 with temporary traces): scratch-ergo-build-on-a-mac-runs-hello/lldb-out.txt shows after two yield/pick probes only repeated [dbg ref_new] ret=100000a14 desc=100023098 and [dbg alloc] sz=38 (probe caps at 6/40), never [dbg task_go], [dbg task_spawn], [dbg cell], [dbg taskfiber], [dbg spawn]; scratch-ergo-build-on-a-mac-runs-hello/spin-sample28.txt has 1383 main-thread samples all in ergo_ref_new/alloc/memset; scratch-ergo-build-on-a-mac-runs-hello/spin28.asm shows the only call site of the NewRef wrapper 0x990 is 0x844 in Main's body at 0x82c. Not rerun unchanged (would flood memory again).

Neither Batch 64 law observed the missing load: `DarwinArm64PrologueReadsTPIDRROInBytes` only scans emitted bytes for `mrs` TPIDRRO_EL0 and never executes them, and `DarwinArm64PrologueReadsThreadBlockAndRuns` runs only a guard-only program and a bump on `ergo_darwin_call_on_thread`, neither of which carries an `ergo_task_spawn`/`ergo_set_spawn` marker, so no `CountStepTSD` ran and the guard compared against the zero slot word still passed.

## Batch 66 shared step-limit path (before the shared commit)

The same step-limit case behaves identically on Linux: `compiler/nativert/ergo_task_fiber.c:373-388` (`ergo_task_join`, unconditional shared code, no `__APPLE__` arm) calls `ergo_join` and discards `res.status` except `ERGO_FIBER_STACK_OVERFLOW`; `compiler/nativert/ergo_task.c:340-353` (`ergo_task_exit`, also unconditional shared code) reads only `k->tag` and returns status 0 or 1, so a fiber that ends with `ERGO_FIBER_OVER_STEPS` leaves the cell as Done(0), and the skipped `ergo_task_fiber_main` cleanup leaves `live_tasks` at 1, so the counted run prints its output and then exits 2 with `fatal error: all goroutines are asleep - deadlock!`. This Mac cannot execute a Linux ELF to run it, so the measurement was native darwin (scratch case3int binary: stdout `44`, exit 2) and the shared line-by-line code is identical for Linux.



Fixed in shared commit `2c0b465baf` (LAST on the branch, message starts `shared:`); prebuilt_linux_*.ergo are not writable from the Mac and must be regenerated on Linux. The emit ledger row `emit-darwin-task-status-drops-oversteps` is in that commit.
## Batch 66

Unit NATIVERT-DARWIN-SCHEDULER-RUNS-A-SPAWNED-FIBER, branch `ember/nativert-darwin-scheduler-runs-a-spawned-fiber`, base `1a1246c3357dd3dedd800de988901b764c7618d3`, head `2c0b465bafcdbdac01999753334cbf5c07943168`.

Cause sentence: on darwin/arm64 a task spawned with task.Go never runs because `a64TsdHead` in compiler/objfmt/arm64emit.ergo computes x16 = (TPIDRRO_EL0 & ~7) + _ergo_darwin_tb_offset, the address of the pthread TSD slot that holds the ErgoThreadBlock pointer, but never loads the block pointer through that slot; every emitted CountStepTSD/LoadThreadTSD reads the slot array instead of ErgoThreadBlock.sched, the prologue step count reads a zero neighbouring slot word, decrements it to -1 and calls ergo_steps_trap before Enter saves x30, clobbering x30 so the wrapper loops ergo_ref_new without bound and never reaches task.Go (the full pre-fix probe evidence is in "Batch 66 cause" above). The three fixes are: the darwin thread-block load in `a64TsdHead` (commit `9139da2a9a`), the darwin-only TaskLimitSteps wrapper and the self-hosted test (commit `85d7f26f60`), and the shared joined-task OverSteps/Stopped status and cleanup fix (commit `2c0b465baf`, last, starts `shared:`).

Done law (BRIEF-66, Darwin-arm64):
- base `1a1246c3357dd3dedd800de988901b764c7618d3`: exit 1; last line `missing DarwinArm64SpawnedTaskRunsAndJoins in compiler/nb2/emit` (test does not exist; the base case-1 program never prints and loops in ergo_ref_new/alloc/memset as the cause evidence records).
- head `2c0b465bafcdbdac01999753334cbf5c07943168`: exit 0; `ok DarwinArm64SpawnedTaskRunsAndJoins`, `PASS (1 tests)`.

Each also-green line at head:
- Parent Done ERGO-BUILD-ON-A-MAC-RUNS-HELLO (BRIEF.md): exit 0; last lines `native exit 0, Go route exit 0` (native hello and bin/ergo run Go route equal).
- `DarwinArm64PrologueReadsThreadBlockAndRuns`: exit 0; `ok DarwinArm64PrologueReadsThreadBlockAndRuns`, `PASS (1 tests)`.
- `cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo fmt --check ./nb2/emit`: exit 0; `./nb2/emit: no diagnostics`, `already formatted nb2/emit/darwin_test.ergo`, `RC=0`.
- `go run ./scripts/mutants -check-apply compiler/nb2/emit`: exit 0; `check-apply: 0 rows do not apply`.
- fresh new rows: `GOMAXPROCS=2 go run ./scripts/mutants -fresh -workers 2 -run '^emit-darwin-(tsd-head|limit-steps|task-status)' compiler/nb2/emit` exit 0; ends `mutants: 3 judged: 3 killed` (log scratch fresh66-head.log):
  - `emit-darwin-tsd-head-drops-block-load`: killed by `compiler/nb2/emit:DarwinArm64CountStepLoadsThreadBlockFromSlot` (fail, 1 run).
  - `emit-darwin-limit-steps-wrapper-noop`: killed by `compiler/nb2/emit:DarwinArm64SpawnedTaskRunsAndJoins` (fail, 1 run; table regenerated from mutated C).
  - `emit-darwin-task-status-drops-oversteps`: killed by `compiler/nb2/emit:DarwinArm64SpawnedTaskRunsAndJoins` (fail, 1 run; table regenerated from mutated C).
- `go run ./scripts/nativert-prebuilt -check -target darwin/arm64`: exit 1, expected red only on the live digest: `compiler/nativert/prebuilt_darwin_arm64_live.ergo does not hold the live SHA-256 of the declared darwin/arm64 sources`; the committed table matches the sources, and live/internal/linked were not regenerated or committed from the Mac.
- `go run ./scripts/residue`: exit 1; after fixing our own `nativert-task-exit-unwritten-failure` duplicate (it occurred twice in ergo_task.c; restructured the status branch), the only remaining output is two pre-existing `compiler/cmd/ergo/testdata/mutants.json` rows (`cmd-ergo-task-runs-still-a-stub`, `cmd-ergo-task-list-still-a-stub`) whose `if first == "task"` from occurs twice in `compiler/cmd/ergo/dispatch.ergo` at lines 420 and 429 (present at `fcf21b6cdd`, outside Writable): `residue: 1 of 53 rules found something`.

Ledger rows added at END of `compiler/nb2/emit/testdata/mutants.json` (all judged fresh; rule texts say Mac-only for the two C/runtime rows, which regenerate the darwin table before their killer):
1. `emit-darwin-tsd-head-drops-block-load` (in commit 9139da2a9a): file `compiler/objfmt/arm64emit.ergo`, decl `a64TsdHead`, from `\ta.a64Put(a64Imm(A64LdrOff, A64X16, A64X16, 0, 3))\n` to `""`; killer `compiler/nb2/emit:DarwinArm64CountStepLoadsThreadBlockFromSlot`; killed (fail, 14 s, 1 run).
2. `emit-darwin-limit-steps-wrapper-noop` (in commit 85d7f26f60): file `compiler/nativert/ergo_os_darwin.c`, from `void ergo_darwin_limit_steps(int64_t n) {\n    ergo_task_limit_steps(n);\n}\n` to `void ergo_darwin_limit_steps(int64_t n) {\n    (void)n;\n}\n`; regenerate `go run ./scripts/nativert-prebuilt -target darwin/arm64`; killer `compiler/nb2/emit:DarwinArm64SpawnedTaskRunsAndJoins` (Mac-only, rule says so); killed (fail, 158 s, 1 run).
3. `emit-darwin-task-status-drops-oversteps` (in LAST shared commit 2c0b465baf): file `compiler/nativert/ergo_task_fiber.c`, from `        ergo_task_note_status(h, 4);\n` to `""`; regenerate `go run ./scripts/nativert-prebuilt -target darwin/arm64`; killer `compiler/nb2/emit:DarwinArm64SpawnedTaskRunsAndJoins` (Mac-only, rule says so); killed (fail, 117 s, 1 run).

Assumed:
- Third case uses the std/task step-limit budget (LimitSteps(4) on a 1,000,000-loop task ends OverSteps; LimitSteps(1,000,000) on a 100-loop task is Done) and prints the results as ints (14) so it does not exercise the separate darwin/arm64 intText aliasing defect (named in Left); the Go route of the same core source with real std/task was measured at 14 with exit 0 (scratch case3verify).
- Case 2 embeds the exact `compiler/nb2/testdata/queuepingpong.ergo` source; Go answer is 506 from `compiler/nb2/testdata/want/queuepingpong.obs`.
- Case 1 uses a 10,000-backedge sum loop (past the 2,000 quantum) and expects 49995000; the test's minimal std/task lowers through the same fromcheck task path.
- Shared C fix commit 2c0b465baf is last on the branch, starts `shared:`, and names the Linux/amd64 path it alters and why Linux tests did not catch it; its prebuilt_linux_* tables need regeneration on Linux by the root.

Prior art (Batch 66):
- Gleam compiles to BEAM or JavaScript: lightweight processes and their reduction-count preemption come from BEAM's scheduler, not a Gleam native runtime.
- ReScript targets JavaScript or OCaml runtimes: concurrency is the host event loop or OCaml threads; its compiler ships no native fiber scheduler or per-task step budget.
- Elixir rides BEAM: processes are preempted by the BEAM scheduler after a reduction budget, limits being VM/process settings; Mix implements no native stack-switching scheduler.

Left (exact):
- `compiler/nb2/emit/func.ergo:43-47` emits `stackGuard`, `countStep` and then `objfmt.Open` on both linux/arm64 and darwin; `compiler/objfmt/emitter.ergo:331-334` Open calls arm64 `Enter` (`compiler/objfmt/arm64emit.ergo:571-573`, `stp x29, x30`) while `CountStep`/`CountStepTSD` (`arm64emit.ergo:216-227`/265) ends with `a.Call(trap)` = `bl ergo_steps_trap`; that `bl` overwrites x30 with the post-trap instruction address before Enter saves it. In `compiler/nativert/fiber.c:351-404` arm64 `ergo_steps_trap` stores x30 at `[sp,#144]` (already bl's return address, not the caller's lr), calls `ergo_steps_slow`, restores x30 and returns; `Leave` (`arm64emit.ergo:581-587`) restores that clobbered value. The same emission path and hazard exist on linux/arm64; no change was made to `compiler/nb2/emit/func.ergo` (root ruling (b)); the Ergo root rules it with the owner of linux/arm64.
- `compiler/nb2/emit` int string interpolation aliases x0 on arm64 (outside Writable, root ruling 5): the original step-limit corpus program with `\(d.Value)` (`limit_steps_over.ergo`) built for darwin/arm64 faults with SIGSEGV 139 at `0x0000000100001758: strb w3, [x0]` (EXC_BAD_ACCESS address 0x23e665d3; scratch case3-lldb.log); `intText` in `compiler/nb2/emit/extern.ergo:227-263` takes `let a = c.regs.args` and `let x = c.regs.rets[0]`, and on arm64 args[0] and rets[0] are both x0 so `p` aliases `x`. linux/arm64 uses the same emitter and arm64 register set, so it emits the same aliased sequence (inferred from shared code; not executable here).
- `ergo_stack_grow_trap` has no linux/arm64 definition (only amd64 C asm and the darwin overflow trap); not in this unit's Writable.
- `internal/linked/*`, `prebuilt_darwin_arm64_live.ergo` and `prebuilt_linux_*.ergo` were not regenerated or committed from the Mac; linked is stale; root regenerates them on Linux. nativert-prebuilt -check is red only on the live digest as expected.
- OverSteps exit-stack cleanup: at join the fix drops the aborted TaskRun body/cell, frees TaskRun and decrements live_tasks, but exit-stack actions and context head of a fiber ended by ERGO_FIBER_OVER_STEPS are not run by the scheduler abort path (not part of BRIEF-66's third case).
- `go run ./scripts/residue` exit 1 on the pre-existing two cmd-ergo rows in `compiler/cmd/ergo/dispatch.ergo:420,429` described above (outside Writable; our own nativert ledger duplication is fixed).

HANDED BACK nativert-darwin-scheduler-runs-a-spawned-fiber 2c0b465bafcdbdac01999753334cbf5c07943168 report at refs/ember-report/nativert-darwin-scheduler-runs-a-spawned-fiber
