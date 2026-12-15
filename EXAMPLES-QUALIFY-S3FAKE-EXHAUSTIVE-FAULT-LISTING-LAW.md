Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-QUALIFY-S3FAKE-EXHAUSTIVE-FAULT-LISTING-LAW (branch ember/examples-qualify-s3fake-exhaustive-fault-listing-law, base 47f19a6ecba7dcfbff2eaa818f5191103ff6dc3d = origin main 544, landed 2026-12-15T01:05Z)

## Why
`examples/qualify/s3fake/s3fake.ergo:24` defines the closed 5-variant union `type Fault = Faithful{} | IgnoresIfMatch{} | ListsStale{} | DropsAckedWrite{} | FirstPageOnly{}`, yet `list` (`s3fake.ergo:118-130`) uses a wildcard `case _:` arm where only `ListsStale` is reachable, and `s3fake.ergo` has no law holding `list`'s `ListsStale`, `FirstPageOnly`, and `Faithful` behavior. After this unit: `s3fake.ergo` replaces `case _:` with exhaustive `Fault` variants (`case ListsStale:` and `case Faithful, IgnoresIfMatch, DropsAckedWrite:`), and declares `law ListingFaultsLagOrTruncateAsSpecified(extra uint8)` beside `list`, killing mutant `qualify-s3fake-lists-stale-returns-fresh-keys-first-time`.

Class: Examples upgrade, examples/qualify: s3fake/s3fake.ergo:121 matches closed union Fault with rest arm case _: and lacks a listing-fault law

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) ListingFaultsLagOrTruncateAsSpecified([^A-Za-z0-9_]|$)" -- examples/qualify/s3fake || { echo "missing law or test ListingFaultsLagOrTruncateAsSpecified in examples/qualify/s3fake"; exit 1; }; } && { ! git grep -q -E '^[[:space:]]*case[[:space:]]+_:' -- examples/qualify/s3fake/s3fake.ergo || { echo 'rest arm case _: remains in examples/qualify/s3fake/s3fake.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx-ex.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/qualify && ../../bin/ergo test --fresh -k "(^|[.])(ListingFaultsLagOrTruncateAsSpecified)$" ./s3fake' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*ListingFaultsLagOrTruncateAsSpecified([[:space:]]|$)" "$d/log" || { echo "not ok in examples/qualify/s3fake: ListingFaultsLagOrTruncateAsSpecified"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at the trial tip 84c07273c1 (what main 544 landed, before its regenerate commit) up to its first build step: exit 1, last line "missing law or test ListingFaultsLagOrTruncateAsSpecified in examples/qualify/s3fake". The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: examples/qualify/s3fake/s3fake.ergo:121 has 'case _:' on Fault and no law ListingFaultsLagOrTruncateAsSpecified. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/qualify/s3fake/s3fake.ergo:1-144` and `examples/qualify/testdata/mutants.json`. 2. In `list` (`s3fake.ergo:118-130`), replace `case _:` with explicit `case ListsStale:` (performing the `seen` lag filter and update) and `case Faithful, IgnoresIfMatch, DropsAckedWrite: out` so every `Fault` match in `s3fake.ergo` is exhaustive with zero `case _:`. 3. Beside `list`, add `law ListingFaultsLagOrTruncateAsSpecified(extra uint8)`: put `n = int(extra%3) + 2` objects into three `New(..., 1)` services (`Faithful`, `FirstPageOnly`, `ListsStale`) via `Handler` under `with context { http.Streaming: http.NewRecorder() }`, verifying `Faithful` returns `IsTruncated == Some(true)`, `FirstPageOnly` clears `IsTruncated` to `Some(false)` and `NextContinuationToken` to `None`, and `ListsStale` omits unseen keys on the first listing and includes them on the second listing; add mutant `qualify-s3fake-lists-stale-returns-fresh-keys-first-time` (`seen.Get(textOf(o.Key)) == option.None` or updating `seen` before filtering `kept`) in `examples/qualify/testdata/mutants.json`. Run `ergo fmt`.

## Read first
examples/qualify/s3fake/s3fake.ergo:1-144; examples/qualify/testdata/mutants.json.

## Ask
Decide alone: unexported PUT/LIST request helper in s3fake.ergo for the law. Do not create a separate laws file (S115: law lives beside list).

## From the root
Known reds at this base (main 544), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three red lines of the table of main 543, read 01:19Z 12-15; the table of 544 is running). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/qualify/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX at 3d0647f4ae and screened at 84c07273c1: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/qualify/s3fake/s3fake.ergo, examples/qualify/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/qualify && ../../bin/ergo fmt --check ./s3fake && ../../bin/ergo lint ./s3fake'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/qualify && ../../bin/ergo test --fresh -j 2 ./s3fake'`
3. `go run ./scripts/mutants -check-apply examples/qualify/testdata/mutants.json`
4. `m=$(mktemp /tmp/swarm-stdx-exmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^qualify-s3fake-lists-stale-' examples/qualify/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^qualify-s3fake-lists-stale- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
