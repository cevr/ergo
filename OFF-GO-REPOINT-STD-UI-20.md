# OFF-GO-REPOINT-STD-UI-20 (branch ember/off-go-repoint-std-ui-20, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
25 ledger rows of the Ergo package std/ui are killed only by Go tests (`internal/stage0/lower:TestUISkipAgrees`, `internal/stage0/lower:TestUILoadModel`, `internal/stage0/lower:TestUITreeModel`), in Go test files that also kill rows of other packages or share helpers with other Go tests, so they cannot go in one unit: `ui-group-again-skips`, `ui-cell-keyed-by-position`, `ui-cell-outlives-row`, `ui-toggle-no-flip`, `ui-submit-keeps-draft`, `ui-field-text-dropped`, `ui-changed-always`, `ui-load-stale-epoch-accepted`, `ui-load-unmount-no-cancel`, `ui-load-epoch-reused`, `ui-load-rekey-no-cancel`, `ui-arrived-not-checked`, `ui-keep-skips-held-loads`, `ui-keep-skips-held-cells`, `ui-parked-cell-released`, `ui-parked-load-cancelled`, `ui-live-skips-parked`, `ui-await-failed-pending`, `ui-await-ready-pending`, `nou-ui-load-plan-drops-fetch`, `ui-input-signal-dropped`, `ui-check-not-pressable`, `ui-press-sends-nothing`, `ui-disabled-press-sends`, `ui-same-keep-stores-skipped` (in std/ui/state.ergo). This unit states in Ergo what those Go tests hold for these rows and re-points the rows on Ergo killers alone. It deletes no Go: the Go files go in their delete units once every row they kill is re-pointed (OFF-GO-DELETE-LOWER-UIGROUP, OFF-GO-DELETE-LOWER-STD-UI-LOAD, OFF-GO-DELETE-LOWER-STD-UI). The mutant of every row stays the same (file, from, to): only what kills it changes.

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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":[],"rows":[["internal/stage0/lower/testdata/mutants.json","ui-group-again-skips","gone"],["std/ui/testdata/mutants.json","ui-group-again-skips","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-cell-keyed-by-position","gone"],["std/ui/testdata/mutants.json","ui-cell-keyed-by-position","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-cell-outlives-row","gone"],["std/ui/testdata/mutants.json","ui-cell-outlives-row","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-toggle-no-flip","gone"],["std/ui/testdata/mutants.json","ui-toggle-no-flip","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-submit-keeps-draft","gone"],["std/ui/testdata/mutants.json","ui-submit-keeps-draft","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-field-text-dropped","gone"],["std/ui/testdata/mutants.json","ui-field-text-dropped","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-changed-always","gone"],["std/ui/testdata/mutants.json","ui-changed-always","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-load-stale-epoch-accepted","gone"],["std/ui/testdata/mutants.json","ui-load-stale-epoch-accepted","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-load-unmount-no-cancel","gone"],["std/ui/testdata/mutants.json","ui-load-unmount-no-cancel","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-load-epoch-reused","gone"],["std/ui/testdata/mutants.json","ui-load-epoch-reused","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-load-rekey-no-cancel","gone"],["std/ui/testdata/mutants.json","ui-load-rekey-no-cancel","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-arrived-not-checked","gone"],["std/ui/testdata/mutants.json","ui-arrived-not-checked","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-keep-skips-held-loads","gone"],["std/ui/testdata/mutants.json","ui-keep-skips-held-loads","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-keep-skips-held-cells","gone"],["std/ui/testdata/mutants.json","ui-keep-skips-held-cells","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-parked-cell-released","gone"],["std/ui/testdata/mutants.json","ui-parked-cell-released","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-parked-load-cancelled","gone"],["std/ui/testdata/mutants.json","ui-parked-load-cancelled","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-live-skips-parked","gone"],["std/ui/testdata/mutants.json","ui-live-skips-parked","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-await-failed-pending","gone"],["std/ui/testdata/mutants.json","ui-await-failed-pending","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-await-ready-pending","gone"],["std/ui/testdata/mutants.json","ui-await-ready-pending","ergo"],["internal/stage0/lower/testdata/mutants.json","nou-ui-load-plan-drops-fetch","gone"],["std/ui/testdata/mutants.json","nou-ui-load-plan-drops-fetch","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-input-signal-dropped","gone"],["std/ui/testdata/mutants.json","ui-input-signal-dropped","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-check-not-pressable","gone"],["std/ui/testdata/mutants.json","ui-check-not-pressable","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-press-sends-nothing","gone"],["std/ui/testdata/mutants.json","ui-press-sends-nothing","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-disabled-press-sends","gone"],["std/ui/testdata/mutants.json","ui-disabled-press-sends","ergo"],["internal/stage0/lower/testdata/mutants.json","ui-same-keep-stores-skipped","gone"],["std/ui/testdata/mutants.json","ui-same-keep-stores-skipped","ergo"]]}' && m=$(mktemp /tmp/gf-repoint-std-ui-20.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 8GiB -run '^(ui-group-again-skips|ui-cell-keyed-by-position|ui-cell-outlives-row|ui-toggle-no-flip|ui-submit-keeps-draft|ui-field-text-dropped|ui-changed-always|ui-load-stale-epoch-accepted|ui-load-unmount-no-cancel|ui-load-epoch-reused|ui-load-rekey-no-cancel|ui-arrived-not-checked|ui-keep-skips-held-loads|ui-keep-skips-held-cells|ui-parked-cell-released|ui-parked-load-cancelled|ui-live-skips-parked|ui-await-failed-pending|ui-await-ready-pending|nou-ui-load-plan-drops-fetch|ui-input-signal-dropped|ui-check-not-pressable|ui-press-sends-nothing|ui-disabled-press-sends|ui-same-keep-stores-skipped)$' std/ui 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `std/ui/testdata/mutants.json: no row ui-same-keep-stores-skipped`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method

