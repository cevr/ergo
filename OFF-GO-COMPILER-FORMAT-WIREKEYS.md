# OFF-GO-COMPILER-FORMAT-WIREKEYS (branch ember/off-go-compiler-format-wirekeys, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
1 ledger row of the Ergo package compiler/format is killed only by the Go tests `internal/stage0/check:TestWireKeysDeclared`, `internal/stage0/check:TestWireKeyDiagnostics`, `internal/stage0/check:TestWireKeysFollowTheRule` (internal/stage0/check/wirekeys_test.go): `gw-format` (ledger internal/stage0/check/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. These rows also name the Go test beside an Ergo killer; drop only that killer from them: `gw-key` (internal/stage0/check/testdata/mutants.json), `gw-origin` (internal/stage0/check/testdata/mutants.json), `gw-invalid` (internal/stage0/check/testdata/mutants.json), `gw-tag` (internal/stage0/check/testdata/mutants.json), `rpc-c2 wire keys keep their case` (internal/stage0/check/testdata/mutants.json), `wire-initialism-last-capital` (internal/stage0/check/testdata/mutants.json), `wire-initialism-whole-run` (internal/stage0/check/testdata/mutants.json), `wire-key-clash` (internal/stage0/check/testdata/mutants.json), `l11-l5` (internal/stage0/lower/testdata/mutants.json). The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestWireKeysDeclared` (internal/stage0/check/wirekeys_test.go): TestWireKeysDeclared catches gw-key, gw-origin and gw-format: ignoring an explicit key, losing it through inclusion/instantiation, or dropping it in formatting. The implicit-key property never declares a key. Each seed reaches both an explicit/implicit collision and a renamed non-collision.
- `TestWireKeyDiagnostics` (internal/stage0/check/wirekeys_test.go): TestWireKeyDiagnostics catches gw-invalid and gw-group. These diagnostic text rows cover invalid metadata, which the valid-key property cannot draw.
- `TestWireKeysFollowTheRule` (internal/stage0/check/wirekeys_test.go): TestWireKeysFollowTheRule is the H3 property. Over generated exported names, check.WireFieldName (the one key mapper of the codec, the TS projection and ergo gen rpc) agrees with the reference; and a record with generated fields is wire exactly when their keys differ, the S108 naming both fields and their key when two meet. A failing seed prints the names and the replay command.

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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":[],"rows":[["internal/stage0/check/testdata/mutants.json","gw-key","nodel"],["internal/stage0/check/testdata/mutants.json","gw-origin","nodel"],["internal/stage0/check/testdata/mutants.json","gw-invalid","nodel"],["internal/stage0/check/testdata/mutants.json","gw-format","gone"],["compiler/format/testdata/mutants.json","gw-format","ergo"],["internal/stage0/check/testdata/mutants.json","gw-tag","nodel"],["internal/stage0/check/testdata/mutants.json","rpc-c2 wire keys keep their case","nodel"],["internal/stage0/check/testdata/mutants.json","wire-initialism-last-capital","nodel"],["internal/stage0/check/testdata/mutants.json","wire-initialism-whole-run","nodel"],["internal/stage0/check/testdata/mutants.json","wire-key-clash","nodel"],["internal/stage0/lower/testdata/mutants.json","l11-l5","nodel"]]}' && m=$(mktemp /tmp/gf-compiler-format-wirekey.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(gw-format)$' compiler/format 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `compiler/format/testdata/mutants.json: no row gw-format`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go tests above, the rows in their ledger, and compiler/format's .ergo files and laws.
2. Write in compiler/format the Ergo law (a property over drawn inputs) or test (fixed cases; one test per rule) that states what the Go test holds and kills each row, beside the declaration it is about (not at the end of a file); prefer one law per behaviour that kills several rows over one per row. Name it as the rows' killer and anchor.tests (`compiler/format:law:<Law>` or `compiler/format:<TestName>`). Each row is then killed fresh by its Ergo killer alone.
3. Move the 1 row out of the shared Go ledger into compiler/format/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger: {"about": ..., "mutants": [...]}): delete only these rows from internal/stage0/check/testdata/mutants.json (by name: gw-format), touch no other row, reorder and reformat nothing in that file; add each to the package's ledger unchanged except its killers and anchor.
4. Delete internal/stage0/check/wirekeys_test.go. In each shared registry change only the lines listed under "Registry lines".
4d. Oracle exception (the ruling below): `internal/stage0/check:TestWireKeysDeclared`, `internal/stage0/check:TestWireKeyDiagnostics`, `internal/stage0/check:TestWireKeysFollowTheRule` kill rows whose mutant sits in internal/stage0/lower or internal/stage0/check (`gw-key`, `gw-origin`, `gw-invalid`, `gw-tag`, `rpc-c2 wire keys keep their case`, `wire-initialism-last-capital`, `wire-initialism-whole-run`, `wire-key-clash`, `l11-l5`). Leave these tests, the declarations they use, their registry lines and those rows alone, and say so in your report. This unit deletes no Go: skip step 4 and the Registry lines; drop the kept Go test only from the Ergo rows it re-points.
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none


## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: OFF-GO-STD-OS-STD-RULES, OFF-GO-STD-DENSE-COUNTED-USEN, OFF-GO-STD-URL-STD-URL-LAWS, OFF-GO-COMPILER-SYNTAX-HOST-FILESTAT, OFF-GO-COMPILER-FORMAT-FUNCSREWRITE, OFF-GO-STD-TOML-STD-TOML, OFF-GO-STD-UI-STD-UI-BOUNDARY, OFF-GO-STD-CODE-STD-CODE, OFF-GO-STD-HTTP-STD-HTTP-NETWORK, OFF-GO-STD-CONFIG-STD-CONFIG-REDACTED, OFF-GO-STD-JSONSCHEMA-STD-JSONSCHEMA, OFF-GO-STD-CONFIG-STD-CONFIG, OFF-GO-STD-JSON-JSON-RAW, OFF-GO-STD-JSON-STD-JSON, OFF-GO-STD-DENSE-STD-DENSE-LOWER, OFF-GO-STD-PROMPT-STD-PROMPT, OFF-GO-STD-TIME-STD-TIME, OFF-GO-STD-TESTING-ALLOCS, OFF-GO-STD-HTML-TEMPLATE, OFF-GO-STD-CONTEXTVALUES, OFF-GO-STD-FS-STD-MAPPED, OFF-GO-COMPILER-SYNTAX-LAWS-TOP, OFF-GO-STD-GOSTD-SRC-OS-HOST-FILES, OFF-GO-STD-COLLECTIONS-STD-ROLES, OFF-GO-STD-CODEC-STD-CODEC, OFF-GO-STD-TYPESET, OFF-GO-STD-FSTEST-STD-FS-MEMORY, OFF-GO-STD-SLICES-VALUES, OFF-GO-STD-UI-STD-UI-TEXT.

Units of the same package work on it at the same time (OFF-GO-COMPILER-FORMAT-FUNCSREWRITE, OFF-GO-COMPILER-FORMAT-COMMENTS, OFF-GO-COMPILER-FORMAT-FACTS-SYNTAX, OFF-GO-COMPILER-FORMAT-ORPATTERN, OFF-GO-COMPILER-FORMAT-ROUNDTRIP): add new rows at the END of compiler/format/testdata/mutants.json (create it only if absent at your base; if a sibling created it first, the root joins both), put a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
compiler/format/ (its .ergo files and testdata/), internal/stage0/check/testdata/mutants.json, compiler/format/testdata/mutants.json, internal/stage0/lower/testdata/mutants.json, internal/stage0/check/wirekeys_test.go, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./format && ../bin/ergo fmt --check ./format'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./format'`
3. `go vet ./internal/stage0/check && go test -count=1 -run '^$' ./internal/stage0/check` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply compiler/format`, `go run ./scripts/mutants -check-apply internal/stage0/check`, `go run ./scripts/mutants -check-apply internal/stage0/lower`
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
Push your head to origin as ember/off-go-compiler-format-wirekeys (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-COMPILER-FORMAT-WIREKEYS, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
