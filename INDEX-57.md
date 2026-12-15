# Ember batch 57 (the exe box's free slot and the Mac's free lanes): 8 example-law units, screened red at the base on hel

Base for all: f38eab57ee96c47cbc69001e621e896e04b76dc9 (origin wf10-keep/trial at 18:52Z 2026-12-15). Heads come back as origin ember/<id lowercased>.

The owner, 2026-12-15T17:25Z (verbatim): "i want to be swarm, and i want at least 20 to 30 sub-agents happening at once."

Each unit adds ONE law beside the declaration it is about in one example folder, and one mutant row its law kills (a new testdata/mutants.json where the folder has none). Planned today by planner W1215S at acbd03ccce; each Done was RUN at the base on hel by the lane screen and is red there (exit 1: the law is missing). The planner INFERRED that no existing law kills the mutant: step 2 of each method applies the mutant first: if an existing law already kills it, stop and hand back "already killed by <name>" instead of adding a law. Every host can run these (darwin or linux; nothing but bin/ergo and the example's own module). Take them in any order; they share no file.

NOT in this batch: batch 56 (NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS) waits only for the os arm's IN line at the intake (fs, net and exec are in the trial).

- EXAMPLES-DEPS-MEMORY-NEW-REGISTRY-LAW: examples/deps/memory/registry.ergo: law VersionsListEachReleaseOnceAndAnUnknownPackageIsRefused beside NewRegistry, killing deps-memory-registry-keeps-a-repeated-first-release (40 min)
- EXAMPLES-TRIAGE-ENTRY-PARSE-LAW: examples/triage/entry/entry.ergo: law ParseReadsASeverityAndAHostAndRefusesAnyOtherShape beside Parse, killing triage-entry-parse-accepts-three-fields (40 min)
- EXAMPLES-TIDEWALK-REPLAY-WALK-WORD-LAW: examples/tidewalk-replay/walk/machine.ergo: law WordNamesEachDecisionApart beside Word, killing tidewalk-word-calls-a-stay-an-enter (30 min)
- EXAMPLES-BACKUPS-KEEPER-STEP-LAW: examples/backups/keeper/saga.ergo: law AnOverdueStoreIsAbortedAndAnEarlyTickIsIgnored beside Step, killing backups-keeper-a-tick-at-the-due-time-is-ignored (40 min)
- EXAMPLES-CALC-AST-SYMBOL-LAW: examples/calc/ast/expr.ergo: law SymbolsTellEveryOpApart beside Symbol, killing calc-ast-mod-prints-as-div (40 min)
- EXAMPLES-CONFPARSE-CONFIG-PLACE-LAW: examples/confparse/config/problem.ergo: law PlaceOfAFileOriginIsFileLineColumn beside Place, killing confparse-place-swaps-line-and-column (30 min)
- EXAMPLES-FORGE-MEMORY-VALUE-LAW: examples/forge/memory/ores.ergo: law OresHoldOnlyGradedWorthsAndRefuseTheRest beside Value, killing forge-ores-keep-an-ungraded-worth (40 min)
- EXAMPLES-IDLE-TIMER-DISPLAY-SECONDS-LAW: examples/idle-timer/display/machine.ergo: law SecondsRoundsAStartedSecondUp beside Seconds, killing idle-timer-seconds-rounds-down (30 min)
