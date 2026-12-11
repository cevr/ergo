# OFF-GO-DELETE-PKGS-FS-ENTRY (branch ember/off-go-delete-pkgs-fs-entry, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go test files internal/stage0/stdlib/pkgs/fs_entry_test.go, internal/stage0/stdlib/pkgs/fs_entry_unix_test.go kill 6 ledger rows of Ergo packages (std/fs, std/fstest) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-FS, OFF-GO-REPOINT-STD-FSTEST. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `fs-entry-host-follows-symlink`, `fs-entry-blocks-not-512`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-FS, OFF-GO-REPOINT-STD-FSTEST (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestStdFSEntryLawsRun` (internal/stage0/stdlib/pkgs/fs_entry_test.go): TestStdFSEntryLawsRun verifies fs.Entries.EntryAgreesWithLstat and host/memory Entry semantics via native Ergo compilation (ERGO_FALLBACK=off), recording the law ledger entry via lawledger.Run.
- `TestFSEntryHostAgreesWithOSLstat` (internal/stage0/stdlib/pkgs/fs_entry_test.go): TestFSEntryHostAgreesWithOSLstat compiles an Ergo binary with ERGO_FALLBACK=off and verifies every Entry field (Kind, Size, AllocatedBytes, ModTime, AccessTime, Nlink, FileID, and NotFound) against Go's runtime/v1.FSLstatEntry / os.Lstat.

## Done (the law)
From the repository root, this line exits 0:
```
{ for f in internal/stage0/stdlib/pkgs/fs_entry_test.go internal/stage0/stdlib/pkgs/fs_entry_unix_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestStdFSEntryLawsRun|TestFSEntryHostAgreesWithOSLstat' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/stdlib/pkgs:TestStdFSEntryLawsRun","internal/stage0/stdlib/pkgs:TestFSEntryHostAgreesWithOSLstat"],"rows":[["internal/stage0/stdlib/testdata/mutants.json","fs-entry-host-follows-symlink","gap","runtime/v1/fs_entry.go"],["internal/stage0/stdlib/testdata/mutants.json","fs-entry-blocks-not-512","gap","runtime/v1/fs_entry_atim.go"],["std/fs/testdata/mutants.json","fs-entry-kind-symlink-as-file","nodel"],["std/fs/testdata/mutants.json","fs-entry-drops-atlast","nodel"],["std/fstest/testdata/mutants.json","fs-entry-memory-zero-alloc","nodel"],["std/fstest/testdata/mutants.json","fs-entry-memory-shared-fileid","nodel"],["std/fstest/testdata/mutants.json","fs-entry-memory-nlink-zero","nodel"],["std/fs/testdata/mutants.json","fs-entry-law-ignores-dir-mismatch","nodel"]]}' && go vet ./internal/stage0/stdlib/pkgs; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: internal/stage0/stdlib/pkgs/fs_entry_test.go`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete internal/stage0/stdlib/pkgs/fs_entry_test.go, internal/stage0/stdlib/pkgs/fs_entry_unix_test.go. Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `fs-entry-host-follows-symlink` (internal/stage0/stdlib/testdata/mutants.json; gap `go-tree: runtime/v1/fs_entry.go; goes with the Go`), `fs-entry-blocks-not-512` (internal/stage0/stdlib/testdata/mutants.json; gap `go-tree: runtime/v1/fs_entry_atim.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 443 to `none` (tab-separated), nothing else


## Writable
internal/stage0/stdlib/pkgs/fs_entry_test.go, internal/stage0/stdlib/pkgs/fs_entry_unix_test.go, internal/stage0/stdlib/testdata/mutants.json, std/fs/testdata/mutants.json, std/fstest/testdata/mutants.json, internal/lawledger/testdata/runners.txt. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/stdlib/pkgs && go test -count=1 -run '^$' ./internal/stage0/stdlib/pkgs`
2. `go run ./scripts/mutants -check-apply internal/stage0/stdlib`, `go run ./scripts/mutants -check-apply std/fs`, `go run ./scripts/mutants -check-apply std/fstest`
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
Push your head to origin as ember/off-go-delete-pkgs-fs-entry (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-PKGS-FS-ENTRY, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
