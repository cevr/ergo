Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# FLEET-ALARMS-BUCKET-AND-TAKEOVER (branch ember/fleet-alarms-bucket-and-takeover, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New package `modules/fleet/alarm` implements epoch-fenced, bucket-indexed durable cell alarms (`Schedule`, `Cancel`, `PollDue`, `AdoptAndFire`) over `modules/objstore/objstore`, `modules/fleet/owner`, and `modules/fleet/bucket`, wired into `examples/fleet/cmd/fleet` (`fleet alarm STORE` and `fleet trace SEED alarm`) so the package has a live non-test entry caller, with laws `CommittedAlarmAdoptsAfterLeaseExpiry` and `StaleEpochAlarmCannotFire` over `time.Manual`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f modules/fleet/alarm/alarm.ergo ] || { echo 'missing modules/fleet/alarm/alarm.ergo'; exit 1; }; } && { git grep -F 'github.com/cevr/ergo/modules/fleet/alarm' -- examples/fleet/cmd/fleet/ >/dev/null || { echo 'missing examples/fleet/cmd/fleet importer of modules/fleet/alarm'; exit 1; }; } && d=$(mktemp -d /tmp/gf-fleet-alarm-pkg.XXXXXX) && { sh -c 'cd modules/fleet && ../../bin/ergo test --fresh -k "(^|[.])(CommittedAlarmAdoptsAfterLeaseExpiry|StaleEpochAlarmCannotFire)\$" ./alarm' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?CommittedAlarmAdoptsAfterLeaseExpiry([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?StaleEpochAlarmCannotFire([[:space:]]|$)/{b=1} /^FAIL/{f=1} {print} END{exit !(a && b && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls modules/fleet/alarm` -> `No such file or directory`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/fleet/owner/lease.ergo:1-143, modules/fleet/owner/write.ergo:1-140, modules/fleet/bucket/bucket.ergo:1-160, modules/fleet/pool/explore.ergo:1-120, and examples/fleet/cmd/fleet/{main,takeover}.ergo:1-90. 2. Create `modules/fleet/alarm/alarm.ergo` (zero `import go`, zero `go.Foreign`): represent a durable cell alarm `Alarm{Cell owner.Cell, Epoch int, DueMs int64, Payload string}` stored in `objstore.Store` under a bucket-listable prefix `alarms/<zero-padded-dueMs>-<hex-cell>-e<epoch>` plus per-cell active pointer `cells/<hex-cell>/alarm` written and reread-fenced against the holder's `(Name, Inc, Epoch)` BEFORE acknowledging commit (`Schedule(store, h, cell, dueMs, payload)` fails `owner.Deposed | owner.NotOwner | objstore.Unavailable`; `Cancel(store, h, cell)` deletes/tombstones the active alarm under epoch check; `Due(store, nowMs)` lists due keys `<= nowMs`; `Adopt(store, h, a)` claims or verifies ownership of `a.Cell` once the previous owner's lease+skew has expired, skips/cleans stale-epoch or superseded alarms, and returns the updated `owner.Holder` and fired `Option[Alarm]`). 3. In `modules/fleet/alarm/alarm.ergo` and `explore.ergo`, place seeded laws `law CommittedAlarmAdoptsAfterLeaseExpiry(seed int)` (over `objstore/memory` and `time.Manual`: node A schedules an alarm before commit ack and crashes/stops renewing; before `TTL + Skew` node B cannot steal it; once `TTL + Skew` passes node B adopts `cell` at `epoch + 1`, fires the alarm exactly once, and cleans the due entry) and `law StaleEpochAlarmCannotFire(seed int)` (a deposed epoch-1 holder or an alarm entry superseded/cancelled in epoch 2 never fires and mutates no live cell state), plus `Trace(seed int) string` for deterministic schedule trace output. 4. Wire `examples/fleet/cmd/fleet/alarm.ergo` and `examples/fleet/cmd/fleet/main.ergo` (`trace SEED alarm` arm calling `alarm.Trace(seed)` without breaking any existing `examples/fleet/cases/*` output!) and document `alarm` in `modules/fleet/README.md`. 5. Add mutant rows `fleet-alarm-fires-before-lease-expiry`, `fleet-alarm-stale-epoch-fires`, and `fleet-alarm-cancel-leaves-due` in `modules/fleet/testdata/mutants.json`, killed by the two laws. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/fleet/owner/lease.ergo:1-143; modules/fleet/bucket/bucket.ergo:1-155; modules/fleet/owner/explore.ergo:1-120; examples/fleet/cmd/fleet/main.ergo:1-110; modules/fleet/README.md:1-60.

## From the root
Shares files with: FLEET-LEASE-WATCHDOG (appends rows at the end of modules/fleet/testdata/mutants.json, merged by merge=ergo-mutants). Keep to your ranges; move and reformat nothing.

## Writable
modules/fleet/alarm/alarm.ergo, modules/fleet/alarm/explore.ergo, modules/fleet/README.md, modules/fleet/testdata/mutants.json, examples/fleet/cmd/fleet/alarm.ergo, examples/fleet/cmd/fleet/main.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/fleet && ../../bin/ergo lint ./alarm && ../../bin/ergo fmt --check ./alarm'`
2. `sh -c 'cd modules/fleet && ../../bin/ergo test --fresh -j 2 ./alarm'`
3. `go run ./scripts/mutants -check-apply modules/fleet`
4. `m=$(mktemp /tmp/gf-flpkg-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fleet-alarm-' modules/fleet 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
- Screen this unit passed (keep to it): docs/decisions.md:835 (Actors, 2026-10-06: pure library-only durability) and research/WORKERD-1209/units.md:31-45 (FLEET-ALARMS, zero Go-runtime coupling).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
