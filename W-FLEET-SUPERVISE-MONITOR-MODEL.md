Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# W-FLEET-SUPERVISE-MONITOR-MODEL (branch ember/w-fleet-supervise-monitor-model, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
The model of supervision across nodes exists before any code: in models/fleet, a monitor is a durable wake keyed by the child cell's epoch, with the law that every monitored death or move is delivered to the monitor exactly once across restarts of either side, no notice for an epoch that was never owned, and two fault machines the laws refuse (notice lost on the monitor's restart; duplicate notice after takeover).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
d=$(mktemp -d /tmp/w-law.XXXXXX) && { { git grep -n 'MonitoredDeathIsDeliveredOnce' models/fleet || { echo 'missing MonitoredDeathIsDeliveredOnce in models/fleet/monitor.ergo'; exit 1; }; } && sh -c 'cd models/fleet && "$0"/bin/ergo test --fresh -k "(^|[.])MonitoredDeathIsDeliveredOnce\$" .' "$PWD" 2>&1 | tee "$d"/log ; grep -E '^ok law MonitoredDeathIsDeliveredOnce ' "$d"/log ; }
```
Red at the base: tmp/orchestrate/wf10/units/FLEET-SUPERVISE/spec.md (unopened; its 'Done line (to sharpen)' is sharpened here to the first slice with one law): 'MODEL FIRST: monitor as a durable wake keyed by epoch; laws: every monitored death or move is delivered to the monitor exactly once across restarts of either side; no notice for an epoch that was never owned; … fault machines: notice lost on the monitor's restart; duplicate notice after takeover.' models/fleet has call, fleet, framed, pool, renew, route and no monitor [RAN: ls]. parked.md:21: 'supervision across nodes, observability, replay have specs and are not opened; nothing deployed'. Its WAITS ON (FLEET-ROUTE on main) is met on main [RAN at 73c1ef5ed: modules/fleet/route/ holds cells, explore, forward, node, route].. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
BASE: main 73c1ef5ed (Landing 473). GATE: deploys are the owner's (parked.md:21). This unit stops before any: 'No deploy, no paid call, no network call to a real cloud in any check' (the spec); real providers are reached only by a command the owner runs. 1. The machine: cells with epochs, a monitor edge as a durable fact, events (child owner dies, child restored at epoch+1, monitor restarts, takeover). 2. MonitoredDeathIsDeliveredOnce and NoNoticeForAnUnownedEpoch as laws over the machine's reachable states (the explorer models/fleet already uses). 3. The two fault machines as mutant rows (fleet-monitor-notice-lost-on-restart, fleet-monitor-duplicate-after-takeover), each refused by a law. 4. Not in this unit: the supervisor's restart strategy across nodes (the next slice) and any code in modules/fleet. RULES (you cannot ask): the spec's Done sentence is wider than this unit: do the slice named in 'goal' and list the rest of the spec's sentence in the hand-back as the next units, one line each with its law's name; time is counted in events, never read from a clock; a failing seed prints its replay command.

## Read first
tmp/orchestrate/wf10/units/FLEET-SUPERVISE/spec.md (whole); ~/.cache/baton/wf10/research/BEAM-FLEET-1129/findings.md and ACTOR-DEPLOY-1129/findings.md (the spec's 'read first'); models/fleet/route.ergo and renew.ergo (the form: a machine, its signals, its laws, its mutant machines); models/supervise/group.ergo (the single-node restart strategies: the cross-node model reuses its strategy type by reading, not by import if models do not import each other: check models/fleet's imports).

## Writable
models/fleet/monitor.ergo, models/fleet/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `m=$(mktemp /tmp/w-mut.XXXXXX); go run ./scripts/mutants -fresh -workers 2 -run '^fleet-monitor-' models/fleet 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"`
2. `sh -c 'cd models/fleet && ../../bin/ergo test . && ../../bin/ergo lint .'`
3. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves docs/decisions.md:11 (code is the authority, not prose) (model first, the protocol is its laws) for parked work whose build is not the owner's gate (parked.md:21). Off the NB-7a path: queued behind the native main line and the landing work (riff verdict 2026-12-06). DELETES nothing.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
