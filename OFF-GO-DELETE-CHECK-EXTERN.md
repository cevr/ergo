# OFF-GO-DELETE-CHECK-EXTERN (branch ember/off-go-delete-check-extern, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestExecStopTakes, TestExternRules of internal/stage0/check/extern_test.go (the file's other declarations are used by other Go tests and stay) kills 13 ledger rows of Ergo packages (std/ui, std/http, std/sql, std, std/queue, std/exec, std/timeout, std/testing) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-UI-8, OFF-GO-REPOINT-STD-HTTP-1, OFF-GO-REPOINT-STD-SQL, OFF-GO-REPOINT-STD, OFF-GO-REPOINT-STD-QUEUE, OFF-GO-REPOINT-STD-UI-16, OFF-GO-REPOINT-STD-UI-25, OFF-GO-REPOINT-STD-UI-13, OFF-GO-REPOINT-STD-EXEC, OFF-GO-REPOINT-STD-TIMEOUT, OFF-GO-REPOINT-STD-TESTING. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `own-check-15-drop-continue-withown.go:170`, `t6-36-false-true-operators.go:334`, `escidx-dot-call-no-shift`, `keeps-converts`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-UI-8, OFF-GO-REPOINT-STD-HTTP-1, OFF-GO-REPOINT-STD-SQL, OFF-GO-REPOINT-STD, OFF-GO-REPOINT-STD-QUEUE, OFF-GO-REPOINT-STD-UI-16, OFF-GO-REPOINT-STD-UI-25, OFF-GO-REPOINT-STD-UI-13, OFF-GO-REPOINT-STD-EXEC, OFF-GO-REPOINT-STD-TIMEOUT, OFF-GO-REPOINT-STD-TESTING (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestExecStopTakes` (internal/stage0/check/extern_test.go): TestExecStopTakes fixes the post-Stop use diagnostic. It kills CU4b's lost-takes signature mutant: the generic ownership property cannot detect a missing contract in a particular standard-library declaration.
- `TestExternRules` (internal/stage0/check/extern_test.go): TestExternRules is the A2 table of check-v1 stage E4: the call-only rule (C25, P3) and the std imports (C27).

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestExecStopTakes|TestExternRules)\(' -- 'internal/stage0/check/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestExecStopTakes|TestExternRules' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/check:TestExecStopTakes","internal/stage0/check:TestExternRules"],"rows":[["std/ui/testdata/mutants.json","seal-ui-group-args","nodel"],["std/http/testdata/mutants.json","seal-callback-params","nodel"],["std/sql/testdata/mutants.json","seal-sql-tx","nodel"],["internal/stage0/check/testdata/mutants.json","own-check-15-drop-continue-withown.go:170","nodel"],["internal/stage0/check/testdata/mutants.json","t6-36-false-true-operators.go:334","nodel"],["std/testdata/mutants.json","std1a-seal-task","nodel"],["std/queue/testdata/mutants.json","std1a-seal-queue","nodel"],["internal/stage0/check/testdata/mutants.json","escidx-dot-call-no-shift","nodel"],["std/ui/testdata/mutants.json","seal-ui-host-open","nodel"],["std/ui/testdata/mutants.json","seal-ui-measure-open","nodel"],["std/ui/testdata/mutants.json","seal-ui-clipboard-open","nodel"],["std/ui/testdata/mutants.json","seal-ui-location-open","nodel"],["internal/stage0/check/testdata/mutants.json","keeps-converts","nodel"],["std/exec/testdata/mutants.json","exec-ended-unexported","nodel"],["std/timeout/testdata/mutants.json","seal-timeout-deadline","nodel"],["std/testing/testdata/mutants.json","open-testing-allocs-sealed","nodel"],["std/exec/testdata/mutants.json","cu4b-stop-loses-takes","nodel"]]}' && go vet ./internal/stage0/check; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestExecStopTakes, TestExternRules and every declaration of internal/stage0/check/extern_test.go that only they use; keep what other tests use (isP3, shadowImporter, TestCloseRefusals, TestSealingIsTheVisibilityRule, TestStdProtocolOpen). Drop the deleted tests from the killers and anchors of the rows that still name them.
2d. Oracle exception (the ruling below): `internal/stage0/check:TestCloseRefusals`, `internal/stage0/check:TestSealingIsTheVisibilityRule`, `internal/stage0/check:TestStdProtocolOpen` kill rows whose mutant sits in internal/stage0/lower or internal/stage0/check (`own-check-15-drop-continue-withown.go:170`, `t6-36-false-true-operators.go:334`, `escidx-dot-call-no-shift`, `keeps-converts`). Leave those tests, the declarations they use, their registry lines and those rows alone, and say so in your report; this unit deletes only `TestExecStopTakes`, `TestExternRules`.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- docs/spec/diagnostics.md: line 203: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/check/extern_test.go, std/ui/testdata/mutants.json, std/http/testdata/mutants.json, std/sql/testdata/mutants.json, internal/stage0/check/testdata/mutants.json, std/testdata/mutants.json, std/queue/testdata/mutants.json, std/exec/testdata/mutants.json, std/timeout/testdata/mutants.json, std/testing/testdata/mutants.json, docs/spec/diagnostics.md. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/check && go test -count=1 -run '^$' ./internal/stage0/check`
2. `go run ./scripts/mutants -check-apply std/ui`, `go run ./scripts/mutants -check-apply std/http`, `go run ./scripts/mutants -check-apply std/sql`, `go run ./scripts/mutants -check-apply internal/stage0/check`, `go run ./scripts/mutants -check-apply std`, `go run ./scripts/mutants -check-apply std/queue`, `go run ./scripts/mutants -check-apply std/exec`, `go run ./scripts/mutants -check-apply std/timeout`, `go run ./scripts/mutants -check-apply std/testing`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-check-extern (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-CHECK-EXTERN, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
