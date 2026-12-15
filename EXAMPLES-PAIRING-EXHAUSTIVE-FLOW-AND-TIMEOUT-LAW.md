Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-PAIRING-EXHAUSTIVE-FLOW-AND-TIMEOUT-LAW (branch ember/examples-pairing-exhaustive-flow-and-timeout-law, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`examples/pairing/pair/flow.ergo:76-82` defines the closed 6-variant union `Flow` (`Options | EnteringSerial | SendingCode | EnteringCode | Verifying | Failed`), yet `SettleSkipsOnlyNoChoice` (`flow.ergo:296`) and `sample` (`flow.ergo:264`) use `case _:`, and `examples/pairing` has no mutant ledger or law proving that `Failed`'s 30s timeout transitions back to `Start(on)` (settled to `EnteringSerial` when `Serial && !Tag`, else `Options`). After this unit: `pair/flow.ergo` eliminates all `case _:` arms (matching `Flow` exhaustively at `:296`), declares `law FailedTimeoutReturnsToSettledStart(n int, why string)` beside `Settle`/`Waits`, and `examples/pairing/testdata/mutants.json` (new) kills mutant `pairing-flow-failed-timeout-skips-settle`.

Class: Examples upgrade, examples/pairing: pair/flow.ergo:264,296 and screen/screen.ergo:223,237,257 match Flow and machines.Decision with rest arms case _:

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) FailedTimeoutReturnsToSettledStart([^A-Za-z0-9_]|$)" -- examples/pairing/pair || { echo "missing law or test FailedTimeoutReturnsToSettledStart in examples/pairing/pair"; exit 1; }; } && { ! git grep -q -E '^[[:space:]]*case[[:space:]]+_:' -- examples/pairing/pair/flow.ergo || { echo 'rest arm case _: remains in examples/pairing/pair/flow.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx-ex.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/pairing && ../../bin/ergo test --fresh -k "(^|[.])(FailedTimeoutReturnsToSettledStart)$" ./pair' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*FailedTimeoutReturnsToSettledStart([[:space:]]|$)" "$d/log" || { echo "not ok in examples/pairing/pair: FailedTimeoutReturnsToSettledStart"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: examples/pairing/pair/flow.ergo:264,296 has 'case _:' and no law FailedTimeoutReturnsToSettledStart; examples/pairing/testdata/mutants.json does not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/pairing/pair/flow.ergo` whole. 2. In `SettleSkipsOnlyNoChoice` (`flow.ergo:296`), replace `case _:` with `case SendingCode, EnteringCode, Verifying, Failed: false`, and rewrite `sample` (`flow.ergo:249-266`) or any remaining integer dispatch without `case _:` so `pair/flow.ergo` has zero `case _:`. 3. Inspect `timer(s Flow)` and `Step(s Flow, sig Signal)` in `pair/flow.ergo`: beside them, add `law FailedTimeoutReturnsToSettledStart(n int, why string)` verifying that for `on = methodsOf(n)` and `f = Failed{On: on, Why: why}`, `timer(f)` arms a 30s timeout whose signal stepped through `Step(f, t.Signal)` enters `Start(on)` (which equals `EnteringSerial` when `on.Serial && !on.Tag` and `Options{On: on}` otherwise), while non-`Failed` states arm no timer (`option.None`); create `examples/pairing/testdata/mutants.json` with mutant `pairing-flow-failed-timeout-skips-settle` (entering `Options{On: x.On}` unsettled instead of `into(Options{On: x.On})` on `Failed`'s timeout step). Run `ergo fmt`.

## Read first
examples/pairing/pair/flow.ergo; examples/qualify/testdata/mutants.json:1-20.

## Ask
Decide alone. Keep the law in pair/flow.ergo beside timer/Settle (S115).

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/pairing/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/pairing/pair/flow.ergo, examples/pairing/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/pairing && ../../bin/ergo fmt --check ./pair && ../../bin/ergo lint ./pair'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/pairing && ../../bin/ergo test --fresh -j 2 ./pair'`
3. `go run ./scripts/mutants -check-apply examples/pairing/testdata/mutants.json`
4. `m=$(mktemp /tmp/swarm-stdx-exmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^pairing-flow-failed-' examples/pairing/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^pairing-flow-failed- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
