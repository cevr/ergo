implementor NATIVERT-NET-HAS-A-DARWIN-ARM r1: ready /Users/cvr/.local/state/opencode-ember/scratch-nativert-net-has-a-darwin-arm/REPORT.md
Digest: compiler/nativert/ergo_net_darwin.c (#if defined(__APPLE__)) implements all 16 ergo_net_* primitives over libSystem. FD_CLOEXEC and SO_NOSIGPIPE are set on what socket, accept, dup and SCM_RIGHTS recvmsg give. A sa_len of 0 is set to the length before bind and connect. On a scheduler fiber the waits go through the weak ergo_io_* calls, and the socket's flags are restored after the kqueue connect so it stays blocking. Off a fiber the calls are retried on EINTR. Weak ergo_host_text and ergo_host_cpath are defined over ergo_rc_alloc. ergo_net_darwin_test.c tests TCP and Unix descriptor passing, off a fiber and on one. Linux ergo_net.c is untouched.
Head: 8b4abc26eddaeceab209e9024728a5c61a9d2cb8
Checks: Done (exit 0 at head; exit 1 at base); make -C compiler/nativert test-free-darwin (exit 0); go run ./scripts/residue (exit 0, no output); go run ./scripts/linked (exit 0, rewrote nothing)
Left: none

# Report

Head: 8b4abc26eddaeceab209e9024728a5c61a9d2cb8 (branch ember/nativert-net-has-a-darwin-arm, pushed). Commits: 249b8b2341 feat(nativert): ergo_net darwin arm over libSystem; 8b4abc26ed test(nativert): net darwin test never waits on a message that was not sent.

## Done
- Base a4d1e0e25e: exit 1. Last line: `missing compiler/nativert/ergo_net_darwin.c: ergo_net has no darwin arm over libSystem`
- Head: exit 0. Last line: `ergo_net_darwin_test: ok`. It ran under a 300 s watchdog wrapper (scratch watch.ts), which is not part of the law.

## Also green
1. `make -C compiler/nativert test-free-darwin` (Darwin-arm64 guard): exit 0. Last line: `heap_test: 200 seeds on 1 to 4 workers: the live blocks after each run are those before it`
2. `go run ./scripts/residue`: exit 0, no output.
- `go run ./scripts/linked`: exit 0. It rewrote nothing (the tree stayed clean), so there is no linked commit.

## The hang that held the slot (pid 62084, about 85 min)
`sample` showed the main thread blocked in `ergo_net_recv_fds` (from `unix_off_fiber`, `__recvmsg`). There were two causes:
1. **Test.** The Done line builds in `compiler/nativert` but runs the binary from the repository root. So `open_file(__FILE__)` failed, `send_fds` with fd -1 failed with EBADF, and the following `recv_fds` waited for a message that was never sent. The failed CHECK lines had gone to a pipe I discarded.
   - Fixed: the test opens its own binary (argv[0]).
   - Every recv now runs only after its send succeeded; on the fiber, a failed send shuts the socket down so the receiver gets EOF.
   - A failed dial returns before accept; on the fiber it stops the server's accept fiber (`ergo_fiber_stop`).
   - So a broken law now fails instead of hanging.
2. **Code.**
   - Darwin keeps the full `cmsg_len` on MSG_CTRUNC. `recv_fds` read descriptors past `msg_controllen`, which came back as zero bytes (fd 0), and the test closed them.
   - With stdin closed, fd 0 was the socketpair's own end. That gave 4 failures, and the same descriptor mix-up can wedge a later recv.
   - Fixed: only descriptors within `msg_controllen` are read (mutant row 2).

I also fixed a flake: on TCP a write can meet ECONNRESET (the RST arriving) before EPIPE, so the write loop skips ECONNRESET.

I did not add a wall-clock bound inside the test (AGENTS.md: no wall-clock bounds). Hangs are now kept out by construction, and every run of mine goes through the 300 s watchdog, which samples the binary, prints HUNG and kills it.
Checks run: 30 runs green (15 with stdin closed, 15 with it open) before the fix of cause 1; the Done line, green, 4 times after.

## Ledger rows (not written into mutants.json, by the batch ruling; owed by the JOINS-HOST-UNITS row)
Each row's killer, `command:net-darwin`, is the Done line (to join the Makefile's test-free-darwin later).

