Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MEMO-W1-GROUPPLAN (branch ember/memo-w1-groupplan, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
Create `compiler/check/groupplan` implementing identity-blind law-gated UI group and projection call-site planning over `compiler/check/readfoot` (zero string literals naming `"ui"` or `"writeGroup"`), proved by laws `GroupPlanAdmitsOnlyLawedAndValueFreeReads` and `GroupPlanWorkIsLinear`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -d compiler/check/groupplan || { echo 'missing compiler/check/groupplan'; exit 1; }; } && d=$(mktemp -d /tmp/eb-gplan.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 -k "(^|[.])(GroupPlanAdmitsOnlyLawedAndValueFreeReads|GroupPlanWorkIsLinear)\$" ./check/groupplan' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?GroupPlanAdmitsOnlyLawedAndValueFreeReads([[:space:]]|$)/{a=1} /^ok law ([A-Za-z0-9_]+[.])?GroupPlanWorkIsLinear([[:space:]]|$)/{b=1} {print} END{exit !(a && b)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: RAN `test -d compiler/check/groupplan` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`compiler/check/groupplan` does not exist yet; `compiler/check/readfoot` is on main).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/stage0/lower/uigroup.go:1-545` (the Go-route oracle), `std/ui/frame.ergo:2069-2142,2387-2438`, `compiler/check/readfoot/readfoot.ergo`, and `compiler/check/footprint/footprint.ergo`. 2. In `compiler/check/groupplan/groupplan.ergo`, implement identity-blind protocol discovery (cached once per frame origin; zero hardcoded package/function names, so `TestNoNewStdPrivileges` in `internal/residue` stays green): scan a frame package for a 4-param 2-tparam `group(f mut T[E], args A, body func(), at CallSite)` and 7-param `groupBy(f mut T[E], args A, same, cheap, keep, body, at)` each reached in that package's call graph by at least one top-level law (`groupLawed`). 3. Classify call sites: require 0 results, empty `fails`/`needs` rows, non-extern body outside the frame's own package, no trailing block, arg 0 an ident of `mut T[E]`, and every arg `k >= 1` row-free and task-free; intersect each arg `k >= 1` with `readfoot` (`ReadNone` omits arg `k`; `ReadPaths` projects only read field paths, admitting records holding unread `func`/handle fields when every read leaf is equatable and value-free), choosing `UseGroup` when all projected parts are shallow `==`-comparable else `UseGroupBy` for slice/Map parts (else structured `RefusalReason`). 4. Co-locate laws `GroupPlanAdmitsOnlyLawedAndValueFreeReads` and `GroupPlanWorkIsLinear` (`Visits <= 2*Calls + Decls` across 1x/2x/4x/8x packages), add `groupplan-*` rows to `compiler/check/groupplan/testdata/mutants.json`, format with `bin/ergo fmt`, and run done_cmd and accept_cmds.

## Read first
internal/stage0/lower/uigroup.go:1-545; std/ui/frame.ergo:2069-2142,2387-2438; compiler/check/readfoot/readfoot.ergo:1-220; compiler/check/footprint/footprint.ergo:1-160.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. A new package compiler/check/groupplan: it is NOT wired into the checker's passes in this unit (no caller outside its own laws), so the linked closure does not change; if scripts/linked rewrites anything, say what and why.

## Writable
compiler/check/groupplan, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo check --strict --fresh ./check/groupplan && ../bin/ergo lint ./check/groupplan && ../bin/ergo fmt --check ./check/groupplan'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/groupplan'`
3. `go run ./scripts/mutants -check-apply compiler/check/groupplan`
4. `m=$(mktemp /tmp/eb-gplanm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^groupplan-' compiler/check/groupplan 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves NORTH_STAR.md line 73 (Std and the prelude follow the rules a user package follows — identity-blind law-gated optimization) and AGENTS.md line 30 (work-counter linearity law).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
