Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-MATCH-PATTERN-QUALIFIER-RESOLVES-AGAINST-IMPORTS (branch ember/check-match-pattern-qualifier-resolves-against-imports, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
In `compiler/check`, a qualified pattern in a `match` arm (`case option.None:` or `case pkg.Variant{...}:`) whose qualifier `pkg` is not imported by that `.ergo` file is refused with diagnostic `S104` (`unknown name pkg`), even when another file in the same package imports `pkg` or when `Variant` matches an elided variant of the match subject's union, proved by law `UnimportedPatternQualifierIsRefused`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'UnimportedPatternQualifierIsRefused' -- compiler/check/ >/dev/null || { echo 'missing law UnimportedPatternQualifierIsRefused in compiler/check/'; exit 1; }; } && d=$(mktemp -d /tmp/eb-chkpat.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])UnimportedPatternQualifierIsRefused\$" ./check/expr' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?UnimportedPatternQualifierIsRefused([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: READ compiler/check/types/resolve.ergo:436-495 and compiler/check/expr/match_checks.ergo:1699-1710,1788-1802,2052-2068 at 838e044cd658a111277519302921092f33144d8d (confirming state.md:3925): (1) `resolve.ergo:481` falls back from file-scoped `importDep` to package-wide `store.Lookup(s, q)`, allowing a sibling file's `import option` to satisfy `option.None` in a file that did not import `option`; (2) when `resolvePatternTypeNode` returns `option.None` for an unimported qualifier `case option.None:`, `resolveHeadType` (`match_checks.ergo:1797`) returns `(0, subj, [], false)` without recording an `S104` diagnostic.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/check/types/resolve.ergo:436-495` (`headOf` on `KSelectorExpr`) and `compiler/check/expr/match_checks.ergo:1699-1711,1783-1805,2052-2086`. 2. Check why `resolve.ergo:481-485` looks up `Kind == "pkg"` in `store.Lookup(s, q)`: imports in Ergo are file-scoped (like Go), except in table/single-scope test fixtures that explicitly populate `pkg` decls without `e.p` imports — verify `compiler/check/types` tests so file-backed units require `importDep(s, e.p, e.deps, q)` (plus `q == "go"`), never leaking a sibling file's `import` into a file without it. 3. In `match_checks.ergo:1792-1801` (`resolveHeadType`), when `x` is a `KSelectorExpr` (or `KIndexExpr` / `KCompositeLit` over a `KSelectorExpr`) and `resolvePatternTypeNode` returns `option.None` because the qualifier identifier is not an import of `t.file`, emit the `S104` unknown-name `LookupDiag` on `se.X` (matching Stage 0's diagnostic for `case option.None:` without `import option`). 4. Add law `UnimportedPatternQualifierIsRefused` in `compiler/check/expr/value_refusals_test.ergo` testing both single-file and two-file packages (where file A imports `option` and file B does not, matching `Option[int]` with `case option.None:`), proving file B is refused with `S104` while file A checks cleanly. 5. Format with `bin/ergo fmt`, add `expr-pattern-unimported-qual-*` rows to `compiler/check/expr/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
compiler/check/types/resolve.ergo:412-495; compiler/check/expr/match_checks.ergo:1699-1810,2050-2090; compiler/check/expr/value_refusals_test.ergo:1-90.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. The refusal is a diagnostic the Go checker (internal/stage0/check) already gives for the same source, with the same code: say which code and show one source both refuse. A program the tree already holds that the new refusal rejects is a line in your hand-back (file, line), fixed only if it lies in your writable paths.

## Writable
compiler/check/types/resolve.ergo, compiler/check/expr/match_checks.ergo, compiler/check/expr/value_refusals_test.ergo, compiler/check/expr/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/types && ../bin/ergo lint ./check/expr && ../bin/ergo fmt --check ./check/types ./check/expr'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/types ./check/expr'`
3. `go run ./scripts/mutants -check-apply compiler/check/expr`
4. `m=$(mktemp /tmp/eb-chkpatm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^expr-pattern-unimported-qual-' compiler/check/expr 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 12-13 (never silently admit unbound names or unsupported forms) and NORTH_STAR.md line 79 (Guarantees: matching Go's file-scoped import floor).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
