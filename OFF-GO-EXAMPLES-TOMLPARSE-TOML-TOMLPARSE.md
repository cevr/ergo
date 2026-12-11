# OFF-GO-EXAMPLES-TOMLPARSE-TOML-TOMLPARSE (branch ember/off-go-examples-tomlparse-toml-tomlparse, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
5 ledger rows of the Ergo package examples/tomlparse/toml are killed only by the Go test `cmd/ergo:TestTOMLParseAgreesWithControl` (cmd/ergo/tomlparse_test.go): `tomlparse-dotted-keys-extend-a-header-table`, `tomlparse-closing-quotes-keep-one-too-few`, `tomlparse-leading-zero-accepted`, `tomlparse-surrogate-escape-accepted`, `tomlparse-utf8-unchecked` (ledger examples/tomlparse/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestTOMLParseAgreesWithControl` (cmd/ergo/tomlparse_test.go): TestTOMLParseAgreesWithControl is the correctness property of examples/tomlparse (a TOML 1.0 parser written in Ergo): the Ergo program and the hand Go control (testdata/tomlparse/control) read TOML as two references say it reads. - toml-test (pinned in the example's testdata, its TOML 1.0 file list): each valid file prints, with `json`, the tagged JSON the suite gives, compared as toml-test compares it (floats as numbers, dates and times as times); each invalid file fails with status 1. The file printed again with `fmt` reads back to the same JSON. - Seeded generated documents: a tree drawn first and written as TOML in a random one of its forms (every string form, integers in each base, dotted keys, inline tables, [headers], [[arrays of tables]], comments, CRLF) must print the tree's tagged JSON byte for byte; the same text with a key defined once more must fail; and the text with one to three bytes changed, which no reference reads, must print the same on both binaries. - The `tomlparse gen` workload at two sizes. Every run's standard output, standard error and status must be the same on both binaries. A failing seed prints the document and its replay command. It builds Go because the programs under test are the linked binaries: the Ergo program reads its file through the host and ends with os.Exit, and the control is Go; no in-process check runs either. Each run is bounded by proclimit, and the test waits for its exit. It kills the example's mutants that no law sees (examples/tomlparse/ testdata/mutants.json).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (a scratch path under /tmp may be any scratch directory of yours):
```
{ for f in cmd/ergo/tomlparse_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestTOMLParseAgreesWithControl' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["cmd/ergo:TestTOMLParseAgreesWithControl"],"rows":[["examples/tomlparse/testdata/mutants.json","tomlparse-dotted-keys-extend-a-header-table","ergo"],["examples/tomlparse/testdata/mutants.json","tomlparse-closing-quotes-keep-one-too-few","ergo"],["examples/tomlparse/testdata/mutants.json","tomlparse-leading-zero-accepted","ergo"],["examples/tomlparse/testdata/mutants.json","tomlparse-surrogate-escape-accepted","ergo"],["examples/tomlparse/testdata/mutants.json","tomlparse-utf8-unchecked","ergo"]]}' && m=$(mktemp /tmp/gf-examples-tomlparse-toml.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(tomlparse-dotted-keys-extend-a-header-table|tomlparse-closing-quotes-keep-one-too-few|tomlparse-leading-zero-accepted|tomlparse-surrogate-escape-accepted|tomlparse-utf8-unchecked)$' examples/tomlparse 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: cmd/ergo/tomlparse_test.go`; its rows clause alone (the python3 line) exits 1 with `examples/tomlparse/testdata/mutants.json: tomlparse-dotted-keys-extend-a-header-table still names a Go killer`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go test above, the rows in their ledger, and examples/tomlparse/toml's .ergo files and laws.
2. Write in examples/tomlparse/toml the Ergo law (a property over drawn inputs) or test (fixed cases; one test per rule) that states what the Go test holds and kills each row, beside the declaration it is about (not at the end of a file); prefer one law per behaviour that kills several rows over one per row. Name it as the rows' killer and anchor.tests (`examples/tomlparse/toml:law:<Law>` or `examples/tomlparse/toml:<TestName>`). Each row is then killed fresh by its Ergo killer alone.
3. Re-point the rows in place (killers and anchor only).
4. Delete cmd/ergo/tomlparse_test.go. In each shared registry change only the lines listed under "Registry lines".
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- examples/tomlparse/README.md: line 90: reword only the sentence that names the deleted test (name the Ergo law or test that now holds it), nothing else
- examples/tomlparse/testdata/toml-test-96fd0884/SOURCE: line 1: reword only the sentence that names the deleted test (name the Ergo law or test that now holds it), nothing else

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: none in this run.

## Writable
examples/tomlparse/toml/ (its .ergo files and testdata/), examples/tomlparse/testdata/mutants.json, cmd/ergo/tomlparse_test.go, examples/tomlparse/README.md, examples/tomlparse/testdata/toml-test-96fd0884/SOURCE. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/tomlparse && ../../bin/ergo lint ./toml && ../../bin/ergo fmt --check ./toml'`
2. `sh -c 'cd examples/tomlparse && ../../bin/ergo test --fresh -j 2 ./toml'`
3. `go vet ./cmd/ergo && go test -count=1 -run '^$' ./cmd/ergo` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply examples/tomlparse`
5. Format fixpoint: `bin/ergo fmt` on every .ergo file you touched once more, then `git diff --exit-code` (exit 0).
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rulings of the Ergo root that hold here
- ERGO-ONLY rows: a row the package's Ergo law or test kills alone lists ONLY Ergo killers in killers and anchor.tests; drop the Go killer and any regenerate step that served only the Go route.
- A row whose mutant is INVALID fresh (does not compile, or its "to" is not as `bin/ergo fmt` prints it): never set the ledger's refused string. You MAY re-shape it: same name, file and rule; the new from/to breaks the SAME behaviour at the same declaration, compiles, is fmt-printed, and is killed fresh by an Ergo killer of the package; quote the old and new from/to side by side. If no compiling mutant breaks that behaviour, the row goes under Left with the reason.
- A port deletes the Go it replaces in the same unit: no Go twin stays behind. If some row cannot be killed by any Ergo law or test, do NOT delete the Go test for the rest: change nothing, hand back blocked with each such row and why.
- If the mutant runner's coverage copy fails with "has a Go body as well as an IR body", merge origin wf10/mutants-coverage-build-of-an-ergo-test-meets-no-ir-body (c379e3b325, on main with Landing 507) into your branch and go on.

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-examples-tomlparse-toml-tomlparse (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-EXAMPLES-TOMLPARSE-TOML-TOMLPARSE, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
