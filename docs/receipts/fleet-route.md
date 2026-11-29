# Receipt: the cost of a routed fleet request

wf10 FLEET-ROUTE r2, 2026-11-29. A route node (`fleet node`, examples/fleet) answers a client's request for a cell. If it owns the cell, it commits the request to the cell's SQLite database, ships the commit's tail as a segment, and answers. Otherwise it forwards the request to the owner. At r1 the node opened the cell's database for every write. This receipt measures r1 and r2 and gives the method. It also shows where the r2 cost goes, against FLEET-REPLICATE's `fleet serve` measured the same way.

## Method

`fleet routecost DIR MODE N` starts two node processes: a owns c1, and b owns nothing. It then sends N requests one after another over HTTP:

- `local`: requests for c1, sent to a, the owner.
- `forward`: requests for c1, sent to b, which forwards each to a.
- `unknown`: requests for c9, which no node serves, sent to a. This is one HTTP round trip and nothing else.

The control is `fleet serve DIR a a exit w0 … w(N-1)`, FLEET-REPLICATE's node writing N writes (docs/receipts/fleet-wal-tail.md).

The cost per request is the count of a run of 2000 requests minus a run of 1000, divided by 1000. Every process runs with `GOMAXPROCS=1`, and the counts are user-mode instructions. Two counts are used:

- **All processes** (`perf stat -e instructions:u`, children included). This is r1's method.
- **Per process**: `perf record -e instructions:u -c 200000 --call-graph fp --user-callchains` (`-c 2000000` for serve, whose run is short enough for the kernel's 500 samples per second to throttle a finer period). The samples are summed by pid and bucketed by their stacks (`/tmp/opencode/frsplit2.ts`). The buckets are:
  - sysmon: Go's monitor thread, busy while any thread blocks in a syscall;
  - sched: `runtime.schedule` and parking;
  - gc;
  - http: HTTP machinery with no node frame on the stack;
  - codec: the forward's encode, decode and answer text;
  - record: route, sweep and record reads;
  - work: everything else.

Every run here was complete: every request was answered as wanted. Host: the exe workbox, kernel 6.12.115, load 19 to 29 on 16 cores (other lanes), perf built from that kernel's source.

## r1 → r2, all processes

| Per request | r1 (`54b95b32c`, 6 s lease) | r2 (1.5 s lease) |
| --- | ---: | ---: |
| `local` | 1,219,754 | 506,948 (perf stat), 469,500 (per process, summed) |
| `forward` | 1,530,929 | 544,800 (per process, summed) |
| `unknown` (one HTTP round trip) | – | 61,600 |
| `serve` (control) | 225,984 | 221,342 (perf stat) |

The raw r2 counts, perf stat: local 459,864,045 and 966,812,092; serve 221,146,498 and 442,488,976.

Per process, summed over the processes:

| Mode | N | driver | a | b |
| --- | ---: | ---: | ---: | ---: |
| local | 1000 | 92,200,000 | 331,600,000 | 14,200,000 |
| local | 2000 | 176,300,000 | 699,400,000 | 31,800,000 |
| forward | 1000 | 56,000,000 | 249,500,000 | 186,100,000 |
| forward | 2000 | 110,600,000 | 547,800,000 | 378,000,000 |
| unknown | 1000 | 52,700,000 | 19,400,000 | 400,000 |
| unknown | 2000 | 98,300,000 | 35,100,000 | 700,000 |

What changed:

- Each owned cell's database stays open for as long as the node owns the cell at its epoch, up to `route.MaxOpenCells` (4) open, with the least recently used closed. The counted guard `OneOpenPerCell` holds 1 open per N writes to one cell. `NoWriteReachesASupersededEpoch` holds that a write never reaches the handle of an epoch the node lost.
- A cell's applied-ids set grows in place. It had been a `Map` value inside `Router`, so each write copied the whole set, and a write cost the size of the cell's history.

## The owner-served request against serve

The owner process (a), per request in `local`, against serve's process:

| Bucket | owner-served (a, local) | serve |
| --- | ---: | ---: |
| sysmon | 97,600 | 40,000 |
| sched | 52,600 | 20,000 |
| gc | 4,200 | 8,000 |
| http | 7,000 | 0 |
| record | 11,600 | (in work) |
| codec | 600 | 0 |
| work | 194,800 | 160,000 |
| **all** | **368,400** | **228,000** |

The target was an owner-served request at most 1.25× serve, that is 285,000 or less. It is 1.61×, so the target is **not met**. Without the runtime's wait (sysmon and sched) the ratio is 217,800 against 168,000, 1.30×.

Why (the call stacks are measured; the cause is inferred from them and from strace):

- **Durability is per request, not per batch.** serve is given all its writes at once, and it ships them as about one segment per 60 writes (strace: 5 segment links for 300 writes). A request answered one at a time must be durable before its answer, so it costs one segment put. In the owner's profile that put (`Holder.Put` → `PutSegment`) is 14.4% of a, about 52,000 per request.
- **The wait is time, not work.** Each put writes the file store's `.writes` counter with an fsync. strace counts 61 such fsyncs for 50 requests, about 12 ms each at this host's load. So a request takes about 40 ms. While a thread blocks in fsync, Go's sysmon and the idle scheduler run. That is the 150,000 of sysmon and sched, against 60,000 for serve, which barely waits.
- The SQLite commit (`DB.Exec`) is about 73,000 per request and the tail about 14,000. These are the same as serve's.

## The forward's extra cost

Per request, forward against local:

| | per request |
| --- | ---: |
| `forward`, all processes | 544,800 |
| `local`, all processes | 469,500 |
| extra | 75,300 |

The ingress b's own count per forward is 244,400. Split by its stacks:

- **network**: HTTP machinery 42,600. That is one HTTP round trip's client side; the owner's server side for the same round trip is 7,000. A whole round trip, client plus server, measured alone as `unknown`, is 61,600.
- **decode**: codec below 1,000 per request (no sample at this period).
- **record read**: 0 per forward. The route is cached, and the owner's record is read again only at its lease's deadline. The ingress showed no record samples.
- **runtime wait**: sysmon 19,600 and sched 46,400, while b waits for a's answer.
- **the rest**: 135,800 in the forward's own path (the poster task, its queue and the deadline), inferred from the stacks.

## Liveness under this load

The route case ran on the shared 1.5 s lease, 6 of 6 times, at load 24. The cost runs above are complete: neither node's lease ran out.

Before the fixes, an instrumented node measured `RenewLease` at p50 60–75 ms, p90 270–350 ms and max 1.27–1.56 s. Its renewal waited on the file store's lock: `FSLockFile` polled flock, and a node's own back-to-back segment puts, and another process's, took the lock before a polling waiter. r2 fixes that in two parts:

- In one process, `FSLockFile`'s callers take turns first come first served (`TestFSLockFileTakesTurns`: the waiter gets the lock after 1 release).
- Across processes, a waiter goes through a gate (`path.gate`), and its holder gets the lock after one release (`TestFSLockFileGateBound`).

The renewal itself never takes the node's write lock (`KeepsItsLease`: lock takes = writes begun).
