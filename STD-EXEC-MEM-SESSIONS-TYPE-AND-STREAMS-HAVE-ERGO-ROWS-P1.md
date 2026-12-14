Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-EXEC-MEM-SESSIONS-TYPE-AND-STREAMS-HAVE-ERGO-ROWS-P1 (branch ember/std-exec-mem-sessions-type-and-streams-have-ergo-rows-p1, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
std/exec gets memnative.ergo's pure-Ergo virtual terminal and pipe store with law MemTerminalsAndPipesAgreeWithGo. `/tmp/opencode/gap538/gap.log` refuses 25 functions on `type: an extern go type (a host value): exec.memSessions = github.com/cevr/ergo/runtime/v1/exec.MemSessions` (`std/exec/pty.ergo:643-664`, Go store at `runtime/v1/exec/exec_pty_mem.go:14-420`). While `STD-EXEC-PTY-OPEN-AND-REATTACH-HAVE-NATIVE-ROWS-P1` builds the live C descriptor rows in parallel, this part builds the pure-Ergo in-memory virtual FD, PTY, and pipe store (`memBody` behind `sync.Ref`) in `std/exec/memnative.ergo` (new) and proves `law MemTerminalsAndPipesAgreeWithGo(ops []uint8)` step-by-step against Go's `NewMemorySessions`, killing mutant `exec-mem-sessions-reattach-accepts-closed-fd` in `std/exec/testdata/mutants.json`. (`std/native.externs` binding waits on `-P2` once `ptyBody`/`pipeBody` gain their virtual arms.)

Class: R1/R3 gap538 refusal (25 functions on exec.MemSessions): pure-Ergo virtual terminal and pipe store in std/exec/memnative.ergo

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^[[:space:]]*(law|test) MemTerminalsAndPipesAgreeWithGo[ ([{]' -- std/exec/memnative.ergo || { echo 'missing law or test MemTerminalsAndPipesAgreeWithGo in std/exec/memnative.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214e-memexec.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -k "(^|[.])(MemTerminalsAndPipesAgreeWithGo)$" ./exec' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*MemTerminalsAndPipesAgreeWithGo([[:space:]]|$)' "$d/log" || { echo 'not ok in std/exec: MemTerminalsAndPipesAgreeWithGo'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test MemTerminalsAndPipesAgreeWithGo in std/exec/memnative.ergo". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `git ls-tree std/exec/` has no `memnative.ergo`; `std/exec/pty.ergo:643-664` declares `extern go ... MemSessions`; `/tmp/opencode/gap538/gap.log` lists 25 functions refused on `exec.MemSessions`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `runtime/v1/exec/exec_pty_mem.go:1-420` and `std/exec/pty.ergo:40-100,641-760`. 2. Create `std/exec/memnative.ergo` defining the pure-Ergo `memBody` store behind `sync.Ref` (FD table `nextFD` / `fds`, virtual PTY state with `Winsize`, byte buffer, echo/EOF/refcount, and virtual pipe read/write ends with open, resize, read, write, close, open-pipe, and reattach-by-fd operations). If `memBody` is an operation/record type, keep it unexported (or law-covered) so `TestStdOperationTypesHaveLaws` stays green. 3. Add `law MemTerminalsAndPipesAgreeWithGo(ops []uint8)` running each drawn operation sequence (`openPTY`, `resize`, `write`, `read`, `close`, `openPipe`, `reattachPTY`, `reattachPipe`) against `memBody` and Go's `NewMemorySessions([]string{})`, asserting identical results and failure kinds at every step. 4. Add mutant `exec-mem-sessions-reattach-accepts-closed-fd` in `std/exec/testdata/mutants.json` killed by `std/exec:law:MemTerminalsAndPipesAgreeWithGo`. 5. Run `ergo fmt` and every accept line.

## Read first
std/exec/pty.ergo:40-100,641-760; runtime/v1/exec/exec_pty_mem.go:1-420.; AGENTS.md "Tests".

## Ask
Decide alone. Do not edit std/native.externs or std/exec/pty.ergo in -P1.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: std/exec/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
std/exec/memnative.ergo, std/exec/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo lint ./exec && ../bin/ergo fmt --check ./exec'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -j 2 ./exec'`
3. `go run ./scripts/mutants -check-apply std/exec`
4. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^exec-mem-sessions-' std/exec > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^exec-mem-sessions- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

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
