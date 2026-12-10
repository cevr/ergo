Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CHECK-EXPR-WIRE-AND-REACHED-HELPERS-LEDGER-ROWS-REANCHOR (branch ember/check-expr-wire-and-reached-helpers-ledger-rows-reanchor, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Each of these 14 rows of compiler/check/expr/testdata/mutants.json names at least one Ergo killer of compiler/ (compiler/check/expr:law:<Law> or an existing Ergo test spelled DIR:TestName, or the mutated declaration's own compiler package law where a row mutates an imported compiler file) and is killed fresh through it: r4-wired-notuse, r4-wired-call, r4-wire-param, r4-wire-option, wire-refined-satisfied, wire-pair-row-dropped, wire-empty-record-missing, wire-union-tag-dropped, r3-wire-reason-silenced, row-in-type-bound, r12-typeat-dep-copy, subst-nests-rows, basic-ordinal-any-kind, port-sig-rows-swapped. Today their only killers are Go tests. The mutant of an applicable row does not change: only what kills it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('compiler/check/expr/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; want=set('r4-wired-notuse r4-wired-call r4-wire-param r4-wire-option wire-refined-satisfied wire-pair-row-dropped wire-empty-record-missing wire-union-tag-dropped r3-wire-reason-silenced row-in-type-bound r12-typeat-dep-copy subst-nests-rows basic-ordinal-any-kind port-sig-rows-swapped'.split()); bad=[r['name'] for r in rows if r['name'] in want and not any((':law:' in k or (k.split(':')[0]!='examples' and not k.split(':')[0].startswith(('internal/','cmd/','scripts/','runtime')))) for k in r['killers'])]; print('rows with no Ergo killer: '+' '.join(bad)) if bad else None; sys.exit(1 if bad else 0)" && m=$(mktemp /tmp/gf-expr14-re.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(r4-wired-notuse|r4-wired-call|r4-wire-param|r4-wire-option|wire-refined-satisfied|wire-pair-row-dropped|wire-empty-record-missing|wire-union-tag-dropped|r3-wire-reason-silenced|row-in-type-bound|r12-typeat-dep-copy|subst-nests-rows|basic-ordinal-any-kind|port-sig-rows-swapped)$' compiler/check/expr 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"
```
Red at the base: RAN in the lane (a7d3a2b95b): all 14 named rows in compiler/check/expr/testdata/mutants.json list only Go test killers.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/expr/testdata/mutants.json for the 14 rows: 8 in wire.ergo (isBuiltin, wiredCall, wireEach), 1 in wire_reason.ergo (WireReasonNamed), and 5 cross-package check/* rows stored in check/expr's ledger (row-in-type-bound in infer/unify.ergo:250, r12-typeat-dep-copy in load/program.ergo:555, subst-nests-rows in store/pool.ergo:368, basic-ordinal-any-kind in store/store.ergo:260, port-sig-rows-swapped in types/port.ergo:99). 2. Notice all 5 cross-package rows were killed by TestCompilerExprAgreesWithChecker / TestCheckLoadSharesInterfaces because check/expr exercises them! Place laws in wire.ergo and wire_reason.ergo (or check existing laws in check/expr, check/infer, check/load, check/store, check/types—any compiler/<subpkg>:law:<Law> killer works without editing those other subpackages' .ergo files if an existing law kills them, or add check/expr laws exercising row bounds, nested row substitution, BasicOrdinal comparisons, and Port signatures inside wire.ergo / wire_reason.ergo!). 3. Update killers, run bin/ergo fmt, Done, and accept lines.

## Read first
compiler/check/expr/testdata/mutants.json; compiler/check/expr/wire.ergo; compiler/check/expr/wire_reason.ergo; compiler/check/infer/unify.ergo:220-260; compiler/check/store/pool.ergo:350-380; compiler/check/types/port.ergo:85-115

## From the root
Other lanes may add rows at the END of this ledger and laws elsewhere in this package at the same time (CHECK-EXPR-ASSIGN-TYPES-CONVS-AND-OPS-LEDGER-ROWS-REANCHOR, CHECK-EXPR-ASSIGN-CONSTRAINTS-AND-TYPE-MODES-LEDGER-ROWS-REANCHOR, CHECK-EXPR-CALL-DISPATCH-AND-BLOCKS-LEDGER-ROWS-REANCHOR, CHECK-EXPR-CALL-GENERICS-AND-ARGS-LEDGER-ROWS-REANCHOR, CHECK-EXPR-CALL-COMPOSITES-AND-SELECTORS-LEDGER-ROWS-REANCHOR, CHECK-EXPR-TYPER-INIT-PATTERNS-AND-FUNCLIT-LEDGER-ROWS-REANCHOR, CHECK-EXPR-TYPER-STMTS-LETS-AND-RANGES-LEDGER-ROWS-REANCHOR, CHECK-EXPR-TYPER-CONSTS-AND-EXPRTYPE-LEDGER-ROWS-REANCHOR, CHECK-EXPR-TYPER-INDEX-IDENT-AND-VALUES-LEDGER-ROWS-REANCHOR, CHECK-EXPR-MATCH-AND-CONTROL-LEDGER-ROWS-REANCHOR): change only the killers and anchors of your rows, add a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
compiler/check/expr/testdata/mutants.json, compiler/check/expr/wire.ergo, compiler/check/expr/wire_reason.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./check/expr && ../bin/ergo fmt --check ./check/expr'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./check/expr'`
3. `go run ./scripts/mutants -check-apply compiler/check/expr`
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
