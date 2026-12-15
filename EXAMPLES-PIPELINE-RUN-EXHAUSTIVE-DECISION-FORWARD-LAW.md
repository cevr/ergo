Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-PIPELINE-RUN-EXHAUSTIVE-DECISION-FORWARD-LAW (branch ember/examples-pipeline-run-exhaustive-decision-forward-law, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`examples/pipeline/run/run.ergo:254-259` matches `machines.Decision[Run, []Event]` with `case machines.Emit[Run, []Event] as e:` and a silent `case _:` that would let a non-emitting decision pass `HandleFoldsItsEvents`, and `Forward` (`run.ergo:269-295`) has no law proving that driving a `Run` with `Forward` always reaches a terminal state within `2*stages + 2` steps and thereafter fails `Closed`. After this unit: `run.ergo` matches `machines.Decision[Run, []Event]` exhaustively (`case machines.Enter[Run], machines.Stay[Run], machines.Tell[Run, []Event], machines.Ignore, machines.Reject, machines.Done[[]Event]: return false`) with zero `case _:` in `run.ergo`, and declares `law ForwardAdvancesToTerminalAndThenFailsClosed(stages int, pass bool)` beside `Forward`, killing mutant `pipeline-run-forward-queued-resubmits`.

Class: Examples upgrade, examples/pipeline: run/run.ergo:258 matches machines.Decision with rest arm case _: and lacks a law on Forward's terminal refusal

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) ForwardAdvancesToTerminalAndThenFailsClosed([^A-Za-z0-9_]|$)" -- examples/pipeline/run || { echo "missing law or test ForwardAdvancesToTerminalAndThenFailsClosed in examples/pipeline/run"; exit 1; }; } && { ! git grep -q -E '^[[:space:]]*case[[:space:]]+_:' -- examples/pipeline/run/run.ergo || { echo 'rest arm case _: remains in examples/pipeline/run/run.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx-ex.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/pipeline && ../../bin/ergo test --fresh -k "(^|[.])(ForwardAdvancesToTerminalAndThenFailsClosed)$" ./run' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*ForwardAdvancesToTerminalAndThenFailsClosed([[:space:]]|$)" "$d/log" || { echo "not ok in examples/pipeline/run: ForwardAdvancesToTerminalAndThenFailsClosed"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: examples/pipeline/run/run.ergo:258 has 'case _:' on machines.Decision and no law ForwardAdvancesToTerminalAndThenFailsClosed. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/pipeline/run/run.ergo:1-310` and `examples/pipeline/testdata/mutants.json`. 2. At `run.ergo:258`, replace `case _:` with `case machines.Enter[Run], machines.Stay[Run], machines.Tell[Run, []Event], machines.Ignore, machines.Reject, machines.Done[[]Event]: return false` (and confirm zero `case _:` remain anywhere in `run.ergo`). 3. Beside `Forward` (`run.ergo:269`), add `law ForwardAdvancesToTerminalAndThenFailsClosed(stages int, pass bool)`: starting from `Unsubmitted` with `n = 1 + ((stages%3)+3)%3`, step `Handle(s, Forward(s, pass, stages))` up to `n + 3` steps (when `pass` is true it reaches `Succeeded` in `n + 2` steps; when `pass` is false it fails stage 0, gives up, and reaches `Failed` in 4 steps), and assert one additional `Handle(s, Forward(s, pass, stages))` fails `Closed`; add mutant `pipeline-run-forward-queued-resubmits` (returning `Cancel` instead of `Start` on `case Queued:` in `Forward`) in `examples/pipeline/testdata/mutants.json`. Run `ergo fmt`.

## Read first
examples/pipeline/run/run.ergo:1-310; examples/pipeline/testdata/mutants.json.

## Ask
Decide alone. Only edit examples/pipeline/run/run.ergo and examples/pipeline/testdata/mutants.json.

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/pipeline/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/pipeline/run/run.ergo, examples/pipeline/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/pipeline && ../../bin/ergo fmt --check ./run && ../../bin/ergo lint ./run'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/pipeline && ../../bin/ergo test --fresh -j 2 ./run'`
3. `go run ./scripts/mutants -check-apply examples/pipeline/testdata/mutants.json`
4. `m=$(mktemp /tmp/swarm-stdx-exmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^pipeline-run-forward-' examples/pipeline/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^pipeline-run-forward- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
