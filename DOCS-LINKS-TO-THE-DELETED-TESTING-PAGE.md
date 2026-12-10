Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# DOCS-LINKS-TO-THE-DELETED-TESTING-PAGE (branch ember/docs-links-to-the-deleted-testing-page, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Every relative Markdown link in `docs/*.md`, `docs/spec/*.md`, `docs/specs/**/*.md`, and `docs/research/traceability.md` resolves to a tracked path in the tree (or an archive URL for retired historical files), and `internal/residue.TopLevelDocLinksResolve` dynamically checks every git-tracked `.md` file under `docs/` outside `docs/research/` (plus `docs/research/traceability.md`) with zero skip list.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -F 'testing.md)' -- docs/decisions.md docs/spec/ >/dev/null || { echo 'dangling testing.md links remain in docs/decisions.md or docs/spec/'; exit 1; }; } && { ! git grep -F '2026-10-27-traceability.md)' -- docs/why.md docs/research/traceability.md >/dev/null || { echo 'dangling 2026-10-27-traceability.md links remain in docs/why.md or docs/research/traceability.md'; exit 1; }; } && { grep -F 'docs/spec/' internal/residue/docs.go >/dev/null || { echo 'TopLevelDocLinksResolve in internal/residue/docs.go does not cover docs/spec/'; exit 1; }; } && t=$(mktemp /tmp/gf-doclinks.XXXXXX) && { go test -count=1 -v -timeout 30m -run '^Test(TopLevelDocLinksResolve|Residue)$' ./internal/residue 2>&1 | tee "$t" && grep -E '^--- PASS: TestTopLevelDocLinksResolve ' "$t" && grep -E '^--- PASS: TestResidue ' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'testing\.md' -- docs/decisions.md docs/spec/` prints 6 dangling links (`docs/decisions.md:101,438`, `docs/spec/build.md:56,89`, `docs/spec/support.md:13`, `docs/spec/types.md:352`), plus 13 more dangling relative links in `docs/decisions.md:292,694,765,821,833,839,847,873`, `docs/specs/native-backend/architecture.md:65`, `docs/why.md:196`, and `docs/research/traceability.md:39,197`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read commit c5c24fa53 (`git show c5c24fa53`) and internal/residue/docs.go:290-335, internal/residue/docs_test.go:154-205, internal/residue/rules.go:50-65. 2. Fix all 19 dangling relative links across the 7 doc files: (a) `docs/spec/build.md:56,89` (`../testing.md` -> `runtime.md#tests`), `docs/spec/support.md:13` and `docs/spec/types.md:352` (`../testing.md#check-time-evaluation` -> `types.md#laws` or `../tooling.md`); (b) `docs/decisions.md:101,438` (`testing.md...` -> `spec/runtime.md#tests` or pinned archive `https://github.com/cevr/ergo/blob/838e044cd658a111277519302921092f33144d8d/docs/testing.md`), `:292` (`../internal/sketch/std/testdata/std-copy.txt` -> `../internal/stage0/stdlib/testdata/std-go-share.txt`), `:873` (`runtime.md` -> `spec/runtime.md`), and `:694,765,821,833,839,847` (retired previews/specs -> `https://github.com/cevr/ergo/blob/3a8c5c31035cda68e1e4cb6904f962d6468241f2/docs/<relpath>`, verified present at `3a8c5c3103`); (c) `docs/why.md:196` and `docs/research/traceability.md:39,197` (`...previews/2026-10-27-traceability.md` -> `https://github.com/cevr/ergo/blob/3a8c5c31035cda68e1e4cb6904f962d6468241f2/docs/previews/2026-10-27-traceability.md`); (d) `docs/specs/native-backend/architecture.md:65` (`../../../compiler/ir/ir.ergo` and `../../../compiler/ir` -> `https://github.com/cevr/ergo/blob/20d6b70578cc9c4494cd60fb85829e4c1fb5e1c4/compiler/ir/ir.ergo` and `.../compiler/ir`, noting IR was retired by NB2). 3. In `internal/residue/docs.go:293-330`, replace the 4-element `topLevelDocFiles` slice with a helper `checkedDocLinkFiles(gitFiles)` selecting every tracked `.md` file under `docs/` (`docs/*.md`, `docs/spec/*.md`, `docs/specs/**/*.md`, `docs/receipts/**/*.md` if any — verify zero broken links first!) excluding `docs/research/` except `docs/research/traceability.md`, and update `internal/residue/rules.go:57` `Inputs` (`"docs/"`). 4. Extend `TestTopLevelDocLinksResolve` in `internal/residue/docs_test.go` with a case asserting a broken relative link in `docs/spec/types.md` or `docs/specs/native-backend/architecture.md` is caught, and add mutant row `residue-doclinks-skips-spec-subdirs` in `internal/residue/testdata/mutants.json` (keeping all 5 existing `residue-doclinks-*` rows killed). 5. Run `done_cmd` and all `accept_cmds`.

## Read first
internal/residue/docs.go:290-335; internal/residue/docs_test.go:154-205; internal/residue/rules.go:50-65; docs/decisions.md:98-105, 290-296, 435-442, 690-876; docs/spec/build.md:52-92; docs/spec/support.md:10-18; docs/spec/types.md:348-356; docs/specs/native-backend/architecture.md:60-70; docs/why.md:193-200; docs/research/traceability.md:36-42, 194-200.

## Writable
docs/decisions.md, docs/spec/build.md, docs/spec/support.md, docs/spec/types.md, docs/specs/native-backend/architecture.md, docs/why.md, docs/research/traceability.md, internal/residue/docs.go, internal/residue/docs_test.go, internal/residue/rules.go, internal/residue/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./internal/residue/...`
2. `t=$(mktemp /tmp/gf-doclinks-acc.XXXXXX) && go test -count=1 -v -timeout 30m ./internal/residue 2>&1 | tee "$t" && grep -E '^ok[[:space:]]+github.com/cevr/ergo/internal/residue' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply internal/residue`
4. `m=$(mktemp /tmp/gf-doclinks-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^residue-doclinks-' internal/residue 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): AGENTS.md (code and checked rules are authority, never dangling prose) and state.md:4045, 4181 (DOCS-LINKS-TO-THE-DELETED-TESTING-PAGE + DOCS-WHY-AND-TRACEABILITY-PREVIEW-LINK).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
