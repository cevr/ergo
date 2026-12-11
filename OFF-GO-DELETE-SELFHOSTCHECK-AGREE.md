# OFF-GO-DELETE-SELFHOSTCHECK-AGREE (branch ember/off-go-delete-selfhostcheck-agree, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestRatchetSourceRemoved of internal/selfhostcheck/agree_test.go (the file's other declarations are used by other Go tests and stay) kills 24 ledger rows of Ergo packages (compiler/check/diag, compiler/check/expr) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-COMPILER-CHECK-DIAG, OFF-GO-REPOINT-COMPILER-CHECK-EXPR-2, OFF-GO-REPOINT-COMPILER-CHECK-EXPR-1. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `r12-reached-newtype-no-underlying`, `r12-reached-role-not-a-role`, `harness-port-never-admits`, `holes-rows-lit-error-types`, `r4-context-charge-known`, `r4-context-charge-lit`, `r5-block-name`, `r9-ctx-entry-fails`, `r9-ctx-header-union`, `r9-ctx-with-untried`, `r9-ctx-with-needless-try`, `r9-ctx-needs-header`, `r9-ctx-entry-cycle`, `r10-generic-alias-second-identity`, `r10-generic-alias-unresolved`, `derive-expand-shell-kept`, `pool-case-silently-dropped`, `r9-table-alias-directive`, `r9-ratchet-source-removed`, `r9-ratchet-source-kept`, `rsi-bare-machine-value-refused`, `rsi-bare-machine-braces-accepted`, `rsi-let-alts-match-wording`, `rsi-let-alts-names`, `rsi-let-alts-bind-as-let`, `r9-go-entry-needs-host`, `r9-go-test-only`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-COMPILER-CHECK-DIAG, OFF-GO-REPOINT-COMPILER-CHECK-EXPR-2, OFF-GO-REPOINT-COMPILER-CHECK-EXPR-1 (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestRatchetSourceRemoved` (internal/selfhostcheck/agree_test.go): TestRatchetSourceRemoved: a case whose source left the tree is dropped, one whose source holds .ergo files or that names no path is not (mutants r9-ratchet-source-removed, r9-ratchet-source-kept).

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestRatchetSourceRemoved)\(' -- 'internal/selfhostcheck/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestRatchetSourceRemoved' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
E=json.loads(sys.argv[1]);dl=set(E['del']);bad=[]
def nk(k):
  p,_,t=k.partition(':');return p+':'+t.split('/')[0]
def ergo(k):
  p=k.split(':')[0];return ':law:' in k or (p!='examples' and not p.startswith(('internal/','cmd/','scripts/','runtime')))
for L,n,m,*x in E['rows']:
  try:
    d=json.load(open(L))
  except Exception:
    d=[]
  rs=[r for r in (d['mutants'] if isinstance(d,dict) else d) if r['name']==n]
  if m=='gone':
    bad+=[L+': '+n+' still here'] if rs else [];continue
  if len(rs)!=1:
    bad.append(L+': no row '+n);continue
  if m=='gap':
    r=rs[0];bad+=[L+': '+n+' is not the go-tree gap row'] if r.get('killers') or r.get('gap')!='go-tree: '+x[0]+'; goes with the Go' or any(nk(k) in dl for k in r.get('anchor',{}).get('tests',[])) else [];continue
  ks=rs[0].get('killers',[])+rs[0].get('anchor',{}).get('tests',[])
  if any(nk(k) in dl for k in ks) or (m=='ergo' and not (rs[0].get('killers') and all(ergo(k) for k in ks))):
    bad.append(L+': '+n+' still names a Go killer')
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/selfhostcheck:TestRatchetSourceRemoved"],"rows":[["compiler/check/diag/testdata/mutants.json","r4-overloaded-selected","nodel"],["compiler/check/expr/testdata/mutants.json","r12-reached-newtype-no-underlying","nodel"],["compiler/check/expr/testdata/mutants.json","r12-reached-role-not-a-role","nodel"],["compiler/check/expr/testdata/mutants.json","range-bound-message","nodel"],["compiler/check/expr/testdata/mutants.json","r2-assert-non-bool-admitted","nodel"],["compiler/check/expr/testdata/mutants.json","r2-law-error-return-flagged","nodel"],["compiler/check/expr/testdata/mutants.json","r3-literal-authority-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-empty-record-bare-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-positional-count-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-record-unset-field-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-literal-no-field-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-selector-no-field-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-let-zero-authority-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3-let-no-zero-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3b-reassign-message-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r3b-package-let-assign-dropped","nodel"],["compiler/check/expr/testdata/mutants.json","r7-import-record-literal","nodel"],["compiler/check/expr/testdata/mutants.json","r7-hidden-record","nodel"],["compiler/check/expr/testdata/mutants.json","r7-range-literal","nodel"],["compiler/check/expr/testdata/mutants.json","r7-unknown-field-alone","nodel"],["compiler/check/expr/testdata/mutants.json","r9-map-write","nodel"],["compiler/check/expr/testdata/mutants.json","r9-root-other","nodel"],["compiler/check/expr/testdata/mutants.json","r9-unassignable","nodel"],["compiler/check/expr/testdata/mutants.json","expr-literal-infers-under-a-generic-hint","nodel"],["compiler/check/rows/testdata/mutants.json","harness-port-never-admits","nodel"],["compiler/check/rows/testdata/mutants.json","holes-rows-lit-error-types","nodel"],["compiler/check/rows/testdata/mutants.json","r4-context-charge-known","nodel"],["compiler/check/rows/testdata/mutants.json","r4-context-charge-lit","nodel"],["compiler/check/rows/testdata/mutants.json","r5-block-name","nodel"],["compiler/check/rows/testdata/mutants.json","r9-ctx-entry-fails","nodel"],["compiler/check/rows/testdata/mutants.json","r9-ctx-header-union","nodel"],["compiler/check/rows/testdata/mutants.json","r9-ctx-with-untried","nodel"],["compiler/check/rows/testdata/mutants.json","r9-ctx-with-needless-try","nodel"],["compiler/check/rows/testdata/mutants.json","r9-ctx-needs-header","nodel"],["compiler/check/rows/testdata/mutants.json","r9-ctx-entry-cycle","nodel"],["compiler/check/types/testdata/mutants.json","r10-generic-alias-second-identity","nodel"],["compiler/check/types/testdata/mutants.json","r10-generic-alias-unresolved","nodel"],["compiler/contentmap/testdata/mutants.json","derive-expand-shell-kept","nodel"],["compiler/check/expr/testdata/mutants.json","claim-law-permits-bare-self-call","nodel"],["internal/selfhostcheck/testdata/mutants.json","pool-case-silently-dropped","gap","internal/selfhostcheck/agree_test.go"],["compiler/check/diag/testdata/mutants.json","aw-selfhost-unread","nodel"],["internal/selfhostcheck/testdata/mutants.json","r9-table-alias-directive","gap","internal/selfhostcheck/types_test.go"],["internal/selfhostcheck/testdata/mutants.json","r9-ratchet-source-removed","gap","internal/selfhostcheck/agree_test.go"],["internal/selfhostcheck/testdata/mutants.json","r9-ratchet-source-kept","gap","internal/selfhostcheck/agree_test.go"],["internal/stage0/check/testdata/mutants.json","rsi-bare-machine-value-refused","nodel"],["internal/stage0/check/testdata/mutants.json","rsi-bare-machine-braces-accepted","nodel"],["internal/stage0/check/testdata/mutants.json","rsi-let-alts-match-wording","nodel"],["internal/stage0/check/testdata/mutants.json","rsi-let-alts-names","nodel"],["internal/stage0/check/testdata/mutants.json","rsi-let-alts-bind-as-let","nodel"],["internal/stage0/check/testdata/mutants.json","r9-go-entry-needs-host","nodel"],["internal/stage0/check/testdata/mutants.json","r9-go-test-only","nodel"]]}' && go vet ./internal/selfhostcheck; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestRatchetSourceRemoved and every declaration of internal/selfhostcheck/agree_test.go that only they use; keep what other tests use (checkdumpParallelThreads, readSites, countSites, checkLine, goCheckLines, onlyVariable, …). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `pool-case-silently-dropped` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/agree_test.go; goes with the Go`), `r9-table-alias-directive` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/types_test.go; goes with the Go`), `r9-ratchet-source-removed` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/agree_test.go; goes with the Go`), `r9-ratchet-source-kept` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/agree_test.go; goes with the Go`). List them in your report.
2d. Oracle exception (the ruling below): `internal/selfhostcheck:TestCompilerCheckAgrees` kills rows whose mutant sits in internal/stage0/lower or internal/stage0/check (`rsi-bare-machine-value-refused`, `rsi-bare-machine-braces-accepted`, `rsi-let-alts-match-wording`, `rsi-let-alts-names`, `rsi-let-alts-bind-as-let`, `r9-go-entry-needs-host`, `r9-go-test-only`). Leave that test, the declarations it uses, its registry lines and those rows alone, and say so in your report; this unit deletes only `TestRatchetSourceRemoved`.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none


## Writable
internal/selfhostcheck/agree_test.go, internal/selfhostcheck/neg_seed_test.go, internal/selfhostcheck/silent_miss_test.go, internal/selfhostcheck/lit_seed_test.go, internal/selfhostcheck/borrow_seed_test.go, internal/selfhostcheck/block_seed_test.go, compiler/check/diag/testdata/mutants.json, compiler/check/expr/testdata/mutants.json, compiler/check/rows/testdata/mutants.json, compiler/check/types/testdata/mutants.json, compiler/contentmap/testdata/mutants.json, internal/selfhostcheck/testdata/mutants.json, internal/stage0/check/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/selfhostcheck && go test -count=1 -run '^$' ./internal/selfhostcheck`
2. `go run ./scripts/mutants -check-apply compiler/check/diag`, `go run ./scripts/mutants -check-apply compiler/check/expr`, `go run ./scripts/mutants -check-apply compiler/check/rows`, `go run ./scripts/mutants -check-apply compiler/check/types`, `go run ./scripts/mutants -check-apply compiler/contentmap`, `go run ./scripts/mutants -check-apply internal/selfhostcheck`, `go run ./scripts/mutants -check-apply internal/stage0/check`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-selfhostcheck-agree (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-SELFHOSTCHECK-AGREE, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
