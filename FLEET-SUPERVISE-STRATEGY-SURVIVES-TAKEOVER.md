Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# FLEET-SUPERVISE-STRATEGY-SURVIVES-TAKEOVER (branch ember/fleet-supervise-strategy-survives-takeover, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New model file `models/fleet/supervise.ergo` extends `models/fleet/monitor.ergo`'s cross-node monitor protocol to multi-watcher and supervisor takeover (`SuperviseDesign` `machine[SuperviseWorld, SuperviseAct]`), proving `law StrategySurvivesTakeover`, `law MonitorFollowsOnlyOnReregister`, and `law EachMonitorNotifiedOnce` with fault machines showing broken restart/notification guarantees when pending restart intent is volatile or monitor edges implicitly follow an un-reregistered epoch.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f models/fleet/supervise.ergo ] || { echo 'missing models/fleet/supervise.ergo'; exit 1; }; } && { git grep -F 'StrategySurvivesTakeover' -- models/fleet/supervise.ergo >/dev/null || { echo 'missing StrategySurvivesTakeover in models/fleet/supervise.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-fleet-sup.XXXXXX) && { ./bin/ergo test --fresh -k '(^|[.])SuperviseDesign[.](StrategySurvivesTakeover|MonitorFollowsOnlyOnReregister|EachMonitorNotifiedOnce)$' ./models/fleet 2>&1 | tee "$d/log" && awk '/^ok law SuperviseDesign[.]StrategySurvivesTakeover/{a=1} /^ok law SuperviseDesign[.]MonitorFollowsOnlyOnReregister/{b=1} /^ok law SuperviseDesign[.]EachMonitorNotifiedOnce/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'StrategySurvivesTakeover\|MonitorFollowsOnlyOnReregister' -- models/fleet/` -> nothing (`models/fleet/monitor.ergo:59-64` explicitly notes the supervisor restart strategy across nodes was left out of the first slice).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read models/fleet/monitor.ergo:1-191 and models/supervise/group.ergo:1-140 (remember models in `models/fleet` do not import `models/supervise`; prefix all identifiers in `supervise.ergo` with `Sup`/`sup` to avoid name collisions with `monitor.ergo`). 2. Create `models/fleet/supervise.ergo` modelling a parent supervisor cell (epochs 1..2, durable restart intent + monitor registration table for 2 watchers) supervising a child cell (epochs 1..3): when epoch-1 child dies, both registered watchers receive the epoch-1 death notice once (`EachMonitorNotifiedOnce`), the supervisor durably records restart intent and re-registers its monitor edge on the restarted epoch-2 child (`MonitorFollowsOnlyOnReregister`: without `Reregister`, epoch-2 death emits no notice; with `Reregister`, it does), and if the supervisor itself crashes and is taken over at supervisor epoch 2 mid-restart, the new supervisor owner completes the pending child restart + re-registration (`StrategySurvivesTakeover`). 3. Add two fault machines (`VolatileRestartLostOnSupervisorTakeover` and `ImplicitFollowNotifiesUnregisteredEpoch`) whose `Breaks` laws prove each fault fails its corresponding design law. 4. Add mutant rows `fleet-supervise-model-drops-intent-on-takeover`, `fleet-supervise-model-follows-without-reregister`, and `fleet-supervise-model-notifies-watcher-twice` in `models/fleet/testdata/mutants.json`. 5. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
models/fleet/monitor.ergo:1-191; models/supervise/group.ergo:1-140; models/fleet/testdata/mutants.json:1-90.

## From the root
Shares files with: FLEET-ALARMS-MODEL (models/fleet/testdata/mutants.json:80+ (append rows, merge=ergo-rows)); FLEET-LEASE-WATCHDOG (models/fleet/testdata/mutants.json:80+ (append rows, merge=ergo-rows)). Keep to your ranges; move and reformat nothing.

## Writable
models/fleet/supervise.ergo, models/fleet/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c './bin/ergo lint ./models/fleet && ./bin/ergo fmt --check ./models/fleet'`
2. `./bin/ergo test --fresh -j 2 ./models/fleet`
3. `go run ./scripts/mutants -check-apply models/fleet`
4. `m=$(mktemp /tmp/gf-flsup-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fleet-supervise-model-' models/fleet 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:835 (Actors, 2026-10-06: BEAM/OTP supervision semantics) and state.md:4049 (W-FLEET-SUPERVISE-MONITOR-MODEL follow-ups).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
