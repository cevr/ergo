Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WORKSPLIT-WIRE-IS-HELD-EQUAL-TO-WORK-LANGUAGE (branch ember/worksplit-wire-is-held-equal-to-work-language, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
`compiler/hygiene` enforces (via `ergo verify hygiene` in `compiler/cmd/ergo/hygiene_cmd.ergo:CheckRepoHygiene`, with zero new `.go` files!) that the 13 shared wire type declarations of `compiler/worksplit/{wire.ergo,split.ergo}` and `modules/work/work/{language.ergo,plugin.ergo}` have identical normalized AST/field/variant shapes, and a law in `compiler/hygiene` proves that editing one field, type, or variant on either side alone fails the check.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q 'worksplit' -- compiler/hygiene || { echo 'worksplit check missing from compiler/hygiene'; exit 1; }; } && d=$(mktemp -d /tmp/wsplit-done.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])WorksplitWireMatchesWorkLanguage\$" ./hygiene' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*WorksplitWireMatchesWorkLanguage([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: READ in /workspaces/.work/ergo/plan-h (bd51a4b560) and `2026-12-11-harmony.md:22,42`: `compiler/worksplit/wire.ergo` (and `split.ergo`) restate 13 wire types of `modules/work/work/{language.ergo,plugin.ergo}` because `compiler/` does not import `modules/work`, and today editing a field name, field type, or union variant on one side alone passes every test and hygiene check silently (`git grep -n 'worksplit' -- compiler/hygiene` -> exit 1).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
RULES OF 2026-12-11: `no new .go file under internal/residue; a new residue rule is written in compiler/hygiene`. HOOK: `CheckRepoHygiene` in `compiler/cmd/ergo/hygiene_cmd.ergo` and `compiler/hygiene/hygiene.ergo`. 1. Read `compiler/worksplit/wire.ergo`, `compiler/worksplit/split.ergo`, `modules/work/work/language.ergo`, `modules/work/work/plugin.ergo`, `compiler/hygiene/hygiene.ergo`, and `compiler/cmd/ergo/hygiene_cmd.ergo`. 2. Identify all 13 wire types shared between `compiler/worksplit` and `modules/work/work` (check whether any field/comment/type already drifted on `bd51a4b560` and align `compiler/worksplit/wire.ergo` if needed). 3. Write `CheckWorksplitWire(worksplitFiles, workFiles)` in `compiler/hygiene/worksplit_wire.ergo` using `compiler/syntax.Parse`: extract type declarations (`KTypeDecl`: record fields in order with exact field names and wire type spellings, and union variants in order) for the shared wire type set on both sides, reporting a finding if any shared type is missing from either side or differs in kind, field name, field type, or variant list (and refusing a new `wire` type in `compiler/worksplit/wire.ergo` that has no counterpart in `modules/work/work`). Wire it into `compiler/cmd/ergo/hygiene_cmd.ergo` (`ergo verify hygiene`). 4. Write `law WorksplitWireMatchesWorkLanguage(seed int)` in `compiler/hygiene/worksplit_wire.ergo` verifying (a) the real/canonical 13-type pair passes with 0 findings, and (b) drawn single-field-name, field-type, field-order, missing-type, and variant mutations on one side alone always produce a finding! Add ledger rows `hygiene-worksplit-wire-*` in `compiler/hygiene/testdata/mutants.json`, run `ergo fmt`, and judge fresh.

## Read first
compiler/worksplit/wire.ergo, compiler/worksplit/split.ergo, modules/work/work/language.ergo, modules/work/work/plugin.ergo, compiler/hygiene/hygiene.ergo, compiler/cmd/ergo/hygiene_cmd.ergo

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
compiler/hygiene/worksplit_wire.ergo, compiler/hygiene/hygiene.ergo, compiler/hygiene/testdata/mutants.json, compiler/cmd/ergo/hygiene_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/worksplit/wire.ergo, compiler/worksplit/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./hygiene ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene ./worksplit ./cmd/ergo'`
3. `./bin/ergo verify hygiene`
4. `go run ./scripts/mutants -check-apply compiler/hygiene compiler/cmd/ergo compiler/worksplit`
5. `m=$(mktemp /tmp/wsplit-mut.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-worksplit-wire-' compiler/hygiene 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Zero `.go` files touched; `ergo verify hygiene` runs the worksplit/work wire equality check and passes on the tree; `WorksplitWireMatchesWorkLanguage` catches drawn single-field/variant/type edits on either side; `hygiene-worksplit-wire-*` rows killed fresh.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
