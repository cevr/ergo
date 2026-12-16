# UI-GROUP-ARGS-NB2-INTERP-SLOTS — report

Digest: The nb2 MIR reference interpreters (plain and Perceus-RC) now model the slots handle behind std/ui GroupArgs memo and the ui trace externs, so programs calling ergo_slots_* / ergo_ui_* run in both interpreters with identical results and balanced reference counts: Put reuses freed slots LIFO, Set drops the old value under its old descriptor (cross-type included) and revives freed slots, Same is structural IEEE equality (NaN never equal, -0.0 == +0.0), At/Has fall back to the descriptor zero/false, and dropping the handle releases every held slot. Verified by the new law SlotsInterpBalancesRCAndReusesLIFO (31-check MIR program run through plain Call and CheckRC across int/string/float64) and mutant interp-slots-set-leaks-old-rc, killed fresh.

Head: e2c1f4d9b04fdd631f8e67b71212410d68783a0e (source commit 31e7475093; then chore(linked) c1631de12b, chore(nb2) cases e2c1f4d9b0). Branch ember/ui-group-args-nb2-interp-slots pushed.

Done at base: exit 1 — last line: missing compiler/nb2/interp/slots.ergo
Done at head: exit 0 — last line: (Done line silent on success) DONE:0; inner law log: ok law SlotsInterpBalancesRCAndReusesLIFO (100 cases, 2 extra case(s): digest changed) / PASS (1 tests)

Also green:
1. go build + ergo lint ./nb2/interp + ergo fmt --check ./nb2/interp — exit 0 — last line: already formatted nb2/interp/slots.ergo
2. go build + ergo test --fresh -j 2 ./nb2/interp — exit 0
3. go run ./scripts/mutants -check-apply compiler/nb2/interp — exit 0 — last line: check-apply: 0 rows do not apply
4. mutants fresh -run '^interp-slots-' — exit 0 — mutants: 1 judged: 1 killed
5. go run ./scripts/residue — exit 0, no output (run again after final commits: exit 0, no output)
Extra: go run ./scripts/linked — exit 0 (committed as its own chore commit); std/ui laws GroupArgsAgreeWithGo + GroupArgsNaNAndCrossTypeHold — exit 0, ok both (100 cases each).

Ledger row: interp-slots-set-leaks-old-rc — from tab-tab-tab dropVal(h, oldTy, c.elems[slot], name) to tab-tab-tab let _ = oldTy in slotsExternRC (compiler/nb2/interp/slots.ergo), killer compiler/nb2/interp:law:SlotsInterpBalancesRCAndReusesLIFO, fresh run: mutants: 1 judged: 1 killed.

Assumed:
- rcKindSlots = 20, not the brief 16: at this base 16 is rcKindScriptOp (handle.ergo), 17 deadline, 18 taskalarm, 19 root — the brief requires a unique kind and to go by the file when it differs.
- zeroVal(m.P.Types, desc) for the plain zero: no zeroV exists at this base.
- Arg shapes exactly as brief Method 3 (ergo_slots_new() no args; desc an explicit int argument in put/same/set/has/at): the design at tmp/orchestrate/wf10/roadmap/W1214D/UI-GROUP-ARGS/design.md is absent at this base and ergo_slots.c is not in compiler/nativert yet, so the brief Method 3 text was the spec.
- Set-revives-freed-slot and Free no-op out of range / already free follow brief Method 3 (ergo_slots.c semantics), where runtime/v1/ui_args.go Go would panic or double-free.
- Same/At with an out-of-range desc return false/zero instead of indexing the type table (unspecified; valid programs unaffected).
- compiler/ergo.cases and internal/linked rewrites committed as separate chore commits per repo rules, though outside the brief writable list.

Left:
- Nothing of the brief. Absent at base (noted, not blocking): design.md path and compiler/nativert/ergo_slots.c do not exist at base 8f98ffff61; the brief Method 3 semantics were implemented as written. Full gate / e2e not run (land runs them, per instructions); the four known base reds named in the brief were not encountered.

Prior art:
- Gleam: external foreign functions are type-checked declarations only; agreement between targets is by running the same tests on Erlang and JavaScript, with no interpreter model of the FFI in the compiler.
- ReScript: external bindings are verified against the declared signature at compile time and run as emitted JS; again no reference-interpreter model — behaviour is checked by executing the compiled output.
- Elixir: NIFs load a native library into the BEAM and run there; contracts are modelled with Dialyzer specs, and ExUnit exercises the real NIF rather than a VM-level replica.
