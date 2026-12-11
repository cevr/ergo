# OFF-GO-DELETE-LOWER-STD-TZ (branch ember/off-go-delete-lower-std-tz, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go test files internal/stage0/lower/std_tz_test.go, internal/stage0/lower/std_tz_iana_laws_test.go, internal/stage0/lower/std_tz_laws_test.go kill 15 ledger rows of Ergo packages (std/tz, std/tz/iana, std/civil) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-TZ, OFF-GO-REPOINT-STD-TZ-IANA, OFF-GO-REPOINT-STD-CIVIL-2. This unit deletes the Go it replaced, so no Go twin stays behind.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-TZ, OFF-GO-REPOINT-STD-TZ-IANA, OFF-GO-REPOINT-STD-CIVIL-2 (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestStdTzLawsRun` (internal/stage0/lower/std_tz_test.go): TestStdTzLawsRun runs the tz probe's tests with --seed 1; lawledger.Run holds that the probe restates exactly the ledger's tz laws, the member law of Zones over tz/iana's provider among them. It builds Go because the laws run in the built test binary (ergo test).
- `TestStdTzIanaLawsRun` (internal/stage0/lower/std_tz_test.go): TestStdTzIanaLawsRun runs the tz/iana probe's tests with --seed 1. Its tests are named Iana<Law>: stdLawsTestName's form would hold a slash. It builds Go because the laws run in the built test binary (ergo test).
- `TestStdTzMatchesGo` (internal/stage0/lower/std_tz_test.go): TestStdTzMatchesGo holds std tz's Ergo reader of TZif, its rule, its Resolve, StartOfDay and Transitions, over every zone of std's IANA copy, to Go's reader of the same bytes: offsets as t.In(loc).Zone() gives them, Civil as Go's calendar fields of t.In(loc), and the wall-time questions against a reference that scans Go's offsets (tzRef). It trusts Go's reading of the IANA rules; it makes no claim about the rules themselves. It is the sample: every zone's changes in three seeded windows of two years (ERGO_TZ_SEED replays a seed), about 3% of all cases. All of 1900 to 2100 runs in the parts TestStdTzMatchesGoAll0 to 7, in the gate's full tier alone. It builds Go because the reader runs as a lowered program over the embedded copy, and a check-time evaluation does not run extern bodies.
- `TestStdTzMatchesGoAll0` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll1` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll2` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll3` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll4` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll5` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll6` (internal/stage0/lower/std_tz_test.go): (no doc comment)
- `TestStdTzMatchesGoAll7` (internal/stage0/lower/std_tz_test.go): (no doc comment)

## Done (the law)
From the repository root, this line exits 0:
```
{ for f in internal/stage0/lower/std_tz_test.go internal/stage0/lower/std_tz_iana_laws_test.go internal/stage0/lower/std_tz_laws_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestStdTzLawsRun|TestStdTzIanaLawsRun|TestStdTzMatchesGo|TestStdTzMatchesGoAll0|TestStdTzMatchesGoAll1|TestStdTzMatchesGoAll2|TestStdTzMatchesGoAll3|TestStdTzMatchesGoAll4|TestStdTzMatchesGoAll5|TestStdTzMatchesGoAll6|TestStdTzMatchesGoAll7' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestStdTzLawsRun","internal/stage0/lower:TestStdTzIanaLawsRun","internal/stage0/lower:TestStdTzMatchesGo","internal/stage0/lower:TestStdTzMatchesGoAll0","internal/stage0/lower:TestStdTzMatchesGoAll1","internal/stage0/lower:TestStdTzMatchesGoAll2","internal/stage0/lower:TestStdTzMatchesGoAll3","internal/stage0/lower:TestStdTzMatchesGoAll4","internal/stage0/lower:TestStdTzMatchesGoAll5","internal/stage0/lower:TestStdTzMatchesGoAll6","internal/stage0/lower:TestStdTzMatchesGoAll7"],"rows":[["std/tz/testdata/mutants.json","t2-resolve-drops-last-stretch","nodel"],["std/tz/testdata/mutants.json","t2-resolve-wrong-offset","nodel"],["std/tz/testdata/mutants.json","t2-gap-before-after-swapped","nodel"],["std/tz/testdata/mutants.json","t2-gap-start-off-by-one","nodel"],["std/tz/testdata/mutants.json","t2-compatible-later","nodel"],["std/tz/iana/testdata/mutants.json","t2-load-unknown-utc","nodel"],["std/tz/testdata/mutants.json","t2-civil-wrong-instant","nodel"],["std/tz/testdata/mutants.json","t2-startofday-gap-before","nodel"],["std/tz/testdata/mutants.json","t3-bad-tz-utc","nodel"],["std/tz/testdata/mutants.json","t3-tz-colon-kept","nodel"],["std/tz/testdata/mutants.json","t3-rfc9557-offset-unchecked","nodel"],["std/tz/testdata/mutants.json","t3-add-reads-wall-as-utc","nodel"],["std/civil/testdata/mutants.json","t3-offset-sign-flipped","nodel"],["std/tz/testdata/mutants.json","cr1-shift-forgets-gap","nodel"],["std/tz/testdata/mutants.json","cr1-shift-later-showing","nodel"]]}' && go vet ./internal/stage0/lower; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/stage0/lower/std_tz_test.go`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete internal/stage0/lower/std_tz_test.go, internal/stage0/lower/std_tz_iana_laws_test.go, internal/stage0/lower/std_tz_laws_test.go. Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 1295, 1296, 1297, 1298, 1299, 1300, 1301, 1302, 1303, 1304, 1305, 1306, 1307, 1308, 1309, 1310, 1311, 1312, 1313, 1314 to `none` (tab-separated), nothing else
- internal/stage0/lower/table_programs_test.go: delete lines 69, 71, 72
- scripts/gate/test-work.json: delete the keys "TestStdTzIanaLawsRun", "TestStdTzLawsRun", "TestStdTzMatchesGo", "TestStdTzMatchesGoAll0", "TestStdTzMatchesGoAll1", "TestStdTzMatchesGoAll2", "TestStdTzMatchesGoAll3", "TestStdTzMatchesGoAll4", "TestStdTzMatchesGoAll5", "TestStdTzMatchesGoAll6", "TestStdTzMatchesGoAll7" (with the object each opens if it spans lines); keep the JSON valid
- docs/decisions.md: line 252: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- docs/spec/stdlib.md: lines 334, 338: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/tz/rule.ergo: line 5: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/tz/tzif.ergo: line 5: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/lower/std_tz_test.go, internal/stage0/lower/std_tz_iana_laws_test.go, internal/stage0/lower/std_tz_laws_test.go, std/tz/testdata/mutants.json, std/tz/iana/testdata/mutants.json, std/civil/testdata/mutants.json, docs/decisions.md, docs/spec/stdlib.md, internal/lawledger/testdata/runners.txt, internal/stage0/lower/table_programs_test.go, std/tz/rule.ergo, std/tz/tzif.ergo, scripts/gate/test-work.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower`
2. `go run ./scripts/mutants -check-apply std/tz`, `go run ./scripts/mutants -check-apply std/tz/iana`, `go run ./scripts/mutants -check-apply std/civil`
3. `go test -count=1 -run '^TestStdLawLedger$' ./internal/stage0/stdlib`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-lower-std-tz (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-LOWER-STD-TZ, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
