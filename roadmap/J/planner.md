# Planner J: R3, the toolchain runs with no Go installed (milestone M1)

Base `bd51a4b56048e4c6c5e384191411713e5f3e8f47`, lane `/workspaces/.work/ergo/plan-j` (never modified; scratch under /tmp/opencode/planj). The units are in `units.json` beside this file: 104 units, 73 OPUS, 25 DEEPSEEK, 6 MAC, 9045 minutes in all (experiment 6, test runner 15, commands 21, std rows 43, arm64 chain 8, Mach-O chain 7, milestone 4).

Every Done was run on the lane at the base and exits 1. For most units the Done's first step is a guard that names the missing law, test, row or file, so the exit shows the unit is not done, not the cause; the cause each unit removes is in its `red` field, as RAN (a command and the line it printed) or READ (file:line). Three Dones ran to their heavy step: the two built-CLI ones and the supervised-set one. The six MAC units cannot show their cause on Linux: five stop at their Darwin guard and one at a missing file.

## How the slice was measured

- The Go-free experiment: the self-hosted CLI (compiler/cmd/ergo built by bin/ergo) installed in a prefix with std at `share/ergo/std`, each command run under `env -i` with a PATH of coreutils only (logs /tmp/opencode/planj/log/exp1.log to exp4.log). check, fmt, fix, lint, build, run, build --debug, build --release, test (plain) and verify hygiene pass on a hello program. Each thing that did not pass is one unit, by cause.
- The std gap: `nb2 gap -v` over the whole of std prints `loaded: packages 227 functions 14854 lowered 13826 refused 1028`.
- The platform refusals: `ergo build --platform linux/arm64 -o OUT .` prints `ergo build: native route refused: link platform: the native route links linux/amd64 only, not linux/arm64`; the same with darwin/arm64.

## The units in order (the order of units.json: every unit comes after the units it depends on)