```json
{"name":"nativert-net-darwin-socket-keeps-sigpipe","origin":"W1215M NATIVERT-NET-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_net_darwin.c","from":"    setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof one);\n","to":"    (void)one;\n","rule":"A socket ergo_net makes, accepts, dups or receives is quiet on a reset peer: a write answers EPIPE and SIGPIPE is never raised (Linux's MSG_NOSIGNAL).","killers":["command:net-darwin"]}
```
- Fresh run, mutant in: Done exit 1. Failing lines: `ergo_net_darwin_test.c:70: check failed: nosigpipe(l.fd)`, `:87: check failed: cloexec(c.fd) && nosigpipe(c.fd)`, `:122: check failed: a.err == 0 && cloexec(a.fd) && nosigpipe(a.fd)`. After those, the EPIPE write raised SIGPIPE and the binary died.
- Restored: exit 0, `ergo_net_darwin_test: ok`.

```json
{"name":"nativert-net-darwin-truncated-control-over-read","origin":"W1215M NATIVERT-NET-HAS-A-DARWIN-ARM r1","file":"compiler/nativert/ergo_net_darwin.c","from":"        if (dn > room) {\n            dn = room;\n        }\n","to":"        (void)room;\n","rule":"A truncated SCM_RIGHTS message (MSG_CTRUNC) gives only the descriptors its room held: Darwin's cmsg_len still counts every sent one, and the bytes past msg_controllen are no descriptors.","killers":["command:net-darwin"]}
```
- Fresh run, mutant in: Done exit 1, `ergo_net_darwin_test.c:223: check failed: ergo_net_close(fds_of(m.fds, (int)i)) == 0`.
- Restored: exit 0, `ergo_net_darwin_test: ok`.

## Assumed
- `ergo_net_write` sends with flags 0 and relies on SO_NOSIGPIPE, as the brief says. It does not also pass Darwin's MSG_NOSIGNAL (0x80000): a second guard would let the SIGPIPE mutant live.
- `ergo_net_dup` also seals the duplicate with FD_CLOEXEC and SO_NOSIGPIPE, so an adopted FD is quiet as well.
- Received descriptors get FD_CLOEXEC after `recvmsg`, because Darwin has no MSG_CMSG_CLOEXEC. This leaves a race window against a concurrent exec, which is noted in the file.
- `ergo_io_accept` gets O_CLOEXEC, as io_test.c passes it.
- The weak `ergo_host_cpath` uses Darwin's PATH_MAX of 1024 and Darwin's errno values.
- `socket`'s `typ` is passed through unchanged; native.ergo already passes 1 on Darwin.

## Follow-ups (not this unit)
- io_darwin_kqueue.c's CONNECT sets O_NONBLOCK and never restores it. ergo_net_darwin.c restores it around its own call, but any other user of `ergo_io_connect` keeps a nonblocking socket.

## Left
None.

## Prior art
- Gleam: its BEAM target leaves sockets to OTP's gen_tcp and inet drivers, which use per-OS C (inet_drv, kqueue or epoll via erts_poll) and set SO_NOSIGPIPE and FD_CLOEXEC where the OS lacks the atomic flags.
- ReScript: it emits JS and inherits Node's libuv, whose uv__nonblock and uv__cloexec and darwin SO_NOSIGPIPE (uv__stream_open) are the same split: one portable interface with a per-OS arm.
- Elixir: as Gleam, :gen_tcp over ERTS. Mix and its tools never touch descriptors. Erlang ignores SIGPIPE process-wide and handles EPIPE per call.
