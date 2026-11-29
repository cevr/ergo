# fleet

An Ergo module of this repository (`modules/`): actor ownership on a fleet of nodes that share one object store, with no leader, no membership list and no Kubernetes (wf10 FLEET-OWNERSHIP), and the replication of each cell's SQLite database to that store by epoch (wf10 FLEET-REPLICATE). It is the code of models/fleet.

| Package | What |
| --- | --- |
| `fleet/owner` | The protocol. `Ownership` is the bucket as the protocol uses it: records, leases, epoch prefixes, with the conditional writes `Claim` and `PutLease`. On top of it: `Start`, `Renew`, `Read`, `Claim`, `Restore` (with `Serve`, all three), `Accept`, `Put`, `Reread` and `Ack` (with `Commit`, all four, in that order), `Chain` and `Fence`. A write's bytes are the pages its commit wrote (`Pages`); a base is the chain folded (`Fold`), so a restore reads one base and one epoch's segments. `Durable` is the acknowledgement gate as a type rule. Time comes through `time.Clock`. The package doc settles the model's open points: many cells per lease, clock skew and fencing margins, and segment order. |
| `fleet/bucket` | `Ownership` on any `objstore.Store`. Its laws run over the memory store. |
| `fleet/wal` | `Tail`: the pages a SQLite commit wrote, read from the frames of its write-ahead log past a cursor, salts and checksums checked as SQLite's recovery checks them. |

## What is shipped: pages, read from the log

A cell's write is one SQLite commit. Right after it, before the next transaction begins, the node reads the log's tail (`wal.Tail`): the frames from the end of the last commit it read to the new commit frame. It ships the pages of those frames, the newest of each, with the database's size after the commit (`owner.Pages`), as the write's segment, `cells/<cell>/e<epoch>/s<slot>`, with the slot zero-padded. A new owner restores the record's epoch chain, folds its pages into one base, writes the base into its own prefix first, and installs the base as its database file.

It ships pages, not raw frames. The restorer writes a database file, page by page. A frame's salts and checksums belong to one life of one log, and that life ends with its node. The log is the source because a commit's frames are exactly the pages the commit changed, so the node computes no difference and reads no page the commit did not write.

## The acknowledgement gate, a type rule

`owner.Durable` is an operation type with an unexported operation, so no other package implements it. The only place that binds it is `owner.Ack`, and only for a write that `Reread` confirmed after `Put`. A reply that can reveal a committed write reads it through `Durable.Covered()`, so the reply needs `Durable` in its row. A handler that answers before the proof does not check: S102, "this call requires owner.Durable, which is not in the capability row of function handle and no with provides it". The row is `testdata/answerearly`, run by `sh modules/fleet/testdata/gate.sh ERGO` from the repository's root. It adds no built-in. It is an ordinary capability row plus construction authority.

## Laws

These are on `Ownership` and named as models/fleet's. Each runs a schedule drawn from its seed over two nodes, one cell and a `time.Manual`. A schedule's signals are the nodes' steps, crashes, renewals, restarts, the clock, and a node's pause past its lease.

- `OneWriterPerEpoch`, `AckedWriteSurvives`, `StaleOwnerNeverAcks` and `EpochOnlyRises` are checked after every step. In `AckedWriteSurvives`, each acknowledged write's own page must be in the chain's folded pages with its bytes, as well as its id.
- `TakenOverWithin` is checked at a drawn cut. Each node's read, claim and restore run on a replay of their own.
- `RenewalDeposes`: after a renewal, the node holds no cell whose record is not its own.
- `SegmentsInSlotOrder`: `Prefix` gives 10 to 29 segments in slot order.

There are two more laws. On `Durable`, `AckRepliesOnceUnderItsProof` checks that the reply sees the confirmed write at its epoch and that a second Ack replies nothing. In `pages.ergo`, `FoldKeepsTheLastWrite` checks the fold.

The trace conformance to models/fleet's `Design` is `examples/fleet/testdata/conform.sh` (examples/fleet README, Conformance). The mutant ledger is `testdata/mutants.json`.
