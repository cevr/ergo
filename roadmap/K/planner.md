# Planner K: R4 (the repository runs without Go) and R5 (the Go is deleted)

Run wf10, roadmap slice K. Base `bd51a4b56048e4c6c5e384191411713e5f3e8f47`, measured in the lane `/workspaces/.work/ergo/plan-k` on bite-cristian-hel, 2026-12-11. 123 units in `units.json` (the form of `research/ATLAS/LUAU-ONLY-1211/units.json`, 24 keys). Plan only: no product code, no commit. Every Done was run in the lane and is red there (section 9).

Labels: **measured** = a command run in the lane at the base, quoted in the unit's `red`; **inferred** = read from source, not run; **guess** = said so.

## 1. Census of the tracked Go, what replaces each part, and the deletion DAG

`git ls-files '*.go' | wc -l` -> 4280 (measured). By top folder: internal 2766, runtime 491, scripts 409, cmd 246, hosts 163, benchmarks 49, docs 41, toolchain 28, examples 21, lint 18, tools 18, modules 12, std 8, plugins 4, conformance 3, compiler 2, site 1.

Every one of the files maps to exactly one row below (the planner's rule table matched all 4280 paths, none left over: measured). The row's unit is the one whose Done says the files are gone; `go-left.txt` of unit 1 (HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW) starts as this table.

| .go files | of them tests | Role | Folders (largest first) | What replaces it | Unit that deletes it |
| ---: | ---: | --- | --- | --- | --- |
| 1777 | 1058 | stage0 | internal/stage0 1777 | compiler/ (the Ergo compiler), judged by laws, conformance/check, the agreement record, the fixpoint | GO-DELETE-STAGE0 |
| 491 | 256 | runtime | runtime/v1 365, runtime/rt 93, runtime/explore 16, runtime/testgen 5, runtime/obs 3, runtime/tzdata 3, runtime/core_test.go 1, runtime/embed.go 1, and 4 more | compiler/nativert (C runtime) and std's native rows | GO-DELETE-GO-RUNTIME |
| 458 | 220 | toolchain | internal/experimental/irspike 272, internal/bindc 75, toolchain/ir 27, internal/gofacts 21, internal/toolchain 18, internal/gobind 17, scripts/bootstrap 8, internal/gocmd 7, and 7 more | the native seed (toolchain/seed.lock, scripts/build-ergo.sh); Go interop leaves | GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP |
| 242 | 144 | cli | cmd/ergo 242 | compiler/cmd/ergo built by the seed | GO-DELETE-CMD-ERGO |
| 231 | 124 | tool | scripts/gate 149, internal/closure 35, internal/testinputs 28, tools/provenance 17, scripts/vetgoos 2 | ergo.work's task gate run by ergo task (compiler/task) | GATE-GO-RUNNER-DELETED |
| 209 | 94 | cli | internal/opcount 21, internal/task 18, internal/experimental/kernelprobe 17, internal/rpcgen 16, internal/proclimit 13, internal/budget 12, internal/source 12, internal/cases 11, and 19 more | the Ergo twin of the same name under compiler/ (budget, cases, proclimit, producer, receipt, report, source, lawledger, gen, task) | GO-DELETE-INTERNAL-REST |
| 163 | 50 | host | hosts/mygo 126, hosts/opentui 37 | owner's decision: leave main at a tag, or a native C ABI host first | HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION |
| 115 | 72 | stage0 | internal/stage0front 115 | compiler/front, compiler/driver | GO-DELETE-STAGE0FRONT |
| 97 | 33 | tool | internal/residue 95, scripts/residue 2 | compiler/hygiene, run by ergo verify hygiene | RESIDUE-GO-RUNNER-DELETED |
| 87 | 77 | go-test | internal/selfhostcheck 75, scripts/dodfloor 6, scripts/checkfloor 3, scripts/nb2closure 3 | conformance/check + check --want; OFF-GO-COMPILER-* laws; hygiene floors | GO-DELETE-SELFHOSTCHECK-AND-CLOSURE |
| 70 | 22 | tool | scripts/buildcost 20, scripts/servercount 8, scripts/stdcount 7, scripts/langmigrate 6, scripts/actoragree 3, scripts/cachecost 3, scripts/corpuscells 3, scripts/duptests 3, and 9 more | nothing (one-shot migrations, Go-build measurements) or a hygiene rule | GO-DELETE-SCRIPTS-REST |
| 69 | 0 | control | conformance/size 3, benchmarks/apifirst 2, benchmarks/awss3 2, benchmarks/jobs 2, benchmarks/jsonloose 2, benchmarks/jsonschema 2, benchmarks/kv 2, benchmarks/llm 2, and 39 more | stays: Go as the measured rival | (kept: named in go-left.txt) |
| 69 | 34 | test-runner | scripts/mutants 63, internal/schemata 6 | ergo verify mutants (compiler/mutants, compiler/cmd/ergo/mutants_cmd.ergo) | MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED |
| 41 | 10 | research | docs/research 36, docs/receipts 5 | deleted unless a document cites it | GO-RESEARCH-AND-RECEIPT-PROGRAMS-ARE-DELETED-OR-NAMED |
| 39 | 20 | test-runner | scripts/examples 39 | task gate's example steps (check, test, verify cases) | EXAMPLES-GO-RUNNER-DELETED |
| 28 | 7 | module | examples/lintpack 6, plugins/go 4, lint/environment.go 1, lint/facts.go 1, lint/lint_test.go 1, lint/load.go 1, lint/main_test.go 1, lint/manifest.go 1, and 12 more | Ergo rule packs (examples/lint-policy) | LINT-GO-SDK-AND-GO-PACKS-DELETED |
| 13 | 4 | linked | internal/linked 8, scripts/linked 5 | nothing: the same Ergo packages compiled natively into bin/ergo | GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR |
| 9 | 4 | tool | scripts/conformance 9 | ergo verify conform | CONFORMANCE-CHECKS-RUN-IN-ERGO |
| 9 | 5 | test-runner | scripts/ergotests 9 | ergo test | ERGOTESTS-STEPS-RUN-ERGO-TEST |
| 7 | 4 | runtime | std/gostd 3, std/embed.go 1, std/main_test.go 1, std/native_externs_test.go 1, tools/ts 1 | the Ergo CLI's own std (ERGO_STD; the seed carries std) | STD-GO-FILES-DELETED |
| 6 | 1 | module | modules/simd 6 | the Ergo bodies | MODULES-SIMD-SCAN-HAS-NO-GO-KERNELS |
| 5 | 1 | tool | scripts/unitcheck 5 | compiler/cmd/unitjudge | UNITCHECK-GO-DELETED |
| 4 | 1 | tool | cmd/wayfinder 4 | an Ergo port of check --snapshot | WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO |
| 4 | 1 | tool | scripts/downstream 4 | scripts/downstream.sh | DOWNSTREAM-CHECK-RUNS-WITHOUT-GO |
| 3 | 2 | tool | scripts/agreejudge 3 | compiler/nb2/cmd/agreejudge | AGREEJUDGE-GO-DELETED |
| 3 | 2 | generated | scripts/errnotext 3 | authored text | STD-OS-ERRNO-TEXTS-ARE-AUTHORED-NOT-COPIED-FROM-GO |
| 3 | 2 | generated | scripts/floattables 3 | a law of std/strconv | STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL |
| 3 | 3 | go-test | scripts/lanework 3 | lanework.sh --self-test | LANEWORK-WARMS-AND-TESTS-WITHOUT-GO |
| 3 | 2 | tool | scripts/opcount 3 | ergo record (compiler/obs) | BENCH-EVIDENCE-TOOLS-RUN-WITHOUT-GO |
| 3 | 3 | go-test | scripts/verify-runner 3 | run.sh --self-test | VERIFY-RUNNER-STEPS-AND-TESTS-RUN-WITHOUT-GO |
| 2 | 0 | module | modules/atlas 2 | extern c over kp_abi.h | MODULES-ATLAS-LUAUVM-BINDS-C-WITHOUT-THE-GO-SHIM |
| 2 | 1 | module | modules/sqlite 2 | modules/sqlite/csqlite (extern c) | MODULES-SQLITE-BINDS-C-SQLITE-NOT-THE-GO-DRIVER |
| 2 | 1 | tool | scripts/land 2 | nothing: it decided which Go regeneration a head triggers | LAND-DROPS-THE-GO-DERIVED-STEPS |
| 2 | 1 | tool | scripts/land 2 | compiler/cmd/landreach | LAND-REACH-RUNS-THE-ERGO-BINARY |
| 2 | 1 | generated | scripts/nativert-prebuilt 2 | compiler/nativert/prebuilt.sh | NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO |
| 2 | 1 | generated | scripts/tzdata 2 | std/tz/iana/cmd/zonesgen | STD-TZ-ZONES-ARE-WRITTEN-FROM-A-ZIC-TREE-WITHOUT-GO |
| 1 | 0 | module | examples/admit 1 | an Ergo machine | EXAMPLES-ADMIT-HAS-AN-ERGO-SEMAPHORE |
| 1 | 0 | generated | examples/orchestrate 1 | deleted or a shell script | GO-CENSUS-HOLDS-ONLY-NAMED-CONTROLS |
| 1 | 0 | module | modules/image 1 | recorded images | MODULES-IMAGE-ORACLE-HOLDS-RECORDED-IMAGES-NOT-GO |
| 1 | 0 | generated | scripts/atlascmds 1 | scripts/atlascmds.sh | ATLASCMDS-GENERATOR-RUNS-WITHOUT-GO |
| 1 | 0 | generated | scripts/stdlaws 1 | the Ergo CLI's test command | STD-LAW-LEDGER-IS-WRITTEN-WITHOUT-GO |
| 1 | 1 | generated | std/elementary_tables_test.go 1 | laws of std/math | STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO |
| 1 | 1 | generated | std/unicode_tables_test.go 1 | std/utf8/cmd/unicodegen | STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO |

Roles: **stage0** the Go compiler of the Go route; **linked** Go generated from Ergo packages; **runtime** what a Go-built Ergo program links; **cli** the Go CLI and the Go packages only it calls; **toolchain** the pinned Go toolchain, Go interop and the seed tools; **tool** a repository tool; **test-runner** a Go program that runs Ergo tests, examples or mutants; **go-test** Go tests of a shell script or of the Ergo compiler against the Go one; **generated** a Go generator of checked-in data; **module** Go inside a module or example; **host** the UI hosts; **control** a Go rival that a benchmark measures against (kept, never built by the gate); **research** an evidence program under docs/.

Beside the .go files (measured): 69 go.mod and 16 go.sum; 26 generated binding files in 13 `ergo.bind` folders; 715 tracked fixtures under internal/stage0/fixtures/testdata and 602 under internal/stage0/check/testdata (moved to conformance/check by CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS); 2,888 tracked files under cmd/ergo/testdata; `import go` in 151 std files, 8 module files, 8 example files, 35 host lines and 1 compiler file; `extern go` lines: std 9,893, hosts 217, modules 145, examples 119, compiler 8.

### 1.1 Ledger rows that hold the Go in place (measured: 365 ledgers, 15,703 rows)

- 9,668 killer entries name Go tests. A row of an .ergo file whose every killer is a Go test blocks deleting that test.
- Outside std: 202 such rows (compiler 117, examples 82, modules 3). The Mac's briefs (origin wf10/mac-briefs, INDEX-M1 to M6) cover 20 of them in 11 units; this plan's 32 OFF-GO-* units cover the rest, cut by Go test file and by the file the rows edit. Seven rows edit Go or generated files and die with them (examples/lintpack/policy 3, modules/simd/kernel 2, a canvas-scenes control 1, examples/counter/ergo.laws 1).
- std: the Mac planner's count is 1,570 rows (INDEX-M4.md); not this slice. JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO is the edge.
- hosts: 118 rows of hosts/*.ergo files have only Go killers; they wait on the owner's decision (section 8, question 2).
- 1,136 rows are killed only by `examples:` killers (the Go examples runner) and 481 by an Ergo killer in another package: the Ergo mutant runner learns both (units 4 and 5), no per-row unit.
- 147 rows carry `regenerate` (130 run `go run ./scripts/linked`): they lose it at GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER.

### 1.2 The deletion DAG

An edge A <- B reads: A lands only after B. The full edges are each unit's `depends_on`; this is the spine.

```
twins and swaps (R4, most startable now)          joins (other planners' milestones)
  MUTANTS-ERGO-* x5 -> MUTANTS-CALLERS              JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT   (I, H)
  HYGIENE-* x7      -> RESIDUE-TWINNED-RULES        JOIN-ERGO-CLI-ANSWERS-EVERY-VERB                (J)
  TASK-GRAPH -> ERGO-CLI-TASK -> TASK-GEN-CHECK     JOIN-NATIVE-TEST-PASSES-COMPILER-STD-AND-MODULES (J)
     -> GATE-ERGO-STEPS (task gate) -> 5 swaps      JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO          (J)
  AGREE-RECORD, AGREE-GENERATED -> AGREE-LANDING    JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO     (Mac)
  CHECK-WANT -> FIXTURES-MOVE -> SITES -> RATCHET   JOIN-NATIVE-CALLS-A-C-FUNCTION (extern c)       (H, J)
  OFF-GO-* x32, STD-*-TABLE x5, MODULES-*, EXAMPLES-*
                         |
  NATIVE-SEED-IS-LOCKED  <- JOIN-NATIVE-BUILDS-THE-ERGO-CLI
  BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED
  CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI      (default route native; Go behind ERGO_ROUTE=go)
     -> GATE-PASSES-WITH-NO-GO-ON-PATH (R4's Done), LANEWORK, GO-DERIVED-FILES-STOP-REGENERATING
  GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED    (nothing builds or runs the Go CLI)
     -> tool runners deleted: MUTANTS-GO-RUNNER, RESIDUE-GO-RUNNER, EXAMPLES-GO-RUNNER, GATE-GO-RUNNER,
        LAND-DROPS-THE-GO-DERIVED-STEPS, AGREE-GO-ORACLE-RETIRED, LINT-GO-SDK-AND-GO-PACKS
     -> GO-DELETE-CMD-ERGO, GO-DELETE-SELFHOSTCHECK-AND-CLOSURE
     -> GO-DELETE-STAGE0FRONT -> GO-DELETE-LINKED-CLOSURE -> GO-DELETE-STAGE0
     -> GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP -> GO-DELETE-GO-RUNTIME -> STD-GO-FILES-DELETED
     -> GO-DELETE-INTERNAL-REST -> GO-DELETE-SCRIPTS-REST
     -> GO-MODULE-FILES-AND-GENERATED-BINDINGS-DELETED
     -> GO-CENSUS-HOLDS-ONLY-NAMED-CONTROLS         (R5's Done)
```

The order inside R5 is the Go import order reversed: the CLI and the agreement tests import stage0front; stage0front imports the linked closure and stage 0; stage 0 imports the toolchain packages and the runtime; internal/ and scripts/ leftovers import all of them. After the flag is gone no remaining Go is built, so a GO-DELETE unit proves itself by the hygiene rule and the native gate, not by `go build`.

Depth of the DAG: 19 levels. 54 units have no dependency and can start at the base today; 50 are `bump: true`.

## 2. The units in order

The order is a topological order of `depends_on` (a unit stands after everything it waits on).

| # | id | who | min | bump | waits on | what is true after |
| ---: | --- | --- | ---: | --- | ---: | --- |
| 1 | HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW | MAC | 110 | no | 0 | ergo verify hygiene holds every tracked .go file to a row of go-left.txt (glob, role, the unit that retires it); a new .go file in a frozen folder fails |
| 2 | MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY | MAC | 90 | no | 0 | ergo verify mutants --check-apply prints each ledger row whose edit does not apply once and exits 1, judging nothing |
| 3 | MUTANTS-ERGO-CHECK-TOUCHED-JUDGES-ROWS-OF-CHANGED-FILES | OPUS | 110 | no | 1 | ergo verify mutants --check-touched BASE judges only the rows whose file changed from BASE to HEAD, by their named killers |
| 4 | MUTANTS-ERGO-RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE | OPUS | 100 | no | 0 | The Ergo mutant runner runs a killer PKG:NAME in PKG with the mutated file in place, not in a copy of the row's own package |
| 5 | MUTANTS-ERGO-JUDGES-EXAMPLES-KILLERS-BY-RECORDED-CASES | OPUS | 110 | no | 1 | The Ergo mutant runner judges a killer examples:PROGRAM[:case:CASE] by building the mutated program and running its recorded cases |
| 6 | MUTANTS-ERGO-BOUNDS-EACH-KILLER-RUN | OPUS | 90 | no | 1 | Each killer the Ergo mutant runner starts runs under a kernel memory bound and a deadline that names the row; a hung or killed run is 'unjudged', never 'killed' |
| 7 | HYGIENE-LEDGER-RULES-HAVE-ERGO-TWINS | OPUS | 110 | no | 1 | ergo verify hygiene runs LedgerEditsApplyOnce, FastTierExamplesAreLedgerKillers in Ergo (compiler/hygiene), each called by CheckRepoHygiene |
| 8 | HYGIENE-DOC-RULES-HAVE-ERGO-TWINS | MAC | 110 | no | 0 | ergo verify hygiene runs DocsAreListed, DocsShowNoWireConstruct, TopLevelDocLinksResolve, ErgoDocsBuildAsTheToolSays in Ergo (compiler/hygiene), each called by CheckRepoHygiene |
| 9 | HYGIENE-SPEC-CITATION-RULES-HAVE-ERGO-TWINS | OPUS | 110 | no | 0 | ergo verify hygiene runs SpecCitationsResolve, SpecItemsCited, SpecStatusIsGenerated in Ergo (compiler/hygiene), each called by CheckRepoHygiene |
| 10 | HYGIENE-TEXT-SCAN-RULES-HAVE-ERGO-TWINS | MAC | 100 | no | 1 | ergo verify hygiene runs NoIssueRefs, RowResidue, NoNewBareNumberRatchetOrCountNamedTest in Ergo (compiler/hygiene), each called by CheckRepoHygiene |
| 11 | HYGIENE-PATH-RULES-HAVE-ERGO-TWINS | MAC | 90 | no | 1 | ergo verify hygiene runs NoRunDirFilesTracked, MovedPathsAreFrozen, ExamplesKeepNoStdCopy in Ergo (compiler/hygiene), each called by CheckRepoHygiene |
| 12 | HYGIENE-COMPILER-SOURCE-RULES-HAVE-ERGO-TWINS | OPUS | 110 | no | 0 | ergo verify hygiene runs CompilerHasNoPointerKeyedMaps, DodFloorStatic in Ergo (compiler/hygiene), each called by CheckRepoHygiene |
| 13 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | OPUS | 100 | no | 0 | scripts/build-ergo.sh builds bin/ergo (today's route) and bin/ergo-self (compiler/cmd/ergo); the lander, the lane warm-up and the gate call it |
| 14 | MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER | OPUS | 110 | no | 6 | Every caller that judges rows of .ergo files runs bin/ergo-self verify mutants; go run ./scripts/mutants is left only for rows of .go files |
| 15 | RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER | OPUS | 100 | no | 7 | The lander and the gate run bin/ergo-self verify hygiene; the 29 Go rules with Ergo twins are deleted from internal/residue |
| 16 | AGREEJUDGE-GO-DELETED | DEEPSEEK | 45 | yes | 1 | scripts/agreejudge is deleted; the judgecmd row its parity test killed is killed by a law of compiler/nb2/judgecmd |
| 17 | UNITCHECK-GO-DELETED | DEEPSEEK | 40 | no | 1 | scripts/unitcheck is deleted; the unit judge is compiler/cmd/unitjudge, built by scripts/build-ergo.sh as bin/unitjudge |
| 18 | LAND-REACH-RUNS-THE-ERGO-BINARY | DEEPSEEK | 50 | no | 1 | The lander's reach check runs bin/landreach (compiler/cmd/landreach); scripts/land/reach (Go) is deleted |
| 19 | NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO | OPUS | 90 | yes | 0 | The prebuilt native runtime is regenerated by compiler/nativert/prebuilt.sh (cc and POSIX tools), checked by its --check; scripts/nativert-prebuilt is deleted |
| 20 | LAND-FORMAT-AND-STD-LINES-RUN-IN-ERGO | OPUS | 110 | yes | 1 | The lander's format-fixpoint, std and sealing lines run as Ergo commands (ergo fmt --check, laws of compiler/check and compiler/lawledger) beside the Go lines |
| 21 | LAND-NATIVE-EXTERNS-LINE-RUNS-IN-ERGO | DEEPSEEK | 60 | yes | 0 | `nb2 externs STD` fails when a row of std/native.externs names a symbol the native runtime does not define; the lander runs it instead of go test ./std |
| 22 | TASK-GRAPH-AND-KEYS-ARE-AN-ERGO-PACKAGE | OPUS | 110 | no | 0 | compiler/task reads ergo.work's gen and task lines, orders them by reads and writes, and keys each by the content of what it reads |
| 23 | ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS | OPUS | 110 | no | 3 | The Ergo CLI runs ergo task --list and task NAME: each step a bounded child process, in compiler/task's order, kept by its key |
| 24 | ERGO-CLI-TASK-GEN-CHECK-NAMES-A-STALE-GENERATED-FILE | OPUS | 90 | no | 1 | bin/ergo-self task gen [--check] [--fresh] [NAME...] runs ergo.work's generators in order; --check fails naming each generated file that differs from the tree |
| 25 | GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK | OPUS | 110 | no | 3 | ergo.work declares task gate: the Ergo-side steps of the gate (fmt, check, test per member, hygiene, ledgers, models, site snippets, examples by tier); bin/ergo-self task gate runs them |
| 26 | ERGOTESTS-STEPS-RUN-ERGO-TEST | OPUS | 100 | no | 2 | The gate's 'ergo tests compiler/...' and 'std laws in place' steps run bin/ergo-self test; scripts/ergotests is deleted |
| 27 | EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER | OPUS | 110 | no | 1 | task gate's example steps run each program's check, test and recorded cases with bin/ergo-self (verify cases); scripts/examples keeps only its TypeScript and bun legs |
| 28 | CONFORMANCE-CHECKS-RUN-IN-ERGO | OPUS | 110 | no | 1 | The gate step 'foldkit corpus self-check / effect conformance mapping' runs without Go; scripts/conformance is deleted |
| 29 | DOWNSTREAM-CHECK-RUNS-WITHOUT-GO | DEEPSEEK | 70 | no | 1 | The gate step 'downstream' runs without Go; scripts/downstream is deleted |
| 30 | WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO | DEEPSEEK | 90 | no | 1 | The gate step 'wayfinder snapshot check' runs without Go; cmd/wayfinder is deleted |
| 31 | GATE-TASK-SKIPS-WHAT-A-DIFF-CANNOT-REACH | OPUS | 100 | no | 1 | bin/ergo-self task gate --affected BASE runs only the steps whose reads a diff touches and says why each other step is skipped |
| 32 | VERIFY-RUNNER-STEPS-AND-TESTS-RUN-WITHOUT-GO | DEEPSEEK | 80 | no | 3 | The verify runner's steps are task gate's tiers and Ergo ledger lines; backlog.sh calls no go; its three Go tests are a --self-test |
| 33 | AGREE-AUTHORED-PROGRAMS-RECORD-THEIR-OBSERVATION | OPUS | 110 | yes | 0 | Each authored program of the agreement corpus has its recorded observation (NAME.want), written by nb2agree.sh -record from the Go route and held equal to it while Go lives |
| 34 | AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS | OPUS | 100 | yes | 0 | A generated corpus program is judged by its three native tiers agreeing with each other (interpreter, emitted code, counted emitted code); a refusal on all three is a refusal, a split is a failure |
| 35 | AGREE-LANDING-LINE-JUDGES-AGAINST-THE-RECORD | OPUS | 90 | yes | 2 | The lander's agreement line runs nb2agree.sh in record mode (no Go route build or run); the run against the Go oracle moves to the background table |
| 36 | CHECK-WANT-FIXTURES-RUN-IN-THE-ERGO-CLI | OPUS | 100 | no | 1 | The Ergo CLI runs ergo check --want: every marked line gets its diagnostic, every diagnostic has its marker |
| 37 | CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS | OPUS | 110 | yes | 1 | The checker's positive and negative fixtures live under conformance/check with want markers on every negative; the Go tests read them there until they are deleted |
| 38 | CHECK-AGREEMENT-SITES-ARE-DECIDED-AS-MARKED-FIXTURES | OPUS | 100 | yes | 1 | Each of the 10 remaining checker disagreements is decided in writing and recorded as a marked fixture; check_agree.sites holds no site line |
| 39 | CHECK-AGREEMENT-RATCHET-RETIRED | OPUS | 70 | yes | 2 | The lander's checker ratchet line and check_agree.sites are deleted; task gate runs the recorded checker corpus instead |
| 40 | JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT | OPUS | 30 | no | 0 | The native compiler builds compiler/cmd/ergo and stage 2 equals stage 3 for it |
| 41 | JOIN-ERGO-CLI-ANSWERS-EVERY-VERB-THE-REPO-CALLS | OPUS | 30 | no | 0 | The Ergo CLI runs every verb the repository's scripts, gate and ergo.work call |
| 42 | JOIN-NATIVE-TEST-PASSES-COMPILER-STD-AND-MODULES | OPUS | 30 | no | 0 | ergo test on the native route passes compiler/..., std/... and every module |
| 43 | JOIN-STD-AND-ENTRIES-HAVE-NO-IMPORT-GO | OPUS | 30 | no | 0 | No .ergo file of std, compiler, modules or examples' entries imports a Go package |
| 44 | JOIN-NO-STD-LEDGER-ROW-IS-KILLED-ONLY-BY-GO | OPUS | 30 | no | 0 | No ledger row of a std .ergo file is killed only by Go tests |
| 45 | NATIVE-SEED-IS-LOCKED-AND-FETCHED-BY-BUILD-ERGO | OPUS | 110 | no | 2 | toolchain/seed.lock names a native seed (the Ergo CLI built natively at a pinned commit, by sha256) and scripts/build-ergo.sh fetches and verifies it with no Go |
| 46 | BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED | OPUS | 80 | no | 1 | scripts/build-ergo.sh builds bin/ergo-self from the native seed (seed builds stage 1, stage 1 builds stage 2 = bin/ergo-self); no Go runs in its build |
| 47 | CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI | OPUS | 100 | yes | 9 | bin/ergo is the seed-built Ergo CLI; the Go CLI is bin/ergo-go, built and used only under ERGO_ROUTE=go |
| 48 | GATE-PASSES-WITH-NO-GO-ON-PATH | OPUS | 90 | no | 10 | With no Go toolchain on PATH, bin/ergo task gate passes on the tree and scripts/gate.sh runs it |
| 49 | LANEWORK-WARMS-AND-TESTS-WITHOUT-GO | OPUS | 100 | no | 1 | A lane is created and warmed with no go on PATH (lane.env carries no Go variable then; the warm-up is scripts/build-ergo.sh); lanework's tests are its --self-test |
| 50 | OFF-GO-COMPILER-CHECK-EXPR-TYPER-AGREEMENT-ROWS | OPUS | 110 | yes | 0 | 12 row(s) of compiler/check/expr/typer.ergo are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 51 | OFF-GO-COMPILER-CHECK-EXPR-CALL-AGREEMENT-ROWS | OPUS | 110 | yes | 0 | 11 row(s) of compiler/check/expr/call.ergo are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 52 | OFF-GO-COMPILER-CHECK-DIAG-AGREEMENT-ROWS | DEEPSEEK | 50 | yes | 0 | 2 row(s) of compiler/check/diag are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 53 | OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS | OPUS | 90 | yes | 0 | 6 row(s) of compiler/check/expr/typer.ergo (expression types) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 54 | OFF-GO-COMPILER-CHECK-EXPR-CALL-TYPES-ROWS | OPUS | 110 | yes | 0 | 10 row(s) of compiler/check/expr/call.ergo and compiler/cmd/exprdump (expression types) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 55 | OFF-GO-COMPILER-CHECK-LOAD-SHARING-ROWS | OPUS | 80 | yes | 0 | 5 row(s) of compiler/check/load and compiler/check/expr/deps.ergo (interfaces shared, not copied) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 56 | OFF-GO-COMPILER-FORMAT-SEED-AGREEMENT-ROWS | OPUS | 110 | yes | 0 | 9 row(s) of compiler/format (the seed formatter's agreement) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 57 | OFF-GO-COMPILER-FORMAT-LAYOUT-MODEL-AND-WORK-ROWS | OPUS | 100 | yes | 0 | 7 row(s) of compiler/format and compiler/api/format.ergo (the layout model, the work bound) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 58 | OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS | MAC | 100 | yes | 0 | 10 row(s) of compiler/format are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 59 | OFF-GO-COMPILER-SYNTAX-CHECKER-AND-WANT-ROWS | MAC | 110 | yes | 0 | 8 row(s) of compiler/syntax are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 60 | OFF-GO-COMPILER-NATIVERT-HOST-PRIMITIVE-ROWS | OPUS | 110 | yes | 0 | 4 row(s) of compiler/nativert's C sources (file, thread and environment primitives) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 61 | OFF-GO-COMPILER-NATIVERT-EXEC-AND-TERM-ROWS | OPUS | 110 | yes | 0 | 5 row(s) of compiler/nativert's C sources (child processes and the terminal) are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 62 | OFF-GO-COMPILER-EVAL-COPIES-ROWS | OPUS | 90 | yes | 0 | 8 row(s) of compiler/eval are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 63 | OFF-GO-COMPILER-NB2-EMIT-COPIES-ROWS | OPUS | 70 | yes | 0 | 2 row(s) of compiler/nb2/emit are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 64 | OFF-GO-COMPILER-NB2-FROMCHECK-COPIES-ROWS | OPUS | 70 | yes | 0 | 2 row(s) of compiler/nb2/fromcheck are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 65 | OFF-GO-COMPILER-CACHEKEY-AGREEMENT-ROWS | DEEPSEEK | 60 | yes | 0 | 2 row(s) of compiler/cachekey are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 66 | OFF-GO-COMPILER-REPORT-AGREEMENT-ROW | DEEPSEEK | 50 | yes | 0 | 1 row(s) of compiler/report are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 67 | OFF-GO-COMPILER-SOURCE-AGREEMENT-ROW | DEEPSEEK | 50 | yes | 0 | 1 row(s) of compiler/source are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 68 | OFF-GO-EXAMPLES-EDITOR-GUI-CONTROL-ROWS | OPUS | 110 | no | 0 | 11 row(s) of examples/editor-gui/edit, examples/editor-gui/script are killed by Ergo laws or tests of the package; cmd/ergo/editor_gui_test.go is deleted |
| 69 | OFF-GO-EXAMPLES-DRAW-GUI-CANVAS-ROWS | OPUS | 110 | no | 0 | 8 row(s) of examples/draw-gui/canvas are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 70 | OFF-GO-EXAMPLES-DRAW-GUI-WINDOW-AND-SCRIPT-ROWS | OPUS | 90 | no | 1 | 5 row(s) of examples/draw-gui/window and script are killed by Ergo laws or tests of the package; cmd/ergo/draw_gui_test.go is deleted |
| 71 | OFF-GO-EXAMPLES-DASH-GUI-FEED-AND-PANEL-ROWS | OPUS | 110 | no | 0 | 9 row(s) of examples/dash-gui/feed and panel are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 72 | OFF-GO-EXAMPLES-DASH-GUI-SCREEN-AND-SCRIPT-ROWS | OPUS | 100 | no | 1 | 7 row(s) of examples/dash-gui/screen, script and cmd/dash-gui are killed by Ergo laws or tests of the package; cmd/ergo/dash_gui_test.go is deleted |
| 73 | OFF-GO-EXAMPLES-STARS-GUI-CONTROL-ROWS | OPUS | 100 | no | 0 | 6 row(s) of examples/stars-gui/catalog, examples/stars-gui/screen are killed by Ergo laws or tests of the package; cmd/ergo/stars_gui_test.go is deleted |
| 74 | OFF-GO-EXAMPLES-TOMLPARSE-CONTROL-ROWS | MAC | 100 | no | 0 | 5 row(s) of examples/tomlparse/toml are killed by Ergo laws or tests of the package; cmd/ergo/tomlparse_test.go is deleted |
| 75 | OFF-GO-EXAMPLES-STATION-STATS-CONTROL-ROWS | MAC | 100 | no | 0 | 4 row(s) of examples/station-stats/weather are killed by Ergo laws or tests of the package; cmd/ergo/stationstats_test.go is deleted |
| 76 | OFF-GO-EXAMPLES-LZPACK-CONTROL-ROWS | MAC | 100 | no | 0 | 3 row(s) of examples/lzpack/lz are killed by Ergo laws or tests of the package; cmd/ergo/lzpack_test.go is deleted |
| 77 | OFF-GO-EXAMPLES-TWIG-CONTROL-ROWS | MAC | 100 | no | 0 | 4 row(s) of examples/twig/eval, examples/twig/syntax are killed by Ergo laws or tests of the package; cmd/ergo/twig_test.go is deleted |
| 78 | OFF-GO-EXAMPLES-LINT-POLICY-PACK-ROWS | OPUS | 100 | no | 0 | 4 row(s) of examples/lint-policy/policy are killed by Ergo laws or tests of the package; cmd/ergo/lint_ergo_pack_test.go is deleted |
| 79 | OFF-GO-EXAMPLES-LEASE-SYNC-DIAGNOSTIC-ROW | DEEPSEEK | 45 | no | 1 | 1 row(s) of examples/lease-sync/replica are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 80 | OFF-GO-EXAMPLES-LIMITER-GENERATED-RPC-ROW | DEEPSEEK | 45 | no | 0 | 1 row(s) of examples/limiter/limits/limitsrpc are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 81 | OFF-GO-MODULES-ATLAS-KERNEL-WORKER-SNAPSHOT-ROW | OPUS | 60 | no | 0 | 1 row(s) of modules/atlas/kernel/worker are killed by Ergo laws or tests of the package; the Go tests lose those rows |
| 82 | GO-RESEARCH-AND-RECEIPT-PROGRAMS-ARE-DELETED-OR-NAMED | DEEPSEEK | 45 | no | 1 | docs/research and docs/receipts keep no Go program that nothing runs; one that a document cites as evidence is named in go-left.txt |
| 83 | STD-STRCONV-POW10-TABLE-IS-HELD-BY-A-LAW-NOT-A-GO-TOOL | MAC | 80 | yes | 0 | std/strconv's power-of-ten table is held by a law that recomputes drawn entries with exact integers; scripts/floattables is deleted |
| 84 | STD-OS-ERRNO-TEXTS-ARE-AUTHORED-NOT-COPIED-FROM-GO | DEEPSEEK | 50 | yes | 0 | std/os/errno.ergo is authored text with no Go import (the OS is the build's target constant); scripts/errnotext is deleted |
| 85 | STD-TZ-ZONES-ARE-WRITTEN-FROM-A-ZIC-TREE-WITHOUT-GO | MAC | 100 | yes | 1 | std/tz/iana/zones.ergo is written from a zic output directory by an Ergo program run as a gen line; scripts/tzdata is deleted |
| 86 | STD-UNICODE-TABLES-ARE-WRITTEN-FROM-UCD-WITHOUT-GO | MAC | 110 | yes | 0 | std's Unicode tables are written from the Unicode Character Database files by an Ergo program run as a gen line; std/unicode_tables_test.go is deleted |
| 87 | STD-MATH-ELEMENTARY-TABLES-ARE-HELD-WITHOUT-GO | OPUS | 110 | yes | 0 | std/math's elementary tables are held by laws that recompute drawn entries to the stated error bound; std/elementary_tables_test.go is deleted |
| 88 | BENCH-EVIDENCE-TOOLS-RUN-WITHOUT-GO | OPUS | 110 | no | 1 | A program's instruction count is measured by ergo record (compiler/obs); the benchmarks' recipes name it; scripts/opcount is deleted |
| 89 | GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER | OPUS | 100 | yes | 3 | After the cut-over no landing regenerates internal/linked, the export codecs, the body table, the std snapshot or the IR patch: the five gen lines leave ergo.work and the ledgers' regenerate fields go |
| 90 | STD-LAW-LEDGER-IS-WRITTEN-WITHOUT-GO | OPUS | 100 | yes | 3 | std/ergo.laws is written and checked by the Ergo CLI (the gen line of ergo.work names bin/ergo); scripts/stdlaws is deleted |
| 91 | ATLASCMDS-GENERATOR-RUNS-WITHOUT-GO | DEEPSEEK | 50 | no | 0 | examples/atlas/cmd/atlas/commands_gen.ergo is written by a shell script with the same bytes; scripts/atlascmds is deleted |
| 92 | JOIN-NATIVE-CALLS-A-C-FUNCTION-DECLARED-EXTERN-C | OPUS | 30 | no | 0 | A natively built Ergo program calls a C function it declares (direct extern c) |
| 93 | MODULES-CONVENIENCE-GO-IMPORTS-USE-STD | DEEPSEEK | 60 | no | 0 | modules/sqlmap/sqlite/folding.ergo, modules/board/sqlite/store_test.ergo and modules/sqlite/sqlite/files.ergo import no Go package |
| 94 | MODULES-GIT-LOCKS-HOST-USES-STD-NOT-GO-OS | OPUS | 100 | no | 0 | modules/git/locks' HostLockOps creates, syncs, renames and removes lock files through std fs; the package and its tests import no Go package |
| 95 | MODULES-SQLITE-CSQLITE-BINDS-THE-C-LIBRARY | OPUS | 110 | no | 1 | modules/sqlite/csqlite declares the SQLite C functions the driver needs as extern c and wraps them as typed Ergo operations with laws (open, prepare, bind, step, column, finalize, close) |
| 96 | MODULES-SQLITE-BINDS-C-SQLITE-NOT-THE-GO-DRIVER | OPUS | 110 | no | 2 | modules/sqlite's sql.DB provider runs on modules/sqlite/csqlite; modules/sqlite/driver (Go) and the nine generated ergo.bind copies are deleted |
| 97 | MODULES-ATLAS-LUAUVM-BINDS-C-WITHOUT-THE-GO-SHIM | OPUS | 110 | no | 1 | modules/atlas/kernel/luauvm declares the C ABI's session entries as extern c; the Go shim (shim.go, shim_nocgo.go) and its generated binding are deleted; the C sources live beside the module |
| 98 | MODULES-IMAGE-ORACLE-HOLDS-RECORDED-IMAGES-NOT-GO | MAC | 100 | no | 0 | modules/image's reference is a set of authored images with recorded pixels; the Go-backed provider GoImage and modules/image/goimage are deleted |
| 99 | MODULES-SIMD-SCAN-HAS-NO-GO-KERNELS | OPUS | 90 | no | 0 | modules/simd/scan runs its Ergo bodies; the five extern go kernels, modules/simd/kernel (6 Go files) and the rewrite laws that licensed them are deleted |
| 100 | EXAMPLES-ALLOC-COUNTS-USE-STD-TESTING-NOT-GO | DEEPSEEK | 45 | no | 0 | examples/catalog and examples/cborpack count allocations through std testing (std/testing/allocs.ergo), importing no Go package |
| 101 | EXAMPLES-ADMIT-HAS-AN-ERGO-SEMAPHORE | MAC | 90 | no | 0 | examples/admit's Gate is an Ergo machine with laws; the example imports no Go package and carries no ergo.bind or Go testdata |
| 102 | EXAMPLES-GOINTEROP-LEAVES-WITH-IMPORT-GO | DEEPSEEK | 45 | no | 0 | examples/gointerop is deleted with its tier line and ledger; what it showed that is not Go interop (sha256, stats) is already in other examples or is listed for the root |
| 103 | HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION | OPUS | 110 | no | 0 | hosts/mygo and hosts/opentui hold no Go on main: by the owner's choice they are ported to a C ABI host, or leave main at a tag with their Go-only rows |
| 104 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED | OPUS | 90 | yes | 7 | ERGO_ROUTE and every Go branch of the scripts are deleted: nothing in the tree builds or runs the Go CLI |
| 105 | MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED | OPUS | 60 | no | 2 | scripts/mutants, internal/schemata and the coverage store are deleted: no Go ledger is judged after the Go route's flag is gone |
| 106 | RESIDUE-GO-RUNNER-DELETED | DEEPSEEK | 45 | no | 2 | internal/residue and scripts/residue are deleted; ergo verify hygiene is the only judge of the tracked tree |
| 107 | LAND-DROPS-THE-GO-DERIVED-STEPS | OPUS | 110 | yes | 6 | The lander has no Go step: the derived-file regenerations, scripts/land/changed and the Go checks are deleted; bin/ergo comes from scripts/build-ergo.sh alone |
| 108 | EXAMPLES-GO-RUNNER-DELETED | DEEPSEEK | 60 | no | 3 | scripts/examples is deleted: its TypeScript and bun legs are steps of task gate that call bun directly |
| 109 | GATE-GO-RUNNER-DELETED | DEEPSEEK | 60 | no | 2 | scripts/gate, scripts/vetgoos, internal/closure and tools/provenance are deleted; scripts/gate.sh has one route |
| 110 | AGREE-GO-ORACLE-RETIRED | DEEPSEEK | 60 | yes | 2 | nb2agree.sh has no Go tier: the record and the cross-tier rule are the oracle; oracle-wrong.txt is deleted |
| 111 | LINT-GO-SDK-AND-GO-PACKS-DELETED | DEEPSEEK | 60 | no | 2 | The Go lint SDK (lint/), the Go plugin (plugins/go) and the Go rule pack example (examples/lintpack) deleted: rule packs are Ergo programs (examples/lint-policy is the worked one; the Ergo CLI's `lint --rules MANIFEST` and `lint test PATH --rules MANIFEST` run them over the pack protocol); the three ledger rows of examples/lintpack/policy/*.go are rows of Go code and go with it |
| 112 | GO-DELETE-CMD-ERGO | OPUS | 90 | yes | 9 | The Go CLI (cmd/ergo) deleted: compiler/cmd/ergo, built by the seed as bin/ergo since CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI; cmd/ergo's 2,888 tracked testdata files go with it except those a living reader names |
| 113 | GO-DELETE-SELFHOSTCHECK-AND-CLOSURE | DEEPSEEK | 60 | yes | 18 | The Go-against-Ergo agreement tests (internal/selfhostcheck) and the Go closure and floor tools (scripts/nb2closure, checkfloor, dodfloor) deleted: the recorded checker corpus (conformance/check, run by `ergo check --want` in task gate), the laws the OFF-GO-COMPILER-* units wrote, the agreement record (compiler/nb2/testdata/want) and the native fixpoint; the floors' Ergo twins are the compiler-source hygiene rules |
| 114 | GO-DELETE-STAGE0FRONT | DEEPSEEK | 60 | yes | 8 | The Go front of the Go route (internal/stage0front: the embedded std snapshot, the warm keys, the bridge to the linked Ergo packages) deleted: compiler/front and compiler/driver (the Ergo front the Ergo CLI runs); its .ergo fixtures moved by CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS |
| 115 | GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR | DEEPSEEK | 60 | yes | 4 | The linked closure (internal/linked: the lowered Go of compiler/api's and compiler/obs/host's reach) and its generator (scripts/linked) deleted: nothing: the Ergo packages it held as Go are compiled natively into bin/ergo; its regeneration stopped at GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER |
| 116 | GO-DELETE-STAGE0 | OPUS | 90 | yes | 10 | Stage 0 (internal/stage0: the Go checker, lowering, build, formatter, evaluator and their tests) deleted: compiler/ (the Ergo compiler), judged by its own laws, the recorded checker corpus, the agreement record and the fixpoint; no Go oracle remains |
| 117 | GO-DELETE-TOOLCHAIN-GOBIND-AND-BOOTSTRAP | DEEPSEEK | 60 | yes | 6 | The pinned Go toolchain and its tools (internal/toolchain, gobind, gocmd, gofacts, bindc's Go twin, pinset, stage, ergobuild, the IR spike, toolchain/ir and toolchain/pin, scripts/bootstrap, irport, pinsets, exportgen) deleted: the native seed (toolchain/seed.lock's native stanza, fetched by scripts/build-ergo.sh); Go interop (`ergo bind go`, `ergo go`, `ergo get` of Go modules) leaves with the Go backend (NB-7b); compiler/bindc stays (C headers) |
| 118 | GO-DELETE-GO-RUNTIME | OPUS | 80 | yes | 14 | The Go runtime (runtime/v1, runtime/rt, runtime/explore, testgen, obs, tzdata) deleted: compiler/nativert (the native C runtime, prebuilt by compiler/nativert/prebuilt.sh) and std's native rows (std/native.externs); the explored scheduler's model checks are `ergo verify explore` and the models/ suite |
| 119 | GO-DELETE-INTERNAL-REST | OPUS | 90 | yes | 14 | The rest of internal/ (task, rpcgen, apigen, mcpgen, llmgen, cligen, tsproj, schemata, proclimit, source, budget, producer, cases, hostsyntax, store, report, lawledger, testport, sizes, profmd, receipt, genmark, ergoversion, sitesratchet, evalgen, testwait, opcount, testinputs, experimental/kernelprobe) deleted: each folder's Ergo twin under compiler/ of the same name where one exists (compiler/budget, cases, proclimit, producer, receipt, report, source, lawledger, ergoversion, testinputs, gen for the generators, task from TASK-GRAPH-AND-KEYS-ARE-AN-ERGO-PACKAGE); a folder with no twin is listed in the request with what read it last |
| 120 | GO-DELETE-SCRIPTS-REST | DEEPSEEK | 60 | yes | 27 | The rest of the Go programs under scripts/ (buildcost, cachecost, servercount, workcost, langmigrate, surface, specrefs, gs25-move-std-api, duptests, dupbodies, corpuscells, actoragree, scopeagree, registercheck, budget, tn1record and what earlier units left) deleted: nothing for the one-shot migration tools (langmigrate, gs25-move-std-api, tn1record: their work is done and in history); the measuring tools measure Go builds and go with Go unless BENCH-EVIDENCE-TOOLS-RUN-WITHOUT-GO named a twin; the checks (specrefs, duptests, dupbodies, registercheck, surface) are hygiene rules already twinned or listed by the HYGIENE-* units |
| 121 | STD-GO-FILES-DELETED | DEEPSEEK | 60 | yes | 12 | The Go files of std (embed.go, std/gostd, main_test.go, native_externs_test.go) and tools/ts/embed.go deleted: the Ergo CLI reads std from the tree or from its own embedded copy (ERGO_STD; the seed carries std); std/gostd (Go's standard library declared as extern go for `import go`) leaves with Go interop; `nb2 externs STD` holds the native rows (LAND-NATIVE-EXTERNS-LINE-RUNS-IN-ERGO) |
| 122 | GO-MODULE-FILES-AND-GENERATED-BINDINGS-DELETED | DEEPSEEK | 70 | yes | 13 | No go.mod, go.sum or ergo.bind folder is tracked outside the named control programs; ergo.mod files carry no Go requirement |
| 123 | GO-CENSUS-HOLDS-ONLY-NAMED-CONTROLS | DEEPSEEK | 60 | no | 17 | Every tracked .go file is a named control or cited research program; go-left.txt has no other role; AGENTS.md, README.md and the glossary describe a native compiler with no Go |

Totals: 123 units, 10425 minutes of estimates; OPUS 75, DEEPSEEK 32, MAC 16. The six JOIN units have no worker: the root runs their Done on each landing.

Accept lines are written for the base. A unit that lands after MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER runs `bin/ergo-self verify mutants --check-apply` and `--check-touched` where its lines say `go run ./scripts/mutants`; after RESIDUE-GO-RUNNER-DELETED it runs `bin/ergo verify hygiene` where they say `go run ./scripts/residue`; after the cut-over `bin/ergo-self` is `bin/ergo`. The root rewrites those words when it briefs the unit; the Done lines need no rewrite. MAC units carry `host: mac` and the same command lines as the Linux ones (the Mac root maps the systemd-run prefix, as for the earlier Mac batches).

## 3. The repository's tools: Ergo twin, and the unit that deletes the Go one

| Tool (Go) | Ergo side at the base | Units that finish the twin | Unit that deletes the Go |
| --- | --- | --- | --- |
| scripts/mutants (63 files) | compiler/mutants and compiler/cmd/ergo/mutants_cmd.ergo: `ergo verify mutants` runs a ledger; it has no --check-apply or --check-touched, runs a killer only in the row's package, cannot judge `examples:` killers, and its test run panics natively (measured) | MUTANTS-ERGO-CHECK-APPLY…, …CHECK-TOUCHED…, …RUNS-A-KILLER-IN-THE-KILLERS-PACKAGE, …JUDGES-EXAMPLES-KILLERS…, …BOUNDS-EACH-KILLER-RUN, MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER | MUTANTS-GO-RUNNER-AND-COVERAGE-STORE-DELETED |
| internal/residue (53 rules) | compiler/hygiene: 12 rules twinned, run by `ergo-self verify hygiene`; the Go CLI has no `verify hygiene` (measured: 'unknown subcommand hygiene') | six HYGIENE-*-HAVE-ERGO-TWINS units (17 rules), HYGIENE-EVERY-TRACKED-GO-FILE-HAS-A-REASON-ROW (new rule, in compiler/hygiene by the 2026-12-11 rule), RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER; 24 rules judge Go only and die with it | RESIDUE-GO-RUNNER-DELETED |
| scripts/linked + internal/linked | none needed | GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER | GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR |
| scripts/land (land.sh, 2 Go helpers, 53 go lines) | compiler/cmd/landreach builds natively in 10 s (measured) | LAND-REACH-RUNS-THE-ERGO-BINARY, LAND-FORMAT-AND-STD-LINES-RUN-IN-ERGO, LAND-NATIVE-EXTERNS-LINE-RUNS-IN-ERGO, NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO, AGREE-LANDING-LINE-JUDGES-AGAINST-THE-RECORD, CHECK-AGREEMENT-RATCHET-RETIRED, BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED | LAND-DROPS-THE-GO-DERIVED-STEPS |
| scripts/gate (149 files; fast tier 130 steps, 118 of them `go test`) | none: `ergo task` is a 'pending backend cutover' stub in the Ergo CLI (measured) | TASK-GRAPH-AND-KEYS-ARE-AN-ERGO-PACKAGE, ERGO-CLI-TASK-RUNS-GEN-AND-NAMED-TASKS, ERGO-CLI-TASK-GEN-CHECK…, GATE-ERGO-STEPS-ARE-ONE-TASK-OF-ERGO-WORK, GATE-TASK-SKIPS-WHAT-A-DIFF-CANNOT-REACH, the five swaps (ERGOTESTS, EXAMPLES-TIERS, CONFORMANCE, DOWNSTREAM, WAYFINDER), GATE-PASSES-WITH-NO-GO-ON-PATH | GATE-GO-RUNNER-DELETED |
| scripts/lanework (lanework.sh, 6 go lines, 3 Go tests) | the script itself | LANEWORK-WARMS-AND-TESTS-WITHOUT-GO | the same unit |
| scripts/verify-runner (18 go lines, 3 Go tests) | the scripts themselves | VERIFY-RUNNER-STEPS-AND-TESTS-RUN-WITHOUT-GO | the same unit |
| scripts/agreejudge, scripts/unitcheck | compiler/nb2/cmd/agreejudge (builds natively, 6 s), compiler/cmd/unitjudge (10 s) | (the Mac's NB2-ORACLE-SCRIPTS-JUDGE-WITH-NB2-NOT-GO) | AGREEJUDGE-GO-DELETED, UNITCHECK-GO-DELETED |
| scripts/examples (39 files) | `ergo verify cases` | EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER | EXAMPLES-GO-RUNNER-DELETED |
| scripts/ergotests (9 files) | `ergo test` | ERGOTESTS-STEPS-RUN-ERGO-TEST | the same unit |
| cmd/ergo (the Go CLI) | compiler/cmd/ergo: 11 verbs real, 13 stubs (measured) | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT, the seed units, the cut-over; the stubs are planner J's (JOIN-ERGO-CLI-ANSWERS-EVERY-VERB…) | GO-DELETE-CMD-ERGO |

One script, `scripts/build-ergo.sh` (unit 13), is the only place that knows how bin/ergo is made: first by the Go route with the Ergo CLI beside it as bin/ergo-self, then from the native seed, then with the routes swapped, then with one route. Every Ergo twin above is called as `bin/ergo-self …` until the cut-over renames it.

## 4. The oracle: what replaces Go's answers

| What Go answers today | Cost on a landing | What replaces it | Units |
| --- | --- | --- | --- |
| The agreement run's tier `go`: every corpus program built and run on the Go route (775 programs; 306 authored, the rest generated) | 59 minutes (the brief's figure; not re-measured here) | Authored programs: a recorded observation per program (`compiler/nb2/testdata/want/NAME.obs`), written from Go once and held equal to Go in the background while Go lives. Generated programs: no record (AGENTS.md forbids pinned digests of generated corpora); the three native tiers (interpreter, emitted, counted) must agree with each other. | AGREE-AUTHORED-PROGRAMS-RECORD-THEIR-OBSERVATION, AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS, AGREE-LANDING-LINE-JUDGES-AGAINST-THE-RECORD (the landing stops waiting for Go; the Go comparison moves to the verify runner), AGREE-GO-ORACLE-RETIRED |
| The checker agreement: the Ergo checker's diagnostics against the Go checker's, ratcheted in check_agree.sites (2,507 cases, 10 open sites) | RATCHET_TIMEOUT 2400 s | The checker corpus with `// want CODE` markers, moved to conformance/check and run by `ergo check --want` in task gate; the 10 sites decided one by one | CHECK-WANT-FIXTURES-RUN-IN-THE-ERGO-CLI, CHECKER-FIXTURES-MOVE-OUT-OF-STAGE0-WITH-WANT-MARKERS, CHECK-AGREEMENT-SITES-ARE-DECIDED-AS-MARKED-FIXTURES, CHECK-AGREEMENT-RATCHET-RETIRED |
| The linked closure: 'the Go CLI runs today's compiler' (internal/linked regenerated and its tests rerun on every bump) | the bump steps of land.sh | Nothing: after the cut-over the promise is gone. The Go route is frozen as the compiler of the cut-over commit, kept only as the rollback | GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER, GO-DELETE-LINKED-CLOSURE-AND-ITS-GENERATOR |
| The formatter against the Go-built seed binary; the layout model in Go; copy counts read from lowered Go; C runtime primitives against Go's os | Go tests | Laws and seeded properties in the Ergo package, with the reference model ported beside the law; counters of work; recorded corpus programs for the C primitives | the OFF-GO-COMPILER-* units |
| The compiler against itself | nb2fixpoint (stage 2 == stage 3) | The same, from the native seed, for the whole CLI | JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT, BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED (`--check-fixpoint`) |

## 5. The cut-over, as units, with what must be green before each

| Step | Unit | Green before it lands | Reversible by |
| --- | --- | --- | --- |
| 0 | SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT | nothing (startable now) | a revert |
| 1 | NATIVE-SEED-IS-LOCKED-AND-FETCHED-BY-BUILD-ERGO | JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT; two fixpoint runs give the same bytes | a revert |
| 2 | BIN-ERGO-SELF-IS-BUILT-BY-THE-NATIVE-SEED | step 1; every Ergo twin gives the same verdict natively as Go-built (the unit's table) | a revert |
| 3 | CUTOVER-BIN-ERGO-IS-THE-SEED-BUILT-ERGO-CLI (default route native; Go behind `ERGO_ROUTE=go`, read by scripts only) | the CLI fixpoint; no verb the tree calls is a stub; native `ergo test` passes compiler, std, modules; the agreement run refuses 0 and disagrees 0; the landing's agreement line no longer needs Go; every fast-tier example passes natively; ledgers and tree rules have Ergo judges; task gate exists | one revert: nothing is deleted |
| 3b | GATE-PASSES-WITH-NO-GO-ON-PATH (R4's Done), LANEWORK-WARMS-AND-TESTS-WITHOUT-GO, GO-DERIVED-FILES-STOP-REGENERATING-AT-THE-CUTOVER | step 3 and the gate swaps | a revert each |
| 4 | GO-ROUTE-FLAG-AND-ITS-SCRIPT-BRANCHES-DELETED | the gate passes with no go on PATH; no ledger row of an .ergo file is killed only by Go (std: the Mac's join; outside std: the OFF-GO-* units; hosts: the owner's answer); std, compiler and modules import no Go; a week of landings on the native default with no critical red from the native route, or the root's written waiver | a revert while the Go still exists |
| 5 | the GO-DELETE-* units in the order of 1.2, ending in GO-CENSUS-HOLDS-ONLY-NAMED-CONTROLS (R5's Done) | step 4; each unit's own edges | history (and the tag go-hosts-final for the hosts) |

After step 3 the background (not blocking) runs: the full Go gate under ERGO_ROUTE=go, the agreement against the Go oracle, the whole ledgers fresh on the native route.

## 6. Go killers of Ergo packages outside std

| Unit | rows | who |
| --- | ---: | --- |
| OFF-GO-COMPILER-CHECK-EXPR-TYPER-AGREEMENT-ROWS | 12 | OPUS |
| OFF-GO-COMPILER-CHECK-EXPR-CALL-AGREEMENT-ROWS | 11 | OPUS |
| OFF-GO-COMPILER-CHECK-DIAG-AGREEMENT-ROWS | 2 | DEEPSEEK |
| OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS | 6 | OPUS |
| OFF-GO-COMPILER-CHECK-EXPR-CALL-TYPES-ROWS | 10 | OPUS |
| OFF-GO-COMPILER-CHECK-LOAD-SHARING-ROWS | 5 | OPUS |
| OFF-GO-COMPILER-FORMAT-SEED-AGREEMENT-ROWS | 9 | OPUS |
| OFF-GO-COMPILER-FORMAT-LAYOUT-MODEL-AND-WORK-ROWS | 7 | OPUS |
| OFF-GO-COMPILER-FORMAT-ROUNDTRIP-ROWS | 10 | MAC |
| OFF-GO-COMPILER-SYNTAX-CHECKER-AND-WANT-ROWS | 8 | MAC |
| OFF-GO-COMPILER-NATIVERT-HOST-PRIMITIVE-ROWS | 4 | OPUS |
| OFF-GO-COMPILER-NATIVERT-EXEC-AND-TERM-ROWS | 5 | OPUS |
| OFF-GO-COMPILER-EVAL-COPIES-ROWS | 8 | OPUS |
| OFF-GO-COMPILER-NB2-EMIT-COPIES-ROWS | 2 | OPUS |
| OFF-GO-COMPILER-NB2-FROMCHECK-COPIES-ROWS | 2 | OPUS |
| OFF-GO-COMPILER-CACHEKEY-AGREEMENT-ROWS | 2 | DEEPSEEK |
| OFF-GO-COMPILER-REPORT-AGREEMENT-ROW | 1 | DEEPSEEK |
| OFF-GO-COMPILER-SOURCE-AGREEMENT-ROW | 1 | DEEPSEEK |
| OFF-GO-EXAMPLES-EDITOR-GUI-CONTROL-ROWS | 11 | OPUS |
| OFF-GO-EXAMPLES-DRAW-GUI-CANVAS-ROWS | 8 | OPUS |
| OFF-GO-EXAMPLES-DRAW-GUI-WINDOW-AND-SCRIPT-ROWS | 5 | OPUS |
| OFF-GO-EXAMPLES-DASH-GUI-FEED-AND-PANEL-ROWS | 9 | OPUS |
| OFF-GO-EXAMPLES-DASH-GUI-SCREEN-AND-SCRIPT-ROWS | 7 | OPUS |
| OFF-GO-EXAMPLES-STARS-GUI-CONTROL-ROWS | 6 | OPUS |
| OFF-GO-EXAMPLES-TOMLPARSE-CONTROL-ROWS | 5 | MAC |
| OFF-GO-EXAMPLES-STATION-STATS-CONTROL-ROWS | 4 | MAC |
| OFF-GO-EXAMPLES-LZPACK-CONTROL-ROWS | 3 | MAC |
| OFF-GO-EXAMPLES-TWIG-CONTROL-ROWS | 4 | MAC |
| OFF-GO-EXAMPLES-LINT-POLICY-PACK-ROWS | 4 | OPUS |
| OFF-GO-EXAMPLES-LEASE-SYNC-DIAGNOSTIC-ROW | 1 | DEEPSEEK |
| OFF-GO-EXAMPLES-LIMITER-GENERATED-RPC-ROW | 1 | DEEPSEEK |
| OFF-GO-MODULES-ATLAS-KERNEL-WORKER-SNAPSHOT-ROW | 1 | OPUS |

Sum: 174 rows. Plus 1 row (judgecmd-usage-line-text) inside AGREEJUDGE-GO-DELETED. Not written here because the Mac's briefs hold them: OFF-GO-COMPILER-SYNTAX-DUMP-FIXLINES, -SYNTAX-HOST-FILESTAT, -SYNTAX-LETS, -FORMAT-FUNCSREWRITE, -FORMAT-COMMENTS, -FORMAT-WIREKEYS, -FORMAT-FACTS-SYNTAX, -FORMAT-ORPATTERN, OFF-GO-EXAMPLES-RAYTRACE, -MDHTML, -KMEANS (ids as INDEX-M1..M6 spell them).

Each Done is a jq scan of every ledger: it prints the rows of the named files whose killers are all Go tests and include the named Go tests, and exits 1 while any is left; then, where the Go test file belongs to one example, that the file is gone; then that `ergo test` of the package passes.

## 7. What was not written, and why

- **Refusals by cause, the Go-free toolchain's commands, std's externs, arm64** (planners I and J) and **std's Go-killer rows** (the Mac's planner): not this slice. Their unit ids were not available (roadmap/I and roadmap/J held only their briefs), so each edge into their work is a JOIN unit with a measured red and a Done; the root replaces a JOIN id by the real one when it exists.
- **A native UI host** (replacing hosts/mygo and hosts/opentui): a plan of its own and the owner's choice (question 2). HOSTS-GO-LEAVES-MAIN-BY-THE-OWNERS-DECISION is written for the reversible end only and does not start without the answer. No killer units for the 118 Go-only rows of hosts/*.ergo: under that end they leave with their files.
- **Vector bodies in the native emitter** (what modules/simd's Go kernels gave): no unit; nobody has measured a need on the native route. The module keeps its Ergo bodies.
- **Removing `import go`, `extern go`, `ergo bind go`, `ergo get` of Go modules from the language and deleting their Ergo-side packages** (compiler/gobind, gocmd, gofacts, stage0front, all .ergo): a language change of planner J's commands, and they are not .go files. This plan deletes the Go they bind and the examples and modules that use them.
- **Ergo twins of the 24 residue rules that judge Go sources**: they die with the Go (listed in RESIDUE-TWINNED-RULES-LEAVE-THE-GO-RUNNER).
- **Ports of scripts/buildcost, cachecost, servercount, workcost, stdcount**: they measure Go builds or Go's std as the rival. GO-DELETE-SCRIPTS-REST lists each with its last reader; a twin is a unit only when a reader is named.
- **cmd/wayfinder's GitHub subcommands**: only `check --snapshot` (the gate's step) is ported; the rest when someone needs it.
- **Per-row units for the 1,136 `examples:`-killed rows and the 481 cross-package rows**: one runner unit each fixes the class.
- **arm64 and macOS seeds, signing, release publishing**: planner J's release chain; NATIVE-SEED pins linux/amd64 for the repository's own use.
- **CI**: the repository tracks no workflow files (measured), so there is nothing to cut.
- **A unit per example that fails natively**: the cause of each is a refusal or an extern (planners I and J). EXAMPLES-TIERS-RUN-BY-THE-TASK-RUNNER tables the verdicts; the cut-over's green list holds the tier.
- **Why the native `ergo test` panics** ('index out of range [36] with length 36' after 5 min 30 s on ./mutants): seen, not diagnosed; it is JOIN-NATIVE-TEST-PASSES-…'s red and planner J's item.

## 8. Questions for the owner (through the root), each with the assumption worked on

1. **Where does the native seed live?** Publishing is external. Assumed: the workbox's shared cache and `ERGO_SEED_FILE` on the Mac; the lock keeps the GitHub release URL (asset `seed-1`) and nothing fetches it until the owner publishes. Unit: NATIVE-SEED-IS-LOCKED-AND-FETCHED-BY-BUILD-ERGO.
1. **The UI hosts after Go**: (A) hosts/mygo and hosts/opentui leave main at a tag until a native host exists, or (B) a native host plan comes first and the deletion waits? Assumed (A); the unit does not start without the answer. This is the one question that can hold R5's Done.
1. **Do the Go control programs stay** (69 files: benchmarks, examples' control and floor programs, size controls) as named exceptions that the gate never builds? Assumed yes.
1. **`import go` leaves the language with the Go backend** (NB-7b; LANG-COMPLETE-1209 question 2, recommended yes). Assumed yes: examples/gointerop is deleted, the five extern-go checker rules are retired, std/gostd goes.
1. **Which SQLite for modules/sqlite**: the system library, or the vendored amalgamation? Assumed the system library with a version floor. (The root may decide this one.)
1. **The SIMD rule**: the Go vector kernels leave with Go and vector bodies return as a native-emitter unit when a measured need exists. Assumed yes.
1. **After the cut-over the Go route is frozen** as the compiler of the cut-over commit (a rollback, not today's compiler). Assumed yes. (The root may decide.)
1. **Unicode and tz source data**: tracked in the tree, or a directory argument with pinned sha256 lines? Assumed not tracked. (The root may decide.)

## 9. Checks run, and what could not be reproduced

- Every `done_cmd` and every `accept_cmds` line passes `/bin/sh -n` (dash): 703 commands, 0 syntax errors (measured).
- 121 of 123 Dones were run in the lane with `. .git/lane.env`: every one exits 1, none longer than 1 s (the cheap first clause names the cause); each unit's `done_at_base` holds the exit code and the line printed.
- The two heavy Dones were run to their end, one at a time, under a 16G scope: JOIN-NATIVE-BUILDS-THE-ERGO-CLI-AT-A-FIXPOINT exits 1 after 1,265 s (ergo-nb2's own fixpoint holds; its stage 2 refuses ./cmd/ergo: 'compiler/cmd/ergo.main: untyped: the checker left a generic call untyped … slices.Sort [lane CHECKER]', then the exec.Running rows [lane CORE]); JOIN-NATIVE-TEST-PASSES-COMPILER-STD-AND-MODULES exits 1 after 575 s ('panic: runtime error: index out of range [36] with length 36'). So all 123 Dones are red at the base (measured).
- Validation of the file: 24 keys in the model's order on every unit; ids unique and at most 60 characters; every `depends_on` entry is a unit id of this file or the Mac's published NB2-ORACLE-SCRIPTS-JUDGE-WITH-NB2-NOT-GO; no cycle; no '| tail'; no pinned totals in a Done; the banned word appears in no field (one ledger row's name contains it and is written undef* in its unit).
- Census completeness: all 4280 tracked .go paths matched a row of section 1 (measured).
- Not reproduced: the 59 minutes of the Go oracle on a landing (the brief's figure; the full agreement run was not rerun for this plan); the Mac planner's 1,570 std rows (their count); whether the Ergo CLI's own `build` verb takes the native route by default (JOIN-NATIVE-BUILDS-THE-ERGO-CLI's Done guards it by refusing a Go binary).
- Earlier in this planning session (measured, logs under /tmp/opencode/plan-k/): native stage 2 of ergo-nb2 built in 2 min 28 s (111,016,448 bytes); it builds landreach, unitjudge, agreejudge, ledgerdump and lintdump (6 to 201 s) and refuses compiler/cmd/ergo (348 lines, exit 1 after 507 s) and cmd/ergo-split; `test ./mutants` panics after 5 min 30 s.
- The lane is clean (`git status --short` prints nothing; bin/ apart) and no background shell is left.
