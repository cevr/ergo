implementor ergo-build-on-a-mac-runs-hello r2: ready /Users/cvr/.local/state/opencode-ember/scratch-ergo-build-on-a-mac-runs-hello/REPORT.md
Digest: merge round merged wf10-keep/trial 2d04072226 into ember/ergo-build-on-a-mac-runs-hello; plan.ergo takes trial DefaultPlatform (returns darwin/arm64 on this Mac); machoexec.ergo keeps trial structure with seven small carry-over commits for hello's Done; hello Done and BRIEF-64 Done exit 0; ergo test ./objfmt ./testexec exit 0; darwin table not regenerated (linked is stale).
Head: fcf21b6cdd8652f19ae12dd7e7f3c534f34b4aa1
Checks: merge hello Done exit 0; BRIEF-64 Done test exit 0; ergo test --fresh ./objfmt ./testexec exit 0 (objfmt PASS 98 tests)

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

## Left

- Scheduler task path on darwin/arm64: a spawning program's bump task never runs to its ref write (measured: CLI taskspinstarter binary hangs spinning; sample shows steps_trap cycling, main thread only). The BRIEF-64 second-thread test therefore uses ergo_darwin_call_on_thread (new ErgoThread, joined synchronously; bump's emitted prologue is still the first emitted code on that thread, after thread_entry's eager block take). Waits on a darwin scheduler unit.
- CountStepTSD on a worker thread is not exercised by a running test: with no spawn ins the program's steps are off, so only limitInto's TSD read runs on the second thread (it shares a64TsdHead with CountStepTSD; hello and the byte test cover the limit read). A running CountStepTSD-on-worker proof waits on the scheduler item above.
- ergo_stack_grow_trap has no linux/arm64 definition (only the amd64 C asm and, from this unit, the darwin/arm64 overflow trap in ergo_os_darwin.c): a linux/arm64 spawning program's slow path references it undefined. Not in this unit's writable set; named here as a follow-up.
- Parent unit's stack-limit defect as originally measured is fixed in this stacked head (TPIDRRO_EL0 TSD read); if the root accepts the parent without the stack, the parent head alone still carries the TPIDR_EL0 read and hello faults there — the two heads are accepted only together, as instructed.

Checks: parent Done exit 0, BRIEF-64 Done exit 0, also-green lines exit 0 (above), residue exit 0, linked exit 0.
Left: darwin scheduler task path (above); CountStepTSD-on-worker running proof (above); linux/arm64 ergo_stack_grow_trap definition (above).
