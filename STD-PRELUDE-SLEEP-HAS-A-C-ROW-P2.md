Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-PRELUDE-SLEEP-HAS-A-C-ROW-P2 (branch ember/std-prelude-sleep-has-a-c-row-p2, base 85ac003ed5747b4a4660c208db6563ebdb6ea482 = origin main 540, landed 2026-12-14T19:05Z)

## Why
compiler/nb2/testdata/hostsleep.ergo and agree-programs.txt exercise LiveScheduler.Sleep (0, negative, 1ms, and stopped 1h). Because `LiveScheduler` requires `Ambient`, no `law` can construct one (`std/native.laws:334-336` uses `agree:hostalarms` for `HostAlarms`). After this part: `compiler/nb2/testdata/hostsleep.ergo` (new) exercises `time.Scheduler.Sleep` on the host `LiveScheduler` with `0s`, `-1ms`, `1ms`, and a spawned `task.Go` parked in a `1h` sleep whose starter awaits a ready latch and calls `Stop()` (no fixed time wait), printing deterministic output on the Go route (`bin/ergo run`), and `compiler/nb2/testdata/agree-programs.txt` registers `hostsleep=compiler/nb2/testdata/hostsleep.ergo` so `std/native.laws` (`NB2-DERIVED-SCRIPT-P5`) can bind `agree:hostsleep`.

Class: R3 std rows, prelude Sleep (2 of 2): agreement corpus program compiler/nb2/testdata/hostsleep.ergo

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f compiler/nb2/testdata/hostsleep.ergo ] && git grep -q -E '^hostsleep=compiler/nb2/testdata/hostsleep[.]ergo$' -- compiler/nb2/testdata/agree-programs.txt || { echo 'missing hostsleep.ergo or hostsleep= row in agree-programs.txt'; exit 1; }; } && d=$(mktemp -d /tmp/w1214f-sleep2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && ./bin/ergo run compiler/nb2/testdata/hostsleep.ergo' > "$d/out" 2>&1; rc=$?; [ $rc -eq 0 ] && [ -s "$d/out" ] || { cut -c1-200 "$d/out"; echo 'hostsleep.ergo did not run cleanly on bin/ergo'; rc=1; }; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 540 (85ac003ed5) up to its first build step: exit 1, last line "missing hostsleep.ergo or hostsleep= row in agree-programs.txt". The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: compiler/nb2/testdata/hostsleep.ergo does not exist; git grep '^hostsleep=' -- compiler/nb2/testdata/agree-programs.txt finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/testdata/hostalarms.ergo and compiler/nb2/testdata/agree-programs.txt:1-40,280-310. 2. Write `compiler/nb2/testdata/hostsleep.ergo` calling `time.Scheduler.Sleep(0s)`, `time.Scheduler.Sleep(-1ms)`, `time.Scheduler.Sleep(1ms)` between `io.Stdout.Println` lines, then spawning a `task.Go` task that opens a `queue.Queue` / `sync.Latch` ready signal and calls `time.Scheduler.Sleep(1h)` with `scope.OnExit` recording cleanup, while the parent waits on the ready signal, calls `t.Stop()`, joins `task.ExitOf(t)`, and prints the stopped confirmation (note: ensure the `LiveScheduler.Sleep` call path reaches `runtime/rt.Sleep` so `TestNativeExternRowsResolve`'s `agreeReaches` recognizes `agree:hostsleep`!). 3. Add `hostsleep=compiler/nb2/testdata/hostsleep.ergo` to `compiler/nb2/testdata/agree-programs.txt`. Run `ergo fmt`.

## Read first
compiler/nb2/testdata/hostalarms.ergo; compiler/nb2/testdata/agree-programs.txt; std/prelude.ergo:86-108; std/native_externs_test.go:195-210 (`agreeReaches`).; AGENTS.md "Tests".

## Ask
Decide alone: printed step labels in hostsleep.ergo. Do not edit std/native.externs or std/native.laws here (NB2-DERIVED-SCRIPT-P5 binds the row).

## From the root
Known reds at this base (main 540), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix is accepted on the Linux host and lands with 541); (3) TestSelfHostedTestAgreesWithErgo of internal/selfhostcheck (the self-hosted test command omits the --skip-law line; its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exited 0 at main 539 (the Mac root's run of 18:1xZ); not rerun at 540. "ergo lint A B" exits 2 for two paths: lint one path at a time. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 540: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/testdata/hostsleep.ergo, compiler/nb2/testdata/agree-programs.txt. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && ./bin/ergo fmt --check compiler/nb2/testdata/hostsleep.ergo'`
2. `go run ./scripts/residue`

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
