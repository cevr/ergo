# OFF-GO-DELETE-LOWER-STD-TERM (branch ember/off-go-delete-lower-std-term, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestTermModesRestore, TestTermLaws of internal/stage0/lower/std_term_test.go (the file's other declarations are used by other Go tests and stay) kills 29 ledger rows of Ergo packages (std/term) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-TERM-2, OFF-GO-REPOINT-STD-TERM-1. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `cu2-host-leave-restores-oldest`, `cu2-raw-keeps-signals`, `cu2-stdin-terminal-reads-stdout`, `cu2-stderr-terminal-reads-stdin`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-TERM-2, OFF-GO-REPOINT-STD-TERM-1 (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestTermModesRestore` (internal/stage0/lower/std_term_test.go): TestTermModesRestore is CU2's acceptance: a model of std term's host over a pseudo-terminal. For generated sequences of raw, noecho, read, leave and stop, at each read the terminal's canonical, echo and signal flags are the model's (canonical and signals off while a raw scope is open, echo off while any scope is open), each typed key reads as its name, and after the program the terminal's whole state is the state before it, whether the program ended its scopes, returned from them or was stopped in a read. Each stream answers IsTerminal for itself: standard input, the terminal, is one, and the pipes of output and error are not. A failing seed prints its ops; replay with ERGO_TERM_SEED=<seed>. It builds Go because the restore under a stop is the built program's frame scope, its timeout and the kernel's terminal; no in-process check observes a terminal's state.
- `TestTermLaws` (internal/stage0/lower/std_term_test.go): TestTermLaws runs std term's laws: the scope laws over a Script kill a Raw that restores only on success and a Restore that drops the oldest mode, which the pty model reaches only on the host. It builds Go because the laws run in the built test binary (ergo test), the only place a law runs.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestTermModesRestore|TestTermLaws)\(' -- 'internal/stage0/lower/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestTermModesRestore|TestTermLaws' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/lower:TestTermModesRestore","internal/stage0/lower:TestTermLaws"],"rows":[["std/term/testdata/mutants.json","cu2-raw-restores-on-success-only","nodel"],["std/term/testdata/mutants.json","cu2-noecho-sets-raw","nodel"],["std/term/testdata/mutants.json","cu2-script-restore-drops-oldest","nodel"],["std/term/testdata/mutants.json","cu2-decode-space-is-control","nodel"],["internal/stage0/lower/testdata/mutants.json","cu2-host-leave-restores-oldest","gap","runtime/v1/term_unix.go"],["internal/stage0/lower/testdata/mutants.json","cu2-raw-keeps-signals","gap","runtime/v1/term_unix.go"],["std/term/testdata/mutants.json","cu2-ss3-arrow-unnormalized","nodel"],["std/term/testdata/mutants.json","cu2-escape-sequence-split","nodel"],["std/term/testdata/mutants.json","cu2-rune-split","nodel"],["internal/stage0/lower/testdata/mutants.json","cu2-stdin-terminal-reads-stdout","gap","runtime/v1/host.go"],["internal/stage0/lower/testdata/mutants.json","cu2-stderr-terminal-reads-stdin","gap","runtime/v1/host.go"],["std/term/testdata/mutants.json","uc2-never-paints","nodel"],["std/term/testdata/mutants.json","uc2-bright-offset","nodel"],["std/term/testdata/mutants.json","uc2-indexed-unclamped","nodel"],["std/term/testdata/mutants.json","uc2-rgb-blue-unclamped","nodel"],["std/term/testdata/mutants.json","uc2-reset-dropped","nodel"],["std/term/testdata/mutants.json","uc2-no-color-empty-off","nodel"],["std/term/testdata/mutants.json","uc2-dumb-ignored","nodel"],["std/term/testdata/mutants.json","uc2-dim-code","nodel"],["std/term/testdata/mutants.json","uc2-plain-sgr","nodel"],["std/term/testdata/mutants.json","uc2-strip-two-byte","nodel"],["std/term/testdata/mutants.json","uc2-strip-osc-bel","nodel"],["std/term/testdata/mutants.json","uc2-strip-csi-final","nodel"],["std/term/testdata/mutants.json","uc2-write-int-digits","nodel"],["std/term/testdata/mutants.json","uc1-escape-alone-waits","nodel"],["std/term/testdata/mutants.json","uc1-mods-alt-ctrl-swapped","nodel"],["std/term/testdata/mutants.json","uc1-paste-cut-early","nodel"],["std/term/testdata/mutants.json","uc1-feed-drops-pending","nodel"],["std/term/testdata/mutants.json","uc1-wheel-mod-bits-kept","nodel"],["std/term/testdata/mutants.json","uc1-f6-off-by-one","nodel"],["std/term/testdata/mutants.json","uc1-kitty-alternates-read","nodel"],["std/term/testdata/mutants.json","uc1-script-resize-ignored","nodel"],["std/term/testdata/mutants.json","uc1-host-names-nothing","nodel"]]}' && go vet ./internal/stage0/lower; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestTermModesRestore, TestTermLaws and every declaration of internal/stage0/lower/std_term_test.go that only they use; keep what other tests use (ptyIoctl). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `cu2-host-leave-restores-oldest` (internal/stage0/lower/testdata/mutants.json; gap `go-tree: runtime/v1/term_unix.go; goes with the Go`), `cu2-raw-keeps-signals` (internal/stage0/lower/testdata/mutants.json; gap `go-tree: runtime/v1/term_unix.go; goes with the Go`), `cu2-stdin-terminal-reads-stdout` (internal/stage0/lower/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`), `cu2-stderr-terminal-reads-stdin` (internal/stage0/lower/testdata/mutants.json; gap `go-tree: runtime/v1/host.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- internal/lawledger/testdata/runners.txt: set the runner of lines 1160, 1161, 1162, 1163, 1166, 1169, 1170, 1171, 1175, 1176, 1177, 1178, 1179, 1180 to `none` (tab-separated), nothing else
- scripts/gate/test-work.json: delete the keys "TestTermLaws", "TestTermModesRestore" (with the object each opens if it spans lines); keep the JSON valid
- docs/spec/stdlib.md: line 3016: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/lower/runtime199_blocking_native_test.go: line 182: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- runtime/v1/term_unix.go: line 80: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/term/term.ergo: line 84: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- tools/provenance/runtime-unsafe-allow.txt: line 3: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/lower/std_term_test.go, internal/stage0/lower/pty_linux_test.go, std/term/testdata/mutants.json, internal/stage0/lower/testdata/mutants.json, docs/spec/stdlib.md, internal/lawledger/testdata/runners.txt, internal/stage0/lower/runtime199_blocking_native_test.go, runtime/v1/term_unix.go, std/term/term.ergo, tools/provenance/runtime-unsafe-allow.txt, scripts/gate/test-work.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/lower && go test -count=1 -run '^$' ./internal/stage0/lower`
2. `go run ./scripts/mutants -check-apply std/term`, `go run ./scripts/mutants -check-apply internal/stage0/lower`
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
Push your head to origin as ember/off-go-delete-lower-std-term (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-LOWER-STD-TERM, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
