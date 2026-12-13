Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-METRICS-TABLE (branch ember/lint-metrics-table, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
`ergo lint metrics [PATH...] [--json] [--diff[=REV]]` computes and prints a deterministic worst-first per-function complexity table (`cognitive`, `npath`, `nesting`, `traversal`, `params`, `lines`, `package`, `func`, `file:line`) in human-aligned text or `--json`, with `--diff[=REV]` showing per-function metric deltas against `REV` (`HEAD` when omitted).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q '"metrics"' -- compiler/cmd/ergo/lint_cmd.ergo compiler/lint || { echo 'missing ergo lint metrics subcommand'; exit 1; }; } && d=$(mktemp -d /tmp/lint-metrics.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo build -o "$1/ergo-self" ./cmd/ergo && "$1/ergo-self" lint metrics --json ./lint > "$1/m.json" && "$1/ergo-self" lint metrics ./lint > "$1/m.txt"' sh "$d"; jq -e 'type == "array" and length > 0 and (.[0] | has("cognitive") and has("npath") and has("nesting") and has("traversal") and has("lines") and has("func")) and (.[0].cognitive >= .[-1].cognitive)' "$d/m.json" >/dev/null && grep -q 'cognitive' "$d/m.txt"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; } && t=$(mktemp /tmp/lint-metrics-law.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "MetricsTable" ./lint' > "$t" 2>&1; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*MetricsTable[A-Za-z0-9_]*([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-l (9c43e05c0b): `{ git grep -q '"metrics"' -- compiler/cmd/ergo/lint_cmd.ergo compiler/lint || { echo 'missing ergo lint metrics subcommand'; exit 1; }; }` -> exit 1 (`missing ergo lint metrics subcommand`). READ `research/LINT-QUALITY-1209/{owner.md,notes.md}`, `research/SWARM-MAX-1210/A/units.json` (`LINT-METRICS-TABLE`), `compiler/lint/*.ergo` (cognitive/NPath/nesting/traversal analyzers landed in `685fb227b3`), and `compiler/cmd/ergo/lint_cmd.ergo`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/lint/*.ergo` (especially the cognitive complexity, NPath, nesting, and traversal-depth visitors landed by `LINT-NPATH-NESTING-AND-TRAVERSAL-DEPTH` `685fb227b3`) and `compiler/cmd/ergo/lint_cmd.ergo`. NEAREST EXISTING: `compiler/lint` complexity visitors and `compiler/cmd/ergo/lint_cmd.ergo`; why there: `ergo lint metrics` exposes the existing per-function metrics as a sortable table without inventing a second metrics parser. 2. HOOKS: `compiler/cmd/ergo/lint_cmd.ergo` (when first positional argument is `"metrics"`, parse `[--json]`, `[--diff[=REV]]`, and `[PATH...]`) and `compiler/lint` (`FuncMetrics` collector + deterministic sort by `(cognitive desc, npath desc, nesting desc, traversal desc, lines desc, file asc, line asc)` + `--diff` delta computation against `git show REV:<path>` parsed in memory). CALLERS: `compiler/cmd/ergo/lint_cmd.ergo` (`ergo lint metrics`) and `LINT-COMPLEXITY-RATCHET`. 3. Add Ergo laws `MetricsTableSortsWorstFirst` and `MetricsTableDiffIsZeroOnIdenticalSource` in `compiler/lint`, plus ledger rows `lint-metrics-sort-order` and `lint-metrics-diff-delta` in `compiler/lint/testdata/mutants.json` killed fresh by them. Document `ergo lint metrics` briefly in `docs/tooling.md`. Run `../bin/ergo fmt`, commit, and run `go run ./scripts/residue` after the commit.

## Read first
compiler/lint, compiler/cmd/ergo/lint_cmd.ergo, docs/tooling.md

## From the root
Known reds at this base (main 518), not yours; say "same at the base" and go on: (1) go run ./scripts/residue exits 1 on LedgerEditsApplyOnce for two std/explore rows of internal/residue/testdata/ledger-drift.txt; (2) TestStdExternCallersHoldAuthority fails on fs.linkLawFolder and fs.linkLawCrossDevice; (3) the examples runner and TestRepoLayoutIsClean fail on "examples/limiter: unexpected limits/limitsrpc/testdata/mutants.json"; (4) TestStdGoShareOnlyFalls fails on json.allocsPerRun and slices.allocsPerRun. Each has its fix in the rolling tree or running on the Linux host. Also: "ergo lint A B" exits 2 for two paths at this base: lint one path at a time. A row whose only measure is a cost (allocations, instructions) keeps its Go killer (ruling 35): name it in the request, do not move it.

## Writable
compiler/lint, compiler/cmd/ergo/lint_cmd.ergo, compiler/ergo.laws, compiler/native.laws, docs/tooling.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo check --strict --fresh ./lint ./cmd/ergo && ../bin/ergo lint ./lint && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./lint ./cmd/ergo && ../bin/ergo test --fresh ./lint'`
2. `go run ./scripts/mutants -check-apply compiler/lint`
3. `m=$(mktemp /tmp/lint-metrics-acc.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^lint-metrics-' compiler/lint 2>&1 | tee "$m"; ! grep -q -E '^(survived|invalid|hung|unjudged)' "$m" && [ "$(grep -c '^killed ' "$m")" -ge 2 ]; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): `ergo lint metrics` outputs deterministic worst-first text and `--json` tables and `--diff` deltas using existing `compiler/lint` metric collectors; laws and `lint-metrics-*` mutants pass; `ergo fmt --check` and post-commit `go run ./scripts/residue` exit 0.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
