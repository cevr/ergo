Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# DOWNSTREAM-CHECK-RUNS-WITHOUT-GO-P2 (branch ember/downstream-check-runs-without-go-p2, base 932d26d131ffffa568bfac5583c5987593896644 = origin wf10-keep/trial at 15:48Z 12-15 (main 554 and the accepted heads; git fetch origin wf10-keep/trial))

## Why
scripts/downstream/fetch.go:18-115 and scripts/downstream/main.go:41-245 run `downstream` (`fetch` and pin check legs `check ./...`, `test ./...` with `expected-skips`, `build ./cmd/<bin>`, and `test ./cmd/<bin> --cases cmd/<bin>/cases` using `-ergo`). After the unit: `compiler/downstream/run.ergo` exports `Leg`, `BuildLegs`, `SkipProblems`, `FetchPins`, and `Run(args []string, env []string) int needs exec.Runner | fs.Files | io.Stdout | io.Stderr`; `compiler/cmd/downstream/main.ergo` provides the CLI binary entry; and `law DownstreamRunnerHoldsCacheAndLegsLaw(seed uint64)` kills twins of `ds-missing-pin-skips`, `ds-cases-leg-dropped`, `ds-uses-path-ergo`, `ds-zero-pins-pass-after-move`, and `ds-fetch-not-cached`.

Class: R4 Go-out, scripts/downstream -> compiler/downstream & compiler/cmd/downstream: Ergo runner, fetch, and CLI entry (scripts/downstream/fetch.go:18-115, main.go:41-245)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f compiler/downstream/run.ergo ] && [ -f compiler/cmd/downstream/main.ergo ] || { echo 'missing compiler/downstream/run.ergo or compiler/cmd/downstream/main.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214d-dsp2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(DownstreamRunnerHoldsCacheAndLegsLaw)$" ./downstream && ../bin/ergo check ./cmd/downstream' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*DownstreamRunnerHoldsCacheAndLegsLaw([[:space:]]|$)' "$d/log" || { echo 'not ok in compiler/downstream: DownstreamRunnerHoldsCacheAndLegsLaw'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at 1e8ea898da: compiler/downstream/run.ergo and compiler/cmd/downstream/main.ergo do not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/downstream/fetch.go:18-115`, `scripts/downstream/main.go:41-245`, `scripts/downstream/main_test.go`, `compiler/cmd/landreach/main.ergo:1-39`, and `compiler/downstream/pins.ergo` (from P1). 2. Create `compiler/downstream/run.ergo` over `exec.Runner | fs.Files | io.Stdout | io.Stderr` (using `git --no-optional-locks` for all git commands in `FetchPins`, copying the cached pin directory in pure `fs.Files` recursive directory copy to scratch, building `Leg`s including `--cases cmd/<name>/cases` when `cmd/<name>/cases` is a directory, checking `expected-skips`, failing missing cache entries, and failing 0 pins when `MovedPathCount > 0`). 3. Create `compiler/cmd/downstream/main.ergo` modeled on `compiler/cmd/landreach/main.ergo:18-38`. 4. Write `law DownstreamRunnerHoldsCacheAndLegsLaw(seed uint64)` over `fstest.Memory` and `exec.Script`, and add the five rows (`downstream-missing-pin-skips`, `downstream-cases-leg-dropped`, `downstream-uses-path-ergo`, `downstream-zero-pins-pass-after-move`, `downstream-fetch-not-cached`) in `compiler/downstream/testdata/mutants.json`.

## Read first
scripts/downstream/fetch.go:1-116; scripts/downstream/main.go:1-246; scripts/downstream/testdata/mutants.json; compiler/cmd/landreach/main.ergo:1-39.

## Ask
Decide alone. Only edit compiler/downstream/run.ergo, compiler/cmd/downstream/main.ergo, and compiler/downstream/testdata/mutants.json.

## From the root
Known reds at this base (the trial tip 932d26d131), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix runs); (5) TestWarmEnvClassifiesTheScripts of internal/stage0front (its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/downstream/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. THE TWIN RULE (rules.md, 2026-12-15): a twin names the command that calls it and the Go that dies: K DOWNSTREAM-CHECK-RUNS-WITHOUT-GO switches the gate step to compiler/cmd/downstream and deletes scripts/downstream. You add no .go file and delete none. This unit was planned by SWARM-GOLEFT on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/downstream/run.ergo, compiler/cmd/downstream/main.ergo, compiler/downstream/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./downstream && ../bin/ergo lint ./cmd/downstream && ../bin/ergo fmt --check ./downstream ./cmd/downstream'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./downstream'`
3. `go run ./scripts/mutants -check-apply compiler/downstream`
4. `m=$(mktemp /tmp/w1214d-mut1.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^downstream-(missing-pin-skips|cases-leg-dropped|uses-path-ergo)$' compiler/downstream > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a downstream runner mutant (batch 1) survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `m=$(mktemp /tmp/w1214d-mut2.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^downstream-(zero-pins-pass-after-move|fetch-not-cached)$' compiler/downstream > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a downstream runner mutant (batch 2) survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
6. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D SWARM-GOLEFT brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
