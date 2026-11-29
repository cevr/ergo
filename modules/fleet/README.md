# fleet

An Ergo module of this repository (`modules/`): actor ownership on a fleet of nodes that share one object store, with no leader, no membership list and no Kubernetes (wf10 FLEET-OWNERSHIP). It is the code of models/fleet.

| Package | What |
| --- | --- |
| `fleet/owner` | The protocol. `Ownership` is the bucket as the protocol uses it: records, leases, epoch prefixes, with the conditional writes `Claim` and `PutLease`. On top of it: `Start`, `Renew`, `Read`, `Claim`, `Restore` (with `Serve`, all three), `Accept`, `Put`, `Reread` and `Ack` (with `Commit`, all four, in that order), `Chain` and `Fence`. Time comes through `time.Clock`. The package doc settles the model's open points: many cells per lease, clock skew and fencing margins, and segment order. |
| `fleet/bucket` | `Ownership` on any `objstore.Store`. Its laws run over the memory store. |

## Laws

These are on `Ownership` and named as models/fleet's. Each runs a schedule drawn from its seed over two nodes, one cell and a `time.Manual`. A schedule's signals are the nodes' steps, crashes, renewals, restarts, the clock, and a node's pause past its lease.

- `OneWriterPerEpoch`, `AckedWriteSurvives`, `StaleOwnerNeverAcks` and `EpochOnlyRises` are checked after every step.
- `TakenOverWithin` is checked at a drawn cut. Each node's read, claim and restore run on a replay of their own.
- `RenewalDeposes`: after a renewal, the node holds no cell whose record is not its own.

The trace conformance to models/fleet's `Design` is `examples/fleet/testdata/conform.sh` (examples/fleet README, Conformance). The mutant ledger is `testdata/mutants.json`.
