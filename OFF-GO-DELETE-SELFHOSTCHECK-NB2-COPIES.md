# OFF-GO-DELETE-SELFHOSTCHECK-NB2-COPIES (branch ember/off-go-delete-selfhostcheck-nb2-copies, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestNb2FbSharesItsPackage, TestNb2FbTransitiveCloneReach of internal/selfhostcheck/nb2_copies_test.go (the file's other declarations are used by other Go tests and stay) kills 2 ledger rows of Ergo packages (compiler/nb2/fromcheck) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-COMPILER-NB2-FROMCHECK. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `selfhostcheck-nb2-copies-one-hop`, `selfhostcheck-nb2-copies-once-unchecked`, `selfhostcheck-nb2-copies-store-writers`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-COMPILER-NB2-FROMCHECK (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestNb2FbSharesItsPackage` (internal/selfhostcheck/nb2_copies_test.go): TestNb2FbSharesItsPackage is the counting guard of nb2 fromcheck's Fb (wf10 NB2-FRONT-CORE r6, the CloneFb cost): in the Go that compiler/nb2/cmd/nb2 lowers to, a copy of an Fb (newFb's result bound to a let mut, a closure's Fb{..*fb}) copies none of its package's typing, and no lowering function copies the package's store to read it. An Fb held its package's load.Typed, AST and sides by value, so the value rule deep-copied them at every function, global and closure, and at each "let s = fb.d.S" (28% of nb2 laws ./compiler/syntax: 778.1G to 558.4G instructions:u, the output byte-identical). The typing now sits in a Map entry, which a copy shares (types.md, Bindings 2, the entry rule). Only the functions that intern types in the package's store copy it, once per write. It counts the copy calls in each function's body; it never times. It builds Go because the copies are the lowering's (ergo build -go-text writes the Go it compiles); no in-process check of compiler/nb2/fromcheck shows them.
- `TestNb2FbTransitiveCloneReach` (internal/selfhostcheck/nb2_copies_test.go): TestNb2FbTransitiveCloneReach is the law of the walk the counting guard above relies on: a heavy copy is found at any depth of the ergo__Clone call graph, through a wrapper struct or slice whose own clone calls the heavy one (a direct call is only hop 1), and through a clone passed as a value; a cycle ends the walk; a graph that reaches no heavy copy reports none. It reads Go text in process; it builds nothing.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestNb2FbSharesItsPackage|TestNb2FbTransitiveCloneReach)\(' -- 'internal/selfhostcheck/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestNb2FbSharesItsPackage|TestNb2FbTransitiveCloneReach' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/selfhostcheck:TestNb2FbSharesItsPackage","internal/selfhostcheck:TestNb2FbTransitiveCloneReach"],"rows":[["compiler/nb2/fromcheck/testdata/mutants.json","fromcheck-fb-reads-copy-its-typing","nodel"],["internal/selfhostcheck/testdata/mutants.json","selfhostcheck-nb2-copies-one-hop","gap","internal/selfhostcheck/nb2_copies_test.go"],["internal/selfhostcheck/testdata/mutants.json","selfhostcheck-nb2-copies-once-unchecked","gap","internal/selfhostcheck/nb2_copies_test.go"],["internal/selfhostcheck/testdata/mutants.json","selfhostcheck-nb2-copies-store-writers","gap","internal/selfhostcheck/nb2_copies_test.go"],["compiler/nb2/fromcheck/testdata/mutants.json","nb2-fromcheck-program-copies-typing","nodel"]]}' && go vet ./internal/selfhostcheck; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestNb2FbSharesItsPackage, TestNb2FbTransitiveCloneReach and every declaration of internal/selfhostcheck/nb2_copies_test.go that only they use; keep what other tests use (goFuncHead, cloneRefs, cloneGraph, cloneReach). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `selfhostcheck-nb2-copies-one-hop` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/nb2_copies_test.go; goes with the Go`), `selfhostcheck-nb2-copies-once-unchecked` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/nb2_copies_test.go; goes with the Go`), `selfhostcheck-nb2-copies-store-writers` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/nb2_copies_test.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- compiler/landreach/guards.ergo: line 230: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- compiler/nb2/fromcheck/fromcheck.ergo: line 135: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/land/reach.tsv: line 15: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/land/reach/main_test.go: line 132: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/selfhostcheck/nb2_copies_test.go, compiler/nb2/fromcheck/testdata/mutants.json, internal/selfhostcheck/testdata/mutants.json, compiler/landreach/guards.ergo, compiler/nb2/fromcheck/fromcheck.ergo, scripts/land/reach.tsv, scripts/land/reach/main_test.go. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/selfhostcheck && go test -count=1 -run '^$' ./internal/selfhostcheck`
2. `go run ./scripts/mutants -check-apply compiler/nb2/fromcheck`, `go run ./scripts/mutants -check-apply internal/selfhostcheck`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-selfhostcheck-nb2-copies (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-SELFHOSTCHECK-NB2-COPIES, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
