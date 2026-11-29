# fleet

A node of a fleet that shares one object store, by the ownership protocol of `modules/fleet` (models/fleet; wf10 FLEET-OWNERSHIP). Any node can serve the cell `c`. The bucket decides which one does: an ownership record with an epoch, claimed by compare-and-swap; a node lease renewed every third of its time to live; a reread of the record before every acknowledgement; and a self-fence (exit 3) when the node is deposed or its lease runs out.

| Package | What |
| --- | --- |
| `cmd/fleet` | `fleet serve`, `fleet resume`, `fleet takeover` (the case), `fleet trace`. It is the only place that chooses the providers: the file store, the host's clock, the memory store for `trace`. |
| `session` | A node's hold on its cell, saved to its own disk after each acknowledgement, so `resume` wakes as the process that saved it. |

## The case `takeover`

There are two node processes on one file-backed store (`modules/objstore/file`).

1. A serves `c` at epoch 1 and acknowledges `a1` and `a2`.
2. A is killed with SIGKILL. The signal goes to the group of the one process the case started.
3. B waits out A's lease, takes `c` over at epoch 2 with `a1 a2` in its base, and acknowledges `b1` and `b2`.
4. A restarts with its old session. Its write `a3` lands in the epoch 1 prefix, which B's base superseded. The reread finds B's record, so nothing is acknowledged and A exits 3.
5. Every acknowledged write reads back in the chain of epoch 2.

The case waits on events only: a line on a node's output, or a process's exit. It runs under the harness's memory limit, which the node processes inherit.

## Conformance

`sh examples/fleet/testdata/conform.sh FLEET ERGO N` is CodeConformsToModel. Run it from the repository's root, with `FLEET` built by `ergo build -o FLEET ./cmd/fleet` in this folder.

For each seed from 1 to N, `fleet trace SEED` runs the seed's schedule on the memory store with a virtual clock. The schedule is the code's own steps: reads, claims, restores, the four steps of a write, renewals, crashes, restarts, the clock passing a third of the lease, and a node's pause past its lease. The node prints the trace in models/fleet's vocabulary, through `owner`'s abstraction (`modules/fleet/owner/trace.ergo`). Then `ergo conform models/fleet --machine Design` decides whether the trace is a behaviour of the design, with the design's always laws checked on every state that explains it.

A failing seed prints the seed, its trace and the replay command. The check runs through the CLI because models/fleet is a model folder with no module, so no package can import its machine. X-CONFORM generalizes this check.
