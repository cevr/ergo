Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# V-RIFF-EVAL-REPLAYS-STORED-CASES (branch ember/v-riff-eval-replays-stored-cases, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Self-hosted `ergo test` (`compiler/cmd/ergo/test_cmd.ergo`, `compiler/testexec/evaluate.ergo`, `compiler/eval/{cases,law_runner}.ergo`) replays a law's stored tapes from `ergo.cases` before its seeded draws (setting `StoredCaseHit: true` when a stored tape refutes the law) instead of refusing the package with `"ergo.cases holds a stored case for it, and the evaluator does not replay stored cases yet"`, held by `law StoredCaseRunsBeforeDrawnCases`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -F 'does not replay stored cases yet' -- compiler/ >/dev/null || { echo 'stored-case refusal still in compiler/'; exit 1; }; } && { git grep -F 'StoredCaseRunsBeforeDrawnCases' -- compiler/eval/ >/dev/null || { echo 'missing StoredCaseRunsBeforeDrawnCases in compiler/eval/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-eval-cases.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])StoredCaseRunsBeforeDrawnCases\$" ./eval' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?StoredCaseRunsBeforeDrawnCases([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'does not replay stored cases yet' -- compiler/cmd/ergo/test_cmd.ergo` prints line 445 (`testexec.RefusalOf(pkgPath, replayed, "ergo.cases holds a stored case for it, and the evaluator does not replay stored cases yet")`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/cmd/ergo/test_cmd.ergo:425-485 (`stored`, `firstStored`, `EvaluatePackage`), compiler/testexec/evaluate.ergo:1-160, compiler/eval/cases.ergo:1-240, compiler/eval/law_runner.ergo:220-310, and compiler/eval/verdict.ergo:40-55, 445-465 (`StoredCaseHit`). 2. In `compiler/eval/cases.ergo` and `law_runner.ergo`, accept parsed stored cases for each obligation (`(lawName, providerName, tapeWords)` from `ergo.cases`): before generating seeded draws, run each matching stored tape through the law's generator/evaluator; if a stored tape fails or defects, immediately return a refutation with `StoredCaseHit: true` (matching `verdict.ergo:452`'s formatting); if every stored tape passes, continue into the law's normal finite/100-draw loop (and if a stored entry cannot be decoded for a law whose signature changed, report a clear failure/refusal naming the stale stored case rather than silently dropping it). 3. Thread `stored` from `compiler/cmd/ergo/test_cmd.ergo:442-455` through `testexec.EvaluatePackage` and remove the `firstStored` refusal at `test_cmd.ergo:443-447`. 4. Add `law StoredCaseRunsBeforeDrawnCases` in `compiler/eval/cases.ergo` proving that a needle law (e.g. `x != 0x51f2a3b4`) passes 100 random draws without a stored case, fails immediately with `StoredCaseHit == true` when its counterexample tape is supplied, and runs all passing stored tapes before seeded draws. 5. Add mutant rows `selfhost-eval-stored-case-skipped` and `selfhost-eval-stored-case-flag-false` in `compiler/eval/testdata/mutants.json` (and update any existing `test_cmd` row anchored on the deleted refusal string, re-anchoring and running it fresh). 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
compiler/cmd/ergo/test_cmd.ergo:425-485; compiler/testexec/evaluate.ergo:1-160; compiler/eval/cases.ergo:1-240; compiler/eval/law_runner.ergo:220-310; compiler/eval/verdict.ergo:40-55, 445-465.

## From the root
Shares files with: EVAL-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS, TESTEXEC-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS (Ember batch 21: compiler/{eval,testexec}/testdata/mutants.json, merge=ergo-rows); MODFETCH-NATIVE-GET (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); WS8-STORE-LIVE-HEADS-AND-BUDGETS (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); NB12-NATIVE-STORE-AND-CLONE-OUT (compiler/cmd/ergo/testdata/mutants.json:400+ (append rows, merge=ergo-rows); compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); CACHE-EXPLAIN-COST (compiler/cmd/ergo/testdata/mutants.json:400+ (appe. Keep to your ranges; move and reformat nothing.

## Writable
compiler/eval/cases.ergo, compiler/eval/law_runner.ergo, compiler/eval/runner.ergo, compiler/eval/testdata/mutants.json, compiler/testexec/evaluate.ergo, compiler/testexec/testdata/mutants.json, compiler/cmd/ergo/test_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./eval && ../bin/ergo lint ./testexec && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./eval ./testexec ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./eval ./testexec'`
3. `go run ./scripts/mutants -check-apply compiler/eval compiler/testexec compiler/cmd/ergo`
4. `m=$(mktemp /tmp/gf-evcase-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^selfhost-eval-stored-case-' compiler/eval 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7a/NB-7b self-hosted `ergo test` parity with the Go route) and research/DAILY-RIFF/2026-12-09-riff-audit.md:51.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
