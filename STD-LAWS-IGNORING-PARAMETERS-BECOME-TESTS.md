Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-LAWS-IGNORING-PARAMETERS-BECOME-TESTS (branch ember/std-laws-ignoring-parameters-become-tests, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
All 10 parameterized laws in `std/` that ignore their parameter (`std/actor/actor.ergo:878 SuperviseWithWindowAndBackoff`, `:956 SuperviseDurableWithRecoversAndBacksOff`, `:1025 SaveParkedAdmitsNoSignal`; `std/supervise/supervise.ergo:389 AllForOneStopsReverseStartsForward`, `:438 RestForOneLeavesEarlierRunning`, `:518 IntensityWindowSlidesAndGivesUp`, `:568 BackoffWaitsBetweenRestarts`, `:593 StaleExitIgnoredAfterGroupRestart`, `:774 SetSupervisedFollowsDecide`; `std/ui/session.ergo:54 SessionCrashFollowsTheEnd`) become `test Name ...` declarations, and `std/ergo.laws` plus `std` / `internal/stage0/stdlib` mutant ledgers match.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q '^law SuperviseWithWindowAndBackoff(' -- std/actor/actor.ergo || { echo 'SuperviseWithWindowAndBackoff still a law'; exit 1; }; } && { ! git grep -q '^law AllForOneStopsReverseStartsForward(' -- std/supervise/supervise.ergo || { echo 'AllForOneStopsReverseStartsForward still a law'; exit 1; }; } && { ! git grep -q '^law SessionCrashFollowsTheEnd(' -- std/ui/session.ergo || { echo 'SessionCrashFollowsTheEnd still a law'; exit 1; }; } && d=$(mktemp -d /tmp/std-r19.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh ./actor ./supervise ./ui' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*SuperviseWithWindowAndBackoff([[:space:]]|$)/{a=1} /^ok (law |test )?([A-Za-z0-9_]+[.])*AllForOneStopsReverseStartsForward([[:space:]]|$)/{b=1} /^ok (law |test )?([A-Za-z0-9_]+[.])*SessionCrashFollowsTheEnd([[:space:]]|$)/{c=1} /^FAIL/{f=1} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: MEASURED in /workspaces/.work/ergo/plan-h (bd51a4b560): `git grep -n '^law \(SuperviseWithWindowAndBackoff\|AllForOneStopsReverseStartsForward\|SessionCrashFollowsTheEnd\)(' -- std/` matches `std/actor/actor.ergo:878`, `std/supervise/supervise.ergo:389`, and `std/ui/session.ergo:54` (10 laws total across those 3 files; note `std/color/color.ergo:147 MixEnds` reads `..a` and `..b` and is NOT one of them).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the 10 declarations at `std/actor/actor.ergo:878,956,1025`, `std/supervise/supervise.ergo:389,438,518,568,593,774`, and `std/ui/session.ergo:54` (do NOT touch `std/color/color.ergo:147 MixEnds`, which uses `..a` and `..b`). 2. Convert all 10 from `law Name(k int) [under ctx] { let _ = k ... }` to `test Name [under ctx] { ... }`, turning boolean returns/tails into `assert ...`. 3. Update `std/ergo.laws` (`ergo verify laws` / update any law-to-test entries if listed there) and rewrite `:law:<Name>` -> `:<Name>` across `std/{actor,supervise,ui}/testdata/mutants.json` and `internal/stage0/stdlib/testdata/mutants.json` (plus re-anchoring any row whose `from` touched those lines). 4. Run `ergo fmt` on all three `.ergo` files and verify `ergo test --fresh`, `ergo verify laws`, and `mutants -check-apply`.

## Read first
std/actor/actor.ergo:875-1045, std/supervise/supervise.ergo:385-620, std/supervise/supervise.ergo:770-805, std/ui/session.ergo:50-85, std/ergo.laws

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
std/actor/actor.ergo, std/actor/testdata/mutants.json, std/supervise/supervise.ergo, std/supervise/testdata/mutants.json, std/ui/session.ergo, std/ui/testdata/mutants.json, std/ergo.laws, internal/stage0/stdlib/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./actor && ../bin/ergo lint ./supervise && ../bin/ergo lint ./ui'`
2. `sh -c 'cd std && ../bin/ergo fmt --check ./actor ./supervise ./ui'`
3. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./actor ./supervise ./ui'`
4. `sh -c 'cd std && ../bin/ergo verify laws'`
5. `go run ./scripts/mutants -check-apply std/actor std/supervise std/ui internal/stage0/stdlib`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): All 10 `std` laws become `test` declarations; `cd std && ../bin/ergo verify laws` exits 0; all touched `std` and `internal/stage0/stdlib` ledgers pass `-check-apply`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
