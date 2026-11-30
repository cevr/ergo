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

## Round 5: the surface, supervision and the fair mailbox

NB-5A round 5, 2026-11-29. Round 5 adds Ask, a live State read, Drain, an entry's timer (After) and work (Work), Feed, supervision (rule 16), std actor's DynamicSupervisor (`sup.c`), and a bounded mailbox that serves its waiting senders first come, first served. It measures them the same way as round 4: `bench-r5.sh` produced the rows and `bench-r5.txt` holds its output. Each row ran twice, both runs gave the same numbers, and the 1-minute load was near 30.

| Instructions per operation | native | Go route | Go route / native |
| --- | ---: | ---: | ---: |
| Ask of a running actor | 1,103 | 3,526 to 3,529 | 3.2x |
| live State read | 1,077 | 3,047 to 3,048 | 2.8x |
| spawn+send+Drain | 1,544 | 32,980 to 32,987 | 21x |
| an entry whose timer fires (arm, fire, step, next entry) | 1,312 | 7,967 to 7,969 | 6.1x |
| a supervised actor's defect and restart | 1,255 | 1,431,923 to 1,432,428 | 1,141x |
| a supervisor's child crash and restart, waited for by polling | 154,796 | 694,331 to 694,571 | 4.5x |
| send+receive hop (idle actor, activated) | 288 | 3,258 to 3,261 | 11.3x |
| send+receive of a running actor (stream) | 200 | 1,429 | 7.1x |
| spawn+send+exit+wait | 1,392 | 35,163 to 35,171 | 25x |

- **No row is slower than the Go route.** On the Go route, a defect's restart formats the defect's trace, and that dominates its row. The supervisor rows count the driver's poll of `RestartsOf` (an Ask of the supervisor per look on both routes), so they compare the two routes, not the crash itself.
- **Round 4's rows grew by 40 to 120 instructions.** A node is 24 bytes now, not 16: it carries its kind (a send, an Ask, a State read, a timer's or a work's signal, a defect, a Feed) and its entry's epoch. A send also checks for parked senders first, and a take hands its slot to the first parked sender. hop went from 230 to 288, stream from 160 to 200, and spawn from 1,271 to 1,392.
- **Timers hold no fiber.** An armed After is a 160-byte timer record on its worker's heap (`ergo_timer_arm`), and it fires on the worker thread. A timer whose entry has ended goes stale with the epoch and is dropped; it is never cancelled.

**Bytes per idle actor, with everything present.** A machine with an armed After (an hour), a Work (none in its state) and supervision costs its 192-byte record, a 48-byte extension (its work, sources, supervision context and restart count) and the 160-byte timer record: 400 counted bytes each over 1,000,000 actors (`make -C compiler/nativert test-actor`). The budget is 512 bytes. A plain idle actor is still its 192-byte record (192.0 counted, 192.2 resident at 1,000,000), and none of them holds a stack.

**Fairness.** `models/mailbox/admission.ergo` proves the admission protocol (machine Admission, 3,664 states):

- FirstComeFirstServed: a sender that parks is admitted before any sender that came later;
- AllAdmitted: no parked sender is left behind;
- WithinCapacity: the mailbox never holds more than its capacity.

Machine Barging is the protocol in which a woken sender retries for the slot, and it breaks FirstComeFirstServed. In the runtime law (`test_fair`), sender A is parked on a full mailbox, and B's send starts once the slot A waits for is free. Over 400 deterministic schedules, round 4's runtime stepped B before A in 189; round 5's runtime never did.

**Agreement.** `go run ./scripts/actoragree -n 300` also plays 300 scripts of the second families (`two.go`, `player2.ergo.txt`), with three native seeds each:

- 117 of the surface: Sends, Asks (failed ones included), State reads, timers that fire, timers made stale, works of k sends, Feeds, then a Drain or a Stop;
- 81 of supervision under `tasks.Restart{Limit}`, past the limit included;
- 102 of a DynamicSupervisor with each strategy, restart kind and Intensity, ending in a give-up or a Shutdown.

The logs were equal line for line: 0 disagreements over 2,345 Go-route lines.
