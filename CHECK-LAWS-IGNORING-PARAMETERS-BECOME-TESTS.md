Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-LAWS-IGNORING-PARAMETERS-BECOME-TESTS (branch ember/check-laws-ignoring-parameters-become-tests, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
All 50 parameterized `law` declarations in `compiler/check/{diag,expr,modcheck,rows,summary}` that read none of their parameters become `test Name { ... }` declarations (dropping unused parameters and `let _ = param`, converting tail boolean expressions to `assert ...` where needed), and every `:law:Name` reference in `compiler/check/{diag,expr,modcheck,rows,summary}/testdata/mutants.json` is updated to `:Name` with `check-apply` green.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q '^law FlowTrackingAndMovesHold(' -- compiler/check/diag/flow.ergo || { echo 'FlowTrackingAndMovesHold is still a parameterized law'; exit 1; }; } && { ! git grep -q '^law DecodedSummaryKeepsTheInterface(' -- compiler/check/summary/interface.ergo || { echo 'DecodedSummaryKeepsTheInterface is still a parameterized law'; exit 1; }; } && d=$(mktemp -d /tmp/chk-r19.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh ./check/diag ./check/expr ./check/modcheck ./check/rows ./check/summary' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*FlowTrackingAndMovesHold([[:space:]]|$)/{a=1} /^ok (law |test )?([A-Za-z0-9_]+[.])*DecodedSummaryKeepsTheInterface([[:space:]]|$)/{b=1} /^FAIL/{f=1} END{exit !(a && b && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: MEASURED in /workspaces/.work/ergo/plan-h (bd51a4b560): 50 parameterized laws in 12 files of `compiler/check` ignore their parameter: `compiler/check/diag/flow.ergo` (`FlowTrackingAndMovesHold` at :497 + check any others in `flow.ergo`), `compiler/check/expr/{assign.ergo,call.ergo,typer.ergo,values.ergo}`, `compiler/check/modcheck/check.ergo`, `compiler/check/rows/{blocks.ergo,infallible.ergo,machine_entries.ergo,rowparams.ergo,rows.ergo}`, and `compiler/check/summary/interface.ergo` (:130, :170, :184, :198, :213, :228). E.g. `git grep -n '^law FlowTrackingAndMovesHold(' -- compiler/check/diag/flow.ergo` matches line 497.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Scan all 12 files (`compiler/check/diag/flow.ergo`, `compiler/check/expr/{assign,call,typer,values}.ergo`, `compiler/check/modcheck/check.ergo`, `compiler/check/rows/{blocks,infallible,machine_entries,rowparams,rows}.ergo`, `compiler/check/summary/interface.ergo`) for every `law Name(...)` whose `where`, `given`, and body read none of its parameters (remember: `..param` struct spread IS a read; `let _ = param` is NOT a read; parameter-names appearing only inside raw/quoted fixture strings are NOT reads of the Ergo parameter). There are 50 such declarations across those 12 files. 2. Convert each of the 50 declarations from `law Name(...) [under Ctx] { ... }` to `test Name [under Ctx] { ... }`: remove `let _ = <param>`, replace any `return false` with `assert false` (or boolean helper `assert helper()`), and turn the final boolean tail expression into `assert <expr>` (keeping `ergo lint`'s `worthless-test` satisfied). 3. In `compiler/check/{diag,expr,modcheck,rows,summary}/testdata/mutants.json`, update every killer/anchor spelling `compiler/check/<pkg>:law:<Name>` for the 50 converted names to `compiler/check/<pkg>:<Name>`, and re-anchor any row whose `from` overlapped a converted declaration line. 4. Run `ergo fmt` on all 12 `.ergo` files and verify `ergo test --fresh`, `ergo lint`, and `scripts/mutants -check-apply`.

## Read first
compiler/check/diag/flow.ergo:495-540, compiler/check/summary/interface.ergo:125-245, compiler/check/expr/assign.ergo, compiler/check/rows/rows.ergo

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
compiler/check/diag/flow.ergo, compiler/check/diag/testdata/mutants.json, compiler/check/expr/assign.ergo, compiler/check/expr/call.ergo, compiler/check/expr/typer.ergo, compiler/check/expr/values.ergo, compiler/check/expr/testdata/mutants.json, compiler/check/modcheck/check.ergo, compiler/check/modcheck/testdata/mutants.json, compiler/check/rows/blocks.ergo, compiler/check/rows/infallible.ergo, compiler/check/rows/machine_entries.ergo, compiler/check/rows/rowparams.ergo, compiler/check/rows/rows.ergo, compiler/check/rows/testdata/mutants.json, compiler/check/summary/interface.ergo, compiler/check/summary/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/diag && ../bin/ergo lint ./check/expr && ../bin/ergo lint ./check/modcheck && ../bin/ergo lint ./check/rows && ../bin/ergo lint ./check/summary'`
2. `sh -c 'cd compiler && ../bin/ergo fmt --check ./check/diag ./check/expr ./check/modcheck ./check/rows ./check/summary'`
3. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/diag ./check/expr ./check/modcheck ./check/rows ./check/summary'`
4. `go run ./scripts/mutants -check-apply compiler/check/diag compiler/check/expr compiler/check/modcheck compiler/check/rows compiler/check/summary`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): All 50 ignored-parameter laws in the 12 `compiler/check` files become `test` declarations; laws that genuinely read their parameter (including via `..param`) are untouched; all 5 ledgers pass `-check-apply`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
