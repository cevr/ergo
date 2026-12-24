# Where the TUI's main thread spends its time on hel (Dec 22 2026, 02:07 to 02:15 CET, 01:07Z to 01:15Z)

**In short: over half of the busy time is one function, `unitsOf` (mods/prime/units.ts:269), the dock's subagent list. It works out all 2,522 subagents this root ever started, about 5 times a second and 24 to 29 ms each time, to draw 6 rows for about 42 live ones.** Drawing the screen is 3%. The reads of /proc/self/statm are Bun's own memory allocator, not our code.

Each claim is marked (measured) or (inferred). Commits: fork 9b82f9ea, mods 934033cb. Line numbers are the source's.

## How it was measured

- The installed binary has a profiler built in: SIGPROF writes a 10 s CPU profile with function names to its log folder (packages/cli/src/cpu-profile.ts). No source checkout was needed.
- I ran one extra TUI from the same binary on the same session, at 32 x 167 in a private tmux, with its own config, state and data folders (`--server http://127.0.0.1:49374`; 8240 on that host is another listener, not the API). Only that TUI got the signal. It showed the same dock: "42 subagents, 10 jobs, 11 automations".
- 12 profiles of 10 s: 5 in a first run of about 63 s, 7 in a second of 88 s. Shares below are of BUSY time in the second run (18.8 s busy of 69.5 s profiled), unless a line says first run. The first run agrees (`unitsOf` 57.0% against 56.5%).
- The profiler books idle time on the first sample after a gap, so each sample is capped at 3 ms here. prof-top.ts does not do this: its milliseconds are wrong for a thread that is partly idle.
- Main-thread CPU over the same 88 s (measured, /proc ticks): **real TUI 52.4%**, extra TUI 26.8%. In 5 s steps the real one went from 11% to 96%.
- The real TUI was not profiled by name. That its extra time is the same work is (inferred), from: same session and binary, rises in the same 5 s steps, and the same five native allocation paths leading its statm reads. Why it costs about twice as much is not established. It is 4.5 h old at 1.25 GB, the extra one was 7 min old at 0.57 GB; a larger heap to collect is my guess.

## 1. The functions

Inclusive (measured; they nest, so they do not add up):

| Share | Function | Place |
|---:|---|---|
| 56.5% | `unitsOf` | mods/prime/units.ts:269 |
| 35.0% | `unitOf`, once per unit | mods/prime/units.ts:226 |
| 32.4% | `namedOf`, the description regex, twice or more per row | mods/prime/units.ts:76 |
| 19.7% | `groupsOf` | mods/prime/units.ts:185 |
| 11.2% | `modelID`, splits the model's name again for each unit | mods/subagents/model.ts:90 |
| 11.8% | the owner's rows answer, and all it sets off | mods/subagents/solid/owner-rows.ts:116 |
| 9.7% | `keepFamily`, rebuilds the list of all sessions | mods/subagents/solid/reader.ts:113 |
| 5.9% | `rowsOf` | mods/subagents/subagent-row.ts:504 |
| 4.2% | session retention, scans all sessions | fork packages/client/src/solid/retention.ts:30 |
| 2.4% | tab activity, scans all sessions, and all shells per session | fork packages/tui/src/context/session-tabs.tsx:137, 152 |
| 3.0% | the renderer's frame loop, painting included (2.5%) | @opentui/core |

Self time (measured): `namedOf` 19.7%, its regex `FORM` 8.3%, `modelID` 7.6%, Solid store `get` 4.1%, Solid `cleanNode` 3.2%, the `/\s+/` split 3.2%. Nothing else is over 3%.

**Size of the work** (measured): the root has 2,522 subagent sessions, which make 2,373 units. Run alone on hel with this root's real titles, `unitsOf` takes **24.4 ms over all rows and 0.40 ms over 41 live ones, 60 times less**. Inside the TUI a run averages 24 to 29 ms, 49 ms at most.

## 2. What triggers it

Events the server sent (measured, separate listener on /api/event):

| Window | Events/s | Busiest second |
|---|---:|---:|
| 25 s | 14.5 | 31 |
| 66 s | 5.3 | 26 |
| 88 s (second run) | 6.1 | 46 |

In the 88 s run the most frequent were `session.tool.progress` 1.10/s, `kernel.rows.changed` 0.57/s, `experimental.job.updated` 0.28/s and `session.reasoning.delta` 0.28/s; shell created, exited and deleted, and each step event, came at 0.18 to 0.24/s. So it is not a flood: **few events, each very dear.**

