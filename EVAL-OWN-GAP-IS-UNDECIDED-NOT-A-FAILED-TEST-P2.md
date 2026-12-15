Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST-P2 (branch ember/eval-own-gap-is-undecided-not-a-failed-test-p2, base 6f464778cdaefbb405fe3eb067b8f09500b2509b = origin wf10-keep/trial at 16:55Z 12-15 (an ancestor of the branch tip; git fetch origin wf10-keep/trial))

## Why
`compiler/testexec/evaluate.ergo:171` currently sets `why` (routing an obligation to `undecided`) only when `lv.Status != eval.StatusDefect || eval.DefectStopsRun(lv)`, so a test or law that hits `eval.OwnGap(lv)` (a context-bound provider operation call or an extern with no evaluator native) is printed as a user `FAIL` instead of returning `Undecided`. After this part: `EvaluatePackage` (`evaluate.ergo:171`) includes `|| eval.OwnGap(lv)` in the `why` condition, `law AnEvaluatorGapIsUndecided(which uint8)` over `evaluateSource` (`evaluate.ergo:265`) proves that both evaluator-gap forms return `Undecided` naming the obligation and defect reason while a user out-of-range body defect stays a reported `FAIL` verdict (exit 2), and mutant `testexec-own-gap-is-a-fail` dies.

Class: R3 ergo test, testexec: EvaluatePackage turns `eval.OwnGap(lv)` verdicts into Undecided instead of FAIL

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) AnEvaluatorGapIsUndecided([^A-Za-z0-9_]|$)" -- compiler/testexec || { echo "missing law or test AnEvaluatorGapIsUndecided in compiler/testexec"; exit 1; }; } && d=$(mktemp -d /tmp/w1214f-evalgap2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(AnEvaluatorGapIsUndecided|BodyDefectIsolatesAndReportsSite)$" ./testexec' > "$d/log" 2>&1; rc=0; for n in AnEvaluatorGapIsUndecided BodyDefectIsolatesAndReportsSite; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$n([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/testexec: $n"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: compiler/testexec/evaluate.ergo:171 checks only `(lv.Status != eval.StatusDefect || eval.DefectStopsRun(lv))`; git grep 'AnEvaluatorGapIsUndecided' -- compiler/testexec finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/testexec/evaluate.ergo:155-245 and :265-330 (`evaluateSource`, `BodyDefectIsolatesAndReportsSite`). 2. At `evaluate.ergo:171`, change `(lv.Status != eval.StatusDefect || eval.DefectStopsRun(lv))` to `(lv.Status != eval.StatusDefect || eval.DefectStopsRun(lv) || eval.OwnGap(lv))`. 3. Add `law AnEvaluatorGapIsUndecided(which uint8)` in `evaluate.ergo`: for `which % 3 == 0` build a source with an operation type `type Ask { Answer() int }`, a provider `type Fixed {} implements Ask` (`func Answer(_ Fixed) int { 7 }`), and `test CallsOp { with context { Ask: Fixed{} } { assert Ask.Answer() == 7 } }` and assert `evaluateSource` fails `Undecided` naming `CallsOp` and `eval.NonFuncCallDefectReason()`; for `which % 3 == 1` build a source declaring `extern go example.com/p.Ext func ext() int` and `test CallsExt { assert ext() == 0 }` and assert `evaluateSource` fails `Undecided` naming `CallsExt` and `eval.NoNativeExternDefectPrefix()`; for `which % 3 == 2` build a source indexing `[]int{}[1]` in `test BadIndex` and assert `evaluateSource` succeeds with `a.Exit == 2` and `FAIL BadIndex: defect:`. 4. Add mutant `testexec-own-gap-is-a-fail` (removing `|| eval.OwnGap(lv)`) in `compiler/testexec/testdata/mutants.json`, killed by `compiler/testexec:law:AnEvaluatorGapIsUndecided`. Run `ergo fmt`.

## Read first
compiler/testexec/evaluate.ergo:145-330; compiler/eval/verdict.ergo:65-115 (after -P1).

## Ask
Decide alone: fixture type and test names inside AnEvaluatorGapIsUndecided.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/testexec/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (a rule of today: two files of std/exec each declared Read and 64 bare calls became S108). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/testexec/evaluate.ergo, compiler/testexec/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./testexec && ../bin/ergo fmt --check ./testexec'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./testexec'`
3. `go run ./scripts/mutants -check-apply compiler/testexec`
4. `m=$(mktemp /tmp/w1214f-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^testexec-own-gap-' compiler/testexec > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^testexec-own-gap- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
