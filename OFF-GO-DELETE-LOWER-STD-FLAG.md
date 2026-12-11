# OFF-GO-DELETE-LOWER-STD-FLAG (branch ember/off-go-delete-lower-std-flag, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go test file internal/stage0/lower/std_flag_test.go kills 7 ledger rows of Ergo packages (std/flag) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-FLAG. This unit deletes the Go it replaced, so no Go twin stays behind.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-FLAG (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestFlagMatchesGo` (internal/stage0/lower/std_flag_test.go): TestFlagMatchesGo (std-align S1d; stdlib.md, flag): on 3,000 seeded argument lists, flagModel without interleaving is Go's flag; Ergo's flag.Parse is flagModel with interleaving (owner, Q7); so on every list whose flags all come before its first positional argument, Ergo's flag.Parse is Go's flag. The flags block of flag.Usage is Go's PrintDefaults byte for byte.
- `TestFlagForeignHandle` (internal/stage0/lower/std_flag_test.go): TestFlagForeignHandle (S1d round 2, M3; spec: "A handle that is not in the parsed Set is a defect"): reading Values with a handle of another set, or with a handle of another kind or another default under the name of one of the set's flags, ends the program with a defect (status 2 and a runtime report), whether or not the flag was given. The set's own handle reads its value. A set that declares a spelling twice fails Invalid naming it, before help. It builds Go because it checks what the built program prints and how it exits; no in-process check observes that, and Ergo has no reference interpreter yet (test-speed T8).
- `TestFlagLaws` (internal/stage0/lower/std_flag_test.go): TestFlagLaws runs each law of std flag as an Ergo property test with --seed 1; lawledger.Run holds that it restates exactly the ledger rows whose runner is this test, each with the row's statement, and that each passed. It builds Go because the laws run in the built test binary (ergo test), the only place a law runs.

## Done (the law)
From the repository root, this line exits 0:
```
{ for f in internal/stage0/lower/std_flag_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestFlagMatchesGo|TestFlagForeignHandle|TestFlagLaws' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestFlagMatchesGo","internal/stage0/lower:TestFlagForeignHandle","internal/stage0/lower:TestFlagLaws"],"rows":[["std/flag/testdata/mutants.json","flagfloor-help-stops-at-dashdash","nodel"],["std/flag/testdata/mutants.json","flagfloor-help-misses-value-form","nodel"],["std/flag/testdata/mutants.json","flagfloor-given-not-counted","nodel"],["std/flag/testdata/mutants.json","flagfloor-last-not-kept","nodel"],["std/flag/testdata/mutants.json","flagfloor-remaining-dropped","nodel"],["std/flag/testdata/mutants.json","flagfloor-doubled-not-checked","nodel"],["std/flag/testdata/mutants.json","flagfloor-doubled-pairs-skipped","nodel"]]}' && go vet ./internal/stage0/lower; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/stage0/lower/std_flag_test.go`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete internal/stage0/lower/std_flag_test.go. Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 419, 421, 422, 424, 425, 427, 428, 429, 430, 431, 435, 439 to `none` (tab-separated), nothing else
- internal/stage0/lower/table_programs_test.go: delete line 54
- scripts/gate/test-work.json: delete the keys "TestFlagForeignHandle", "TestFlagLaws", "TestFlagMatchesGo" (with the object each opens if it spans lines); keep the JSON valid
- docs/spec/stdlib.md: lines 3093, 3094: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/testdata/flagprobe/main.ergo: line 1: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/conformance/mapping_test.go: line 144: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/lower/std_flag_test.go, std/flag/testdata/mutants.json, docs/spec/stdlib.md, internal/lawledger/testdata/runners.txt, internal/stage0/lower/table_programs_test.go, internal/stage0/lower/testdata/flagprobe/main.ergo, scripts/conformance/mapping_test.go, scripts/gate/test-work.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower`
2. `go run ./scripts/mutants -check-apply std/flag`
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
Push your head to origin as ember/off-go-delete-lower-std-flag (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-LOWER-STD-FLAG, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
