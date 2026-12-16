Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-OS-HOST-GETFSSTAT-HAS-A-DARWIN-C-ROW (branch ember/std-os-host-getfsstat-has-a-darwin-c-row, base 8f98ffff61d30738dcb9831c9f7f81d0c6f377f3 = the trial tip (origin wf10-keep/trial): main 562 and the heads accepted since)

## Why
Darwin has no /proc: std/os/host's `readDarwinMounts` (live.ergo:213) calls `hostfs.Getfsstat` (runtime/v1/hostfs/getfsstat_darwin.go:15). The Linux row of STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS answers ENOSYS as Linux's Go body does; on Darwin the body must call getfsstat. After the unit each extern named has a row in std/native.externs and a law line in std/native.laws, the one-package gap of std/os/host no longer prints the refusal for Getfsstat, and the law `os/host.DarwinMountsAgreeWithGo` holds the native body equal to the Go binding. The Go extern is not deleted: its blocking caller is stage 0, which lowers std through runtime/v1 until planner K's cut-over.

Class: R3 std rows, os/host (MAC): hostfs.Getfsstat has no native body on Darwin, where it is the only source of the mount list

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && { git grep -q -E '^[[:space:]]*(law|test) DarwinMountsAgreeWithGo[ ({]' -- std/os/host || { echo 'missing DarwinMountsAgreeWithGo in std/os/host'; exit 1; }; } && t=$(mktemp /tmp/j-done.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh -k "(^|[.])DarwinMountsAgreeWithGo\$" ./os/host' > "$t" 2>&1; grep -E '^(ok|FAIL|PASS|ergo test)' "$t" | cut -c1-200; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*DarwinMountsAgreeWithGo([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: RAN at bd51a4b560: `nb2 gap -v -std std std` over the whole of std (nb2 is compiler/nb2/cmd/nb2 built by bin/ergo; log /tmp/opencode/planj/log/gap-std.log, totals `loaded: packages 227 functions 14854 lowered 13826 refused 1028`) prints `std/os/host.readDarwinMounts ; extern: no native.externs row for runtime/v1/hostfs.Getfsstat`. READ std/os/host/live.ergo:214 (the extern), runtime/v1/hostfs/getfsstat_darwin.go:15 (Go's body); `git grep -n -F 'Getfsstat' -- std/native.externs` prints no line. Red after STD-OS-HOST-PAGESIZE-GETWD-STATFS-HAVE-NATIVE-ROWS (the Linux row and the file) and ERGO-BUILD-ON-A-MAC-RUNS-HELLO. This unit is MAC: its Done runs on an Apple Silicon Mac (on Linux it stops at its Darwin guard, which is not evidence of the cause; the cause is the READ above). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read the Go body of each extern (read only) and write, in the request, what it does case by case. 2. Add `ergo_os_getfsstat` to ergo_os.c under `__APPLE__` (libSystem's getfsstat with MNT_NOWAIT, the entries packed as mount point, device, type and the three byte counts); on Linux the function is absent and getfsstatBody keeps answering ENOSYS (a row's body may branch on os.Platform: read how an existing body does). NEAREST EXISTING: ergo_os_statfs of the Linux unit. 3. Rows: a c row for ergo_os_getfsstat used by getfsstatBody on Darwin. The row shapes are at std/native.externs:1-15; `TestNativeExternRowsResolve` (std/native_externs_test.go:23) holds each row to a declared extern, an existing function and an existing law. 4. Law `DarwinMountsAgreeWithGo(pick uint8)` beside getfsstatBody: on Darwin the mount points and types equal the Go binding's list and `/` is among them; on Linux the law holds trivially by ENOSYS on both (say so in its comment). Mutant `os-host-host-getfsstat-mount-point-and-device-swapped`, killer `std/os/host:DarwinMountsAgreeWithGo`. 5. `ergo fmt`; regenerate the prebuilt table with `go run ./scripts/nativert-prebuilt` (this needs cc on the developer's host; a user's build does not).

## Read first
std/os/host/live.ergo:214; runtime/v1/hostfs/getfsstat_darwin.go:15; std/native.externs:1-15; std/native.laws:1-10; docs/specs/native-backend/std-externs.md; std/os/host/live.ergo:205-240; runtime/v1/hostfs/getfsstat_darwin.go; runtime/v1/hostfs/hostfs.go:40-70; std/os/host/native.ergo (after the Linux unit).

## Ask
Decide alone: the names of unexported helpers, the fixture text of the test, the ledger row ids. Ask the root before: changing a refusal's or a diagnostic's wording that another unit's Done greps, exporting a name this brief does not list, or writing outside writable_paths. Stop and report if a file does not fit the lines named in read. Ask the root which Mac runs the unit and how its result comes back (the macOS check of AGENTS.md runs on every batch head before main).

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: std/os/host/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. Free now: every parent row is accepted in your base. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file. HOST: an Apple Silicon Mac.

## Writable
std/os/host/native.ergo, std/os/host/testdata/mutants.json, std/native.externs, std/native.laws, compiler/nativert/ergo_os.c, compiler/nativert/prebuilt_linux_amd64.ergo, compiler/nativert/prebuilt_darwin_arm64.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./os/host && ../bin/ergo fmt --check ./os/host'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./os/host'`
3. `go run ./scripts/mutants -check-apply std/os/host`
4. `m=$(mktemp /tmp/j-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^os-host-host-getfsstat-' std/os/host 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go test -timeout 0 -count=1 -run '^TestNativeExternRowsResolve$' ./std`
6. `go run ./scripts/nativert-prebuilt -check`
7. `make -C compiler/nativert test-host`
8. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: "we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future"; "for now, our goal is get off to native backend, and we can fix the fallout after we're done"), milestone R3 (M1): every ergo command passes in the Go-free environment on Linux x86-64, then arm64 and Mach-O; LANG-COMPLETE-1209/planner.md sections 2, 3.4, 4 and 6.1; the riff's rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it; name the mutant each new test catches).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
