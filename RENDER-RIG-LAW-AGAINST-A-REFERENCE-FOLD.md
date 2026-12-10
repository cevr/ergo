Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-RIG-LAW-AGAINST-A-REFERENCE-FOLD (branch ember/render-rig-law-against-a-reference-fold, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
In modules/render/rig, Animator.FrameOrderIndependent compares EvalAt(doc, t) (after evaluating other times in forward and reverse order) against an independent reference model `referenceFrameAt(doc, t)` that folds ordered events into active/previous state poses and Q16.16 blend weights without calling `fold`, and `validate(doc)` refuses with `BadDoc` any `Track` whose target node in `doc.Scene` is a `scene.Clip` and whose `Channel` is `Red | Green | Blue | Alpha` (held by `law ClipColorTrackIsRefused`).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ClipColorTrackIsRefused' -- modules/render/rig/ >/dev/null || { echo 'missing ClipColorTrackIsRefused in modules/render/rig/'; exit 1; }; } && { git grep -F 'referenceFrameAt' -- modules/render/rig/ >/dev/null || { echo 'missing referenceFrameAt in modules/render/rig/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-rig-fold.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(FrameOrderIndependent|ClipColorTrackIsRefused)\$" ./rig' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?FrameOrderIndependent([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?ClipColorTrackIsRefused([[:space:]]|$)/{b=1} /^FAIL/{f=1} {print} END{exit !(a && b && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'ClipColorTrackIsRefused\|referenceFrameAt' -- modules/render/rig/` -> nothing (Animator.FrameOrderIndependent in modules/render/rig/machine.ergo:83-102 compares `EvalAt(doc, t)` only against itself, and `posedNode` in modules/render/rig/track.ergo:244-251 silently drops colour channels on `scene.Clip`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/render/rig/machine.ergo:60-240 (`Animator`, `FrameOrderIndependent`, `EvalAt`, `fold`, `modelAt`, `mixed`, `weightOf`) and :385-415 (`validate`), plus modules/render/rig/track.ergo:215-395 (`PoseScene`, `posedNode`, `channelIn`). 2. In modules/render/rig/machine.ergo, write an independent reference fold `referenceFrameAt(doc Doc, t Rat) (scene.Scene, MachineSnapshot)` (extending `modelAt` at :170-198 without calling `fold`): walk `ordered(doc.Events)` for `Cmp(e.At, t) <= 0`, update input values, pick the first matching transition from the current state, record `(prevState, blend, state, entered, taken)`, compute Q16.16 blend weight over `[0, Q16One]`, and compute each channel of `doc.Scene` directly from the state tracks (`At(tr, Sub(t, entered))` mixed from `clipOf(m, prevState)` at `Zero()` when `0 <= weight < Q16One`). Strengthen `Animator.FrameOrderIndependent` (:83-102) so that for drawn `(a, b)` and drawn query time `t` across `[0..40]` frames (not only event instants, so mid-blend weights `0 < w < Q16One` are exercised), `EvalAt(doc, t)` equals `referenceFrameAt(doc, t)` and still equals `EvalAt(doc, t)` after intervening calls at earlier and later times. 3. In `validate(doc Doc) fails BadDoc` (`machine.ergo:385-415`), inspect every state's tracks against `doc.Scene` (recursing into `scene.Clip.Children`): if a track's `Channel` is `Red | Green | Blue | Alpha` and the node with `Id == tr.Node` in `doc.Scene` is a `scene.Clip`, fail with `BadDoc{Reason: "a clip node has no colour channel"}`. Add `law ClipColorTrackIsRefused(ch int, v int)` beside `validate` proving that a `Doc` containing a `scene.Clip` node (`trackScene` or a clip child scene) accepts bounds tracks (`Left | Top | Right | Bottom`) through `EvalAt` and fails with `BadDoc` for every colour channel (`Red`, `Green`, `Blue`, `Alpha`). 4. Add mutant rows `render-rig-fold-model-mix-weight` (mutating blend mix weight in `EvalAt` or `mixed`, killed by `modules/render/rig:law:Animator.FrameOrderIndependent`) and `render-rig-clip-color-allowed` (skipping the clip colour check in `validate`, killed by `modules/render/rig:law:ClipColorTrackIsRefused`) at the end of `modules/render/testdata/mutants.json` while keeping all 7 existing `render-rig-*` rows passing. 5. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/render/rig/machine.ergo:60-245, 385-526; modules/render/rig/track.ergo:215-410; modules/render/testdata/mutants.json:330-450.

## From the root
Shares files with: RENDER-MP4-MULTI-FRAME-CLIP, RENDER-MP4-INTEROP-FIXTURE, RENDER-FRAME-NEXT-DUE-AND-REASONS, RENDER-DEFERRED-WORK-COUNTED-QUEUE (each appends rows at the end of modules/render/testdata/mutants.json:450+, merged by merge=ergo-mutants). Keep to your ranges; move and reformat nothing.

## Writable
modules/render/rig/machine.ergo, modules/render/rig/track.ergo, modules/render/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo lint ./rig && ../../bin/ergo fmt --check ./rig'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./rig'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/gf-rig-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-rig-(fold-model|clip-color)-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules render`
6. `go run ./scripts/examples render`
7. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:72-95 (Composability, consistency, and explicit failure contracts over silent no-ops) and state.md:4215 (RENDER-W1-RIG accept follow-up).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
