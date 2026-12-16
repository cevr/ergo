Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# SELFHOST-DEV-WATCHES-AND-RERUNS-P2 (branch ember/selfhost-dev-watches-and-reruns-p2, base 473b5373179ee454d391d348b44fdd7e3ff809ec = origin wf10-keep/trial at 01:45Z 12-16)

## Why
`compiler/cmd/ergo/dispatch.ergo:335-399` currently routes `fmt` through `code`, while `task` and `dev` fall through `LookupCommand` (:400) to `runStubHook` (:416) and print `pending backend cutover`. After `SELFHOST-TASK-LIST-READS-THE-TASK-TREE-P2` and `SELFHOST-DEV-WATCHES-AND-RERUNS-P1`, `RunTask` and `RunDev` exist; after this part, `DispatchExec` adds `if first == "task"` and `if first == "dev"` routes, `DispatchRoutesFmtCheckHelpAndStubs` (`dispatch.ergo:547`) verifies `Dispatch` reaches `RunTask` (`task --list --json`) and `RunDev` (`dev --idle 0s` usage refusal, not `pending backend cutover`), and mutants `cmd-ergo-task-list-still-a-stub` and `cmd-ergo-dev-still-a-stub` die.

Class: M1 self-hosted CLI: DispatchExec routes `task` and `dev` to RunTask and RunDev (the single unit writing dispatch.ergo)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ for c in task dev; do grep -q -F "if first == \"$c\"" compiler/cmd/ergo/dispatch.ergo || { echo "DispatchExec has no route for $c: it falls to runStubHook"; exit 1; }; done; } && d=$(mktemp -d /tmp/w1214f-disp.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(DispatchRoutesFmtCheckHelpAndStubs|TaskListNamesEachTaskOnce|DevAnswersMatchingCheckAndIdlesAfterInactivity)$" ./cmd/ergo' > "$d/log" 2>&1; rc=0; for n in DispatchRoutesFmtCheckHelpAndStubs TaskListNamesEachTaskOnce DevAnswersMatchingCheckAndIdlesAfterInactivity; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$n([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/cmd/ergo: $n"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: compiler/cmd/ergo/dispatch.ergo:335-399 has no `if first == "task"` or `if first == "dev"` branch. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/cmd/ergo/dispatch.ergo:385-423 and :680-725 (`DispatchRoutesFmtCheckHelpAndStubs`), plus `RunTask` in `task_cmd.ergo` and `RunDev` in `dev_cmd.ergo`. 2. At `dispatch.ergo:399` (right after `if first == "code"`), add `if first == "task" { return RunTask(args[1:args.Len()], workDir, environ, tooling) }` and `if first == "dev" { return RunDev(args[1:args.Len()], workDir, environ, tooling) }` (adjusting capability needs on `DispatchExec`/`Dispatch` only if `RunDev` needs `net`/`signal`/`time`, or providing defaults in `Dispatch`). 3. Extend `DispatchRoutesFmtCheckHelpAndStubs` (:719) with one `Dispatch([]string{"task"...})` and one `Dispatch([]string{"dev", "--idle", "0s"...})` assertion proving neither hits `pending backend cutover`, and add mutants `cmd-ergo-task-list-still-a-stub` and `cmd-ergo-dev-still-a-stub` in `compiler/cmd/ergo/testdata/mutants.json`, killed by `compiler/cmd/ergo:DispatchRoutesFmtCheckHelpAndStubs`. Run `ergo fmt`.

## Read first
compiler/cmd/ergo/dispatch.ergo:306-425, 680-730; compiler/cmd/ergo/task_cmd.ergo (after TASK-LIST-P2); compiler/cmd/ergo/dev_cmd.ergo (after DEV-P1).

## Ask
Decide alone: exact test assertions in DispatchRoutesFmtCheckHelpAndStubs. Do not edit task_cmd.ergo or dev_cmd.ergo.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/cmd/ergo/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. compiler/cmd/ergo/dispatch.ergo is an open file: several hel units add a route to it tonight. Keep your hunk to the two routes (task, dev); a conflict there at the intake is the root's merge, not yours. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/cmd/ergo/dispatch.ergo, compiler/cmd/ergo/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/w1214f-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cmd-ergo-(task-list|dev)-still-a-stub$' compiler/cmd/ergo > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^cmd-ergo-(task-list|dev)-still-a-stub$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts); row written by W1214F/units-roadmap.json

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
