Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-PRINTS-A-FINDING-ONCE (branch ember/lint-prints-a-finding-once, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Fix `cmd/ergo/lint.go:205,281,468` (`internal/stage0/lint/input.go:15`) so `ergo lint DIR/...` lints each discovered package under `DIR/...` once instead of re-linting its entire transitive same-module import closure on every package (`p.Module == ""` left `Dependency: false` for all 91 importers of `compiler/syntax`), and add `law RunEmitsEachFindingOnce` in `compiler/lint/run.ergo` holding the self-hosted linter to 0 duplicate findings.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
(t=$(mktemp /tmp/uc-done.XXXXXX) && go test -count=1 -v -timeout 30m -run '^TestLintRecursivePrintsEachFindingOnce$' ./cmd/ergo >"$t" 2>&1; r=$?; tail -n 10 "$t"; grep -E '^--- PASS: TestLintRecursivePrintsEachFindingOnce ' "$t"; rc=$?; rm -f "$t"; [ "$r" -eq 0 ] && [ "$rc" -eq 0 ])
```
Red at the base: `bin/ergo lint --preset strict ./...` in `compiler/` prints 105,453 finding lines for 4,231 distinct findings (`ViewOf` 92 times), and `TestLintRecursivePrintsEachFindingOnce` / `RunEmitsEachFindingOnce` do not exist yet.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In `cmd/ergo/lint.go`, when `lintPackage` runs inside `recursiveCommand` (`DIR/...`), mark non-root units in `in.Units` (`u.Package != l.analysis.Root().Package`, or units outside `one`'s folder) as `Dependency: true` for per-package rules while deduplicating any cross-package/graph findings across the `recursiveCommand` walk by `(File, Line, Column, Code, Message)` so `ergo lint ./cmd/app` (non-recursive single program entry, `TestLayoutPresetOnExamples`) keeps linting the program's same-module packages while `ergo lint ./...` never lints or prints any package's finding twice. 2. Add `cmd/ergo/lint_dedup_test.go` with `TestLintRecursivePrintsEachFindingOnce`: create a 3-package module (`a` -> `b` -> `c`, where `c` has a strict-preset complexity finding), run `ergo lint --preset strict ./...` (both plain text and `--json`), and assert `c`'s finding appears **1 time** (not 3) and total lines == distinct lines. 3. In `compiler/lint/run.ergo`, deduplicate `Result.Findings` before returning and prove `law RunEmitsEachFindingOnce`. 4. Add mutant rows in `cmd/ergo/testdata/mutants.json` and `compiler/lint/testdata/mutants.json`.

## Read first
cmd/ergo/lint.go:185-330,465-475; internal/stage0/lint/input.go:1-22; internal/stage0/lint/reach.go:185-205; internal/stage0/lint/layout_test.go:85-120; compiler/lint/run.ergo:500-560.

## From the root
Another worker is changing compiler/lint/** on another branch at the same time: keep your edit in compiler/lint/run.ergo as small and local as the fix allows, and say in the hand-back which function you touched there.

## Writable
cmd/ergo/lint.go, cmd/ergo/lint_dedup_test.go, cmd/ergo/testdata/mutants.json, compiler/lint/run.ergo, compiler/lint/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go test -count=1 -timeout 30m -run 'TestLint' ./cmd/ergo`
2. `sh -c 'cd compiler && ERGO_CACHE=/tmp/uc-acc ../bin/ergo test --fresh ./lint --filter "^RunEmitsEachFindingOnce$"'`
3. `go run ./scripts/mutants -check-apply cmd/ergo compiler/lint`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Class-2 agent-loop fix: cuts 25x token inflation and ~18x redundant AST/metrics work on `ergo lint ./...`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
