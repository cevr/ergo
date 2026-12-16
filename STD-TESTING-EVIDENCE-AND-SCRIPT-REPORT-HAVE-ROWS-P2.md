Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-TESTING-EVIDENCE-AND-SCRIPT-REPORT-HAVE-ROWS-P2 (branch ember/std-testing-evidence-and-script-report-have-rows-p2, base 2ea598a768824ecc893df39db74d64989561a18e = origin wf10-keep/trial at 01:59Z 12-16)

## Why
After -P1 (`TakeCaseEvidence`) and `NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P3` (`ergo_script_unanswered` in `interp` and `fromcheck`), `compiler/nb2/laws/laws.ergo` checks at the end of each law/test case whether `Script` left any unanswered held call or unconsumed release (failing the case with the unanswered report, and resetting for the next case) and reads any recorded `CaseEvidence` (refuting/failing incomplete campaigns as stage 0 does). Held by `law LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence(which uint8)` in `compiler/nb2/laws/laws.ergo` and mutant `nb2-laws-ignores-unanswered-script`.

Class: R3 std rows, compiler/nb2/laws (2 of 2): native law runner checks unanswered Script calls and case evidence after each case

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence([^A-Za-z0-9_]|$)" -- compiler/nb2/laws || { echo "missing law or test LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence in compiler/nb2/laws"; exit 1; }; } && d=$(mktemp -d /tmp/w1214f-evp2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence)$" ./nb2/laws' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/nb2/laws: LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: git grep 'LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence\|TakeCaseEvidence\|ergo_script_unanswered' -- compiler/nb2/laws finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/laws/laws.ergo:360-560 (the case harness and `interp`/native case execution loop), std/testing/evidencenative.ergo (from -P1), and compiler/nb2/interp/handle.ergo (from NB2-DERIVED-SCRIPT-P2). 2. In `compiler/nb2/laws/laws.ergo`, after each case finishes without defect/false, inspect the `scriptop` unanswered report and `TakeCaseEvidence()` (when `testing` is loaded in the program), failing the case when an unanswered hold/release or refuted/incomplete evidence was recorded and resetting state between cases. 3. Add `law LawRunnerFailsOnUnansweredScriptAndIncompleteEvidence(which uint8)` in `compiler/nb2/laws/laws.ergo` and mutant `nb2-laws-ignores-unanswered-script` in `compiler/nb2/laws/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/nb2/laws/laws.ergo:360-560; std/testing/evidencenative.ergo (after -P1); runtime/v1/script.go:316-329.

## Ask
Decide alone: helper names in laws.ergo.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/laws/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. Its parent row NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P3 was found green at the base tonight (the law DerivedScriptProviderHoldsAndReleases was added earlier by ea0c508730 and f73d3812da): check the same way first, the Done at your base. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/laws/laws.ergo, compiler/nb2/laws/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/laws'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/laws'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/laws`
4. `m=$(mktemp /tmp/w1214f-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nb2-laws-ignores-unanswered-' compiler/nb2/laws > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^nb2-laws-ignores-unanswered- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts); row written by W1214F/units-roadmap.json

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
