# Receipt: the cost of a fleet node's log tail

wf10 FLEET-REPLICATE r2, 2026-11-29. A fleet node (examples/fleet) ships each SQLite commit's pages, read from the write-ahead log's tail (`modules/fleet/wal`). At r1 the tail cost about as much as the commit itself. This receipt measures it before and after the r2 change, and gives the method and where the cost went.

## Method

`fleet commits DIR N MODE` commits N rows to a fresh database and nothing else:

- `plain` runs on SQLite's defaults, with its own checkpoints. It is the control.
- `tail` also takes each commit's tail from the cursor, encodes the pages as a write's bytes, and checkpoints as a node does.

The cost per write is the user-mode instruction count of a run of 2000 writes minus a run of 1000, divided by 1000. That subtracts start-up and leaves the marginal write. The command, from `/tmp/opencode/perf.sh` on the exe workbox (kernel 6.12.115, perf built from that kernel's source), is:

`GOMAXPROCS=1 perf stat -x, -e instructions:u fleet commits DIR N MODE`

`GOMAXPROCS=1` keeps the Go scheduler's idle work (`runtime.stealWork`, at most 44% of r1's tail samples with default procs) out of the count. Both builds are `ergo build` of `./cmd/fleet` (r2 also with `--debug`, which counts the same), measured on the same host, one after the other.

## Before and after

| Per committed write | r1 (`8991489e2`) | r2 | Over plain, r1 → r2 |
| --- | ---: | ---: | ---: |
| `plain`: the commit | 76,198 | 76,405 | 1.00× |
| `tail`: commit, tail, encode (r2 also its checkpoints) | 143,518 | 90,243 | 1.88× → 1.18× |

The raw counts:

- r1: plain 73,520,469 and 149,718,913; tail 135,517,436 and 279,034,970.
- r2: plain 73,664,612 and 150,069,510; tail 87,068,649 and 177,311,762.

The target was 1.25× or less. A second r2 run of the debug build gave 1.18× and 1.19×.

## Where r1's tail went, and the cuts

These come from `perf record -c 10000 -e instructions:u` of both modes, with samples per symbol diffed (`/tmp/opencode/prof/diff.sh`):

1. **The checksum of every new frame** (`wal.sum`) was the largest symbol of the difference. It made four bounds checks and a branch on byte order per 32-bit word. The checksums exist for SQLite's crash recovery, which rebuilds the index after a crash. A live reader takes the last valid frame from the index header, `mxFrame` in `-shm`, as SQLite's own readers do. r2 reads that header and checksums nothing. The frames it reads are exactly those past the cursor, up to `mxFrame`.
2. **Two mappings per commit**: the index and the log were each opened, mapped, closed and unmapped, which is about ten system calls and the runtime's work around each. The index is a fixed-size shared mapping, so r2 maps it once per open database (`wal.MapIndex`, held by `local.DB`). Only the log is mapped per commit. After that cut, most of what is left of the difference is the runtime around those system calls (`lock2`, `unlock2`, `retake`).
3. **One copy per page, then another in the encoding**: r1 cloned each page and then copied it into the segment. r2 clones the commit's frames once, as one span. The pages are slices of that span, and the encoding copies each page once.

## The counted guard

Law `TailShipsEveryCommitAcrossRestarts` (`modules/fleet/wal`) counts work and never times it. Over a reference log that restarts at least three times, with crashes between a commit and its put:

- every tail copies exactly its new frames' bytes, `Copied == Frames × (24 + page size)`;
- the frames read over the run equal the frames written, so each frame is read once.

The mutant `fleet-replicate-tail-rereads-the-log` (`modules/fleet/testdata/mutants.json`) reads the log from its first frame on every tail, and the second count catches it.

## Not cut here

`fleet serve` costs 225,984 instructions a write at r2 (442,408,803 − 216,424,847 over 1000). That is 135,741 above the tail, spent in the file store's system calls and the runtime around them. examples/fleet/README.md (Cost) splits it by step: 42 system calls and 2 fsyncs for the segment put, 13 and 1 fsync for the session save, 9 for the reread. perf's call graphs, which would split instructions by step, are refused at `perf_event_paranoid` 2. So the split is in system calls, plus a flat profile in which owner, bucket and session together hold under 4% of the samples.
