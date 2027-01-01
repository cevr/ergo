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

- **Retention blocked under load and behind unindexed oldest trees** (measured Dec 16 across all three hosts): `BUSY_RUNNING = 3` skipped 2,981 passes in 24 h (1,414 of 1,414 = 100% on the workbox; 1,091 on the Linux Ergo box; 476 on the Mac), and `LOOKS_PER_TREE = 4` without a rolling cursor head-of-line blocked all 887 passes that did run behind the same 20 `project-not-indexed` and `protected` trees, removing 1 tree total while server RSS and event-loop stalls reached 8.66 GiB / 6.55 s on the Linux Ergo box, 2.31 GiB / 8.74 s on the workbox, and 2.12 GiB / 4.97 s on the Mac (proposed Dec 15 and 16). Not built.
- **Remote swarm scratch on the workbox**: Mac unit and Ember scratch moved under a state directory, but remote Ember lanes on the workbox still run under the OS temp folder (proposed Dec 16).
- Snapshot serialisation off the main loop (proposed Dec 15) and an index on the parts table by time (proposed Dec 14): not built.
- Memory spikes remain under investigation alongside the 10 s sampler on the Mac.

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

## 7. Added Dec 16

### 7.1 The kernel's binding saves were a stall cause
At every cell's end the server saved all of a session's kernel bindings on its own loop. At 100 MiB of bindings that was about 140 MB written per cell, 2.42 s of server CPU over five small cells against 0.43 s after the fix, and server memory up to 2.7 GB (measured, verifier `pair-1216c`). The fix moved the bindings to the worker's own file, changed rows only. Details and the rule are in kernel.md §7.1. Rule: judge server health by bytes crossed and host CPU, never by wall-clock gaps on a loaded host.

### 7.2 Resident size against footprint, Dec 15 and 16
- **Evidence** (measured; the 10-second sampler on the laptop, `server-mem.log`, UTC):
  - Dec 15, 15:45 to 24:00 (2,803 samples): resident size peaked at 12.73 GiB at 16:10:27, while the footprint the system charged was 2,704 MB. The footprint peaked at 6,508 MB at 16:06:25.
  - Dec 15, 16:50:16: resident 3.22 GiB, footprint 667 MB, swap in use 1,747 MB. This is the reading §3 quotes.
  - Dec 16, 00:00 to 07:00 (2,420 samples): resident peaked at 6.71 GiB at 05:07:39, footprint 1,793 MB then. The footprint peaked at 4,215 MB.
- **Cause** (inferred): the allocator keeps freed pages mapped, so resident size counts memory the process no longer uses.
- **Rule:** admission and alarms read the footprint, not the resident size. At these peaks the resident size was 3.8 to 4.9 times the footprint.

### 7.3 Still open: a server at a full core after the Dec 16 install
- **Evidence** (measured, Dec 16, the build box, after the kernel fix was installed): the server process stayed at 99% of one core in two samples, at 2.3 GB resident, and wrote stall captures at 19:05:49Z (9.0 s), 19:15:51Z (5.0 s) and 19:26:27Z (3.5 s). The profiles show the time in reading and parsing large stored values: SQLite `values` 6.5 s and JSON parse 1.8 s of self time in a 28.8 s sample. The named frames are the fork's key-value read, the pool's spend log, the limits recount and the wake store.
- **Found so far** (unit `server-kv-reads-are-bounded`, in progress): the stalls only seem to come every ten minutes. Ten minutes is the stall watchdog's own cooldown between captures, so the spacing says nothing about a ten-minute task (measured by reading the watchdog's defaults). The wake store reads every key on each list, and the pool's spend log reads whole time spans with no index on time (200,000 spends: 454 to 499 ms for a whole read, 138 ms for 8 days). The unit is adding an in-memory copy with change stamps to the wake store and indexes to the spend log.
- **Status:** open; a unit is on it.
- **Rule for Atlas** (proposed): no periodic task or per-event handler reads a whole stored value or table. Reads go by key or indexed range, or keep a copy in memory and read only what changed. Each periodic task logs its bytes, rows and time per run. And a watchdog's capture cooldown must be printed beside its captures, so their spacing is not mistaken for a period.

