Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MODULES-AND-TOOLS-LAWS-IGNORING-PARAMETERS-BECOME-TESTS (branch ember/modules-and-tools-laws-ignoring-parameters-become-tests, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
The remaining 6 ignored-parameter laws outside `compiler/check` and `std` no longer ignore a parameter: the 4 top-level declarations (`compiler/cmd/ergo/cases_cmd.ergo:188 VerifyCasesJudgesStdoutStderrAndStatus`, `compiler/nb2/fromcheck/control_test.ergo:141 AssertFloatAndByteSliceLiteralsLower`, `examples/stack-builder/stack/editor.ergo:76 CountStaysPositive`, `modules/clientgen/emit/cloudflare.ergo:1165 CloudflareRefusesUnwritten`) become `test Name ...`, while in `SqliteSuite` (`modules/board/sqlite/store_test.ergo:319,410`), `TestSqliteCrashAtomicity(seed int)` derives `slot = ((seed % 16) + 16) % 16` directly from `seed` (deleting `crashSlotCounter`) and `TestSqliteConcurrentWriters()` takes `()` like `TestSqliteSchemaVersionFence()` at `:538`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q '^law VerifyCasesJudgesStdoutStderrAndStatus(' -- compiler/cmd/ergo/cases_cmd.ergo || { echo 'VerifyCasesJudgesStdoutStderrAndStatus still a law'; exit 1; }; } && { ! git grep -q '^law AssertFloatAndByteSliceLiteralsLower(' -- compiler/nb2/fromcheck/control_test.ergo || { echo 'AssertFloatAndByteSliceLiteralsLower still a law'; exit 1; }; } && { ! git grep -q 'TestSqliteConcurrentWriters(round' -- modules/board/sqlite/store_test.ergo || { echo 'TestSqliteConcurrentWriters still has unused round'; exit 1; }; } && d=$(mktemp -d /tmp/mod-r19.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])VerifyCasesJudgesStdoutStderrAndStatus\$" ./cmd/ergo' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*VerifyCasesJudgesStdoutStderrAndStatus([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: MEASURED in /workspaces/.work/ergo/plan-h (bd51a4b560): `compiler/cmd/ergo/cases_cmd.ergo:188`, `compiler/nb2/fromcheck/control_test.ergo:141`, `examples/stack-builder/stack/editor.ergo:76`, `modules/clientgen/emit/cloudflare.ergo:1165`, and `modules/board/sqlite/store_test.ergo:319,410` all declare a parameter they ignore (`let _ = seed` / `let _ = round` / unused `n`; note `modules/work/journal/registry.ergo:334` uses `..a` and `..b` and is NOT one of them).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
NOTE: `compiler/nb2` moves to `compiler/native` right after Landing 506; write paths as `compiler/nb2/...` on your base. 1. Convert the 4 top-level laws (`compiler/cmd/ergo/cases_cmd.ergo:188 VerifyCasesJudgesStdoutStderrAndStatus`, `compiler/nb2/fromcheck/control_test.ergo:141 AssertFloatAndByteSliceLiteralsLower`, `examples/stack-builder/stack/editor.ergo:76 CountStaysPositive`, `modules/clientgen/emit/cloudflare.ergo:1165 CloudflareRefusesUnwritten`) into `test Name [under ctx] { ... }` (note: check `examples/stack-builder/stack/editor.ergo:76 CountStaysPositive` first — if `CountStaysPositive` was meant to draw `n` into a step or only checks fixed editor steps, convert to `test` if fixed!). 2. In `modules/board/sqlite/store_test.ergo`: `SqliteSuite` is an operation type (`:183`), whose members must be `law`s: in `TestSqliteCrashAtomicity(seed int)` (`:319`), delete `let _ = seed` and `let crashSlotCounter = sync.NewRef(0)` (`:177`) and compute `let slot = ((seed % 16) + 16) % 16` so the law genuinely tests drawn fault slots without hidden global state; in `TestSqliteConcurrentWriters` (`:410`), change `(round int)` + `let _ = round` to parameterless `law TestSqliteConcurrentWriters()` matching `law TestSqliteSchemaVersionFence()` at `:538`. 3. Update `:law:<Name>` -> `:<Name>` for the 4 converted top-level tests in the 5 packages' `testdata/mutants.json` files and run `ergo fmt` on all 5 `.ergo` files.

## Read first
compiler/cmd/ergo/cases_cmd.ergo:185-225, compiler/nb2/fromcheck/control_test.ergo:138-170, examples/stack-builder/stack/editor.ergo:70-95, modules/board/sqlite/store_test.ergo:175-185, modules/board/sqlite/store_test.ergo:315-335, modules/board/sqlite/store_test.ergo:407-420, modules/clientgen/emit/cloudflare.ergo:1160-1195

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
compiler/cmd/ergo/cases_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/nb2/fromcheck/control_test.ergo, compiler/nb2/fromcheck/testdata/mutants.json, examples/stack-builder/stack/editor.ergo, examples/stack-builder/testdata/mutants.json, modules/board/sqlite/store_test.ergo, modules/board/testdata/mutants.json, modules/clientgen/emit/cloudflare.ergo, modules/clientgen/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./cmd/ergo ./nb2/fromcheck'`
2. `sh -c 'cd examples/stack-builder && ../../bin/ergo lint ./stack && ../../bin/ergo fmt --check ./stack && ../../bin/ergo test --fresh ./stack'`
3. `sh -c 'cd modules/clientgen && ../../bin/ergo lint ./emit && ../../bin/ergo fmt --check ./emit && ../../bin/ergo test --fresh ./emit'`
4. `sh -c 'cd modules/board && ../../bin/ergo lint ./sqlite && ../../bin/ergo fmt --check ./sqlite && ../../bin/ergo test --fresh ./sqlite'`
5. `sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])(VerifyCasesJudgesStdoutStderrAndStatus|AssertFloatAndByteSliceLiteralsLower)\$" ./cmd/ergo ./nb2/fromcheck'`
6. `go run ./scripts/mutants -check-apply compiler/cmd/ergo compiler/nb2/fromcheck examples/stack-builder modules/board modules/clientgen`
7. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Zero ignored parameters remain in any of the 6 declarations; `crashSlotCounter` global ref is gone; all 5 ledgers pass `-check-apply`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
