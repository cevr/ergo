# Ember batch 47 (for the Mac): 10 Mac-sized units, on main 518

Base for all: e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 (origin main 518, landed 2026-12-13T03:39Z). Heads come back as origin ember/<id lowercased>; the hel root's intake merges each into the rolling tree. A head that is not ready goes to ember-wip/*.

Sized for about nine workers (the Mac root's host note, 05:0xZ: the one check slot is the limit). The first five are planner L's Mac units (the Saturday-evening riff's owed items, each red at main 517 by the planner's run); the rest are Go-free row units of roadmap planner K. No performance unit is here: a unit whose Done is a measured cost goes to a Gemini model on the Linux host (owner, 2026-12-13).

Four reds of main 518 are named in every brief ("From the root"): a worker that meets one says "same at the base" and goes on.

- BOARD-SERVE-STARTGATE-IS-DATA-NOT-AN-OPERATION-TYPE: Replace unexported startGate operation type in modules/board/serve with a task-safe handle record so serve is  (35 min)
- HYGIENE-HOLDS-STD-CORE-IMPORTS-AND-DROPS-GO-KILLER: Enforce std bootstrap import layering and DAG acyclicity in compiler/hygiene and re-home core-imports-collecti (45 min)
- STD-UI-EXPLORE-SWARM-AND-IDLE-ROWS-RESTORED-AND-KILLED-FAST: Restore ux-swarm-can-leave-none to its non-panic empty-return break and add direct deterministic killers in st (40 min)
- LINT-METRICS-TABLE: Add ergo lint metrics [PATH...] [--json] [--diff[=REV]] printing per-function cognitive, NPath, nesting, trave (50 min)
- LINT-COMPLEXITY-RATCHET: Support named-function shrink-only complexity ratchets and mode advisory header directives in compiler/lint ra (50 min)
- OFF-GO-EXAMPLES-STARS-GUI-CONTROL-ROWS: 6 row(s) of examples/stars-gui/catalog, examples/stars-gui/screen are killed by Ergo laws or tests of the pack (100 min)
- OFF-GO-EXAMPLES-LINT-POLICY-PACK-ROWS: 4 row(s) of examples/lint-policy/policy are killed by Ergo laws or tests of the package; cmd/ergo/lint_ergo_pa (100 min)
- OFF-GO-COMPILER-CHECK-LOAD-SHARING-ROWS: 5 row(s) of compiler/check/load and compiler/check/expr/deps.ergo (interfaces shared, not copied) are killed b (80 min)
- OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS: 6 row(s) of compiler/check/expr/typer.ergo (expression types) are killed by Ergo laws or tests of the package; (90 min)
- OFF-GO-COMPILER-EVAL-COPIES-ROWS: 8 row(s) of compiler/eval are killed by Ergo laws or tests of the package; the Go tests lose those rows (90 min)

Also in this commit: LUAU-BAR-1213-planner.md (planner M's Luau round against the psychoscript bar; section 4 is the host's half, in mods: the stale LUAU_KEPT fixture, the W12 attach and W15 held capabilities).