## Dec 17: the stalls are synchronous SQL, not the stores we fixed
- **What we measured:** ninety minutes after the Dec 17 install, two of three servers still spend 54 to 55% of a core and stall their event loop for 13 to 31 seconds several times an hour (30 to 56 seconds earlier the same day). An earlier reading of "no stall over 8.4 seconds" after the store-reads fix held for about four hours only. In one stall profile per host, 84% and about half of the time is self time inside the SQLite driver's synchronous statement call, on the event loop; parsing the returned rows' JSON is next. The pool's spend log and the key-value reads are about 2% each.
- **What failed:** we fixed the readers a profile happened to name (wake store, spend log) and read two hours as proof. A CPU profile of an effect runtime does not name the SQL: the caller frames are the runtime's loop.
- **Facts about the stores:** 6 to 7.5 GB each, in write-ahead mode, never analysed (no planner statistics). The heaviest reader is one root session open for two weeks with thousands of turns and hundreds of children: its checkpoint's log view passed 5 seconds and a search inside it passed 9 seconds.
- **Status:** open; a unit ranks the statements on a scratch copy, writes a red test per top statement, and fixes what is small and additive.
- **Rule for Atlas** (proposed): the store never runs a statement on the loop that serves events. Every statement is logged with its text, rows, bytes and time when it passes a budget, so a stall names its SQL. A read of one session costs the same at any session length (pages by key, never the whole log). Statistics are kept current as part of the store's upkeep. Judge a fix over a full day, not two hours.

## Dec 30: a long root's compaction, and two servers on one store

- **What we measured:** the busiest server stood still for 26.8 s and 20.1 s, 54 s and 31 s after its longest session compacted. In the longer one 39 s of a 62 s profile was inside synchronous SQLite calls, while the slow-statement log held 18 statements of at most 0.7 s around it: many reads just under the log's line (inferred), not one slow query. Only the last five stall files are kept, so counts of five are the limit, not the number.
- **What failed:** a command-line run opened a second server on a store whose service was alive but stalled. Both drained one session, their turns interleaved, and every later request was refused for an unpaired tool result until a manual compaction.
- **For Atlas:** a session is drained only by the holder of a lease in its store. A reader of a whole log yields between pages, and the budget that logs a statement also adds up statements of one caller.

## Dec 31: post-compaction SQLite stalls and unpruned local worktrees

- **What we measured:** two servers froze for 12.9 s, 11.5 s and 13.3 s (two of them 25 s and 22 s after the longest root session compacted), with 10.8 to 11.2 s of CPU profile time inside synchronous SQLite `values` decoding alongside 258 slow `kv` range-scan and upsert statements. Without cloud boxes, `/tmp` grew to 449 GB (289 GB under `/tmp/opencode` plus `land-dry` and `ergo-mutants` directories), the user cache to 151 GB, and 1,047 retained git worktrees (33 active in 24 h at 7.5 to 14 GB each) consumed 65 GB of free disk in a day.
- **For Atlas:** page every `kv` prefix scan and post-compaction history read with yields between pages, and prune or clean build artifacts from inactive worktrees automatically once their head is merged or superseded.

## Jan 1, 2027: one-owner lock installed, 13.9 s SQLite stall, and .work-trash disk drain

- **What we measured:** `pair-1231a` installed the one-owner session lock (`781a9520ad`, returning HTTP 409 to a second server) across all three hosts; orphaned old `busy > idle` sessions fell from 15 per host to 0. Worst event-loop stall on the Ergo host dropped from 12.9 s to 4.0 s (677 slow SQLite statements), while the second Linux server stalled 13.9 s (77% of CPU samples inside SQLite `values`, 183 slow statements) and the laptop stalled 4.5 s (406 slow statements).
- **What failed:** laptop free disk fell 39 GiB (65 to 26 GiB; 40 GiB an hour later) although 27 old fork lanes and 8 old mods lanes were "removed". Likely cause (inferred, not sized): lane removal moved all 35 trees into `.work-trash` directories without deleting them, alongside 110 active `.work` trees, 3,287 temp box directories and a 20 GB VM swap spike when `fseventsd` briefly reached 10.8 GB RSS.
- **For Atlas:** lane removal under disk pressure must purge `.work-trash` and stale temp directories outright rather than relocating gigabyte worktrees on the same volume.
