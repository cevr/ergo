Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# W-FLEET-SIM-N-NODES-ONE-PROCESS (branch ember/w-fleet-sim-n-nodes-one-process, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New package `modules/fleet/sim` (imported by `examples/fleet/cmd/fleet` via `fleet sim SEED` so it has a live non-test caller) runs `N` fleet nodes (`2..5`) in one process over one shared `objstore` fault wrapper, `time.Manual`, and a seeded event/fault queue (node pause, crash, partition, lease expiry, takeover, routed requests), producing byte-identical trace digests for a given seed and printing a deterministic replay command on invariant failure, held by laws `SimSameSeedSameTrace` and `SimLinearizableCommitsAcrossFaults`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f modules/fleet/sim/sim.ergo ] || { echo 'missing modules/fleet/sim/sim.ergo'; exit 1; }; } && { git grep -F 'github.com/cevr/ergo/modules/fleet/sim' -- examples/fleet/cmd/fleet/ >/dev/null || { echo 'missing examples/fleet/cmd/fleet importer of modules/fleet/sim'; exit 1; }; } && d=$(mktemp -d /tmp/gf-fleet-sim.XXXXXX) && { sh -c 'cd modules/fleet && ../../bin/ergo test --fresh -k "(^|[.])(SimSameSeedSameTrace|SimLinearizableCommitsAcrossFaults)\$" ./sim' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?SimSameSeedSameTrace([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?SimLinearizableCommitsAcrossFaults([[:space:]]|$)/{b=1} /^FAIL/{f=1} {print} END{exit !(a && b && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls modules/fleet/sim` -> `No such file or directory`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/fleet/owner/{explore,trace}.ergo, modules/fleet/route/{explore,route,node}.ergo, modules/objstore/fault/fault.ergo, modules/objstore/memory/memory.ergo, and examples/fleet/cmd/fleet/main.ergo:1-115. 2. Create `modules/fleet/sim/sim.ergo` (zero `import go`, zero OS sockets or wall clocks): build `Run(cfg SimConfig) SimResult` driving `N` (`2..5`) in-process node state holders (`owner.Holder` + `route.Router`) over one `memory.New()` store wrapped per-node in `objstore/fault` (allowing drawn per-node `Unavailable` partitions and pauses) and one `time.Manual` clock; step drawn events (claim, restore, write/commit, route/forward, renew, partition, heal, crash, restart) for `cfg.Steps` ticks, recording a canonical event trace and checking after every step that no two nodes hold live confirmed ownership of the same cell at once and every acknowledged write survives every subsequent takeover in commit order (`ReplayCmd: "fleet sim <seed>"` on any violation). 3. Prove `law SimSameSeedSameTrace(seed int)` (`Run` twice on the same seed yields byte-equal `Trace` and `Committed` state) and `law SimLinearizableCommitsAcrossFaults(seed int)` (across `2..4` nodes and `3` cells with injected partitions and crashes, every acknowledged write is present in the final restored chain of its cell with zero split-brain epoch regression). 4. Wire `fleet sim SEED` in `examples/fleet/cmd/fleet/{sim,main}.ergo` (keeping all existing `examples/fleet/cases/*` outputs unchanged!) and note `sim` in `modules/fleet/README.md`. 5. Add mutant rows `fleet-sim-drops-acked-check` and `fleet-sim-unseeded-step` in `modules/fleet/testdata/mutants.json`. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/fleet/owner/explore.ergo:1-140; modules/fleet/route/explore.ergo:1-140; modules/objstore/fault/fault.ergo:1-120; examples/fleet/cmd/fleet/main.ergo:1-115.

## From the root
Shares files with: FLEET-ALARMS-BUCKET-AND-TAKEOVER (examples/fleet/cmd/fleet/main.ergo:15-25,90-120 (subcommand dispatch); modules/fleet/README.md:10-35 (package table row); modules/fleet/testdata/mutants.json:310+ (append rows, merge=ergo-rows)); FLEET-LEASE-WATCHDOG (modules/fleet/testdata/mutants.json:310+ (append rows, merge=ergo-rows)). Keep to your ranges; move and reformat nothing.

## Writable
modules/fleet/sim/sim.ergo, modules/fleet/README.md, modules/fleet/testdata/mutants.json, examples/fleet/cmd/fleet/sim.ergo, examples/fleet/cmd/fleet/main.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/fleet && ../../bin/ergo lint ./sim && ../../bin/ergo fmt --check ./sim'`
2. `sh -c 'cd modules/fleet && ../../bin/ergo test --fresh -j 2 ./sim'`
3. `go run ./scripts/mutants -check-apply modules/fleet`
4. `m=$(mktemp /tmp/gf-flsim-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fleet-sim-' modules/fleet 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules fleet`
6. `go run ./scripts/examples fleet`
7. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:835 (Actors, 2026-10-06) and state.md:4049 (W-FLEET-SIM-N-NODES-ONE-PROCESS unblocked).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
