# OFF-GO-DELETE-ERGO-DRAW-GUI (branch ember/off-go-delete-ergo-draw-gui, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go test file cmd/ergo/draw_gui_test.go kills 13 ledger rows of Ergo packages (examples/draw-gui/canvas, examples/draw-gui/window, examples/draw-gui/script) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-EXAMPLES-DRAW-GUI-CANVAS, OFF-GO-REPOINT-EXAMPLES-DRAW-GUI-WINDOW, OFF-GO-REPOINT-EXAMPLES-DRAW-GUI-SCRIPT. This unit deletes the Go it replaced, so no Go twin stays behind.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-EXAMPLES-DRAW-GUI-CANVAS, OFF-GO-REPOINT-EXAMPLES-DRAW-GUI-WINDOW, OFF-GO-REPOINT-EXAMPLES-DRAW-GUI-SCRIPT (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestDrawGuiAgreesWithControl` (cmd/ergo/draw_gui_test.go): TestDrawGuiAgreesWithControl is the agreement property of examples/draw-gui (corpus wave GP3a): on seeded pictures and scripts, the Ergo program and the hand Go control (testdata/draw-gui/control) print exactly what a plain reference model prints (drawReference: shapes in a slice, every hit found by testing every shape, the simplification done by recursion), stdout, stderr and exit status, and each leaves the saved file holding the reference's SVG. The inputs reach the edges: a missing, empty or malformed picture file, strokes of one point and of many, shapes of zero size, presses on edges and corners within the tolerance, overlapping shapes on every layer, drags that the world's edge stops, rubber-band selections in every direction, pans and zooms that put shapes off screen, and lines that are no command. A failing seed prints its replay command and the first line that differs. It builds Go because the programs under test are the linked binaries: the Ergo program reads and writes the host's file and reads its standard input, and the control is Go; no in-process check runs either. Each run is bounded by proclimit, and the test waits for its exit. It kills the example's mutants that no law sees (examples/draw-gui/ testdata/mutants.json): see the ledger's cmd/ergo killers.

## Done (the law)
From the repository root, this line exits 0:
```
{ for f in cmd/ergo/draw_gui_test.go; do test ! -e "$f" || { echo "the Go twin is still here: $f"; exit 1; }; done && ! git grep -n -w -E 'TestDrawGuiAgreesWithControl' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["cmd/ergo:TestDrawGuiAgreesWithControl"],"rows":[["examples/draw-gui/testdata/mutants.json","draw-move-keeps-the-old-cells","nodel"],["examples/draw-gui/testdata/mutants.json","draw-older-shape-on-top","nodel"],["examples/draw-gui/testdata/mutants.json","draw-rect-moves-across-only","nodel"],["examples/draw-gui/testdata/mutants.json","draw-band-selects-what-it-touches","nodel"],["examples/draw-gui/testdata/mutants.json","draw-frame-paints-off-screen","nodel"],["examples/draw-gui/testdata/mutants.json","draw-ellipse-axes-swapped","nodel"],["examples/draw-gui/testdata/mutants.json","draw-svg-takes-a-repeated-id","nodel"],["examples/draw-gui/testdata/mutants.json","draw-zoom-scales-the-wrong-way","nodel"],["examples/draw-gui/testdata/mutants.json","draw-view-move-is-a-press","nodel"],["examples/draw-gui/testdata/mutants.json","draw-view-escape-key-ignored","nodel"],["examples/draw-gui/testdata/mutants.json","draw-view-drops-the-first-paint-line","nodel"],["examples/draw-gui/testdata/mutants.json","draw-view-lacks-a-zoom-button","nodel"],["examples/draw-gui/testdata/mutants.json","draw-scene-pans-the-other-axis","nodel"]]}' && go vet ./cmd/ergo; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `the Go twin is still here: cmd/ergo/draw_gui_test.go`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete cmd/ergo/draw_gui_test.go. Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- cmd/ergo/testdata/draw-gui/control/main.go: line 5: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- examples/draw-gui/README.md: line 35: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- hosts/mygo/draw_test.go: lines 19, 180: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
cmd/ergo/draw_gui_test.go, examples/draw-gui/testdata/mutants.json, cmd/ergo/testdata/draw-gui/control/main.go, examples/draw-gui/README.md, hosts/mygo/draw_test.go. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./cmd/ergo && go test -count=1 -run '^$' ./cmd/ergo`
2. `go run ./scripts/mutants -check-apply examples/draw-gui`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-ergo-draw-gui (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-ERGO-DRAW-GUI, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
