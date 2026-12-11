# OFF-GO-STD-DENSE-COUNTED-USEN (branch ember/off-go-std-dense-counted-usen, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
1 ledger row of the Ergo package std/dense is killed only by the Go test `internal/stage0/lower:TestCountedUseNBelowZeroFaults` (internal/stage0/lower/counted_usen_test.go): `dense-usen-wraps` (ledger internal/stage0/lower/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestCountedUseNBelowZeroFaults` (internal/stage0/lower/counted_usen_test.go): TestCountedUseNBelowZeroFaults is the smallest repro of a fixed bug (CHECKED-CONVERSION): dense.UseN added uint32(n) to the count, so a negative n past the count wrapped it to about four billion holders and the value never left the set. Add gives a count of 0, so UseN of -2 is -2. The count is now the checked conversion of the int sum (types.md, Conversions 5): below zero is the defect. Run in process by the evaluator. Mutant only it kills (internal/stage0/lower/testdata/mutants.json): dense-usen-wraps.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (a scratch path under /tmp may be any scratch directory of yours):
```
{ for f in internal/stage0/lower/counted_usen_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestCountedUseNBelowZeroFaults' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
E=json.loads(sys.argv[1]);dl=set(E['del']);bad=[]
def nk(k):
  p,_,t=k.partition(':');return p+':'+t.split('/')[0]
def ergo(k):
  p=k.split(':')[0];return ':law:' in k or (p!='examples' and not p.startswith(('internal/','cmd/','scripts/','runtime')))
for L,n,m in E['rows']:
  try:
    d=json.load(open(L))
  except Exception:
    d=[]
  rs=[r for r in (d['mutants'] if isinstance(d,dict) else d) if r['name']==n]
  if m=='gone':
    bad+=[L+': '+n+' still here'] if rs else [];continue
  if len(rs)!=1:
    bad.append(L+': no row '+n);continue
  ks=rs[0].get('killers',[])+rs[0].get('anchor',{}).get('tests',[])
  if any(nk(k) in dl for k in ks) or (m=='ergo' and not (rs[0].get('killers') and all(ergo(k) for k in ks))):
    bad.append(L+': '+n+' still names a Go killer')
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestCountedUseNBelowZeroFaults"],"rows":[["internal/stage0/lower/testdata/mutants.json","dense-usen-wraps","gone"],["std/dense/testdata/mutants.json","dense-usen-wraps","ergo"]]}' && m=$(mktemp /tmp/gf-std-dense-counted-usen.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(dense-usen-wraps)$' std/dense 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/stage0/lower/counted_usen_test.go`; its rows clause alone (the python3 line) exits 1 with `internal/stage0/lower/testdata/mutants.json: dense-usen-wraps still here`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go test above, the rows in their ledger, and std/dense's .ergo files and laws.
2. Write in std/dense the Ergo law (a property over drawn inputs) or test (fixed cases; one test per rule) that states what the Go test holds and kills each row, beside the declaration it is about (not at the end of a file); prefer one law per behaviour that kills several rows over one per row. Name it as the rows' killer and anchor.tests (`std/dense:law:<Law>` or `std/dense:<TestName>`). Each row is then killed fresh by its Ergo killer alone.
3. Move the 1 row out of the shared Go ledger into std/dense/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger: {"about": ..., "mutants": [...]}): delete only these rows from internal/stage0/lower/testdata/mutants.json (by name: dense-usen-wraps), touch no other row, reorder and reformat nothing in that file; add each to the package's ledger unchanged except its killers and anchor.
4. Delete internal/stage0/lower/counted_usen_test.go. In each shared registry change only the lines listed under "Registry lines".
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none


## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: OFF-GO-STD-URL-STD-URL-LAWS, OFF-GO-COMPILER-SYNTAX-HOST-FILESTAT, OFF-GO-STD-TOML-STD-TOML, OFF-GO-COMPILER-FORMAT-WIREKEYS, OFF-GO-STD-UI-STD-UI-BOUNDARY, OFF-GO-STD-CODE-STD-CODE, OFF-GO-STD-HTTP-STD-HTTP-NETWORK, OFF-GO-STD-CONFIG-STD-CONFIG-REDACTED, OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA, OFF-GO-STD-CONFIG-STD-CONFIG, OFF-GO-STD-DENSE-STD-DENSE-LOWER, OFF-GO-STD-TESTING-ALLOCS, OFF-GO-STD-HTML-TEMPLATE.

## Writable
std/dense/ (its .ergo files and testdata/), internal/stage0/lower/testdata/mutants.json, std/dense/testdata/mutants.json, internal/stage0/lower/counted_usen_test.go, std/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./dense && ../bin/ergo fmt --check ./dense'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./dense'`
3. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply std/dense`, `go run ./scripts/mutants -check-apply internal/stage0/lower`
5. Format fixpoint: `bin/ergo fmt` on every .ergo file you touched once more, then `git diff --exit-code` (exit 0).
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rulings of the Ergo root that hold here
- ERGO-ONLY rows: a row the package's Ergo law or test kills alone lists ONLY Ergo killers in killers and anchor.tests; drop the Go killer and any regenerate step that served only the Go route.
- A row whose mutant is INVALID fresh (does not compile, or its "to" is not as `bin/ergo fmt` prints it): never set the ledger's refused string. You MAY re-shape it: same name, file and rule; the new from/to breaks the SAME behaviour at the same declaration, compiles, is fmt-printed, and is killed fresh by an Ergo killer of the package; quote the old and new from/to side by side. If no compiling mutant breaks that behaviour, the row goes under Left with the reason.
- A port deletes the Go it replaces in the same unit: no Go twin stays behind. If some row cannot be killed by any Ergo law or test, do NOT delete the Go test for the rest: change nothing, hand back blocked with each such row and why.
- If the mutant runner cannot build this package's Ergo tests in its coverage copy (the defect MUTANTS-COVERAGE-BUILD-OF-AN-ERGO-TEST-MEETS-NO-IR-BODY), stop and hand back blocked with the exact error line; that unit is being fixed elsewhere.

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
This is a BUMP head (it touches std or a stage0 Go ledger): its acceptance run is the Ergo root's on Linux. Push your head to origin as wf10/mac/off-go-std-dense-counted-usen (that ref only, no force) and report (OFF-GO-STD-DENSE-COUNTED-USEN, head40); run the Done and the accept lines here but claim no acceptance. Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
