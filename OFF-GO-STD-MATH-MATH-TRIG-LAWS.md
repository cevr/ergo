# OFF-GO-STD-MATH-MATH-TRIG-LAWS (branch ember/off-go-std-math-math-trig-laws, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
6 ledger rows of the Ergo package std/math are killed only by the Go test `internal/stage0/stdlib/pkgs:TestStdMathTrigLaws` (internal/stage0/stdlib/pkgs/math_trig_laws_test.go): `sq1-sin-is-cos`, `sq1-atan2-swapped`, `sq1-hypot-one-side`, `sq1-cbrt-is-sqrt`, `sq1-log2-is-log`, `sq1-acos-is-asin` (ledger internal/stage0/stdlib/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. These rows also name the Go test beside an Ergo killer; drop only that killer from them: `sq1-eval-cbrt-is-sqrt` (internal/stage0/eval/testdata/mutants.json). The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestStdMathTrigLaws` (internal/stage0/stdlib/pkgs/math_trig_laws_test.go): TestStdMathTrigLaws runs the trig laws of std math in process: a probe program that imports std math restates each law with the package's names qualified (its law `L` of each ledger key), and the evaluator runs the probe's laws over Go's own math functions (eval's natives, the functions a build calls); lawledger.Run holds that this runner restates exactly the ledger's rows that name it and that each passed. Mutants only it kills (internal/stage0/stdlib/testdata/mutants.json and internal/stage0/eval/testdata/mutants.json): sq1-sin-is-cos, sq1-atan2-swapped, sq1-hypot-one-side, sq1-cbrt-is-sqrt, sq1-log2-is-log, sq1-acos-is-asin, sq1-eval-cbrt-is-sqrt.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (a scratch path under /tmp may be any scratch directory of yours):
```
{ for f in internal/stage0/stdlib/pkgs/math_trig_laws_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestStdMathTrigLaws' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/stdlib/pkgs:TestStdMathTrigLaws"],"rows":[["internal/stage0/eval/testdata/mutants.json","sq1-eval-cbrt-is-sqrt","gap","internal/stage0/eval/nativesgo.go"],["internal/stage0/stdlib/testdata/mutants.json","sq1-sin-is-cos","gone"],["std/math/testdata/mutants.json","sq1-sin-is-cos","ergo"],["internal/stage0/stdlib/testdata/mutants.json","sq1-atan2-swapped","gone"],["std/math/testdata/mutants.json","sq1-atan2-swapped","ergo"],["internal/stage0/stdlib/testdata/mutants.json","sq1-hypot-one-side","gone"],["std/math/testdata/mutants.json","sq1-hypot-one-side","ergo"],["internal/stage0/stdlib/testdata/mutants.json","sq1-cbrt-is-sqrt","gone"],["std/math/testdata/mutants.json","sq1-cbrt-is-sqrt","ergo"],["internal/stage0/stdlib/testdata/mutants.json","sq1-log2-is-log","gone"],["std/math/testdata/mutants.json","sq1-log2-is-log","ergo"],["internal/stage0/stdlib/testdata/mutants.json","sq1-acos-is-asin","gone"],["std/math/testdata/mutants.json","sq1-acos-is-asin","ergo"]]}' && m=$(mktemp /tmp/gf-std-math-math-trig-laws.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(sq1-sin-is-cos|sq1-atan2-swapped|sq1-hypot-one-side|sq1-cbrt-is-sqrt|sq1-log2-is-log|sq1-acos-is-asin)$' std/math 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/stage0/stdlib/pkgs/math_trig_laws_test.go`; its rows clause alone (the python3 line) exits 1 with `internal/stage0/eval/testdata/mutants.json: sq1-eval-cbrt-is-sqrt is not the go-tree gap row`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
0. At the base this package's own `ergo test` fails (`FAIL law PureElementaryAgreesWithGo`). If it still fails at your base, hand back blocked with that line and change nothing; this unit waits on that package's tests going green.
1. Read the Go test above, the rows in their ledger, and std/math's .ergo files and laws.
2. The Go test is a law runner: it runs laws that are already written in std/math (internal/lawledger/testdata/runners.txt names them; lines below). For each row find the law that kills it natively and name it: killer and anchor.tests `std/math:law:<Law>` (copy the spelling of a neighbouring row's Ergo killer). Where no existing law kills a row, add the law (a property over drawn inputs) or test (fixed cases; one test per rule) beside the declaration it is about. Each row is then killed fresh by its Ergo killer alone.
3. Move the 6 rows out of the shared Go ledger into std/math/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger: {"about": ..., "mutants": [...]}): delete only these rows from internal/stage0/stdlib/testdata/mutants.json (by name: sq1-sin-is-cos, sq1-atan2-swapped, sq1-hypot-one-side, sq1-cbrt-is-sqrt, sq1-log2-is-log, sq1-acos-is-asin), touch no other row, reorder and reformat nothing in that file; add each to the package's ledger unchanged except its killers and anchor.
4. Delete internal/stage0/stdlib/pkgs/math_trig_laws_test.go. In each shared registry change only the lines listed under "Registry lines".
4c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [] , drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `sq1-eval-cbrt-is-sqrt` (internal/stage0/eval/testdata/mutants.json; gap `go-tree: internal/stage0/eval/nativesgo.go; goes with the Go`). List them in your report.
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: change the runner of each line to `none` (tab-separated, as the file's other `none` lines), nothing else: lines 750, 751, 752, 753, 754, 755, 756, 757, 762, 763, 764, 765, 766: `math AcosInRange<TAB>TestStdMathTrigLaws`, `math AsinIsOdd<TAB>TestStdMathTrigLaws`, `math Atan2IsAtanOnTheRight<TAB>TestStdMathTrigLaws`, …
- docs/spec/stdlib.md: line 512: reword only the sentence that names the deleted test (name the Ergo law or test that now holds it), nothing else

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: OFF-GO-STD-URL-STD-URL-LAWS, OFF-GO-STD-FSTEST-FSTEST-APPEND, OFF-GO-STD-TEXT-TEXTWIDTH, OFF-GO-STD-SEMVER-STD-SEMVER, OFF-GO-STD-CMP-ORDER-LAWS, OFF-GO-STD-UI-UI-EXPLORE-LAWS, OFF-GO-STD-TEXT-TEXT-WIDTH-LAWS, OFF-GO-STD-TOML-STD-TOML, OFF-GO-STD-PUBSUB-STD-PUBSUB, OFF-GO-STD-SEMVER-SEMVER-NODE, OFF-GO-STD-HTTP-NATIVEREADS, OFF-GO-STD-SIGNAL-SIGNAL, OFF-GO-STD-UI-STD-UI-BOUNDARY, OFF-GO-STD-UI-TEST-TRACE, OFF-GO-STD-CODE-STD-CODE, OFF-GO-STD-HTTP-STD-HTTP-NETWORK, OFF-GO-STD-IO-STD-IO-LINES, OFF-GO-STD-CORE-IMPORTS, OFF-GO-STD-XML-STD-XML-ROWS, OFF-GO-STD-BENCH-STD-BENCH-REF, OFF-GO-STD-TEXT-STD-SPAN, OFF-GO-STD-UI-LAYOUT-STD-LAYOUT, OFF-GO-STD-CONFIG-STD-CONFIG-REDACTED, OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA, OFF-GO-STD-XML-STD-XML, OFF-GO-STD-HTTP-NATIVESHTTP, OFF-GO-STD-CONFIG-STD-CONFIG, OFF-GO-STD-JSON-JSON-RAW, OFF-GO-STD-SQL-STD-SQL, OFF-GO-STD-LOG-STD-LOG, OFF-GO-STD-JSON-STD-JSON, OFF-GO-STD-CACHE-STD-CACHE, OFF-GO-STD-DENSE-STD-DENSE-LOWER, OFF-GO-STD-TRACE-TRACE-WIDE, OFF-GO-STD-SYNC-STD-SYNC, OFF-GO-STD-STREAM-STD-STREAM, OFF-GO-STD-MARKDOWN-MARKDOWN, OFF-GO-STD-RAND-STD-RAND, OFF-GO-STD-STRINGS-STD-TEXT2, OFF-GO-STD-PROMPT-STD-PROMPT, OFF-GO-STD-JSONSCHEMA-SCHEMA, OFF-GO-STD-TIME-STD-TIME, OFF-GO-STD-DECIMAL-STD-DECIMAL, OFF-GO-STD-JSON-STD-JSON-LOOSE, OFF-GO-STD-HTML-STD-HTML, OFF-GO-STD-SCHEDULE-STD-SCHEDULE, OFF-GO-STD-ZLIB-STDCOPIES, OFF-GO-STD-TESTING-ALLOCS, OFF-GO-STD-PROCESS-PROCESS-ALLOC, OFF-GO-STD-TZ-STD-TZ-ALLOCS, OFF-GO-STD-HTML-TEMPLATE, OFF-GO-STD-JSON-EVENTS-COUNT-LINUX, OFF-GO-STD-FS-STD-MAPPED, OFF-GO-STD-FS-FSLINK, OFF-GO-STD-COLLECTIONS-STD-ROLES, OFF-GO-STD-FS-STD-FS-TREES, OFF-GO-STD-PROVIDERMAP, OFF-GO-STD-CODEC-STD-CODEC, OFF-GO-STD-PROCESS-PROCESS-CHILD, OFF-GO-STD-REGEX-REGEX, OFF-GO-STD-ARCHIVE-ARCHIVE, OFF-GO-STD-JSON-JSON-STREAM, OFF-GO-STD-FSTEST-STD-FS-MEMORY, OFF-GO-STD-ACTOR-ACTOR-P3, OFF-GO-STD-SLICES-VALUES, OFF-GO-STD-UI-STD-UI-TEXT, OFF-GO-STD-OS-HOST-HOST.

## Writable
std/math/ (its .ergo files and testdata/), internal/stage0/eval/testdata/mutants.json, internal/stage0/stdlib/testdata/mutants.json, std/math/testdata/mutants.json, internal/stage0/stdlib/pkgs/math_trig_laws_test.go, docs/spec/stdlib.md, internal/lawledger/testdata/runners.txt, std/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./math && ../bin/ergo fmt --check ./math'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./math'`
3. `go vet ./internal/stage0/stdlib/pkgs && go test -count=1 -run '^$' ./internal/stage0/stdlib/pkgs` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply std/math`, `go run ./scripts/mutants -check-apply internal/stage0/eval`, `go run ./scripts/mutants -check-apply internal/stage0/stdlib`
5. Format fixpoint: `bin/ergo fmt` on every .ergo file you touched once more, then `git diff --exit-code` (exit 0).
6. `go test -count=1 -run '^TestStdLawLedger$' ./internal/stage0/stdlib`
7. `go run ./scripts/residue`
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
Push your head to origin as ember/off-go-std-math-math-trig-laws (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-STD-MATH-MATH-TRIG-LAWS, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
