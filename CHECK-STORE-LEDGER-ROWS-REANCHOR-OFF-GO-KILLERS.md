Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-STORE-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS (branch ember/check-store-ledger-rows-reanchor-off-go-killers, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of these 19 rows of compiler/check/store/testdata/mutants.json names at least one Ergo killer of its own package (`compiler/check/store:law:<Law>` or `compiler/check/store:<TestName>`) and is killed fresh through it: self-import-layout-unread, objref-kind-shift-short, pool-row-unsorted, pool-row-keeps-repeats, instance-list-drops-origin, open-bit-misses-param, subst-skips-row-resort, canon-drops-origin, canon-row-in-local-order, canon-named-drops-path, view-context-reads-laws, declare-leaves-scope, type-keeps-func-name, instance-keyed-by-start, type-budget-meter-never-out, type-budget-meter-sticky-cleared, type-budget-subst-uncharged, type-budget-join-drops-order, type-budget-limit-ignores-nodes. Today their only killers are Go tests (internal/selfhostcheck:TestCompilerBindAgreesWithChecker, internal/selfhostcheck:TestCompilerStoreLawsRun), so the rows die with the Go tree. The mutant of a row does not change (same file, from, to): only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('compiler/check/store/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('self-import-layout-unread objref-kind-shift-short pool-row-unsorted pool-row-keeps-repeats instance-list-drops-origin open-bit-misses-param subst-skips-row-resort canon-drops-origin canon-row-in-local-order canon-named-drops-path view-context-reads-laws declare-leaves-scope type-keeps-func-name instance-keyed-by-start type-budget-meter-never-out type-budget-meter-sticky-cleared type-budget-subst-uncharged type-budget-join-drops-order type-budget-limit-ignores-nodes'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-check-store-re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(self-import-layout-unread|objref-kind-shift-short|pool-row-unsorted|pool-row-keeps-repeats|instance-list-drops-origin|open-bit-misses-param|subst-skips-row-resort|canon-drops-origin|canon-row-in-local-order|canon-named-drops-path|view-context-reads-laws|declare-leaves-scope|type-keeps-func-name|instance-keyed-by-start|type-budget-meter-never-out|type-budget-meter-sticky-cleared|type-budget-subst-uncharged|type-budget-join-drops-order|type-budget-limit-ignores-nodes)$' compiler/check/store 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN by the root on the base: every one of the 19 rows lists only Go killers (the Done's first clause prints their names and exits 1). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/store/testdata/mutants.json (the 19 rows named above: file, from, to, killers, anchor) and the package's existing laws (11 `law` declarations in compiler/check/store/*.ergo). The mutated files: compiler/check/store/ids.ergo, compiler/check/store/objects.ergo, compiler/check/store/pool.ergo, compiler/check/store/store.ergo. 2. For each row, find what the Go test saw: read the Go test named as its killer only far enough to know the behaviour the mutant breaks (most of these Go tests run the package against the Go implementation as an oracle, or just run the package's laws). 3. If an existing law of the package already kills the row (try it: put `compiler/check/store:law:<Law>` in killers and anchor.tests and run the row fresh), that is the whole change for the row. 4. If none does, write the law that states the broken behaviour directly, beside the declaration it is about (AGENTS.md: a law lives with its declaration, never in a laws file; helpers unexported beside it); prefer one law per behaviour that kills several rows over one law per row; a seeded property against a small reference model before a concrete case. 5. Keep a Go killer in the list beside the Ergo one where it still kills the row; drop a `regenerate` step that only served the Go route (`./scripts/linked`) when the Ergo killer needs none. 6. A row whose behaviour only exists as agreement with the Go checker (nothing to state without the oracle): leave it unchanged, name it under Left with the reason, and finish the others: N of M with an exact Left is a result. 7. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Read first
compiler/check/store/testdata/mutants.json; compiler/check/store/*.ergo (its laws); the Go tests named as killers (grep their names under internal/ and cmd/); AGENTS.md "Tests"

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time: change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
compiler/check/store/testdata/mutants.json, compiler/check/store/, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/store && ../bin/ergo fmt --check ./check/store'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/store'`
3. `go run ./scripts/mutants -check-apply compiler/check/store`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): the owner's goal of 2026-12-09T23:18Z (off Go completely) and the daily riff of 2026-12-10 (859 ledger rows of Ergo packages die with their Go killers): the rows keep guarding the same mutants after the Go tree goes.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
