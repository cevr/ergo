Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# FLEET-LEASE-WATCHDOG (branch ember/fleet-lease-watchdog, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`models/fleet/renew.ergo`, `modules/fleet/owner/{ownership,lease}.ergo`, and `modules/fleet/route/node.ergo` guard `Renewer` / `RenewDue` with a write-lock progress watchdog and store-response clock-skew check so a node whose write-lock holder makes zero progress past the stall bound while work waits, or whose observed store response skew exceeds `Config.Skew`, refuses renewal and self-fences (`WedgedLoopFences` and `SkewedClockFences`), while an unobstructed slow write with no stalled waiter or within-bound progress still `KeepsItsLease`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'WedgedLoopFences' -- models/fleet/renew.ergo >/dev/null || { echo 'missing WedgedLoopFences in models/fleet/renew.ergo'; exit 1; }; } && { git grep -F 'SkewedClockFences' -- modules/fleet/route/node.ergo >/dev/null || { echo 'missing SkewedClockFences in modules/fleet/route/node.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-fleet-wdog.XXXXXX) && { sh -c './bin/ergo test --fresh -k "WedgedLoopFences|SkewedClockFences" ./models/fleet && cd modules/fleet && ../../bin/ergo test --fresh -k "(^|[.])(KeepsItsLease|WedgedLoopFences|SkewedClockFences)\$" ./route' 2>&1 | tee "$d/log" && awk '/^ok law .*WedgedLoopFences/{a++} /^ok law .*SkewedClockFences/{b++} /^ok law .*KeepsItsLease/{c=1} /^FAIL/{f=1} {print} END{exit !(a>=2 && b>=1 && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'WedgedLoopFences\|SkewedClockFences' -- models/fleet/ modules/fleet/` -> nothing (`modules/fleet/route/node.ergo:67-90` renews unconditionally forever even when a write-lock holder wedges with waiters queued or local clock drifts past `Config.Skew`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read models/fleet/renew.ergo:1-137, modules/fleet/owner/{ownership,lease}.ergo:1-143, and modules/fleet/route/node.ergo:1-154. 2. In `models/fleet/renew.ergo`, extend `RenewDesign` (or add `WatchdogRenewDesign` beside `RenewDesign` so existing `RenewDesign` laws stay intact) modelling a waiter flag + stall counter (incremented each renewal third while a write holds the lock with zero step heartbeats and a waiter waiting, capped at stall bound `StallThirds`, e.g. 9 thirds = 3 TTLs) and observed store clock skew `SkewExceeded`: prove `law WedgedLoopFences` and `law SkewedClockFences` alongside a fault machine `BlindRenewerHoldsWedgedCells` that never fences a wedged lock. 3. In `modules/fleet/owner/{ownership,lease}.ergo` and `modules/fleet/route/node.ergo`, record lock progress (`takes` + optional `Heartbeat(n Node)` counter and active `waiters` atomic counter around `n.lock.permit.Push`, plus optional observed store timestamp skew check `ObserveStoreTime(n Node, storeMs int64)` comparing `|nowMs() - storeMs| > ms(Config.Skew)`): in `RenewDue(n Node)`, when observed skew exceeds `Config.Skew` or a lock holder has stalled with `waiters > 0` and zero progress/heartbeats across the configured stall bound (default `3 * TTL`, keeping `KeepsItsLease`'s single-holder slow-write schedule green!), fail `owner.LeaseExpired` so `Renewer` stops and the node self-fences. 4. Add laws `WedgedLoopFences(seed int)` and `SkewedClockFences(seed int)` in `modules/fleet/route/node.ergo` over `time.Manual`. 5. Add mutant rows `fleet-watchdog-ignores-wedged-waiter` and `fleet-watchdog-ignores-clock-skew` in `modules/fleet/testdata/mutants.json` (and `fleet-watchdog-model-no-fence` in `models/fleet/testdata/mutants.json`). 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
models/fleet/renew.ergo:1-137; modules/fleet/owner/lease.ergo:1-143; modules/fleet/route/node.ergo:1-154; research/WORKERD-1209/units.md:48-61.

## From the root
Shares files with: FLEET-ALARMS-MODEL (models/fleet/testdata/mutants.json:80+ (append rows, merge=ergo-rows)); FLEET-ALARMS-BUCKET-AND-TAKEOVER (modules/fleet/testdata/mutants.json:310+ (append rows, merge=ergo-rows)); FLEET-SUPERVISE-STRATEGY-SURVIVES-TAKEOVER (models/fleet/testdata/mutants.json:80+ (append rows, merge=ergo-rows)); W-FLEET-SIM-N-NODES-ONE-PROCESS (modules/fleet/testdata/mutants.json:310+ (append rows, merge=ergo-rows)). Keep to your ranges; move and reformat nothing.

## Writable
models/fleet/renew.ergo, models/fleet/testdata/mutants.json, modules/fleet/owner/ownership.ergo, modules/fleet/owner/lease.ergo, modules/fleet/route/node.ergo, modules/fleet/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c './bin/ergo lint ./models/fleet && ./bin/ergo fmt --check ./models/fleet'`
2. `sh -c 'cd modules/fleet && ../../bin/ergo lint ./owner && ../../bin/ergo lint ./route && ../../bin/ergo fmt --check ./owner ./route'`
3. `sh -c './bin/ergo test --fresh -j 2 ./models/fleet && cd modules/fleet && ../../bin/ergo test --fresh -j 2 ./owner ./route'`
4. `go run ./scripts/mutants -check-apply models/fleet modules/fleet`
5. `m=$(mktemp /tmp/gf-flwd-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fleet-watchdog-' models/fleet modules/fleet 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/examples -modules fleet objstore`
7. `go run ./scripts/examples fleet`
8. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:835 (Actors, 2026-10-06: explicit failure boundaries and fencing) and research/WORKERD-1209/units.md:48-61 (FLEET-LEASE-WATCHDOG).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
