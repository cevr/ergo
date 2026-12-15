# Ember batch exe-6 (for the exe box): 10 units, on main 546

Base for all: d79bf1a0595d6d3942b71346d5793eb66c25ab92 (origin main 546, landed 2026-12-15T03:26Z). Heads come back as origin ember/<id lowercased>.

Cut by planner SWARM-GAP (the native route's refusals by cause: each unit makes one refused shape lower, with a law in compiler/nb2/fromcheck or compiler/nb2/laws and a ledger row). They are the exe box's because they build and run the native route's tests (Linux, memory-hungry: one or two lanes at a time, in this order). Each owns ONE source file; all share compiler/nb2/fromcheck/testdata/mutants.json or compiler/nb2/laws/testdata/mutants.json: own rows only, new rows at the END; the root merges the ledgers at intake. NOT screened by the hel root: run each Done at the base first; green at the base = stop and say so (the gap moves daily: 141 refused at main 546). Known at this base, not yours: scripts/examples, TestCompilerCheckAgrees, TestSelfHostedLintHoldsCeilings; the agreement run's one red (program alarms on the interpreter tier: its fix runs here).

- NB2-WITH-CONTEXT-LITERAL-NEEDS-HEADER-CONVERTS-TO-VALUE: compiler/nb2/fromcheck/with.ergo lowers a context needs R { ... } literal converted to Context[Row] (35 min)
- NB2-RECORDS-IMPORTED-NAMED-CONTEXT-CONVERTS-TO-VALUE: compiler/nb2/fromcheck/records.ergo lowers an imported named context pkg.Ctx where Context[Row] is expected (45 min)
- NB2-SEQS-THREE-INDEX-SLICE-LOWERS: compiler/nb2/fromcheck/seqs.ergo lowers 3-index slice expressions xs[lo:hi:max] on slices and arrays (35 min)
- NB2-EXPR-IMPORTED-MACHINE-INITIAL-VALUE-LOWERS: compiler/nb2/fromcheck/expr.ergo lowers an imported machine's initial state expression in its declaring package (45 min)
- NB2-FAILURES-NESTED-PARTIAL-CATCH-LOWERS: compiler/nb2/fromcheck/failures.ergo lowers a catch expression wrapping a partial catch expression (45 min)
- NB2-LAWS-PARAMWHERE-DURATION-AND-RUNE-BOUNDS-RUN: compiler/nb2/laws/paramwhere.ergo lowers duration and rune/char literal parameter where clauses into span refinements (40 min)
- NB2-TYPES-GENERIC-OPERATION-KNAMED-PASSES-SUBST: compiler/nb2/fromcheck/types.ergo passes subst and argKey when lowering a generic operation type as KNamed (35 min)
- NB2-ALIAS-PRELUDE-ALIAS-SKIPS-BUILTIN-OPS-AND-ARITY-MISMATCHES: compiler/nb2/fromcheck/alias.ergo preludeAliasFn ignores builtin.ergo receiver ops and arity mismatches when resolving prelude aliases (35 min)
- NB2-BARELAWS-LOWERS-TRAILING-BLOCKS-AND-GENERIC-BARE-OPS: compiler/nb2/fromcheck/barelaws.ergo bareOpCall lowers trailing-block and generic bare operation calls in operation-type member laws (45 min)
- NB2-LAWS-ASSERTS-REPORTS-UNCAUGHT-TRY-AND-HARNESS-FAILURES: compiler/nb2/laws/asserts.ergo runOneAssert formats escaped try failures with FormatVal, checks SSA RFail parity, and strips panic prefix on harness reports (35 min)
