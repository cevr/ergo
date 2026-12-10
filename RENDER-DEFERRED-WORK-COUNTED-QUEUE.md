Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-DEFERRED-WORK-COUNTED-QUEUE (branch ember/render-deferred-work-counted-queue, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New package `modules/render/deferq` (imported by `modules/render/api/deferq.ergo` so `examples/render` reaches it with zero orphan-package warning) implements a pure-Ergo deferred-work queue ordered by `(ExpiryFrame int64, Id int64)` and drained after urgent pass signals up to an integer work-unit `Budget` (never reading wall clocks, promoting expired `ExpiryFrame <= currentFrame` items ahead of speculative items), held by laws `UrgentFirst` and `DeferredNeverStarves`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f modules/render/deferq/deferq.ergo ] && [ -f modules/render/api/deferq.ergo ] || { echo 'missing modules/render/deferq/deferq.ergo or modules/render/api/deferq.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-ren-defq.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(UrgentFirst|DeferredNeverStarves)\$" ./deferq' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?UrgentFirst([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?DeferredNeverStarves([[:space:]]|$)/{b=1} /^FAIL/{f=1} {print} END{exit !(a && b && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls modules/render/deferq` -> `No such file or directory` (`RENDER/2026-12-09-onejs-one.md:163,199` measured no expiry-ordered counted deferred work queue in `modules/render`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read research/RENDER/2026-12-09-onejs-one.md:199-203 (`ONE-4 deferred queue`) and modules/render/api/api.ergo:1-60. 2. Create `modules/render/deferq/deferq.ergo` (pure Ergo, binary min-heap or sorted priority queue, zero floats, zero clock calls): define `Item[T]{Id int64, EnqueuedFrame int64, ExpiryFrame int64, Cost int, Payload T}` (`Cost >= 1`), `Queue[T]`, `Enqueue`, `Cancel(q, id)`, and `StepPass[U, T](q Queue[T], frame int64, urgent []U, budget int) (Queue[T], PassReceipt[U, T])`: every `urgent` item commits immediately in `PassReceipt.Urgent` before any deferred item runs; then any deferred item whose `ExpiryFrame <= frame` (overdue/due at `frame`) MUST run in `(ExpiryFrame, Id)` order (preventing starvation even if `Cost > budget`), and while remaining `budget - spent > 0`, non-expired items whose `Cost <= budget - spent` drain in `(ExpiryFrame, Id)` order, recording exact `PassStats{UrgentCommitted int, DeferredRun int, UnitsSpent int, OverdueFlushed int, Remaining int}`. 3. Prove `law UrgentFirst(seed int)` (for any urgent signals arriving while non-expired deferred items wait, every urgent signal commits in the very next pass and non-expired `UnitsSpent <= budget`) and `law DeferredNeverStarves(seed int)` (under arbitrary adversarial arrivals of tighter-deadline items, every uncancelled item runs at or before its `ExpiryFrame` for any `budget >= 1`, and equal-expiry items run in FIFO `Id` order). 4. Create `modules/render/api/deferq.ergo` exposing `NewDeferredQueue[T]()` so `modules/render/api` imports `modules/render/deferq` on the `examples/render` reach graph. 5. Add mutant rows `render-deferq-ties-break-lifo`, `render-deferq-exceeds-budget-before-expiry`, and `render-deferq-starves-expired-item` in `modules/render/testdata/mutants.json`. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/render/api/api.ergo:1-60; std/ui/stats.ergo:1-70.

## From the root
Shares files with: RENDER-RIG-LAW-AGAINST-A-REFERENCE-FOLD (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); GEN-MCP-IMAGE-CONTENT-BLOCK (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-MP4-MULTI-FRAME-CLIP (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-MP4-INTEROP-FIXTURE (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-FRAME-NEXT-DUE-AND-REASONS (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)). Keep to your ranges; move and reformat nothing.

## Writable
modules/render/deferq/deferq.ergo, modules/render/api/deferq.ergo, modules/render/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo lint ./deferq && ../../bin/ergo lint ./api && ../../bin/ergo fmt --check ./deferq ./api'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./deferq ./api'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/gf-rdef-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-deferq-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
- Screen this unit passed (keep to it): AGENTS.md (counted work units, never wall-clock bounds in tests) and research/RENDER/2026-12-09-onejs-one.md:199-203 (ONE-4).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
