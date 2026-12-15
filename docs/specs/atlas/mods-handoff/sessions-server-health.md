# Sessions and server health

One OpenCode server per host holds every session, plugin and tool worker. Under swarms of subagents it stalled, grew in memory, and on Dec 15 took the Mac down with it. This file covers how sessions are read, kept and retired, and what we learned about the server's health.

Sources: the daily riff of Dec 15 (the crash), `mods: README.md` (§Stall watchdog), `mods: notes/perf-many-sessions.md`, the fork and mods git logs, the `pair-1215b` findings, and a 10-second memory sampler on the Mac (`server-mem.log`, Dec 15).

## 1. What we built

- **A Step reads its session once.** A runner Step reads its Session and saved credentials once while it prepares. It decodes the session's history once, then only the rows that changed. The history cache trusts only what commits, and a failed read never disables it. (fork `21bda5d646`, `e30f14a87f`, `c5d23e0256`, `fbeddf8fcf`)
- **The child lifecycle cache.** A child's lifecycle record is read once, not on every host event, and keeps only its newest ended work items. A family's rows re-read only the child an event names. (`9635e7c8`, `1e3c5509`, `2e6ee4bd`)
- **A subagent tree at any depth.** Reach, stop, lifecycle walks and keep-warm read the whole subtree (`2513b4ad`). The fork accepts an unbounded subagent depth (fork `50f30404f6`).
- **Finished children close their shells.** A finished subagent's shell jobs are closed; detached shells are left alone (fork `b721c8bfdc`). An idle owner whose continued shell call a restart cut is woken (fork `0e0d5fb5d2`).
- **Retention.** An idle tree is archived before it is removed. A root whose log holds an open unit is never swept, and a tree the ledger cannot prove unprotected is kept (`87a48983`, `67b8740d`, `3afaa7c1`). Retained files are swept in pages of 256, yielding between pages (fork `b9d0652a62`).
- **The stall watchdog.** A drift check measures event-loop lag. A lag of 2 s or more writes a CPU profile of that window, plus RSS and heap before and after, to the log directory. At most one capture per 10 minutes, and no heap snapshot, since on a multi-GB heap that would be a stall of its own.
- **A kernel worker over its memory cap** retires with its last snapshot (`3e3519bb`). A cell's snapshot is waited on, never charged as compute (`e57b4a1e`).

## 2. Rules and proofs

- History cache: the fork's `session-history-cache` and `step-reads` tests, plus the verifier's injection probe (a failure at each of 24 statements of a first read and 13 of a warm read, alone and nested, with a second writer). Every later cached read equals the uncached one.
- Retention: TLA+ `mods: mods/memory/RetentionProtection.tla` and `RetentionCache.tla`; the log-view scan models `mods: mods/log-view/Scan.tla`, `DualWrite.tla`, `Rebuild.tla`.
- Child lifecycle: `mods: mods/kernel/ChildLifecycle.tla` (conform and mutant configs).
- Stall: `mods: tests/stall.test.ts` (a test plugin busy-waits the main thread in a real service).

## 3. What we measured

- **History read** (verifier, Dec 15): cached against uncached, the median of 10 steps. 50 messages: 0.33 ms against 0.56 ms. 500 messages: 0.43 against 2.35. 5,000 messages: 0.79 against 20.74.
- **The Dec 15 crash** (riff Dec 15, measured from the server log):
  - 05:50:36Z: "memory retention: skipped, 4 sessions running".
  - A kernel snapshot save took 14.6 s, and the server's RSS was 2.44 GB.
  - 05:51:37Z: a 48.5 s event-loop stall. Its profile showed `values()` and `DateTimeFormat` hot.
  - 05:56:10Z: the machine rebooted with 26 GiB of swap and a full disk.
  - No server ran for 7 h 26 min, and the scratch under the temp folder was gone.
- **RSS overstates memory.** On Dec 15 at 16:50Z, the server's RSS was 3.22 GiB, while the system charged it 0.64 GiB (top's footprint). Swap in use was 1.75 GB (`server-mem.log`, measured). The allocator keeps freed pages mapped, so judge memory by footprint, not RSS.
- **Load:** the Mac's 1-minute load was 140 to 204 on 12 cores during swarms (riffs Dec 12 to 15, measured).
- **Telemetry reads:** a scan of the unindexed parts table by time took 174.7 s on the workbox, against 3.8 s through the messages table's primary key (riff Dec 14, measured).
- **TUI freeze:** see ui-tui.md (it was the TUI, not the server: server main thread at 13%).

## 4. What failed, and why

- **Retention skipped whenever sessions ran.** On a host that always runs sessions, it never ran, and memory and disk grew until the swap filled (riff Dec 15, inferred cause chain from the log lines above).
- **Heavy snapshot serialisation on the main loop** (14.6 s) stalled every session on the server.
- **A first failed history read poisoned the connection** for every session (`pair-1215b` r1, I1). The cache read a temp table the failed transaction never made. Found only by a verifier injecting failures; fixed in `fbeddf8fcf`.
- **Orphaned rows**: finished subagents and `sh_*` jobs stayed "running" for up to 189 minutes, and kept keep-warm pinging (riffs Dec 12 and 13), until child shells were reaped at the child's end.

## 5. Still open

- Bounded retention while sessions are busy, and snapshot serialisation off the main loop (proposed Dec 15). Not built.
- An index on the parts table by time, for telemetry (proposed Dec 14). Not built.
- Memory spikes are still under investigation: the 10 s sampler runs on the Mac, with no conclusion yet.

## 6. For Atlas

Atlas documents: `docs/specs/atlas/spec.md` §0 (invariant 3), §3 and §10 (wellness), and `docs/specs/atlas/machines.md` M2 (session) and M13 (restart).

- **Atlas already has** Decide → Commit → Act durability, restart reconciliation, single-owner cutover, and wellness probes over `std/host` (load, MemAvailable, disk).
- **Adds:**
  1. *Retention that runs under load*: bounded, incremental, and never skipped because sessions run. Its protection laws (never sweep a root with an open unit; keep what the ledger cannot prove unprotected) come from the TLA+ above.
  2. *Admission by memory, not only load*: stop admitting starts when swap grows or the footprint passes a line. Judge by footprint, not RSS.
  3. *No main-loop work proportional to history*: decode once per Step, snapshot off the loop, page every sweep.
  4. *A stall watchdog* that writes a CPU profile of the stalled window, with no heap snapshot.
  5. *Telemetry queries on primary keys*: put the indexes the riff needs in the schema from day one.
- **Do not copy:** the per-location plugin copies taking turns at one profiler, the SIGPROF interplay, and the plugin-storage snapshots of kernel bindings. These exist because everything runs in OpenCode's one process.
