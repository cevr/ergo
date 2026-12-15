Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-RUNTIME-FAULTS-SCRIPT-PLAY-CRASH-MATCH-IS-EXHAUSTIVE (branch ember/examples-runtime-faults-script-play-crash-match-is-exhaustive, base f38eab57ee96c47cbc69001e621e896e04b76dc9 = origin wf10-keep/trial at 18:52Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
EXAMPLES exhaustive-match row: examples/runtime-faults/script/script.ergo:152-162 (func playCrash) matches l.Cmd with the arms Reports, Crashed, Warnings and sends every other command to common(&h, l) through the rest arm case _: at :161. A variant added later falls silently into the rest arm. After this unit: In playCrash, replace "case _:" by one arm that names every remaining variant of the command union (read the type of Line.Cmd in this package), so the checker names a new variant at this match. No behaviour changes, so no law and no mutant are added.

Class: 4

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! awk '/^func playCrash[(\[]/,/^}/' examples/runtime-faults/script/script.ergo | grep -q -E '^[[:space:]]*case[[:space:]]+_:' || { echo 'rest arm case _: remains in playCrash (examples/runtime-faults/script/script.ergo)'; exit 1; }; } && d=$(mktemp -d /tmp/w1215s.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/runtime-faults && ../../bin/ergo test --fresh ./script' > "$d/log" 2>&1; rc=$?; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; [ $rc -eq 0 ] || echo 'examples/runtime-faults ./script does not pass with the exhaustive match'; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner W1215S ran nothing). READ at acbd03ccce67e069ebd9318b3a1d85e031322050: examples/runtime-faults/script/script.ergo:143-165 has the rest arm case _: inside playCrash. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read examples/runtime-faults/script/script.ergo around 143-165 and the declaration of the matched union (git grep -n "^type " -- examples/runtime-faults/script and the package it is imported from). 2. In playCrash, replace "case _:" by one arm that names every remaining variant of the command union (read the type of Line.Cmd in this package); keep each arm's result exactly as the rest arm gave it. Touch no other match of the file. 3. If scripts/mutants -check-apply names a row of examples/runtime-faults/testdata/mutants.json whose from text you changed, re-anchor that row only (same rule, new from/to). 4. Run ../../bin/ergo fmt on the package. If the union is not closed (the checker refuses the match without a rest arm), stop and hand back the checker's line.

## Read first
examples/runtime-faults/script/script.ergo:143-165

## Ask
Decide alone: whether the remaining variants share one arm or several. Change no result.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/runtime-faults/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/runtime-faults/script/script.ergo, examples/runtime-faults/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/runtime-faults && ../../bin/ergo fmt --check ./script && ../../bin/ergo lint ./script'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/runtime-faults && ../../bin/ergo test -j 4 ./...'`
3. `go run ./scripts/mutants -check-apply examples/runtime-faults/testdata/mutants.json`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1215S brief (owner, 2026-12-15: "i want to be swarm, and i want at least 20 to 30 sub-agents happening at once."); AGENTS.md Tests (name the mutant each new law catches; a law lives beside its declaration; no fixed waits, no wall-clock bounds, no pinned counts); rules.md 2026-12-15T12:02Z (a unit that writes examples/<e>/ runs that example's tests) and 17:12Z (method form)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
