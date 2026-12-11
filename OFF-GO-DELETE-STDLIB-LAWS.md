# OFF-GO-DELETE-STDLIB-LAWS (branch ember/off-go-delete-stdlib-laws, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestStdOperationTypesHaveLaws, TestLawRuleFixtures, TestPairLawStatement, TestStdLawLedger, TestCallsLedgerRun, TestStdHostLawsHold of internal/stage0/stdlib/laws_test.go (the file's other declarations are used by other Go tests and stay) kills 1 ledger rows of Ergo packages (std/hex) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-HEX. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `lint4-ledger-pair-sliced`, `gapos-getwd-raw-error`, `gapos-getwd-ignores-error`, `g16b4-getwd-samefile-inverted`, `g16b4-getwd-pwd-unverified`, `g16b4-getwd-no-gone-check`, `env-reldir-kept`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-HEX (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestStdOperationTypesHaveLaws` (internal/stage0/stdlib/laws_test.go): TestStdOperationTypesHaveLaws: each operation type of each std package and of the prelude has a member law, or one law-exempt line with a reason in its doc comment, and never both.
- `TestLawRuleFixtures` (internal/stage0/stdlib/laws_test.go): TestLawRuleFixtures: the rule's walk finds an operation type that no list names, in a package checked from source, and judges each case.
- `TestPairLawStatement` (internal/stage0/stdlib/laws_test.go): TestPairLawStatement is the smallest repro of LINT4 bug "a std file with a by-name pair panics the ledger": the statement (parsed.Statement) sliced a derived pair law's source from its name, at the Wire's name, to its body's end, at the Wire's func keyword before it, so TestStdLawLedger panicked (slice bounds out of range) on any std file declaring ParseX and Wire together. The statement of a derived law is the law pair.go derives, over a drawn x of X (GX11), with try when ParseX fails. Mutant lint4-ledger-pair-sliced (parsed.Statement slices every law).
- `TestStdLawLedger` (internal/stage0/stdlib/laws_test.go): TestStdLawLedger: each law of std source has exactly one line in the runner file (lawledger.File), each line names a law of std source, and its runner is a Go test that a runner package declares and that runs its laws through lawledger.Run or parsed.Run, or lawledger.NoRunner; each such Go test has a line (ledgerProblems). lawledger.Run then holds, when the runner runs, that it restates each of its lines' laws with the source's statement and runs it. With -v it prints one line per law, `law <key>: <runner>`.
- `TestCallsLedgerRun` (internal/stage0/stdlib/laws_test.go): TestCallsLedgerRun: a runner is a test whose own body calls lawledger.Run or parsed.Run with its own t; a test that calls nothing, another Run, or lawledger.Run with another t is not.
- `TestStdHostLawsHold` (internal/stage0/stdlib/laws_test.go): TestStdHostLawsHold runs the member laws of the host packages against their host provider, through the Go bodies that the provider's Ergo functions call (os.Host's Getenv is hostHasEnv then hostGetenv; fs.Host calls FSReadFile, FSMkdirAll, FSWriteFile, FSRemove and FSRename), over seeded cases. It is the ledger's runner for os.Process.GetenvIsStable, GetwdIsStable (in a directory, and in one removed under the process) and GetwdIsAbsolute, and os.Self's PidIsPositive and DirsAreAbsolute over the Go bodies os.Host's Self calls; it runs fs.Files.ReadIsRepeatable, fs.Writes.MkdirAllIsIdempotent, fs.Writes.RemoveThenNotFound and fs.Writes.RenameMoves on the host's edge cases as plain subtests.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestStdOperationTypesHaveLaws|TestLawRuleFixtures|TestPairLawStatement|TestStdLawLedger|TestCallsLedgerRun|TestStdHostLawsHold)\(' -- 'internal/stage0/stdlib/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestStdOperationTypesHaveLaws|TestLawRuleFixtures|TestPairLawStatement|TestStdLawLedger|TestCallsLedgerRun|TestStdHostLawsHold' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/stdlib:TestStdOperationTypesHaveLaws","internal/stage0/stdlib:TestLawRuleFixtures","internal/stage0/stdlib:TestPairLawStatement","internal/stage0/stdlib:TestStdLawLedger","internal/stage0/stdlib:TestCallsLedgerRun","internal/stage0/stdlib:TestStdHostLawsHold"],"rows":[["std/hex/testdata/mutants.json","std-test-unrun","nodel"],["internal/stage0/stdlib/testdata/mutants.json","lint4-ledger-pair-sliced","gap","internal/lawledger/parsed/parsed.go"],["runtime/v1/testdata/mutants.json","gapos-getwd-raw-error","gap","runtime/v1/host.go"],["runtime/v1/testdata/mutants.json","gapos-getwd-ignores-error","gap","runtime/v1/host.go"],["runtime/v1/testdata/mutants.json","g16b4-getwd-samefile-inverted","gap","runtime/v1/host.go"],["runtime/v1/testdata/mutants.json","g16b4-getwd-pwd-unverified","gap","runtime/v1/host.go"],["runtime/v1/testdata/mutants.json","g16b4-getwd-no-gone-check","gap","runtime/v1/host.go"],["runtime/v1/testdata/mutants.json","env-reldir-kept","gap","runtime/v1/self.go"]]}' && go vet ./internal/stage0/stdlib; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestStdOperationTypesHaveLaws, TestLawRuleFixtures, TestPairLawStatement, TestStdLawLedger, TestCallsLedgerRun, TestStdHostLawsHold and every declaration of internal/stage0/stdlib/laws_test.go that only they use; keep what other tests use (stdLawPackage, stdLawPackages, operationTypes, sourceLaws, runnerPackages, randomText). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `lint4-ledger-pair-sliced` (internal/stage0/stdlib/testdata/mutants.json; gap `go-tree: internal/lawledger/parsed/parsed.go; goes with the Go`), `gapos-getwd-raw-error` (runtime/v1/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`), `gapos-getwd-ignores-error` (runtime/v1/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`), `g16b4-getwd-samefile-inverted` (runtime/v1/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`), `g16b4-getwd-pwd-unverified` (runtime/v1/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`), `g16b4-getwd-no-gone-check` (runtime/v1/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`), `env-reldir-kept` (runtime/v1/testdata/mutants.json; gap `go-tree: runtime/v1/self.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 837, 838, 839, 840, 841 to `none` (tab-separated), nothing else
- compiler/landreach/guards.ergo: line 231: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- docs/spec/stdlib.md: lines 1779, 2895: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- docs/tooling.md: line 423: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/closure/closure_test.go: lines 157, 161, 163, 164, 165, 166: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/lawledger/lawledger.go: line 12: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/law_run_test.go: line 1157: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/std_xml_rows_test.go: line 12: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/land/land.sh: line 834: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/land/reach.tsv: line 17: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/land/reach/main_test.go: line 133: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/stdlib/laws_test.go, std/hex/testdata/mutants.json, internal/stage0/stdlib/testdata/mutants.json, runtime/v1/testdata/mutants.json, compiler/landreach/guards.ergo, docs/spec/stdlib.md, docs/tooling.md, internal/closure/closure_test.go, internal/lawledger/lawledger.go, internal/lawledger/testdata/runners.txt, internal/stage0/lower/law_run_test.go, internal/stage0/lower/std_xml_rows_test.go, scripts/land/land.sh, scripts/land/reach.tsv, scripts/land/reach/main_test.go. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/stdlib && go test -count=1 -run '^$' ./internal/stage0/stdlib`
2. `go run ./scripts/mutants -check-apply std/hex`, `go run ./scripts/mutants -check-apply internal/stage0/stdlib`, `go run ./scripts/mutants -check-apply runtime/v1`
3. `go test -count=1 -run '^TestStdLawLedger$' ./internal/stage0/stdlib`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-stdlib-laws (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-STDLIB-LAWS, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
