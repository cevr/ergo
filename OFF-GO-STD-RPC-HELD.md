# OFF-GO-STD-RPC-HELD (branch ember/off-go-std-rpc-held, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
1 ledger row of the Ergo package std/rpc is killed only by the Go test `internal/rpcgen:TestRpcFramedExitFlowsWhileHeld` (internal/rpcgen/held_test.go): `rpc-answer-buffers` (ledger internal/rpcgen/testdata/mutants.json). Those rows die with the Go tree. A port deletes the Go it replaces: this unit states in Ergo what the Go test holds, re-points the rows on the Ergo killer, and deletes the Go file. These rows also name the Go test beside an Ergo killer; drop only that killer from them: `rpc-lines-at-end` (internal/rpcgen/testdata/mutants.json). The mutant of every row stays the same (file, from, to): only what kills it changes.

## What the Go test holds (its doc comment)
- `TestRpcFramedExitFlowsWhileHeld` (internal/rpcgen/held_test.go): TestRpcFramedExitFlowsWhileHeld is rpc.md rule 2 through the whole server (rpc.Answer, http.Stream, the transport's Exchange): in one ndjson batch, the Exit of a call that ends is on the wire while another call of the batch is still held. The client reads the Echo's line first; only then does it post the Open that lets the Hold end, so a server that buffers the batch never answers and the deadline names it (rpc-answer-buffers, rpc-lines-at-end). It waits on events, not time. It builds Go because the rule is about a socket: the flush of each line by the served program's transport, which go/types on the lowered Go cannot observe.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (a scratch path under /tmp may be any scratch directory of yours):
```
{ for f in internal/rpcgen/held_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestRpcFramedExitFlowsWhileHeld' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/rpcgen:TestRpcFramedExitFlowsWhileHeld"],"rows":[["internal/rpcgen/testdata/mutants.json","rpc-answer-buffers","gone"],["std/rpc/testdata/mutants.json","rpc-answer-buffers","ergo"],["internal/rpcgen/testdata/mutants.json","rpc-lines-at-end","gap","runtime/v1/rpc/rpc.go"]]}' && m=$(mktemp /tmp/gf-std-rpc-held.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(rpc-answer-buffers)$' std/rpc 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/rpcgen/held_test.go`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go test above, the rows in their ledger, and std/rpc's .ergo files and laws.
2. Write in std/rpc the Ergo law (a property over drawn inputs) or test (fixed cases; one test per rule) that states what the Go test holds and kills each row, beside the declaration it is about (not at the end of a file); prefer one law per behaviour that kills several rows over one per row. Name it as the rows' killer and anchor.tests (`std/rpc:law:<Law>` or `std/rpc:<TestName>`). Each row is then killed fresh by its Ergo killer alone.
3. Move the 1 row out of the shared Go ledger into std/rpc/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger: {"about": ..., "mutants": [...]}): delete only these rows from internal/rpcgen/testdata/mutants.json (by name: rpc-answer-buffers), touch no other row, reorder and reformat nothing in that file; add each to the package's ledger unchanged except its killers and anchor.
4. Delete internal/rpcgen/held_test.go. In each shared registry change only the lines listed under "Registry lines".
4c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [] , drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `rpc-lines-at-end` (internal/rpcgen/testdata/mutants.json; gap `go-tree: runtime/v1/rpc/rpc.go; goes with the Go`). List them in your report.
5. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- docs/spec/api.md: line 64: reword only the sentence that names the deleted test (name the Ergo law or test that now holds it), nothing else
- runtime/v1/rpc/rpc_test.go: line 48: reword only the sentence that names the deleted test (name the Ergo law or test that now holds it), nothing else

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave (under internal/, cmd/ or scripts/), the docs sentences and the registries above are the only files units share; each unit deletes or edits only its own rows and lines, and the root joins them at its merge. Siblings that share a file with this unit: OFF-GO-STD-JSONSCHEMA-SCHEMA, OFF-GO-EXAMPLES-LIMITER-LIMITS-LIMITSRPC-CHECKEDIN.

## Writable
std/rpc/ (its .ergo files and testdata/), internal/rpcgen/testdata/mutants.json, std/rpc/testdata/mutants.json, internal/rpcgen/held_test.go, docs/spec/api.md, runtime/v1/rpc/rpc_test.go, std/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./rpc && ../bin/ergo fmt --check ./rpc'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./rpc'`
3. `go vet ./internal/rpcgen && go test -count=1 -run '^$' ./internal/rpcgen` (the Go package builds without the deleted file)
4. `go run ./scripts/mutants -check-apply std/rpc`, `go run ./scripts/mutants -check-apply internal/rpcgen`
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
Push your head to origin as ember/off-go-std-rpc-held (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-STD-RPC-HELD, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; the Go file deleted; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
