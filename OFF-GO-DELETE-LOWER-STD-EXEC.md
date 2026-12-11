# OFF-GO-DELETE-LOWER-STD-EXEC (branch ember/off-go-delete-lower-std-exec, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestExecRuns, TestExecStartRuns, TestExecLaws of internal/stage0/lower/std_exec_test.go (the file's other declarations are used by other Go tests and stay) kills 19 ledger rows of Ergo packages (std/exec, std/os) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-EXEC, OFF-GO-REPOINT-STD-OS. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `g5-tostdout-own-pipe`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-EXEC, OFF-GO-REPOINT-STD-OS (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestExecRuns` (internal/stage0/lower/std_exec_test.go): TestExecRuns: std exec (stdlib.md, exec) runs a program through the host's Runner, which main binds under Ambient. A status that is not 0 is a Result; a missing program is exec.NotFound, which a catch arm takes by name and which an uncaught failure writes with its text and status 1. A stopped task's Run ends its program: main stops each task once its program has started, and a stopped program never reaches the line after its 20s sleep; a stopped pipeline leaves none of its processes (an Effect case). A Script binds in the same place and gives back what it holds. Each check is an event, not a wall-clock bound (common.md, Test rule). A bound of 15s on the whole test, the build included, failed a correct run whose go build compiled the runtime into a cold cache (exec-flake: 17.5s with a fresh GOCACHE and GOMAXPROCS=1, 0.9s warm). The waits in the program end when a file holds the line they wait for, or when the program that started them is gone, so no wait outlives a hung test.
- `TestExecStartRuns` (internal/stage0/lower/std_exec_test.go): TestExecStartRuns: std exec's Start (stdlib.md, exec 9 to 12) through the host's Runner and a Script, in a built program: the lines of a ToCaller stream in order, a last line with no line feed, the status; a tee through Chunks that keeps each stream's bytes ("q" and "q\n" differ) and sees each stream's end (CU4c); a ToFile sink emptied or appended to; a follower (tail -f) that the caller leaves with break, whose scope then ends it; a Grace that lets the program's TERM trap run at the release; a sink that cannot be opened; a Script that replays its recorded lines. It builds Go because the release of a Running is the generated code's scope end and the Ergo surface (Sink, Streams, Line, Split) is lowered source: no in-process check runs that code against a real process. Each check is an event: a line read, a program's exit, the release's return.
- `TestExecLaws` (internal/stage0/lower/std_exec_test.go): TestExecLaws runs the probe with --seed 1; lawledger.Run holds that it restates exactly the ledger's laws whose runner is this test, each with the row's statement, and that each passed. ScriptNotFoundNamesTheProgram is the probe's own test of the Script provider, not a ledger row. The Runner laws also run as written on the test host (onHost), each case a drawn Shell, and each of those runs must pass. The laws Runner.EnvIsExact (onHost, onHostWithPath), Runner.LookupUsesChildPath (onHost) and os.Process.EnvironAgreesWithGetenv (onProcess) run here as written, not restated. Their native std run also uses named TestAmbient contexts; this probe checks that another package can supply those contexts too. It builds Go because the laws run in the built test binary (ergo test), the only place a law runs; a host Runner's law runs a real program.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestExecRuns|TestExecStartRuns|TestExecLaws)\(' -- 'internal/stage0/lower/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestExecRuns|TestExecStartRuns|TestExecLaws' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestExecRuns","internal/stage0/lower:TestExecStartRuns","internal/stage0/lower:TestExecLaws"],"rows":[["std/exec/testdata/mutants.json","cu4-sink-kinds-swapped","nodel"],["std/exec/testdata/mutants.json","cu4-append-ignored","nodel"],["std/exec/testdata/mutants.json","cu4-script-drops-caller","nodel"],["std/exec/testdata/mutants.json","cu4-split-last-empty","nodel"],["std/exec/testdata/mutants.json","g5-ended-merged-marked","nodel"],["std/exec/testdata/mutants.json","g5-ended-merged-drops-stderr","nodel"],["std/exec/testdata/mutants.json","g5-interleaves-length-unchecked","nodel"],["std/exec/testdata/mutants.json","g5-interleaves-cell-ignores-a","nodel"],["std/exec/testdata/mutants.json","g5-interleaves-first-column","nodel"],["std/exec/testdata/mutants.json","g5-shell-stderr-unredirected","nodel"],["std/exec/testdata/mutants.json","cu4-host-grace-lost","nodel"],["std/exec/testdata/mutants.json","env-oracle-splits-at-newline","nodel"],["std/exec/testdata/mutants.json","exec-host-drops-inherited","nodel"],["std/exec/testdata/mutants.json","exec-test-host-env-hides-keys","nodel"],["std/os/testdata/mutants.json","os-test-environ-disagrees","nodel"],["std/exec/testdata/mutants.json","processes-kill-noop","nodel"],["std/exec/testdata/mutants.json","processes-spawn-not-live","nodel"],["std/exec/testdata/mutants.json","proc1-lookpath-relative","nodel"],["std/exec/testdata/mutants.json","proc1-lookpath-noexec","nodel"],["runtime/v1/exec/testdata/mutants.json","g5-tostdout-own-pipe","nodel"]]}' && go vet ./internal/stage0/lower; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestExecRuns, TestExecStartRuns, TestExecLaws and every declaration of internal/stage0/lower/std_exec_test.go that only they use; keep what other tests use (inGroup). Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 363, 364, 365, 372, 373, 374, 375, 381, 382, 384, 386, 387 to `none` (tab-separated), nothing else
- internal/stage0/lower/table_programs_test.go: delete line 51
- scripts/gate/test-work.json: delete the keys "TestExecLaws", "TestExecRuns", "TestExecStartRuns" (with the object each opens if it spans lines); keep the JSON valid
- docs/spec/stdlib.md: lines 3151, 3173, 3175, 3190, 3192, 3199, 3205: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/runtime199_blocking_native_test.go: line 149: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/runtime199_mask_test.go: line 38: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- runtime/v1/exec/exec_start_test.go: line 831: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- runtime/v1/exec/exec_test.go: line 358: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/conformance/mapping_test.go: line 142: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/exec/exec.ergo: lines 220, 229: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/exec/tests.ergo: line 3: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/os/tests.ergo: line 3: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/lower/std_exec_test.go, std/exec/testdata/mutants.json, std/os/testdata/mutants.json, runtime/v1/exec/testdata/mutants.json, docs/spec/stdlib.md, internal/lawledger/testdata/runners.txt, internal/stage0/lower/runtime199_blocking_native_test.go, internal/stage0/lower/runtime199_mask_test.go, internal/stage0/lower/table_programs_test.go, runtime/v1/exec/exec_start_test.go, runtime/v1/exec/exec_test.go, scripts/conformance/mapping_test.go, std/exec/exec.ergo, std/exec/tests.ergo, std/os/tests.ergo, scripts/gate/test-work.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower`
2. `go run ./scripts/mutants -check-apply std/exec`, `go run ./scripts/mutants -check-apply std/os`, `go run ./scripts/mutants -check-apply runtime/v1/exec`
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
Push your head to origin as ember/off-go-delete-lower-std-exec (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-LOWER-STD-EXEC, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
