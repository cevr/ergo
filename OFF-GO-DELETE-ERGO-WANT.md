# OFF-GO-DELETE-ERGO-WANT (branch ember/off-go-delete-ergo-want, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestCheckWantReadsTheMarkers of cmd/ergo/want_test.go (the file's other declarations are used by other Go tests and stay) kills 3 ledger rows of Ergo packages (std/actor, compiler/syntax) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-ACTOR, OFF-GO-REPOINT-COMPILER-SYNTAX. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `tpdiag-want-counts-only`, `tpdiag-want-unmarked-passes`, `tpdiag-want-text-unread`, `every-std-only`, `every-any-shape`, `l6-2 a constant outside the where is admitted`, `l6-3 a conversion of a value into a refined type is admitted`, `l6-4 a conversion is refused in the derived parse function`, `l6-5 an assignment from the base is admitted`, `l6-6 a composite literal of a refined type is admitted`, `l6-7 a slice of a refined value is admitted`, `l6-8 arithmetic on a refined operand is admitted`, `l6-9 a refined type whose zero fails its where is defaultable`, `l11-1`, `l11-2`, `l11-3`, `l11-4`, `l11-5`, `l11-6`, `l11-7`, `l11b-1`, `l11b-2`, `l11b-3`, `fkg1-every-runner-no-clock`, `fkg1-every-clock-in-step`, `fkg1-every-after-row-admitted`, `fkg1-after-every-refused`, `ck-blocktail-invalid-none`, `ck-littail-invalid-none`, `ck-invalid-lit-infers`, `fold-needs-step-row-only`, `row-keeps-every-element`, `row-in-index`, `row-for-a-type`, `sig-prints-bare-fails`, `uflat-other-pkg`, `uflat-narrow-total`, `uflat-dup-variant`, `harness-shape-unchecked`, `harness-run-any-record`, `harness-second-admitted`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-ACTOR, OFF-GO-REPOINT-COMPILER-SYNTAX (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestCheckWantReadsTheMarkers` (cmd/ergo/want_test.go): TestCheckWantReadsTheMarkers: `ergo check --want` fails, exit 1, each copy of one fixture whose marker no longer matches its diagnostic: the code changed, the marker moved to another line, the marker removed, a quoted text that no message on the line holds; and it passes a marker whose text a message holds. Before TP-DIAG-WANT nothing read the comment, so a wrong code passed. In process; it builds nothing. Mutants: tpdiag-want-counts-only (the code changed, the marker moved), tpdiag-want-unmarked-passes (the marker removed), tpdiag-want-text-unread (the text).

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestCheckWantReadsTheMarkers)\(' -- 'cmd/ergo/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestCheckWantReadsTheMarkers' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["cmd/ergo:TestCheckWantReadsTheMarkers"],"rows":[["cmd/ergo/testdata/mutants.json","tpdiag-want-counts-only","gap","cmd/ergo/want.go"],["cmd/ergo/testdata/mutants.json","tpdiag-want-unmarked-passes","gap","cmd/ergo/want.go"],["cmd/ergo/testdata/mutants.json","tpdiag-want-text-unread","gap","cmd/ergo/want.go"],["internal/stage0/check/testdata/mutants.json","every-std-only","nodel"],["internal/stage0/check/testdata/mutants.json","every-any-shape","nodel"],["internal/stage0/check/testdata/mutants.json","l6-2 a constant outside the where is admitted","nodel"],["internal/stage0/check/testdata/mutants.json","l6-3 a conversion of a value into a refined type is admitted","nodel"],["internal/stage0/check/testdata/mutants.json","l6-4 a conversion is refused in the derived parse function","nodel"],["internal/stage0/check/testdata/mutants.json","l6-5 an assignment from the base is admitted","nodel"],["internal/stage0/check/testdata/mutants.json","l6-6 a composite literal of a refined type is admitted","nodel"],["internal/stage0/check/testdata/mutants.json","l6-7 a slice of a refined value is admitted","nodel"],["internal/stage0/check/testdata/mutants.json","l6-8 arithmetic on a refined operand is admitted","nodel"],["internal/stage0/check/testdata/mutants.json","l6-9 a refined type whose zero fails its where is defaultable","nodel"],["internal/stage0/check/testdata/mutants.json","l11-1","nodel"],["internal/stage0/check/testdata/mutants.json","l11-2","nodel"],["internal/stage0/check/testdata/mutants.json","l11-3","nodel"],["internal/stage0/check/testdata/mutants.json","l11-4","nodel"],["internal/stage0/check/testdata/mutants.json","l11-5","nodel"],["internal/stage0/check/testdata/mutants.json","l11-6","nodel"],["internal/stage0/check/testdata/mutants.json","l11-7","nodel"],["internal/stage0/check/testdata/mutants.json","l11b-1","nodel"],["internal/stage0/check/testdata/mutants.json","l11b-2","nodel"],["internal/stage0/check/testdata/mutants.json","l11b-3","nodel"],["internal/stage0/check/testdata/mutants.json","fkg1-every-runner-no-clock","nodel"],["internal/stage0/check/testdata/mutants.json","fkg1-every-clock-in-step","nodel"],["internal/stage0/check/testdata/mutants.json","fkg1-every-after-row-admitted","nodel"],["internal/stage0/check/testdata/mutants.json","fkg1-after-every-refused","nodel"],["internal/stage0/check/testdata/mutants.json","ck-blocktail-invalid-none","nodel"],["internal/stage0/check/testdata/mutants.json","ck-littail-invalid-none","nodel"],["internal/stage0/check/testdata/mutants.json","ck-invalid-lit-infers","nodel"],["internal/stage0/check/testdata/mutants.json","fold-needs-step-row-only","nodel"],["internal/stage0/check/testdata/mutants.json","row-keeps-every-element","nodel"],["internal/stage0/check/testdata/mutants.json","row-in-index","nodel"],["internal/stage0/check/testdata/mutants.json","row-for-a-type","nodel"],["internal/stage0/check/testdata/mutants.json","sig-prints-bare-fails","nodel"],["internal/stage0/check/testdata/mutants.json","uflat-other-pkg","nodel"],["internal/stage0/check/testdata/mutants.json","uflat-narrow-total","nodel"],["internal/stage0/check/testdata/mutants.json","uflat-dup-variant","nodel"],["internal/stage0/check/testdata/mutants.json","harness-shape-unchecked","nodel"],["internal/stage0/check/testdata/mutants.json","harness-run-any-record","nodel"],["internal/stage0/check/testdata/mutants.json","harness-second-admitted","nodel"],["std/actor/testdata/mutants.json","runner-needs-work-row","nodel"],["compiler/syntax/testdata/mutants.json","row-in-type","nodel"],["compiler/syntax/testdata/mutants.json","row-in-parentheses","nodel"]]}' && go vet ./cmd/ergo; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestCheckWantReadsTheMarkers and every declaration of cmd/ergo/want_test.go that only they use; keep what other tests use (TestCheckerFixtures). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `tpdiag-want-counts-only` (cmd/ergo/testdata/mutants.json; gap `go-tree: cmd/ergo/want.go; goes with the Go`), `tpdiag-want-unmarked-passes` (cmd/ergo/testdata/mutants.json; gap `go-tree: cmd/ergo/want.go; goes with the Go`), `tpdiag-want-text-unread` (cmd/ergo/testdata/mutants.json; gap `go-tree: cmd/ergo/want.go; goes with the Go`). List them in your report.
2d. Oracle exception (the ruling below): `cmd/ergo:TestCheckerFixtures` kills rows whose mutant sits in internal/stage0/lower or internal/stage0/check (`every-std-only`, `every-any-shape`, `l6-2 a constant outside the where is admitted`, `l6-3 a conversion of a value into a refined type is admitted`, `l6-4 a conversion is refused in the derived parse function`, `l6-5 an assignment from the base is admitted`, `l6-6 a composite literal of a refined type is admitted`, `l6-7 a slice of a refined value is admitted`, `l6-8 arithmetic on a refined operand is admitted`, `l6-9 a refined type whose zero fails its where is defaultable`, `l11-1`, `l11-2`, `l11-3`, `l11-4`, `l11-5`, `l11-6`, `l11-7`, `l11b-1`, `l11b-2`, `l11b-3`, `fkg1-every-runner-no-clock`, `fkg1-every-clock-in-step`, `fkg1-every-after-row-admitted`, `fkg1-after-every-refused`, `ck-blocktail-invalid-none`, `ck-littail-invalid-none`, `ck-invalid-lit-infers`, `fold-needs-step-row-only`, `row-keeps-every-element`, `row-in-index`, `row-for-a-type`, `sig-prints-bare-fails`, `uflat-other-pkg`, `uflat-narrow-total`, `uflat-dup-variant`, `harness-shape-unchecked`, `harness-run-any-record`, `harness-second-admitted`). Leave that test, the declarations it uses, its registry lines and those rows alone, and say so in your report; this unit deletes only `TestCheckWantReadsTheMarkers`.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none


## Writable
cmd/ergo/want_test.go, cmd/ergo/testdata/mutants.json, internal/stage0/check/testdata/mutants.json, std/actor/testdata/mutants.json, compiler/syntax/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./cmd/ergo && go test -count=1 -run '^$' ./cmd/ergo`
2. `go run ./scripts/mutants -check-apply cmd/ergo`, `go run ./scripts/mutants -check-apply internal/stage0/check`, `go run ./scripts/mutants -check-apply std/actor`, `go run ./scripts/mutants -check-apply compiler/syntax`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-ergo-want (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-ERGO-WANT, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
