# THE ROADMAP: every remaining unit from here to "off Go"

Owner, 2026-12-11 (verbatim): "okay tell ergo to plan out all the units as much as it can. in our daily risks or at appropriate times, we can kind of adjust to plans based on new information, but we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future. and we need to figure out how we can kind of crunch this so that it doesn't take 16 hours to land a batch. for now, what's important? is async verification, right? so we can do verification in the background as these things go. and, yeah. otherwise we're never going to be finished. for now, our goal is get off to native backend, and we can fix the fallout after we're done. you know? obviously, anything critical we can fix while we're doing it, but everything else just goes through a, goes through a faster lane"

Written 2026-12-11T14:28:05Z by the root on hel; this file is the skeleton. The unit tables of R1, R3, R4 and R5 are being written NOW by planners I, J and K (their units.json land in /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/roadmap/<letter>/ and are folded in here as they arrive); planner H writes the owed list (/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/research/RIFF-1211-H/). The daily riff adjusts this file; nothing else reorders it. A unit whose dependencies are met and whose brief is not written is the root's red.

Base of everything below: bd51a4b560 (origin wf10-keep/base506), the tree Landing 506 puts on main.

## Where we are (measured today)
- The native compiler builds itself: stage 2 = stage 3 on the 506 tree (111,016,448 bytes).
- The native gap on the 506 tree (14:22Z, /tmp/opencode/gap506/gap.log): 15,000 functions, 14,630 lowered, 370 refused. Main 502 had 13,369 / 12,808 / 561.
- The agreement run of the 506 tree (three routes, 775 programs): agree 748, refused 11, disagree 0; native agree 763; no leak, no crash.
- Tracked .go files: 4,271 on main 504, 4,280 on the 506 tree. Go-only killers of Ergo packages: 730 of 2,522 ledger rows. std externs without a native row: 149.

## The milestones, in order of what blocks what
| | Milestone | Done when | Planner | State |
|---|---|---|---|---|
| R1 | The native compiler lowers everything | the gap log says "refused 0" and no UNSOUND reach; the agreement run refuses 0 | I (Carbon, started 14:2xZ) | units being written |
| R2 | The native runtime's main line | tasks, sets and queues run on fibers under the scheduler; exec.Running is a native handle; the allocator is its own translation unit | F (done), H (items 12, 13) | step 4 of 7 running |
| R3 | The toolchain runs with no Go installed (M1) | every ergo command passes in the Go-free environment on Linux x86-64; then arm64 and Mach-O | J (Fable) | units being written |
| R4 | The repository runs without Go (M2) | its tests, mutant ledgers, gate and lander run on the native route | K (Fable) and the Mac's planner (Go-only killer rows of std) | units being written |
| R5 | The Go is deleted | git ls-files '*.go' is empty, or each file left is named with its reason | K | units being written |
R1 and R2 block R3; R3 blocks R4's cut-over; R4 blocks R5. Units inside R3 and R4 that need no cut-over (an Ergo twin of a Go tool, an Ergo killer for a Go-killed row) start NOW beside R1 and R2: that is where the swarm's width goes.

## R2, units known today
Tasks on fibers (planner F, /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/research/SWARM-MAX-1210/F/units.json):
| # | id | what | depends on | who | min | state |
|---|---|---|---|---|---|---|
| 1 | NB2-PROLOGUE-READS-STACK-LIMIT-FROM-THE-THREAD-BLOCK | nb2's prologue compares sp with the thread block's stack limit (%fs:16), not with the process global ergo_stac | - | OPUS | 80 | accepted (group 507 or the 506 tree) |
| 2 | NB2-MAIN-IS-THE-ROOT-FIBER-WHEN-A-PROGRAM-SPAWNS | A program whose mir calls ergo_task_spawn runs its Main as the scheduler's root fiber (one worker), on Main's  | NB2-PROLOGUE-READS-STACK-LIMIT-FROM-THE-THREAD-BLOCK | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 3 | NB2-BACK-EDGES-COUNT-REDUCTIONS-WHEN-A-PROGRAM-SPAWNS | In a program that spawns, every loop back-edge and every non-leaf prologue counts one reduction and the fiber  | NB2-MAIN-IS-THE-ROOT-FIBER-WHEN-A-PROGRAM-SPAWNS | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 4 | NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | task.Go lowers to ergo_task_spawn and a Set's Go to a member fiber; Wait, ExitOf, Stop and Close join; four ag | NB2-MAIN-IS-THE-ROOT-FIBER-WHEN-A-PROGRAM-SPAWNS, NB2-BACK-EDGES-COUNT-REDUCTIONS-WHEN-A-PROGRAM-SPAWNS | OPUS | 90 | RUNNING |
| 5 | NB2-QUEUE-PUSH-AND-POP-PARK-THE-FIBER | Push on a full queue and Pop on an open, empty one park the fiber and the other side wakes it; capacity 0 is a | NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | OPUS | 90 | no brief yet |
| 6 | NB2-INTERP-RUNS-TASKS-ON-ITS-RUN-QUEUE | The plain interpreter starts a task on a fiber of its run queue; a join, a Push on a full queue and a Pop on a | NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | OPUS | 90 | no brief yet |
| 7 | NB2-CONTEXT-CHAIN-IS-THE-TASKS-WORD | nb2's context chain is the running task's word | NATIVERT-CONTEXT-CHAIN-IS-PER-TASK, NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS, NB2-QUEUE-PUSH-AND-POP-PARK-THE-FIBER, NB2-INTERP-RUNS-TASKS-ON-ITS-RUN-QUEUE | OPUS | 75 | brief written, not started |
Owed, in planner H's slice: exec.Running as a native handle (handle row in native.externs, C rows in ergo_exec.c for Start, Lines, Chunks, Wait, Write, Close, Detach; ExecStartIn, ExecReplay, ExecWaitFor); the allocator family as its own translation unit in compiler/nativert; derivedCaps reads a callee's row members by the callee's keys.

