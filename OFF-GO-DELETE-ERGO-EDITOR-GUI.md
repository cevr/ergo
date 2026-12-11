# OFF-GO-DELETE-ERGO-EDITOR-GUI (branch ember/off-go-delete-ergo-editor-gui, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go test file cmd/ergo/editor_gui_test.go kills 11 ledger rows of Ergo packages (examples/editor-gui/script, examples/editor-gui/edit) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-EXAMPLES-EDITOR-GUI-SCRIPT, OFF-GO-REPOINT-EXAMPLES-EDITOR-GUI-EDIT. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `editor-copy-writes-no-clipboard`, `editor-press-ignores-the-shown-start`, `editor-click-aims-above-the-caret`, `editor-change-skips-its-last-edit`, `editor-ctrl-home-goes-home`, `editor-scene-presses-one-key-short`, `editor-scene-reports-no-save`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-EXAMPLES-EDITOR-GUI-SCRIPT, OFF-GO-REPOINT-EXAMPLES-EDITOR-GUI-EDIT (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestEditorGuiAgreesWithControl` (cmd/ergo/editor_gui_test.go): TestEditorGuiAgreesWithControl is the agreement property of examples/editor-gui (corpus wave GP2a): on seeded texts and scripts, the Ergo program and the hand Go control (testdata/editor-gui/control) print exactly what a plain reference model prints (editorReference: the text as one string, undo and redo as snapshots of the whole text, lines found by splitting), stdout, stderr and exit status, and each leaves the saved file holding the reference's text. The inputs reach the edges: an empty or missing file, texts with runes of one to four bytes, empty lines and no final line break, invalid UTF-8 (refused with its offset), moves past both ends and across lines of other lengths, selections in both directions, searches with no match, replaces whose text holds the query, long undo and redo chains, copies, cuts and pastes (an empty clipboard too), clicks on rows and columns past the window's lines and ends (GP2c), and lines that are no command. On every fifth seed (and on a replayed one) the Ergo program also plays the script as a scene (GP2b): the window's view on ui.TestHost, driven by keys, buttons, its text input, its replacement field and presses on its page, with saves and clipboard tasks the view asks the host for; it is held to the reference of the script as a window plays it (editorSceneAsPlay), and so is the file it saves. A failing seed prints its replay command and the first line that differs. It builds Go because the programs under test are the linked binaries: the Ergo program reads and writes the host's file and reads its standard input, and the control is Go; no in-process check runs either. Each run is bounded by proclimit, and the test waits for its exit. It kills the example's mutants that no law sees (examples/editor-gui/ testdata/mutants.json): see the ledger's cmd/ergo killers.

## Done (the law)
From the repository root, this line exits 0:
```
{ for f in cmd/ergo/editor_gui_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestEditorGuiAgreesWithControl' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["cmd/ergo:TestEditorGuiAgreesWithControl"],"rows":[["examples/editor-gui/testdata/mutants.json","editor-copy-writes-no-clipboard","nodel"],["examples/editor-gui/testdata/mutants.json","editor-press-ignores-the-shown-start","nodel"],["examples/editor-gui/testdata/mutants.json","editor-click-aims-above-the-caret","nodel"],["examples/editor-gui/testdata/mutants.json","editor-paste-types-nothing","nodel"],["examples/editor-gui/testdata/mutants.json","editor-click-row-one-short","nodel"],["examples/editor-gui/testdata/mutants.json","editor-change-skips-its-last-edit","nodel"],["examples/editor-gui/testdata/mutants.json","editor-ctrl-home-goes-home","nodel"],["examples/editor-gui/testdata/mutants.json","editor-scene-presses-one-key-short","nodel"],["examples/editor-gui/testdata/mutants.json","editor-scene-reports-no-save","nodel"],["examples/editor-gui/testdata/mutants.json","editor-undo-puts-the-caret-after","nodel"],["examples/editor-gui/testdata/mutants.json","editor-edit-keeps-redo","nodel"],["examples/editor-gui/testdata/mutants.json","editor-replace-puts-the-caret-back","nodel"],["examples/editor-gui/testdata/mutants.json","editor-selection-type-lands-at-the-end","nodel"],["examples/editor-gui/testdata/mutants.json","editor-back-misses-four-byte-runes","nodel"],["examples/editor-gui/testdata/mutants.json","editor-line-move-drifts-a-column","nodel"],["examples/editor-gui/testdata/mutants.json","editor-frame-shows-one-line-below","nodel"],["examples/editor-gui/testdata/mutants.json","editor-saved-stays-dirty","nodel"],["examples/editor-gui/testdata/mutants.json","editor-invalid-offset-of-two-bytes","nodel"]]}' && go vet ./cmd/ergo; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: cmd/ergo/editor_gui_test.go`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete cmd/ergo/editor_gui_test.go. Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- cmd/ergo/testdata/editor-gui/control/main.go: line 6: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- examples/editor-gui/README.md: lines 27, 41: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- hosts/mygo/editor_test.go: lines 17, 139: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
cmd/ergo/editor_gui_test.go, examples/editor-gui/testdata/mutants.json, cmd/ergo/testdata/editor-gui/control/main.go, examples/editor-gui/README.md, hosts/mygo/editor_test.go. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./cmd/ergo && go test -count=1 -run '^$' ./cmd/ergo`
2. `go run ./scripts/mutants -check-apply examples/editor-gui`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-ergo-editor-gui (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-ERGO-EDITOR-GUI, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
