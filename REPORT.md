implementor ergo-build-on-a-mac-runs-hello r1: ready /Users/cvr/.local/state/opencode-ember/scratch-ergo-build-on-a-mac-runs-hello/REPORT.md
Digest: ergo build on darwin/arm64 produces a signed Mach-O that runs examples/native-hello (exit 0, output matches the Go route). Darwin prologues read the thread block via TPIDRRO_EL0 + pthread TSD slot (Go load_g), slots published by ergo_darwin_tb_init after rt init and taken eagerly in darwin thread_entry; the Mach-O exec linker gained a classic dyld rebase stream, symtab alignment, and libSystem-before-bare-namesake binding (the write stub called itself). Host default platform on Apple Silicon is darwin/arm64.
Head: 32d66c310f9610ef2eb094746746d6340f372277
Checks: parent Done (adapted done.sh) exit 0; BRIEF-64 Done exit 0; parent also-green 1-6 exit 0; BRIEF-64 also-green 1-4 exit 0; fresh mutants exit 0; residue exit 0; linked exit 0 (details below)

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

## Left

- Scheduler task path on darwin/arm64: a spawning program's bump task never runs to its ref write (measured: CLI taskspinstarter binary hangs spinning; sample shows steps_trap cycling, main thread only). The BRIEF-64 second-thread test therefore uses ergo_darwin_call_on_thread (new ErgoThread, joined synchronously; bump's emitted prologue is still the first emitted code on that thread, after thread_entry's eager block take). Waits on a darwin scheduler unit.
- CountStepTSD on a worker thread is not exercised by a running test: with no spawn ins the program's steps are off, so only limitInto's TSD read runs on the second thread (it shares a64TsdHead with CountStepTSD; hello and the byte test cover the limit read). A running CountStepTSD-on-worker proof waits on the scheduler item above.
- ergo_stack_grow_trap has no linux/arm64 definition (only the amd64 C asm and, from this unit, the darwin/arm64 overflow trap in ergo_os_darwin.c): a linux/arm64 spawning program's slow path references it undefined. Not in this unit's writable set; named here as a follow-up.
- Parent unit's stack-limit defect as originally measured is fixed in this stacked head (TPIDRRO_EL0 TSD read); if the root accepts the parent without the stack, the parent head alone still carries the TPIDR_EL0 read and hello faults there — the two heads are accepted only together, as instructed.

Checks: parent Done exit 0, BRIEF-64 Done exit 0, also-green lines exit 0 (above), residue exit 0, linked exit 0.
Left: darwin scheduler task path (above); CountStepTSD-on-worker running proof (above); linux/arm64 ergo_stack_grow_trap definition (above).
