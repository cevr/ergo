Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ATLAS-KERNEL-LUAU-RESTART-REPLAYS-THE-LOG (branch ember/atlas-kernel-luau-restart-replays-the-log, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`modules/atlas/kernel` (`luau_engine.ergo` and `worker/{step,vm}.ergo`) replays recorded `State.History` (`ReplayFrame` / `worker.Replay`) into a fresh Luau worker session whenever a worker restarts after a crash or cut, restoring committed data globals and pure definitions while answering recorded `CallOut` IDs from the log without invoking the host bridge again, compacts `State.History` on `Reset`/`Close`, and proves `law RestartedLuauWorkerRestoresDataGlobalsWithoutHostCalls`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'RestartedLuauWorkerRestoresDataGlobalsWithoutHostCalls' -- modules/atlas/kernel/ >/dev/null || { echo 'missing RestartedLuauWorkerRestoresDataGlobalsWithoutHostCalls in modules/atlas/kernel/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-atlas-rep.XXXXXX) && { sh -c 'cd modules/atlas && ../../bin/ergo test --fresh -k "(^|[.])RestartedLuauWorkerRestoresDataGlobalsWithoutHostCalls\$" ./kernel/...' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?RestartedLuauWorkerRestoresDataGlobalsWithoutHostCalls([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'RestartedLuauWorkerRestoresDataGlobals' -- modules/atlas/kernel/` -> nothing (`state.md:4000` notes `Serve()` never calls `Replay` on restart and `State.History` grows unboundedly).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read commit fe32013cbb (`git show fe32013cbb`), modules/atlas/kernel/worker/{frames,step,vm}.ergo, and modules/atlas/kernel/luau_engine.ergo:1-260. 2. Fix `VM.ReplayDeterminism` in `modules/atlas/kernel/worker/vm.ergo:38-65` if it feeds Scripted-only syntax so valid Luau statements exercise non-failure replay on Luau as well as Scripted, and clear/compact `State.History` when a session closes or resets so `State.History` does not retain dead sessions' frames forever. 3. In `modules/atlas/kernel/luau_engine.ergo` (and `worker/step.ergo` `Serve`/restart recovery), when a worker session restarts after an unexpected exit or cut while holding prior committed cells in `History`, feed `ReplayFrame` over the committed history into the new worker instance before running the new cell turn, counting 0 outbound host calls during the replay phase. 4. Prove `law RestartedLuauWorkerRestoresDataGlobalsWithoutHostCalls(a int, b int)` (a cell turn sets globals derived from a mocked host tool call; the worker is restarted/replaced; a second turn reads and combines those globals; the result equals an uninterrupted session's result and the host tool call count across the restart + second turn equals 0 replays of the first turn's call). 5. Add mutant rows `atlas-kernel-luau-replay-skipped-on-restart` and `atlas-kernel-luau-replay-leaks-closed-history` in `modules/atlas/testdata/mutants.json`. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/atlas/kernel/luau_engine.ergo:1-260; modules/atlas/kernel/worker/step.ergo:1-220, 660-815; modules/atlas/kernel/worker/vm.ergo:1-120.

## Writable
modules/atlas/kernel/luau_engine.ergo, modules/atlas/kernel/worker/step.ergo, modules/atlas/kernel/worker/vm.ergo, modules/atlas/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/atlas && ../../bin/ergo lint ./kernel && ../../bin/ergo lint ./kernel/worker && ../../bin/ergo fmt --check ./kernel ./kernel/worker'`
2. `sh -c 'cd modules/atlas && ../../bin/ergo test --fresh -j 2 ./kernel ./kernel/worker'`
3. `go run ./scripts/mutants -check-apply modules/atlas`
4. `m=$(mktemp /tmp/gf-atrep-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^atlas-kernel-luau-replay-' modules/atlas 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules atlas`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): plan.md:14386 (Owner q46: agent side Atlas/Luau kernel worker is core loop durability) and state.md:4000 (ATLAS-KERNEL-LUAU-RESTART-REPLAYS-THE-LOG).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
