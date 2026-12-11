# Ember batch 45 (for the Mac): 13 Mac-sized units from planners I and H, on main 508

Base for all: eee353a3c02c45d9fdd03cc5a8a54a469aec840d (origin wf10-keep/base = main 508, landed 2026-12-11T16:39Z). Heads come back as origin ember/<id lowercased>, as the std units do; the hel root's intake merges each into the rolling tree.

Order: the three R1 units first (the native compiler's uninstantiated generics), then the red on main (fleet examples), then the rest.

- FLEET-EXAMPLES-KEEP-LEASES-AND-AWAIT-FRAMED-LISTENER: Raise fleetConfig's file-store lease TTL/Skew to poolNodeConfig's budget, avoid 5s keep-alive idle races, and await listener readiness in callNode before publishing (35 min; Class 1.5a (red on main without a fix): )
- CHECK-LAWS-IGNORING-PARAMETERS-BECOME-TESTS: Convert all 50 ignored-parameter laws across 12 files of compiler/check into test declarations and update their mutant ledgers (45 min; Class 2.8b (the loop, ruling 19): 50 par)
- STD-LAWS-IGNORING-PARAMETERS-BECOME-TESTS: Convert the 10 ignored-parameter laws in std/actor, std/supervise, and std/ui into test declarations and update std/ergo.laws and ledgers (35 min; Class 2.8c (the loop, ruling 19): 10 par)
- MODULES-AND-TOOLS-LAWS-IGNORING-PARAMETERS-BECOME-TESTS: Convert 4 top-level ignored-parameter laws to tests and fix the 2 SqliteSuite member laws in modules/board/sqlite/store_test.ergo (35 min; Class 2.8d (the loop, ruling 19): 6 rema)
- CASES-PROPERTY-KEY-CARRIES-THE-PACKAGE-PATH: Key stored cases in cmd/ergo by the package's module-qualified import path (with legacy 'main' read fallback) so sibling packages never collide (35 min; Class 2.11c (the loop, state.md): cmd/er; after CMD-STORED-CASES-UNREADABLE-FILE-REFUSES, which is on main 508)
- HARMONY-CELLS-HOST-FAKE-IS-TERM-SCRIPT: Delete modules/cells/host.{Fake,NewFake} and add optional stdout write logging to std/term.Script so cells/host laws run on term.Script (35 min; Class 4.14a (Harmony 1, 2026-12-11-verdi)
- WORKSPLIT-WIRE-IS-HELD-EQUAL-TO-WORK-LANGUAGE: Add a compiler/hygiene rule and law holding compiler/worksplit's 13 wire declarations equal to modules/work/work's declarations (40 min; Class 4.14c (Harmony 3, 2026-12-11-verdi)
- CHECK-NARROW-REMAINDER-BOUND-IS-TIGHT: Add tightness law NonnegHiRemainderBoundIsReached on x % n in compiler/check/expr/narrow.ergo and a mutant row killed by ExpressionProofNeverLies (30 min; Class 4.17a (Lynx take 1, research/PRIOR)
- NB2-EMIT-DELETES-DEAD-UNCALLED-GENERIC-HELPERS: Delete dead uncalled generic functions EmitGlobalAddr, EmitRcOp, and callRt in compiler/nb2/emit (35 min; R1 Wide uninstantiated generics cause 24)
- STD-CORE-PACKAGES-HAVE-LAWS-FOR-UNINSTANTIATED-GENERICS: Write pure-Ergo bodies for strings.FieldsFunc/TrimFunc and add in-package laws for 11 core std generics (85 min; R1 Wide uninstantiated generics cause 25)
- STD-CONCURRENCY-AND-WIRE-GENERICS-HAVE-IN-PACKAGE-LAWS: Add drawn-input in-package laws in std/{task,trace,testing,rpc,http} instantiating 9 pure-Ergo generics (85 min; R1 Wide uninstantiated generics cause 26)
- HOIST-505-UI-AND-TEXT-DUPLICATE-FUNCS: Move desktop and cells/host onto std/ui.{BoxStyle,BoxOf} and hoist runesOf into std/utf8.RuneStrings across 4 callers (40 min; Class 2.11f-1 (the loop, state.md): hois)
- HOIST-505-SLICE-FS-AND-FIXTURE-DUPLICATE-FUNCS: Replace 18 duplicate slice helpers with existing std/slices.{Contains,Equal,With} and hoist the remaining 9 helpers into std/{slices,cmp,fs,json,fstest} (55 min; Class 2.11f-2 (the loop, state.md): hois)

Known on this base, not yours: TestStdLawLedger is red for std tests "which nothing runs" and laws without a runners.txt line (unit STD-LAW-LEDGER-HOLDS-STD-TESTS-THE-GATE-RUNS is with a worker on hel): report that line red with exactly your own names and go on.

Units: FLEET-EXAMPLES-KEEP-LEASES-AND-AWAIT-FRAMED-LISTENER CHECK-LAWS-IGNORING-PARAMETERS-BECOME-TESTS STD-LAWS-IGNORING-PARAMETERS-BECOME-TESTS MODULES-AND-TOOLS-LAWS-IGNORING-PARAMETERS-BECOME-TESTS CASES-PROPERTY-KEY-CARRIES-THE-PACKAGE-PATH HARMONY-CELLS-HOST-FAKE-IS-TERM-SCRIPT WORKSPLIT-WIRE-IS-HELD-EQUAL-TO-WORK-LANGUAGE CHECK-NARROW-REMAINDER-BOUND-IS-TIGHT NB2-EMIT-DELETES-DEAD-UNCALLED-GENERIC-HELPERS STD-CORE-PACKAGES-HAVE-LAWS-FOR-UNINSTANTIATED-GENERICS STD-CONCURRENCY-AND-WIRE-GENERICS-HAVE-IN-PACKAGE-LAWS HOIST-505-UI-AND-TEXT-DUPLICATE-FUNCS HOIST-505-SLICE-FS-AND-FIXTURE-DUPLICATE-FUNCS
