# fleet

A node of a fleet that shares one object store, by the ownership protocol of `modules/fleet` (models/fleet; wf10 FLEET-OWNERSHIP and FLEET-REPLICATE). Any node can serve the cell `c`, whose state is a SQLite database. The bucket decides which node does. Its record has an epoch and is claimed by compare-and-swap. A node lease is renewed every third of its time to live. A node rereads the record before every acknowledgement, and it self-fences (exit 3) when it is deposed or its lease runs out. Each write is one SQLite commit. Its pages, read from the write-ahead log's tail, are shipped as the write's segment before the reply. The reply runs only under the proof (`owner.Durable`).

| Package | What |
| --- | --- |
| `cmd/fleet` | `fleet serve`, `fleet resume`, `fleet takeover` and `fleet replicate` (the cases), `fleet trace`, and `fleet commits` (the cost control). It is the only place that chooses the providers: the file store, the host's files and clock, SQLite, and the memory store for `trace`. |
| `local` | The node's database of its cell, `DIR/c.db`. It installs a restored base, commits a write, and gives the write's pages from the log's tail. |
| `session` | A node's hold on its cell, saved to its own disk before each write it ships, so `resume` wakes as the process that saved it. |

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

Both cases wait on events only: a line on a node's output, or a process's exit. They run under the harness's memory limit, which the node processes inherit.

## Cost

`fleet commits DIR N plain|tail` commits N rows to a fresh database. With `plain` it does nothing else. With `tail` it also reads each commit's pages from the log's tail and encodes them. `fleet serve` adds the bucket: the put, the reread and the reply. Each cost per write is the instruction count (`perf stat -e instructions:u`) of a run of 2000 writes minus a run of 1000, divided by 1000. It was measured once, on the workbox at FLEET-REPLICATE r1; the floor rule judges it later.

| Per committed write | Instructions | Over plain |
| --- | ---: | ---: |
| `commits plain`: a SQLite commit, nothing else | 72,406 | 1.00× |
| `commits tail`: the commit, its log's tail, the encoded pages | 154,129 | 2.13× |
| `serve`: the above, the session save, the segment put, the reread and the reply, on the file store | 395,860 | 5.47× |

The counts are 156,285,512 − 83,879,776 (plain), 300,730,561 − 146,601,371 (tail) and 736,201,043 − 340,340,841 (serve), each divided by 1000. The tail costs about as much as the commit itself. That is the mapping of the log, the checksum of each frame, and the copies of the pages into the segment. It is the first place to look when the floor rule judges this.

## Conformance

`sh examples/fleet/testdata/conform.sh FLEET ERGO N` is CodeConformsToModel. Run it from the repository's root, with `FLEET` built by `ergo build -o FLEET ./cmd/fleet` in this folder.

For each seed from 1 to N, `fleet trace SEED` runs the seed's schedule on the memory store with a virtual clock. The schedule is the code's own steps: reads, claims, restores, the four steps of a write, renewals, crashes, restarts, the clock passing a third of the lease, and a node's pause past its lease. The node prints the trace in models/fleet's vocabulary, through `owner`'s abstraction (`modules/fleet/owner/trace.ergo`). Then `ergo conform models/fleet --machine Design` decides whether the trace is a behaviour of the design, with the design's always laws checked on every state that explains it.

A failing seed prints the seed, its trace and the replay command. The check runs through the CLI because models/fleet is a model folder with no module, so no package can import its machine. X-CONFORM generalizes this check.
