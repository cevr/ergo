# Receipt: native actors against the Go route (NB-5A)

NB-5A round 4, 2026-11-29. This receipt measures the actors of `compiler/nativert` against the Go route (std `actor` over `runtime/v1` Actor and mailbox). The native side is `actor.c` over the scheduler of `native-sched.md`; its protocol is `models/mailbox` and its ABI is `compiler/nativeabi/actor.ergo`. Instructions are counted with `instructions:u` (perf 6.12.115, user mode only) and never timed. Bytes are the runtime's own counts, with resident memory beside them. Kernel 6.12.115 on x86_64.

How the runs were made:

- **The workloads.**
  - *hop*: a token passes N hops round a ring of 1,000 actors; each hop is one send and one step of an actor that was idle, so it includes the activation.
  - *stream*: N messages into one actor that keeps running.
  - *spawn*: N times, spawn an actor, send it one message whose step finishes it, and wait for its exit.
  - Native: `actor_test --bench hop|stream|spawn N`, gcc 13.3 -O2, one worker.
  - Go route: the program `go run ./scripts/actoragree -bench` builds with the Go backend, `actor.StartMachine` with mailbox capacity 1 (64 for stream), GOMAXPROCS=1. The ring forwards in the actor's sink.
- **The slope.** Per-hop costs are slopes between two counts (hop 20,000 and 220,000; stream 20,000 and 420,000; spawn 2,000 and 42,000), so start-up cancels. Each row ran twice, at a 1-minute load near 30 on 16 cores, under `nice -n 19`; both runs gave the same numbers.

| Instructions | native | Go route | Go route / native |
| --- | ---: | ---: | ---: |
| send+receive hop (idle actor, activated) | 230 | 2,889 | 12.6x |
| send+receive of a running actor (stream) | 160 | 1,319 | 8.2x |
| spawn+send+exit+wait | 1,271 | 34,791 to 34,800 | 27x |

No workload is slower than the Go route.

**Bytes per idle actor.** An idle actor is its 192-byte record: its state (two words), its mailbox header (the queue's tail, head and stub node, the gate, the count of a bounded mailbox) and its heap header (chunk list, bump pointers, used and limit). It holds no stack and no heap chunk until its first allocation.

| Bytes per idle actor | counted | mapped by the pools | resident (RSS delta / N) |
| --- | ---: | ---: | ---: |
| native, 100,000 actors | 192.0 | 192.7 | 192.2 |
| native, 1,000,000 actors | 192.0 | 192.2 | 192.2 |
| Go route (`StartMachine`, idle) | | | 7,344 (peak-RSS slope, 100,000 to 1,100,000) |
| plain Go, a goroutine blocked on its own channel | 2,785 (heap + stacks in use) | 2,905 (from the OS) | |
| BEAM process, published | 2,616 (327 words, of which 233 are its heap; Erlang/OTP 29.1.3 Efficiency Guide, "Processes") | | |

The budget is 512 bytes, and the native record uses 192. `make -C compiler/nativert test-actor` checks it at 1,000, 10,000 and 1,000,000 actors on one worker and on four. The counted bytes per actor do not grow with the count, and no idle actor holds a stack (`stacks_held == 0`).

**Where the native cost goes.**

- A send is one fetch-and-add on the gate, one exchange of the tail and one store of the link. It also takes a node from a per-thread pool (16 bytes).
- An activation is one compare-and-swap from Idle to Scheduled and a push onto the ready list. No fiber is spawned per activation: a drainer fiber runs ready actors one after another, on a pooled stack. A new drainer starts only when none is free, or when a running step parks while actors wait.
- A broadcast to 1,000,000 idle actors therefore takes no more stacks than the steps in progress. An earlier fiber-per-activation design ran out of the stack pool's 262,144 slots on exactly that test.
- Spawn+exit costs the record (pool), the activation, and the end: closing the gate, the drop pass, the monitor list, and the wait's monitor.

**Ownership.** A message is moved: one pointer word, never copied. The ABI file states the rule (Perceus moves the reference, and the reachable cells are marked shared before publication) against BEAM's copy and Pony's capabilities.

**Agreement.** `go run ./scripts/actoragree -n 300` plays 300 seeded actor scripts on both routes. The native side runs in the deterministic mode with three seeds; the Go route runs on a `testing.VirtualClock`. The scripts use:

- actors that finish after K messages, run until a stop, or fail;
- bounded mailboxes of 1, 2 and 64;
- 1 to 4 concurrent senders;
- links from failing actors to running ones;
- monitors set before the sends and after the ends, reporting to a watcher actor.

Results:

- Each (actor, sender) sequence of steps was equal on both routes. So were the sets of exits, link reasons, monitor reports, counts stepped before an end, and the outcomes of sends after the end: 0 disagreements over 5,557 Go-route lines.
- The agreement found one bug, now fixed, with its schedule in `actor_test` (`test_parked_drainers`). An actor's end parked its drainer on a full watcher, the drainer started for the watcher took another ending actor and parked too, and the watcher waited forever.

**The model.** `models/mailbox` (machine Design, 40,148 states) proves seven properties:

- one consumer;
- no duplicate;
- per-sender order;
- nothing delivered to a dead actor, and a refused send queues nothing;
- every accepted message is stepped or dropped, so no wake is lost (Settles);
- each monitor is told exactly once.

Its fault machines show a lost wake (Idle with no second look), double delivery (activation without the compare-and-swap) and a monitor told twice (a watch outside the lock). `actor_test` plays every schedule of the same scenario in the deterministic mode, 425,637 of them, against the same laws.

Raw rows: the unit's run folder (`wf10/units/NB-5A`) holds `bench-r4.sh`, which produced these rows, `bench-r4.txt`, its output, and `gochan/`, the plain goroutine count.
