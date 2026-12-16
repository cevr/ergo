# NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P3 — already green at the base

Digest: No code change. The Done line exits 0 at base 473b5373179ee454d391d348b44fdd7e3ff809ec because its work landed before this unit was dispatched: ea0c508730dd823f8c0dc322bd0d3f021992aeda ("feat(nb2): lower Script[S] derived provider and model scriptop handles") and f73d3812da9e64eac9af21552dd5cda823503846 ("feat(nb2/interp): route ergo_script_* externs and park held scriptop fibers"). Per the brief ("If it is already green at the base, stop and say so") and the orchestrator's ruling (option A), the unit stops here; the leftover Method items are new scope for Ergo-root follow-up rows (see Left).

Head: 473b5373179ee454d391d348b44fdd7e3ff809ec (unchanged; no commit on ember/nb2-derived-script-provider-and-op-handle-lower-p3)

## Done at base and at head
Same commit (base == head, zero change), so one run serves both:
- Command: the brief's Done line (scratch path substituted for /tmp; run through slot.sh, bin/ergo built first via slot.sh).
- Exit code: 0
- Last lines: "ok law DerivedScriptProviderHoldsAndReleases (proved: all 2 cases)" / "PASS (1 tests)"

## What the base already has (the P1/P2 landing)
- compiler/nb2/fromcheck/handles.ergo: handleKinds includes "scriptop" (line 39) with a scriptop branch (line 69): 2-type-parameter handle, Elem=A, Value=F.
- compiler/nb2/fromcheck/caps.ergo: derivedPlan.scriptOp; derivedPlanAt's scriptop branch (~line 2020: newOp/NewOp of two parameters); derivedFuncLit calls newOp[A,F](script, op) per field; derivedCall (scriptOp branch) packs args (none/single/tuple), calls ergo_script_call, defects "<Script>: <Op> has no answer" unless the operation is void with an empty failset, and OCallClo-invokes the returned closure.
- law DerivedScriptProviderHoldsAndReleases(neg bool) (caps.ergo:2593), interp only: answered path (incl. void Put recorded with no answer set), early-Release FIFO, concurrent Hold/WaitCall/Release with Held/Unanswered reports, and unset Get -> RDefect.
- compiler/nb2/interp: ScriptOpsRecordHoldReleaseRC(a int, b int) covers scriptExternRC at the extern level (not a fromcheck-lowered program through rc.Insert + interp.CheckRC).
- Ledger: only fromcheck-derived-script-release-drops-oldest exists for this area.

## Also green
Not run: zero-change already-green stop (orchestrator ruling A). The five also-green lines guard a changed head; there is none. The Done line above is the only check run (exit 0).

## Ledger row and fresh mutant run
None (no change, no new row). Existing row fromcheck-derived-script-release-drops-oldest is P1's, untouched.

## Assumed
- Orchestrator answer A governs: brief's stop rule settles it; leftover Method items are new scope, not this unit.
- Checked per orchestrator note: AGENTS.md (Tests section), principles list (36 principles), workspace git state (clean at base HEAD).

## Left (exact; follow-ups for the Ergo root, new scope)
1. Mutants fromcheck-derived-script-unanswered-not-checked and fromcheck-derived-script-unset-unit-defects are absent from compiler/nb2/fromcheck/testdata/mutants.json; add them (appended at the end of the array) with a fresh mutant run.
2. Law signature: brief Method names law DerivedScriptProviderHoldsAndReleases(x int, k string); at base it is (neg bool), interp-only (2 bool cases: negated derived a/b values, not x/k coverage).
3. CheckRC coverage: no fromcheck-lowered Script program runs through rc.Insert + interp.CheckRC. fromcheck cannot import compiler/nb2/rc (rc files import fromcheck — cycle), so this needs a design move (e.g. the CheckRC law lives in rc/emit, or an rc.Insert seam), not an in-place edit.
4. Brief's "supplying the scriptop extern rows inline in the test Rows(...) string so std/native.externs is untouched until -P5" is already satisfied at base (derivedScriptRows in caps.ergo); nothing left there.

## Prior art
- Gleam: compiles typed AST to Erlang/JS with exhaustiveness and type checking at compile time; stub/mock providers would be generated specializations of the typed lowering, not runtime-derived — the same compile-time derivation shape as derivedPlanAt.
- ReScript: typed extern bindings to host (JS) functions declared up front; a derived provider lowers to a record of closures built once, mirroring newOp per operation field.
- Elixir: Mox/ExUnit derive mocks from behaviours (callback specs) at runtime, generating a module whose functions record calls and dispatch to expectations — the runtime counterpart of Script's Op.Call/Answer record-and-answer mechanism, here instead derived statically per operation type.
