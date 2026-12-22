# fleet

A node of a fleet that shares one object store, by the ownership protocol of `modules/fleet` (models/fleet; wf10 FLEET-OWNERSHIP and FLEET-REPLICATE). Any node can serve the cell `c`, whose state is a SQLite database. The bucket decides which node does. Its record has an epoch and is claimed by compare-and-swap. A node lease is renewed every third of its time to live. A node rereads the record before every acknowledgement, and it self-fences (exit 3) when it is deposed or its lease runs out. Each write is one SQLite commit. Its pages, read from the write-ahead log's tail, are shipped as the write's segment before the reply. The reply runs only under the proof (`owner.Durable`).

| Package | What |
| --- | --- |
| `cmd/fleet` | `fleet serve`, `fleet resume`, `fleet node`, `fleet takeover`, `fleet replicate`, `fleet restart`, `fleet route`, `fleet remotecall` and `fleet pool` (the cases; `fleet callnode` is the node of remotecall and `fleet poolnode` a runner of the pool), `fleet trace`, and `fleet commits`, `fleet routecost`, `fleet callcost` and `fleet loadcost` (the cost controls; `commits` also checks the wal laws' reference log against SQLite). It is the only place that chooses the providers: the file store, the host's files, clock and network, SQLite, the local Runner and the pool's policy, and the memory store for `trace`. |
| `account` | The actor of the case `remote-call`: a cell's account as an Api, `Account` (`Deposit`, `Balance`) with its law `DepositAdds`. `account/accountapi` is its hub and `account/accountfleet` its fleet client, both by `ergo gen fleet account.Account`. |
| `memory` | `account.Account` in memory. |
| `local` | The node's database of its cell, `DIR/c.db`. It installs a restored base, commits a write, gives the write's pages from the log's tail, and checkpoints the log, which SQLite never does on its own (`wal_autocheckpoint 0`; the restart rule of `modules/fleet/wal`). |
| `session` | A node's hold on its cell, saved to its own disk after each write it ships, with the log's shipped cursor, so `resume` wakes as the process that saved it. |

## The case `takeover`

There are two node processes on one file-backed store (`modules/objstore/file`).

1. A serves `c` at epoch 1 and acknowledges `a1` and `a2`.
2. A is killed with SIGKILL. The signal goes to the group of the one process the case started.
3. B waits out A's lease and takes `c` over at epoch 2. Its base, and the database it installs, hold `a1 a2`. B acknowledges `b1` and `b2`.
4. A restarts with its old session and database. Its write `a3` lands in the epoch 1 prefix, which B's base superseded. The reread finds B's record, so nothing is acknowledged and A exits 3.
5. The chain of epoch 2 is installed as a database of its own, and every acknowledged write reads back from it.

## The case `kill-restore`

1. A serves `c` at epoch 1 and acknowledges 12 writes. Each is a row committed to its database and shipped as that commit's pages.
2. A is killed with SIGKILL right after the last acknowledgement. The signal goes only to the process the case started.
3. B takes `c` over at epoch 2 from the file store. It restores the epoch chain into its database and finds all 12 rows, in order, and SQLite's integrity check passes.

Twelve writes are past nine, so the case also holds the segments' zero-padded order.

## The case `restart`

`fleet restart store 60 20`: the log restarts many times under its node, which checkpoints past every 20 frames (`fleet serve --every 20`).

1. In the case's own process, 61 commits are folded tail by tail while the log is checkpointed as a node does it. The fold is the database file byte for byte, after six restarts. That is SQLite's own log read by `wal.Tail`: the check of the reference log that the wal laws read, and of its rule that a restart raises salt1 by one.
2. A acknowledges w1 to w19, checkpointing after w9 and w19. It commits w20 and is killed with SIGKILL before w20's put, so w20 is never acknowledged.
3. A resumes from its session, whose cursor is the end of w19's tail, and writes w21 to w39. w21's tail holds w20's pages too, so w20 survives in the bucket, unacknowledged. Then A commits w40 and checkpoints before w40's put: the log restarted past the shipped cursor, the tail is refused (`wal.Restarted`), and A fails w40 rather than ship a tail without it.
4. B takes `c` over and finds w1 to w39, w20 among them, and not w40. Its database is whole.

An unacknowledged write may survive or not. Either is safe, because only an acknowledged write is promised.

## The case `route`

Any node serves any cell (`modules/fleet/route`). `fleet node STORE NAME DIR CELL...` is a node of six cells, `c1` to `c6`: it claims and restores each CELL, publishes its address in the store, and serves `POST /request` (a client's "ID CELL") and `POST /forward` (another ingress's forward). Each cell is a database of its own, `DIR/<cell>/c.db`. One task of the node holds the open databases, at most `route.MaxOpenCells`, each open while the node owns its cell at that epoch, and it checkpoints a cell's log past 1000 frames, as `fleet serve` does. The renewer is a task of its own that never takes the write lock, so the node keeps the fleet's 1.5 s lease while its writes wait on their store.

1. Three node processes share one file store: a serves `c1 c2`, b `c3 c4`, c `c5 c6`.
2. Every node is sent a request for every cell. Each is applied by the cell's owner, the other two forwarding it there. A request for `c9` is `unknown cell c9`.
3. b is killed with SIGKILL, the signal to the group of the one process the case started. A request for `c3` or `c4` finds nothing accepting b's connection, waits for b's lease deadline, and its ingress claims the cell from the chain (a at epoch 2).
4. Every request of step 2 is sent again with its id to a and c, b's cells' included, and is answered "already applied by its id". Each live node is sent a new request for every cell.
5. Each cell's chain is installed as a database of its own, its rows read back and its integrity checked. The writes of each request id are counted in the chains, where each segment carries its id: 30 of 30 are applied exactly once.

Every request of the case is idempotent, so the applied-ids set is what step 4 checks across b's death.

## The case `remote-call`

A call of an actor in another cell is the same typed call as a local one (`modules/fleet/remote`). `fleet callnode STORE NAME HOLD` is a node that owns the cell `acct`: it claims it, keeps its lease, publishes its address, and answers `POST /call` through `accountfleet.Serve` on an account in memory. With `HOLD` n, it runs the n-th call and never replies. The case process is the caller, and `deposit` is its one call site: it matches the whole row and gives a typed decision (`Settled`, `Retry` or `Reconcile`).

1. The call site deposits 5 locally, on an account in this process, and then 5 at b, over HTTP. Both are answered.
2. b runs the deposit of 7 and holds its reply. It is killed with SIGKILL between the send and the reply. The call ends `OutcomeUnknown`, and the caller decides to reconcile before any retry.
3. The reconcile reads the balance at the cell's owner. b is dead and nothing accepts the connection, so the read is `PeerUnreachable`: it did not run, so it is retried.
4. b2 starts, waits out b's lease and claims `acct` at epoch 2. The read is answered (0: b's account died with its memory), and the caller's new deposit of 7 is answered.

