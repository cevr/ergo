# OFF-GO-STD-DENSE-STD-DENSE-LOWER (branch ember/off-go-std-dense-std-dense-lower, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
5 ledger rows of the Ergo package std/dense are killed only by the Go tests `internal/stage0/lower:TestDenseLowersFlat`, `internal/stage0/lower:TestDenseFlatTableRegrowsOnce`, `internal/stage0/lower:TestDensePutGrowsLinearly`, `internal/stage0/lower:TestDenseStringsCounts` (internal/stage0/lower/std_dense_lower_test.go): `dense-put-copies`, `dense-at-through-get`, `dense-strings-spans-chained`, `dense-strings-settles-every-text`, `dense-flat-grows` (ledger internal/stage0/stdlib/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. These rows also name the Go test beside an Ergo killer; drop only that killer from them: `builtin-cap-copies` (internal/stage0/lower/testdata/mutants.json), `withcapacity-not-pure` (internal/stage0/lower/testdata/mutants.json). The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestDenseLowersFlat` (internal/stage0/lower/std_dense_lower_test.go): TestDenseLowersFlat holds the one promised fact of Dense stores 4 on the lowered Go, in process: Put, At and Rows lower to an append, a slice index and a field read, with no call but those of denseFlatCallees, no environment and no poll. It kills dense-at-through-get.
- `TestDenseFlatTableRegrowsOnce` (internal/stage0/lower/std_dense_lower_test.go): TestDenseFlatTableRegrowsOnce is the growth guard of a table of rows of no size (Dense stores 4, SL2b): Go grows such a slice on every append, so a Put that does not take room for every id grows it on each of 4096 Puts. It reads the room the program's table has at the end: room for every id, taken once, so no Put after it calls growslice; and that a table of int rows, at every length to 600, never takes that room. It kills dense-flat-grows and builtin-cap-copies (cap of a copy took an int table for one of rows of no size). It builds Go because the room of a slice is the built program's (Go's growslice); no in-process check observes it.
- `TestDensePutGrowsLinearly` (internal/stage0/lower/std_dense_lower_test.go): TestDensePutGrowsLinearly is the growth guard of Dense stores 4: it counts the bytes Put allocates at n and 2n rows. It kills dense-put-copies. It builds Go because it counts the allocations of the built program (runtime.MemStats); no in-process check observes them.
- `TestDenseStringsCounts` (internal/stage0/lower/std_dense_lower_test.go): TestDenseStringsCounts is Strings' counted receipt and growth guard (Dense stores 4): the bytes and allocations of interning n and 2n words in dense.Strings and in a hand-Go map[string]uint32, logged, with Strings' bytes at 2n at most three times n. It kills dense-strings-settles-every-text. It builds Go because it counts the allocations of the built program (runtime.MemStats); no in-process check observes them.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -n -E '^func (TestDenseLowersFlat|TestDensePutGrowsLinearly|TestDenseStringsCounts)\(' -- 'internal/stage0/lower/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestDenseLowersFlat|TestDensePutGrowsLinearly|TestDenseStringsCounts' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestDenseLowersFlat","internal/stage0/lower:TestDensePutGrowsLinearly","internal/stage0/lower:TestDenseStringsCounts"],"rows":[["internal/stage0/lower/testdata/mutants.json","builtin-cap-copies","nodel"],["internal/stage0/lower/testdata/mutants.json","withcapacity-not-pure","gap","runtime/v1/data.go"],["internal/stage0/stdlib/testdata/mutants.json","dense-put-copies","gone"],["std/dense/testdata/mutants.json","dense-put-copies","ergo"],["internal/stage0/stdlib/testdata/mutants.json","dense-at-through-get","gone"],["std/dense/testdata/mutants.json","dense-at-through-get","ergo"],["internal/stage0/stdlib/testdata/mutants.json","dense-strings-spans-chained","gone"],["std/dense/testdata/mutants.json","dense-strings-spans-chained","ergo"],["internal/stage0/stdlib/testdata/mutants.json","dense-strings-settles-every-text","gone"],["std/dense/testdata/mutants.json","dense-strings-settles-every-text","ergo"],["internal/stage0/stdlib/testdata/mutants.json","dense-flat-grows","gone"],["std/dense/testdata/mutants.json","dense-flat-grows","ergo"]]}' && m=$(mktemp /tmp/gf-std-dense-std-dense-low.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(dense-put-copies|dense-at-through-get|dense-strings-spans-chained|dense-strings-settles-every-text|dense-flat-grows)$' std/dense 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go tests above, the rows in their ledger, and std/dense's .ergo files and laws.
2. Write in std/dense the Ergo law (a property over drawn inputs) or test (fixed cases; one test per rule) that states what the Go test holds and kills each row, beside the declaration it is about (not at the end of a file); prefer one law per behaviour that kills several rows over one per row. Name it as the rows' killer and anchor.tests (`std/dense:law:<Law>` or `std/dense:<TestName>`). Each row is then killed fresh by its Ergo killer alone.
3. Move the 5 rows out of the shared Go ledger into std/dense/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger: {"about": ..., "mutants": [...]}): delete only these rows from internal/stage0/stdlib/testdata/mutants.json (by name: dense-put-copies, dense-at-through-get, dense-strings-spans-chained, dense-strings-settles-every-text, dense-flat-grows), touch no other row, reorder and reformat nothing in that file; add each to the package's ledger unchanged except its killers and anchor.
4. Delete internal/stage0/lower/std_dense_lower_test.go. In each shared registry change only the lines listed under "Registry lines".
4c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [] , drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `withcapacity-not-pure` (internal/stage0/lower/testdata/mutants.json; gap `go-tree: runtime/v1/data.go; goes with the Go`). List them in your report.
4d. Oracle exception (the ruling below): `internal/stage0/lower:TestDenseFlatTableRegrowsOnce` kills rows whose mutant sits in internal/stage0/lower or internal/stage0/check (`builtin-cap-copies`). Leave that test, the declarations it uses, its registry lines and those rows alone, and say so in your report. Step 4 deletes only `TestDenseLowersFlat`, `TestDensePutGrowsLinearly`, `TestDenseStringsCounts` and the declarations only they use (not the whole file); registry lines of the kept test stay.
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- scripts/gate/test-work.json: delete the keys "TestDenseLowersFlat", "TestDensePutGrowsLinearly", "TestDenseStringsCounts" (lines 220, 225, 226, with the object it opens if it spans lines) under the package key of the deleted test; keep the JSON valid (no trailing comma)
- docs/spec/stdlib.md: line 2490: reword only the sentence that names the deleted test (name the Ergo law or test that now holds it), nothing else

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: OFF-GO-STD-DENSE-COUNTED-USEN, OFF-GO-STD-URL-STD-URL-LAWS, OFF-GO-STD-FSTEST-FSTEST-APPEND, OFF-GO-STD-TEXT-TEXTWIDTH, OFF-GO-STD-SEMVER-STD-SEMVER, OFF-GO-STD-CMP-ORDER-LAWS, OFF-GO-STD-UI-UI-EXPLORE-LAWS, OFF-GO-COMPILER-SYNTAX-HOST-FILESTAT, OFF-GO-STD-TEXT-TEXT-WIDTH-LAWS, OFF-GO-STD-TOML-STD-TOML, OFF-GO-STD-PUBSUB-STD-PUBSUB, OFF-GO-STD-SEMVER-SEMVER-NODE, OFF-GO-STD-SIGNAL-SIGNAL, OFF-GO-COMPILER-FORMAT-WIREKEYS, OFF-GO-STD-UI-STD-UI-BOUNDARY, OFF-GO-STD-UI-TEST-TRACE, OFF-GO-STD-CODE-STD-CODE, OFF-GO-STD-HTTP-STD-HTTP-NETWORK, OFF-GO-STD-IO-STD-IO-LINES, OFF-GO-STD-CORE-IMPORTS, OFF-GO-STD-XML-STD-XML-ROWS, OFF-GO-STD-BENCH-STD-BENCH-REF, OFF-GO-STD-TEXT-STD-SPAN, OFF-GO-STD-UI-LAYOUT-STD-LAYOUT, OFF-GO-STD-CONFIG-STD-CONFIG-REDACTED, OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA, OFF-GO-STD-XML-STD-XML, OFF-GO-STD-HTTP-NATIVESHTTP, OFF-GO-STD-CONFIG-STD-CONFIG, OFF-GO-STD-JSON-JSON-RAW, OFF-GO-STD-SQL-STD-SQL, OFF-GO-STD-LOG-STD-LOG, OFF-GO-STD-JSON-STD-JSON, OFF-GO-STD-CACHE-STD-CACHE, OFF-GO-STD-TRACE-TRACE-WIDE, OFF-GO-STD-SYNC-STD-SYNC, OFF-GO-STD-STREAM-STD-STREAM, OFF-GO-STD-MARKDOWN-MARKDOWN, OFF-GO-STD-RAND-STD-RAND, OFF-GO-STD-STRINGS-STD-TEXT2, OFF-GO-STD-PROMPT-STD-PROMPT, OFF-GO-STD-JSONSCHEMA-SCHEMA, OFF-GO-STD-TIME-STD-TIME, OFF-GO-STD-DECIMAL-STD-DECIMAL, OFF-GO-STD-JSON-STD-JSON-LOOSE, OFF-GO-STD-HTML-STD-HTML, OFF-GO-STD-SCHEDULE-STD-SCHEDULE, OFF-GO-STD-ZLIB-STDCOPIES, OFF-GO-STD-TESTING-ALLOCS, OFF-GO-STD-PROCESS-PROCESS-ALLOC, OFF-GO-STD-TZ-STD-TZ-ALLOCS, OFF-GO-STD-HTML-TEMPLATE, OFF-GO-STD-JSON-EVENTS-COUNT-LINUX, OFF-GO-STD-FS-STD-MAPPED, OFF-GO-STD-FS-FSLINK, OFF-GO-STD-MATH-MATH-TRIG-LAWS, OFF-GO-STD-GOSTD-SRC-OS-HOST-FILES, OFF-GO-STD-COLLECTIONS-STD-ROLES, OFF-GO-STD-FS-STD-FS-TREES, OFF-GO-STD-CODEC-STD-CODEC, OFF-GO-STD-PROCESS-PROCESS-CHILD, OFF-GO-STD-REGEX-REGEX, OFF-GO-STD-ARCHIVE-ARCHIVE, OFF-GO-STD-JSON-JSON-STREAM, OFF-GO-STD-FSTEST-STD-FS-MEMORY, OFF-GO-STD-ACTOR-ACTOR-P3, OFF-GO-STD-SLICES-VALUES, OFF-GO-STD-UI-STD-UI-TEXT, OFF-GO-STD-OS-HOST-HOST.

Units of the same package work on it at the same time (OFF-GO-STD-DENSE-COUNTED-USEN): add new rows at the END of std/dense/testdata/mutants.json (create it only if absent at your base; if a sibling created it first, the root joins both), put a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
std/dense/ (its .ergo files and testdata/), internal/stage0/lower/testdata/mutants.json, internal/stage0/stdlib/testdata/mutants.json, std/dense/testdata/mutants.json, internal/stage0/lower/std_dense_lower_test.go, docs/spec/stdlib.md, scripts/gate/test-work.json, std/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./dense && ../bin/ergo fmt --check ./dense'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./dense'`
3. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply std/dense`, `go run ./scripts/mutants -check-apply internal/stage0/lower`, `go run ./scripts/mutants -check-apply internal/stage0/stdlib`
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
Push your head to origin as ember/off-go-std-dense-std-dense-lower (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-STD-DENSE-STD-DENSE-LOWER, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
