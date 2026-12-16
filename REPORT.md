# STD-TESTING-EVIDENCE-AND-SCRIPT-REPORT-HAVE-ROWS-P2 report

Digest: The nb2 law runner now fails a case that finishes true yet owes the case end. judgeInterp appends an ergo_script_unanswered probe function to the judged program, and after each held interp case (pre-SSA and SSA tiers) caseEndWhy reads that machine's unanswered report (a Script operation's held call no Release answered, or a release no call took) and, when the lowered program holds testing.TakeCaseEvidence, takes the recorded CaseEvidence, failing the case with the report or stage 0's "refuted/incomplete bounded campaign: <reason>" words. New law LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence proves it on synthetic fixture programs (held Script call, incomplete evidence, refuted evidence), and mutant nb2-laws-ignores-unanswered-script (dropping the script probe) is killed by that law alone.
Head: 3cf51593787a8582f902fd5531be1fc0cfba8f62

## Done line
- At base 2ea598a768824ecc893df39db74d64989561a18e: exit 1. Last line: `missing law or test LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence in compiler/nb2/laws` (measured: git-grep stage against the base commit; whole line in an exported base tree also exit 1, same last line).
- At head 3cf51593787a8582f902fd5531be1fc0cfba8f62: exit 0. Last lines: `ok law LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence (100 cases, 1 extra case(s): digest changed)` / `PASS (1 tests)`.

## Also green (each quoted with exit code)
1. `go build ./cmd/ergo && ergo lint ./nb2/laws && ergo fmt --check ./nb2/laws`: exit 0 (`./nb2/laws: no diagnostics`; fmt check proved all 15 files formatted).
2. `go build ./cmd/ergo && ergo test --fresh -j 2 ./nb2/laws`: exit 1 — 5 of 79 fail, all 5 same at the base on this Mac (measured both runs, identical assert lines): GenericTopLevelLawsLowerAndRun, NativeRouteExecutesAndCatchesFalse, NativeCaseUnlinksBinary, NativeRouteRunsMemberLawOverSelf, NativeRouteChecksSometimesSites. All five exercise the Linux ELF64 native route (RunNative/PrebuiltLinuxAmd64), which cannot run on this macOS host; four call RunNative directly and never touch judgeInterp. The other 74 pass, including the new law.
3. `go run ./scripts/mutants -check-apply compiler/nb2/laws`: exit 0 (`check-apply: 0 rows do not apply`).
4. Fresh mutant run `^nb2-laws-ignores-unanswered-`: exit 0 (`mutants: 1 judged: 1 killed`; `nb2-laws-ignores-unanswered-script: killed ... by compiler/nb2/laws:law:LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence fail (138 s, 1 run, 0 stopped, 1 covering)`).
5. `go run ./scripts/residue` (after the last commit at head): exit 0, no output.

## Ledger row
- Name: nb2-laws-ignores-unanswered-script
- File/decl: compiler/nb2/laws/laws.ergo, caseEndWhy
- From: `\tlet held = scriptUnanswered(m, steps)\n\tif held != "" {\n\t\treturn held\n\t}\n`
- To: `` (empty)
- Rule: The law runner fails a case that finishes true with a Script operation's unanswered report (a held call no Release answered or a release no call took) before reading recorded CaseEvidence; dropping the script probe from caseEndWhy lets LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence's held inner law hold.
- Killer: compiler/nb2/laws:law:LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence
- Fresh run: exit 0, `mutants: 1 judged: 1 killed` (138 s, 1 covering run), quoted under Also-green 4.

## Assumed
- Evidence is read through testing.TakeCaseEvidence when the lowered program holds it (found by func name in the machine's program; skipped when absent). Fixture evidence laws take once before recording so the function is lowered (dropUncalled otherwise removes it).
- The script ledger needs no explicit reset on the judging path: the runner stops at the first owed case, and a clean case's cells report empty. Shrink trials share the machine and its cells, so a held cell from the failing case can make a trial read as still-failing (verdict unaffected; shrunk input may be the smallest candidate).
- compiler/ergo.cases lines written by the green runs are committed (151e54b0ad); red-run churn was not present (tree clean after AG2).

## Left
- compiler/nb2/laws/asserts.ergo (test-case runner runOneAssert) has no case-end probe — outside this unit's writable paths; test cases get this check only if asserts.ergo grows the same probe.
- Native and RC-native tiers never read a leftover themselves: judgeNative runs only when interp holds, so the interp probe gates them. A native-only leftover (interp clean, binary dirty) is not detected.
- Evidence check is skipped when TakeCaseEvidence is not reachable in the lowered program (fromcheck dropUncalled); forcing its inclusion generally is a fromcheck/laws change beyond this unit.
- `go run ./scripts/linked` on this Mac rewrote internal/linked/compiler/compiler.go, generated.sum and obs/obs.go with ~28k lines of churn (including asset re-embedding order) beyond this unit's writable paths; restored unchanged. Root: run linked on Linux at land if a regen is wanted — the Done line passes without it (ergo test compiles the runner from source), and scripts/linked's own doc says Ergo-only edits need none.
- The 5 AG2 failures above are same-at-the-base on macOS (Linux ELF native route); the Linux land run is expected to clear them.

## Prior art
- Gleam (gleeunit): test doubles are plain functions and there is no held-call ledger; an unwanted leftover surfaces only if an assertion reads it — nothing verifies mock expectations at test end.
- ReScript (rescript-test): failures are assertion throws; there is no runner-side owed-work check and no structured case-evidence verdict.
- Elixir (ExUnit + Mox): Mox verifies expectations on test exit (verify!/on_exit) and fails the test with the unmet-expectation list, resetting per test — the closest analog; Ergo's stage-0 $Try and this unit's caseEndWhy mirror that verify-at-case-end shape.

## Commits on ember/std-testing-evidence-and-script-report-have-rows-p2
- 28c87fc5a0 wip(nb2/laws): probe case-end script report and evidence in judgeInterp
- eedd230717 fix(nb2/laws): call programFuncIndex by its name in the case-end probes
- 2d35109447 fix(nb2/laws): read the evidence reason from the union payload record
- 151e54b0ad test(nb2/laws): record the green cases of LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence
- 3cf5159378 style(nb2/laws): ergo fmt laws.ergo