1. `GOFREE-OBS-COMMAND-EXIT-ZERO-ENDS-MAIN` [experiment; DEEPSEEK; 30 min; bump false] ergo query, record, replay, bench and ps end main with their own status, 0 included. Done at base: exit 1, `query host exit 2 (the line before it, from the built CLI's standard error: 'ergo query: removed in v1; use ergo inspect instead')`
2. `GOFREE-RECORD-FINDS-STD-BY-STDROOT` [experiment; DEEPSEEK; 60 min; bump true] ergo record finds std where ergo check finds it: one walk, stdroot.Find. Done at base: exit 1, `compiler/obs/native/native.ergo does not ask stdroot.Find`
3. `GOFREE-MUTANTS-RUN-THE-RUNNING-EXECUTABLE` [experiment; DEEPSEEK; 45 min; bump false] ergo mutants judges each mutant with the running executable, not with an `ergo` on PATH. Done at base: exit 1, `missing MutantsRunTheRunningExecutable in compiler/cmd/ergo`
4. `GOFREE-MUTANTS-REFUSED-KILLER-IS-NOT-A-KILL` [experiment; DEEPSEEK; 45 min; bump false] ergo mutants counts a kill only when the killer ran and failed; a refused run is an error of the ledger run. Done at base: exit 1, `missing ARefusedKillerRunIsNotAKill in compiler/cmd/ergo`
5. `GOFREE-VERSION-NAMES-THE-BUILD-NOT-DRIVER-S6` [experiment; DEEPSEEK; 40 min; bump false] ergo version prints the build's version from compiler/ergoversion and no Go toolchain line. Done at base: exit 1, `missing VersionPrintsTheBuildsVersion in compiler/cmd/ergo`
6. `CHECK-MACHINES-ALIAS-LITERAL-REPORTS-AN-UNKNOWN-FIELD` [experiment; OPUS; 75 min; bump false] ergo check reports S104 for `machines.Stay[M]{State: m}` as stage 0 does. Done at base: exit 1, `missing AnAliasedDecisionLiteralNamesOnlyItsFields in compiler/check/expr`
7. `EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION` [test runner; OPUS; 90 min; bump false] The evaluator's match in machines.Next takes Enter, Stay, Emit and Tell: std's law NextTakesItsState holds evaluated. Done at base: exit 1, `missing EvaluatedNextTakesTheDecisionsState in compiler/testexec`
8. `EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST` [test runner; OPUS; 75 min; bump false] A call the evaluator cannot make (a context-bound operation, an extern with no native) leaves the test undecided, never FAIL. Done at base: exit 1, `missing AnEvaluatorGapIsUndecided in compiler/testexec`
9. `ERGO-TEST-FILTER-FLAGS-RUN-ON-THE-EVALUATOR` [test runner; DEEPSEEK; 60 min; bump false] ergo test -k PATTERN, --skip and --skip-law select what the evaluator runs. Done at base: exit 1, `missing FilterFlagsSelectWhatTheEvaluatorRuns in compiler/cmd/ergo`
10. `ERGO-TEST-REFINEMENT-LAW-HAS-ITS-DECLARED-NAME` [test runner; OPUS; 60 min; bump false] `type Count int where ...` is answered as `ok law CountWhere (100 cases)` by the self-hosted ergo test. Done at base: exit 1, `missing ARefinementsLawIsAnsweredByName in compiler/cmd/ergo`
11. `NB2-ASSERTS-LOAD-THE-ROW-PACKAGES-A-TEST-REACHES` [test runner; OPUS; 60 min; bump true] `ergo-nb2 test` runs a test that formats a number: the row's package (strconv) is loaded for tests as it is for laws and builds. Done at base: exit 1, `missing ATestReachesARowPackageItDoesNotImport in compiler/cmd/ergo-nb2`
12. `NB2-LAWS-RUN-A-REFINEMENTS-WITNESS-LAW` [test runner; OPUS; 75 min; bump true] `ergo-nb2 test` answers `law CountWhere` for `type Count int where ...`. Done at base: exit 1, `missing ARefinementsLawIsListedAndJudged in compiler/nb2/laws`
13. `NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT` [test runner; OPUS; 80 min; bump true] A law the nb2 runner does not run is reported REFUSED with its cause; PASS is printed only when every declared law ran. Done at base: exit 1, `missing EveryDeclaredLawIsRunOrRefusedByName in compiler/nb2/laws`
14. `NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT` [test runner; OPUS; 110 min; bump true; after NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT] The nb2 runner runs a law whose body binds every capability it uses in a `with context` block. Done at base: exit 1, `missing ALawBindingItsOwnContextIsRun in compiler/nb2/laws`
15. `NB2-LAW-STRINGS-DRAW-WHAT-THE-GO-ROUTE-DRAWS` [test runner; OPUS; 90 min; bump true] nb2's drawn strings cover the lengths stage 0 draws: std/archive's two `sometimes` laws pass on the nb2 runner. Done at base: exit 1, `missing DrawnStringsReachPastAHundredBytes in compiler/nb2/laws`
16. `ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES` [test runner; OPUS; 110 min; bump true; after 5 units] ergo test hands what the evaluator leaves undecided to the nb2 runner: a member law and an effectful law are answered. Done at base: exit 1, `missing WhatTheEvaluatorRefusesTheNb2RunnerAnswers in compiler/cmd/ergo`
17. `ERGO-TEST-REPLAYS-STORED-CASES` [test runner; OPUS; 90 min; bump false] ergo test replays a law's stored cases from ergo.cases before it draws, as stage 0 does. Done at base: exit 1, `missing AStoredCaseIsReplayedBeforeTheDraws in compiler/cmd/ergo`
18. `ERGO-TEST-WRITES-A-RECEIPT` [test runner; OPUS; 75 min; bump false] ergo test --receipt FILE writes the run's receipt from the self-hosted runner. Done at base: exit 1, `missing TestReceiptRecordsTheRunsVerdicts in compiler/cmd/ergo`
19. `ERGO-TEST-EMITTED-RUNS-ONE-NATIVE-TEST-IMAGE` [test runner; OPUS; 110 min; bump true; after ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES] ergo test --emitted links one native test image per package and runs it; --debug keeps its symbols, -work keeps its folder. Done at base: exit 1, `missing EmittedRunsOneNativeTestImage in compiler/cmd/ergo`
20. `ERGO-TEST-STATES-TRACE-AND-TAPES-ARE-ANSWERED` [test runner; OPUS; 90 min; bump false; after ERGO-TEST-EMITTED-RUNS-ONE-NATIVE-TEST-IMAGE, ERGO-TEST-FILTER-FLAGS-RUN-ON-THE-EVALUATOR, ERGO-TEST-WRITES-A-RECEIPT] ergo test --states N bounds a machine law's search; --trace and --tapes print a scene test's steps and tapes. Done at base: exit 1, `compiledTierFlag still refuses flags in compiler/cmd/ergo/test_cmd.ergo`
21. `ERGO-TEST-STD-VERDICTS-AGREE-WITH-STAGE0` [test runner; OPUS; 100 min; bump false; after EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION, EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST] A checked-in script compares the self-hosted ergo test with bin/ergo over std, package by package, and holds zero differing verdicts. Done at base: exit 1, `missing scripts/examples/test-agree.sh`
22. `SELFHOST-GEN-RUNS-COMPILER-GEN` [commands; DEEPSEEK; 75 min; bump false] ergo gen writes and checks generated packages with compiler/gen. Done at base: exit 1, `missing GenWritesWhatGenDirGenerates in compiler/cmd/ergo`
23. `SELFHOST-INSPECT-API-MACHINE-DEPS` [commands; OPUS; 100 min; bump false] ergo inspect api, machine and deps print a package's surface, machines and dependencies from the Ergo checker. Done at base: exit 1, `missing InspectPrintsApiMachineAndDeps in compiler/cmd/ergo`
24. `SELFHOST-INSPECT-FACTS-COPIES-FORMS-REWRITES` [commands; OPUS; 100 min; bump false; after SELFHOST-INSPECT-API-MACHINE-DEPS] ergo inspect facts, copies, forms and rewrites print the checker's facts from the Ergo checker. Done at base: exit 1, `missing InspectPrintsFactsCopiesFormsAndRewrites in compiler/cmd/ergo`
25. `SELFHOST-GRAPH-EXPORT-CYCLES-WAVES` [commands; OPUS; 100 min; bump false] ergo graph export, cycles and waves answer from std/codegraph over the Ergo checker's rows. Done at base: exit 1, `missing GraphExportsCyclesAndWaves in compiler/cmd/ergo`
26. `SELFHOST-CODE-QUERIES-CHECKED-SOURCE` [commands; OPUS; 110 min; bump false] ergo code answers its queries from std/code over the Ergo checker's tables. Done at base: exit 1, `missing CodeAnswersItsQueries in compiler/cmd/ergo`
27. `SELFHOST-BIND-C-RUNS-COMPILER-BINDC` [commands; DEEPSEEK; 75 min; bump false] ergo bind c writes a C header's binding with compiler/bindc. Done at base: exit 1, `missing BindCWritesTheBinding in compiler/cmd/ergo`
28. `SELFHOST-WORK-RUNS-THE-WORK-PROGRAM` [commands; DEEPSEEK; 40 min; bump false] ergo work runs the work program beside the running executable, else from PATH, with its status. Done at base: exit 1, `missing WorkRunsTheWorkProgramWithItsStatus in compiler/cmd/ergo`
29. `SELFHOST-DIAGNOSTICS-ANSWERS-AS-CHECK` [commands; DEEPSEEK; 45 min; bump false] ergo diagnostics prints a file's or folder's diagnostics as stage 0 does, from the self-hosted check. Done at base: exit 1, `missing DiagnosticsPrintsWhatCheckFinds in compiler/cmd/ergo`
30. `SELFHOST-TASK-LIST-READS-THE-TASK-TREE` [commands; OPUS; 110 min; bump false] ergo task --list prints a module's tasks, and with --affected the ones a change reaches, from an Ergo port of internal/task's tree. Done at base: exit 1, `missing TaskListNamesEachTaskOnce in compiler/cmd/ergo`
31. `SELFHOST-TASK-RUNS-A-TASK-AND-ITS-VERDICT` [commands; OPUS; 110 min; bump false; after SELFHOST-TASK-LIST-READS-THE-TASK-TREE] ergo task TASK runs the task's command in its copy and stores its verdict, from an Ergo port. Done at base: exit 1, `missing ATaskRunsOnceForUnchangedInputs in compiler/cmd/ergo`
32. `SELFHOST-TASK-GEN-RUNS-THE-GENERATORS` [commands; OPUS; 100 min; bump false; after SELFHOST-TASK-RUNS-A-TASK-AND-ITS-VERDICT] ergo task gen runs a module's declared generators and --check reports a stale output. Done at base: exit 1, `missing TaskGenCheckSeesAStaleOutput in compiler/cmd/ergo`
33. `SELFHOST-BUDGET-RUNS-A-COMMAND-UNDER-ITS-BUDGET` [commands; OPUS; 110 min; bump false] ergo budget -- COMMAND runs the command inside the memory scope compiler/budget decides. Done at base: exit 1, `missing BudgetRunsTheCommandInTheDecidedScope in compiler/cmd/ergo`
34. `SELFHOST-CONFORM-JUDGES-A-TRACE` [commands; OPUS; 110 min; bump false] ergo conform and ergo verify conform judge a recorded trace against a machine with the Ergo evaluator. Done at base: exit 1, `missing ConformFindsTheFirstRejectedStep in compiler/cmd/ergo`
35. `SELFHOST-DEV-WATCHES-AND-RERUNS` [commands; OPUS; 110 min; bump false] ergo dev rebuilds and restarts a program when its sources change, with the native build. Done at base: exit 1, `missing DevRebuildsOnlyAfterAChange in compiler/cmd/ergo`
36. `SELFHOST-TSMAP-MAPS-A-TS-PROJECT` [commands; OPUS; 110 min; bump false] ergo tsmap answers from an Ergo port of internal/tsproj's mapper and project. Done at base: exit 1, `missing TsmapMapsAPositionBothWays in compiler/cmd/ergo`
37. `GOFREE-CHECK-WANT-JUDGES-DIAGNOSTIC-FIXTURES` [commands; OPUS; 75 min; bump false] ergo check --want FIXTURE|DIR judges `// want` fixtures with the self-hosted checker. Done at base: exit 1, `missing CheckWantJudgesAFixtureByItsComments in compiler/cmd/ergo`
38. `LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD` [commands; OPUS; 100 min; bump false] docs/specs/packages.md settles ergo.mod, ergo.lock, fetch and verify without the go command. Done at base: exit 1, `no output: docs/specs/packages.md does not exist`
39. `SELFHOST-GET-RESOLVES-WITHOUT-GO` [commands; OPUS; 110 min; bump false; after LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD] ergo get resolves, fetches and locks a module with compiler/toolchain, with no go command. Done at base: exit 1, `missing GetLocksWhatItFetched in compiler/cmd/ergo`
40. `NB2-BUILD-LIB-WRITES-A-NATIVE-ARCHIVE-AND-HEADER` [commands; OPUS; 110 min; bump true] ergo build --lib writes a static archive of the package's native objects and a C header of its exported functions. Done at base: exit 1, `missing BuildLibWritesANativeArchiveAndHeader in compiler/cmd/ergo`
41. `NB2-BUILD-LIB-WRITES-A-SHARED-OBJECT` [commands; OPUS; 110 min; bump true; after NB2-BUILD-LIB-WRITES-A-NATIVE-ARCHIVE-AND-HEADER] ergo build --lib --shared links lib<name>.so that a C program can load and call. Done at base: exit 1, `missing ASharedObjectExportsItsFunctions in compiler/objfmt`
42. `TSFFI-BINDS-THE-NATIVE-SHARED-OBJECT` [commands; OPUS; 90 min; bump false; after NB2-BUILD-LIB-WRITES-A-SHARED-OBJECT] ergo build --lib --shared --ts writes the .d.ts and the bun:ffi loader that name the shared object's symbols. Done at base: exit 1, `missing TheTsBindingNamesEachExportedSymbol in compiler/cmd/ergo`
43. `STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS` [std rows; OPUS; 110 min; bump true] exec.PTY is an Ergo-bodied type over C rows that open, size, read, write, duplicate and close a terminal master. Done at base: exit 1, `missing PTYOpenResizeEchoAgreesWithGo in std/exec`
44. `STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS` [std rows; OPUS; 80 min; bump true; after STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS] exec.Pipe is an Ergo-bodied type over the descriptor c rows, opened by pipe2 and adopted by number. Done at base: exit 1, `missing PipeCarriesBytesAsGo in std/exec`
45. `STD-EXEC-START-WITH-PTY-HAS-NATIVE-ROWS` [std rows; OPUS; 110 min; bump true; after STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS] A child started or spawned on a terminal's slave side runs through c rows of ergo_exec.c. Done at base: exit 1, `missing StartWithPTYEchoesAsGo in std/exec`
46. `STD-EXEC-START-INTERACTIVE-HAS-NATIVE-ROWS` [std rows; OPUS; 110 min; bump true; after STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS] An interactive child with piped or filed standard streams starts through the native rows, confined to a root when asked. Done at base: exit 1, `missing StartInteractiveRoutesStreamsAsGo in std/exec`
47. `STD-EXEC-MEM-SESSIONS-TYPE-AND-STREAMS-HAVE-ERGO-ROWS` [std rows; OPUS; 115 min; bump true; after STD-EXEC-PIPE-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS] The in-memory Sessions provider's store is an Ergo type: its programs, virtual terminals and pipes. Done at base: exit 1, `missing MemTerminalsAndPipesAgreeWithGo in std/exec`
48. `STD-EXEC-MEM-DETACHED-OUTCOMES-HAVE-ERGO-ROWS` [std rows; OPUS; 115 min; bump true; after STD-EXEC-MEM-SESSIONS-TYPE-AND-STREAMS-HAVE-ERGO-ROWS] The in-memory provider's processes (spawn, complete, kill, poll, wait) are Ergo. Done at base: exit 1, `missing MemDetachedOutcomesAgreeWithGo in std/exec`
49. `SPEC-STD-SQL-ON-THE-NATIVE-ROUTE` [std rows; OPUS; 100 min; bump false] docs/specs/sql-native.md settles what std/sql's host is on the native route and which engine comes first. Done at base: exit 1, `no output: docs/specs/sql-native.md does not exist`
50. `STD-SQL-HOST-HAS-NATIVE-ROWS` [std rows; OPUS; 115 min; bump true; after SPEC-STD-SQL-ON-THE-NATIVE-ROUTE] std/sql's host externs run over the driver seam docs/specs/sql-native.md names. Done at base: exit 1, `missing HostRowsAgreeWithGoOnAScriptedEngine in std/sql`
51. `STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS` [std rows; OPUS; 115 min; bump true] TCP listen, accept, dial, read and write run on the runtime's io calls behind Ergo-bodied Listener and Conn. Done at base: exit 1, `missing TCPBodiesCarryBytesAsGo in std/net`
52. `STD-NET-UNIX-SOCKETS-HAVE-NATIVE-ROWS` [std rows; OPUS; 90 min; bump true; after STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS] Unix-domain listen and dial, with descriptor passing, run on the socket c rows. Done at base: exit 1, `missing UnixBodiesCarryBytesAndDescriptorsAsGo in std/net`
53. `STD-NET-FD-ADOPT-AND-OPEN-HAVE-NATIVE-ROWS` [std rows; OPUS; 80 min; bump true; after STD-NET-UNIX-SOCKETS-HAVE-NATIVE-ROWS] net.FD is an Ergo-bodied owned descriptor that becomes a listener or a connection. Done at base: exit 1, `missing FDIntoKeepsTheSocketAsGo in std/net`
54. `STD-NETTEST-PIPE-HAS-AN-ERGO-ROW` [std rows; OPUS; 110 min; bump true; after STD-NET-FD-ADOPT-AND-OPEN-HAVE-NATIVE-ROWS] nettest's in-memory network is an Ergo type whose listeners and connections are memory arms of net's bodies. Done at base: exit 1, `missing PipeNetAgreesWithGo in std/nettest`
55. `STD-HTTP-LISTEN-HAS-AN-ERGO-ROW` [std rows; DEEPSEEK; 40 min; bump true; after STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS] http.Listen is net's listen with http's failure. Done at base: exit 1, `missing ListenAgreesWithGo in std/http`
56. `STD-HTTP1-WIRE-CODEC-IS-ERGO` [std rows; OPUS; 115 min; bump true] std/http reads and writes HTTP/1.1 messages in Ergo: start line, header fields, content-length and chunked bodies, under Limits. Done at base: exit 1, `missing WireReadsWhatItWrites in std/http`
57. `STD-HTTP-SERVE-HAS-AN-ERGO-ROW` [std rows; OPUS; 115 min; bump true; after 4 units] http.Serve accepts connections on tasks and answers each request through an Ergo-bodied Exchange. Done at base: exit 1, `missing ServeAnswersAsGoOverThePipeNetwork in std/http`
58. `STD-HTTP-SEND-HAS-AN-ERGO-ROW` [std rows; OPUS; 110 min; bump true; after STD-HTTP1-WIRE-CODEC-IS-ERGO, STD-NET-TCP-LISTEN-AND-DIAL-HAVE-NATIVE-ROWS] The http client sends one request over a dialed connection with the Ergo codec; https is refused by name until TLS exists. Done at base: exit 1, `missing SendAgreesWithGoOverLoopback in std/http`
59. `STD-HTTP-SEND-INTO-AND-BODY-FILE-HAVE-ERGO-ROWS` [std rows; OPUS; 90 min; bump true; after STD-HTTP-SEND-HAS-AN-ERGO-ROW] A response body streams into a sink or a file under a root, part by part. Done at base: exit 1, `missing SendIntoDeliversTheBodyInOrderAsGo in std/http`
60. `STD-HTTP-FETCH-ROWS-FOLLOW-REDIRECTS-IN-ERGO` [std rows; OPUS; 115 min; bump true; after STD-HTTP-SEND-INTO-AND-BODY-FILE-HAVE-ERGO-ROWS] Network fetch applies the origin policy, the credential owners and the redirect limit in Ergo, over the send rows and over the in-memory handler. Done at base: exit 1, `missing FetchPolicyAgreesWithGoOnTheLocalNetwork in std/http`
61. `STD-RPC-CALL-AND-NEXT-ID-HAVE-ERGO-ROWS` [std rows; DEEPSEEK; 75 min; bump true; after STD-HTTP-SEND-HAS-AN-ERGO-ROW] rpc.Call posts through std/http's send and reads the exit with the Ergo rows; the request id is a process counter in Ergo. Done at base: exit 1, `missing CallAgreesWithGoOnAScriptedAnswer in std/rpc`
62. `LC-SPEC-STD-CRYPTO-TLS-DNS` [std rows; OPUS; 100 min; bump false] docs/specs/crypto-tls.md settles the crypto primitives, TLS 1.3, the system root store and DNS on the native route. Done at base: exit 1, `no output: docs/specs/crypto-tls.md does not exist`
63. `STD-TESTING-HOOKS-HAVE-ERGO-ROWS` [std rows; DEEPSEEK; 70 min; bump true] testing.At and testing.Point keep the armed points in an Ergo table of the process. Done at base: exit 1, `missing PointRunsWhatWasArmedOnceInOrder in std/testing`
64. `STD-TESTING-EVIDENCE-AND-SCRIPT-REPORT-HAVE-ROWS` [std rows; OPUS; 100 min; bump true] A case's evidence and a script's unanswered report reach the native test runner. Done at base: exit 1, `missing EvidenceAccumulatesAsGo in std/testing`
65. `STD-TESTING-ALLOCS-PER-RUN-HAS-A-NATIVE-ROW` [std rows; OPUS; 60 min; bump true] testing.Allocs.PerRun counts allocations with the runtime's allocator counters. Done at base: exit 1, `missing AllocatingCallIsCounted in std/testing`
66. `STD-UI-GROUP-ARGS-AND-TRACE-HAVE-ERGO-ROWS` [std rows; OPUS; 110 min; bump true] ui.GroupArgs is an Ergo slot table and the ui trace reads the task's trace flag through a row. Done at base: exit 1, `missing GroupArgsAgreeWithGo in std/ui`
67. `STD-PROFILE-HOST-HAS-NATIVE-ROWS` [std rows; OPUS; 110 min; bump true] std/profile's host reads the counters, the regions path and a sampled child through rows over ergo_profile.c. Done at base: exit 1, `missing HostRowsAgreeWithGoWhenCountersAreOff in std/profile`
68. `STD-ACTOR-HOLD-AND-NO-TIMER-HAVE-ROWS` [std rows; DEEPSEEK; 60 min; bump true] actor's no-timer constant and the hold pin and depth are Ergo. Done at base: exit 1, `missing HoldPinAndDepthAgreeWithGo in std/actor`
69. `SPEC-STD-ACTOR-ON-THE-NATIVE-RUNTIME` [std rows; OPUS; 110 min; bump false] docs/specs/native-backend/actor-rows.md maps each std/actor extern to a function of nativert's actor.c or to an Ergo body, and cuts the work into units. Done at base: exit 1, `no output: docs/specs/native-backend/actor-rows.md does not exist`
70. `STD-ACTOR-IS-A-NATIVE-HANDLE-WITH-START-SEND-STOP` [std rows; OPUS; 115 min; bump true; after SPEC-STD-ACTOR-ON-THE-NATIVE-RUNTIME, STD-ACTOR-HOLD-AND-NO-TIMER-HAVE-ROWS, NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS] actor.Actor has a handle row over nativert's actor, with start, send and stop lowered. Done at base: exit 1, `missing StartedActorStepsAndStopsAsGo in std/actor`
71. `STD-HMAC-SHA1-AND-KEYED-SUMS-HAVE-ERGO-ROWS` [std rows; DEEPSEEK; 60 min; bump true] HMAC over SHA-1 and the precomputed-key form are Ergo, beside the SHA-256 and SHA-512 bodies. Done at base: exit 1, `missing KeyedFormsAgreeWithGo in std/hmac`
72. `STD-TOTP-HOTP-HAS-ERGO-ROWS` [std rows; DEEPSEEK; 50 min; bump true; after STD-HMAC-SHA1-AND-KEYED-SUMS-HAVE-ERGO-ROWS] totp's HOTP key state and dynamic truncation are Ergo over hmac's SHA-1 body. Done at base: exit 1, `missing HotpAgreesWithGo in std/totp`
73. `STD-TZ-HOST-READS-THE-ZONE-WITH-ERGO-ROWS` [std rows; DEEPSEEK; 60 min; bump true] tz/host reads TZ, /etc/localtime and the system zone files through fs and os rows. Done at base: exit 1, `missing HostZoneRowsAgreeWithGo in std/tz/host`
74. `STD-TZ-LAW-ORACLE-HAS-ERGO-ROWS` [std rows; DEEPSEEK; 30 min; bump true] tz's law draws read std's IANA copy through tz/iana's Ergo functions. Done at base: exit 1, `missing LawDrawsAreIanas in std/tz/iana`
75. `STD-CSV-FORMAT-HAS-AN-ERGO-ROW` [std rows; DEEPSEEK; 40 min; bump true] csv.Format is Ergo: a field is quoted when it holds a comma, a quote, a line break or leading space. Done at base: exit 1, `missing FormatAgreesWithGo in std/csv`
76. `STD-EMBED-EMPTY-FS-HAS-AN-ERGO-ROW` [std rows; DEEPSEEK; 60 min; bump true] embed.FS is an Ergo-bodied file table and NewEmpty makes the empty one. Done at base: exit 1, `no row for NewEmptyFS in std/native.externs`
77. `STD-EXPLORE-REPLAY-HAS-AN-ERGO-ROW` [std rows; DEEPSEEK; 25 min; bump true] explore.Replay does nothing on the native route, as it does in a plain Go test run. Done at base: exit 1, `missing ReplayWithoutAnExplorerDoesNothing in std/explore`
78. `STD-SHA512-GO-ORACLE-HAS-A-ROW` [std rows; DEEPSEEK; 30 min; bump true] sha512's agreement law runs on the native route against the native body, as sha256's does. Done at base: exit 1, `no row for Sum512 in std/native.externs`
79. `STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS` [std rows; OPUS; 75 min; bump true] std/os/host reads the page size, the working folder and a volume's capacity through native rows on Linux. Done at base: exit 1, `missing StatfsAndPagesizeAgreeWithGo in std/os/host`
80. `STD-PROCESS-START-HAS-NATIVE-ROWS` [std rows; OPUS; 110 min; bump true; after STD-EXEC-START-INTERACTIVE-HAS-NATIVE-ROWS] process's child (line in, line out, kill, wait, a memory bound) runs over exec's native stream rows. Done at base: exit 1, `missing ChildLinesAndStatusAgreeWithGo in std/process`
81. `STD-PRELUDE-SLEEP-HAS-A-C-ROW` [std rows; OPUS; 60 min; bump true] A program's sleep on the host clock parks its fiber on the runtime's timer. Done at base: exit 1, `no row for rt.Sleep in std/native.externs`
82. `STD-TASK-LIMIT-STEPS-HAS-A-C-ROW` [std rows; OPUS; 60 min; bump true; after NB2-BACK-EDGES-COUNT-REDUCTIONS-WHEN-A-PROGRAM-SPAWNS] task.LimitSteps sets the calling fiber's step budget. Done at base: exit 1, `missing LimitStepsStopsALoopAtItsBudget in std/task`
83. `STD-TASK-ALARM-IS-ERGO-OVER-THE-ALARM-CLOCK` [std rows; OPUS; 80 min; bump true; after NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS] task.StopAfter's Alarm is an Ergo record over the scheduler's AlarmClock. Done at base: exit 1, `no row for TaskStopAfter in std/native.externs`
84. `STD-TASKS-RACE-IS-ERGO-OVER-A-SET` [std rows; OPUS; 90 min; bump true; after NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS] tasks.Race runs its blocks as members of a set and returns the first to end, stopping the rest. Done at base: exit 1, `no row for TasksRace in std/native.externs`
85. `STD-TASKS-SUPERVISED-SET-IS-A-NATIVE-SET-POLICY` [std rows; OPUS; 100 min; bump true; after NB2-TASK-GO-AND-SET-GO-SPAWN-FIBERS-AND-WAIT-JOINS, NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT] supervise's set restarts a member after the delay its decide function gives, on the native set. Done at base: exit 1, `PASS (4 tests) (the nb2 runner's line: it ran 4 of the package's 15 laws and left SetSupervisedFollowsDecide out, and the gap still prints 'no native.externs row for github.com/cevr/ergo/runtime/v1.TasksNewSupervisedSet'; 435 s)`
86. `NB2-EMIT-HELPERS-ARE-GENERIC-OVER-THE-EMITTER` [arm64 chain; OPUS; 110 min; bump true] Every emit helper that builds code takes its assembler as a type parameter; none names Amd64Asm. Done at base: exit 1, `missing HelpersEncodeOnEveryEmitter in compiler/nb2/emit`
87. `OBJFMT-EMITTER-NAMES-ITS-CALLEE-SAVED-REGISTERS` [arm64 chain; OPUS; 100 min; bump true; after NB2-EMIT-HELPERS-ARE-GENERIC-OVER-THE-EMITTER] The Emitter says which registers are callee-saved, and Main's stack switch and the console stub are written in Emitter forms. Done at base: exit 1, `compiler/nb2/emit entry.ergo or reghome.ergo still names an x64 register`
88. `NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET` [arm64 chain; OPUS; 100 min; bump true; after OBJFMT-EMITTER-NAMES-ITS-CALLEE-SAVED-REGISTERS] emit.Native takes a target and gives a linux/arm64 image through Arm64Asm, RuntimeStartArm64 and LinkLinuxArm64. Done at base: exit 1, `missing NativeForLinuxArm64IsAWellFormedImage in compiler/nb2/emit`
89. `NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS` [arm64 chain; DEEPSEEK; 90 min; bump true] The runtime's freestanding C is prebuilt for linux/arm64 too, as a second generated table. Done at base: exit 1, `missing compiler/nativert/prebuilt_linux_arm64.ergo`
90. `ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS` [arm64 chain; OPUS; 100 min; bump true; after NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET, NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS] ergo build --platform linux/arm64 writes an executable that runs under qemu-aarch64 and prints what the linux/amd64 one prints. Done at base: exit 1, `arm64 exit 1, amd64 exit 0 (the build printed 'ergo build: native route refused: link platform: the native route links linux/amd64 only, not linux/arm64')`
91. `NATIVE-GREEN-EXAMPLES-AGREE-ON-LINUX-ARM64` [arm64 chain; DEEPSEEK; 75 min; bump false; after ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS] native-green.sh --platform linux/arm64 builds each listed example for arm64 and holds it equal under qemu-aarch64. Done at base: exit 1, `native-green.sh has no --platform`
92. `OBS-RECORD-LINKS-THE-PREBUILT-RUNTIME-ON-LINUX-ARM64` [arm64 chain; DEEPSEEK; 45 min; bump true; after NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS] ergo record on linux/arm64 links the prebuilt runtime and never looks for cc. Done at base: exit 1, `missing RecordTakesThePrebuiltRuntimeWhereOneExists in compiler/obs/native`
93. `NB2-EMIT-WRITES-MACH-O-FOR-DARWIN-ARM64` [Mach-O chain; OPUS; 115 min; bump true; after NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET] emit's Target has a darwin/arm64 arm: Mach-O objects, a `_main` start, the in-process Mach-O link and the ad hoc signature. Done at base: exit 1, `missing NativeForDarwinArm64IsASignedWellFormedImage in compiler/nb2/emit`
94. `NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM` [Mach-O chain; MAC; 115 min; bump true] The runtime's system layer compiles for macOS: its calls go through libSystem and the thread block through a thread-local the loader provides. Done at base: exit 1, `this Done runs on an Apple Silicon Mac (the Done's Darwin guard on the Linux lane: not evidence of the cause, which is the READ in red)`
95. `NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS` [Mach-O chain; MAC; 90 min; bump true; after NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM, NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS] The runtime's C is prebuilt for darwin/arm64 as a third generated table, made on a Mac and checked for staleness on Linux. Done at base: exit 1, `missing compiler/nativert/prebuilt_darwin_arm64.ergo`
96. `ERGO-BUILD-ON-A-MAC-RUNS-HELLO` [Mach-O chain; MAC; 110 min; bump true; after NB2-EMIT-WRITES-MACH-O-FOR-DARWIN-ARM64, NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS, ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS] On a Mac, ergo build writes a signed Mach-O executable of examples/native-hello that runs and prints what the Go route prints. Done at base: exit 1, `this Done runs on an Apple Silicon Mac (the Done's Darwin guard on the Linux lane: not evidence of the cause, which is the READ in red)`
97. `NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64` [Mach-O chain; MAC; 90 min; bump false; after ERGO-BUILD-ON-A-MAC-RUNS-HELLO] On a Mac, scripts/examples/native-green.sh prints ok for every listed example. Done at base: exit 1, `this Done runs on an Apple Silicon Mac (the Done's Darwin guard on the Linux lane: not evidence of the cause, which is the READ in red)`
98. `STD-OS-HOST-GETFSSTAT-HAS-A-DARWIN-C-ROW` [Mach-O chain; MAC; 60 min; bump true; after STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS, ERGO-BUILD-ON-A-MAC-RUNS-HELLO] On macOS std/os/host lists mounts through a getfsstat c row. Done at base: exit 1, `this Done runs on an Apple Silicon Mac (the Done's Darwin guard on the Linux lane: not evidence of the cause, which is the READ in red)`
99. `LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE` [milestone; OPUS; 100 min; bump false] docs/specs/release-and-governance.md settles the native seed chain, the release artifacts and their signing, hosted CI without Go, and the 1.0 promise. Done at base: exit 1, `no output: docs/specs/release-and-governance.md does not exist`
100. `GOFREE-ROWS-SCRIPT-RUNS-EVERY-COMMAND-UNDER-ENV-I` [milestone; OPUS; 110 min; bump false] scripts/gofree/rows.sh installs nothing itself and runs each row of rows.tsv with `env -i` and a PATH of coreutils only, against an installed prefix. Done at base: exit 1, `missing scripts/gofree/rows.sh`
101. `EXAMPLES-WAVE-PASSES-THE-GOFREE-ROWS` [milestone; OPUS; 100 min; bump false; after 13 units] lookup, work, tui, snake and counter-gui check, test, build and (where they are not interactive) run as rows of the Go-free script. Done at base: exit 1, `no row build-counter-gui in scripts/gofree/rows.tsv`
102. `M1-GOFREE-ROWS-ALL-PASS-ON-LINUX-AMD64` [milestone; OPUS; 90 min; bump false; after 88 units] Every row of the Go-free script passes with no row marked pending, every command has a row, and the PATH holds no go and no C compiler. Done at base: exit 1, `missing scripts/gofree/rows.tsv`
103. `GOFREE-ROWS-PASS-ON-LINUX-ARM64-UNDER-QEMU` [arm64 chain; OPUS; 100 min; bump false; after ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS, M1-GOFREE-ROWS-ALL-PASS-ON-LINUX-AMD64] The Go-free rows pass with a prefix whose ergo is a linux/arm64 executable run under qemu-aarch64. Done at base: exit 1, `scripts/gofree/rows.sh has no --runner`
104. `GOFREE-ROWS-PASS-ON-A-MAC` [Mach-O chain; MAC; 100 min; bump false; after ERGO-BUILD-ON-A-MAC-RUNS-HELLO, NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64, M1-GOFREE-ROWS-ALL-PASS-ON-LINUX-AMD64] On a Mac the Go-free rows pass with a darwin/arm64 prefix. Done at base: exit 1, `this Done runs on an Apple Silicon Mac (the Done's Darwin guard on the Linux lane: not evidence of the cause, which is the READ in red)`

## Commands that shell out to go or need the Go toolchain (item 4)

On the self-hosted CLI at the base a "stub" is answered by runStubHook (compiler/cmd/ergo/dispatch.ergo:412) with "pending backend cutover"; stage 0's version of each is Go. The others are refused, wrong, or write Go. One unit per command or per cause:

| Command | State at the base | Unit |
| --- | --- | --- |
| gen | stub | SELFHOST-GEN-RUNS-COMPILER-GEN |
| inspect (api, machine, deps; facts, copies, forms, rewrites) | stub | SELFHOST-INSPECT-API-MACHINE-DEPS, SELFHOST-INSPECT-FACTS-COPIES-FORMS-REWRITES |
| graph | stub | SELFHOST-GRAPH-EXPORT-CYCLES-WAVES |
| code | stub | SELFHOST-CODE-QUERIES-CHECKED-SOURCE |
| bind c | stub | SELFHOST-BIND-C-RUNS-COMPILER-BINDC (also makes `bind go` answer that it needs a Go toolchain) |
| work | stub | SELFHOST-WORK-RUNS-THE-WORK-PROGRAM |
| diagnostics | stub | SELFHOST-DIAGNOSTICS-ANSWERS-AS-CHECK |
| task (--list, run, gen) | stub | SELFHOST-TASK-LIST-READS-THE-TASK-TREE, SELFHOST-TASK-RUNS-A-TASK-AND-ITS-VERDICT, SELFHOST-TASK-GEN-RUNS-THE-GENERATORS |
| budget | stub | SELFHOST-BUDGET-RUNS-A-COMMAND-UNDER-ITS-BUDGET |
| conform, verify conform | stub | SELFHOST-CONFORM-JUDGES-A-TRACE |
| dev | stub | SELFHOST-DEV-WATCHES-AND-RERUNS |
| tsmap | stub | SELFHOST-TSMAP-MAPS-A-TS-PROJECT (owner question 4) |
| get | stub (stage 0's runs the go command, cmd/ergo/get.go:100) | LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD, then SELFHOST-GET-RESOLVES-WITHOUT-GO |
| build --lib, lib | writes Go source | NB2-BUILD-LIB-WRITES-A-NATIVE-ARCHIVE-AND-HEADER, NB2-BUILD-LIB-WRITES-A-SHARED-OBJECT, TSFFI-BINDS-THE-NATIVE-SHARED-OBJECT |
| check --want | unknown option | GOFREE-CHECK-WANT-JUDGES-DIAGNOSTIC-FIXTURES |
| test flags (-k, --skip, --skip-law, stored cases, --receipt, --emitted, --debug, -work, --states, --trace, --tapes) | refused | the ERGO-TEST-* units |
| query, record, replay, bench, ps | fall into the dispatcher after exit 0 | GOFREE-OBS-COMMAND-EXIT-ZERO-ENDS-MAIN |
| record | does not find the installed std | GOFREE-RECORD-FINDS-STD-BY-STDROOT |
| mutants (verify mutants) | runs `ergo` from PATH; counts a refused killer as a kill | GOFREE-MUTANTS-RUN-THE-RUNNING-EXECUTABLE, GOFREE-MUTANTS-REFUSED-KILLER-IS-NOT-A-KILL |
| version | prints a placeholder | GOFREE-VERSION-NAMES-THE-BUILD-NOT-DRIVER-S6 |
| go VERB, bind go | need Go by definition | none (see below) |

## What the native test runner cannot run, by cause (item 2)

| Cause | Unit |
| --- | --- |
| The evaluator's match in machines.Next refutes std's own law (a wrong FAIL) | EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION |
| A call the evaluator cannot make is printed as the program's FAIL | EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST |
| -k, --skip, --skip-law refused before anything runs | ERGO-TEST-FILTER-FLAGS-RUN-ON-THE-EVALUATOR |
| A refinement's law runs under another name than the obligations hold | ERGO-TEST-REFINEMENT-LAW-HAS-ITS-DECLARED-NAME |
| The nb2 runner refuses a test that reaches an Ergo row's package | NB2-ASSERTS-LOAD-THE-ROW-PACKAGES-A-TEST-REACHES |
| The nb2 runner does not run a refinement's witness law | NB2-LAWS-RUN-A-REFINEMENTS-WITNESS-LAW |
| The nb2 runner drops a law it cannot run and prints PASS over the rest (std/supervise: 15 laws declared, 4 run, `PASS (4 tests)`) | NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT |
| A law that binds its own context is never run | NB2-LAWS-RUN-A-LAW-THAT-BINDS-ITS-CONTEXT |
| The nb2 runner's strings never reach what stage 0's reach, so a `sometimes` that holds on stage 0 fails (two archive laws) | NB2-LAW-STRINGS-DRAW-WHAT-THE-GO-ROUTE-DRAWS |
| What the evaluator leaves undecided is not handed to the nb2 runner | ERGO-TEST-ASKS-NB2-WHAT-THE-EVALUATOR-REFUSES |
| Stored cases, the receipt, the emitted tier, machine-law states and scene traces | ERGO-TEST-REPLAYS-STORED-CASES, ERGO-TEST-WRITES-A-RECEIPT, ERGO-TEST-EMITTED-RUNS-ONE-NATIVE-TEST-IMAGE, ERGO-TEST-STATES-TRACE-AND-TAPES-ARE-ANSWERED |
| No check that the two runners agree over std | ERGO-TEST-STD-VERDICTS-AGREE-WITH-STAGE0 |

The cause found last is the one to read first: the nb2 runner's silent drop was found only because a Done of this plan ran to its end and printed PASS over a law it never ran. Until NB2-LAWS-NAME-EVERY-LAW-THEY-LEAVE-OUT lands, a green `ergo-nb2 test` line is not evidence that a named law ran; every Done of this plan that reads a law verdict from that runner looks for the law's own `ok law NAME` line.

## std externs without a native row, by family (item 3)

Measured at bd51a4b560 with `nb2 gap -v` over the whole of std: 227 packages, 14854 functions, 1028 refused; 80 externs named as having no row, and 18 host types refused. Largest first:

| Family | Externs with no row | Host types (functions refused) | Row each needs | Units |
| --- | --- | --- | --- | --- |
| exec | 16 | Running (57), memSessions (50), PTY (26), Pipe (8) | C rows in ergo_exec.c under Ergo-bodied PTY and Pipe; the memory provider in Ergo | 6 here; ExecStart, ExecStartIn, ExecWaitFor, ExecReplay and Running are planner H's |
| actor | 27 (3 named by the gap, 24 behind the type) | Actor (94) | a handle row over nativert's actor.c | STD-ACTOR-HOLD-AND-NO-TIMER-HAVE-ROWS, the spec, the first handle unit |
| net, http, rpc | 8 + 7 + 2 (net's 8 count nettest's NetNewPipe and NetConfineUnix, which arrives by a landing) | FD (56), Listener (36), PipeNet (17), Conn (8), UnixConn (6), UnixListener (6), Exchange (6), BodyFile (4) | a new C unit ergo_net.c over the runtime's io calls; an HTTP/1.1 codec, server and client in Ergo | 4 net, 6 http, 1 rpc, the TLS and DNS spec |
| ui | 12 (5 named by the gap, 7 generic ones behind the type) | GroupArgs (99) | Ergo (generic bodies; a c row cannot be generic) | 1 |
| sql | 8 | pool (24) | Ergo over a driver seam the spec decides | spec + 1 |
| testing | 5 | | Ergo for hooks, evidence and the script report; a c row for the allocation count | 3 |
| digest (hmac, totp, sha512) | 6 | | Ergo | 3 |
| tz | 5 | | Ergo over fs and os rows; two rows that name tz/iana's functions | 2 |
| os/host | 4 | | C rows in ergo_os.c (page size, statfs); getfsstat on Darwin | 1 + 1 MAC |
| profile | 4 | | C rows over ergo_profile.c | 1 |
| task, tasks, supervise | 3 | Alarm (12) | a c row (step budget); Ergo over the set and the alarm clock | 4 |
| process | 1 | childProc | Ergo over exec's stream rows | 1 |
| csv, embed, explore, prelude | 1 each | embed.FS | Ergo; Sleep is a c row on ergo_sleep | 4 |

## The two platform chains (item 5)

linux/arm64, in order; every unit is checkable on the Linux workbox (`/usr/bin/qemu-aarch64` and `/usr/bin/aarch64-linux-gnu-gcc` are present):

1. `NB2-EMIT-HELPERS-ARE-GENERIC-OVER-THE-EMITTER`
2. `OBJFMT-EMITTER-NAMES-ITS-CALLEE-SAVED-REGISTERS`
3. `NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET`
4. `NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS`
5. `ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS`
6. `NATIVE-GREEN-EXAMPLES-AGREE-ON-LINUX-ARM64`
7. `OBS-RECORD-LINKS-THE-PREBUILT-RUNTIME-ON-LINUX-ARM64`
8. `GOFREE-ROWS-PASS-ON-LINUX-ARM64-UNDER-QEMU`

Mach-O (darwin/arm64), in order. The first is checkable on Linux (the image's form and its signature are checked in process by objfmt's own laws). The rest are MAC: their Dones start with a Darwin guard, and nothing of the runtime's C can be cross-compiled for macOS on the workbox:

1. `NB2-EMIT-WRITES-MACH-O-FOR-DARWIN-ARM64` (Linux)
2. `NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM` (MAC)
3. `NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS` (MAC)
4. `ERGO-BUILD-ON-A-MAC-RUNS-HELLO` (MAC)
5. `NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64` (MAC)
6. `STD-OS-HOST-GETFSSTAT-HAS-A-DARWIN-C-ROW` (MAC)
7. `GOFREE-ROWS-PASS-ON-A-MAC` (MAC)

The Mach-O chain starts after NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET of the arm64 chain (the Target union and the arm64 encoder in emit), and ERGO-BUILD-ON-A-MAC-RUNS-HELLO needs the platform parameter of ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS. The MAC units after the first are written from what a file shows on Linux; each says in its method that a cause only the Mac shows becomes a unit when it is seen.

## What was not written, and why

Not mine (another planner's slice):

- The refusals the lowering prints by cause (planner I): `CHECK-*` and `NB2-*-LOWERS` units, among them the ones the examples wave waits on (counter-gui `machine: Counter's initial value is another package's`; work `fails: wired[GcFailed] with no call that recorded its row`; `call: constraint member Compare of Natural`; `derived provider: the field type Op of Script is no record of testing`; std/process `capability: std/process.Runner is not in scope`). No id existed in roadmap/I when this was written, so my units name them in `red`, not in `depends_on`.
- exec.Running as a native handle and the allocator (planner H, RIFF-1211-H items 12 and 13): the externs ExecStart, ExecStartIn, ExecWaitFor, ExecReplay and the type exec.Running (57 functions refused). research/RIFF-1211-H held only its brief, so the six units that wait on it say "red after planner H's unit for RIFF-1211-H item 12" in `red` and have no id in `depends_on`.
- The repository's own tests, the gate, the lander and the deletion of Go (planner K): LC-MUTANT-LEDGERS-OFF-GO-KILLERS, LC-PORT-RESIDUE-AND-AGREEJUDGE-TO-ERGO, LC-NATIVE-WORKSPACE-AND-REPO-GATE, every HYGIENE-*, LAND-REACH-*, UNITCHECK-*, MUTANTS-*, NB2-JUDGE-* unit, and the port of the Go tool scripts/nativert-prebuilt to Ergo (my two prebuilt units edit the Go tool; they add no new Go file).

Not written because the command refuses the same way on stage 0 (a feature gap, not a Go-free gap):

- `ergo replay`, `ergo ps`, `ergo bench`: stage 0 answers them with the same OBS-STOP, OBS-LIVE and BENCH-NATIVE refusals. GOFREE-OBS-COMMAND-EXIT-ZERO-ENDS-MAIN fixes the one thing that differs (the exit path).
- `ergo lsp`, `ergo mcp`: dark on stage 0 too.

Not written because they need Go by definition:

- `ergo go VERB`, `ergo bind go` (internal/gobind runs `go list`), programs with `import go`. SELFHOST-BIND-C-RUNS-COMPILER-BINDC makes `bind go` answer `ergo bind go needs a Go toolchain`, exit 2. The rows script lists them in not-commands.txt with that reason.

Old units not carried:

- LC-NATIVE-COVERAGE-AND-USER-FUZZ, LC-DOCGEN-AND-DOCTEST, LC-SPEC-WINDOWS-AND-NATIVE-UI-MOBILE: new features, outside "the toolchain runs with no Go installed".
- STD-NET-CONFINE-UNIX-HAS-AN-ERGO-ROW (GOFREE): accepted in its swarm and absent on the base; it arrives by a landing. Its extern (NetConfineUnix) is the one net extern my units do not name.
- LC-STD-INSTALLED-RESOLVE, LC-NB2-EMIT-ENTRY-HOST-CONSOLE, LC-SELFHOST-CLI-NO-GO-RUNTIME-IMPORT, LC-STD-TIMEOUT-MACHINES-SCOPE-NATIVE and the other units /tmp/opencode/planj/presence.txt marks PRESENT: on the base. What is left of LC-STD-INSTALLED-RESOLVE is one command (GOFREE-RECORD-FINDS-STD-BY-STDROOT).
- LC-NB2-TEST-RUNNER-NATIVE, LC-SELFHOST-CLI-WIRE-TOOLS-AND-SERVERS, LC-NB2-BUILD-SHARED-LIB-AND-TSFFI, LC-NB2-EMIT-ARM64-AND-DARWIN-MACHO, LC-EXAMPLES-WAVE-NATIVE-GREEN: carried split by cause under new ids; each new unit's class says which LC unit it comes from. The three LC specs in this slice keep their ids and their Dones.

Causes looked for and not seen (so no unit):

- A linux/arm64 unit for the runtime's C: the 30 prebuilt units compile freestanding with aarch64-linux-gnu-gcc and compiler/nativert/Makefile:269 has `test-free-arm64`. Not run to the end here (it is the accept line of NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS).
- A "32 cases against 100" unit: the two archive laws fail at 100 cases too on the nb2 runner; the cause is the string generator, written as NB2-LAW-STRINGS-DRAW-WHAT-THE-GO-ROUTE-DRAWS.
- An in-process AArch64 model (the twin of compiler/objfmt/amd64model): no unit needs it to be green, since qemu-aarch64 runs the arm64 programs on the workbox; it is over two hours and would be its own chain.
- Anything Mac-only beyond what a file on Linux shows. The four MAC units after the first are written from a READ (ergo_sys.c:4-6 refuses to compile off Linux; no darwin prebuilt table; the platform refusal) and each says that its Mac-side causes become units when the Mac shows them. A darwin cross-compile of the runtime could not be tried on the workbox: clang there has no macOS SDK (`'bits/wordsize.h' file not found`).
- std/actor beyond its first unit: 24 externs over a 2345-line Go file against a 1765-line C actor written to another plan. SPEC-STD-ACTOR-ON-THE-NATIVE-RUNTIME cuts it; only its first implementation unit is written here, because the mapping does not exist yet and a unit whose Done I cannot state is not a unit.
- TLS, DNS, a sql engine, the package fetch: each has its spec unit and, where the first implementation unit is clear, that unit. The units after a spec's first are the spec's to list.

## Does a user need a C compiler? (item 6)

No, on linux/amd64 today: the runtime's C is a prebuilt table in the compiler's source (compiler/nativert/prebuilt_linux_amd64.ergo) and the link is in process. Measured: build, run, build --debug and build --release pass in the Go-free environment, whose PATH has no cc.

The one place a user's command reaches `cc` is `ergo record` on any platform but linux/amd64 (compiler/obs/native/native.ergo:87 and :416). Two units remove it: OBS-RECORD-LINKS-THE-PREBUILT-RUNTIME-ON-LINUX-ARM64 and NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS.

cc stays for developers of the runtime: regenerating the prebuilt tables (scripts/nativert-prebuilt/main.go:212), `nb2 build` in compiler/nb2/cmd/nb2 (main.ergo:763, a development tool, not a user command), and compiler/nativert's Makefile tests. A user who binds a C library with `ergo bind c` needs that library's objects, which is the user's own C, not the toolchain's.

## Questions for the owner (each unit works on the assumption given)

1. `ergo get` with no go command: a central registry, or version-control hosts only? Assumption: no registry, hosts over HTTPS, go.mod not read (LC-SPEC-PACKAGE-MODEL-WITHOUT-GOMOD).
2. TLS: written in Ergo, or a vetted C library behind a c row (which puts a C dependency in a user's https build)? Assumption: TLS 1.3 only, in Ergo (LC-SPEC-STD-CRYPTO-TLS-DNS). Until it lands, native https and host-name dials are refused by name.
3. std/sql's first native engine: SQLite through a C binding, or PostgreSQL's wire protocol in Ergo? Assumption: PostgreSQL's wire protocol, no C library (SPEC-STD-SQL-ON-THE-NATIVE-ROUTE).
4. `ergo tsmap`: ported, or removed under "Go is the only target; any other target is a diagnostic"? Assumption: ported (SELFHOST-TSMAP-MAPS-A-TS-PROJECT); if removed, the unit is one line in help.ergo and a deletion for planner K.
5. The seed binary of a Go-free bootstrap: checked in, or fetched by digest? Assumption: fetched by digest (LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE).
6. Who regenerates the darwin prebuilt table when a Linux unit changes the runtime's C? Assumption: the lander's macOS check, and a stale table blocks main, not the unit (NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS).
