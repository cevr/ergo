Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# SELFHOST-TASK-LIST-READS-THE-TASK-TREE-P2 (branch ember/selfhost-task-list-reads-the-task-tree-p2, base 6f464778cdaefbb405fe3eb067b8f09500b2509b = origin wf10-keep/trial at 16:55Z 12-15 (an ancestor of the branch tip; git fetch origin wf10-keep/trial))

## Why
After -P1, `compiler/task` provides `GraphOf`, `ListingDigest`, and `Affected`, and `compiler/driver/workfile.ergo:14-45` already parses `ergo.work`'s `GenDecl` and `TaskDecl`. After this part: `compiler/cmd/ergo/task_cmd.ergo` (new) exports `RunTask(args []string, workDir string, environ []string, tooling Tooling) int needs fs.Files | exec.Runner | io.Stdout | io.Stderr` matching `cmd/ergo/task.go:83-219,350-426` and `cmd/ergo/taskaffected.go:25-109` for `ergo task --list [--affected BASE [--why]] [--json] [DIR]` (text and `--json` output, usage/exit-2 validation, Git base reading via `exec.Runner`, and keeping the `pending backend cutover` stub line for `ergo task TASK` and `ergo task gen` until their units), held by `law TaskListNamesEachTaskOnce(n uint8, changed uint8)` calling `RunTask` directly (`dispatch.ergo` is wired in `SELFHOST-DEV-WATCHES-AND-RERUNS-P2`).

Class: M1 self-hosted CLI, compiler/cmd/ergo (2 of 2; dispatch.ergo wired in SELFHOST-DEV-WATCHES-AND-RERUNS-P2): RunTask implements `ergo task --list [--affected BASE [--why]] [--json] [DIR]`

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) TaskListNamesEachTaskOnce([^A-Za-z0-9_]|$)" -- compiler/cmd/ergo || { echo "missing law or test TaskListNamesEachTaskOnce in compiler/cmd/ergo"; exit 1; }; } && d=$(mktemp -d /tmp/w1214f-taskp2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(TaskListNamesEachTaskOnce)$" ./cmd/ergo' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*TaskListNamesEachTaskOnce([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/cmd/ergo: TaskListNamesEachTaskOnce"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: git ls-tree compiler/cmd/ergo has no task_cmd.ergo; git grep 'TaskListNamesEachTaskOnce' -- compiler/cmd/ergo finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read cmd/ergo/task.go:83-219, 345-426, cmd/ergo/taskaffected.go:1-110, compiler/driver/workfile.ergo:1-90, and compiler/cmd/ergo/graph_cmd.ergo (how a sibling command reads a workspace in `compiler/cmd/ergo`). 2. Create `compiler/cmd/ergo/task_cmd.ergo` exporting `RunTask(args []string, workDir string, environ []string, tooling Tooling) int needs fs.Files | exec.Runner | io.Stdout | io.Stderr`: validate flags (`--list`, `--affected`, `--why`, `--json`, `--check`, `--fresh`, `--jobs`) with stage 0's usage/exit-2 lines (`cmd/ergo/task.go:104-129`); when `!*list`, keep the `pending backend cutover` stub refusal (exit 2) for `task TASK` and `task gen`; when `*list`, parse `ergo.work` with `driver.ParseWorkFile`, build generator nodes + task plans, and for `--affected BASE` query Git via `exec.Runner` (`rev-parse --show-toplevel`, `diff --name-only --no-renames -z`, `ls-files --others --exclude-standard -z`, `ls-tree -r -z --name-only --full-tree`) and print `task.Affected` (text, `--why`, and `--json`), else print `printTaskGraph` (`gen ...`, `cycle: ...`, `order: ...`, `task ...:` and indented steps, or `--json`). 3. Add `law TaskListNamesEachTaskOnce(n uint8, changed uint8)` over `fstest.Memory` and a scripted `exec.Runner`, plus mutant `cmd-ergo-task-list-affected-lists-all` in `compiler/cmd/ergo/testdata/mutants.json`. Do NOT edit `dispatch.ergo` here. Run `ergo fmt`.

## Read first
cmd/ergo/task.go:83-219, 345-426; cmd/ergo/taskaffected.go:1-110; compiler/driver/workfile.ergo:1-90; compiler/task/tree.ergo and compiler/task/affected.ergo (after -P1).

## Ask
Decide alone: unexported helper names in task_cmd.ergo. Do not edit compiler/cmd/ergo/dispatch.ergo (owned by SELFHOST-DEV-WATCHES-AND-RERUNS-P2).

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/cmd/ergo/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (a rule of today: two files of std/exec each declared Read and 64 bare calls became S108). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/cmd/ergo/task_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/w1214f-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cmd-ergo-task-list-affected-' compiler/cmd/ergo > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^cmd-ergo-task-list-affected- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
