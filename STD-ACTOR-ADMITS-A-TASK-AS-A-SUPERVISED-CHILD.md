Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-ACTOR-ADMITS-A-TASK-AS-A-SUPERVISED-CHILD (branch ember/std-actor-admits-a-task-as-a-supervised-child, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
std/actor gets FromTask and TemporaryTask so a task.Task can be supervised directly as a Target. `std/actor/beam.ergo:195-197` seals `type Target { asPeer() peer }` over unexported `type peer` (`beam.ergo:183-191`), so `TemporaryChild` and `ChildSpec` (`std/actor/supervise.ergo:25-46`) cannot supervise a `task.Task[T, E]` without wrapping it in a dummy actor (`state.md:6522`). After the unit: `std/actor/beam.ergo` exports `FromTask[T own, E](t task.Task[T, E]) Target` adapting a running `task.Task` into a `Target` (`Ok` -> `NormalExit`, `Err`/defect -> abnormal `ExitReason`, cancelled -> `Stopped`, `stop` -> `t.Stop()`), `std/actor/supervise.ergo` exports `TemporaryTask[T own, E, R](name string, start own func() task.Task[T, E] needs R | time.Scheduler) ChildSpec[R]`, and `law SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor` passes and kills `actor-task-target-stop-ignored`.

Class: Owed hand-back (ATLAS-HOST-RESTARTS-BY-ITS-LOG q1, Part B #4a): std/actor Target admits a task.Task without an actor wrapper

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^func FromTask\[' -- std/actor/beam.ergo || { echo 'missing func FromTask in std/actor/beam.ergo'; exit 1; }; } && { git grep -q -E '^[[:space:]]*(law|test) SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor[ ([{]' -- std/actor/supervise.ergo || { echo 'missing SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor in std/actor/supervise.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214e-actortask.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -k "(^|[.])(SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor)$" ./actor' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor([[:space:]]|$)' "$d/log" || { cat "$d/log" | cut -c1-220; echo 'not ok in std/actor: SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing func FromTask in std/actor/beam.ergo". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `git grep FromTask std/actor/` and `git grep TemporaryTask std/actor/` find nothing; `std/actor/beam.ergo:183-225` constructs `peer` only for `Actor`, `Agent`, `Address`, and `DynamicSupervisor`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/actor/beam.ergo:180-320` (how `makeActorPeer` implements `ended`, `abnormal`, `waitExit`, `onEnd`, `onFeed`, `stop`), `std/actor/supervise.ergo:15-90,510-635`, and `std/task/task.ergo` (read only). 2. Implement `taskTarget` + `FromTask[T own, E](t task.Task[T, E]) Target` in `std/actor/beam.ergo` (using a watcher/callback registration or `task` outcome latch so `onEnd`/`onFeed`/`waitExit`/`stop` obey `Link` and `DynamicSupervisor` contracts without polling or fixed waits). 3. Add `TemporaryTask` (and `PermanentTask` / `TransientTask` if symmetric) in `std/actor/supervise.ergo`. 4. Add `law SupervisedTemporaryTaskDropsOnExitAndStopsWithSupervisor(crash bool)` in `std/actor/supervise.ergo` proving a `TemporaryTask` child under `DynamicSupervisor` is not auto-restarted on normal or failed exit, is removed from live children upon exit, and is stopped when the supervisor stops, plus mutant `actor-task-target-stop-ignored` in `std/actor/testdata/mutants.json`. 5. Run `ergo fmt` and every accept line.

## Read first
std/actor/beam.ergo:180-320; std/actor/supervise.ergo:15-90,510-635; std/task/task.ergo:1-170.; AGENTS.md "Tests".

## Ask
Decide alone. Ask the root before writing outside writable_paths.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: std/actor/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
std/actor/beam.ergo, std/actor/supervise.ergo, std/actor/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo lint ./actor && ../bin/ergo fmt --check ./actor'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -j 2 ./actor'`
3. `go test -count=1 -short -run '^TestStdOperationTypesHaveLaws$' ./internal/stage0/stdlib`
4. `go run ./scripts/mutants -check-apply std/actor`
5. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^actor-task-target-' std/actor > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^actor-task-target- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
6. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214E brief (owner, 2026-12-14T16:55Z: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
