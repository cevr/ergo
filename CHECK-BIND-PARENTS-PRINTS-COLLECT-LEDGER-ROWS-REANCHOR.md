Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-BIND-PARENTS-PRINTS-COLLECT-LEDGER-ROWS-REANCHOR (branch ember/check-bind-parents-prints-collect-ledger-rows-reanchor, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of these 15 rows of compiler/check/bind/testdata/mutants.json names at least one Ergo killer of its own package (compiler/check/bind:law:<Law> or compiler/check/bind:<TestName>) and is killed fresh through it: parent-written-overcounts, parent-base-dropped, rowof-first-file, child-start-shifted, print-kinds-only, print-sees-positions, print-semicolon-text, ifp-no-cut, ifp-cuts-generic, ifp-test-uncut, ifp-always-fp, ifp-body-kept, pattern-let-unprinted, bind-go-import-unread, r9-bind-go-alias-import. Today their only killers are Go tests under internal/selfhostcheck. The mutant of a row does not change (same file, from, to): only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('compiler/check/bind/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('parent-written-overcounts parent-base-dropped rowof-first-file child-start-shifted print-kinds-only print-sees-positions print-semicolon-text ifp-no-cut ifp-cuts-generic ifp-test-uncut ifp-always-fp ifp-body-kept pattern-let-unprinted bind-go-import-unread r9-bind-go-alias-import'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-bind1-re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(parent-written-overcounts|parent-base-dropped|rowof-first-file|child-start-shifted|print-kinds-only|print-sees-positions|print-semicolon-text|ifp-no-cut|ifp-cuts-generic|ifp-test-uncut|ifp-always-fp|ifp-body-kept|pattern-let-unprinted|bind-go-import-unread|r9-bind-go-alias-import)$' compiler/check/bind 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (a7d3a2b95b): all 15 rows in compiler/check/bind/testdata/mutants.json list only internal/selfhostcheck Go killers.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/bind/testdata/mutants.json for the 15 rows named in goal, and read existing laws in compiler/check/bind/{parents,prints,collect}.ergo (note TestCompilerBindLawsRun already killed several of these rows via Go, meaning existing laws in compiler/check/bind likely already kill them!). 2. First test whether existing laws in compiler/check/bind (parents.ergo, prints.ergo, collect.ergo) already kill each of the 15 rows by adding compiler/check/bind:law:<ExistingLaw> to killers (and anchor.tests if present) and running go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run ... compiler/check/bind. 3. For any row not yet killed by an existing law: in parents.ergo beside RowOf (line 41) / BuildParents (line 59) cover multi-file parent base offsets and child span starts (rowof-first-file, parent-base-dropped, parent-written-overcounts, child-start-shifted); in prints.ergo beside printsOf (line 19) / cutOf (line 97) cover interface fingerprint body cutting on non-generic vs generic funcs vs tests, token texts vs kinds/positions, and semicolon omission (print-*, ifp-*); in collect.ergo beside importOf (line 80) / Collect (line 135) cover 'import go' and aliased 'import go' collection plus top-level tuple/pattern 'let' printing (pattern-let-unprinted, bind-go-import-unread, r9-bind-go-alias-import). Do NOT touch bodies.ergo (owned by sibling units). 4. Keep Go killers beside the new Ergo killers; drop ./scripts/linked regenerate fields if present when no longer needed; run bin/ergo fmt on touched .ergo files and run Done and accept lines.

## Read first
compiler/check/bind/testdata/mutants.json; compiler/check/bind/parents.ergo:1-120; compiler/check/bind/prints.ergo:1-140; compiler/check/bind/collect.ergo:70-185; AGENTS.md "Tests"

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time (CHECK-BIND-SCOPE-AND-OVERLAY-LEDGER-ROWS-REANCHOR and CHECK-BIND-PATTERNS-AND-WALK-LEDGER-ROWS-REANCHOR (share compiler/check/bind/testdata/mutants.json on disjoint row names and compiler/ergo.cases; disjoint .ergo files)): change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
compiler/check/bind/testdata/mutants.json, compiler/check/bind/parents.ergo, compiler/check/bind/prints.ergo, compiler/check/bind/collect.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/bind && ../bin/ergo fmt --check ./check/bind'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/bind'`
3. `go run ./scripts/mutants -check-apply compiler/check/bind`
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