What starts the work (measured by the stack's origin, except the clock line). Runs are a lower bound, because runs back to back count as one:

| Busy share | Source | `unitsOf` runs/s |
|---:|---|---:|
| 43.3% | a batch of server events (packages/client/src/solid/connection.ts:70, 10 ms batches) | 2.26 |
| 13.7% | `readSession` answers: polled every 2 s, and on `changed` (mods/prime/opencode/reading.ts:42) | 1.14 |
| 12.5% | the dock's clock (inferred: an unnamed timer setting a signal; the rate fits its one step a second, mods/prime/tui/live.tsx:81) | about 1 |
| 11.8% | the owner's rows answer after `kernel.rows.changed` | 0.33 |
| 6.7% | pane agents, polled every 2 s (mods/prime/opencode/pane-agent.ts:40) | 0.52 |

- **Per event batch:** one handled batch holds the thread for 75 ms on average and 208 ms at worst (measured). Keys wait behind it (inferred); that is the stall he feels.
- **Per row:** every run covers every subagent ever started, finished ones too (measured). Cost grows with the root's history, not with its live workers.
- **Per frame:** almost nothing (measured, 3%).
- **For no change:** a poll stores a new object even when the answer says the same, so `unitsOf` runs on a quiet system too (read in the code; the poll-driven runs are measured).

## 3. Who reads /proc/self/statm

**Bun's JavaScript engine, when it allocates memory. Not `process.memoryUsage`.** (measured)

- perf on the open call, 15 s each: the real TUI 193 a second, the extra one 124 a second, all from one native routine reached from JavaScript through allocation paths.
- Control: a plain Bun script that only creates small objects and never calls `memoryUsage` opened the file 890 times a second, through the same three native frames (1b2e96f, 1b2fc75, 1bb5e14; Bun is 1.4.4 in both).
- So mods/stall/process/memory.ts and devtools-bar.tsx:126 are not the cause. The rate shows how much garbage the work above makes, and should fall with it (inferred). That it is the engine's memory-pressure check is (inferred); the binary has no symbols.

## 4. Changes that would cut it (not built)

1. **Work out live units only; keep finished ones.** mods/prime/tui/live.tsx:66 and :82, with `unitsOf` in mods/prime/units.ts:269. Split the rows: live ones, plus the finished parents they hang under, on each change; finished ones once, when a row ends or a land arrives, and in full only for ctrl+o. The count at live.tsx:89 comes from the kept part. The clock must reach only live rows. Targets the 56.5%; at 0.4 ms a run it would nearly vanish, and the real TUI's 52% would fall to roughly 23% (inferred).
   - Smaller step: remember `namedOf` per description and `modelID` per model id. Together about 44% of busy time (measured shares), but it still walks 2,522 rows each run.
2. **Do not publish an answer that says the same.** mods/prime/opencode/reading.ts:42 and pane-agent.ts:40: keep the last value when the new one is equal (`keptMemo` in mods/subagents/solid/kept.ts does this already). Targets most of the 20.4% the polls start.
3. **Update one child, not the family.** mods/subagents/solid/owner-rows.ts (`publish(views)` sends every child), reader.ts:113 and :201 (a new list and a new map of all children), subagent-row.ts:504. Give each child its own signal. Same shape in the fork: retention.ts:30 and session-tabs.tsx:152 scan all sessions when one changes. Targets about 20% (inferred, the shares overlap).

Do 1 first: it is one place, and the largest.

## 5. For Atlas

**The rule: what one worker's event costs must depend on that worker alone, never on how many workers there are or ever were.**

- An event about one worker may change that worker's row and the totals. It may not re-read, re-sort or rebuild the list.
- A finished worker costs nothing. Its row is worked out once, when it ends, and stored; it is read again only when someone opens the history.
- Names, stages and models are parsed once, when the worker starts, and kept as fields. Nothing is parsed from text while drawing or updating.
- The clock touches only the live rows on screen, and only their time.
- An answer equal to the last one changes nothing, and nothing runs after it.
- Ten events before a frame make one update.
- Test it: with 40 live workers, one event costs the same with 100 finished workers as with 10,000, and stays under 2 ms. (2 ms is my suggested limit, not a measurement.)

## Files

The 12 profiles: `$TMPDIR/opencode/tuiprof/p` (first run) and `/q` (second run) on the Mac.
