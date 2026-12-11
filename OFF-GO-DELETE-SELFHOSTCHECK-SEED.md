# OFF-GO-DELETE-SELFHOSTCHECK-SEED (branch ember/off-go-delete-selfhostcheck-seed, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go test file internal/selfhostcheck/seed_test.go kills 10 ledger rows of Ergo packages (compiler/format, compiler/syntax) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-COMPILER-FORMAT, OFF-GO-REPOINT-COMPILER-SYNTAX. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `fmt-seed-oracle-is-self`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-COMPILER-FORMAT, OFF-GO-REPOINT-COMPILER-SYNTAX (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestFormatAgreesWithSeed` (internal/selfhostcheck/seed_test.go): TestFormatAgreesWithSeed is the formatter's oracle since the Go formatter was deleted (capstone S1c, §1.4): on TestSelfhostFormatLaws's inputs, hostsyntax.Source gives what `ergo fmt --stdin` of the seed that toolchain/seed.lock names gives. The two agree when they print the same bytes, or when both refuse the source as a syntax error with the same code, line, column and message. The seed is older than the tree, so these outcomes are not differences: - the seed refuses a source as a syntax error and the tree formats it, or the seed's syntax error lies before the tree's: the source uses syntax the language gained after the seed (counted and logged); - the seed's or the tree's outcome holds the text of a row of compiler/CHANGES-since-seed.md, which states each layout or diagnostic change made since the seed. It builds and runs a binary because the question is what the last Go-built formatter printed: only the seed binary holds it. The seed comes from `go run ./scripts/bootstrap seed` (ergo's cache, else a download, else a build from the seed's source commit, each checked against the lock's digest), so the test is in the full tier. Each seed run is bounded by proclimit and runs in its own process group.

## Done (the law)
From the repository root, this line exits 0:
```
{ for f in internal/selfhostcheck/seed_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestFormatAgreesWithSeed' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/selfhostcheck:TestFormatAgreesWithSeed"],"rows":[["compiler/format/testdata/mutants.json","sh-precedence-loses-parens","nodel"],["compiler/format/testdata/mutants.json","sh-align-counts-bytes","nodel"],["compiler/format/testdata/mutants.json","sh-align-taper-overpads","nodel"],["compiler/format/testdata/mutants.json","sh-trailing-comment-unaligned","nodel"],["compiler/format/testdata/mutants.json","sh-clause-comment-joins-next","nodel"],["compiler/format/testdata/mutants.json","sh-blank-kept-before-comma","nodel"],["compiler/format/testdata/mutants.json","sh-slice-blanks-one-index","nodel"],["compiler/format/testdata/mutants.json","sh-union-ignores-variant-span","nodel"],["compiler/syntax/testdata/mutants.json","sh-if-end-ignores-else","nodel"],["internal/selfhostcheck/testdata/mutants.json","fmt-seed-oracle-is-self","gap","internal/selfhostcheck/seed_test.go"],["compiler/format/testdata/mutants.json","sh-raw-string-not-split","nodel"]]}' && go vet ./internal/selfhostcheck; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/selfhostcheck/seed_test.go`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete internal/selfhostcheck/seed_test.go. Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `fmt-seed-oracle-is-self` (internal/selfhostcheck/testdata/mutants.json; gap `go-tree: internal/selfhostcheck/seed_test.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- compiler/CHANGES-since-seed.md: line 3: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- compiler/README.md: line 3: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- compiler/format/format.ergo: line 5: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- docs/specs/formatting.md: line 49: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/selfhostcheck/doc.go: line 5: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/selfhostcheck/draws_test.go: line 90: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/selfhostcheck/format_test.go: lines 29, 188: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/bootstrap/main.go: line 24: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/selfhostcheck/seed_test.go, compiler/format/testdata/mutants.json, compiler/syntax/testdata/mutants.json, internal/selfhostcheck/testdata/mutants.json, compiler/CHANGES-since-seed.md, compiler/README.md, compiler/format/format.ergo, docs/specs/formatting.md, internal/selfhostcheck/doc.go, internal/selfhostcheck/draws_test.go, internal/selfhostcheck/format_test.go, scripts/bootstrap/main.go. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/selfhostcheck && go test -count=1 -run '^$' ./internal/selfhostcheck`
2. `go run ./scripts/mutants -check-apply compiler/format`, `go run ./scripts/mutants -check-apply compiler/syntax`, `go run ./scripts/mutants -check-apply internal/selfhostcheck`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-selfhostcheck-seed (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-SELFHOSTCHECK-SEED, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
