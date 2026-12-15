Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-EXEC-DETACHED-RUN-HAS-C-ROWS (branch ember/std-exec-detached-run-has-c-rows, base 47f19a6ecba7dcfbff2eaa818f5191103ff6dc3d = origin main 544, landed 2026-12-15T01:05Z)

## Why
`std/exec/exec.ergo:254` (`Running.Detach`) and `std/exec/pty.ergo:100-130` (`DetachedRun.{Info,BufferedStdout,BufferedStderr,TakeStdin,TakeStdout,TakeStderr,IntoDetached,Close}`) wrap `runtime/v1/exec/exec_pty.go:625-805`. After this unit: `compiler/nativert/ergo_exec_detach.c` (new, disjoint from `ergo_exec.c`) defines freestanding C `ErgoDetachedRun` (`ergo_exec_detached_new`, `ergo_exec_detached_info`, `ergo_exec_detached_buffered_stdout`, `ergo_exec_detached_buffered_stderr`, one-shot `ergo_exec_detached_take_stdin`/`take_stdout`/`take_stderr`, `ergo_exec_detached_into_detached`, `ergo_exec_detached_close`): `Take*` hands each live fd out at most once (`-1` on repeat or after `IntoDetached`/`Close`), and `Close`/`IntoDetached` closes only untaken fds while leaving taken fds open and never signaling `pid`, verified freestanding by `compiler/nativert/ergo_exec_detach_test.c` and `compiler/nativert/exec_detach_test.ergo` (`test ExecDetachedRunFreestandingHandoffLeavesChildAlive`) and killing mutant `nativert-exec-detach-close-closes-taken-stdout`.

Class: R3 std rows, compiler/nativert: std/exec Running.Detach (std/exec/exec.ergo:254) and DetachedRun (std/exec/pty.ergo:100) lack freestanding C rows

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) ExecDetachedRunFreestandingHandoffLeavesChildAlive([^A-Za-z0-9_]|$)" -- compiler/nativert || { echo "missing law or test ExecDetachedRunFreestandingHandoffLeavesChildAlive in compiler/nativert"; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx-c.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(ExecDetachedRunFreestandingHandoffLeavesChildAlive)$" ./nativert' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*ExecDetachedRunFreestandingHandoffLeavesChildAlive([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/nativert: ExecDetachedRunFreestandingHandoffLeavesChildAlive"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at the trial tip 84c07273c1 (what main 544 landed, before its regenerate commit) up to its first build step: exit 1, last line "missing law or test ExecDetachedRunFreestandingHandoffLeavesChildAlive in compiler/nativert". The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: compiler/nativert has no ergo_exec_detach.c or exec_detach_test.ergo; git grep 'ergo_exec_detached_new' compiler/nativert finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/exec/pty.ergo:100-130`, `runtime/v1/exec/exec_pty.go:625-805`, `compiler/nativert/ergo_exec.c:32-95`, and `compiler/nativert/prebuilt_test.ergo:1-75`. 2. Create `compiler/nativert/ergo_exec_detach.c` with local prototypes at the top, allocating `ErgoDetachedRun` via `ergo_alloc` / `ergo_host_block` and synchronization via atomic `__atomic_exchange_n` on the three fd slots (`stdin_fd`, `stdout_fd`, `stderr_fd`) so `take_stdin`/`take_stdout`/`take_stderr` return the live fd once and `-1` thereafter, while `into_detached` and `close` atomically exchange any remaining `>= 0` fd to `-1` and `SYS_close` only those untaken fds without sending any signal to `pid`. 3. Create `compiler/nativert/ergo_exec_detach_test.c` and `compiler/nativert/exec_detach_test.ergo` (`test ExecDetachedRunFreestandingHandoffLeavesChildAlive`) verifying buffered stdout/stderr preservation, one-shot `take_stdout` (`>= 0` first call, `-1` second call), untaken `stderr_fd` closed by `ergo_exec_detached_close` (`EBADF` on subsequent `F_GETFD`), and taken `stdout_fd` still readable after `ergo_exec_detached_close`; add mutant `nativert-exec-detach-close-closes-taken-stdout` in `compiler/nativert/testdata/mutants.json`. Run `ergo fmt`.

## Read first
std/exec/pty.ergo:100-130; runtime/v1/exec/exec_pty.go:625-805; compiler/nativert/ergo_exec.c:32-95; compiler/nativert/prebuilt_test.ergo:1-75.

## Ask
Decide alone: internal struct fields of ErgoDetachedRun in ergo_exec_detach.c. Do not edit ergo_exec.c, ergo_rt.h, nativert.ergo, Makefile, or prebuilt_linux_*.ergo.

## From the root
Known reds at this base (main 544), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three red lines of the table of main 543, read 01:19Z 12-15; the table of 544 is running). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nativert/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX at 3d0647f4ae and screened at 84c07273c1: if a file or line the brief names is not as it says at your base, say which and go by the file. HOST: linux-only: pipe2/fcntl/close syscalls and freestanding Linux ELF64 driver under /usr/bin/cc and /usr/bin/prlimit.

## Writable
compiler/nativert/ergo_exec_detach.c, compiler/nativert/ergo_exec_detach_test.c, compiler/nativert/exec_detach_test.ergo, compiler/nativert/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nativert && ../bin/ergo fmt --check ./nativert'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nativert'`
3. `go run ./scripts/mutants -check-apply compiler/nativert`
4. `m=$(mktemp /tmp/swarm-stdx-cmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^nativert-exec-detach-' compiler/nativert > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^nativert-exec-detach- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D/SWARM-STDX brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
