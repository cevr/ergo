# Receipt: native frame scopes against the Go route (NB-5A)

NB-5A round 3, 2026-11-29. This receipt measures the frame scopes and tasks of `compiler/nativert` against the Go route (`runtime/v1` Scope and Task over `runtime/rt`). The native side is `scope.c` over the scheduler of `native-sched.md`; its protocol is `models/scopes` and its ABI is `compiler/nativeabi/scope.ergo`. Instructions are counted with `instructions:u` (perf 6.12.115, user mode only) and never timed. Kernel 6.12.115 on x86_64.

How the runs were made:

- **The workload.** One frame scope forks N children, each of which returns its index. The parent then waits for each in fork order, and the scope ends. This is one round.
  - Native: `scope_test --bench N ROUNDS`, gcc 13.3 -O2, one worker.
  - Go route: the program `go run ./scripts/scopeagree -bench` writes and builds with the Go backend. One straight-line function per N (`let hJ = task.Go() { J }`, then `hJ.Wait()` in order), with GOMAXPROCS=1.
- **The slope.** Per-round costs are slopes between R1 = 20,000/N + 100 and R1 + 200,000/N rounds, so start-up cancels. Each row ran twice, at a 1-minute load near 30 on 16 cores, under `nice -n 19`.

| Fork+join per child | N = 1 | N = 8 | N = 64 |
| --- | ---: | ---: | ---: |
| native | 1,223 | 882 | 916 |
| Go route | 4,162 | 3,772 to 4,018 | 3,750 to 3,751 |
| Go route / native | 3.4x | 4.3x to 4.6x | 4.1x |

Per round (the whole scope): 1,223 / 7,061 / 58,661 native against 4,162 / 30,181 to 32,150 / 240,026 to 240,068 on the Go route. No size is slower than the Go route.

**Where the native cost goes.** A plain spawn+join of the scheduler is 621 instructions (`native-sched.md`; 616 before this round). The scope adds two things:

- the task record: the tree link under the parent's lock, the entry in the frame's list, the exit and the published end;
- for N = 1, the scope's open and end themselves.

A fork allocates nothing. The task record lives in the child fiber's first page (`ErgoFiber.ext`, 384 B), so the fiber record is 560 B. A parked fiber still commits one 4,096-byte page.

**Memory under a million tasks.** `scope_test` runs 1,000,000 short tasks in one scope: forked and waited 64 at a time, then `ergo_tasks_all` over 1,000,000 calls with a limit of 256.

- On 1 and on 4 workers, the pool carved 496 stack slots in all. A finished task's slot goes back to its worker's cache.
- The forks made no allocation of their own (`ergo_scope_stats`). The map made one: its order and handle arrays.

**Agreement.** `go run ./scripts/scopeagree -n 300` plays 300 seeded fork-tree scripts on both routes: the native one in the deterministic mode with three seeds, and the Go route on a `testing.VirtualClock`. The scripts cover forks, exit actions, sleeps, `task.ExitOf`, `Stop`, typed failures and defects.

- Each task's timed event sequence was equal on both routes: 0 disagreements over 2,345 Go-route events.
- 40 scripts differ first at an instant where several tasks act, for example a stop and a sleep's end at the same virtual time. The language defines no order there, so either outcome is allowed.
- The orders the scope rules define across tasks hold in every log: a Wait or a Stop comes after its subtree's events, and an exit action comes after the tasks forked after it.
- A mutant that releases the entries first-in first-out is caught.

Raw rows: the unit's run folder (`wf10/units/NB-5A`) holds `bench-r3.sh`, which produced these rows, and `bench-r3.txt`, its output.
