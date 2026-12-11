# OFF-GO-DELETE-LOWER-STD-SLICES (branch ember/off-go-delete-lower-std-slices, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestStdSlicesRuns, TestStdSlicesLawsRun, TestStdSlicesEffectCases of internal/stage0/lower/std_slices_test.go (the file's other declarations are used by other Go tests and stay) kills 8 ledger rows of Ergo packages (std/slices, std/cmp) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-SLICES, OFF-GO-REPOINT-STD-CMP. This unit deletes the Go it replaced, so no Go twin stays behind.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-SLICES, OFF-GO-REPOINT-STD-CMP (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestStdSlicesRuns` (internal/stage0/lower/std_slices_test.go): TestStdSlicesRuns (std-align S2a): each function of std slices, maps and cmp lowers and runs. A program sorts records by three keys with SortStableFunc, prints slices.Sorted(maps.Keys(m)), and runs Filter(Transform(xs, f), p); a comparator is a function literal, a capturing closure and a named function; a generic function over an ordered T calls Sort, Max and BinarySearch with its own T; a fallible Transform callback fails through Transform's row into a catch.
- `TestStdSlicesLawsRun` (internal/stage0/lower/std_slices_test.go): TestStdSlicesLawsRun runs the probe's tests with --seed 1; lawledger.Run holds that the probe restates exactly the ledger's laws whose runner is this test, each with the row's statement, and that each passed.
- `TestStdSlicesEffectCases` (internal/stage0/lower/std_slices_test.go): TestStdSlicesEffectCases ports the cases of Effect's Array tests (packages/effect/test/Array.test.ts at the conformance pin 460272d3) that std slices covers: reverse, sort, contains, map, filter, reduce, min, max and sortBy with two keys. Effect's min and max take a NonEmptyArray, so an empty one is a type error there; here it is None. The cases that conformance/effect-cases.json records (sort, map, filter, reduce) print their output after a line "== <case id>", and each is a subtest named after its case id (scripts/conformance: a row's evidence test runs the subtest of its case). Effect's index forms (map, filter and reduce with a callback that takes the index) and its Set inputs have no Ergo form: Transform, Filter and Fold take the element only. It builds Go because it is the evidence of Effect conformance cases (conformance/effect-cases.json): what the built program prints is each case's outcome. Restored at the batch-13 integration: T5 cut it, which left its cases with no evidence test.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestStdSlicesRuns|TestStdSlicesLawsRun|TestStdSlicesEffectCases)\(' -- 'internal/stage0/lower/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestStdSlicesRuns|TestStdSlicesLawsRun|TestStdSlicesEffectCases' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestStdSlicesRuns","internal/stage0/lower:TestStdSlicesLawsRun","internal/stage0/lower:TestStdSlicesEffectCases"],"rows":[["std/slices/testdata/mutants.json","rc4b-last-returns-first","nodel"],["std/cmp/testdata/mutants.json","stdsh-max-binding","nodel"],["std/slices/testdata/mutants.json","c3-sortby-last-unsorted","nodel"],["std/slices/testdata/mutants.json","c3-partition-swap-dup","nodel"],["std/slices/testdata/mutants.json","c3-sortby-short-len","nodel"],["std/cmp/testdata/mutants.json","c3-reverse-forward","nodel"],["std/cmp/testdata/mutants.json","c3-then-next-first","nodel"],["std/cmp/testdata/mutants.json","c3-natural-less-alone","nodel"]]}' && go vet ./internal/stage0/lower; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestStdSlicesRuns, TestStdSlicesLawsRun, TestStdSlicesEffectCases and every declaration of internal/stage0/lower/std_slices_test.go that only they use; keep what other tests use (effectCaseSection). Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 163, 164, 165, 166, 167, 168, 169, 170, 171, 172, 173, 174, 175, 176, 177, 731, 734, 735, 744, 746, 747, 748, 1008, 1009, 1010, 1011, 1013, 1014, 1015, 1016, 1017, 1019, 1022, 1023, 1028, 1030, 1031, 1032, 1033, 1034, 1036, 1037, 1038, 1039, 1040, 1041, 1042, 1043, 1044, 1045, 1046, 1047, 1049, 1051 to `none` (tab-separated), nothing else
- internal/stage0/lower/table_programs_test.go: delete line 32
- scripts/gate/test-work.json: delete the keys "TestStdSlicesEffectCases", "TestStdSlicesLawsRun", "TestStdSlicesRuns" (with the object each opens if it spans lines); keep the JSON valid
- docs/spec/stdlib.md: lines 146, 169: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/sortby_property_test.go: line 36: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/std_collections_test.go: line 14: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/std_decimal_test.go: line 22: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- runtime/v1/collections_test.go: line 17: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/conformance/mapping_test.go: lines 152, 153, 154, 155: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/lower/std_slices_test.go, std/slices/testdata/mutants.json, std/cmp/testdata/mutants.json, docs/spec/stdlib.md, internal/lawledger/testdata/runners.txt, internal/stage0/lower/sortby_property_test.go, internal/stage0/lower/std_collections_test.go, internal/stage0/lower/std_decimal_test.go, internal/stage0/lower/table_programs_test.go, runtime/v1/collections_test.go, scripts/conformance/mapping_test.go, scripts/gate/test-work.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower`
2. `go run ./scripts/mutants -check-apply std/slices`, `go run ./scripts/mutants -check-apply std/cmp`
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
Push your head to origin as ember/off-go-delete-lower-std-slices (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-LOWER-STD-SLICES, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
