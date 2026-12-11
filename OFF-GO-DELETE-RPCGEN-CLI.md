# OFF-GO-DELETE-RPCGEN-CLI (branch ember/off-go-delete-rpcgen-cli, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestCliArgsRoundTrip, TestCliOptionalEmptySliceDistinguishedFromAbsent of internal/rpcgen/cli_test.go (the file's other declarations are used by other Go tests and stay) kills 2 ledger rows of Ergo packages (std/api) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-API. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `cli-bool-no-value`, `cli-nested-field-dropped`, `cli-positional-read-as-flag`, `cli-words-not-printed`, `cli-text-is-json`, `af1-rpc-maps-rejection`, `af2-json-through-text`, `af2-yes-still-asks`, `af2-pipe-proceeds`, `af2-choice-any-word`, `af2-json-unbounded`, `af2-code-not-policy`, `af-cli-switch-wrong-command`, `cli-optional-slice-as-repeated`, `gen-cli-field-json-omits-suffix`, `gen-cli-field-omittable-required`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-API (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestCliArgsRoundTrip` (internal/rpcgen/cli_test.go): TestCliArgsRoundTrip is AP1's acceptance property: for generated contracts (records nested two deep, types defined over a basic, slices and Options of a basic, positional parameters, unit results and failure rows of zero to three records), the package ergo gen cli writes checks, and its law ArgsRoundTrip holds over the Requests the law's generator draws (100 cases a contract): Parse reads what Print writes as the same Request. Every contract has its hub (ergo gen api), whose Request the cli package names; an odd contract has its rpc package too, whose Request is the same type. For each operation, Run of the printed Request against a provider that answers a fixed value or failure is what Run's rule says: the value's JSON with --json, its text when it is a basic value, the failure's tagged JSON with status 1. Contract c0 always has an operation with a positional int, a record with a bool and a nested record, so a Print that writes a bool flag with no value, drops a nested field or reads a negative int as a flag is refuted on every seed, and an operation whose provider always fails. Each contract's cli Wire (and rpc Wire, when it has one) holds api.Agrees (AF1): every Request and every Outcome the hub's OutcomeOf gives comes through unchanged, so a transport that drops a flag or maps one rejection to another is refuted by Agrees as well as by ArgsRoundTrip. A failing seed prints the Ergo source, the test binary's output and the replay command. It builds Go because the law runs on values the native test runner generates, and Parse calls std strings and strconv, which check-time evaluation does not run ("a Go function, even a pure one").
- `TestCliOptionalEmptySliceDistinguishedFromAbsent` (internal/rpcgen/cli_test.go): TestCliOptionalEmptySliceDistinguishedFromAbsent is the deterministic killer of cli-optional-slice-as-repeated (internal/rpcgen's ledger), which no existing test kills reliably: TestCliArgsRoundTrip draws json.Optional[[]T] fields at random (a present empty slice is a 1/216 draw per field on seeds 1..3) and its fixed records pin only json.Optional[string] and json.Optional[bool]. Reading an optional slice as a repeated flag given no times cannot tell json.Present[[]string]{} from json.Absent, so Print -> Parse collapses them. Checked in process: the generated cli package checks, declares the -tags-json flag that keeps them apart, and the probe's law over the three concrete Requests holds at check time. It builds no Go binary: the question is the generated Ergo source and a law over concrete values, both of which check-time evaluation reaches.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestCliArgsRoundTrip|TestCliOptionalEmptySliceDistinguishedFromAbsent)\(' -- 'internal/rpcgen/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestCliArgsRoundTrip|TestCliOptionalEmptySliceDistinguishedFromAbsent' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/rpcgen:TestCliArgsRoundTrip","internal/rpcgen:TestCliOptionalEmptySliceDistinguishedFromAbsent"],"rows":[["internal/rpcgen/testdata/mutants.json","cli-bool-no-value","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","cli-nested-field-dropped","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","cli-positional-read-as-flag","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","cli-words-not-printed","gap","internal/cligen/cligen.go"],["std/api/testdata/mutants.json","cli-failure-status-zero","nodel"],["internal/rpcgen/testdata/mutants.json","cli-text-is-json","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af1-rpc-maps-rejection","gap","internal/rpcgen/rpcgen.go"],["std/api/testdata/mutants.json","af2-usage-error-takes-code","nodel"],["internal/rpcgen/testdata/mutants.json","af2-json-through-text","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af2-yes-still-asks","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af2-pipe-proceeds","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af2-choice-any-word","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af2-json-unbounded","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af2-code-not-policy","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","af-cli-switch-wrong-command","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","cli-optional-slice-as-repeated","gap","internal/cligen/cligen.go"],["internal/rpcgen/testdata/mutants.json","gen-cli-field-json-omits-suffix","nodel"],["internal/rpcgen/testdata/mutants.json","gen-cli-field-omittable-required","gap","internal/cligen/cligen.go"]]}' && go vet ./internal/rpcgen; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestCliArgsRoundTrip, TestCliOptionalEmptySliceDistinguishedFromAbsent and every declaration of internal/rpcgen/cli_test.go that only they use; keep what other tests use (needsBuild, hasLine, sources, writeFile, runOnce, field, …). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `cli-bool-no-value` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `cli-nested-field-dropped` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `cli-positional-read-as-flag` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `cli-words-not-printed` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `cli-text-is-json` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af1-rpc-maps-rejection` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/rpcgen/rpcgen.go; goes with the Go`), `af2-json-through-text` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af2-yes-still-asks` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af2-pipe-proceeds` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af2-choice-any-word` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af2-json-unbounded` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af2-code-not-policy` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `af-cli-switch-wrong-command` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `cli-optional-slice-as-repeated` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`), `gen-cli-field-omittable-required` (internal/rpcgen/testdata/mutants.json; gap `go-tree: internal/cligen/cligen.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- docs/spec/api.md: lines 108, 141, 165: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/rpcgen/llm_test.go: line 22: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/rpcgen/mcp_test.go: line 22: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/rpcgen/cli_test.go, internal/rpcgen/testdata/mutants.json, std/api/testdata/mutants.json, docs/spec/api.md, internal/rpcgen/llm_test.go, internal/rpcgen/mcp_test.go. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/rpcgen && go test -count=1 -run '^$' ./internal/rpcgen`
2. `go run ./scripts/mutants -check-apply internal/rpcgen`, `go run ./scripts/mutants -check-apply std/api`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-rpcgen-cli (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-RPCGEN-CLI, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
