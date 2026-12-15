Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NATIVERT-NET-HAS-A-DARWIN-ARM (branch ember/nativert-net-has-a-darwin-arm, base a4d1e0e25e6bd01fd4c0068d1a29915b0c01fa42 = your own hand-back head origin ember/nativert-prebuilt-has-darwin-arm64-objects: main 547 plus the darwin/arm64 prebuilt objects)

## Why
At a4d1e0e25e `ergo_net.c:42` hits `#error "ergo_net: direct system calls are Linux only"` (`REPORT.md:29`), blocking TCP, HTTP, and Unix-socket examples (`examples/jobs`, `examples/domain-search`, `examples/board`). `std/net/native.ergo:2242-2285` already passes Darwin `AF_INET6=30`, `SOL_SOCKET=65535`, `SO_REUSEADDR=4`, `TCP_KEEPALIVE=16`, and BSD `sockaddr` bytes when built for Darwin. After this unit: `compiler/nativert/ergo_net_darwin.c` (`#if defined(__APPLE__)`, leaving Linux `ergo_net.c` untouched) implements all 16 `ergo_net_*` primitives over libSystem with `SO_NOSIGPIPE`, `FD_CLOEXEC`, `SCM_RIGHTS` descriptor passing, and weak `io_darwin_kqueue.c` fiber hooks, and `compiler/nativert/ergo_net_darwin_test.c` compiles and passes on Apple Silicon under `DARWIN_FREE_FLAGS`.

Class: 3

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f compiler/nativert/ergo_net_darwin.c || { echo 'missing compiler/nativert/ergo_net_darwin.c: ergo_net has no darwin arm over libSystem'; exit 1; }; } && { [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && d=$(mktemp -d /tmp/w1215m-net.XXXXXX) && { (cd compiler/nativert && cc -Wall -Wextra -Werror -std=gnu11 -ffreestanding -fno-stack-protector -fno-common -DERGO_FREESTANDING -mmacosx-version-min=14.4 -pthread ergo_sys.c ergo_sys_darwin.c ergo_thread.c ergo_os_alloc.c ergo_alloc.c ergo_rc.c ergo_rc_alloc.c ergo_arena.c ergo_io.c ergo_frames.c ergo_profile.c ergo_atomic.c fiber.c sched.c io_darwin_kqueue.c io_fake.c ergo_net_darwin.c ergo_net_darwin_test.c -o "$d/ergo_net_darwin_test_bin") && "$d/ergo_net_darwin_test_bin"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root (this Done runs only on Apple Silicon; you are its judge). The planner read: NOT RUN (planner W1215M ran nothing that builds). READ at a4d1e0e25e: compiler/nativert/ergo_net.c:42 #errors outside __linux__ and compiler/nativert/ergo_net_darwin.c does not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nativert/ergo_net.c:1-413`, `compiler/nativert/io_darwin_kqueue.c:1-260`, and `std/net/native.ergo:2240-2290`. Keep Linux `ergo_net.c` untouched; put the Darwin implementation in `compiler/nativert/ergo_net_darwin.c` under `#if defined(__APPLE__)`. 2. Implement all 16 exported functions (`ergo_net_socket`, `ergo_net_setsockopt`, `ergo_net_bind`, `ergo_net_listen`, `ergo_net_accept`, `ergo_net_connect`, `ergo_net_read`, `ergo_net_write`, `ergo_net_close`, `ergo_net_dup`, `ergo_net_kind`, `ergo_net_open_file`, `ergo_net_sockname`, `ergo_net_peername`, `ergo_net_send_fds`, `ergo_net_recv_fds`) over `<sys/socket.h>`, `<fcntl.h>`, `<sys/stat.h>`, and `<unistd.h>`: set `FD_CLOEXEC` via `fcntl(F_SETFD)` and `SO_NOSIGPIPE` via `setsockopt(SOL_SOCKET, SO_NOSIGPIPE)` on sockets returned by `socket`, `accept`, and `SCM_RIGHTS` `recvmsg` (replacing Linux `SOCK_CLOEXEC`, `accept4`, `MSG_NOSIGNAL`, and `MSG_CMSG_CLOEXEC` so a reset peer returns `EPIPE` without `SIGPIPE`); normalize `sockaddr` `sa_len` if zero before `bind`/`connect`; route `accept`, `connect`, `read`, `write`, and `close` through weak `ergo_fiber_current` / `ergo_io_*` when running on a scheduler fiber and retry `EINTR` off-fiber; define `__attribute__((weak))` `ergo_host_text` and `ergo_host_cpath` over `ergo_rc_alloc` so standalone C tests link cleanly while `ergo_fs.c` overrides when linked. 3. Write `compiler/nativert/ergo_net_darwin_test.c` testing IPv4 loopback TCP listen/connect/sockname/peername/read/write/EPIPE-on-closed-peer and Unix domain socket `send_fds`/`recv_fds` descriptor passing (both off-fiber and on a scheduler fiber over `io_darwin_kqueue.c`). Hand back branch `ember/nativert-net-has-a-darwin-arm` and `refs/ember-report/nativert-net-has-a-darwin-arm`.

## Read first
compiler/nativert/ergo_net.c:1-413; compiler/nativert/io_darwin_kqueue.c:1-260; std/net/native.ergo:2240-2290.

## Ask
Decide unexported C/Ergo helper names and fixture payloads alone within the sibling rule. Ask the root before exporting a symbol not named here, changing a refusal diagnostic another unit greps, or touching any path outside writable_paths. Hand back by pushing branch ember/<id lowercased> and report ref refs/ember-report/<id lowercased> (never touch main, never force-push).

## From the root
Known reds at this base (main 547 plus your prebuilt unit), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three red lines of the table of main 543, read 01:19Z 12-15; the table of 544 is running). "ergo lint A B" exits 2 for two paths: lint one path at a time. This unit was planned by planner W1215M (Carbon, read-only) from your hand-back a4d1e0e25e and its REPORT.md, and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file. HOST: an Apple Silicon Mac with Xcode command line tools (macOS 14.4+).

RULING 43 stands (macOS floor 14.4; a declared per-target unit list; a link that needs an absent unit is refused by name). Your new C files are compiled and tested on the Mac only; they join the darwin unit list and the Makefile's test-free-darwin target in a LATER row (NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS, after all four arms are back): do not edit scripts/nativert-prebuilt, the Makefile, prebuilt_darwin_arm64.ergo or prebuilt_test.ergo here. Your head a4d1e0e25e met a conflict with the Bite root's unit 4 in compiler/obs/native/native.ergo at the intake; the hel root merged it by hand (the Target parameter kept; your absent-unit refusal is keyed on DarwinArm64): nothing for you to do, and none of these four rows touches that file.

## Writable
compiler/nativert/ergo_net_darwin.c, compiler/nativert/ergo_net_darwin_test.c. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && make -C compiler/nativert test-free-darwin`
2. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend; milestone R3: every ergo command passes in the Go-free environment on Linux x86-64, then arm64 and Mach-O); plan.md 2026-12-15T04:40Z (owner, verbatim: Ergo also builds on the Mac); Ruling 43 (rules.md:347-350: declared unit list per target, macOS 14.4 floor); AGENTS.md Tests (name the mutant each new law/test catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
