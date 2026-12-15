Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-DOWNLOADS-FETCH-EXHAUSTIVE-DECISION-AND-END-LAW (branch ember/examples-downloads-fetch-exhaustive-decision-and-end-law, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`examples/downloads/fetch/file.ergo:103,145,199,237,243,253` and `examples/downloads/fetch/manager.ergo:140` match the closed unions `End` (`Saved | Failed | Cancelled`) and `machines.Decision` with `case _:` rest arms, and `examples/downloads` has no mutant ledger or law holding `Queued`'s transition rules before `Begin`. After this unit: every match on `End` and `machines.Decision` in `file.ergo` and `manager.ergo` names all variants exhaustively (and `signal(m)` at `file.ergo:156` uses `if/else` or bounded arms so zero `case _:` remain in `examples/downloads/fetch/file.ergo` and `manager.ergo`), `file.ergo` declares `law QueuedIgnoresWorkSignalsUntilBegin(bytes int, last bool)` beside `Step`, and `examples/downloads/testdata/mutants.json` (new) kills mutant `downloads-fetch-queued-accepts-chunk-before-begin`.

Class: Examples upgrade, examples/downloads: fetch/file.ergo and fetch/manager.ergo match closed End and machines.Decision unions with 7 rest arms case _:

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) QueuedIgnoresWorkSignalsUntilBegin([^A-Za-z0-9_]|$)" -- examples/downloads/fetch || { echo "missing law or test QueuedIgnoresWorkSignalsUntilBegin in examples/downloads/fetch"; exit 1; }; } && { ! git grep -q -E '^[[:space:]]*case[[:space:]]+_:' -- examples/downloads/fetch/file.ergo || { echo 'rest arm case _: remains in examples/downloads/fetch/file.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx-ex.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/downloads && ../../bin/ergo test --fresh -k "(^|[.])(QueuedIgnoresWorkSignalsUntilBegin)$" ./fetch' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*QueuedIgnoresWorkSignalsUntilBegin([[:space:]]|$)" "$d/log" || { echo "not ok in examples/downloads/fetch: QueuedIgnoresWorkSignalsUntilBegin"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: examples/downloads/fetch/file.ergo:103,145,199,237,243,253 and manager.ergo:140 use 'case _:' on End and machines.Decision; examples/downloads/testdata/mutants.json does not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/downloads/fetch/file.ergo` whole and `examples/downloads/fetch/manager.ergo` whole. 2. Replace every `case _:` on `End` (`case Saved, Cancelled:`) and `machines.Decision[File, End]` / `machines.Decision[Manager, Report]` (`case machines.Enter[...], machines.Stay[...], machines.Emit[...], machines.Tell[...], machines.Ignore, machines.Reject, machines.Done[...]:`) in `file.ergo` and `manager.ergo`, and rewrite `signal(m int)` (`file.ergo:155-170`) with `if k == 0 ... else ...` so neither `file.ergo` nor `manager.ergo` contains any `case _:`. 3. Beside `Step` in `file.ergo`, add `law QueuedIgnoresWorkSignalsUntilBegin(bytes int, last bool)` asserting that on `q = Queued{Url: "a.txt"}`, `Step(q, Got{Chunk: Chunk{Bytes: pick(bytes, 500) + 1, Last: last}}) == machines.Ignore`, `Step(q, TimedOut{Url: "a.txt"}) == machines.Ignore`, `Step(q, Retry) == machines.Ignore`, and `Step(q, Begin) == machines.Enter[File]{Next: Fetching{Url: "a.txt", Got: 0, Try: 0}}`; create `examples/downloads/testdata/mutants.json` with mutant `downloads-fetch-queued-accepts-chunk-before-begin` (transitioning `Queued` on `Begin` with `Try: 1` instead of `Try: 0`) killed by `examples/downloads/fetch:law:QueuedIgnoresWorkSignalsUntilBegin`. Run `ergo fmt`.

## Read first
examples/downloads/fetch/file.ergo; examples/downloads/fetch/manager.ergo; examples/qualify/testdata/mutants.json:1-20.

## Ask
Decide alone. Keep the law beside Step in file.ergo (S115).

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/downloads/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/downloads/fetch/file.ergo, examples/downloads/fetch/manager.ergo, examples/downloads/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/downloads && ../../bin/ergo fmt --check ./fetch && ../../bin/ergo lint ./fetch'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/downloads && ../../bin/ergo test --fresh -j 2 ./fetch'`
3. `go run ./scripts/mutants -check-apply examples/downloads/testdata/mutants.json`
4. `m=$(mktemp /tmp/swarm-stdx-exmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^downloads-fetch-queued-' examples/downloads/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^downloads-fetch-queued- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D/SWARM-STDX brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
