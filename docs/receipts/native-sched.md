# Receipt: the native fiber scheduler against Go's goroutines (NB-5A)

NB-5A, 2026-11-29. The M:N scheduler of `compiler/nativert` (`sched.c`, `fiber.c`; protocol `models/sched`) against a Go program doing the same with goroutines and channels (`benchmarks/rivals/go/nativert/gobench`, go1.27.4), on GOMAXPROCS equal to the worker count. Counted in `instructions:u` (perf 6.12.115, user mode only: the kernel's share of an eventfd write or a futex is in neither column), never timed.

How: each program runs a workload at N1 = 100,000 and N2 = 1,100,000 operations; the cost of one operation is the difference divided by the operations between them, so start-up and teardown cancel. The native side is `sched_test --bench spawn|pingpong N` built with `gcc 13.3 -O2` (the Makefile's flags) and `ERGO_WORKERS=W`; the Go side is `gobench spawn|pingpong N` with `GOMAXPROCS=W`. Spawn+join: spawn a fiber that does nothing and join it, N times (Go: `go func(){ close(done) }()` then `<-done`). Ping-pong hop: two fibers hand a turn back and forth by `ergo_park`/`ergo_wake`, one hop per hand-off (Go: two unbuffered channels; a loop of one send and one receive per side is two hops). Three runs each, at a 1-minute load near 24 on 16 cores, inside `systemd-run --user --scope -p MemoryMax=4G -p MemorySwapMax=0 -- nice -n 19`.

| Instructions:u per operation | workers | native | Go | Go / native |
| --- | ---: | ---: | ---: | ---: |
| spawn + join | 1 | 617 | 3,144 to 3,160 | 5.1x |
| spawn + join | 4 | 614 | 3,269 to 3,462 | 5.3x to 5.6x |
| ping-pong hop | 1 | 208 | 1,315 to 1,317 | 6.3x |
| ping-pong hop | 4 | 208 | 1,179 to 1,182 | 5.7x |

The native counts are the same in every run to the instruction per operation: a woken fiber goes to its waker's runnext slot, which no thief takes, so a hop never wakes another worker; a spawn notifies at most one sleeper while none is searching. Neither workload is slower than Go.

Bytes per parked fiber (`sched_test --density N`, fibers spawned and parked at depth 1, resident pages of their stack slots by `mincore`): 4,096 bytes each at 10,000 and at 100,000 fibers, the fiber's 136-byte record and its frames in the one page; 10 and 32 mappings (regions double from 16 slots to 4,096), against NB-5D's budgets of one page + 256 B per parked fiber and 64 mappings for 100,000. The 512 B per idle actor of NB-5D is not met by a fiber and is not meant to be: an idle actor holds no stack (architecture.md, Fiber stacks and actor density), so its bytes are its state, mailbox and first heap chunk, which NB-5D builds; a parked fiber is 8 times that budget.

Raw rows: `bench.sh` in the unit's run folder (`wf10/units/NB-5A`) prints them; the totals of each run are in the unit's round request.
