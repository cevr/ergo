Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# SQLMAP-SQLITE-HARNESS-PROVIDERS-MOVE-TO-TEST-FILES (branch ember/sqlmap-sqlite-harness-providers-move-to-test-files, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
In modules/sqlmap/sqlite, the SQLite law-harness provider implementations (`ClaimsHost`, `FoldingHost`, `MigratingHost`, `Host`) that open an in-memory SQLite connection and enter `with context { sql.DB: db }` for test/law verification live in `*_test.ergo` files (as L112 `with-at-entry` prescribes: 'bind it in the binary's package (cmd/NAME), or in a test file for the tests'), leaving zero `with-at-entry` findings in `modules/sqlmap/sqlite` while keeping every law of `modules/sqlmap/sqlite` and `modules/sqlmap/testdata/mutants.json` green.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -E '\bwith[[:space:]]+context\b' -- modules/sqlmap/sqlite/claims.ergo modules/sqlmap/sqlite/folding.ergo modules/sqlmap/sqlite/migrating.ergo modules/sqlmap/sqlite/typed.ergo 2>/dev/null || { echo 'non-test with context still in modules/sqlmap/sqlite'; exit 1; }; } && sh -c 'cfg=$(mktemp /tmp/sql-wae.XXXXXX.json) && out=$(mktemp /tmp/sql-wae.XXXXXX.out) && printf "{\"version\":1,\"rules\":{\"with-at-entry\":{\"severity\":\"error\"}}}\n" >"$cfg" && (cd modules/sqlmap && ../../bin/ergo lint --lint-config "$cfg" ./sqlite >"$out" 2>&1 || true) && ! grep -E "^sqlite/.*L112:" "$out"; rc=$?; rm -f "$cfg" "$out"; [ "$rc" -eq 0 ] && cd modules/sqlmap && ../../bin/ergo test --fresh ./sqlite'
```
Red at the base: RAN & READ at base a7d3a2b95b: `modules/sqlmap/sqlite/{claims,folding,migrating,typed}.ergo` hold 9 non-test `with context { sql.DB: db }` blocks absent from `with-at-entry.ratchet`, accounting for the remaining excess `with-at-entry` sites (`known-reds.md` 2026-12-10T13:24:52Z: `modules/sqlmap/sqlite x5+`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/sqlmap/sqlite/{claims,folding,migrating,typed}.ergo, `modules/sqlmap/testdata/mutants.json` (check if any mutant row names `modules/sqlmap/sqlite/*.ergo`), `foreign-outside-adapter.ratchet` (line 7 lists `site modules/sqlmap/sqlite/folding.ergo`), and `compiler/lint/rules_semantic.ergo` (`law-names-test-decl` L182: a law in a non-test file must NOT name a declaration of a `*_test.ergo` file!). 2. Check whether anything outside `modules/sqlmap/sqlite` imports `modules/sqlmap/sqlite`: if nothing imports it (or only `Host` / operation types are exported), move EACH operation type + law + host provider (`claims.ergo` -> `claims_test.ergo`, `folding.ergo` -> `folding_test.ergo`, `migrating.ergo` -> `migrating_test.ergo`, `typed.ergo` -> `typed_test.ergo`, keeping a minimal non-test `doc.ergo` if the package requires >=1 non-test `.ergo` file or check how `ergo test ./sqlite` behaves on test-only packages — note `examples/regex/pattern/pattern_test.ergo` is test-only!). Moving the law TOGETHER with its `Host` provider into `*_test.ergo` guarantees `law-names-test-decl` (L182) has 0 findings AND `with-at-entry` (L112) has 0 findings! 3. Check `foreign-outside-adapter.ratchet`: if `folding.ergo` is renamed to `folding_test.ergo` and `CheckForeignOutsideAdapter` no longer emits `modules/sqlmap/sqlite/folding.ergo` (check with `bin/ergo lint --rules foreign-outside-adapter ./sqlite`), shrink `foreign-outside-adapter.ratchet` by deleting `site modules/sqlmap/sqlite/folding.ergo` (if `CheckForeignOutsideAdapter` also checks `*_test.ergo`, update or drop accordingly so `TestSelfHostedLintHoldsCeilings` sees no unratcheted site!). 4. Update any `file` path in `modules/sqlmap/testdata/mutants.json` if a row referenced `modules/sqlmap/sqlite/*.ergo` (and run any updated row fresh!). 5. Run `bin/ergo fmt`, `bin/ergo lint ./sqlite`, Done, and every accept line.

## Read first
modules/sqlmap/sqlite/claims.ergo; modules/sqlmap/sqlite/folding.ergo; modules/sqlmap/sqlite/migrating.ergo; modules/sqlmap/sqlite/typed.ergo; modules/sqlmap/testdata/mutants.json; foreign-outside-adapter.ratchet.

## Writable
modules/sqlmap/sqlite, modules/sqlmap/testdata/mutants.json, modules/sqlmap/ergo.cases, foreign-outside-adapter.ratchet. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cfg=$(mktemp /tmp/sql-wae.XXXXXX.json) && out=$(mktemp /tmp/sql-wae.XXXXXX.out) && printf "{\"version\":1,\"rules\":{\"with-at-entry\":{\"severity\":\"error\"}}}\n" >"$cfg" && cd modules/sqlmap && ../../bin/ergo fmt --check ./sqlite && (../../bin/ergo lint --lint-config "$cfg" ./sqlite >"$out" 2>&1 || true) && ! grep -E "^sqlite/.*L112:" "$out"; rc=$?; rm -f "$cfg" "$out"; exit $rc'`
2. `sh -c 'cd modules/sqlmap && ../../bin/ergo test --fresh ./...'`
3. `go run ./scripts/mutants -check-apply modules/sqlmap`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:26 (Lexically bound with context providers at entry/tests) and known-reds.md:104 (with-at-entry 119 > 113: modules/sqlmap/sqlite x5+).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
