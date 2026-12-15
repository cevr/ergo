implementor NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nativert-prebuilt-darwin-arm64-joins-host-units/REPORT.md
Digest: The darwin/arm64 prebuilt table now holds 32 Mach-O arm64 units. The host units' darwin arms (ergo_sys_fs_darwin.c, ergo_os_darwin.c, ergo_exec_darwin.c, ergo_net_darwin.c) replace their Linux files, ergo_fs.c stays in, and darwinAbsent keeps only ergo_mem.c. The table was rebuilt on this Mac, so the stale-darwin note of ruling 44 ends. test-free-darwin now runs the four arms' tests, each a target of its own and each linked with sched.c. The ten arm ledger rows are in, and all ten were killed in a fresh run.
Head: c12c998e184cfce77f684dd2d390d40096ff2ae1
Checks: Done line (exit 0 at 59e2e168c2; the head adds only the linked regeneration); go run ./scripts/nativert-prebuilt -check -target darwin/arm64 (exit 0); go test -timeout 0 -count=1 ./scripts/nativert-prebuilt (exit 0); ergo lint+fmt --check ./nativert (exit 0); go run ./scripts/mutants -check-apply compiler/nativert (exit 0); go run ./scripts/residue (exit 0, no output); go run ./scripts/linked (exit 0, committed)
Left: none

## Done (the law; its /tmp scratch is my scratch folder)
- Base 7eb5fa51ad: exit 1, last line `scripts/nativert-prebuilt/main.go still lists absent host units in darwinAbsent`
- Head (59e2e168c2; the later commit c12c998e18 is only the linked regeneration): exit 0, last lines `ok PrebuiltDarwinArm64ObjectsAreMachOArm64` / `PASS (1 tests)`
- A first run at bcc49cd5b0's parent was red on the Done's first clause. That clause greps `"ergo_os.c":` anywhere in main.go, and my first darwinArms was a map with that key. It is now a list of pairs, and the run went green.

## Also green
1. `… go run ./scripts/nativert-prebuilt -check -target darwin/arm64`: exit 0
2. `go test -timeout 0 -count=1 ./scripts/nativert-prebuilt`: exit 0 (ok 6.2s)
3. `sh -c 'CGO_ENABLED=0 go build … && cd compiler && ../bin/ergo lint ./nativert && ../bin/ergo fmt --check ./nativert'`: exit 0
4. `go run ./scripts/mutants -check-apply compiler/nativert`: exit 0, `check-apply: 0 rows do not apply`
5. `go run ./scripts/residue`: exit 0, no output
Every test binary and long command ran under a watchdog (scratch watch.ts, which kills by process group and prints HUNG). None hung.

## Changes
- scripts/nativert-prebuilt/main.go: darwinAbsent = {ergo_mem.c, its by-design note}. darwinArms is a list of pairs: io_linux_uring→io_darwin_kqueue, ergo_sys_fs→ergo_sys_fs_darwin, ergo_os→ergo_os_darwin, ergo_exec→ergo_exec_darwin, ergo_net→ergo_net_darwin. darwinUnitList swaps through it.
- main_test.go: unchanged. **Not as the brief says**: it holds no expectation of the darwin list, so there was nothing to update. The list is pinned by PrebuiltDarwinArm64ObjectsAreMachOArm64 (32 names in link order).
- compiler/nativert/Makefile: four new PHONY targets, test-darwin-os, -fs, -exec and -net, each built with $(DARWIN_TEST). test-free-darwin takes them as prerequisites. Separate targets let each ledger row's killer run only its own test.
- prebuilt_darwin_arm64.ergo was regenerated (32 units). **Outside Writable**: the generator also rewrote compiler/nativert/prebuilt_darwin_arm64_live.ergo (its digest line). It is generated output of the same run, so I committed it.
- prebuilt_test.ergo: the want list has 32 names.
- internal/linked: rewritten by go run ./scripts/linked, as its own commit. The diff also holds base drift, such as nb2/fromcheck/barelaws decl lines.

## (b) The link
I linked sched.c, through $(DARWIN_SCHED_SRCS), in every darwin arm test, not -Wl,-U,_sym. Two reasons:
- A darwin product link always has sched.c, because the table holds it, so the test link has the product's shape.
- -U would hide a missing symbol until a call reached it at run time.

The os test's own weak stand-ins are now overridden by sched.c's strong definitions, and every law still holds (`ergo_os_darwin_test: all laws hold`).

## (a) Ledger rows (appended at the end of compiler/nativert/testdata/mutants.json)
The rows are the ones the reports wrote. The only change is the killers, now named in the ledger's own `make:DIR:TARGET` form, so the commands table needed no entry:
- nativert-os-darwin-signal-number-is-linuxs, nativert-os-darwin-raw-keeps-canonical, nativert-os-darwin-peek-reads-input-as-resize, nativert-os-darwin-unwatch-defaults-user-signals → make:compiler/nativert:test-darwin-os
- nativert-fs-darwin-enametoolong-is-linuxs, nativert-fs-darwin-dent-offset-repeats → make:compiler/nativert:test-darwin-fs
- darwin-exec-alive-ignores-start, darwin-pty-holds-no-slave → make:compiler/nativert:test-darwin-exec (I kept the names the exec report gave)
- nativert-net-darwin-socket-keeps-sigpipe, nativert-net-darwin-truncated-control-over-read → make:compiler/nativert:test-darwin-net

