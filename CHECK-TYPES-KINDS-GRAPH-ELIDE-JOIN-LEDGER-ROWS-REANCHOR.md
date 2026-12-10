Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-TYPES-KINDS-GRAPH-ELIDE-JOIN-LEDGER-ROWS-REANCHOR (branch ember/check-types-kinds-graph-elide-join-ledger-rows-reanchor, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of these 21 rows of compiler/check/types/testdata/mutants.json names at least one Ergo killer of compiler/ (compiler/check/types:law:<Law> or an existing Ergo test spelled DIR:TestName, or the mutated declaration's own compiler package law where a row mutates an imported compiler file) and is killed fresh through it: option-one-self-2-open-context-refused, option-one-self-2-foreign-variant-dropped, option-one-self-2-same-origin-ignored, option-one-self-2-local-variant-all-params, generic-instance-no-variants, generic-join-unbound, find-without-path-halving, union-drops-seen, fn-slot-kinds-ignored, conflict-slot-walked-as-conflict, ext-kinds-ignored, or-leaves-left-only, linkhead-off, lone-arg-not-walked, fn-conflict-ignored, needs-as-type, fails-as-type, include-walked, gen-side-first, error-in-type-not-collapsed, unconstrained-defaults-errors. Today their only killers are Go tests. The mutant of an applicable row does not change: only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('compiler/check/types/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('option-one-self-2-open-context-refused option-one-self-2-foreign-variant-dropped option-one-self-2-same-origin-ignored option-one-self-2-local-variant-all-params generic-instance-no-variants generic-join-unbound find-without-path-halving union-drops-seen fn-slot-kinds-ignored conflict-slot-walked-as-conflict ext-kinds-ignored or-leaves-left-only linkhead-off lone-arg-not-walked fn-conflict-ignored needs-as-type fails-as-type include-walked gen-side-first error-in-type-not-collapsed unconstrained-defaults-errors'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-typ1-re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(option-one-self-2-open-context-refused|option-one-self-2-foreign-variant-dropped|option-one-self-2-same-origin-ignored|option-one-self-2-local-variant-all-params|generic-instance-no-variants|generic-join-unbound|find-without-path-halving|union-drops-seen|fn-slot-kinds-ignored|conflict-slot-walked-as-conflict|ext-kinds-ignored|or-leaves-left-only|linkhead-off|lone-arg-not-walked|fn-conflict-ignored|needs-as-type|fails-as-type|include-walked|gen-side-first|error-in-type-not-collapsed|unconstrained-defaults-errors)$' compiler/check/types 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (a7d3a2b95b): all 21 named rows in compiler/check/types/testdata/mutants.json list only Go test killers.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/types/testdata/mutants.json for the 18 named rows across kinds.ergo:49-440 (find, union, slotKinds, orLeaves, linkHead, index, walk, genSide, class), elide.ergo (Elided, localVariant), and join.ergo (Variants, bindArgs). 2. Test existing laws in compiler/check/types first. 3. Add laws beside those declarations (keeping kinds.ergo edits strictly in lines 45-442 so sibling CHECK-TYPES-SOLVE-KINDS-AND-CLAIMS-LEDGER-ROWS-REANCHOR merges cleanly on lines 443-860). 4. Update killers, run bin/ergo fmt, Done, and accept lines.

## Read first
compiler/check/types/testdata/mutants.json; compiler/check/types/kinds.ergo:45-442; compiler/check/types/elide.ergo; compiler/check/types/join.ergo

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time (CHECK-TYPES-SOLVE-KINDS-AND-CLAIMS-LEDGER-ROWS-REANCHOR, CHECK-TYPES-RECORDS-PORT-LOAD-AND-DUMP-LEDGER-ROWS-REANCHOR, CHECK-TYPES-RESOLVE-HEADS-AND-UNIONS-LEDGER-ROWS-REANCHOR, CHECK-TYPES-RESOLVE-SIGNATURES-AND-TEXT-LEDGER-ROWS-REANCHOR (share compiler/check/types/testdata/mutants.json on disjoint rows and compiler/ergo.cases; places laws in kinds.ergo lines 49-440 beside find/union/slotKinds/orLeaves/linkHead/index/walk/genSide/class, plus elide.ergo and join.ergo)): change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
compiler/check/types/testdata/mutants.json, compiler/check/types/kinds.ergo, compiler/check/types/elide.ergo, compiler/check/types/join.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/types && ../bin/ergo fmt --check ./check/types'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/types'`
3. `go run ./scripts/mutants -check-apply compiler/check/types`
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
