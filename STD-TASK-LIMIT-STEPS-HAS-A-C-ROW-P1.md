Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-TASK-LIMIT-STEPS-HAS-A-C-ROW-P1 (branch ember/std-task-limit-steps-has-a-c-row-p1, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/nb2/fromcheck/tasks.ergo lowers TaskExit so status 0/3/4 return the status int and only status 1 raises E. `std/task.OutcomeOf` and `ExitOf` (`std/task/task.ergo:96-134`) call `exitOf(t)` (`TaskExit`) expecting `0` (`Done`), `3` (`Stopped`), or `4` (`OverSteps`) as normal `int` returns and a typed failure `E` only when the task failed with `E` (`status == 1` in `compiler/nativert/ergo_task.c:265-275`). Today `compiler/nb2/fromcheck/tasks.ergo:120-129` returns `constInt(&fb, mir.TInt, 0)` on `st == 0` and jumps to `failOrDefect` for every `st != 0`, which corrupts `st == 4` (`OverSteps`) and `st == 3` (`Stopped`) into zeroed `E` failures or defects. Fix `TaskExit` lowering so `st == 1` jumps to `failed` (`failOrDefect`) and all other statuses (`0`, `3`, `4`) return `st` via `ORet`, proved by `law TaskExitPreservesOverStepsAndStoppedStatus` and mutant `fromcheck-task-exit-clobbers-oversteps`.

Class: R3 std rows, task, part 1 of 3: compiler/nb2/fromcheck/tasks.ergo TaskExit lowering preserves non-failure exit codes 3 (Stopped) and 4 (OverSteps)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) TaskExitPreservesOverStepsAndStoppedStatus([^A-Za-z0-9_]|\$)" -- compiler/nb2/fromcheck || { echo "missing law or test TaskExitPreservesOverStepsAndStoppedStatus in compiler/nb2/fromcheck"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(TaskExitPreservesOverStepsAndStoppedStatus)\$" ./nb2/fromcheck' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*TaskExitPreservesOverStepsAndStoppedStatus([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/nb2/fromcheck: TaskExitPreservesOverStepsAndStoppedStatus"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test TaskExitPreservesOverStepsAndStoppedStatus in compiler/nb2/fromcheck". The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/nb2/fromcheck/tasks.ergo:125-128 branches statusIs(&fb, st, 0, failed) and emits constInt(&fb, mir.TInt, 0) instead of returning st on non-1 status. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/fromcheck/tasks.ergo:120-135, std/task/task.ergo:96-135,163-168, and compiler/nativert/ergo_task.c:262-275.
2. In `compiler/nb2/fromcheck/tasks.ergo:124-129` (`target == taskV1+"TaskExit"`), branch to `failed` (`failOrDefect`) only when `st == 1` (e.g. compare `st` against `1`: if `st != 1`, emit `ORet` returning `st`; at `failed`, run `failOrDefect(pb, &fb, payloadOf(&fb, r, ef), "task exit")`).
3. Add drawn-input `law TaskExitPreservesOverStepsAndStoppedStatus(code int8)` in `compiler/nb2/fromcheck/tasks.ergo` checking the lowered `TaskExit` MIR function (or running it on `nb2/interp` with stubbed `ergo_task_exit` pairs `(0, zero)`, `(3, zero)`, `(4, zero)`, `(1, err)`) so statuses `0`, `3`, and `4` return `0`, `3`, and `4` while status `1` fails with `err`. Add mutant `fromcheck-task-exit-clobbers-oversteps` in `compiler/nb2/fromcheck/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/nb2/fromcheck/tasks.ergo:105-145; std/task/task.ergo:96-135,163-168; compiler/nativert/ergo_task.c:262-275.; AGENTS.md "Tests".

## Ask
Decide alone.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/fromcheck/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/fromcheck/tasks.ergo, compiler/nb2/fromcheck/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/fromcheck`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-task-exit-clobbers-oversteps$' compiler/nb2/fromcheck > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^fromcheck-task-exit-clobbers-oversteps$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