The case `remote-call-framed` runs the same steps, with the same output, over the framed TCP link (`fleet remotecall STORE framed`; `fleet callnode … framed` answers through `tcp.Serve`): the deposit of 7 in flight when b's connection breaks ends `OutcomeUnknown`, and the read of the dead owner, whose socket nothing accepts, is `PeerUnreachable`.

`testdata/gate.sh` holds the type rule: a caller whose row leaves out the two failures does not check (`sh examples/fleet/testdata/gate.sh ERGO` from the repository's root).

## The case `pool`

Elastic capacity (`modules/fleet/pool`) on the local Runner (`modules/infra/local`). `fleet pool STORE LOGS` runs the pool as a task of the case's process. Its runners are processes of this binary, `fleet poolnode STORE NAME DIR POOL`: a node of the case route's six cells with no cell at its start, which writes its load record, serves `POST /seal`, and calls the pool's `POST /ready` once it serves. It keeps a 6 s lease (`poolNodeConfig`), and its load record on a path of its own (`pool.Keep`). Their output is in LOGS. The policy is data in `main.ergo` (`poolPolicy`): Min 1, Max 3, PerRunner 2, IdleAfter 8 s; the pool looks every 250 ms.

1. The pool starts its Min runner, n1.
2. Load rises: n1 is sent requests for three new cells, claims them, and its next load record holds three busy cells, more than PerRunner, so the pool starts n2. n2 is sent requests for two more cells, so the pool starts n3, at Max. n3 is sent the sixth cell's. The cells are spread over the three.
3. Every runner is sent a request for every cell, each applied by the cell's owner.
4. Load stops. Each runner idles past IdleAfter. The pool seals the newest runner's cells (n3: c6), stops it, then n2 (c4 c5), and holds at Min.
5. The case ends the pool's loop. n1 is sent every request again, each answered "already applied by its id", and a new request for every cell: it claims the handed-off cells at epoch 2.
6. Each cell's chain is read back, and every request id is counted in the chains, as in the case route: 30 of 30 are applied exactly once. No request was refused.

A runner that ends by itself (its lease ran out) fails the case at once, and however the case ends it stops its runners: it never waits for an event that cannot come.

All seven cases wait on events only: a line on a node's output, an HTTP response, a node's ready call, the pool's starts, seals and stops, or a process's exit. They run under the harness's memory limit, which the node processes inherit.

## Cost

`fleet commits DIR N plain|tail` commits N rows to a fresh database. With `plain` it does nothing else, on SQLite's defaults (its own checkpoints). With `tail` it also reads each commit's pages from the log's tail, encodes them, and checkpoints as a node does. `fleet serve` adds the bucket: the put, the reread, the session save and the reply. Each cost per write is the instruction count (`perf stat -e instructions:u`, `GOMAXPROCS=1`) of a run of 2000 writes minus a run of 1000, divided by 1000. The method, the before and after, and where the old tail's cost went are in [docs/receipts/fleet-wal-tail.md](../../docs/receipts/fleet-wal-tail.md). These numbers were measured at FLEET-REPLICATE r2:

| Per committed write | Instructions | Over plain |
| --- | ---: | ---: |
| `commits plain`: a SQLite commit, nothing else | 76,405 | 1.00× |
| `commits tail`: the commit, its log's tail, the encoded pages, the checkpoints | 90,243 | 1.18× |
| `serve`: the above, the segment put, the reread, the session save and the reply, on the file store | 225,984 | 2.96× |

Above the tail, `serve` spends 135,741 instructions a write, almost all of it in system calls and the Go runtime around them (71% of a flat profile's samples), not in the protocol's code (owner, bucket and session together are under 4%). The calls of one write (strace) are:

| Step | System calls | fsync |
| --- | ---: | ---: |
| commit | 10 | 0 |
| tail | 9 | 0 |
| segment put on the file store (lock, counter, temporary, rename, link) | 42 | 2 |
| reread of the record | 9 | 0 |
| session save (temporary and rename) | 13 | 1 |
| reply | 1 | 0 |

About 96 more are scheduler wake-ups (futex) around the fsyncs. This round reports this cost and does not cut it.

### A remote call

`fleet callcost STORE N` starts b and deposits 1, N times, through `accountfleet.Remote` over HTTP. Its Go floor is `benchmarks/rivals/go/fleet/netrpc`: the same Deposit between two processes, over Go's `net/rpc` (`netrpc rpc N`), and over `net/http` with `encoding/json` on the remote link's wire shape (`netrpc http N`). The method is the one above, with both processes counted (perf follows the child): `perf stat -e instructions:u`, `GOMAXPROCS=1`, a run of 2000 calls minus a run of 1000, divided by 1000, the median of three. Measured at FLEET-REMOTE-CALL r1:

| Per remote call | Instructions | Over net/rpc |
| --- | ---: | ---: |
| Go `net/rpc` (gob on one connection), the floor | 40,884 | 1.00× |
| the fleet client over HTTP and JSON (`fleet callcost`) | 119,766 | 2.93× |
| Go `net/http` and `encoding/json`, the same wire | 142,323 | 3.48× |

The fleet client is 0.84× of Go on its own wire, so the extra cost is in the transport, not in the lowering. HTTP/1.1 builds and parses headers for every call, and the server starts a task and a response writer for each request. net/rpc writes gob frames on one stream.

`fleet callcost STORE N framed [K]` makes the same calls over `modules/fleet/tcp`, the framed link: one connection per peer, each call a length-prefixed frame with its request id. K callers (default 1) call at once over the one connection; the owner runs up to 64 of a connection's calls at once and answers each when it ends. The payload is `modules/fleet/wire`, the binary form of the codec the compiler derives from the operation type; the HTTP link carries the same payload. Measured at FLEET-REMOTE-FRAMED r2 with the method above, in one session. Go `net/rpc`'s 64 is `netrpc rpc N 64`, 64 goroutines on one client. Bytes are what both processes write to their sockets per call (strace, 200 calls minus 100, over 100):

| Per remote call | Instructions | Over net/rpc | Bytes |
| --- | ---: | ---: | ---: |
| Go `net/rpc`, one caller | 39,968 | 1.00× | 57 |
| the fleet client over framed TCP, one caller | 36,641 | 0.92× | 40 |
| Go `net/rpc`, 64 callers | 33,489 | 1.00× | 57 |
| the fleet client over framed TCP, 64 callers | 25,381 | 0.76× | 39 |
| the fleet client over HTTP, one caller | 120,930 | 3.03× | 250 |

At r1 the framed link cost 37,245 with JSON and 110 bytes, and the owner ran a connection's calls in order. A call's frame and its reply's are now 19 bytes each, header included (net/rpc: 27 and 27, after a type preamble of 155): one version byte, then each tag and key of the operation type as one byte from a table the generator writes (`wireNames`), and small integers as one byte. With 64 callers, the client's writer puts every frame queued when it runs into one write, so a call costs fewer system calls. The owner's reply writes are still one per call. Two builds whose payload versions differ cannot call each other: the owner answers the call unreadable and runs nothing. Rolling upgrades with additive fields are FLEET-WIRE-COMPAT.

The load record (FLEET-POOL r2, after routing r2: the renewal is `route.RenewDue`, one compare-and-swap of the lease off the write lock, every 500 ms): `fleet loadcost STORE renew|report N` renews a node's lease N times on the file store, alone (renew) or each time followed by its load record's write (report), as a node that served since its last renewal does. Measured as above (`GOMAXPROCS=1`, 2000 runs minus 1000, over 1000):

| Per renewal | Instructions | Puts |
| --- | ---: | ---: |
| `renew`: the lease's renewal | 68,120 | 1 |
| `report`: the renewal and the load record | 131,642 | 2 |
| a renewal of an idle node (no request since the last) | 68,120 | 1 |

So a renewal after a served request costs 63,522 instructions and one conditional put more, about a second renewal, and an idle node's renewal costs nothing more. It is at most one put a renewal however many requests the node served (r1, with a 2 s renewal that also read every held record: 70,883).

## Conformance

`sh examples/fleet/testdata/conform.sh FLEET ERGO N` is CodeConformsToModel. Run it from the repository's root, with `FLEET` built by `ergo build -o FLEET ./cmd/fleet` in this folder.

For each seed from 1 to N, `fleet trace SEED` runs the seed's schedule on the memory store with a virtual clock. The schedule is the code's own steps: reads, claims, restores, the four steps of a write, renewals, crashes, restarts, the clock passing a third of the lease, and a node's pause past its lease. The node prints the trace in models/fleet's vocabulary, through `owner`'s abstraction (`modules/fleet/owner/trace.ergo`). Then `ergo conform models/fleet --machine Design` decides whether the trace is a behaviour of the design, with the design's always laws checked on every state that explains it.

`fleet trace SEED route` does the same for the ingress, through `route`'s abstraction (`modules/fleet/route/explore.ergo`): three nodes, one cell, sends and idempotent retries, routing, the wire, rechecks, crashes, pauses and the clock, decided by `ergo conform models/fleet --machine RouteDesign`. `fleet trace SEED pool` does it for the pool, through `pool`'s abstraction (`modules/fleet/pool/trace.ergo`): the laws' schedule (Look, Decide, Start, MarkSealed, Stop, `owner.SealAll` and the load records on the memory Runner and store), decided by `ergo conform models/fleet --machine PoolDesign`. The script checks the three machines and counts, per machine, the seeds in which each signal was never taken.

A failing seed prints the seed, its trace and the replay command. The check runs through the CLI because models/fleet is a model folder with no module, so no package can import its machine. X-CONFORM generalizes this check.
