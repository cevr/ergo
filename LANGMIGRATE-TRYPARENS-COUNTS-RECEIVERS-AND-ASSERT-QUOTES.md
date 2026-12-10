Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LANGMIGRATE-TRYPARENS-COUNTS-RECEIVERS-AND-ASSERT-QUOTES (branch ember/langmigrate-tryparens-counts-receivers-and-assert-quotes, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
In `scripts/langmigrate/tryparens.go`, `assertText` masks quoted assertion source strings in `ergoAssertDiff` as well as `ergoAssertFail`, and in `scripts/langmigrate/tryparens_test.go`, `tryParensProgram` counts `(try ...).Sel` / `(try ...).Method(...)` postfix receivers as parse-needed (because postfix `.` binds tighter than prefix `try`), so `TestTryParensIsIdempotent` passes across all 30 seeds. Held by `TestTryParensIsIdempotent` and `go test ./scripts/langmigrate`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
go test -count=1 -run '^TestTryParensIsIdempotent$' ./scripts/langmigrate
```
Red at the base: RAN & READ at base a7d3a2b95b (and verify-runner 502 `111-gate-full.log`): `go test -count=1 -run '^TestTryParensIsIdempotent$' ./scripts/langmigrate` exits 1 (`tryparens_test.go:56: seed 1: 6 (try …) kept, the parse needs 2`): three kept pairs are postfix receivers `(try r(4)).N`, `(try r(5)).N`, `(try m(8)).Get(k)` where postfix `.` binds tighter than `try`, and the fourth is `assert g(1) == (try f(3))` which lowers to `ergoAssertDiff` while `tryparens.go:146` only masks `ergoAssertFail`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/langmigrate/tryparens.go:106-175`, `scripts/langmigrate/tryparens_test.go:15-170`, and `internal/stage0/lower/ir_assert.go:1-90` (how `ergoAssertFail` and `ergoAssertDiff` quote the assertion's source text vs operand values). 2. Update `assertText` in `scripts/langmigrate/tryparens.go:146` so `positionless` masks the quoted source-spelling argument(s) of `ergoAssertDiff` as well as `ergoAssertFail` (while keeping the lowered operand value expressions compared!). 3. In `scripts/langmigrate/tryparens_test.go:121-170`, mark `(try r(%d)).N` and `(try r(%d)).twice()` in `atoms` (`needed: true`), count `(try r(%d)).N` / `(try r(%d)).twice()` in `asserts` when chosen (`needed++`), and count `match (try m(%d)).Get(k)` in `look` (`needed++`), since `try x.f` parses as `try (x.f)` and fails typechecking when `x` is fallible. 4. Verify `go test -count=1 ./scripts/langmigrate` passes all 30 seeds with `removed > 0 && kept > 0`.

## Read first
scripts/langmigrate/tryparens.go:106-175; scripts/langmigrate/tryparens_test.go:15-170; internal/stage0/lower/ir_assert.go:1-90.

## Writable
scripts/langmigrate/tryparens.go, scripts/langmigrate/tryparens_test.go. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./scripts/langmigrate`
2. `go test -count=1 ./scripts/langmigrate`
3. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md (q105 parentheses carry no extra meaning; postfix `.` binds tighter than prefix `try`) and verify-runner 502 red audit.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
