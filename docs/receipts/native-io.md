# Receipt: the native reactor's echo against Go's net package (NB-5A)

NB-5A round 2, 2026-11-29. The reactor of `compiler/nativert` (`io_linux_uring.c`: one io_uring per worker, with batched submissions and completions reaped from the CQ tail; `sched.c`; protocol `models/sched`, scope `IoDesign`) against a Go program doing the same with `net` (`benchmarks/rivals/go/nativert/gonet`, go1.27.4), with GOMAXPROCS equal to the worker count. Instructions are counted with `instructions:u` (perf 6.12.115, user mode only), never timed. System calls are counted with `strace -f -c`. Kernel 6.12.115 on x86_64.

How the runs were made:

- The workload: 16 loopback TCP clients (TCP_NODELAY). Each writes M messages of 64 bytes and reads each one back from a server that runs one fiber per connection (Go: one goroutine per connection). An echoed message is four operations: the client's write, the server's read and write, and the client's read.
- The native side is `io_test --echo 16 M W`, built with `gcc 13.3 -O2`, the Makefile's flags. The Go side is `gonet 16 M` with `GOMAXPROCS=W`.
- Per-message costs are slopes, so start-up cancels:
  - instructions: M1 = 2,000 and M2 = 12,000;
  - system calls: M1 = 500 and M2 = 2,500, a smaller pair because strace slows every call.
- Instructions were measured in three runs and system calls in two. The 1-minute load was near 30 on 16 cores, inside `systemd-run --user --scope -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19`.

| Per echoed message | workers | native | Go | Go / native |
| --- | ---: | ---: | ---: | ---: |
| instructions:u | 1 | 2,419 | 5,015 to 5,018 | 2.1x |
| instructions:u | 4 | 2,664 to 2,711 | 5,269 to 5,281 | 1.9x to 2.0x |
| system calls (strace) | 1 | 0.12 | 6.15 to 6.16 | 51x |
| system calls (strace) | 4 | 0.91 to 1.01 | 6.83 to 6.98 | 6.8x to 7.5x |

**One worker.** The native side makes one `io_uring_enter` per scheduler round that has submissions: 32 queued operations, or none left to run. Its completions are read from the ring with no system call, so 32,000 messages take about 4,000 enters. Go makes a `read` and a `write` per operation, plus a `read` that returns EAGAIN before each park, `epoll_pwait`, `futex` and `nanosleep`.

**Four workers.** The native count rises to about one call per message. A worker with nothing to run sleeps in `io_uring_enter(GETEVENTS)`: 10,121 sleeps per 32,000 messages in the stats line (`io_test --echo 16 2000 4`). A notify that wakes a sleeper is an eventfd `write`. Neither workload is slower than Go.

**What the counts leave out.** The kernel does more of the native side's work than of Go's: io_uring runs each operation inside the enter or in task work, which `instructions:u` does not count. So the instruction column compares user-mode work only, and the system-call column is the measure of crossings.

**The scheduler after the reactor.** The reactor did not slow the scheduler. With the reactor in (the round-1 workloads of `native-sched.md`, same method):

- spawn+join is 616 instructions on 1 worker and 613 on 4 (617 and 614 before);
- a ping-pong hop is 210 (208 before).

A worker with no operation in flight and an empty inbox skips its ring entirely. Before that check, a hop cost 288.

The fiber record is now 168 B (stop and wait fields), still in the one committed page of a parked fiber.

Raw rows: the unit's run folder (`wf10/units/NB-5A`) holds the scripts. `bench.sh` gives the scheduler rows, `echo-bench.sh` the echo rows, and `bench-r2.txt` has this round's output.