## R4, the Mac planner's slice (Go-only killer rows)
Its table is ROADMAP-GO-KILLERS.md on origin wf10/mac-briefs (ca10d18df7 at 2026-12-11T15:18:36Z; the tip holds the current text of every brief): PORT units M1 to M10 (M27 re-issues 27 of M1 to M8 under ruling 23 and the intake's exact rule), 139 REPOINT (M11 to M20), 73 DELETE (M21 to M26); 10 DELETE units are held unpublished (every test they would delete kills an oracle row: they go with the oracle); 142 go-tree rows are listed in its report for R5. Run by the Mac root's swarm (75 queued at 2026-12-11T15:18:36Z); heads arrive on origin ember/<id> and merge into the trial by mac-intake.sh. Member-law rows are blocked on ERGO-TEST-READS-A-LAW-RUNS-VERDICT below.

## R4, units found by the slices (not yet in a planner's table)
| id | what | found by | depends on | state |
|---|---|---|---|---|
| MUTANTS-ROW-NAMES-A-CHECK-DIAGNOSTIC-AS-ITS-KILLER | A ledger row may name killer "check:<code>": the runner judges it killed only when the mutated package is refused with exactly that code at the mutated declaration; any other refusal stays invalid (ruling 24). Done: a row of each kind judged fresh, and a typo row judged invalid. | the Mac's off-go-std-config-std-config-redacted (blocked), OFF-GO-STD-UI-STD-UI-BOUNDARY | - | no brief yet |
| STD-LAW-LEDGER-LISTS-ONLY-LAWS-A-GO-TEST-RUNS | The runner file lists only std laws a Go test still runs; a law with no line is run on its own source by the native std law run; a none line is refused; the 565 none lines deleted; stdlib.md rules 3 and 4 restated. Done red on main 511 (TestStdLawLedger: 20+ "has no line"). | the root (a red on main after every landing: 510, 511) | - | started 2026-12-12T23:03:33Z (Opus ses_d9380ac19ffeFuuguBKciHqcV9) |
| WORK-MERGE-FILE-HAS-A-DELETIONS-CLASS | work merge-file merges two sides that each only delete rows of one shared table file (internal/stage0/lower/table_programs_test.go, scripts/gate/test-work.json) as the union of the deletions, with a law against the three-way model; today every pair of OFF-GO units that delete neighbouring rows is a source conflict at the trial (sql twice, xml on 12-12). | the root, 12-12 | - | no brief yet |
| CHECK-GENERIC-LAW-BODY-RECORDS-CALL-TYPES-AND-INSTANCES | In a generic top-level rewrite law the checker records each call's type, its arguments' types and its instance, as it does in a generic function body (today a call whose argument is a function-typed parameter is left untyped: "untyped: the checker left a generic call untyped whose result alone binds its type parameter"). Repro: units/NB2-SCORE-AND-LAWS-INSTANTIATE-GENERIC-TOP-LEVEL-LAWS/checker-repro.ergo, checker-contrast.ergo, checker-repro.md. It turns the held assertions of GenericTopLevelLawScoredAtInt and GenericTopLevelLawsLowerAndRun and takes slices.TransformFilter and FilterTransform off "Wide uninstantiated generics". | NB2-SCORE-AND-LAWS-INSTANTIATE-GENERIC-TOP-LEVEL-LAWS r1 | - | no brief yet |
| NB2-LAW-CALLS-ITS-FUNCTION-PARAMETER | A generic law that calls its function parameter directly (law ApplyTwice[A comparable](x A, f func(a A) A) { f(f(x)) } == ...) lowers at int; today "call: unresolved f" (POLY). | NB2-SCORE-AND-LAWS-INSTANTIATE-GENERIC-TOP-LEVEL-LAWS r1 | - | no brief yet |
| STD-EXEC-SPEC-SAYS-WAIT-AND-CLOSE-DRAIN | docs/spec/stdlib.md (exec) states that Wait and Close read and drop the ToCaller pipes while they wait for the exit, so a child never blocks on a pipe its caller stopped reading; the Go route does the same (today it can block past 64 buffered chunks) or the difference is a named row. From NB2-EXEC-RUNNING-IS-A-NATIVE-HANDLE r1 (a floor lowered natively). | NB2-EXEC-RUNNING-IS-A-NATIVE-HANDLE r1 | its landing | no brief yet |
| NATIVERT-SCHED-ONLY-OS-SERVICES-ARE-THEIR-OWN-TRANSLATION-UNIT | The services only the scheduler uses (ergo_clone_thread, thread_entry, ergo_thread_start/join, ergo_os_pin/cpus, the uring/eventfd/pipe/wait_readable/map_fd wrappers, about 1.3 KB) leave ergo_thread.c, so a binary that starts no thread links none of them; measured first on one tree (nm and bytes before and after). From NATIVERT-OS-ALLOC-FAMILY-IS-ITS-OWN-TRANSLATION-UNIT r1. | NATIVERT-OS-ALLOC-FAMILY-IS-ITS-OWN-TRANSLATION-UNIT r1 | its landing | no brief yet |
| ERGO-LINT-TAKES-SEVERAL-PACKAGE-PATHS | "ergo lint ./a ./b" lints both, as "ergo fmt --check" and "ergo test" take several paths; today it answers "incorrect arguments for lint" (exit 2), which made ten accept lines red by the line's fault (batch q5: two units; several hand-backs of 12-12). Done: the two-path command exits 0 on two clean packages and names a finding of the second. | the root, batch q5 | - | no brief yet |
| LAND-CHECK-RUNS-THE-STD-LAW-LEDGER-TEST | The landing's merge check runs TestStdLawLedger (8 s) and refuses a red: Landings 510, 511 and 512 put a main on origin that was red on it, and a hand-resolved merge brought a deleted line back on 12-12. Startable once 760aba3b61 is on main (a new law no longer edits the shared file, so the check cannot be tripped by two lanes that never met). | the root, 12-12 | Landing 513 | no brief yet |
| CONFORMANCE-EVIDENCE-NAMES-AN-ERGO-TEST-OR-LAW | A conformance case's evidence may be an Ergo test or law ("std/time law X effect.test-clock.…") and the conformance check runs it; today scripts/conformance/mapping_test.go accepts only a Go test, which keeps internal/stage0/lower/std_time_test.go (TestTimeEffectCases, effect.test-clock) and std_rand_test.go (TestRandEffectCases, six effect.random cases) alive (ruling 25). Then: those two Go files go. | the Mac root, 12-12 | - | no brief yet |
| PRELUDE-AND-BUILTIN-MUTANTS-HAVE-AN-ERGO-HOME | A ledger row whose mutated file is std/prelude.ergo or std/builtin.ergo can be killed from Ergo: an Ergo package with a ledger whose tests read the real prelude (the Ergo checker's diagnostics over the real std for a refusal such as "InForce needs its row"; a std package's law for a prelude body), and scripts/mutants applies the row there. Today std's root is not a package (ergo test . in std answers S108 "Clone is already declared": the two files are the checker's own declarations) and has no ledger, so the ten or so such rows (internal/stage0/check: ckif-needs-dropped, std1a-seal-task, c1-prelude-ordered-drifts; internal/stage0/eval: the c5 table rows; internal/stage0/stdlib: std-test-unrun) keep their Go killers (ruling 26). Also: "ergo test ." in std's root says "std's root is not a package", not S108. First step is a design probe: does a mutant applied to std/prelude.ergo reach an Ergo test in compiler/check, or does that test read a copied std text? | the root, 12-13 (ruling 26; the Mac's off-go-std-contextvalues, blocked) | - | no brief |
| STD-COLLECTIONS-LAWS-RUN-WITHOUT-THE-TEXT-FALLBACK | The native runner runs every law and test of std/collections (today "ergo-nb2 test ./collections" runs 9 of 12 and refuses Mappable.MapIdentity for []T0, "law: generic operation Mappable.Map on Self", and SliceMapFuses and SliceFoldOfMap, "untyped: the checker left Map(...) on a pattern-bound receive"), and scripts/mutants judges an Ergo killer in that package (probe first: a row on FlatMap's loop with killer law SliceThenAssociates survived under both fallback settings, job jcwr2mu). The Go route's plain test of the package exits 1 (14 bodies need the text path: type Seq[T own] func(...)) and is not fixed there. Unblocks the Mac's off-go-std-collections-std-roles (ruling 27). | the root, 12-13 (ruling 27) | - | no brief |
| STD-MATH-PURE-ELEMENTARY-AGREES-WITH-GO-ON-ARM64 | On darwin/arm64 the law PureElementaryAgreesWithGo (std/math/native.ergo:1121) is red: the pure Tan differs from Go's by 1 ulp at f=g=0 (seed 1); green on linux/amd64. First the cause by a run on the Mac (a fused multiply-add on one side is the guess), then either the pure body is made bit-exact on both architectures or the law states the bound it can hold (ElementaryIsNearGo exists beside it). A Mac unit. | the root, 12-13 (the Mac's off-go-std-math-math-trig-laws) | - | no brief |
| NATIVE-FLOATS-ARE-NEVER-FUSED | The native route gives the same float bits on every architecture: no multiply-add is fused by the backend's instruction selection or by the C compiler of compiler/nativert (ruling 30: the Go route rounds a float product, internal/stage0/lower/body.go:549; std's explicit FMA is the only fused form). First a read of how arm64 code for "a*b + c" is emitted and how nativert's C is compiled; then a law over the input Go's arm64 Tan parts on (x = -2.356194490192345) that runs on the native route on both architectures. Waits on the arm64 backend for its arm64 half. | the root, 12-13 (ruling 30) | arm64 emission | no brief |
| STD-MATH-ASIN-ACOS-ARE-ACCURATE-NEAR-ONE | std/math's pure Asin and Acos lose accuracy near |x| = 1: they compute sqrt(1 - x*x) as Go does, and the product's rounding is cancelled into the result (the Mac worker's probe, 12-13: unfused against fused Go differs by up to 4.7 million ulp for Acos at x = 0.9999999801691731; fused Go is the accurate one, by the accident of one rounding). The pure bodies compute sqrt((1 - x)*(1 + x)) (each factor rounded once; no fused operation), accurate to a few ulp on every architecture. The law for the two then states accuracy (an identity such as sin(asin x) = x within a bound, or a stored high-precision table as a test) and "agrees with Go bit for bit" names seven functions, not nine. A semantic change past the oracle (the owner's goal line: a better way that is correct is fine). Prior art for the brief: fdlibm e_asin.c and e_acos.c, musl, Rust's libm. | the root, 12-13 (ruling 30 amended) | STD-MATH-PURE-ELEMENTARY-AGREES-WITH-GO-ON-ARM64 | no brief |
| MAIN-513-STD-REDS-FIXED-BY-CAUSE | Three tests red on main 513/514 are green by their cause: TestStdOperationTypesHaveLaws (std/http's one-provider operation type remoteCheck and its seven getters are removed), TestStdExploreLawsRun (the first obligation that ends undecided), TestTrackedLawsFilesAreCurrent (examples/cborpack/ergo.laws). | the root, 12-13 (the Saturday-evening riff) | - | accepted 12-13T01:39Z 553258c569 (in the trial) |
| TEST-BLOCK-HOLDS-TEST-AUTHORITY-WITHOUT-A-ONE-PROVIDER-OPERATION-TYPE | A test or law that needs test authority (os.TestAmbient, TestLoopback) can state its fixture without a one-provider operation type made only to carry it (std/http remoteCheck and clientCheck, std/fs rootAgreement and rootOpeningCheck, atlas worker SnapshotFrameAllocs), and a package's fixture is built once, not once per law (std/http: 8 loopback servers for 8 laws). Today: S102 "this call requires TestAmbient, which is not in the capability row of test ..." (repro in units/MAIN-513-STD-REDS-FIXED-BY-CAUSE/round-1-request.md). A LANGUAGE unit: design first against the authority rule (the guarantee stays: test authority only by a named grant); prior art for the weekly riff (Go TestMain, Elixir setup_all, Gleam). | the root, 12-13 (the Saturday-evening riff, harmony) | the weekly riff's read | no brief |
| NB2-INTERP-EIGHT-CONTEXT-LAWS-AGREE-WITH-GO-BY-CAUSE | The eight std laws that run since NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT and are FALSE on the nb2 interpreter while bin/ergo passes them (pace HeldDefersToTheLastRelease; trace WithIncomingSpanPropagatesContext, WithSpanEmitsExactlyOneCanonicalEvent, TeeSinkDeliversToBoth; fstest WalkVisitsEachOnce; profile DisabledProfilerCostsOneBranch; term RawRestores, NestedRestoresInOrder) hold there, each by its cause, with a row per cause. Class 1: wrong results. | the laws-context worker's request, 12-13 | NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT (in the trial) | screened 12-13; brief and start follow |
| CHECK-FOOTPRINT-WALK-SCOPES-A-WITH-THAT-BINDS-THE-CAPABILITY | compiler/check/footprint walk() does not charge a frame for a capability call inside a with block that binds that capability, so the nb2 law runner reads the footprint alone (laws.ergo drops its subtraction of with facts) and genericlaws.ergo:44 and selflaws.ergo:327/625 drop their hasContextInNode refusals: generic and member laws that bind their context run. | the laws-context worker's request, 12-13 | the unit above it in the trial | no brief |
| NB2-TEST-RUNNER-JUDGE-DOES-NOT-INDEX-PAST-ITS-VERDICTS | "ergo-nb2 test" over std json, toml, yaml, http, lsp, mcp, mcp/httpmcp, mcp/memory, explore and config ends with a verdict per law; today NativeRunner.Judge (compiler/cmd/ergo-nb2/main.ergo:325) panics "index out of range [N] with length M" (config needs RoundTripsThroughFiles and LoadSecretRedactsValue together). | the laws-context worker's request, 12-13 | none | no brief |
| NB2-TEST-STD-MARKDOWN-ENDS | "ergo-nb2 test ./markdown" in std ends (it ended at b5446ed816 and runs past 600 s at 4f0d11017f, where ColoursOffHasNoEscape and WrapFitsColumns first run): the cause is read by a work counter of the interpreter, never by a clock; slower is a bug. | the laws-context worker's request, 12-13 | none | no brief |
| STD-FS-LINK-LAW-PROBES-A-SECOND-FILE-SYSTEM-IT-MAKES | LinkMakesOneFile's cross-device clause holds on every host: it is vacuous where /dev/shm is absent (the Mac: the row g6-crossdevice-caught-as-failed survives there). The law finds or makes a second file system by a fstest provider that answers CrossDevice, or the clause moves to a model-based law over fstest. | the Mac's fslink report, 12-13 | none | no brief |
| AFTER-TABLE-GROUPS-ROWS-AND-BATCH-SUBTRACTS-BASE-REDS | The root's table and batch scripts (wf10-hel/land/v5): one mutants run per package for a table's new rows (440 single-row runs for main 513); a batch red that is red at the base holds no unit; the native fixpoint step; four fixtures. A stopgap until LANDQUEUE-IS-AN-ERGO-PROGRAM-UNDER-ITS-LAWS, whose laws take the fixtures. | the root, 12-13 (the Saturday-evening riff) | - | started 12-13T01:2xZ (Opus) |
| STD-REGEX-MATCHES-A-RUNTIME-PATTERN | One regex engine with a compile-time and a run-time door: a pattern known only at run time is matched by std/regex (runNFA with anchored false exists at std/regex/nfa.ergo:318; runDFA is full-string only); compiler/testplan/select.ergo's own matcher goes; the brief adds std regex to scripts/nb2closure/lean.allow. No probe first (Carbon's read, 12-12). | the root, 12-13 (the Saturday-evening riff) (harmony) | - | no brief |
| SPEC-DIET-README-AND-DIAGNOSTICS-RESTATEMENTS | The first spec-diet unit, no rule removed: docs/spec/README.md:31-94 and 181-229 (status tables that support.md and status.json generate, 16,776 bytes) and the restated prose of docs/spec/diagnostics.md:40-283 (about 50 KB; the code table and the sixteen headings a test requires stay). The line ranges are Carbon's read: the brief's author reads them first. | the root, 12-13 (the Saturday-evening riff) (north stars: the spec at 825 KB against a 250 KB target) | - | no brief |
| ERGO-TEST-READS-A-LAW-RUNS-VERDICT | An Ergo test can run a named law of an operation type against a named provider and read its verdict (tested, refuted with the counterexample, skipped), so a row that weakens a law's body is killed from Ergo by a test that hands the law a law-breaking provider and expects "refuted". Today only Go can ask (TestOrderLawsRefuteBrokenOrders, internal/stage0/stdlib/order_laws_test.go). Nearest existing to read first: the law receipt (GLOSSARY "Law receipt", "Satisfaction"), the evaluation JSON's obligations of ergo check, the code API in std. | the Mac slice, 12-11 15:0xZ: OFF-GO-STD-CMP-ORDER-LAWS handed back blocked (rows c3-transitive-true, c3-reflexive-true) | - | no brief yet: MY red; every member-law row of the Mac slice is blocked on it |
| TOOLS-REMOVE-THEIR-TEMP-AT-ANY-END | scripts/mutants removes its run directory (ergo-mutants-*) and ergo test its cache folder (ergo-test-cache-*) at any end (exit, a signal, a deadline); the mutant runner's tree copies are copy-on-write where the file system can clone. Today neither is removed: 88 folders in two hours of the Mac swarm, one live run held 18 GiB, the disk went to 3 GiB. | the Mac root, 12-11 15:3xZ | - | no brief yet (class 2: it is the swarm's own tool) |
| STD-QUEUE-LAW-SLIDING-KEEPS-THE-NEWEST-HAS-AN-IR-BODY | Under ERGO_FALLBACK=off (the lander's setting, scripts/land/land.sh) the baseline of std/queue's laws fails on the unmutated tree: "1 function bodies fall back to the text path: ergo__LawSlidingKeepsTheNewest (queue/queue.ergo)"; so no row of std/queue can be judged by an Ergo killer at a landing (row sb2-offer-ignores-capacity keeps its Go killer internal/stage0/lower:TestStdPubsubLawsRun). Done: that law's body lowers through the IR. | the Mac's std-pubsub worker, 12-11 15:3xZ | - | no brief yet (R4 blocker for std/queue's rows; its hand-back carries the command and output) |
| MUTANTS-RUNNER-REAPS-ADOPTED-CHILDREN-WHILE-A-TEST-RUNS | scripts/mutants makes itself a subreaper (handoff.go:334) but reaps adopted children only after a test child ends (runner.go:877); a test that expects an orphaned grandchild to be gone (runtime/v1/exec TestExecStreams: "sleep 600 &" past execAwaitGroupEnd) sees a zombie, so its BASELINE fails under the runner and its rows are unjudged (cu4-no-group-wait). Done: the repro (a subreaper parent running that test) is green, and the row is judged killed. | EXEC-LEDGER-FIVE-CU4-ROWS-FOLLOW-THE-CODE's worker, 12-11 15:5xZ (repro in its request) | - | no brief yet (class 2: the mutant runner) |
| CHECK-DIAG-LAW-HOLDS-STD-UI-NEEDS-AND-FAILS-ROWS | The Mac's OFF-GO-STD-UI-STD-UI-BOUNDARY is BLOCKED: its rows ui-render-view-fails, ui-render-view-no-needs and ui-run-view-no-needs mutate a declaration's needs/fails row; any std/ui law that states the rule makes the mutated package fail to compile, so both mutant routes judge them INVALID. Re-scope: a compiler-tree law (as compiler/check/diag does) that checks std/ui's source with each row changed and expects S101/S108 by name; the three rows name it as killer by a command row. Done: the three rows are killed fresh and the Go test that held them is deleted. | the Mac root, 12-11 16:4xZ (report refs/ember-report/off-go-std-ui-std-ui-boundary) | - | no brief yet (class 1; Opus-sized: the mutant runner must judge a "does not compile" as killed only through the named law) |
| STAGE0-LOWER-NAMES-A-HELD-ROWS-CAPABILITY-SET-IN-A-LAW | ICE: S109 "the capability set \"time.Clock@263\" of a held row has no name from the naming pass" (internal/stage0/lower/inforce.go:228) when a law instantiates a held row's capability set. Done: the smallest program that shows it (from the Mac worker's report) checks and lowers on the Go route AND on the native route, or is refused by a named diagnostic on both; never an ICE. | the Mac root, 12-11 16:4xZ | - | no brief yet (repro first: read the report; if only stage 0 fails it goes with the Go, if the checker fails it is class 3) |
| ATLAS-KERNEL-RESTORE-TREE-ROW-HAS-ONE-VERDICT | The ledger row atlas-kernel-restore-value-built-as-a-tree-in-the-worker (modules/atlas/kernel/luauvm/luauvm.ergo:71) "survived" in batches e54 and e55 (10 and 11 covering tests run) and is recorded killed at its own head: its killer measures memory. Planner H's unit ATLAS-KERNEL-RESTORE-FRAME-TREE-KILLER-COUNTS-WORK is the fix (the killer counts work, never RSS); this row is its evidence. Done: the row is killed fresh on the Luau tip, on e54's tree and on e55's tree. | batches e54, e55 (12-11 15:53Z, 16:15Z) | - | planner H's unit, held by base until main 508 |
| STD-EXPLORE-TWO-LEDGER-ROWS-FOLLOW-THE-CODE | std/explore's ledger rows paths-merge-ignore-reject (from not in ConcreteOf, concrete.ergo) and paths-edge-target-dedup (from not in selectEdgeCases, strategies.ergo) do not apply on main 506. Done: go run ./scripts/mutants -check-apply std/explore prints "0 rows do not apply" and both rows are killed fresh. | HARMONY-ONE-NAME-PER-FUNCTION-505's worker, q1, 12-11 16:00Z | - | no brief yet (class 1, DeepSeek-sized) |
| NB2-SET-MEMBER-STACK-OVERFLOW-IS-REPORTED | A Set member fiber that overflows its stack is detached, so sched.c drops its result and the overflow goes unreported. Done: a corpus program whose Set member recurses past its stack ends as Go's does on the native and counted routes. | tasks-on-fibers step 4's request, 12-11 16:08Z | the fibers stack (step 4 + queue + context) | no brief yet (native main line) |
| NB2-UNCONSUMED-TASK-IS-RELEASED-AT-ITS-OWNERS-RETURN | nb2 does not release a Task nobody waited on when its owner returns (spec Tasks 8). Done: a counted-route program that starts a task and returns without Wait leaks 0. | tasks-on-fibers step 4's request | the fibers stack | no brief yet (native main line) |
| NATIVERT-STATUS-PLUS-SLOT-CALLS-WRITE-THE-SLOT | Transform left its slice slot unwritten on failure and the counted caller dropped a stale pointer (fixed in step 4, two rows); the other runtime calls that return a status plus a slot are unaudited. Done: a law or C test per such call that the slot is written on every return; the audit list in the request. | tasks-on-fibers step 4's request | the fibers stack | no brief yet (class 3, a guarantee) |
| STD-UI-TRACE-SINK-EMISSION-HAS-A-KILLER | After off-go-std-ui-test-trace, no row guards that traceStep() writes to the ERGO_TRACE sink (rows trace-first-step-dropped and trace-play-silent were reshaped to PlayTrace's returned lines). Choice mine: a subprocess killer through ergo test --trace (needs the fixture-binary rule the owner was asked about) or a go-tree gap row. DECIDED: the subprocess killer, after the fixture rule is answered; until then the gap is this row. | the Mac root, 12-11 16:0xZ | the owner's answer on fixture binaries in tests | waits on that answer |
| CHECK-VALUED-MATCH-ARM-ORDER-DOES-NOT-CHANGE-THE-VERDICT | A valued match over U1 = A or B or C joined with U2 = A or C is refused in arm order A,C,B (S108 "cannot use C as A in the branch's value") and clean in order A,B,C, on both CLIs. The join of the arms' types is order-free; the rule is written down (no document says which order wins) and a law holds it under permutation of arms. | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | first: a decision line on the join rule | found 12-11, brief not written |
| EVAL-SMALL-INTEGER-LAW-PARAMETERS-ARE-LISTED | A law parameter of type uint8, int8 or byte is drawn 100 times instead of listed (256 values): a law false at one value passed on 19, 15 and 16 of 20 seeds; the same domain written as a refined type is listed and caught on every seed. Both CLIs. | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | - | found 12-11, brief not written |
| CHECK-SELF-HOSTED-REFUSES-AN-OVERFLOWING-REFINEMENT-BOUND | compiler/cmd/ergo accepts "type Hi int8 where it >= 100 && it <= 150"; bin/ergo refuses it (S108, the constant 150 overflows int8). A plain "let x int8 = 150" is refused by both. A guarantee the self-hosted checker loses: before Go is deleted. | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | - | found 12-11, brief not written |
| SELF-HOSTED-CHECK-NEVER-REWRITES-ITS-INPUT | compiler/cmd/ergo check printed "fixed one-field-key: 1 files rewritten" and changed A{x: 1} to A{1} in the file it was given, with no flag asking; bin/ergo leaves the file alone. Against ".ergo source is authoritative" (AGENTS.md). | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | - | found 12-11, brief not written |
| SELF-HOSTED-EVAL-RUNS-THE-FACTS-LAWS | The self-hosted evaluator crashes on 7 existing laws of compiler/check/facts that bin/ergo runs. | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | - | found 12-11, brief not written |
| SELF-HOSTED-TEST-TAKES-K-STORED-CASES-AND-REFINED-LAWS | compiler/cmd/ergo test refuses -k, cases already stored in ergo.cases, and the laws generated for refined types. | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | - | found 12-11, brief not written |
| SELF-HOSTED-DIAGNOSTIC-TEXTS-AND-LINES-MATCH | The self-hosted CLI says "in value" where bin/ergo says "in the branch's value", and reports a different line for a failed law. | LYNX-FIVE-READER-FINDINGS-ARE-PROBED-BY-RUNS (internal/selfhostcheck/testdata/lynx-five-findings-probe.md) | - | found 12-11, brief not written |
| NB2-INTERP-RUNS-EXEC-RUN-IN-INSIDE-THE-ROOTS-SANDBOX | (R1) The interpreter's host answers ergo_exec_run_in(root, spec) with Failed ("the nb2 interpreter's host gives no sandbox of <root>"), a legal host by exec's contract, because it holds only exec.Runner at nb2's own root. The real model runs the command confined at the given root (a confined runner at a root, reachable by the interpreter's host); its Done is the list of tests that fail under the no-sandbox host. | NB2-INTERP-MODELS-HOST-RAND-AND-EXEC-RUN-ON-TAPE (q1, ruled 12-11 18:2xZ) | that unit's hand-back (its list of failing tests) | found 12-11, brief not written |

## R1, planner I's slice: the native refusals by cause (30 units; goal, Done and red per unit in roadmap/I/units.json)
Started 12-11 16:42Z to 17:13Z on the 508 tree: 13 Opus and 7 DeepSeek. Three Mac-sized ones published as Ember batch 45.
| id | who | min | depends on | state |
|---|---|---|---|---|
| NB2-CONSTRAINT-MEMBER-CALL-ON-GENERIC-NAMED-TYPE-LOWERS | OPUS | 65 | - | RUNNING since 12-11 |
| NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER | OPUS | 110 | NB2-QUEUE-PUSH-AND-POP-PARK-THE-FIBER | waits on the queue-park unit |
| NB2-BUILTIN-DECODE-WIRE-OMITTABLE-AND-NULLABLE-LOWER | OPUS | 75 | - | RUNNING since 12-11 |
| NB2-BUILTIN-CODEC-BY-NAME-WIRE-PAIR-LOWERS | OPUS | 80 | - | held by files: codec.ergo regions of two running siblings |
| NB2-BUILTIN-EMBED-FILE-OF-A-TREE-LOWERS | OPUS | 95 | - | RUNNING since 12-11 |
| NB2-BUILTIN-ENCODE-MAP-SORTS-KEYS-AND-WRITES-ENTRIES | OPUS | 80 | - | RUNNING since 12-11 |
| NB2-DERIVED-FUNC-PROVIDER-FIELD-TYPES-AND-LOWERS | OPUS | 90 | - | RUNNING since 12-11 |
| CHECK-ELIDED-ROW-TYPE-ARGUMENT-BINDS-IN-GENERIC-CALL | OPUS | 85 | - | RUNNING since 12-11 |
| NB2-QUEUE-OF-CLOSER-RELEASES-REJECTED-AND-DRAINED | OPUS | 85 | - | RUNNING since 12-11 |
| NB2-EXTERN-ERGO-ROW-FORWARDS-CALLER-CAPABILITY-ROW | DEEPSEEK | 65 | - | RUNNING since 12-11 |
| NB2-ASSERT-LITERAL-TEXT-WRITES-UNIONS-AND-NESTED-SLICES | DEEPSEEK | 65 | - | RUNNING since 12-11 |
| CHECK-TUPLE-RESULT-FUNC-LITERAL-BINDS-GENERIC-TYPE-PARAM | OPUS | 55 | - | held by files: unify.ergo of a running sibling |
| CHECK-WIRED-OF-GENERIC-INSTANCE-ADMITS-FUNCTION-DECL | OPUS | 70 | - | RUNNING since 12-11 |
| NB2-CAPABILITY-PROVIDER-ALREADY-AT-INTERFACE-TYPE-LOWERS | DEEPSEEK | 50 | - | RUNNING since 12-11 |
| NB2-TEST-HARNESS-CAPABILITY-BINDS-AND-RUNS | OPUS | 90 | - | RUNNING since 12-11 |
| NB2-CATCH-MATCHES-FAILURE-TYPES-BY-PACKAGE-QUALIFIED-KEY | DEEPSEEK | 60 | - | RUNNING since 12-11 |
| NB2-BUILD-CLOSURE-OMITS-PRELUDE-ALIAS-FUNCTIONS | DEEPSEEK | 50 | - | RUNNING since 12-11 |
| NB2-SELF-SCORE-NATIVE-BODIES-WALKS-ERGO-EXTERN-TYPE-METHODS | DEEPSEEK | 60 | - | RUNNING since 12-11 |
| NB2-EMIT-MAP-EQUALITY-COMPARES-LEN-KEYS-AND-VALUES | OPUS | 75 | - | RUNNING since 12-11 |
| NB2-EMIT-CLOSURE-ADAPTS-INFALLIBLE-AND-MULTI-SITE-FAILSETS | OPUS | 80 | - | RUNNING since 12-11 |
| NB2-SCORE-EXCLUDES-INLINE-INTRINSICS-FROM-UNINSTANTIATED | DEEPSEEK | 55 | - | RUNNING since 12-11 |
| NB2-SCORE-AND-LAWS-INSTANTIATE-GENERIC-TOP-LEVEL-LAWS | OPUS | 85 | - | RUNNING since 12-11 |
| NB2-SCORE-INSTANTIATES-GENERIC-AND-EXTERN-MEMBER-LAW-CLAIMS | OPUS | 95 | NB2-BUILTIN-EMBED-FILE-OF-A-TREE-LOWERS | waits on the embed unit |
| NB2-EMIT-DELETES-DEAD-UNCALLED-GENERIC-HELPERS | MAC | 35 | - | published for the Mac (batch 45) |
| STD-CORE-PACKAGES-HAVE-LAWS-FOR-UNINSTANTIATED-GENERICS | MAC | 85 | - | published for the Mac (batch 45) |
| STD-CONCURRENCY-AND-WIRE-GENERICS-HAVE-IN-PACKAGE-LAWS | MAC | 85 | - | published for the Mac (batch 45) |
| NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE | OPUS | 85 | - | held by files: compiler/nb2/interp is the run-queue unit's |
| NB2-INTERP-MODELS-HOST-RAND-AND-EXEC-RUN-ON-TAPE | OPUS | 85 | - | RUNNING since 12-11 |
| NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP | OPUS | 95 | - | held by files: compiler/nb2/interp |
| NB2-INTERP-MODELS-HOST-FS-ENTRIES-LOCKS-OWNERSHIP-AND-ROOT | OPUS | 95 | NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP | waits on HOST-FS-WRITES |

## R3, planner J's slice: the toolchain runs with no Go installed (104 units; roadmap/J/units.json, plan in roadmap/J/planner.md)
Not screened yet. FINDING to act on first: the native law runner drops laws silently (units NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT and NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT): until the first lands, a green ergo-nb2 test is not evidence that a named law ran. Seven owner questions in planner.md (ergo get without go; TLS; std/sql's first engine; tsmap; the seed; the darwin prebuilt table; which Mac).
| id | who | min | depends on | state |
|---|---|---|---|---|
| GOFREE-OBS-COMMAND-EXIT-ZERO-ENDS-MAIN | DEEPSEEK | 30 | - | planned |
| GOFREE-RECORD-FINDS-STD-BY-STDROOT | DEEPSEEK | 60 | - | planned |
| GOFREE-MUTANTS-RUN-THE-RUNNING-EXECUTABLE | DEEPSEEK | 45 | - | planned |
| GOFREE-MUTANTS-REFUSED-KILLER-IS-NOT-A-KILL | DEEPSEEK | 45 | - | planned |
| GOFREE-VERSION-NAMES-THE-BUILD-NOT-DRIVER-S6 | DEEPSEEK | 40 | - | planned |
| CHECK-MACHINES-ALIAS-LITERAL-REPORTS-AN-UNKNOWN-FIELD | OPUS | 75 | - | planned |
| EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION | OPUS | 90 | - | planned |
| EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST | OPUS | 75 | - | planned |
| ERGO-TEST-FILTER-FLAGS-RUN-ON-THE-EVALUATOR | DEEPSEEK | 60 | - | planned |
| ERGO-TEST-REFINEMENT-LAW-HAS-ITS-DECLARED-NAME | OPUS | 60 | - | planned |
| NB2-ASSERTS-LOAD-THE-ROW-PACKAGES-A-TEST-REACHES | OPUS | 60 | - | planned |
| NB2-LAWS-RUN-A-REFINEMENTS-WITNESS-LAW | OPUS | 75 | - | planned |
| NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT | OPUS | 80 | - | planned |
| NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT | OPUS | 110 | NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT | planned |
| NB2-LAW-STRINGS-DRAW-WHAT-THE-GO-ROUTE-DRAWS | OPUS | 90 | - | planned |
| ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES | OPUS | 110 | EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST, NB2-ASSERTS-LOAD-THE-ROW-PACKAGES-A-TEST-REACHES, NB2-LAWS-RUN-A-REFINEMENTS-WITNESS-LAW, NB2-LAW-STRINGS-DRAW-WHAT-THE-GO-ROUTE-DRAWS, NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT | planned |
| ERGO-TEST-REPLAYS-STORED-CASES | OPUS | 90 | - | planned |
| ERGO-TEST-WRITES-A-RECEIPT | OPUS | 75 | - | planned |
| ERGO-TEST-EMITTED-RUNS-ONE-NATIVE-TEST-IMAGE | OPUS | 110 | ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES | planned |
| ERGO-TEST-STATES-TRACE-AND-TAPES-ARE-ANSWERED | OPUS | 90 | ERGO-TEST-EMITTED-RUNS-ONE-NATIVE-TEST-IMAGE, ERGO-TEST-FILTER-FLAGS-RUN-ON-THE-EVALUATOR, ERGO-TEST-WRITES-A-RECEIPT | planned |
| ERGO-TEST-STD-VERDICTS-AGREE-WITH-STAGE0 | OPUS | 100 | EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION, EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST | planned |
| SELFHOST-GEN-RUNS-COMPILER-GEN | DEEPSEEK | 75 | - | planned |
| SELFHOST-INSPECT-API-MACHINE-DEPS | OPUS | 100 | - | planned |
| SELFHOST-INSPECT-FACTS-COPIES-FORMS-REWRITES | OPUS | 100 | SELFHOST-INSPECT-API-MACHINE-DEPS | planned |
| SELFHOST-GRAPH-EXPORT-CYCLES-WAVES | OPUS | 100 | - | planned |
| SELFHOST-CODE-QUERIES-CHECKED-SOURCE | OPUS | 110 | - | planned |
| SELFHOST-BIND-C-RUNS-COMPILER-BINDC | DEEPSEEK | 75 | - | planned |
| SELFHOST-WORK-RUNS-THE-WORK-PROGRAM | DEEPSEEK | 40 | - | planned |
| SELFHOST-DIAGNOSTICS-ANSWERS-AS-CHECK | DEEPSEEK | 45 | - | planned |
| SELFHOST-TASK-LIST-READS-THE-TASK-TREE | OPUS | 110 | - | planned |
| SELFHOST-TASK-RUNS-A-TASK-AND-ITS-VERDICT | OPUS | 110 | SELFHOST-TASK-LIST-READS-THE-TASK-TREE | planned |
| SELFHOST-TASK-GEN-RUNS-THE-GENERATORS | OPUS | 100 | SELFHOST-TASK-RUNS-A-TASK-AND-ITS-VERDICT | planned |
| SELFHOST-BUDGET-RUNS-A-COMMAND-UNDER-ITS-BUDGET | OPUS | 110 | - | planned |
| SELFHOST-CONFORM-JUDGES-A-TRACE | OPUS | 110 | - | planned |
| SELFHOST-DEV-WATCHES-AND-RERUNS | OPUS | 110 | - | planned |
| SELFHOST-TSMAP-MAPS-A-TS-PROJECT | OPUS | 110 | - | planned |
| GOFREE-CHECK-WANT-JUDGES-DIAGNOSTIC-FIXTURES | OPUS | 75 | - | planned |
| LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD | OPUS | 100 | - | planned |
| SELFHOST-GET-RESOLVES-WITHOUT-GO | OPUS | 110 | LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD | planned |
| NB2-BUILD-LIB-WRITES-A-NATIVE-ARCHIVE-AND-HEADER | OPUS | 110 | - | planned |
| NB2-BUILD-LIB-WRITES-A-SHARED-OBJECT | OPUS | 110 | NB2-BUILD-LIB-WRITES-A-NATIVE-ARCHIVE-AND-HEADER | planned |
| TSFFI-BINDS-THE-NATIVE-SHARED-OBJECT | OPUS | 90 | NB2-BUILD-LIB-WRITES-A-SHARED-OBJECT | planned |
| STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS | OPUS | 110 | - | planned |
| STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS | OPUS | 80 | STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS | planned |
| STD-EXEC-START-WITH-PTY-HAS-NATIVE-ROWS | OPUS | 110 | STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS | planned |
| STD-EXEC-START-INTERACTIVE-HAS-NATIVE-ROWS | OPUS | 110 | STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS | planned |
| STD-EXEC-MEM-SESSIONS-TYPE-AND-STREAMS-HAVE-ERGO-ROWS | OPUS | 115 | STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS | planned |
| STD-EXEC-MEM-DETACHED-OUTCOMES-HAVE-ERGO-ROWS | OPUS | 115 | STD-EXEC-MEM-SESSIONS-TYPE-AND-STREAMS-HAVE-ERGO-ROWS | planned |
| SPEC-STD-SQL-ON-THE-NATIVE-ROUTE | OPUS | 100 | - | planned |
| STD-SQL-HOST-HAS-NATIVE-ROWS | OPUS | 115 | SPEC-STD-SQL-ON-THE-NATIVE-ROUTE | planned |
| STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS | OPUS | 115 | - | planned |
| STD-NET-UNIX-SOCKETS-HAVE-NATIVE-ROWS | OPUS | 90 | STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS | planned |
| STD-NET-FD-ADOPT-AND-OPEN-HAVE-NATIVE-ROWS | OPUS | 80 | STD-NET-UNIX-SOCKETS-HAVE-NATIVE-ROWS | planned |
| STD-NETTEST-PIPE-HAS-AN-ERGO-ROW | OPUS | 110 | STD-NET-FD-ADOPT-AND-OPEN-HAVE-NATIVE-ROWS | planned |
| STD-HTTP-LISTEN-HAS-AN-ERGO-ROW | DEEPSEEK | 40 | STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS | planned |
| STD-HTTP1-WIRE-CODEC-IS-ERGO | OPUS | 115 | - | planned |
| STD-HTTP-SERVE-HAS-AN-ERGO-ROW | OPUS | 115 | STD-HTTP1-WIRE-CODEC-IS-ERGO, STD-HTTP-LISTEN-HAS-AN-ERGO-ROW, STD-NETTEST-PIPE-HAS-AN-ERGO-ROW, NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | planned |
| STD-HTTP-SEND-HAS-AN-ERGO-ROW | OPUS | 110 | STD-HTTP1-WIRE-CODEC-IS-ERGO, STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS | planned |
| STD-HTTP-SEND-INTO-AND-BODY-FILE-HAVE-ERGO-ROWS | OPUS | 90 | STD-HTTP-SEND-HAS-AN-ERGO-ROW | planned |
| STD-HTTP-FETCH-ROWS-FOLLOW-REDIRECTS-IN-ERGO | OPUS | 115 | STD-HTTP-SEND-INTO-AND-BODY-FILE-HAVE-ERGO-ROWS | planned |
| STD-RPC-CALL-AND-NEXT-ID-HAVE-ERGO-ROWS | DEEPSEEK | 75 | STD-HTTP-SEND-HAS-AN-ERGO-ROW | planned |
| LC-SPEC-STD-CRYPTO-TLS-DNS | OPUS | 100 | - | planned |
| STD-TESTING-HOOKS-HAVE-ERGO-ROWS | DEEPSEEK | 70 | - | planned |
| STD-TESTING-EVIDENCE-AND-SCRIPT-REPORT-HAVE-ROWS | OPUS | 100 | - | planned |
| STD-TESTING-ALLOCS-PER-RUN-HAS-A-NATIVE-ROW | OPUS | 60 | - | planned |
| STD-UI-GROUP-ARGS-AND-TRACE-HAVE-ERGO-ROWS | OPUS | 110 | - | planned |
| STD-PROFILE-HOST-HAS-NATIVE-ROWS | OPUS | 110 | - | planned |
| STD-ACTOR-HOLD-AND-NO-TIMER-HAVE-ROWS | DEEPSEEK | 60 | - | planned |
| SPEC-STD-ACTOR-ON-THE-NATIVE-RUNTIME | OPUS | 110 | - | planned |
| STD-ACTOR-IS-A-NATIVE-HANDLE-WITH-START-SEND-STOP | OPUS | 115 | SPEC-STD-ACTOR-ON-THE-NATIVE-RUNTIME, STD-ACTOR-HOLD-AND-NO-TIMER-HAVE-ROWS, NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | planned |
| STD-HMAC-SHA1-AND-KEYED-SUMS-HAVE-ERGO-ROWS | DEEPSEEK | 60 | - | planned |
| STD-TOTP-HOTP-HAS-ERGO-ROWS | DEEPSEEK | 50 | STD-HMAC-SHA1-AND-KEYED-SUMS-HAVE-ERGO-ROWS | planned |
| STD-TZ-HOST-READS-THE-ZONE-WITH-ERGO-ROWS | DEEPSEEK | 60 | - | planned |
| STD-TZ-LAW-ORACLE-HAS-ERGO-ROWS | DEEPSEEK | 30 | - | planned |
| STD-CSV-FORMAT-HAS-AN-ERGO-ROW | DEEPSEEK | 40 | - | planned |
| STD-EMBED-EMPTY-FS-HAS-AN-ERGO-ROW | DEEPSEEK | 60 | - | planned |
| STD-EXPLORE-REPLAY-HAS-AN-ERGO-ROW | DEEPSEEK | 25 | - | planned |
| STD-SHA512-GO-ORACLE-HAS-A-ROW | DEEPSEEK | 30 | - | planned |
| STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS | OPUS | 75 | - | planned |
| STD-PROCESS-START-HAS-NATIVE-ROWS | OPUS | 110 | STD-EXEC-START-INTERACTIVE-HAS-NATIVE-ROWS | planned |
| STD-PRELUDE-SLEEP-HAS-A-C-ROW | OPUS | 60 | - | planned |
| STD-TASK-LIMIT-STEPS-HAS-A-C-ROW | OPUS | 60 | NB2-BACK-EDGES-COUNT-REDUCTIONS-WHEN-A-PROGRAM-SPAWNS | planned |
| STD-TASK-ALARM-IS-ERGO-OVER-THE-ALARM-CLOCK | OPUS | 80 | NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | planned |
| STD-TASKS-RACE-IS-ERGO-OVER-A-SET | OPUS | 90 | NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS | planned |
| STD-TASKS-SUPERVISED-SET-IS-A-NATIVE-SET-POLICY | OPUS | 100 | NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS, NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT | planned |
| NB2-EMIT-HELPERS-ARE-GENERIC-OVER-THE-EMITTER | OPUS | 110 | - | planned |
| OBJFMT-EMITTER-NAMES-ITS-CALLEE-SAVED-REGISTERS | OPUS | 100 | NB2-EMIT-HELPERS-ARE-GENERIC-OVER-THE-EMITTER | planned |
| NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET | OPUS | 100 | OBJFMT-EMITTER-NAMES-ITS-CALLEE-SAVED-REGISTERS | planned |
| NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS | DEEPSEEK | 90 | - | planned |
| ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS | OPUS | 100 | NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET, NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS | planned |
| NATIVE-GREEN-EXAMPLES-AGREE-ON-LINUX-ARM64 | DEEPSEEK | 75 | ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS | planned |
| OBS-RECORD-LINKS-THE-PREBUILT-RUNTIME-ON-LINUX-ARM64 | DEEPSEEK | 45 | NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS | planned |
| NB2-EMIT-WRITES-MACH-O-FOR-DARWIN-ARM64 | OPUS | 115 | NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET | planned |
| NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM | MAC | 115 | - | planned |
| NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS | MAC | 90 | NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM, NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS | planned |
| ERGO-BUILD-ON-A-MAC-RUNS-HELLO | MAC | 110 | NB2-EMIT-WRITES-MACH-O-FOR-DARWIN-ARM64, NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS, ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS | planned |
| NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64 | MAC | 90 | ERGO-BUILD-ON-A-MAC-RUNS-HELLO | planned |
| STD-OS-HOST-GETFSSTAT-HAS-A-DARWIN-C-ROW | MAC | 60 | STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS, ERGO-BUILD-ON-A-MAC-RUNS-HELLO | planned |
| LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE | OPUS | 100 | - | planned |
| GOFREE-ROWS-SCRIPT-RUNS-EVERY-COMMAND-UNDER-ENV-I | OPUS | 110 | - | planned |
| EXAMPLES-WAVE-PASSES-THE-GOFREE-ROWS | OPUS | 100 | GOFREE-ROWS-SCRIPT-RUNS-EVERY-COMMAND-UNDER-ENV-I, STD-PRELUDE-SLEEP-HAS-A-C-ROW, STD-TASK-LIMIT-STEPS-HAS-A-C-ROW, STD-TASK-ALARM-IS-ERGO-OVER-THE-ALARM-CLOCK, STD-UI-GROUP-ARGS-AND-TRACE-HAVE-ERGO-ROWS, STD-EMBED-EMPTY-FS-HAS-AN-ERGO-ROW, STD-TESTING-HOOKS-HAVE-ERGO-ROWS, STD-TESTING-EVIDENCE-AND-SCRIPT-REPORT-HAVE-ROWS, STD-TESTING-ALLOCS-PER-RUN-HAS-A-NATIVE-ROW, STD-NET-FD-ADOPT-AND-OPEN-HAVE-NATIVE-ROWS, EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION, EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST, ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES | planned |
| M1-GOFREE-ROWS-ALL-PASS-ON-LINUX-AMD64 | OPUS | 90 | GOFREE-OBS-COMMAND-EXIT-ZERO-ENDS-MAIN, GOFREE-RECORD-FINDS-STD-BY-STDROOT, GOFREE-MUTANTS-RUN-THE-RUNNING-EXECUTABLE, GOFREE-MUTANTS-REFUSED-KILLER-IS-NOT-A-KILL, GOFREE-VERSION-NAMES-THE-BUILD-NOT-DRIVER-S6, CHECK-MACHINES-ALIAS-LITERAL-REPORTS-AN-UNKNOWN-FIELD, EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION, EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST, ERGO-TEST-FILTER-FLAGS-RUN-ON-THE-EVALUATOR, ERGO-TEST-REFINEMENT-LAW-HAS-ITS-DECLARED-NAME, NB2-ASSERTS-LOAD-THE-ROW-PACKAGES-A-TEST-REACHES, NB2-LAWS-RUN-A-REFINEMENTS-WITNESS-LAW, NB2-LAW-STRINGS-DRAW-WHAT-THE-GO-ROUTE-DRAWS, ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES, ERGO-TEST-REPLAYS-STORED-CASES, ERGO-TEST-WRITES-A-RECEIPT, ERGO-TEST-EMITTED-RUNS-ONE-NATIVE-TEST-IMAGE, ERGO-TEST-STATES-TRACE-AND-TAPES-ARE-ANSWERED, ERGO-TEST-STD-VERDICTS-AGREE-WITH-STAGE0, SELFHOST-GEN-RUNS-COMPILER-GEN, SELFHOST-INSPECT-API-MACHINE-DEPS, SELFHOST-INSPECT-FACTS-COPIES-FORMS-REWRITES, SELFHOST-GRAPH-EXPORT-CYCLES-WAVES, SELFHOST-CODE-QUERIES-CHECKED-SOURCE, SELFHOST-BIND-C-RUNS-COMPILER-BINDC, SELFHOST-WORK-RUNS-THE-WORK-PROGRAM, SELFHOST-DIAGNOSTICS-ANSWERS-AS-CHECK, SELFHOST-TASK-LIST-READS-THE-TASK-TREE, SELFHOST-TASK-RUNS-A-TASK-AND-ITS-VERDICT, SELFHOST-TASK-GEN-RUNS-THE-GENERATORS, SELFHOST-BUDGET-RUNS-A-COMMAND-UNDER-ITS-BUDGET, SELFHOST-CONFORM-JUDGES-A-TRACE, SELFHOST-DEV-WATCHES-AND-RERUNS, SELFHOST-TSMAP-MAPS-A-TS-PROJECT, GOFREE-CHECK-WANT-JUDGES-DIAGNOSTIC-FIXTURES, LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD, SELFHOST-GET-RESOLVES-WITHOUT-GO, NB2-BUILD-LIB-WRITES-A-NATIVE-ARCHIVE-AND-HEADER, NB2-BUILD-LIB-WRITES-A-SHARED-OBJECT, TSFFI-BINDS-THE-NATIVE-SHARED-OBJECT, STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS, STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS, STD-EXEC-START-WITH-PTY-HAS-NATIVE-ROWS, STD-EXEC-START-INTERACTIVE-HAS-NATIVE-ROWS, STD-EXEC-MEM-SESSIONS-TYPE-AND-STREAMS-HAVE-ERGO-ROWS, STD-EXEC-MEM-DETACHED-OUTCOMES-HAVE-ERGO-ROWS, SPEC-STD-SQL-ON-THE-NATIVE-ROUTE, STD-SQL-HOST-HAS-NATIVE-ROWS, STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS, STD-NET-UNIX-SOCKETS-HAVE-NATIVE-ROWS, STD-NET-FD-ADOPT-AND-OPEN-HAVE-NATIVE-ROWS, STD-NETTEST-PIPE-HAS-AN-ERGO-ROW, STD-HTTP-LISTEN-HAS-AN-ERGO-ROW, STD-HTTP1-WIRE-CODEC-IS-ERGO, STD-HTTP-SERVE-HAS-AN-ERGO-ROW, STD-HTTP-SEND-HAS-AN-ERGO-ROW, STD-HTTP-SEND-INTO-AND-BODY-FILE-HAVE-ERGO-ROWS, STD-HTTP-FETCH-ROWS-FOLLOW-REDIRECTS-IN-ERGO, STD-RPC-CALL-AND-NEXT-ID-HAVE-ERGO-ROWS, LC-SPEC-STD-CRYPTO-TLS-DNS, STD-TESTING-HOOKS-HAVE-ERGO-ROWS, STD-TESTING-EVIDENCE-AND-SCRIPT-REPORT-HAVE-ROWS, STD-TESTING-ALLOCS-PER-RUN-HAS-A-NATIVE-ROW, STD-UI-GROUP-ARGS-AND-TRACE-HAVE-ERGO-ROWS, STD-PROFILE-HOST-HAS-NATIVE-ROWS, STD-ACTOR-HOLD-AND-NO-TIMER-HAVE-ROWS, SPEC-STD-ACTOR-ON-THE-NATIVE-RUNTIME, STD-ACTOR-IS-A-NATIVE-HANDLE-WITH-START-SEND-STOP, STD-HMAC-SHA1-AND-KEYED-SUMS-HAVE-ERGO-ROWS, STD-TOTP-HOTP-HAS-ERGO-ROWS, STD-TZ-HOST-READS-THE-ZONE-WITH-ERGO-ROWS, STD-TZ-LAW-ORACLE-HAS-ERGO-ROWS, STD-CSV-FORMAT-HAS-AN-ERGO-ROW, STD-EMBED-EMPTY-FS-HAS-AN-ERGO-ROW, STD-EXPLORE-REPLAY-HAS-AN-ERGO-ROW, STD-SHA512-GO-ORACLE-HAS-A-ROW, STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS, STD-PROCESS-START-HAS-NATIVE-ROWS, STD-PRELUDE-SLEEP-HAS-A-C-ROW, STD-TASK-LIMIT-STEPS-HAS-A-C-ROW, STD-TASK-ALARM-IS-ERGO-OVER-THE-ALARM-CLOCK, STD-TASKS-RACE-IS-ERGO-OVER-A-SET, STD-TASKS-SUPERVISED-SET-IS-A-NATIVE-SET-POLICY, LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE, GOFREE-ROWS-SCRIPT-RUNS-EVERY-COMMAND-UNDER-ENV-I, EXAMPLES-WAVE-PASSES-THE-GOFREE-ROWS, NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT, NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT | planned |
| GOFREE-ROWS-PASS-ON-LINUX-ARM64-UNDER-QEMU | OPUS | 100 | ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS, M1-GOFREE-ROWS-ALL-PASS-ON-LINUX-AMD64 | planned |
| GOFREE-ROWS-PASS-ON-A-MAC | MAC | 100 | ERGO-BUILD-ON-A-MAC-RUNS-HELLO, NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64, M1-GOFREE-ROWS-ALL-PASS-ON-LINUX-AMD64 | planned |

## R4 and R5, planner K's slice: the repository without Go, then the deletion of Go (123 units; roadmap/K/units.json, census and plan in roadmap/K/planner.md)
Not screened yet. Six JOIN units stand in for other planners' ids and are replaced by the real ids. Owner asked 12-11 (the UI hosts after Go; import go; the seed and the Go controls). 54 units have no dependency.
| id | who | min | depends on | state |
|---|---|---|---|---|
| HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW | MAC | 110 | - | planned |
| MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY | MAC | 90 | - | planned |
| MUTANTS-ERGO-CHECK-TOUCHED-JUDGES-ROWS-OF-CHANGED-FILES | OPUS | 110 | MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY | planned |
| MUTANTS-ERGO-RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE | OPUS | 100 | - | planned |
| MUTANTS-ERGO-JUDGES-EXAMPLES-KILLERS-BY-RECORDED-CASES | OPUS | 110 | MUTANTS-ERGO-RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE | planned |
| MUTANTS-ERGO-BOUNDS-EACH-KILLER-RUN | OPUS | 90 | MUTANTS-ERGO-RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE | planned |
| HYGIENE-LEDGER-RULES-HAVE-ERGO-TWINS | OPUS | 110 | MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY | planned |
| HYGIENE-DOC-RULES-HAVE-ERGO-TWINS | MAC | 110 | - | planned |
| HYGIENE-SPEC-CITATION-RULES-HAVE-ERGO-TWINS | OPUS | 110 | - | planned |
| HYGIENE-TEXT-SCAN-RULES-HAVE-ERGO-TWINS | MAC | 100 | HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW | planned |
| HYGIENE-PATH-RULES-HAVE-ERGO-TWINS | MAC | 90 | HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW | planned |
| HYGIENE-COMPILER-SOURCE-RULES-HAVE-ERGO-TWINS | OPUS | 110 | - | planned |
| SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | OPUS | 100 | - | planned |
| MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER | OPUS | 110 | MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY, MUTANTS-ERGO-CHECK-TOUCHED-JUDGES-ROWS-OF-CHANGED-FILES, MUTANTS-ERGO-RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE, MUTANTS-ERGO-JUDGES-EXAMPLES-KILLERS-BY-RECORDED-CASES, MUTANTS-ERGO-BOUNDS-EACH-KILLER-RUN, SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER | OPUS | 100 | HYGIENE-LEDGER-RULES-HAVE-ERGO-TWINS, HYGIENE-DOC-RULES-HAVE-ERGO-TWINS, HYGIENE-SPEC-CITATION-RULES-HAVE-ERGO-TWINS, HYGIENE-TEXT-SCAN-RULES-HAVE-ERGO-TWINS, HYGIENE-PATH-RULES-HAVE-ERGO-TWINS, HYGIENE-COMPILER-SOURCE-RULES-HAVE-ERGO-TWINS, SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| AGREEJUDGE-GO-DELETED | DEEPSEEK | 45 | NB2-ORACLE-SCRIPTS-JUDGE-WITH-NB2-NOT-GO | planned |
| UNITCHECK-GO-DELETED | DEEPSEEK | 40 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| LAND-REACH-RUNS-THE-ERGO-BINARY | DEEPSEEK | 50 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO | OPUS | 90 | - | planned |
| LAND-FORMAT-AND-STD-LINES-RUN-IN-ERGO | OPUS | 110 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| LAND-NATIVE-EXTERNS-LINE-RUNS-IN-ERGO | DEEPSEEK | 60 | - | planned |
| TASK-GRAPH-AND-KEYS-ARE-AN-ERGO-PACKAGE | OPUS | 110 | - | planned |
| ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS | OPUS | 110 | TASK-GRAPH-AND-KEYS-ARE-AN-ERGO-PACKAGE, MUTANTS-ERGO-BOUNDS-EACH-KILLER-RUN, SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| ERGO-CLI-TASK-GEN-CHECK-NAMES-A-STALE-GENERATED-FILE | OPUS | 90 | ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS | planned |
| GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | OPUS | 110 | ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS, RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER, ERGO-CLI-TASK-GEN-CHECK-NAMES-A-STALE-GENERATED-FILE | planned |
| ERGOTESTS-STEPS-RUN-ERGO-TEST | OPUS | 100 | GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER | planned |
| EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER | OPUS | 110 | GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| CONFORMANCE-CHECKS-RUN-IN-ERGO | OPUS | 110 | GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| DOWNSTREAM-CHECK-RUNS-WITHOUT-GO | DEEPSEEK | 70 | GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO | DEEPSEEK | 90 | GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| GATE-TASK-SKIPS-WHAT-A-DIFF-CANNOT-REACH | OPUS | 100 | ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS | planned |
| VERIFY-RUNNER-STEPS-AND-TESTS-RUN-WITHOUT-GO | DEEPSEEK | 80 | GATE-TASK-SKIPS-WHAT-A-DIFF-CANNOT-REACH, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER, GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| AGREE-AUTHORED-PROGRAMS-RECORD-THEIR-OBSERVATION | OPUS | 110 | - | planned |
| AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS | OPUS | 100 | - | planned |
| AGREE-LANDING-LINE-JUDGES-AGAINST-THE-RECORD | OPUS | 90 | AGREE-AUTHORED-PROGRAMS-RECORD-THEIR-OBSERVATION, AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS | planned |
| CHECK-WANT-FIXTURES-RUN-IN-THE-ERGO-CLI | OPUS | 100 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS | OPUS | 110 | CHECK-WANT-FIXTURES-RUN-IN-THE-ERGO-CLI | planned |
| CHECK-AGREEMENT-SITES-ARE-DECIDED-AS-MARKED-FIXTURES | OPUS | 100 | CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS | planned |
| CHECK-AGREEMENT-RATCHET-RETIRED | OPUS | 70 | CHECK-AGREEMENT-SITES-ARE-DECIDED-AS-MARKED-FIXTURES, GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT | OPUS | 30 | - | planned |
| JOIN-ERGO-CLI-ANSWERS-EVERY-VERB-THE-REPO-CALLS | OPUS | 30 | - | planned |
| JOIN-NATIVE-TEST-PASSES-COMPILER-STD-AND-MODULES | OPUS | 30 | - | planned |
| JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO | OPUS | 30 | - | planned |
| JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO | OPUS | 30 | - | planned |
| NATIVE-SEED-IS-LOCKED-AND-FETCHED-BY-BUILD-ERGO | OPUS | 110 | JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT, SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED | OPUS | 80 | NATIVE-SEED-IS-LOCKED-AND-FETCHED-BY-BUILD-ERGO | planned |
| CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI | OPUS | 100 | BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED, JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT, JOIN-ERGO-CLI-ANSWERS-EVERY-VERB-THE-REPO-CALLS, JOIN-NATIVE-TEST-PASSES-COMPILER-STD-AND-MODULES, AGREE-LANDING-LINE-JUDGES-AGAINST-THE-RECORD, EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER, RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER, GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | planned |
| GATE-PASSES-WITH-NO-GO-ON-PATH | OPUS | 90 | CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI, GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK, ERGOTESTS-STEPS-RUN-ERGO-TEST, EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER, CONFORMANCE-CHECKS-RUN-IN-ERGO, DOWNSTREAM-CHECK-RUNS-WITHOUT-GO, WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER, RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER, JOIN-NATIVE-TEST-PASSES-COMPILER-STD-AND-MODULES | planned |
| LANEWORK-WARMS-AND-TESTS-WITHOUT-GO | OPUS | 100 | CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI | planned |
| OFF-GO-COMPILER-CHECK-EXPR-TYPER-AGREEMENT-ROWS | OPUS | 110 | - | planned |
| OFF-GO-COMPILER-CHECK-EXPR-CALL-AGREEMENT-ROWS | OPUS | 110 | - | planned |
| OFF-GO-COMPILER-CHECK-DIAG-AGREEMENT-ROWS | DEEPSEEK | 50 | - | planned |
| OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS | OPUS | 90 | - | planned |
| OFF-GO-COMPILER-CHECK-EXPR-CALL-TYPES-ROWS | OPUS | 110 | - | planned |
| OFF-GO-COMPILER-CHECK-LOAD-SHARING-ROWS | OPUS | 80 | - | planned |
| OFF-GO-COMPILER-FORMAT-SEED-AGREEMENT-ROWS | OPUS | 110 | - | planned |
| OFF-GO-COMPILER-FORMAT-LAYOUT-MODEL-AND-WORK-ROWS | OPUS | 100 | - | planned |
| OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS | MAC | 100 | - | planned |
| OFF-GO-COMPILER-SYNTAX-CHECKER-AND-WANT-ROWS | MAC | 110 | - | planned |
| OFF-GO-COMPILER-NATIVERT-HOST-PRIMITIVE-ROWS | OPUS | 110 | - | planned |
| OFF-GO-COMPILER-NATIVERT-EXEC-AND-TERM-ROWS | OPUS | 110 | - | planned |
| OFF-GO-COMPILER-EVAL-COPIES-ROWS | OPUS | 90 | - | planned |
| OFF-GO-COMPILER-NB2-EMIT-COPIES-ROWS | OPUS | 70 | - | planned |
| OFF-GO-COMPILER-NB2-FROMCHECK-COPIES-ROWS | OPUS | 70 | - | planned |
| OFF-GO-COMPILER-CACHEKEY-AGREEMENT-ROWS | DEEPSEEK | 60 | - | planned |
| OFF-GO-COMPILER-REPORT-AGREEMENT-ROW | DEEPSEEK | 50 | - | planned |
| OFF-GO-COMPILER-SOURCE-AGREEMENT-ROW | DEEPSEEK | 50 | - | planned |
| OFF-GO-EXAMPLES-EDITOR-GUI-CONTROL-ROWS | OPUS | 110 | - | planned |
| OFF-GO-EXAMPLES-DRAW-GUI-CANVAS-ROWS | OPUS | 110 | - | planned |
| OFF-GO-EXAMPLES-DRAW-GUI-WINDOW-AND-SCRIPT-ROWS | OPUS | 90 | OFF-GO-EXAMPLES-DRAW-GUI-CANVAS-ROWS | planned |
| OFF-GO-EXAMPLES-DASH-GUI-FEED-AND-PANEL-ROWS | OPUS | 110 | - | planned |
| OFF-GO-EXAMPLES-DASH-GUI-SCREEN-AND-SCRIPT-ROWS | OPUS | 100 | OFF-GO-EXAMPLES-DASH-GUI-FEED-AND-PANEL-ROWS | planned |
| OFF-GO-EXAMPLES-STARS-GUI-CONTROL-ROWS | OPUS | 100 | - | planned |
| OFF-GO-EXAMPLES-TOMLPARSE-CONTROL-ROWS | MAC | 100 | - | planned |
| OFF-GO-EXAMPLES-STATION-STATS-CONTROL-ROWS | MAC | 100 | - | planned |
| OFF-GO-EXAMPLES-LZPACK-CONTROL-ROWS | MAC | 100 | - | planned |
| OFF-GO-EXAMPLES-TWIG-CONTROL-ROWS | MAC | 100 | - | planned |
| OFF-GO-EXAMPLES-LINT-POLICY-PACK-ROWS | OPUS | 100 | - | planned |
| OFF-GO-EXAMPLES-LEASE-SYNC-DIAGNOSTIC-ROW | DEEPSEEK | 45 | CHECK-WANT-FIXTURES-RUN-IN-THE-ERGO-CLI | planned |
| OFF-GO-EXAMPLES-LIMITER-GENERATED-RPC-ROW | DEEPSEEK | 45 | - | planned |
| OFF-GO-MODULES-ATLAS-KERNEL-WORKER-SNAPSHOT-ROW | OPUS | 60 | - | planned |
| GO-RESEARCH-AND-RECEIPT-PROGRAMS-ARE-DELETED-OR-NAMED | DEEPSEEK | 45 | HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW | planned |
| STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL | MAC | 80 | - | planned |
| STD-OS-ERRNO-TEXTS-ARE-AUTHORED-NOT-COPIED-FROM-GO | DEEPSEEK | 50 | - | planned |
| STD-TZ-ZONES-ARE-WRITTEN-FROM-A-ZIC-TREE-WITHOUT-GO | MAC | 100 | ERGO-CLI-TASK-GEN-CHECK-NAMES-A-STALE-GENERATED-FILE | planned |
| STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO | MAC | 110 | - | planned |
| STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO | OPUS | 110 | - | planned |
| BENCH-EVIDENCE-TOOLS-RUN-WITHOUT-GO | OPUS | 110 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | planned |
| GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER | OPUS | 100 | CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER, JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO | planned |
| STD-LAW-LEDGER-IS-WRITTEN-WITHOUT-GO | OPUS | 100 | ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS, SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT, ERGO-CLI-TASK-GEN-CHECK-NAMES-A-STALE-GENERATED-FILE | planned |
| ATLASCMDS-GENERATOR-RUNS-WITHOUT-GO | DEEPSEEK | 50 | - | planned |
| JOIN-NATIVE-CALLS-A-C-FUNCTION-DECLARED-EXTERN-C | OPUS | 30 | - | planned |
| MODULES-CONVENIENCE-GO-IMPORTS-USE-STD | DEEPSEEK | 60 | - | planned |
| MODULES-GIT-LOCKS-HOST-USES-STD-NOT-GO-OS | OPUS | 100 | - | planned |
| MODULES-SQLITE-CSQLITE-BINDS-THE-C-LIBRARY | OPUS | 110 | JOIN-NATIVE-CALLS-A-C-FUNCTION-DECLARED-EXTERN-C | planned |
| MODULES-SQLITE-BINDS-C-SQLITE-NOT-THE-GO-DRIVER | OPUS | 110 | MODULES-SQLITE-CSQLITE-BINDS-THE-C-LIBRARY, MODULES-CONVENIENCE-GO-IMPORTS-USE-STD | planned |
| MODULES-ATLAS-LUAUVM-BINDS-C-WITHOUT-THE-GO-SHIM | OPUS | 110 | JOIN-NATIVE-CALLS-A-C-FUNCTION-DECLARED-EXTERN-C | planned |
| MODULES-IMAGE-ORACLE-HOLDS-RECORDED-IMAGES-NOT-GO | MAC | 100 | - | planned |
| MODULES-SIMD-SCAN-HAS-NO-GO-KERNELS | OPUS | 90 | - | planned |
| EXAMPLES-ALLOC-COUNTS-USE-STD-TESTING-NOT-GO | DEEPSEEK | 45 | - | planned |
| EXAMPLES-ADMIT-HAS-AN-ERGO-SEMAPHORE | MAC | 90 | - | planned |
| EXAMPLES-GOINTEROP-LEAVES-WITH-IMPORT-GO | DEEPSEEK | 45 | - | planned |
| HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION | OPUS | 110 | - | planned |
| GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED | OPUS | 90 | CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI, GATE-PASSES-WITH-NO-GO-ON-PATH, JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO, JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO, LANEWORK-WARMS-AND-TESTS-WITHOUT-GO, HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION, GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER | planned |
| MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED | OPUS | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER | planned |
| RESIDUE-GO-RUNNER-DELETED | DEEPSEEK | 45 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER | planned |
| LAND-DROPS-THE-GO-DERIVED-STEPS | OPUS | 110 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, LAND-FORMAT-AND-STD-LINES-RUN-IN-ERGO, LAND-NATIVE-EXTERNS-LINE-RUNS-IN-ERGO, LAND-REACH-RUNS-THE-ERGO-BINARY, NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO, CHECK-AGREEMENT-RATCHET-RETIRED | planned |
| EXAMPLES-GO-RUNNER-DELETED | DEEPSEEK | 60 | EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER, GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED | planned |
| GATE-GO-RUNNER-DELETED | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GATE-PASSES-WITH-NO-GO-ON-PATH | planned |
| AGREE-GO-ORACLE-RETIRED | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, AGREE-LANDING-LINE-JUDGES-AGAINST-THE-RECORD | planned |
| LINT-GO-SDK-AND-GO-PACKS-DELETED | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, OFF-GO-EXAMPLES-LINT-POLICY-PACK-ROWS | planned |
| GO-DELETE-CMD-ERGO | OPUS | 90 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, LAND-DROPS-THE-GO-DERIVED-STEPS, GATE-GO-RUNNER-DELETED, EXAMPLES-GO-RUNNER-DELETED, MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED, RESIDUE-GO-RUNNER-DELETED, ERGOTESTS-STEPS-RUN-ERGO-TEST, HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION, LINT-GO-SDK-AND-GO-PACKS-DELETED | planned |
| GO-DELETE-SELFHOSTCHECK-AND-CLOSURE | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, CHECK-AGREEMENT-RATCHET-RETIRED, LAND-DROPS-THE-GO-DERIVED-STEPS, HYGIENE-COMPILER-SOURCE-RULES-HAVE-ERGO-TWINS, OFF-GO-COMPILER-CHECK-EXPR-TYPER-AGREEMENT-ROWS, OFF-GO-COMPILER-CHECK-EXPR-CALL-AGREEMENT-ROWS, OFF-GO-COMPILER-CHECK-DIAG-AGREEMENT-ROWS, OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS, OFF-GO-COMPILER-CHECK-EXPR-CALL-TYPES-ROWS, OFF-GO-COMPILER-CHECK-LOAD-SHARING-ROWS, OFF-GO-COMPILER-FORMAT-SEED-AGREEMENT-ROWS, OFF-GO-COMPILER-FORMAT-LAYOUT-MODEL-AND-WORK-ROWS, OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS, OFF-GO-COMPILER-EVAL-COPIES-ROWS, OFF-GO-COMPILER-NB2-FROMCHECK-COPIES-ROWS, OFF-GO-COMPILER-REPORT-AGREEMENT-ROW, OFF-GO-COMPILER-NATIVERT-HOST-PRIMITIVE-ROWS, OFF-GO-COMPILER-NATIVERT-EXEC-AND-TERM-ROWS | planned |
| GO-DELETE-STAGE0FRONT | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-CMD-ERGO, GO-DELETE-SELFHOSTCHECK-AND-CLOSURE, STD-LAW-LEDGER-IS-WRITTEN-WITHOUT-GO, MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED, OFF-GO-COMPILER-NB2-EMIT-COPIES-ROWS, OFF-GO-COMPILER-CACHEKEY-AGREEMENT-ROWS, CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS | planned |
| GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER, GO-DELETE-CMD-ERGO, GO-DELETE-STAGE0FRONT | planned |
| GO-DELETE-STAGE0 | OPUS | 90 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-STAGE0FRONT, GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR, GO-DELETE-CMD-ERGO, GO-DELETE-SELFHOSTCHECK-AND-CLOSURE, CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS, JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO, OFF-GO-COMPILER-SYNTAX-CHECKER-AND-WANT-ROWS, OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS, OFF-GO-COMPILER-CACHEKEY-AGREEMENT-ROWS | planned |
| GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-STAGE0, GO-DELETE-CMD-ERGO, GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR, NATIVE-SEED-IS-LOCKED-AND-FETCHED-BY-BUILD-ERGO, JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO | planned |
| GO-DELETE-GO-RUNTIME | OPUS | 80 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-STAGE0, GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR, GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP, JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO, JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO, HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION, STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL, STD-OS-ERRNO-TEXTS-ARE-AUTHORED-NOT-COPIED-FROM-GO, STD-TZ-ZONES-ARE-WRITTEN-FROM-A-ZIC-TREE-WITHOUT-GO, STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO, STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO, OFF-GO-COMPILER-NATIVERT-HOST-PRIMITIVE-ROWS, OFF-GO-COMPILER-NATIVERT-EXEC-AND-TERM-ROWS | planned |
| GO-DELETE-INTERNAL-REST | OPUS | 90 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-STAGE0, GO-DELETE-STAGE0FRONT, GO-DELETE-CMD-ERGO, GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP, GO-DELETE-GO-RUNTIME, JOIN-ERGO-CLI-ANSWERS-EVERY-VERB-THE-REPO-CALLS, MODULES-ATLAS-LUAUVM-BINDS-C-WITHOUT-THE-GO-SHIM, BENCH-EVIDENCE-TOOLS-RUN-WITHOUT-GO, GATE-GO-RUNNER-DELETED, OFF-GO-COMPILER-SOURCE-AGREEMENT-ROW, OFF-GO-EXAMPLES-LIMITER-GENERATED-RPC-ROW, OFF-GO-MODULES-ATLAS-KERNEL-WORKER-SNAPSHOT-ROW, OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS | planned |
| GO-DELETE-SCRIPTS-REST | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-CMD-ERGO, GO-DELETE-STAGE0, GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP, GO-DELETE-INTERNAL-REST, BENCH-EVIDENCE-TOOLS-RUN-WITHOUT-GO, STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL, STD-OS-ERRNO-TEXTS-ARE-AUTHORED-NOT-COPIED-FROM-GO, STD-TZ-ZONES-ARE-WRITTEN-FROM-A-ZIC-TREE-WITHOUT-GO, STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO, STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO, GATE-GO-RUNNER-DELETED, MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED, RESIDUE-GO-RUNNER-DELETED, EXAMPLES-GO-RUNNER-DELETED, ERGOTESTS-STEPS-RUN-ERGO-TEST, CONFORMANCE-CHECKS-RUN-IN-ERGO, DOWNSTREAM-CHECK-RUNS-WITHOUT-GO, AGREEJUDGE-GO-DELETED, UNITCHECK-GO-DELETED, LAND-REACH-RUNS-THE-ERGO-BINARY, NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO, LANEWORK-WARMS-AND-TESTS-WITHOUT-GO, VERIFY-RUNNER-STEPS-AND-TESTS-RUN-WITHOUT-GO, ATLASCMDS-GENERATOR-RUNS-WITHOUT-GO, STD-LAW-LEDGER-IS-WRITTEN-WITHOUT-GO, LAND-DROPS-THE-GO-DERIVED-STEPS | planned |
| STD-GO-FILES-DELETED | DEEPSEEK | 60 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED, GO-DELETE-STAGE0, GO-DELETE-STAGE0FRONT, GO-DELETE-GO-RUNTIME, LAND-NATIVE-EXTERNS-LINE-RUNS-IN-ERGO, STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL, STD-OS-ERRNO-TEXTS-ARE-AUTHORED-NOT-COPIED-FROM-GO, STD-TZ-ZONES-ARE-WRITTEN-FROM-A-ZIC-TREE-WITHOUT-GO, STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO, STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO, JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO, JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO | planned |
| GO-MODULE-FILES-AND-GENERATED-BINDINGS-DELETED | DEEPSEEK | 70 | GO-DELETE-INTERNAL-REST, GO-DELETE-SCRIPTS-REST, STD-GO-FILES-DELETED, GO-DELETE-GO-RUNTIME, GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP, GO-DELETE-STAGE0, HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION, MODULES-SQLITE-BINDS-C-SQLITE-NOT-THE-GO-DRIVER, MODULES-ATLAS-LUAUVM-BINDS-C-WITHOUT-THE-GO-SHIM, MODULES-IMAGE-ORACLE-HOLDS-RECORDED-IMAGES-NOT-GO, MODULES-SIMD-SCAN-HAS-NO-GO-KERNELS, EXAMPLES-ADMIT-HAS-AN-ERGO-SEMAPHORE, JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO | planned |
| GO-CENSUS-HOLDS-ONLY-NAMED-CONTROLS | DEEPSEEK | 60 | GO-MODULE-FILES-AND-GENERATED-BINDINGS-DELETED, GO-DELETE-INTERNAL-REST, GO-DELETE-SCRIPTS-REST, STD-GO-FILES-DELETED, GO-DELETE-GO-RUNTIME, GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP, GO-DELETE-STAGE0, GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR, GO-DELETE-STAGE0FRONT, GO-DELETE-SELFHOSTCHECK-AND-CLOSURE, GO-DELETE-CMD-ERGO, LINT-GO-SDK-AND-GO-PACKS-DELETED, HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION, GATE-GO-RUNNER-DELETED, GO-RESEARCH-AND-RECEIPT-PROGRAMS-ARE-DELETED-OR-NAMED, WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO, GATE-PASSES-WITH-NO-GO-ON-PATH | planned |


## Beside the road (directive work; it takes a lane only when no road unit is startable)
Luau as the only kernel (/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10/research/ATLAS/LUAU-ONLY-1211/units.json):
| # | id | what | depends on | who | min | state |
|---|---|---|---|---|---|---|
| 1 | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | The kernel worker drops each host frame once it has answered it: State.History is gone, a boolean says a cell  | - | OPUS | 60 | accepted (group 507 or the 506 tree) |
| 2 | ATLAS-KERNEL-WORKER-MAIN-CHOOSES-NO-HEAP-FLOOR | The worker's main chooses Go's own pace with no heap floor (a new std pace provider that also releases the run | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 3 | ATLAS-KERNEL-WORKER-MALLOC-HAS-ONE-ARENA | The worker's C side allocates from one malloc arena: no secondary arena exists after cells and snapshots | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | OPUS | 30 | accepted (group 507 or the 506 tree) |
| 4 | ATLAS-KERNEL-SNAPSHOT-WRITES-TEXT-NOT-A-TREE | A snapshot writes each global's encoding as text once: no JsonVal tree in the shim, no json.Value tree in the  | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 5 | ATLAS-KERNEL-RESTORE-READS-TEXT-NOT-A-TREE | A restore hands each stored value to the VM as the text it came in: no json.Value tree of the frame, no JsonVa | ATLAS-KERNEL-SNAPSHOT-WRITES-TEXT-NOT-A-TREE | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 6 | ATLAS-KERNEL-SNAPSHOT-NAMES-UNCHANGED-GLOBALS | A snapshot asked `since` the last one sends only the globals whose encoding changed and names the rest `same`; | ATLAS-KERNEL-SNAPSHOT-WRITES-TEXT-NOT-A-TREE | OPUS | 90 | RUNNING |
| 7 | ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT | A cell that computes past its eval's `limits.computeMs` ends with an error it cannot catch; the session and it | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 8 | ATLAS-KERNEL-COMPUTING-CELL-HEARS-ITS-HOST | While a cell computes the worker still reads its host: a cut of that cell is answered, and the worker exits wh | ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT | OPUS | 120 | RUNNING |
| 9 | ATLAS-KERNEL-SESSION-VM-HAS-A-HEAP-LIMIT | The session VM has a heap limit: a cell that allocates past it fails with an error, the worker lives and the g | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 10 | ATLAS-KERNEL-CELL-MAKES-AT-MOST-4096-CALLS | A cell's call past its 4096th fails in the cell with Bun's words and never reaches the host | ATLAS-KERNEL-WORKER-KEEPS-NO-HOST-FRAME | OPUS | 40 | accepted (group 507 or the 506 tree) |
| 11 | ATLAS-KERNEL-CELL-OUTPUT-KEEPS-HEAD-AND-TAIL | A cell's output is bounded by its eval's `limits.outputChars`: the worker keeps and sends a head and a tail an | ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT | OPUS | 75 | RUNNING |
| 12 | ATLAS-KERNEL-EVAL-GIVES-THE-CELL-ITS-CLOCK | An eval frame may carry the host's clock; the cell reads it as `kernel.clock` and `os.time()`, and a session r | ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT | OPUS | 45 | no brief yet |
| 13 | ATLAS-KERNEL-CELL-SEES-ITS-TOOL-LISTING | A cell reads its tool listing: tools.list(), tools.docs(id), tools.docs.search(query), dotted ids as paths (to | ATLAS-KERNEL-CELL-ENDS-AT-ITS-COMPUTE-LIMIT | OPUS | 120 | accepted (group 507 or the 506 tree) |
| 14 | ATLAS-KERNEL-HELD-CALL-FAILS-WITH-ITS-HANDLE | A result that says the call still runs as a handle fails the awaiting cell with StillRunning and that handle;  | ATLAS-KERNEL-CELL-SEES-ITS-TOOL-LISTING | OPUS | 120 | accepted (group 507 or the 506 tree) |
| 15 | ATLAS-KERNEL-SHELL-AND-SUBAGENT-CALLS-GIVE-HANDLES | tools.shell(input) and tools.subagent(input) give live handles with Bun's methods; tools.shell.handle(id), too | ATLAS-KERNEL-HELD-CALL-FAILS-WITH-ITS-HANDLE | OPUS | 120 | accepted (group 507 or the 506 tree) |
| 16 | ATLAS-KERNEL-CELL-ATTACHES-FILES | A cell's attach(paths...) records each file once, in order, absolute against the working directory; `ended` na | ATLAS-KERNEL-CELL-SEES-ITS-TOOL-LISTING | OPUS | 90 | RUNNING |
| 17 | ATLAS-KERNEL-TOOLS-MAP-SETTLES-EACH-ITEM | tools.map(items, fn, { concurrency }) runs fn(item, index) for each item, at most `concurrency` at once, and g | ATLAS-KERNEL-CELL-SEES-ITS-TOOL-LISTING | OPUS | 90 | accepted (group 507 or the 506 tree) |
| 18 | ATLAS-KERNEL-CELL-READS-ITS-CUT-RECORD | A cut names the maps it stopped (finished, pending, started, not started, remaining), and the next cell reads  | ATLAS-KERNEL-TOOLS-MAP-SETTLES-EACH-ITEM, ATLAS-KERNEL-HELD-CALL-FAILS-WITH-ITS-HANDLE | OPUS | 100 | RUNNING |
| 19 | ATLAS-KERNEL-FUNCTIONS-RETURN-AFTER-A-RESTART | A global function a cell declared at its top level is stored as its declaration's source and declared again by | ATLAS-KERNEL-SNAPSHOT-WRITES-TEXT-NOT-A-TREE | OPUS | 120 | RUNNING |
| 20 | ATLAS-KERNEL-CELL-LISTS-ITS-BINDINGS | kernel.bindings(filter?) lists the session's globals by name: how a restart keeps each (value or declaration), | ATLAS-KERNEL-FUNCTIONS-RETURN-AFTER-A-RESTART | OPUS | 60 | no brief yet |
| 21 | ATLAS-KERNEL-DELETES-THE-OP-WIRE-ENGINE | Delete the dead `--op` Luau engine and its port: nothing constructs it, and the worker's real wire is package  | - | OPUS | 30 | accepted (group 507 or the 506 tree) |

The render binary, from the Baku read of 12-12 (research/PRIOR-ART-BAKU/2026-12-12-round-2-root.md; the reader's table beside it):
| # | id | what | depends on | who | class | state |
|---|---|---|---|---|---|---|
| 1 | RENDER-FRAME-ANSWERS-A-FILE-AND-STATS | Over MCP and RPC a frame is answered by a written PNG's path, its size and exact statistics (mean, min, max luma; blank), never by the pixel array; a law on a solid frame's statistics and a law that the tool's reply holds no pixel array | - | OPUS | 4 (a defect on main) | no brief yet |
| 2 | APIGEN-EVERY-FAILURE-HAS-A-HINT-AND-EXAMPLES-DECODE | ergo gen api: a failure carries a hint; a documented example decodes and fits its schema; both as generated laws | - | OPUS | 4 | no brief yet |
| 3 | APIGEN-GUIDE-DESCRIBE-AND-SKILL | The generated CLI answers guide and describe <op> from the hub; the MCP instructions carry the same; ergo gen skill --check writes the skill from the Api type | 2 | OPUS | 4 | no brief yet |
| 4 | APICLI-REQUEST-FROM-FILE-OR-STDIN | A request record read from a file or stdin, flags override fields; a law that it agrees with the flags-only parse | - | DEEPSEEK | 4 | no brief yet |
| 5 | ATLAS-KERNEL-FAILED-CELL-RESTORES-ITS-BINDINGS | An atomic cell that fails leaves the session's globals as before it | the Luau round against Psychoscript's bar | OPUS | 4 | joins that planner round |
| 6 | ATLAS-KERNEL-CALLS-THE-RENDER-API-IN-PROCESS | One round is one cell: the kernel calls the render Api without a transport; first measured: a round's calls and bytes both ways | 1, the Luau round | OPUS | 5 until measured | joins that planner round |
| 7 | RENDER-NEXT-WAVE-ROWS | Tree with prefix, limit and more; model-sized previews and contact sheets; 3D projection and camera fit; progress and cancel for a range; health names the Api digest; pixel tolerance and backend name; subprocess conformance of the three binaries; an ergo bench workload; a memo for sheet tiles | 1 | planner | 5 | rows for render's next planner |

The batch merge queue in Ergo (the owner, 2026-12-12, relayed: "Yeah, let's ride it in Ergo as well. I think that'd be nice."):
| # | id | what | depends on | who | class | state |
|---|---|---|---|---|---|---|
| 1 | LANDQUEUE-IS-AN-ERGO-PROGRAM-UNDER-ITS-LAWS | The batch merge queue (intake of accepted heads, the rolling trial, a batch verified on main, the landing, the after-landing table and agreement run, hold and stop) is one Ergo program in the repository: a machine with its laws, its state in a store a restart reads, the same verdict lines as today. Today: /tmp/opencode/mq.sh (38 lines of sh) + myrunB.sh + land509f.sh + async4.sh + trial-add.sh + mac-intake.sh, state in files under /tmp/opencode/mq, no law, no model. First a SPEC unit (TLA+ model by everystate: no head lands unverified, a red batch never lands, a hold stops the next landing and nothing else, a restart loses no accepted head; the laws as failing tests), cut by one planner round from the running scripts and scripts/land. Done of the whole: one group landed by the Ergo program beside the sh loop with the same heads, then the sh loop deleted. | - | planner (Fable), then OPUS | directive | no planner round yet |

## How a unit moves (the fast lane, from Landing 507)
brief (red Done at its base) -> lane -> worker -> request file -> ACCEPT on the request and a clean merge into the rolling trial -> LANDING (merge, derived files, the three tools build, the tree checks clean, format) -> BACKGROUND: the agreement run, Dones on the merged tree, batches, ledger rows. Critical reds (main does not build; stage 2 != stage 3; a disagreement, leak or crash; workers cannot base on main) are fixed or reverted the same hour. Every other red is a known-reds row.

## Held until the native backend is done
The rename compiler/nb2 -> compiler/native (asked of the owner again, q54). Repository-wide rewrites (law co-location move, doc strings, the formatter reformat). Class 4 and 5 backlog that is not a red on main.
