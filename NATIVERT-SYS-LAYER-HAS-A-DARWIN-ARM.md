Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM (branch ember/nativert-sys-layer-has-a-darwin-arm, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
`ergo_sys.c:4-6` is `#if !defined(__linux__) || ... #error "ergo_sys: the system layer makes amd64 or arm64 Linux system calls; this target is not supported yet"`: every runtime call (write, mmap, futex, clone, exit) is a raw Linux system call, and the thread block is read from TPIDR_EL0 (ergo_os.h:122, ergo_thread.c:165), which macOS reserves. macOS has no stable system call numbers: a program calls libSystem. After the unit the system layer has a `__APPLE__` arm (ergo_sys_darwin.c) over libSystem's functions (write, mmap, pthread_create, a mutex and condition for the futex pair, _exit), the thread block is reached through a pthread key or `__thread`, the freestanding flags for darwin drop the Linux-only ones, and `make -C compiler/nativert test-free-darwin` builds and passes the scheduler, io (over io_darwin_kqueue.c, which exists), scope and heap tests on the Mac.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && make -C compiler/nativert test-free-darwin
```
Red at the base: READ compiler/nativert/ergo_sys.c:4-6 at bd51a4b560 (the #error quoted in the goal); `git grep -l __APPLE__ -- compiler/nativert` names four files (ergo_rc_alloc.c, fiber.c, io_darwin_kqueue.c, ergo_rc_check.h) and not the system layer. This unit is MAC: its Done runs on an Apple Silicon Mac (on Linux it stops at its Darwin guard, which is not evidence of the cause; the cause is the READ above). Nothing of it is checkable on Linux: clang on the workbox has no macOS SDK (`'bits/wordsize.h' file not found` when cross-compiling compiler/nativert for arm64-apple-macos).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. On the Mac, list every ergo_sys_* function (ergo_rt.h and ergo_sys.c) with the libSystem function that serves it; the futex pair has none, so write it over a pthread mutex and condition per waited address (a small fixed table). 2. New file ergo_sys_darwin.c; NEAREST EXISTING: ergo_sys.c (the Linux arm: same interface) and io_darwin_kqueue.c (the one darwin file); why a new file: the two arms share no line. ergo_sys.c's #error stays for systems with neither arm. 3. The thread block: replace the TPIDR_EL0 read under `__APPLE__` by the loader's thread-local; the prologue's stack-limit read (sched.h:31) is emitted by nb2, so write in the request what the emitted prologue must read on darwin: that line is the input of ERGO-BUILD-ON-A-MAC-RUNS-HELLO. 4. Makefile: `test-free-darwin`, the twin of test-free-arm64 (Makefile:269), run natively. 5. No Ergo test is added: the C tests of compiler/nativert are the check, as for every runtime unit; the Linux gate's `make test-freestanding` proves the Linux arm did not move. If the port passes two hours, land the system calls with the scheduler test and report what is left.

## Read first
compiler/nativert/ergo_sys.c; compiler/nativert/ergo_sysno.h; compiler/nativert/ergo_os.h:1-130; compiler/nativert/ergo_thread.c; compiler/nativert/fiber.c:240-300; compiler/nativert/io_darwin_kqueue.c; compiler/nativert/Makefile:255-292; compiler/nativert/sched.h:25-40.

## From the root
- Base: main 518 (e6fb8f4c3f12098db327a494c20f2d3bb821e0e5), not the planner's base: read the files as they are now; a line number here is the planner's and may have moved. If the Done is already green at this base, stop and say so: that is a result.
- Owner, 2026-12-13 (verbatim): "let's keep swarming. as many hydrogen, as many deep seek, as many ember agents as we can put so that we can move as fast as possible".
- An equivalent mutant is no row (ruling 34): delete it with the equivalence argument in the commit message. A row whose killer needs more than a few seconds is a flaky table line. A port never deletes the only measure of a bound (ruling 35): say so and keep it.

## Writable
compiler/nativert/ergo_sys.c, compiler/nativert/ergo_sys_darwin.c, compiler/nativert/ergo_sysno.h, compiler/nativert/ergo_os.h, compiler/nativert/ergo_thread.c, compiler/nativert/Makefile, compiler/nativert/nativert.ergo, compiler/nativert/prebuilt_linux_amd64.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && make -C compiler/nativert test-free-darwin`
2. `{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && make -C compiler/nativert test`
3. `make -C compiler/nativert test-freestanding # on Linux: the Linux arm is unchanged`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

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
