# fleet

An Ergo module of this repository (`modules/`): actor ownership on a fleet of nodes that share one object store, with no leader, no membership list and no Kubernetes (wf10 FLEET-OWNERSHIP), and the replication of each cell's SQLite database to that store by epoch (wf10 FLEET-REPLICATE). It is the code of models/fleet.

| Package | What |
| --- | --- |
| `fleet/owner` | The protocol. `Ownership` is the bucket as the protocol uses it: records, leases, epoch prefixes, with the conditional writes `Claim` and `PutLease`. On top of it: `Start`, `Renew`, `Read`, `Claim`, `Restore` (with `Serve`, all three), `Accept`, `Put`, `Reread` and `Ack` (with `Commit`, all four, in that order), `Chain` and `Fence`. `Seal` and `SealAll` hand a cell off: the record is rewritten to name `SealedInc` at the sealer's epoch, so it is claimable at once, at the next epoch, and the sealer drops the cell; a write in flight refuses the seal. A write's bytes are the pages its commit wrote (`Pages`); a base is the chain folded (`Fold`), so a restore reads one base and one epoch's segments. `Durable` is the acknowledgement gate as a type rule. Time comes through `time.Clock`. The package doc settles the model's open points: many cells per lease, clock skew and fencing margins, and segment order. |
| `fleet/bucket` | `Ownership` on any `objstore.Store`. Its laws run over the memory store. |
| `fleet/route` | The ingress (wf10 FLEET-ROUTE; models/fleet `RouteDesign`): any node serves any cell. `Route` sends a request Local, Claimed, Via the owner (a route cached until the owner's lease deadline) or NoOwner. `Forward` sends a `Request` to its owner over `Peers` and waits until that deadline, where it rechecks the lease (`Lapsed`). `Admit` and `Settle` are the owner's steps: dedupe by id, then the four steps of a write. The client gets an `Outcome`: `Applied{By, Epoch, Deduped}`, `Refused{Forwards}` (at most `MaxForwards`, a bound in events), `UnknownCell{Cell}` or `Unknown{Owner}`. `Node` is a node's shared state: its holder and router behind the write lock (`Locked`), and its lease, which only the renewal path writes (`RenewDue`, `Renewer`). `Cells` is the table of the cell databases a node keeps open, at most `MaxOpenCells`. |
| `fleet/remote` | The remote call (wf10 FLEET-REMOTE-CALL; models/fleet `CallDesign`): a call of an Api's operation on an actor in another cell, made through the fleet client `ergo gen fleet` writes (docs/spec/api.md). `Call` is a resource that `Send` consumes. `Link` carries a call to the owner of its cell: `Loopback` in memory, under a `Fault`, and `HTTP` through the bucket (the record names the owner, `route.Publish` its address, `POST /call`). A call ends answered, `PeerUnreachable` (provably not delivered, so not run) or `OutcomeUnknown` (sent, not answered, may have run). `ReadCall` and `ReplyText` are the owner's side. |
| `fleet/pool` | Elastic capacity (wf10 FLEET-POOL; models/fleet `PoolDesign`), FLAME's pool on `infra.Runner`, so a cloud is a provider, never a requirement. Each node writes its load record (`Load` at `load/<node>`: incarnation, requests served, cells held, when it last served) on its own path beside the renewal (`Keep`, `Reporter`), once a period after it served. `Look` drops the runners the provider reports ended, reads the records and takes one `Decision` by the `Policy` (declared data: `Min`, `Max`, `PerRunner`, `IdleAfter`): stop a sealed runner, start one under `Want`, seal the newest runner once it is idle and the others still cover `Want`, or hold. `Start`, `MarkSealed` and `Stop` act on it. |
| `fleet/wal` | `Tail`: the pages the commits past a cursor wrote, read from the write-ahead log's frames up to the last frame its index (`-shm`) names, each frame once. `Shipped`: the cursor a node keeps after a put, and when it checkpoints. Its laws read a reference log in SQLite's format, across many restarts. |

## What is shipped: pages, read from the log

A cell's write is one SQLite commit. Right after it, the node reads the log's tail (`wal.Tail`): the frames from its shipped cursor to the last frame of the last commit, as the index names it. After a crash between a commit and its put, the next tail holds both commits. It ships the pages of those frames, the newest of each, with the database's size after the commit (`owner.Pages`), as the write's segment, `cells/<cell>/e<epoch>/s<slot>`, with the slot zero-padded. A new owner restores the record's epoch chain, folds its pages into one base, writes the base into its own prefix first, and installs the base as its database file.

It ships pages, not raw frames. The restorer writes a database file, page by page. A frame's salts and checksums belong to one life of one log, and that life ends with its node. The log is the source because a commit's frames are exactly the pages the commit changed, so the node computes no difference and reads no page the commit did not write.

## The restart rule

SQLite restarts its log (new salts, frames from the first again) only when a writer begins and every frame is already in the database file. Only a checkpoint puts frames there. A checkpoint of a frame the node has not shipped moves that page out of reach of every later tail, and the next segment would lack it. That is a lost-write path, so:

- SQLite never checkpoints on its own (`wal_autocheckpoint 0`, examples/fleet/local).
- The node checkpoints (TRUNCATE) only after a put's answer, when its cursor is past its size (`wal.Shipped`). It first saves the cursor at Frame -1, meaning that log, all shipped.
- A tail from that cursor reads from the first frame of the same log, if the checkpoint never ran, or of the one life after it, whose salt1 is one more (SQLite's `walRestartHdr`).
- Any other log has restarted past frames this node never shipped. The tail is `Restarted`, and the node fails the write, unshipped and unacknowledged. It never reads the new log from its start.
- Closing the database checkpoints it, so a node closes it only with its tail shipped. A node that dies does not close it.

models/fleet states the rule (`Node.Tail`, the fault machine `CheckpointBeforePut`). `wal`'s laws `TailShipsEveryCommitAcrossRestarts` and `TailRefusesARestartPastItsCursor` check it on a reference log. The case `restart` (examples/fleet) checks it on SQLite itself.

## The acknowledgement gate, a type rule

`owner.Durable` is an operation type with an unexported operation, so no other package implements it. The only place that binds it is `owner.Ack`, and only for a write that `Reread` confirmed after `Put`. A reply that can reveal a committed write reads it through `Durable.Covered()`, so the reply needs `Durable` in its row. A handler that answers before the proof does not check: S102, "this call requires owner.Durable, which is not in the capability row of function handle and no with provides it". The row is `testdata/answerearly`, run by `sh modules/fleet/testdata/gate.sh ERGO` from the repository's root. It adds no built-in. It is an ordinary capability row plus construction authority.

## A request is never sent twice, a type rule

`route.Request` is a resource (`implements Closer`, unexported fields), and only `route.Receive` makes one. `route.Forward(r own Request, …)` consumes it. An ingress that sends it again, say after a forward that ended without the owner's answer, does not check: S108, "r was handed off … (Forward takes r) and cannot be used after that". The row is `testdata/replay`, run by the same `gate.sh`. `Peers` has an unexported operation, so no other package posts a message: a request reaches the wire only through `Forward`. A forward gives its request back (`Back`) only when the owner proved it did not apply it: it answered Declined (it does not hold the cell, so it put nothing), or nothing accepted the connection (NotSent; the ingress then waits for the owner's lease deadline, so the route is rechecked). An owner whose write was fenced after its put answers Unsure, and a forward unanswered at a lapsed deadline ends the same way: `Unknown`, and the client decides.

## A remote call is a typed call, sent once

An Api declared once is called locally or across cells by the same call site: `accountfleet.Local(provider)` and `accountfleet.Remote(link, cell)` are one `Client`, and `client.Deposit(n)` is the call. A remote call's row is the operation's row plus exactly `remote.PeerUnreachable | remote.OutcomeUnknown`, so a caller that ignores them does not check (S101, `examples/fleet/testdata/gate.sh`). `remote.Send(c own Call, link)` consumes its call, and a link carries a call at most once. A retry is never the transport's: the caller matches one of the two failures and decides. `PeerUnreachable` proves the call did not run: nothing accepted the connection, no node owns the cell, or the owner declined it or could not read it. So after it, a retry is safe. After `OutcomeUnknown` the operation may have run, so the caller reconciles first.

models/fleet's `CallDesign` proves the rules: `AppliedAtMostOncePerSend`, `UnreachableNeverApplied`, `AnsweredWasApplied` and `CallResolves`. Its fault machines `KeptRequest` and `BreakAsUnreachable` break them. In the code, `Link.CarriesOnce` runs under every `Fault` of `Loopback` and under `HTTP` with no owner (tests.ergo). Each generated client's law `Agrees` holds local and remote calls to one outcome, modulo the two failures, each with the provider's runs the model allows. The case `remote-call` (examples/fleet) kills the owner between the send and the reply.

## The applied-ids set

An idempotent request is deduplicated by its id at the cell's owner (`route.Admit`). The set is the ids of the writes in the cell's chain. Each segment carries its write's id in the same object as its pages, so an id is in the set exactly when its write is durable, and it moves with the cell, in the base the next owner restores. The `Router` mirrors it per cell it serves: `Restored` seeds it from the base's ids, and `Settle` adds each id it acknowledges. It is bounded: `owner.Restore` keeps the newest `owner.KeptIds` (4096) ids in a base, and an epoch adds one id per segment. A client retries an idempotent request within KeptIds writes of its cell.

## Renewal is a path of its own

A write holds the node's write lock for as long as its store takes: the commit's sync, the segment's put and the reread. The renewal never takes that lock. It is one compare-and-swap of the lease object against the lease the node last wrote (`owner.RenewLease`). It needs the bucket, the clock and the node's lease cell, and no cell and no record. The write path reads the latest lease from that cell when it takes the lock (`Locked`). The renewer renews every third of the time to live at a fixed rate, so a slow renewal starts the next one sooner. The lease runs out only when one renewal's store write takes the whole time to live.

models/fleet's `RenewDesign` proves the rule: a due renewal is made whatever the writes do (`KeepsItsLease`). The fault machine `RenewalBehindWriteLock` breaks it. In the code, the law `KeepsItsLease(seed)` runs writes that hold the lock for up to 20 events, five times the lease, with a renewal each third. The lease stays live, and the lock's takes equal the writes begun, so the renewal path took the lock no time.

## Open cell databases

A node keeps the database of each cell it owns open for as long as it owns the cell at that epoch. `Cells` decides how a write reaches it: `Reuse` the open handle of its epoch, `OpenFile` again after the least recently used handle closes (at most `MaxOpenCells`, declared data), or `Superseded`, when the file is of another epoch or of a cell the node lost. `Installed` closes a handle of an older epoch first, and `Lost` closes the handle when the node loses the cell. The laws are `NoWriteReachesASupersededEpoch` (seeded, over six cells) and `OneOpenPerCell`, the counted guard: N writes to one cell open its database once.

## Laws

These are on `Ownership` and named as models/fleet's. Each runs a schedule drawn from its seed over two nodes, one cell and a `time.Manual`. A schedule's signals are the nodes' steps, crashes, renewals, restarts, the clock, and a node's pause past its lease.

- `OneWriterPerEpoch`, `AckedWriteSurvives`, `StaleOwnerNeverAcks` and `EpochOnlyRises` are checked after every step. In `AckedWriteSurvives`, each acknowledged write's own page must be in the chain's folded pages with its bytes, as well as its id.
- `TakenOverWithin` is checked at a drawn cut. Each node's read, claim and restore run on a replay of their own.
- `RenewalDeposes`: after a renewal, the node holds no cell whose record is not its own.
- `SegmentsInSlotOrder`: `Prefix` gives 10 to 29 segments in slot order.

There are two more laws. On `Durable`, `AckRepliesOnceUnderItsProof` checks that the reply sees the confirmed write at its epoch and that a second Ack replies nothing. In `pages.ergo`, `FoldKeepsTheLastWrite` checks the fold.

In `route`, `AppliedAtMostOnce` and `AnsweredOrRefused` run a schedule drawn from the seed over three nodes, one cell, one request id and a `time.Manual`: sends and idempotent retries, routing, the wire's deliver, reply and answer, the rechecks, crashes, pauses and the clock. The first is checked after every step: the cell's chain holds the request's write at most once. The second is checked after the fair steps drain: the client has an outcome. The walk takes `OnAnswer` and `OnDeadline`, the steps `Forward` takes.

In `pool`, `PoolWithinMax`, `PoolKeepsMin`, `StoppedOwnsNothing` (with NoThrash), `SealedNeverWritten` and `NoFlap` (no start follows a seal while the load did not rise) run a schedule drawn from the seed: a pool of Min 1 and Max 2 runners on the memory `Runner`, three cells, the ownership protocol and the load records on one memory store, and a `time.Manual`. Its signals are the pool's looks (each one decision, done), a client's request for a cell to a live node (which claims it when no live node owns it), the write's put, reread and acknowledgement, a second passing (every live node renews), and one crash. After the schedule, fair looks and seconds bring the pool back to Min. `SealedNeverWritten` also checks that a sealed cell is claimed at the epoch after its seal. `DecideStaysWithinMax`, `DecideKeepsMin` and `DecideStopsOnlySealed` check `Decide` on any input; `ServedOnlyRises` and `ReportThenRead` the load record.

## The load record and the seal

The pool reads one record per node, `load/<node>`, and no membership. A node writes it at its start and then on a path of its own (`Reporter`, run beside `route.Renewer` by `Keep`), at most once a period and only after it served a request, so an idle node adds no put. A load write never delays a renewal (`LoadNeverDelaysTheLease`): round 2 wrote it after each renewal in one loop, and at load 38 a runner's lease ran out behind it. The lease (`owner.Lease`, the fence's record) carries none of it. A runner is idle once its record's last served time is `IdleAfter` old.

Scaling down is a seal, then a stop. The pool asks the newest runner's node to seal its cells (`owner.SealAll`, under the node's lock, so no write is in flight); each record then names `owner.SealedInc`, which no lease has, so the next request's ingress claims the cell at once, at the next epoch, and restores its chain. The sealer never writes the cell again: it holds it no more, and a reread would fence it. Only then does the pool stop the runner, which owns no cell.

The trace conformance to models/fleet's `Design`, `RouteDesign` and `PoolDesign` is `examples/fleet/testdata/conform.sh` (examples/fleet README, Conformance). The mutant ledger is `testdata/mutants.json`.
