Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-ROWS-PASS-BODY-AND-WALK-LEDGER-ROWS-REANCHOR (branch ember/check-rows-pass-body-and-walk-ledger-rows-reanchor, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of these 19 rows of compiler/check/rows/testdata/mutants.json names at least one Ergo killer of compiler/ (compiler/check/rows:law:<Law> or an existing Ergo test spelled DIR:TestName, or the mutated declaration's own compiler package law where a row mutates an imported compiler file) and is killed fresh through it: rows-capability-receiver-free, type-budget-rows-ignores-pool-spent, r8-with-laws, type-budget-rows-cascades-after, type-budget-rows-drops-s108, type-budget-rows-body-cascades, rows-test-skipped, holes-rows-law-unreported, r4-rows-wired-simple, rows-tail-not-escaping, holes-rows-law-tail-in-literal, holes-rows-unit-error-value, holes-rows-own-result-is-failure, rows-error-value-kept, rows-literal-skipped, r9-lit-infallible, rows-try-not-counted, r7-block-infallible, rows-return-not-escaping. Today their only killers are Go tests. The mutant of an applicable row does not change: only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('compiler/check/rows/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('rows-capability-receiver-free type-budget-rows-ignores-pool-spent r8-with-laws type-budget-rows-cascades-after type-budget-rows-drops-s108 type-budget-rows-body-cascades rows-test-skipped holes-rows-law-unreported r4-rows-wired-simple rows-tail-not-escaping holes-rows-law-tail-in-literal holes-rows-unit-error-value holes-rows-own-result-is-failure rows-error-value-kept rows-literal-skipped r9-lit-infallible rows-try-not-counted r7-block-infallible rows-return-not-escaping'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-rows3-re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(rows-capability-receiver-free|type-budget-rows-ignores-pool-spent|r8-with-laws|type-budget-rows-cascades-after|type-budget-rows-drops-s108|type-budget-rows-body-cascades|rows-test-skipped|holes-rows-law-unreported|r4-rows-wired-simple|rows-tail-not-escaping|holes-rows-law-tail-in-literal|holes-rows-unit-error-value|holes-rows-own-result-is-failure|rows-error-value-kept|rows-literal-skipped|r9-lit-infallible|rows-try-not-counted|r7-block-infallible|rows-return-not-escaping)$' compiler/check/rows 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (a7d3a2b95b): all 19 named rows in compiler/check/rows/testdata/mutants.json list only Go test killers.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/rows/testdata/mutants.json for the 19 named rows in compiler/check/rows/rows.ergo lines 266-900 (rowsPass, checkBody, simple, body, valueAt, errorValue, walk). 2. Test existing laws in compiler/check/rows first. 3. Write laws in compiler/check/rows/rows.ergo ONLY within lines 266-915 beside rowsPass, checkBody, errorValue, and walk covering row obligation checking on bodies, error value unpacking, and expression walking. 4. Add compiler/check/rows:law:<Law> to killers on each row, run bin/ergo fmt, Done, and accept lines.

## Read first
compiler/check/rows/testdata/mutants.json; compiler/check/rows/rows.ergo:265-915; AGENTS.md "Tests"

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time (CHECK-ROWS-STALE-AND-AUX-LEDGER-ROWS-REANCHOR, CHECK-ROWS-CLAUSE-CONTEXT-WITHFACTS-LEDGER-ROWS-REANCHOR, CHECK-ROWS-CALL-CATCH-AND-CHARGE-LEDGER-ROWS-REANCHOR (share compiler/check/rows/testdata/mutants.json on disjoint rows and compiler/ergo.cases; places laws in compiler/check/rows/rows.ergo lines 266-910 beside rowsPass/checkBody/simple/body/valueAt/errorValue/walk; sibling places laws in lines 975-1410)): change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
compiler/check/rows/testdata/mutants.json, compiler/check/rows/rows.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/rows && ../bin/ergo fmt --check ./check/rows'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/rows'`
3. `go run ./scripts/mutants -check-apply -run '^(rows-capability-receiver-free|type-budget-rows-ignores-pool-spent|r8-with-laws|type-budget-rows-cascades-after|type-budget-rows-drops-s108|type-budget-rows-body-cascades|rows-test-skipped|holes-rows-law-unreported|r4-rows-wired-simple|rows-tail-not-escaping|holes-rows-law-tail-in-literal|holes-rows-unit-error-value|holes-rows-own-result-is-failure|rows-error-value-kept|rows-literal-skipped|r9-lit-infallible|rows-try-not-counted|r7-block-infallible|rows-return-not-escaping)$' compiler/check/rows`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): the owner's goal of 2026-12-09T23:18Z (off Go completely) and the daily riff of 2026-12-10 (ledger rows of Ergo packages whose only killers are Go tests or Go-run examples harnesses die when the Go tree goes): re-anchoring on Ergo laws keeps every mutant guarded natively.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
