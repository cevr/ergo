implementor NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE-P2 r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nb2-interp-models-queue-ended-deadline-and-virtual-timeline-p2/REPORT.md
Digest: the nb2 interpreters (plain and counted) now route a compiled program's ergo_qended, ergo_vtimeline_new, ergo_deadline_* and ergo_machine_firing_* calls to their models (they fell to the runtime fallback before), model the firing mark as one word on Machine and rcHeap (as ergo_timeline.c:168-172), and hostValueRC delegates unknown host ops to hostExtraValueRC; new law DeadlineAndVirtualTimelineMatchPlainAndRC proves plain and counted runs agree with 0 live cells.
Head: 0a9d815d5461417b214578d4f0a22546f21026c1
Checks: Done line (exit 0); Also-green 1 lint+fmt (exit 0); 2 ergo test --fresh -j 2 ./nb2/interp (exit 0, PASS 32 tests); 3 mutants -check-apply (exit 0, "check-apply: 0 rows do not apply"); 4 mutants fresh run (exit 0, "mutants: 2 judged: 2 killed"); 5 go run ./scripts/residue (exit 0, no output)
Left: none

## Done
- Base 416ffa4366: exit 1, last line "missing law or test DeadlineAndVirtualTimelineMatchPlainAndRC in compiler/nb2/interp".
- Head 0a9d815d5461417b214578d4f0a22546f21026c1: exit 0, no output (the law reports "ok law DeadlineAndVirtualTimelineMatchPlainAndRC (100 cases)").

## Commits
- 973814da28 feat(nb2/interp): route qended, vtimeline, deadline and firing externs; hostExtraValueRC in hostValueRC
- 0a9d815d54 chore(linked): regenerate after nb2/interp deadline and vtimeline routing (go run ./scripts/linked; its obs.go diff also carries drift already in the base, e.g. nb2/fromcheck/barelaws.ergo decl lines)

## Ledger row (added at the END of compiler/nb2/interp/testdata/mutants.json)
interp-deadline-vtimeline-qended: compiler/nb2/interp/interp.ergo decl external, from `if strings.HasPrefix(name, "ergo_queue_") || name == "ergo_qended" {` to `if strings.HasPrefix(name, "ergo_queue_") {`; killer compiler/nb2/interp:law:DeadlineAndVirtualTimelineMatchPlainAndRC. Fresh run: "killed interp-deadline-vtimeline-qended compiler/nb2/interp/interp.ergo:912 by ...law:DeadlineAndVirtualTimelineMatchPlainAndRC (fail)"; "mutants: 2 judged: 2 killed"; killed only by that law (fire-on-advance killed only by DeadlineAndVirtualTimelineCellsAgree).

## Where the files differed from the brief
- dropCell (seq.ergo, now ~598): the rcKindAlarms || rcKindDeadline arm already existed at the base (from NB2-INTERP-RC-RELEASES-ALARMS-AND-DEADLINE-CELL-PAYLOADS), so it was left as is.
- Line numbers moved: external is at interp.ergo:890 as the brief says; externalRC at seq.ergo:1236; hostValueRC at seq.ergo:3150.

## Assumed
- The firing helpers are new functions firingExtern (interp.ergo) and firingExternRC (seq.ergo); unknown firing names are a defect, like the other model families.
- The law's MIR program makes 14 observations (the brief listed the externs but no count). Its plain run must give 14, and CheckRC must give the same value with 0 leaks. Handle slots use mir.Handle types so the counted run drops them.
- I committed what scripts/linked regenerated, as the repository rules say.

## Prior art
- Gleam: externals are declared per target (@external(erlang|javascript)), and each backend's runtime module gives the matching implementation. Parity rests on shared tests run on both targets.
- ReScript: externals bind straight to JS, so there is no interpreter to keep in agreement. Semantics come from the JS runtime, and tests check the generated output.
- Elixir: NIFs and BIFs are routed by module and function name in the BEAM. Erlang's own term interpreter and the JIT stay in agreement through one shared test suite, much as here plain and RC interpreters are checked against each other.
