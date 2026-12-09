Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LC-STD-TIMEOUT-MACHINES-SCOPE-NATIVE (branch ember/lc-std-timeout-machines-scope-native, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
`std/timeout` (`After`, `PopWithin`, `Deadline`), `std/machines` (`MachineFiringOn`), and `std/scope` (`OnExit` host shims) lower and execute on the direct native backend (`compiler/nb2` + `std/native.externs` + `compiler/nativert`) with zero missing-extern refusals and zero `LinkedRC` leaks, proved by law `TimeoutMachinesScopeLowerAndAgreeNatively`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'TimeoutMachinesScopeLowerAndAgreeNatively' -- compiler/nb2/ >/dev/null || { echo 'missing TimeoutMachinesScopeLowerAndAgreeNatively in compiler/nb2/'; exit 1; }; } && d=$(mktemp -d /tmp/eb-tms.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])TimeoutMachinesScopeLowerAndAgreeNatively\$" ./nb2' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?TimeoutMachinesScopeLowerAndAgreeNatively([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: RAN `git grep -nE 'runtime/v1\.(After|Deadline|MachineFiringOn)' -- std/native.externs` at 838e044cd658a111277519302921092f33144d8d: exit 1 (0 rows in `std/native.externs` for `std/timeout`, `std/machines`, or `std/scope`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `docs/specs/native-backend/std-externs.md`, `std/timeout/timeout.ergo`, `std/machines/machines.ergo`, `std/scope/scope.ergo`, `std/native.externs`, `compiler/nativert/scope.c`, and `compiler/nativert/ergo_timeline.c`. 2. Following `std-externs.md`, add `std/native.externs` rows and `compiler/nativert` / `compiler/nb2/fromcheck` handle/extern bindings for `std/timeout` (`Deadline`, `After`, `PopWithin`), `std/machines` (`MachineFiringOn`), and `std/scope` (`scope.c` LIFO exit stack); if any `compiler/nativert/*.c` file changes, run `go run ./scripts/nativert-prebuilt` so `prebuilt_linux_amd64.ergo` stays current! 3. Add law/property `TimeoutMachinesScopeLowerAndAgreeNatively` in `compiler/nb2/nb2_test.ergo` compiling and running native programs exercising `timeout.After` (both completing and expiring under `time.NewManual`), machine transition steps, and `scope.OnExit` LIFO cleanup under `LinkedRC` with 0 leaks. 4. Format with `bin/ergo fmt`, regenerate `stdsnap` if `std/*.ergo` changed, add `nb2-tms-native-*` rows to `compiler/nb2/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
docs/specs/native-backend/std-externs.md:1-140; std/timeout/timeout.ergo:1-160; std/machines/machines.ergo:1-120; std/scope/scope.ergo:1-120; compiler/nativert/scope.c:1-140; compiler/nativert/ergo_timeline.c:1-140.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. NATIVE MAIN LINE. Stage 0's Go behaviour of std/timeout, std/machines and std/scope does not change (the Go route is the oracle): a native body that cannot agree with it is a refusal with its reason and a line in Left, never a different answer. Tasks run inline on the native route until the self-build milestone: "would park" is a refusal there, not a wait. Another accepted head (not on main yet) edits compiler/nb2/fromcheck/expr.ergo (localType): keep your fromcheck edit as small as the fix allows and name the functions you touched. std is a bump: regenerate the std snapshot as the brief's method says and commit it with the change. The gap line on the Mac is `dash compiler/nb2/nb2gap.sh`; the agreement run (nb2agree) is the root's, on Linux: do not wait for it.

## Writable
std/timeout, std/machines, std/scope, std/native.externs, std/ergo.laws, internal/stage0front/stdsnap/std.snap, internal/stage0front/stdsnap_gen.go, compiler/nativert, compiler/nb2/fromcheck, compiler/nb2/nb2_test.ergo, compiler/nb2/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2 && ../bin/ergo lint ./nativert && ../bin/ergo fmt --check ./nb2 ./nativert'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2 ./nativert'`
3. `go run ./scripts/mutants -check-apply compiler/nb2`
4. `m=$(mktemp /tmp/eb-tmsm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nb2-tms-native-' compiler/nb2 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves docs/decisions.md line 49 (direct native backend lowers std/timeout, std/machines, and std/scope for examples/tui and examples/lookup).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
