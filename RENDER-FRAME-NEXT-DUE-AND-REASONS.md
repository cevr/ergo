Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-FRAME-NEXT-DUE-AND-REASONS (branch ember/render-frame-next-due-and-reasons, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New package `modules/render/pace` (imported by `modules/render/api/pace.ergo` so `examples/render` reaches it with zero orphan-package warning) implements demand-driven frame scheduling (`NextDue = Idle{} | EveryFrame{} | At{Time rig.Rat}`, `Reason` variants `Input | Timeline | Scroll | Commit | Layout | Paint | External`, and counted `FrameStats` + `StepLoop` over `rig.Animator`), held by laws `IdleAsksNoFrame`, `DueIsEnough`, and `ReasonsAccountForFrames`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f modules/render/pace/pace.ergo ] && [ -f modules/render/api/pace.ergo ] || { echo 'missing modules/render/pace/pace.ergo or modules/render/api/pace.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-ren-pace.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(IdleAsksNoFrame|DueIsEnough|ReasonsAccountForFrames)\$" ./pace' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?IdleAsksNoFrame([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?DueIsEnough([[:space:]]|$)/{b=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?ReasonsAccountForFrames([[:space:]]|$)/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls modules/render/pace` -> `No such file or directory` (`RENDER/2026-12-09-onejs-one.md:163` measured zero `NextDue`/`NeedsFrame` in `modules/render`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/render/rig/{rat,track,machine}.ergo:1-140, modules/render/api/api.ergo:1-90, and modules/render/README.md:1-60. 2. Create `modules/render/pace/pace.ergo` (pure Ergo, zero wall-clock reads, zero floats): define `type Reason = Input{} | Timeline{} | Scroll{} | Commit{} | Layout{} | Paint{} | External{}`, `type NextDue = Idle{} | EveryFrame{} | At{Time rig.Rat}`, `type ReasonCounts { Input int, Timeline int, Scroll int, Commit int, Layout int, Paint int, External int }`, and `NextDueAt(doc rig.Doc, now rig.Rat, frameStep rig.Rat, pending []Reason) (NextDue, []Reason)` computing when the next frame is owed: if `pending` is non-empty, a frame is owed now for `pending`; after drawing at `now`, if an active blend (`0 <= weight < Q16One`) or non-Step keyframe interval `(k_i.At <= elapsed < k_{i+1}.At)` is running, `NextDue` is `EveryFrame{}` (with `Timeline{}` reason); else if a future `Step` keyframe or future `doc.Events` timestamp `t_next > now` exists, `NextDue` is `At{Time: earliest t_next}` (with `Timeline{}`/`Input{}`); else `Idle{}`. 3. Prove the three laws from ONE-1 and ONE-3: `law IdleAsksNoFrame(n int)` (a settled document with no future events or active tracks advanced `N` ticks draws `0` frames), `law DueIsEnough(a int, b int)` (stepping a demand-driven loop that draws ONLY when `NextDue` says `EveryFrame` or `now >= At.Time` yields the exact same scene at every tick `0..45` as drawing every single tick!), and `law ReasonsAccountForFrames(a int, b int)` (every drawn frame records at least one reason in `ReasonCounts`, the sum of `FramesWithReason` covers `DrawnFrames`, and an external/scroll-only wake records `0` `Commit` frames). 4. Create `modules/render/api/pace.ergo` exposing `ScheduleOf(doc rig.Doc, now rig.Rat, step rig.Rat) pace.NextDue` (without editing `api.ergo` so generated `*api` files need no regen!) so `modules/render/api` imports `modules/render/pace` on the live `examples/render` import graph, and note `pace` in `modules/render/README.md`. 5. Add mutant rows `render-pace-due-skips-future-event`, `render-pace-blend-reports-idle`, and `render-pace-drops-reason-count` in `modules/render/testdata/mutants.json`. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/render/rig/rat.ergo:1-97; modules/render/rig/machine.ergo:1-140; modules/render/rig/track.ergo:1-120; modules/render/api/api.ergo:1-75; modules/render/README.md:1-50.

## From the root
Shares files with: RENDER-RIG-LAW-AGAINST-A-REFERENCE-FOLD (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); GEN-MCP-IMAGE-CONTENT-BLOCK (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-MP4-MULTI-FRAME-CLIP (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-MP4-INTEROP-FIXTURE (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-DEFERRED-WORK-COUNTED-QUEUE (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)). Keep to your ranges; move and reformat nothing.

## Writable
modules/render/pace/pace.ergo, modules/render/api/pace.ergo, modules/render/README.md, modules/render/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo lint ./pace && ../../bin/ergo lint ./api && ../../bin/ergo fmt --check ./pace ./api'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./pace ./api'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/gf-rpace-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-pace-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
- Screen this unit passed (keep to it): NORTH_STAR.md:112 (zero wasted work when idle, counted deterministic budgets) and research/RENDER/2026-12-09-onejs-one.md:193-198 (ONE-1 + ONE-3).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