1. Read the rows (by name above) in their ledger, the Go tests that kill them now (internal/stage0/lower/uigroup_test.go, internal/stage0/lower/std_ui_load_test.go, internal/stage0/lower/std_ui_test.go: read only the parts about these rows), and std/ui's .ergo files and laws.
2. For each row find an existing std/ui law or test that kills it natively; where none does, write the Ergo law (a property over drawn inputs) or test (fixed cases; one test per rule) that states the behaviour the Go test checks, beside the declaration it is about; prefer one law per behaviour that kills several rows. Killer and anchor.tests: `std/ui:law:<Law>` or `std/ui:<TestName>`, ONLY Ergo killers (drop every Go killer of these rows).
3. Move the 25 rows that sit in a Go ledger (internal/stage0/lower/testdata/mutants.json) into std/ui/testdata/mutants.json (create it if absent, in the shape of a neighbouring std ledger): delete only these rows there, touch no other row, reorder and reformat nothing; add each unchanged except killers and anchor.
4. `bin/ergo fmt` on every .ergo file touched; run the Done and the accept lines.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## From the root
The Go ledgers the rows leave are shared by many units: delete only your rows. Units of the same package work on it at the same time (OFF-GO-STD-UI-UI-EXPLORE-LAWS, OFF-GO-STD-UI-STD-UI-BOUNDARY, OFF-GO-STD-UI-TEST-TRACE, OFF-GO-STD-UI-STD-UI-TEXT, OFF-GO-STD-UI-STD-UI-TEXT, OFF-GO-REPOINT-STD-UI-1, OFF-GO-REPOINT-STD-UI-2, OFF-GO-REPOINT-STD-UI-3, OFF-GO-REPOINT-STD-UI-4, OFF-GO-REPOINT-STD-UI-5, OFF-GO-REPOINT-STD-UI-6, OFF-GO-REPOINT-STD-UI-7, OFF-GO-REPOINT-STD-UI-8, OFF-GO-REPOINT-STD-UI-9, OFF-GO-REPOINT-STD-UI-10, OFF-GO-REPOINT-STD-UI-11, OFF-GO-REPOINT-STD-UI-12, OFF-GO-REPOINT-STD-UI-13, OFF-GO-REPOINT-STD-UI-14, OFF-GO-REPOINT-STD-UI-15, OFF-GO-REPOINT-STD-UI-16, OFF-GO-REPOINT-STD-UI-17, OFF-GO-REPOINT-STD-UI-18, OFF-GO-REPOINT-STD-UI-19, OFF-GO-REPOINT-STD-UI-21, OFF-GO-REPOINT-STD-UI-22, OFF-GO-REPOINT-STD-UI-23, OFF-GO-REPOINT-STD-UI-24, OFF-GO-REPOINT-STD-UI-25, OFF-GO-REPOINT-STD-UI-26): add new rows at the END of std/ui/testdata/mutants.json (create it only if absent at your base; if a sibling created it first, the root joins both), put a new law beside the declaration it is about (not at the end of a file), move and reformat nothing.

## Writable
std/ui/ (its .ergo files and testdata/), internal/stage0/lower/testdata/mutants.json, std/ui/testdata/mutants.json, std/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on)
1. `sh -c 'cd std && ../bin/ergo lint ./ui && ../bin/ergo fmt --check ./ui'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./ui'`
3. `go run ./scripts/mutants -check-apply std/ui`, `go run ./scripts/mutants -check-apply internal/stage0/lower`
4. Format fixpoint: `bin/ergo fmt` on every .ergo file you touched once more, then `git diff --exit-code` (exit 0).
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rulings of the Ergo root that hold here
- ERGO-ONLY rows: a row the package's Ergo law or test kills alone lists ONLY Ergo killers in killers and anchor.tests; drop the Go killer and any regenerate step that served only the Go route.
- A row whose mutant is INVALID fresh (does not compile, or its "to" is not as `bin/ergo fmt` prints it): never set the ledger's refused string. You MAY re-shape it: same name, file and rule; the new from/to breaks the SAME behaviour at the same declaration, compiles, is fmt-printed, and is killed fresh by an Ergo killer of the package; quote the old and new from/to side by side. If no compiling mutant breaks that behaviour, the row goes under Left with the reason.
- A port deletes the Go it replaces: here the delete units named above do it once every row is re-pointed. A row no Ergo law or test can kill: leave it unchanged, name it under Left with the reason; the delete unit then waits on it.
- If the mutant runner's coverage copy fails with "has a Go body as well as an IR body", merge origin wf10/mutants-coverage-build-of-an-ergo-test-meets-no-ir-body (c379e3b325, on main with Landing 507) into your branch and go on.

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-repoint-std-ui-20 (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-REPOINT-STD-UI-20, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
