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
| ERGO-TEST-READS-A-LAW-RUNS-VERDICT | An Ergo test can run a named law of an operation type against a named provider and read its verdict (tested, refuted with the counterexample, skipped), so a row that weakens a law's body is killed from Ergo by a test that hands the law a law-breaking provider and expects "refuted". Today only Go can ask (TestOrderLawsRefuteBrokenOrders, internal/stage0/stdlib/order_laws_test.go). Nearest existing to read first: the law receipt (GLOSSARY "Law receipt", "Satisfaction"), the evaluation JSON's obligations of ergo check, the code API in std. | the Mac slice, 12-11 15:0xZ: OFF-GO-STD-CMP-ORDER-LAWS handed back blocked (rows c3-transitive-true, c3-reflexive-true) | - | no brief yet: MY red; every member-law row of the Mac slice is blocked on it |
| TOOLS-REMOVE-THEIR-TEMP-AT-ANY-END | scripts/mutants removes its run directory (ergo-mutants-*) and ergo test its cache folder (ergo-test-cache-*) at any end (exit, a signal, a deadline); the mutant runner's tree copies are copy-on-write where the file system can clone. Today neither is removed: 88 folders in two hours of the Mac swarm, one live run held 18 GiB, the disk went to 3 GiB. | the Mac root, 12-11 15:3xZ | - | no brief yet (class 2: it is the swarm's own tool) |
| STD-QUEUE-LAW-SLIDING-KEEPS-THE-NEWEST-HAS-AN-IR-BODY | Under ERGO_FALLBACK=off (the lander's setting, scripts/land/land.sh) the baseline of std/queue's laws fails on the unmutated tree: "1 function bodies fall back to the text path: ergo__LawSlidingKeepsTheNewest (queue/queue.ergo)"; so no row of std/queue can be judged by an Ergo killer at a landing (row sb2-offer-ignores-capacity keeps its Go killer internal/stage0/lower:TestStdPubsubLawsRun). Done: that law's body lowers through the IR. | the Mac's std-pubsub worker, 12-11 15:3xZ | - | no brief yet (R4 blocker for std/queue's rows; its hand-back carries the command and output) |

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

## How a unit moves (the fast lane, from Landing 507)
brief (red Done at its base) -> lane -> worker -> request file -> ACCEPT on the request and a clean merge into the rolling trial -> LANDING (merge, derived files, the three tools build, the tree checks clean, format) -> BACKGROUND: the agreement run, Dones on the merged tree, batches, ledger rows. Critical reds (main does not build; stage 2 != stage 3; a disagreement, leak or crash; workers cannot base on main) are fixed or reverted the same hour. Every other red is a known-reds row.

## Held until the native backend is done
The rename compiler/nb2 -> compiler/native (asked of the owner again, q54). Repository-wide rewrites (law co-location move, doc strings, the formatter reformat). Class 4 and 5 backlog that is not a red on main.
