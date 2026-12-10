Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-INC-MUTANT-LEDGER-REANCHORS-OFF-GO-KILLER (branch ember/check-inc-mutant-ledger-reanchors-off-go-killer, base 5136212c1ffc02430608de21895dc5db8acfb367 = main, Landing 502)

## Why
Every row of compiler/check/inc/testdata/mutants.json names `compiler/check/inc:law:IncrementalAgreesWithScratch` (or a new law of compiler/check/inc if any row needs one) as its killer and anchor test, zero rows name `internal/selfhostcheck` or any Go test, and all 6 rows are killed fresh through the Ergo mutant runner.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -F 'internal/selfhostcheck' -- compiler/check/inc/testdata/mutants.json >/dev/null || { echo 'internal/selfhostcheck killer still in compiler/check/inc/testdata/mutants.json'; exit 1; }; } && { git grep -F 'compiler/check/inc:law:' -- compiler/check/inc/testdata/mutants.json >/dev/null || { echo 'missing compiler/check/inc:law: killer in compiler/check/inc/testdata/mutants.json'; exit 1; }; } && m=$(mktemp /tmp/gf-incmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^inc-' compiler/check/inc 2>&1 | tee "$m" && grep -E '^mutants: 6 judged: 6 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (5136212c1f): `git grep -n 'internal/selfhostcheck' -- compiler/check/inc/testdata/mutants.json` -> all 6 rows (`inc-drops-negative-read`, `inc-drops-own-negative-read`, `inc-drops-local-read`, `inc-plan-ignores-fp`, `inc-lookup-ignores-export`, `inc-lookup-no-import-as-missing`) list only `internal/selfhostcheck:TestCompilerIncLawsRun`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/inc/testdata/mutants.json (whole, 6 rows) and compiler/check/inc/inc.ergo (find `law IncrementalAgreesWithScratch(edits []int)`). 2. In compiler/check/inc/testdata/mutants.json, replace every `"internal/selfhostcheck:TestCompilerIncLawsRun"` in `killers` and `anchor.tests` (and drop any `regenerate` running `./scripts/linked` if present, since Ergo laws in `compiler/check/inc` test `compiler/check/inc` directly without `internal/linked`) with `"compiler/check/inc:law:IncrementalAgreesWithScratch"`. 3. Run `go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^inc-' compiler/check/inc`; if any row survives under `ergo test --mutants`'s case count, add an anchor assertion to `IncrementalAgreesWithScratch` in `compiler/check/inc/inc.ergo` so all 6 die fresh. 4. Run `bin/ergo fmt` if `inc.ergo` was touched, and run Done and accept lines.

## Read first
compiler/check/inc/testdata/mutants.json; compiler/check/inc/inc.ergo (tail 120 lines, `IncrementalAgreesWithScratch`).

## From the root
This unit moves a ledger row's killer from a Go test to a law or test in Ergo. The mutant must stay the same mutant (same from, same to): change only what kills it. If no Ergo law can kill it without the Go route, hand back the row with the reason and change nothing.

## Writable
compiler/check/inc/testdata/mutants.json, compiler/check/inc/inc.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/inc && ../bin/ergo fmt --check ./check/inc'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/inc'`
3. `go run ./scripts/mutants -check-apply compiler/check/inc`
4. `m=$(mktemp /tmp/gf-incmut-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB compiler/check/inc 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes internal/selfhostcheck and internal/linked) and LANG-COMPLETE-1209/planner.md section 6.3 (`LC-MUTANT-LEDGERS-OFF-GO-KILLERS`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
