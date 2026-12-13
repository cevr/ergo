Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LINT-COMPLEXITY-RATCHET (branch ember/lint-complexity-ratchet, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
`compiler/lint` parses named-function numeric ceilings (`<pkg>.<Func> <metric>=<ceiling>` or TSV ratchet entries) that fail when a ratcheted function's metric grows above its ceiling or when an unratcheted function exceeds the default ceiling, flags stale entries whose measured metric fell below their recorded ceiling (shrink-only), and honours `mode advisory` headers (printing warnings while exiting 0 until flipped to `mode enforce`).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q 'mode advisory' -- compiler/lint || { echo 'missing complexity ratchet mode advisory in compiler/lint'; exit 1; }; } && t=$(mktemp /tmp/lint-ratchet-law.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "ComplexityRatchet" ./lint' > "$t" 2>&1; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*ComplexityRatchet[A-Za-z0-9_]*([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; } && m=$(mktemp /tmp/lint-ratchet-mut.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^lint-complexity-ratchet-' compiler/lint 2>&1 | tee "$m"; ! grep -q -E '^(survived|invalid|hung|unjudged)' "$m" && [ "$(grep -c '^killed ' "$m")" -ge 2 ]; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-l (9c43e05c0b): `{ git grep -q 'mode advisory' -- compiler/lint || { echo 'missing complexity ratchet mode advisory in compiler/lint'; exit 1; }; }` -> exit 1 (`missing complexity ratchet mode advisory in compiler/lint`). READ `compiler/lint/*.ergo` (existing site ratchet loader) and `research/SWARM-MAX-1210/A/units.json` (`LINT-COMPLEXITY-RATCHET`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/lint/*.ergo` (how `.ratchet` files are currently parsed and checked, plus the cognitive/NPath/nesting/traversal rules from `685fb227b3`) and `compiler/cmd/ergo/lint_cmd.ergo`. NEAREST EXISTING: `compiler/lint`'s `.ratchet` loader (`internal/selfhostcheck/testdata/*.ratchet`); why extend there: complexity ratchets share the exact `.ratchet` discovery and exit-status pipeline rather than adding a parallel config file format. 2. HOOKS: `compiler/lint` ratchet parser/evaluator and `compiler/cmd/ergo/lint_cmd.ergo` exit-code evaluation. Support an optional `mode advisory` / `mode enforce` header line in `.ratchet` files and per-function numeric ceiling rows (`<file-or-pkg>:<FuncName>	<ceiling>`) for complexity rules (`cognitive-complexity`, `npath-complexity`, `nesting-depth`, `traversal-depth`): (a) measured > recorded ceiling (or unratcheted > rule threshold) emits a violation; (b) measured < recorded ceiling (or function deleted) emits a shrink-needed finding so ceilings only ratchet downward; (c) under `mode advisory`, findings are printed as advisory warnings without failing `ergo lint`'s exit status, whereas `mode enforce` (default) exits non-zero. CALLERS: `compiler/lint` rule runner and `compiler/cmd/ergo/lint_cmd.ergo`. 3. Add Ergo laws `ComplexityRatchetRefusesGrowthAndStaleCeiling` and `ComplexityRatchetAdvisoryPrintsWithoutFailing` in `compiler/lint`, plus ledger rows `lint-complexity-ratchet-growth` and `lint-complexity-ratchet-advisory` in `compiler/lint/testdata/mutants.json` killed fresh by them. Run `../bin/ergo fmt`, commit, and run `go run ./scripts/residue` after the commit.

## Read first
compiler/lint, compiler/cmd/ergo/lint_cmd.ergo, internal/selfhostcheck/lint_ceiling_test.go

## From the root
Known reds at this base (main 518), not yours; say "same at the base" and go on: (1) go run ./scripts/residue exits 1 on LedgerEditsApplyOnce for two std/explore rows of internal/residue/testdata/ledger-drift.txt; (2) TestStdExternCallersHoldAuthority fails on fs.linkLawFolder and fs.linkLawCrossDevice; (3) the examples runner and TestRepoLayoutIsClean fail on "examples/limiter: unexpected limits/limitsrpc/testdata/mutants.json"; (4) TestStdGoShareOnlyFalls fails on json.allocsPerRun and slices.allocsPerRun. Each has its fix in the rolling tree or running on the Linux host. Also: "ergo lint A B" exits 2 for two paths at this base: lint one path at a time. A row whose only measure is a cost (allocations, instructions) keeps its Go killer (ruling 35): name it in the request, do not move it.

## Writable
compiler/lint, compiler/cmd/ergo/lint_cmd.ergo, compiler/ergo.laws, compiler/native.laws. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo check --strict --fresh ./lint ./cmd/ergo && ../bin/ergo lint ./lint && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./lint ./cmd/ergo && ../bin/ergo test --fresh ./lint'`
2. `go run ./scripts/mutants -check-apply compiler/lint`
3. `m=$(mktemp /tmp/lint-ratchet-acc.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^lint-complexity-ratchet-' compiler/lint 2>&1 | tee "$m"; ! grep -q -E '^(survived|invalid|hung|unjudged)' "$m" && [ "$(grep -c '^killed ' "$m")" -ge 2 ]; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Shrink-only named-function numeric ratchets and `mode advisory` work end-to-end in `compiler/lint`; existing `.ratchet` files remain 100% compatible; laws and `lint-complexity-ratchet-*` mutants pass; `ergo fmt --check` and post-commit `go run ./scripts/residue` exit 0.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
