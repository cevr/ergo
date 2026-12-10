Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# FLEET-ALARMS-MODEL (branch ember/fleet-alarms-model, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New model file models/fleet/alarm.ergo defines `AlarmDesign` (`machine[AlarmWorld, AlarmAct]`) proving `law CommittedAlarmFiresOrIsCancelled` and `law StaleEpochAlarmIsNoOp`, alongside fault machines `AlarmAfterCommit` (writing the alarm index after acknowledging the commit, breaking `CommittedAlarmFiresOrIsCancelled` on crash) and `UnfencedAlarmFire` (firing a due alarm without checking the cell's current record epoch, breaking `StaleEpochAlarmIsNoOp` after takeover).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f models/fleet/alarm.ergo ] || { echo 'missing models/fleet/alarm.ergo'; exit 1; }; } && { git grep -F 'CommittedAlarmFiresOrIsCancelled' -- models/fleet/alarm.ergo >/dev/null || { echo 'missing CommittedAlarmFiresOrIsCancelled in models/fleet/alarm.ergo'; exit 1; }; } && { git grep -F 'StaleEpochAlarmIsNoOp' -- models/fleet/alarm.ergo >/dev/null || { echo 'missing StaleEpochAlarmIsNoOp in models/fleet/alarm.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-fleet-alarm-mod.XXXXXX) && { ./bin/ergo test --fresh -k '(^|[.])(AlarmDesign|AlarmAfterCommit|UnfencedAlarmFire)[.](CommittedAlarmFiresOrIsCancelled|StaleEpochAlarmIsNoOp|Breaks)$' ./models/fleet 2>&1 | tee "$d/log" && awk '/^ok law AlarmDesign[.]CommittedAlarmFiresOrIsCancelled/{a=1} /^ok law AlarmDesign[.]StaleEpochAlarmIsNoOp/{b=1} /^ok law AlarmAfterCommit[.]Breaks/{c=1} /^ok law UnfencedAlarmFire[.]Breaks/{e=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && e && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls models/fleet/alarm.ergo` -> `No such file or directory`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read models/fleet/monitor.ergo:1-191 and models/fleet/renew.ergo:1-137 to follow the exact `machine[World, Act]` style (`Decision[World, string]`, `Enter`, `Ignore`, `fair weak`, `always`, `leadsto`, `never leadsto`, and fault constants; remember models in `models/fleet` live in one package so prefix helper/type names with `Alarm`/`alarm` to avoid colliding with `Monitor*` or `Renew*`). 2. Create `models/fleet/alarm.ergo` modelling one cell across epochs 1 and 2, one durable bucket alarm record `(AlarmEpoch, Due, Cancelled)`, an in-flight step commit `(StepPending, IndexWritten, Committed)`, owner crash + lease expiry + takeover to epoch 2, and alarm evaluation/adoption (`SetAlarm`, `WriteAlarmIndex`, `AckAlarmCommit`, `CancelAlarm`, `TickDue`, `OwnerCrash`, `Takeover`, `FireAlarm`). 3. Under `AlarmSound`, `AckAlarmCommit` requires `IndexWritten` for the current epoch before acknowledging `Committed`, `CancelAlarm` tombstones or clears the current epoch's alarm, `Takeover` moves the cell to `Epoch + 1` after `OwnerCrash`, and `FireAlarm` fires a due uncancelled alarm only when the holder owns the cell (at the alarm's epoch, or after adopting the dead owner's due alarm at `Epoch + 1` once claimed, fencing out any stale-epoch unfenced firing from the deposed owner or duplicate firing for an already-cancelled/superseded alarm). 4. Prove on `AlarmDesign`: `law CommittedAlarmFiresOrIsCancelled` (`leadsto` from a committed alarm to fired-once or cancelled under weak fairness of `TickDue`, `Takeover`, and `FireAlarm`) and `law StaleEpochAlarmIsNoOp` (`always`: a deposed stale-epoch holder never fires an alarm and no alarm fires after cancellation or more than once). 5. Define fault machines `AlarmAfterCommit` (acknowledges `Committed` before `WriteAlarmIndex`, so `OwnerCrash` loses the uncommitted index and `law Breaks never leadsto ...` holds) and `UnfencedAlarmFire` (allows a deposed epoch-1 process or stale alarm record to fire without epoch/ownership check, violating `StaleEpochAlarmIsNoOp` so `law Breaks` holds). 6. Add at least two mutant rows `fleet-alarm-model-ack-without-index` and `fleet-alarm-model-fire-ignores-epoch` in `models/fleet/testdata/mutants.json`, killed by `AlarmDesign` laws. 7. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
models/fleet/monitor.ergo:1-191; models/fleet/renew.ergo:1-137; models/fleet/fleet.ergo:1-120; models/fleet/testdata/mutants.json:1-90.

## From the root
Shares files with: FLEET-SUPERVISE-STRATEGY-SURVIVES-TAKEOVER, FLEET-LEASE-WATCHDOG (append rows at the end of models/fleet/testdata/mutants.json, merged by merge=ergo-mutants). Keep to your ranges; move and reformat nothing.

## Writable
models/fleet/alarm.ergo, models/fleet/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c './bin/ergo lint ./models/fleet && ./bin/ergo fmt --check ./models/fleet'`
2. `./bin/ergo test --fresh -j 2 ./models/fleet`
3. `go run ./scripts/mutants -check-apply models/fleet`
4. `m=$(mktemp /tmp/gf-flmod-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fleet-alarm-model-' models/fleet 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:835 (Actors, 2026-10-06: library-only durability and explicit failure boundaries) and research/WORKERD-1209/units.md:31-45 (FLEET-ALARMS).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
