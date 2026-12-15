implementor NATIVERT-OS-HAS-A-DARWIN-ARM r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nativert-os-has-a-darwin-arm/REPORT.md
Digest: compiler/nativert/ergo_os_darwin.c (#if defined(__APPLE__), empty elsewhere) implements all 25 exported entry points of ergo_os.c over libSystem, plus weak ergo_host_block/text/cpath; ergo_os_darwin_test.c holds them on Apple silicon. ergo_os.c and the Linux prebuilt digests do not move (go run ./scripts/linked rewrote nothing).
Head: 195297580efdc880da4e6729808d7da003288589
Checks: Done line (exit 0); make -C compiler/nativert test-free-darwin (exit 0); go run ./scripts/residue (exit 0, no output); go run ./scripts/linked (exit 0, no change)
Left: the mutants.json ledger edit, owed by NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS (the orchestrator's ruling: the writable paths are only the two C files); the four rows below are ready to paste.

**The ledger edit is owed by the JOINS-HOST-UNITS row** (rows in the JSON shape of compiler/nativert/testdata/mutants.json below; its killer command for this Mac-only test does not exist yet, so that row names it).

## Done
- Base a4d1e0e25e: exit 1, last line `missing compiler/nativert/ergo_os_darwin.c: ergo_os has no darwin arm over libSystem`
- Head 195297580e: exit 0, last line `ergo_os_darwin_test: all laws hold`
(The /tmp scratch of the line was replaced by my scratch dir; nothing else changed.)

## Also green
1. `make -C compiler/nativert test-free-darwin`: exit 0 (last: heap_test: 200 seeds on 1 to 4 workers: the live blocks after each run are those before it)
2. `go run ./scripts/residue`: exit 0, no output
- `go run ./scripts/linked`: exit 0, rewrote nothing (so no regenerate commit)

## Ledger rows (for compiler/nativert/testdata/mutants.json)
```
{"name":"nativert-os-darwin-signal-number-is-linuxs","origin":"wf10 NATIVERT-OS-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_os_darwin.c","from":"    case 4:\n        return SIGUSR1;\n","to":"    case 4:\n        return 10;\n","rule":"ergo_signal_number answers Darwin's signal numbers (SIGUSR1 30, SIGUSR2 31), not Linux's, so std signal's SignalNumber is Go's darwin answer.","killers":["command:darwin-os (the Done line: ergo_os_darwin_test.c under DARWIN_FREE_FLAGS)"]},
{"name":"nativert-os-darwin-raw-keeps-canonical","origin":"wf10 NATIVERT-OS-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_os_darwin.c","from":"        next.c_lflag &= ~(tcflag_t)(ECHO | ECHONL | ICANON | ISIG | IEXTEN);\n","to":"        next.c_lflag &= ~(tcflag_t)(ECHO | ECHONL | ISIG | IEXTEN);\n","rule":"ergo_term_enter's raw mode is Go's rawState over tcsetattr: canonical input, echo and signals off, CS8, VMIN 1; ergo_term_leave restores the saved state.","killers":["command:darwin-os (the Done line: ergo_os_darwin_test.c under DARWIN_FREE_FLAGS)"]},
{"name":"nativert-os-darwin-peek-reads-input-as-resize","origin":"wf10 NATIVERT-OS-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_os_darwin.c","from":"            if (ev[i].filter == EVFILT_SIGNAL) {\n","to":"            if (ev[i].filter != EVFILT_SIGNAL) {\n","rule":"ergo_term_peek's kqueue wait tells standard input's readiness (EVFILT_READ) from a window change (EVFILT_SIGNAL SIGWINCH): readable input is read and peeked, not reported as resized.","killers":["command:darwin-os (the Done line: ergo_os_darwin_test.c under DARWIN_FREE_FLAGS)"]},
{"name":"nativert-os-darwin-unwatch-defaults-user-signals","origin":"wf10 NATIVERT-OS-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_os_darwin.c","from":"--sig.held[c] == 0 && c <= 3) {\n","to":"--sig.held[c] == 0 && c <= 5) {\n","rule":"The last unwatch gives SIGINT, SIGTERM and SIGHUP the default action and leaves SIGUSR1 and SIGUSR2 caught and dropped, as Go's os/signal does after signal.Stop.","killers":["command:darwin-os (the Done line: ergo_os_darwin_test.c under DARWIN_FREE_FLAGS)"]}
```
Fresh runs (on this Mac at the head):
- nativert-os-darwin-signal-number-is-linuxs: mutant applied → Done exit 1, `FAIL law SignalNumberIsGos case 3 line 319`; restored → Done exit 0, `ergo_os_darwin_test: all laws hold`
- nativert-os-darwin-raw-keeps-canonical: mutant applied → Done exit 1, `FAIL law EnterRaw case 1 line 278`; restored → Done exit 0, `ergo_os_darwin_test: all laws hold`
- nativert-os-darwin-peek-reads-input-as-resize: mutant applied → Done exit 1, `FAIL law PeekSeesTheBytes case 0 line 233`; restored → Done exit 0, `ergo_os_darwin_test: all laws hold`
- nativert-os-darwin-unwatch-defaults-user-signals: mutant applied → Done exit 1, `FAIL law User1StaysCaught case 0 line 342`; restored → Done exit 0, `ergo_os_darwin_test: all laws hold`

## Assumed
- An errno word is Darwin's own number: std/os/errno.ergo picks darwinErrnoText when Current().OS is "darwin", and ergo_sys_darwin.c already returns host errno.
- ergo_os_getcwd is plain getcwd(NULL,0), with no $PWD check: std os's getwdWith already takes the $PWD step and checks that the answer names "." (std/os/os.ergo:318). libSystem's getcwd handles any path length itself, so this file has no walk. Failures name "getwd".
- num_cpu reads sysctl hw.ncpu, as Go's darwin getncpu does (the brief said sysconf; Go is the oracle). executable is _NSGetExecutablePath made absolute against the cwd with a leading "./" dropped, as os/executable_darwin.go does; there is no realpath (the brief said realpath; Go does not call it). A failure's op is "executable".
- statfs's unit is f_bsize (Darwin's counts are in it). rand uses arc4random_buf, which cannot fail. Signal numbers come from Darwin's <signal.h> (SIGUSR1 30, SIGUSR2 31). The brief's "ergo_os_thread_start" is ergo_thread_start in the file.
- term_peek: one kqueue holds EVFILT_SIGNAL SIGWINCH (EV_CLEAR, persistent, so a change that comes while no peek waits stays pending). Each wait adds a one-shot EVFILT_READ on fd 0 with EV_RECEIPT. If the read filter is refused, the blocking read does the wait.
- Mach-O's ld refuses undefined weak references (ELF resolves them to 0). The Done link list has no scheduler, so the test file gives weak "no scheduler" stubs for ergo_fiber_current/self, ergo_io_read, ergo_sleep, ergo_park, ergo_wake, ergo_task_fiber_main and ergo_set_fiber_main. ergo_queue.c, ergo_std.c and ergo_task.c need them too, the same at the base.

## Follow-ups (not this unit)
- On darwin, any product link of ergo_queue.c, ergo_std.c, ergo_task.c or ergo_os_darwin.c without sched.c fails the link: Mach-O ld refuses the weak undefined scheduler symbols, and `#pragma comment(linker,"-U _sym")` is not honoured (I tried it). The JOINS row must link sched.c, pass -Wl,-U,_sym, or ship stubs.
- ergo_fs.c's strong ergo_host_cpath answers Linux errno numbers. On darwin it would override this file's weak one, which answers Darwin's.

## Prior art
- Gleam: Erlang's runtime (erts) and Node.js abstract the OS. Gleam ships no per-OS C runtime; simplifile and friends call each target's own stdlib.
- ReScript: compiles to JS and leaves process, env and tty to Node's libuv, which has a per-OS split (src/unix/darwin.c, kqueue.c beside linux.c). The same file-level split as here.
- Elixir: BEAM's erts keeps per-OS sys files (erts/emulator/sys/unix with darwin ifdefs) and uses kqueue/poll pollsets for the TTY driver and the signal self-pipe. That is the self-pipe and kqueue design used here.
