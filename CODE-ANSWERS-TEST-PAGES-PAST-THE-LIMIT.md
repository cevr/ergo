Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CODE-ANSWERS-TEST-PAGES-PAST-THE-LIMIT (branch ember/code-answers-test-pages-past-the-limit, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
In cmd/ergo/code_test.go, `TestCodeAnswersAgreeWithTheTables` decodes `Next *int` (or `Next int` / `HasNext`) on paginated `references`, `calls`, and `reach` JSON responses and fetches subsequent `--offset <next> --limit 1000` pages until the full list is collected before comparing with the whole checker table, so symbols with >1,000 sites (such as `orchestrateapi.Rejected.Failure` with 2,852 sites on seed 1 in `examples/orchestrate/cmd/orchestrate`) pass instead of failing on a 1,000-item page truncation. Held by `TestCodePaginationCollectsAllPages` (testing multi-page collection at `--limit 2` against `--limit 1000`) and mutant row `code-test-stops-at-first-page`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'code-test-stops-at-first-page' -- cmd/ergo/testdata/mutants.json >/dev/null || { echo 'missing code-test-stops-at-first-page in cmd/ergo/testdata/mutants.json'; exit 1; }; } && go test -count=1 -run '^TestCodePaginationCollectsAllPages$' ./cmd/ergo
```
Red at the base: RAN & READ at base a7d3a2b95b: `cmd/ergo/code_test.go:248-250, 282-298, 330-352, 969-1010` queries `--limit 1000` once and ignores `next` in the JSON response (`known-reds.md` 2026-12-09T20:13:54Z: fails on `examples/orchestrate/cmd/orchestrate` `orchestrateapi.Rejected.Failure`: `total: 2852, next: 1000`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/code` (grep `"next"` or `MaxLimit` under `std/code/`) and `cmd/ergo/code_test.go:240-355, 965-1055` to verify the exact JSON field name (`"next"`, `*int`) and CLI flag (`--offset`) used by `ergo code references`, `calls`, and `reach`. 2. Extract reusable pagination helpers in `cmd/ergo/code_test.go` (e.g. `collectReferencesPages(t, tables, handle, limit, first *codeResult)`, `collectCallsPages(t, tables, handle, dir, limit, first *codeResult)`, `collectReachPages(t, tables, kind, limit, first *codeResult)`) that decode the initial batched page (`first` when non-nil) and, whenever `page.Next != nil` (`*page.Next > 0`), call `codeRunOn(t, tables, ..., "--limit", strconv.Itoa(limit), "--offset", strconv.Itoa(*page.Next))` in a loop appending `Sites` / `Hops` / `Reached`+`Discharges` until `page.Next == nil`. 3. Wire those three helpers into `TestCodeAnswersAgreeWithTheTables` at lines 280-298 (`references`), 330-352 (`calls`), and 969-1010 (`reach`) with `limit = 1000` (so symbols <= 1000 sites still use the single `codeRunBatch` call with zero extra queries, and symbols > 1000 sites page cleanly to the end!). 4. Add a fast in-process test `TestCodePaginationCollectsAllPages` (does NOT skip under `-short`, checks `testdata/code/reach/cmd/reach`, and asserts that `collectReferencesPages`, `collectCallsPages`, and `collectReachPages` with `limit = 1` or `limit = 2` produce the exact same slices as `limit = 1000` on symbols with >= 3 items!). Note: `mutants` passes `-short` to Go test killers by default unless full-tier, so having `TestCodePaginationCollectsAllPages` run in `-short` (<0.5s!) makes it an instant mutant killer! 5. Append mutant row `code-test-stops-at-first-page` in `cmd/ergo/testdata/mutants.json` (on `code_test.go` pagination loop `page.Next != nil` -> `false`, check whether `scripts/residue` `LedgerEditsApplyOnce` admits `_test.go` targets or if `cmd/ergo/testdata/mutants.json` already has test-helper or cmd/ergo rows — inspect `cmd/ergo/testdata/mutants.json` lines 1-60 first! If `LedgerEditsApplyOnce` forbids `*_test.go` targets in `mutants.json`, put the pagination collector helper in `cmd/ergo/code.go` and mutate `cmd/ergo/code.go`!).Wait — check `git grep '_test.go"' */testdata/mutants.json` first: yes, `internal/selfhostcheck/testdata/mutants.json` has `_test.go` rows! Still check `go run ./scripts/residue` in step 6! 6. Run `gofmt`, Done, and every accept line.

## Read first
cmd/ergo/code_test.go:240-355, 965-1055; cmd/ergo/testdata/mutants.json:1-60; std/code/*.ergo (around MaxLimit and --offset).

## Writable
cmd/ergo/code_test.go, cmd/ergo/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./cmd/ergo`
2. `go test -count=1 -run '^(TestCodePaginationCollectsAllPages|TestCodeCommand)' ./cmd/ergo`
3. `sh -c 'ERGO_CODE_SEED=1 ERGO_CODE_PROGRAM=testdata/code/reach/cmd/reach go test -count=1 -run "^TestCodeAnswersAgreeWithTheTables$" ./cmd/ergo'`
4. `go run ./scripts/mutants -check-apply cmd/ergo`
5. `m=$(mktemp /tmp/code-page-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 4GiB -run '^code-test-stops-at-first-page$' cmd/ergo 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:91 (Measured implementation evidence) and known-reds.md:79 ('UNIT OWED CODE-ANSWERS-TEST-PAGES-PAST-THE-LIMIT').

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