Fresh run on this Mac: `go run ./scripts/mutants -fresh -workers 1 -tests 1 -procs 4 -memory 0 -resume=false -run '^(…the ten…)$' compiler/nativert`, exit 0, `mutants: 10 judged: 10 killed`. Each row was "killed only by" its own target. For example, `killed nativert-os-darwin-signal-number-is-linuxs compiler/nativert/ergo_os_darwin.c:876 by make:compiler/nativert:test-darwin-os (fail)`.

## (c) Three checks (report only)
1. **ergo_exec_start's req on arm64.** ergo_exec_start(root ptr, rn, bool, grace, ErgoStr req) returns ErgoExecStart, a 48-byte struct (ergo_rt.h:876-880).
   - Under AAPCS64, Linux and Apple alike, the 48-byte result goes indirect through **x8**. The arguments take x0-x3, and req, 16 bytes and INTEGER class, takes x4:x5: in registers, not on the stack. Apple adds one rule, that the caller extends arguments under 32 bits; nb2's ArgWord extends to 64, so the bool is fine.
   - On System V amd64 it also fits: rdi, rsi, rdx, rcx, then r8:r9. So the C comment at ergo_exec.c:1624-1626 ("past the four argument registers … System V passes it whole on the stack") describes a case this signature never reaches.
   - **FINDING (read, not run):** compiler/nb2/emit/extern.ergo:111-116 (callC) puts a ThroughSret result's hidden pointer in `c.regs.args[0]` and shifts every argument up one register. That is System V's rdi rule. callC has no arch switch, so on ARM64 (Linux arm64 and the Mach-O DarwinArm64 target alike) the pointer lands in x0, not x8. root then moves to x1 and req to x5:x6, while the C callee reads x0..x5 and writes the result through x8. Any sret extern call on arm64 is affected, ergo_exec_start among them.
   - Also, callC places each word of a 16-byte argument on its own (`used >= c.regs.args.Len()` per word, extern.ergo:58-80). A string that straddles the last register would be split across a register and the stack. AAPCS64 and System V both put it whole on the stack (NGRN set to 8). Not reached by this signature.
2. **errno text on darwin.** std/os/errno.ergo:16 picks darwinErrnoText when Current().OS == "darwin". It gives 35 "resource temporarily unavailable" (line 387), 45 "operation not supported" (407) and 63 "file name too long" (443). Each is its own text and matches Go's darwin zerrors. Confirmed by reading.
3. **Callers of ergo_io_connect** (defined at sched.c:954), other than ergo_net_darwin.c:
   - ergo_net.c:160 is the Linux arm. It is never in a darwin link, since the table swaps it out, and on Linux it runs over io_linux_uring.c, not the kqueue CONNECT.
   - io_test.c:178 is a test socket, which stays nonblocking (harmless).
   - No Ergo or nb2 source calls it. So no product caller keeps a nonblocking socket today. The kqueue CONNECT still leaks O_NONBLOCK to any future caller (follow-up).

## (d)
The table is rebuilt at this head. go run ./scripts/nativert-prebuilt -check -target darwin/arm64 exits 0 on the Mac.

## Assumed
- prebuilt_darwin_arm64_live.ergo, written by the same generator run, is part of the table (go by the file).
- A target per arm, with test-free-darwin taking all four as prerequisites, meets "add build-and-run lines to test-free-darwin under $(DARWIN_TEST)" and keeps each killer narrow.
- The existing row nativert-prebuilt-darwin-serves-an-elf-table still applies (check-apply says 0 rows do not apply). Its rule text still says "minus … the five units with no darwin arm". It is not my row, so I left it unchanged.

## Follow-ups (not this unit)
- The nb2 sret register on arm64 and the per-word straddle (c1 above).
- ergo_exec.c:1624-1626: the comment's System V claim (c1).
- io_darwin_kqueue.c's CONNECT leaves O_NONBLOCK set (c3).

## Prior art
- Gleam: no per-OS C runtime of its own. Its BEAM and JS targets lean on erts and Node, which ship per-OS objects built on each OS's CI, which is the same as a per-target prebuilt table.
- ReScript: ships prebuilt native binaries per platform (darwin-arm64, linux-x64, …), each built on its own host in CI and checked by a manifest. This table plus its -check digest does the same.
- Elixir: OTP builds erts per OS from erts/emulator/sys/unix with darwin ifdefs, and its NIF and port objects are compiled on the target host. Like this table, it uses a declared per-target source list, not a cross-compile.
