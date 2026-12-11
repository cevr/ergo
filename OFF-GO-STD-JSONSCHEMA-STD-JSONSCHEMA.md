# OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA (branch ember/off-go-std-jsonschema-std-jsonschema, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
16 ledger rows of the Ergo package std/jsonschema are killed only by the Go test `internal/stage0/lower:TestStdJSONSchemaLawsRun` (internal/stage0/lower/std_jsonschema_test.go): `jsonschema-integer-takes-fraction`, `jsonschema-integer-by-spelling`, `jsonschema-ref-to-url`, `jsonschema-ref-ignored`, `jsonschema-ref-loop-fits`, `jsonschema-required-ignored`, `jsonschema-properties-ignored`, `jsonschema-additional-ignored`, `jsonschema-anyof-takes-all`, `jsonschema-const-ignored`, `jsonschema-prefix-any-length`, `jsonschema-items-ignored`, `jsonschema-maxitems-ignored`, `jsonschema-keyword-kind-unchecked`, `jsonschema-encoded-stale-text`, `jsonschema-new-encoded-optional` (ledger internal/stage0/stdlib/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. These rows also name the Go test beside an Ergo killer; drop only that killer from them: `i20-handover-elem-inferred` (internal/stage0/lower/testdata/mutants.json). The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestStdJSONSchemaLawsRun` (internal/stage0/lower/std_jsonschema_test.go): TestStdJSONSchemaLawsRun runs std jsonschema's laws as the probe's tests with --seed 1; lawledger.Run holds that the probe restates exactly the ledger's jsonschema laws, each with the row's statement, and that each passed. The jsonschema-* mutants of the std mutant ledger name it. It builds Go because each law is an Ergo test the built probe runs, as TestStdCronLawsRun's are.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (a scratch path under /tmp may be any scratch directory of yours):
```
{ python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":[],"rows":[["internal/stage0/lower/testdata/mutants.json","i20-handover-elem-inferred","nodel"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-integer-takes-fraction","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-integer-takes-fraction","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-integer-by-spelling","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-integer-by-spelling","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-ref-to-url","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-ref-to-url","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-ref-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-ref-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-ref-loop-fits","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-ref-loop-fits","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-required-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-required-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-properties-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-properties-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-additional-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-additional-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-anyof-takes-all","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-anyof-takes-all","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-const-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-const-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-prefix-any-length","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-prefix-any-length","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-items-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-items-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-maxitems-ignored","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-maxitems-ignored","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-keyword-kind-unchecked","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-keyword-kind-unchecked","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-encoded-stale-text","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-encoded-stale-text","ergo"],["internal/stage0/stdlib/testdata/mutants.json","jsonschema-new-encoded-optional","gone"],["std/jsonschema/testdata/mutants.json","jsonschema-new-encoded-optional","ergo"]]}' && m=$(mktemp /tmp/gf-std-jsonschema-std-json.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(jsonschema-integer-takes-fraction|jsonschema-integer-by-spelling|jsonschema-ref-to-url|jsonschema-ref-ignored|jsonschema-ref-loop-fits|jsonschema-required-ignored|jsonschema-properties-ignored|jsonschema-additional-ignored|jsonschema-anyof-takes-all|jsonschema-const-ignored|jsonschema-prefix-any-length|jsonschema-items-ignored|jsonschema-maxitems-ignored|jsonschema-keyword-kind-unchecked|jsonschema-encoded-stale-text|jsonschema-new-encoded-optional)$' std/jsonschema 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `std/jsonschema/testdata/mutants.json: no row jsonschema-new-encoded-optional`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go test above, the rows in their ledger, and std/jsonschema's .ergo files and laws.
2. The Go test is a law runner: it runs laws that are already written in std/jsonschema (internal/lawledger/testdata/runners.txt names them; lines below). For each row find the law that kills it natively and name it: killer and anchor.tests `std/jsonschema:law:<Law>` (copy the spelling of a neighbouring row's Ergo killer). Where no existing law kills a row, add the law (a property over drawn inputs) or test (fixed cases; one test per rule) beside the declaration it is about. Each row is then killed fresh by its Ergo killer alone.
3. Move the 16 rows out of the shared Go ledger into std/jsonschema/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger: {"about": ..., "mutants": [...]}): delete only these rows from internal/stage0/stdlib/testdata/mutants.json (by name: jsonschema-integer-takes-fraction, jsonschema-integer-by-spelling, jsonschema-ref-to-url, jsonschema-ref-ignored, jsonschema-ref-loop-fits, jsonschema-required-ignored, jsonschema-properties-ignored, jsonschema-additional-ignored, jsonschema-anyof-takes-all, jsonschema-const-ignored, jsonschema-prefix-any-length, jsonschema-items-ignored, jsonschema-maxitems-ignored, jsonschema-keyword-kind-unchecked, jsonschema-encoded-stale-text, jsonschema-new-encoded-optional), touch no other row, reorder and reformat nothing in that file; add each to the package's ledger unchanged except its killers and anchor.
4. Delete internal/stage0/lower/std_jsonschema_test.go. In each shared registry change only the lines listed under "Registry lines".
4d. Oracle exception (the ruling below): `internal/stage0/lower:TestStdJSONSchemaLawsRun` kills rows whose mutant sits in internal/stage0/lower or internal/stage0/check (`i20-handover-elem-inferred`). Leave that test, the declarations it uses, its registry lines and those rows alone, and say so in your report. This unit deletes no Go: skip step 4 and the Registry lines; drop the kept Go test only from the Ergo rows it re-points.
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none


## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: OFF-GO-STD-DENSE-COUNTED-USEN, OFF-GO-STD-URL-STD-URL-LAWS, OFF-GO-STD-FSTEST-FSTEST-APPEND, OFF-GO-STD-TEXT-TEXTWIDTH, OFF-GO-STD-SEMVER-STD-SEMVER, OFF-GO-STD-CMP-ORDER-LAWS, OFF-GO-STD-UI-UI-EXPLORE-LAWS, OFF-GO-COMPILER-SYNTAX-HOST-FILESTAT, OFF-GO-STD-TEXT-TEXT-WIDTH-LAWS, OFF-GO-STD-TOML-STD-TOML, OFF-GO-STD-PUBSUB-STD-PUBSUB, OFF-GO-STD-SEMVER-SEMVER-NODE, OFF-GO-STD-SIGNAL-SIGNAL, OFF-GO-COMPILER-FORMAT-WIREKEYS, OFF-GO-STD-UI-STD-UI-BOUNDARY, OFF-GO-STD-UI-TEST-TRACE, OFF-GO-STD-CODE-STD-CODE, OFF-GO-STD-HTTP-STD-HTTP-NETWORK, OFF-GO-STD-IO-STD-IO-LINES, OFF-GO-STD-CORE-IMPORTS, OFF-GO-STD-XML-STD-XML-ROWS, OFF-GO-STD-BENCH-STD-BENCH-REF, OFF-GO-STD-TEXT-STD-SPAN, OFF-GO-STD-UI-LAYOUT-STD-LAYOUT, OFF-GO-STD-CONFIG-STD-CONFIG-REDACTED, OFF-GO-STD-XML-STD-XML, OFF-GO-STD-HTTP-NATIVESHTTP, OFF-GO-STD-CONFIG-STD-CONFIG, OFF-GO-STD-JSON-JSON-RAW, OFF-GO-STD-SQL-STD-SQL, OFF-GO-STD-LOG-STD-LOG, OFF-GO-STD-JSON-STD-JSON, OFF-GO-STD-CACHE-STD-CACHE, OFF-GO-STD-DENSE-STD-DENSE-LOWER, OFF-GO-STD-TRACE-TRACE-WIDE, OFF-GO-STD-SYNC-STD-SYNC, OFF-GO-STD-STREAM-STD-STREAM, OFF-GO-STD-MARKDOWN-MARKDOWN, OFF-GO-STD-RAND-STD-RAND, OFF-GO-STD-STRINGS-STD-TEXT2, OFF-GO-STD-PROMPT-STD-PROMPT, OFF-GO-STD-JSONSCHEMA-SCHEMA, OFF-GO-STD-TIME-STD-TIME, OFF-GO-STD-DECIMAL-STD-DECIMAL, OFF-GO-STD-JSON-STD-JSON-LOOSE, OFF-GO-STD-HTML-STD-HTML, OFF-GO-STD-SCHEDULE-STD-SCHEDULE, OFF-GO-STD-ZLIB-STDCOPIES, OFF-GO-STD-TESTING-ALLOCS, OFF-GO-STD-PROCESS-PROCESS-ALLOC, OFF-GO-STD-TZ-STD-TZ-ALLOCS, OFF-GO-STD-HTML-TEMPLATE, OFF-GO-STD-JSON-EVENTS-COUNT-LINUX, OFF-GO-STD-FS-STD-MAPPED, OFF-GO-STD-FS-FSLINK, OFF-GO-STD-MATH-MATH-TRIG-LAWS, OFF-GO-STD-GOSTD-SRC-OS-HOST-FILES, OFF-GO-STD-COLLECTIONS-STD-ROLES, OFF-GO-STD-FS-STD-FS-TREES, OFF-GO-STD-CODEC-STD-CODEC, OFF-GO-STD-PROCESS-PROCESS-CHILD, OFF-GO-STD-REGEX-REGEX, OFF-GO-STD-ARCHIVE-ARCHIVE, OFF-GO-STD-JSON-JSON-STREAM, OFF-GO-STD-FSTEST-STD-FS-MEMORY, OFF-GO-STD-ACTOR-ACTOR-P3, OFF-GO-STD-SLICES-VALUES, OFF-GO-STD-UI-STD-UI-TEXT, OFF-GO-STD-OS-HOST-HOST.

Units of the same package work on it at the same time (OFF-GO-STD-JSONSCHEMA-SCHEMA): add new rows at the END of std/jsonschema/testdata/mutants.json (create it only if absent at your base; if a sibling created it first, the root joins both), put a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
std/jsonschema/ (its .ergo files and testdata/), internal/stage0/lower/testdata/mutants.json, internal/stage0/stdlib/testdata/mutants.json, std/jsonschema/testdata/mutants.json, internal/stage0/lower/std_jsonschema_test.go, std/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./jsonschema && ../bin/ergo fmt --check ./jsonschema'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./jsonschema'`
3. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply std/jsonschema`, `go run ./scripts/mutants -check-apply internal/stage0/lower`, `go run ./scripts/mutants -check-apply internal/stage0/stdlib`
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
Push your head to origin as ember/off-go-std-jsonschema-std-jsonschema (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
