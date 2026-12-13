Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# BOARD-SERVE-STARTGATE-IS-DATA-NOT-AN-OPERATION-TYPE (branch ember/board-serve-startgate-is-data-not-an-operation-type, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
`modules/board/serve` declares zero operation types (`type startGate` becomes a concrete `option.Option[startHold]` handle over `sync.Latch` / `queue.Queue` with zero closure fields), `TestSelfHostedLintHoldsCeilings` exits 0 with `domain-imports-implementation` back at 5 sites (ceiling 5 untouched), and `modules/board` tests and mutants pass.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q -E '^type [A-Za-z0-9_]+ [{][[:space:]]*[A-Za-z0-9_]+[(]' -- modules/board/serve || { echo 'modules/board/serve still declares an operation type'; exit 1; }; } && { git diff --quiet -- domain-imports-implementation.ratchet || { echo 'domain-imports-implementation.ratchet must not be edited'; exit 1; }; } && sh -c 'cd modules/board && ../../bin/ergo check --strict --fresh ./serve && ../../bin/ergo lint ./serve && ../../bin/ergo fmt --check ./serve && ../../bin/ergo test --fresh ./serve' && go test -count=1 -timeout 25m -run '^TestSelfHostedLintHoldsCeilings$' ./internal/selfhostcheck
```
Red at the base: RAN in /workspaces/.work/ergo/plan-l (9c43e05c0b): `{ ! git grep -q '^type startGate ' -- modules/board/serve/server.ergo || { echo 'modules/board/serve/server.ergo still declares operation type startGate'; exit 1; }; }` -> exit 1, and `/tmp/plan-l-ergo-self lint ./examples/... ./modules/...` printed `serve/server.ergo:3:8: warning L157: domain package serve imports implementation package modules/board/sqlite [domain-imports-implementation]`, failing `TestSelfHostedLintHoldsCeilings` (`6 sites, ceiling 5: modules/board/serve/server.ergo`). Cause: `modules/board/serve/server.ergo:90` declares an unexported test-seam operation type `type startGate { wait() }`, which is the sole operation type in `modules/board/serve` and causes `compiler/lint` to classify the HTTP adapter package `serve` as a domain package.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/board/serve/server.ergo:1-150` and `modules/board/serve/start_test.ergo:1-120`. NEVER touch `internal/selfhostcheck/testdata/lint-ceilings.tsv` or `domain-imports-implementation.ratchet`. 2. Replace the unexported operation type `startGate` (`modules/board/serve/server.ergo:90`) and `with startGate` injection with an explicit `option.Option[startHold]` record field/parameter on the internal start helper (holding e.g. `entered sync.Latch` and `release sync.Latch`, zero function/closure fields so the handle remains `Send`/task-safe across `task.Spawn`). Update `modules/board/serve/start_test.ergo` to pass `option.Some[startHold]{Value: ...}` instead of `with`. Every test that parks on a latch or spawns a server task runs under `timeout <N>s`, where exit 124 is `hung: board/serve`, never a flake. 3. Run `../../bin/ergo fmt` on `modules/board/serve/*.ergo`, re-anchor any `modules/board/testdata/mutants.json` row whose `from` shifted in `server.ergo` (keeping row names unchanged per Ruling 33 and `from`/`to` as `ergo fmt` prints them), verify `TestSelfHostedLintHoldsCeilings` passes at ceiling 5, commit, and run `go run ./scripts/residue` after the commit.

## Read first
modules/board/serve/server.ergo:1-150, modules/board/serve/start_test.ergo:1-120, modules/board/testdata/mutants.json, internal/selfhostcheck/lint_ceiling_test.go

## From the root
Known reds at this base (main 518), not yours; say "same at the base" and go on: (1) go run ./scripts/residue exits 1 on LedgerEditsApplyOnce for two std/explore rows of internal/residue/testdata/ledger-drift.txt; (2) TestStdExternCallersHoldAuthority fails on fs.linkLawFolder and fs.linkLawCrossDevice; (3) the examples runner and TestRepoLayoutIsClean fail on "examples/limiter: unexpected limits/limitsrpc/testdata/mutants.json"; (4) TestStdGoShareOnlyFalls fails on json.allocsPerRun and slices.allocsPerRun. Each has its fix in the rolling tree or running on the Linux host. Also: "ergo lint A B" exits 2 for two paths at this base: lint one path at a time. A row whose only measure is a cost (allocations, instructions) keeps its Go killer (ruling 35): name it in the request, do not move it.

## Writable
modules/board/serve/server.ergo, modules/board/serve/start_test.ergo, modules/board/testdata/mutants.json, modules/board/ergo.laws, modules/board/native.laws. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/board && ../../bin/ergo check --strict --fresh ./... && ../../bin/ergo lint ./... && ../../bin/ergo fmt --check ./... && ../../bin/ergo test --fresh ./serve'`
2. `go run ./scripts/mutants -check-apply modules/board`
3. `go test -count=1 -timeout 25m -run '^TestSelfHostedLintHoldsCeilings$' ./internal/selfhostcheck`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): `domain-imports-implementation.ratchet` is untouched; `modules/board/serve` has zero operation types and zero closure fields on task-shared records; `TestSelfHostedLintHoldsCeilings` passes with `domain-imports-implementation` <= 5; post-commit `go run ./scripts/residue` exits 0.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
