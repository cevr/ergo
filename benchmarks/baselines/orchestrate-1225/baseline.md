# orchestrate: the baseline of its climb

Measured Dec 25 2026 on darwin/arm64, on a clone of this Mac's ledger. Pairs are `installed / 654`. Medians of 20 interleaved runs unless a row says otherwise.
Other sessions were running on the machine and swap was nearly full, so wall times are noisy; instruction counts are the steadier number.

## First facts

- **The program does not build natively.** `ergo-self` refuses it, word for word:
  - `modules/sqlite/sqlite/files.ergo:2:11: S109: import go os is not read by the native tool: Go interop is stage 0 only, so no call into os would be checked; use std, or bind C with a native.externs row`
  - `modules/sqlite/sqlite/sqlite.ergo:1:11: S109: import go github.com/cevr/ergo/modules/sqlite/driver is not read by the native tool: Go interop is stage 0 only, so no call into github.com/cevr/ergo/modules/sqlite/driver would be checked; use std, or bind C with a native.externs row`
- **`installed`**: Go route, Go 1.27.4, 23,533,538 bytes, built Dec 3 2026 20:33Z. It carries no commit stamp. The last landing before that time is 35c125634b (inferred from dates; its source folder is gone).
- **`654`** (`orch-go` in the raw rows): Go route, 25,116,658 bytes, built from 5b4af7e2ab with `ERGO_GO=system GOPROXY=off GOFLAGS=-mod=mod GOMAXPROCS=3`, 34.7 s. The hel climb starts from 5b07ae6b28, which was not measured here.
- The two binaries cost about the same everywhere. 654 is 7% larger.
- **The felt 113 s and 160 s are the workspace clone, not the binary** (section 3).
- The plugin does not start a process per call. Each server keeps one `orchestrate mcp` child, so the child's cost matters more than startup.

## The ten most expensive things, by seconds a day

Counts are the mean of Dec 20 to 24, from the ledger copy's own rows and the plugin's log. Seconds are count x measured median, so they are derived, not observed.
Clone rows assume one new workspace for each unit and each verification: an upper bound, because a later round may reuse one. The manna clone was timed once.

| # | what | s/day | how counted | cause | class |
|---|---|---|---|---|---|
| 1 | Workspace clone for a verify | 3528 | 27.4 manna a day x 128.3 s, 3.6 dotfiles x 3.2 s | `work new` copies every file of the base one by one (`cp -c -R` cost, about 165 us a file; the manna base has 788,926) | plugin |
| 2 | Workspace clone for a lane | 2131 | 15.2 manna a day x 136.3 s, 18.2 dotfiles x 3.3 s | the same per-file copy | plugin |
| 3 | Removing those workspaces | 1710 | 42.6 manna x 39.4 s, 21.8 dotfiles x 1.0 s | one unlink per file; probably nobody waits on it | plugin |
| 4 | Queue check, the part outside the binary | 400 | 65 a day; the log sums 404 s a day, the binary's calls replay in 64 ms each (4 s a day) | most likely `git` state read for every lane (`includeState: true`), plus waiting for queued writes; the log does not split it | plugin |
| 5 | The ledger child reloads the whole ledger after a write | 334 | 1,645 writes a day (session-report 1,142, start-record 324, questions asked and answered 85, verify-record 61, unit-open 33) x 177 to 216 ms | an event with no run sets `sawGlobal`, so `AffectedURIsForTransitions` calls `KnownRuns`, which loads a full `Snapshot()` to list run names, though nobody is subscribed | program |
| 6 | Dock refresh | 106 | 6,099 dock requests a day (13,704 on Dec 21, 41 on Dec 24) x 17.4 ms if each reached the ledger | two queries a refresh, each with its own `git` process; half the CPU is that process | plugin |
| 7 | A `git config` process on every ledger call | 87 | about 17,800 calls a day x 4.9 ms CPU; overlaps rows 5, 6 and 9 | `resolvedProject` asks git for the origin URL again at each call and keeps nothing; twice for calls that name a project | program |
| 8 | Accepted-verdict reads in status and verify | 38 | 47 a day x 812 ms (102 calls for 48 open units) | one LIKE query for each open unit, then `doc-list` and `doc-get` one at a time | plugin |
| 9 | Settle pass | 10.5 | 1,440 a day x 7.3 ms for each server | one query a minute on a timer; 4.5 of the 7.3 ms is the `git` process | plugin |
| 10 | Ordinary writes that load nothing | 8 | about 910 a day x 7 to 15 ms | about 20 statements and 4 write transactions for one record | program |

Rows 1 to 3 come from the `work` tool that the plugin calls, not from orchestrate. **Within the binary, row 5 is the climb**: it grows linearly with the ledger.
Its cost is hidden from the caller: `session-report` answers in 9.5 ms, but the next call then waits 183 ms (n=20). `event-record` holds back nothing (7.4 ms).
Each other server's child polls the ledger every 2 s and should do the same reload when it sees the write, so the true total rises with the number of servers (inferred from source, not measured).

Below the ten in seconds but large in memory: **the child's start**, 269 ms and 254 MB peak against 13 ms and 11 MB on an empty store. `NewControlHub` reads all 82,007 events only to find the highest sequence number. The memory stays: 253 MB after a minute idle, 349 MB after the replayed calls.
Also below: the `plans` query, 81 ms, a full scan of `commands` with `json_extract`; about 3 to 5 s a day.

The reload was measured for every write in row 5 except `question-answer`, which is assumed to behave like `question-ask`.

## 1. The store

`~/.local/state/orchestrate/ledger.db`, passed by the plugin as `--store` (scripts use `ORCHESTRATE_STORE`). Copied with `cp -c`, checksums stable on the first try, integrity ok.
161,296,384 bytes, 39,379 pages of 4,096, WAL, schema 11, 43 indexes. Column shapes: `shape-mac.json`.

Rows: events 82,007; commands 39,997; event_log 6,419; receipts 3,103; starts 1,777; sessions 1,411; reviews 1,283; closes 704; questions 698; documents 686; verifications 298; units 287; decisions 8; projects 5. Empty: commitments, queue, run_meta, landings, edges, signals, hand_backs, lanes, project_paths, land_queue.
Largest: events 95.9 MB, commands 37.0 MB, idx_events_command_id 8.2 MB, the commands key index 4.2 MB, sessions 4.0 MB, documents 2.9 MB. Events and commands are 82% of the file.

## 2. Every command

### The floor

| program | wall ms | CPU ms | Minstr | peak MB | faults |
|---|---|---|---|---|---|
| empty-c | 1.5 | 1 | 8.5 | 1.2 | 188 |
| empty-go | 2.5 | 1.8 | 17 | 3 | 381 |
| empty-native | 1.8 | 1.2 | 13.1 | 1.3 | 199 |
| surface: installed | 26.2 | 32.9 | 299.4 | 19.1 | 2277.5 |
| query:schema on an empty store: installed | 8.5 | 6.9 | 64.5 | 6.3 | 1297 |
| unit-list on an empty store: installed | 8.2 | 6.7 | 64.7 | 6.4 | 1310 |
| surface: orch-go | 31.5 | 37.7 | 355.1 | 27.3 | 2806 |
| query:schema on an empty store: orch-go | 8.4 | 6.9 | 65.4 | 6.9 | 1321.5 |
| unit-list on an empty store: orch-go | 8.3 | 6.8 | 65.6 | 6.9 | 1326 |

A CLI call on an empty store costs 8.5 ms against 2.5 ms for an empty Go-route program: about 6 ms and 47 Minstr is opening the store and building the command table.

### Start and idle of the ledger child

| binary | store | ready ms | CPU ms | Minstr | peak MB |
|---|---|---|---|---|---|
| installed | store | 268.8 | 296.9 | 4820.9 | 253.8 |
| installed | empty | 12.9 | 13.1 | 149.4 | 10.9 |
| orch-go | store | 261.7 | 297.2 | 4919.2 | 254.4 |
| orch-go | empty | 13.2 | 13.6 | 149.9 | 11 |

n=7. Idle for 60 s it uses 0.06 ms of CPU a second. The live child used about 1.9% of a core over 3.6 h, so that is work, not idling.

### Tool calls to the child (what the plugin uses)

Calls run back to back, so a write's wall time includes the reload it causes.

| tool call | n | wall ms | own CPU ms | git child CPU ms | Minstr | answer bytes |
|---|---|---|---|---|---|---|
| ping | 100 | 0 / 0 | 0 / 0 | 0 / 0 | 0.2 / 0.2 | 0 / 0 |
| project-resolve | 100 | 15.4 / 14 | 4.6 / 3.7 | 9.9 / 9.7 | 18.2 / 16 | 134 / 134 |
| query:schema | 100 | 7.5 / 7.2 | 2.3 / 2.1 | 4.9 / 5 | 9.5 / 8.6 | 225 / 225 |
| query:units | 100 | 9.8 / 9 | 4.8 / 4.6 | 5.2 / 5.1 | 34.1 / 32.9 | 85058 / 85058 |
| query:table-units | 100 | 8.3 / 8.7 | 3.4 / 3.9 | 4.8 / 4.7 | 23.1 / 23.1 | 50929 / 50929 |
| query:table-handbacks | 100 | 6.8 / 7.4 | 1.9 / 2.3 | 4.6 / 4.6 | 9.4 / 9 | 170 / 170 |
| query:table-verifications | 100 | 7.4 / 7.4 | 2.3 / 2.6 | 4.9 / 4.6 | 10.2 / 10.6 | 3649 / 3649 |
| query:batches | 100 | 7.6 / 7.5 | 2.6 / 2.7 | 4.8 / 4.5 | 12.3 / 12.1 | 9790 / 9790 |
| query:sessions-dock | 100 | 9 / 8.7 | 4 / 3.8 | 4.9 / 4.9 | 22.8 / 22.7 | 8800 / 8800 |
| query:sessions-parent | 100 | 16.6 / 15.5 | 11.6 / 10.4 | 4.8 / 4.9 | 113.9 / 114.1 | 399044 / 399044 |
| query:sessions-since | 100 | 10.5 / 12.3 | 6 / 6.1 | 4.6 / 5.6 | 42.5 / 42.3 | 103334 / 103334 |
| query:sessions-host-open | 100 | 7.2 / 9 | 2.3 / 2.8 | 4.6 / 5.5 | 10.7 / 10.5 | 2401 / 2401 |
| query:step-roots | 100 | 10.1 / 13.2 | 5.1 / 5.6 | 4.8 / 5.7 | 31.2 / 30.3 | 488 / 488 |
| query:plans | 20 | 81.3 / 87.3 | 75.3 / 79.6 | 4.8 / 5.4 | 1433.6 / 1433.3 | 683 / 683 |
| query:question | 100 | 7.1 / 9.6 | 2 / 2.8 | 4.6 / 5.5 | 9.3 / 9.2 | 215 / 215 |
| query:schema without cwd | 100 | 6.9 / 8.6 | 1.9 / 2.4 | 4.5 / 5.2 | 8.7 / 8.1 | 226 / 226 |
| session-report | 50 | 202.2 / 198.1 | 240.1 / 232.1 | 5.6 / 5.5 | 2875.6 / 2907.7 | 1192 / 1192 |
| event-record | 50 | 11.8 / 8 | 4.2 / 3.5 | 5.7 / 4.5 | 15.4 / 16.7 | 534 / 534 |
| start-record | 50 | 215.6 / 184 | 248 / 217.3 | 11.2 / 9.4 | 2890 / 2895.1 | 519 / 519 |
| run-receipt | 50 | 8.4 / 7.2 | 3.3 / 3.4 | 5 / 4.4 | 13.9 / 16.4 | 497 / 497 |
| unit-open | 50 | 184.6 / 175.5 | 228.3 / 210.2 | 5.3 / 4.7 | 2886.2 / 2873.2 | 723 / 723 |
| unit-plan | 50 | 6.8 / 6.8 | 2.3 / 2.5 | 4.2 / 4 | 12.6 / 12.9 | 947 / 947 |
| receipt-record | 50 | 6.7 / 7 | 2.2 / 2.6 | 4.2 / 4.4 | 11.9 / 12.4 | 503 / 503 |
| verify-record | 50 | 176.8 / 179.7 | 211.9 / 215 | 4.8 / 5.1 | 2880.3 / 2892.3 | 439 / 439 |
| hand-back-record | 50 | 7.9 / 7.6 | 3.5 / 3 | 4.6 / 4.6 | 16.3 / 14.8 | 1482 / 1482 |
| doc-put | 50 | 14.6 / 14.9 | 4.8 / 5.7 | 9.1 / 9.6 | 23.8 / 27.6 | 287 / 287 |
| question-ask | 50 | 185.5 / 188.5 | 215.1 / 222 | 9.4 / 9.5 | 2921.8 / 2925 | 1183 / 1183 |
| queue-upsert | 50 | 189.5 / 191.5 | 220.6 / 224.8 | 10 / 9.7 | 2943.9 / 2927.8 | 597 / 597 |
| commitment-add | 50 | 188.1 / 192.4 | 220.6 / 223.5 | 9.7 / 9.8 | 2931.1 / 2938.6 | 623 / 623 |

### Read commands as processes (warm)

| command | wall ms | CPU ms | child CPU ms | Minstr | peak MB | faults | out bytes |
|---|---|---|---|---|---|---|---|
| query:schema | 8 / 8.5 | 6.6 / 6.9 | 0 / 0 | 64.3 / 65.3 | 6.4 / 6.9 | 1298.5 / 1322.5 | 90 / 90 |
| query:units | 9.3 / 9.3 | 7.8 / 7.9 | 0 / 0 | 74.2 / 75.1 | 9.2 / 9.6 | 1483 / 1501 | 73679 / 73679 |
| query:table-units | 8.7 / 9 | 7.3 / 7.5 | 0 / 0 | 70.1 / 70.9 | 8.3 / 8.6 | 1423 / 1436.5 | 42988 / 42988 |
| query:table-handbacks | 8.1 / 8.4 | 6.9 / 7 | 0 / 0 | 64.7 / 65.5 | 6.4 / 6.9 | 1300 / 1324.5 | 43 / 43 |
| query:table-verifications | 8.7 / 8.5 | 7 / 7.2 | 0 / 0 | 65.2 / 66.2 | 6.6 / 7.1 | 1316.5 / 1338.5 | 2998 / 2998 |
| query:batches | 8.7 / 9 | 7.1 / 7.3 | 0 / 0 | 66 / 66.6 | 6.8 / 7.2 | 1328.5 / 1342 | 8371 / 8371 |
| query:sessions-dock | 10.6 / 10.7 | 9.2 / 9.2 | 0 / 0 | 82.3 / 83.2 | 11.5 / 11.8 | 1623.5 / 1641.5 | 7437 / 7437 |
| query:sessions-parent | 13.5 / 13.8 | 12 / 12.3 | 0 / 0 | 124.3 / 125 | 21.8 / 22.1 | 2286 / 2300 | 343530 / 343530 |
| query:sessions-since | 11.2 / 11.4 | 9.6 / 9.6 | 0 / 0 | 88.7 / 89.8 | 13.8 / 14.1 | 1774.5 / 1788.5 | 89044 / 89044 |
| query:sessions-host-open | 8.4 / 8.6 | 6.9 / 7.2 | 0 / 0 | 65.3 / 66.2 | 6.6 / 7.1 | 1316.5 / 1340 | 1957 / 1957 |
| query:step-roots | 10.4 / 11 | 9.1 / 9.3 | 0 / 0 | 85.6 / 86.5 | 11.7 / 12.2 | 1643.5 / 1667 | 324 / 324 |
| query:plans | 85.8 / 85.2 | 82 / 81.3 | 0 / 0 | 1490 / 1490.9 | 11.4 / 11.8 | 1621 / 1644 | 505 / 505 |
| query:question | 8.3 / 9.1 | 6.8 / 7.4 | 0 / 0 | 64.6 / 65.7 | 6.3 / 6.9 | 1296.5 / 1322 | 79 / 79 |
| project-resolve | 16.2 / 15.3 | 8.6 / 8.4 | 4.8 / 4.7 | 69.7 / 70.6 | 6.6 / 7.1 | 2147 / 2199 | 9 / 9 |
| unit-list | 9.2 / 9.4 | 7.9 / 7.9 | 0 / 0 | 72.9 / 73.5 | 9 / 9.3 | 1485 / 1487.5 | 59551 / 59551 |
| unit-state | 9.4 / 9.4 | 7.5 / 7.8 | 0 / 0 | 65.4 / 66.3 | 6.5 / 7 | 1308 / 1339.5 | 687 / 687 |
| dock | 191.1 / 185.4 | 205.7 / 202.9 | 4.6 / 4.8 | 2846.5 / 2861.6 | 162.1 / 161.9 | 12255 / 12277.5 | 1152 / 1152 |
| lane-list | 173.4 / 173.6 | 197.3 / 200.8 | 0 / 0 | 2844.3 / 2841.9 | 162.8 / 161.2 | 11362 / 11301 | 3 / 3 |
| queue-list | 187.9 / 181.3 | 206.2 / 203.7 | 4.7 / 4.5 | 2850 / 2856.1 | 162.7 / 162.4 | 12276.5 / 12314.5 | 3 / 3 |
| commitment-list | 15 / 15 | 8.3 / 8.3 | 4.6 / 4.5 | 70.3 / 71.3 | 6.7 / 7.1 | 2180.5 / 2211 | 3 / 3 |
| question-list | 20.7 / 20.4 | 13.7 / 13.4 | 4.7 / 4.5 | 126.4 / 127.5 | 30.8 / 31.1 | 3766 / 3780.5 | 909456 / 909456 |
| question-list-open | 15.2 / 15.4 | 8.7 / 8.7 | 4.6 / 4.7 | 71.4 / 71.8 | 6.9 / 7.2 | 2231 / 2242 | 4045 / 4045 |
| decision-list | 8.3 / 8.5 | 6.8 / 7.1 | 0 / 0 | 64.6 / 65.4 | 6.4 / 6.9 | 1314.5 / 1324 | 61 / 61 |
| doc-list | 15.3 / 16.1 | 8.8 / 9.3 | 4.5 / 4.6 | 74.2 / 75.2 | 8 / 8.4 | 2296.5 / 2325 | 15490 / 15490 |
| doc-get | 14.4 / 15.2 | 8.2 / 8.6 | 4.5 / 4.5 | 71.1 / 71.8 | 6.8 / 7.2 | 2206 / 2232.5 | 11977 / 11977 |
| events-since-tail | 8.4 / 8.7 | 7 / 7.1 | 0 / 0 | 64.4 / 65.5 | 6.4 / 6.9 | 1292.5 / 1324 | 83 / 83 |
| events-since-0 | 10.3 / 10.9 | 8.7 / 9.1 | 0 / 0 | 75.7 / 76.5 | 12 / 12.3 | 1653.5 / 1676 | 25498 / 25498 |
| event-log | 9.7 / 9.6 | 8.2 / 8 | 0 / 0 | 72.8 / 73.8 | 7.9 / 8.3 | 1415.5 / 1422 | 23034 / 23034 |
| run-summary | 8.4 / 8.7 | 7.1 / 7.4 | 0 / 0 | 65.8 / 66.8 | 6.6 / 7 | 1321 / 1339 | 222 / 222 |
| leftover | 185.9 / 183.1 | 204.6 / 202.5 | 4.5 / 4.6 | 2846.9 / 2867 | 163.4 / 162.4 | 12337 / 12307 | 11841 / 11841 |
| edge-list | 8 / 8.3 | 6.6 / 7 | 0 / 0 | 63 / 65.5 | 6.3 / 6.9 | 1215 / 1324 | 0 / 3 |
| land-queue-list | 14.8 / 15.3 | 8.3 / 8.7 | 4.6 / 4.6 | 70.3 / 71.1 | 6.7 / 7.1 | 2182 / 2207.5 | 3 / 3 |
| host-status | 8.1 / 8.5 | 6.7 / 7 | 0 / 0 | 63.8 / 65.2 | 6.3 / 6.8 | 1273 / 1333 | 0 / 0 |
| host-readiness | 7.9 / 8.4 | 6.5 / 6.9 | 0 / 0 | 64.2 / 65.1 | 6.3 / 6.8 | 1300.5 / 1335 | 0 / 0 |

`edge-list`: the installed binary refuses the harness's flags (it takes only `-input-json`), so its row is a usage error, not a read. `host-status` and `host-readiness` answered `Unavailable` (exit 1) with both binaries, so those rows cost the refusal only.

### Write commands as processes, each on a fresh copy

The CLI does not do the reload: `session-report` costs 101 Minstr here and 2,876 in the child. `unit-plan` and `receipt-record` have a unit to act on.

| command | wall ms | CPU ms | child CPU ms | Minstr | peak MB | faults | out bytes |
|---|---|---|---|---|---|---|---|
| session-report | 18.6 / 19.3 | 11.4 / 11.9 | 4.7 / 4.7 | 101.2 / 102 | 7.3 / 7.6 | 2313.5 / 2305 | 899 / 899 |
| event-record | 18.9 / 19.5 | 11.8 / 11.8 | 4.8 / 4.6 | 106.2 / 105.5 | 7.2 / 7.6 | 2273.5 / 2297.5 | 369 / 369 |
| start-record | 17.7 / 18.6 | 10.9 / 11.5 | 4.4 / 4.6 | 102.8 / 101.9 | 7.1 / 7.5 | 2235 / 2295 | 332 / 332 |
| run-receipt | 17.7 / 18.4 | 10.8 / 11.6 | 4.6 / 4.6 | 98.9 / 101 | 6.9 / 7.3 | 2245.5 / 2279 | 319 / 319 |
| unit-open | 18.8 / 18.9 | 11.9 / 11.8 | 4.4 / 4.6 | 108.8 / 111.4 | 7.4 / 7.8 | 2289 / 2330 | 493 / 493 |
| unit-plan | 19.1 / 18.5 | 11.3 / 11.2 | 5 / 4.8 | 96.5 / 96.4 | 7 / 7.4 | 2284.5 / 2290.5 | 721 / 721 |
| receipt-record | 19.5 / 18.5 | 11.7 / 11.3 | 4.9 / 5 | 97.1 / 98.6 | 7.2 / 7.6 | 2275.5 / 2305 | 331 / 331 |
| verify-record | 18.5 / 19.1 | 11.7 / 12 | 4.5 / 4.6 | 109.6 / 106.5 | 7.2 / 7.6 | 2265 / 2309.5 | 268 / 268 |
| hand-back-record | 18.2 / 18 | 11.6 / 11 | 4.5 / 4.5 | 100.2 / 98.3 | 6.9 / 7.3 | 2294.5 / 2286.5 | 1286 / 1286 |
| doc-put | 25.3 / 24.9 | 12.5 / 12.9 | 9.4 / 9.1 | 109.4 / 113 | 7.2 / 7.8 | 3112 / 3161.5 | 146 / 149 |
| question-ask | 25 / 25.3 | 12.8 / 13 | 9 / 9.2 | 112.6 / 111.3 | 7.4 / 7.7 | 3124.5 / 3162 | 1011 / 1011 |
| queue-upsert | 25.5 / 24.5 | 12.8 / 12.6 | 9.5 / 8.8 | 105.1 / 106.4 | 7.4 / 7.7 | 3129 / 3156 | 444 / 444 |
| commitment-add | 25.4 / 25.3 | 12.4 / 13.2 | 9.7 / 9.3 | 105.7 / 107.6 | 7.4 / 7.8 | 3131.5 / 3166 | 426 / 426 |

### Cold

| command | warm wall ms | cold wall ms | cold disk read KB |
|---|---|---|---|
| query:schema | 8 / 8.5 | 234.6 / 257.7 | 64 / 64 |
| query:units | 9.3 / 9.3 | 287.3 / 264.6 | 432 / 432 |
| query:plans | 85.8 / 85.2 | 735.5 / 874.7 | 133452 / 133452 |
| dock | 191.1 / 185.4 | 1083.5 / 1108.2 | 143964 / 143964 |
| leftover | 185.9 / 183.1 | 1063.3 / 1066.4 | 143964 / 143964 |

Median of 5 on a new clone of the store and a new copy of the binary. Not purged (needs sudo), so not a true cold disk. The 235 ms of the smallest query is mostly the first run of a new binary file (inferred: 64 KB was read).

### Statements

From a 654 build whose SQLite driver prints each statement. n=1. Syscalls and rows visited: not measured (tracing needs sudo).

| command | statements | BEGINs | whole-ledger loads | full scans | failed |
|---|---|---|---|---|---|
| (start) | 8 | 3 | 0 | 0 |  |
| query | 6 | 2 | 0 | 2 |  |
| project-resolve | 10 | 4 | 0 | 4 |  |
| unit-list | 5 | 2 | 0 | 0 |  |
| unit-state | 8 | 4 | 0 | 0 |  |
| dock | 36 | 4 | 1 | 29 |  |
| lane-list | 32 | 3 | 1 | 25 |  |
| queue-list | 38 | 5 | 1 | 30 |  |
| commitment-list | 10 | 4 | 0 | 5 |  |
| question-list | 2 | 1 | 0 | 0 | yes |
| doc-list | 10 | 4 | 0 | 4 |  |
| events-since | 8 | 3 | 0 | 2 |  |
| event-log | 7 | 3 | 0 | 0 |  |
| run-summary | 9 | 2 | 0 | 0 |  |
| leftover | 36 | 4 | 1 | 29 |  |
| session-report | 48 | 5 | 1 | 31 |  |
| event-record | 20 | 4 | 0 | 6 |  |
| start-record | 47 | 5 | 1 | 31 |  |
| run-receipt | 19 | 4 | 0 | 6 |  |
| unit-open | 54 | 6 | 1 | 31 |  |
| unit-plan | 22 | 5 | 0 | 6 |  |
| queue-upsert | 56 | 7 | 1 | 35 |  |
| question-ask | 56 | 7 | 1 | 35 |  |
| doc-put | 28 | 7 | 0 | 10 |  |
| (5 s idle) | 2 | 1 | 0 | 0 |  |

`question-list` failed here because the harness sent the child arguments its schema refuses; its cost is in the process table. The scans of `projects` and `project_paths` (at most 5 rows) are harmless; those of a whole-ledger load are not.

Plans of the plugin's queries:

- schema: SCAN schema_meta
- units: SEARCH units USING INDEX sqlite_autoindex_units_1 (repo=?); USE TEMP B-TREE FOR ORDER BY
- table-units: SEARCH units USING INDEX sqlite_autoindex_units_1 (repo=?)
- table-handbacks: SEARCH hand_backs USING INDEX sqlite_autoindex_hand_backs_1 (repo=?); USE TEMP B-TREE FOR LAST TERM OF ORDER BY
- table-verifications: SEARCH verifications USING INDEX sqlite_autoindex_verifications_1 (repo=?); USE TEMP B-TREE FOR LAST 2 TERMS OF ORDER BY
- batches: SEARCH verifications USING INDEX sqlite_autoindex_verifications_1 (repo=? AND run=?); USE TEMP B-TREE FOR ORDER BY
- sessions-dock: SEARCH sessions USING INDEX idx_sessions_unit (repo=?); USE TEMP B-TREE FOR ORDER BY
- sessions-parent: SEARCH sessions USING INDEX idx_sessions_unit (repo=?); USE TEMP B-TREE FOR ORDER BY
- sessions-since: SEARCH sessions USING INDEX idx_sessions_unit (repo=?); USE TEMP B-TREE FOR ORDER BY
- sessions-host-open: SEARCH sessions USING INDEX idx_sessions_open (host=?); USE TEMP B-TREE FOR ORDER BY
- step-roots: SCAN sessions; USE TEMP B-TREE FOR GROUP BY
- plans: SCAN commands
- question: SEARCH questions USING COVERING INDEX sqlite_autoindex_questions_1 (command_id=?)
- events after a cursor (every call, every 2 s): SEARCH events USING INTEGER PRIMARY KEY (rowid>?)
- events from 0 (the child's start): SEARCH events USING INTEGER PRIMARY KEY (rowid>?)

Findings: `plans` scans `commands`; `step-roots` scans `sessions`; the other session queries read every session of the repository through `idx_sessions_unit` and sort them. Every whole-ledger load also scans units, receipts, questions, event_log, commands and sessions.

## 3. What a tool call costs

Each server has one child, so an action starts **no new orchestrate process**. Each ledger call starts one `git` process, two when the tool also resolves the project.

| action | orchestrate calls | order |
|---|---|---|
| status | 7, plus the verdict reads (102 calls for 48 open units with a lane) | 3 table queries at once, the rest one after another |
| lane | 0 before its answer; 7 after it | in sequence |
| verify | 7 before its answer plus the verdict reads; 7 after | in sequence |
| verify of a named batch | 0 before its answer | - |
| land | 5 before its answer; 9 after (6 checks, 1 unit) | in sequence |
| dock refresh | 2 | at once, 2 s limit |
| queue check | 6 | mostly in sequence |
| settle pass | 1 a minute | - |
| a subagent's start and end | 5 | in sequence |
| commitments list, add, defer | 0: the plugin's own SQLite file | - |
| queue upsert | 0: the plugin's own JSON files | - |

Replayed on the copy:

| action | calls | wall ms | own CPU ms | git child CPU ms | Minstr |
|---|---|---|---|---|---|
| status (tables, ledger probe, lost work) | 7 | 85.2 / 79.7 | 38.7 / 35.1 | 42.7 / 41.8 | 249.5 / 247 |
| lane, off its answer | 7 | 236.5 / 246.7 | 240.2 / 248.2 | 37 / 41.9 | 3003.8 / 3013.5 |
| verify, before its answer | 7 | 242 / 237.6 | 241.9 / 240.9 | 40.6 / 41.3 | 2978.3 / 2990.8 |
| verify, off its answer | 7 | 137.9 / 130.3 | 100.6 / 97.1 | 36.9 / 36 | 1578.4 / 1578.2 |
| land, before its answer | 5 | 40.9 / 41.8 | 13.7 / 13.6 | 26.6 / 26.5 | 71.8 / 73.4 |
| land, off its answer (6 checks, 1 unit) | 9 | 84.1 / 75.8 | 31.9 / 26.7 | 47.9 / 45.1 | 144.3 / 143.8 |
| dock refresh | 2 | 17.4 / 19.4 | 8.6 / 9.3 | 9 / 10.5 | 59.7 / 58.5 |
| queue check | 6 | 64 / 64 | 27.7 / 28.5 | 32.6 / 33.5 | 218.2 / 214.4 |
| settle pass, each minute | 1 | 7.3 / 7 | 2.7 / 2.3 | 4.5 / 4.4 | 12.7 / 10.6 |
| a subagent's start and end | 5 | 810.3 / 764.3 | 898.4 / 875.6 | 30.3 / 28.9 | 11633.2 / 11633.7 |
| status and verify, the accepted verdict of 48 open units with a lane | 102 | 812.1 / 849.1 | 242.8 / 244.6 | 498.6 / 517.2 | 951 / 927.6 |

Status reads **no folder per unit** in mods d169b8fe: units, hand-backs and verifications come from three queries. What grows is one verdict query for each open unit and `git` state for each lane. The 24 s seen on hel with 3,769 unit folders is therefore not explained by this code; check which mods version hel runs.

Rate: an idle server makes 1 ledger call a minute, plus the child's own poll every 2 s, which starts no process. In active minutes the dock asked a median of 8 times, at most 204. The busiest minute held 65 writes.

### One lane, one verify

Replayed on scratch copies of three bases with a local origin, so a real fetch adds its network time. n=3 for mods and dotfiles, 1 for manna. The mods clone includes its 87 ms postcreate hook.

Lane, until it answers (the binary's 237 ms runs after the answer):

| base | files | workspace clone ms (work new) | git ms | workspace listing ms | orchestrate binary ms | total ms | clone share |
|---|---|---|---|---|---|---|---|
| mods | 18741 | 2848.8 | 212.7 | 13.8 | 0 | 3075.3 | 92.6% |
| dotfiles | 23416 | 3264.7 | 143.2 | 16.9 | 0 | 3424.8 | 95.3% |
| manna | 788926 | 136303.4 | 890.5 | 12.5 | 0 | 137206.4 | 99.3% |

Verify, until it answers:

| base | files | workspace clone ms (work new) | git ms | workspace listing ms | orchestrate binary ms | total ms | clone share |
|---|---|---|---|---|---|---|---|
| mods | 18741 | 3595.8 | 327 | 13.8 | 1054.1 | 4990.7 | 72.1% |
| dotfiles | 23416 | 3157.3 | 220.6 | 16.9 | 1054.1 | 4448.9 | 71.0% |
| manna | 788926 | 128311.3 | 1597.6 | 12.5 | 1054.1 | 130975.5 | 98.0% |

The clone alone (`cp -c -R`) took 143.9 s on manna, as long as all of `work new`: `work` adds nothing measurable. On manna everything else is 1% of a lane and 2% of a verify. The binary is about 1 s of a verify, which is a fifth to a quarter of it on the small bases.
Which repositories the 113 s and 160 s calls used is not known. Only manna is big enough: the next largest base, 199,521 files, would take about 33 s. The verify's extra 30 s over this replay is not explained; a loaded disk or the network fetch are guesses.

## 4. Growth

Installed binary, wall ms, n=5 calls or 3 processes. `-` is not run.
**\* The 100x store has `events` and `commands` at 10x only** (2.9 GB), because a full one would be about 16 GB on a disk with 16 to 27 GB free. Commands that load the whole ledger were left out there; they would need about 13 GB of memory (extrapolated).

| MCP call | 1x | 3x | 10x | 100x* |
|---|---|---|---|---|
| ping | 0 | 0.1 | 0.1 | 0.1 |
| project-resolve | 15.4 | 14.9 | 19.9 | 29.9 |
| query:schema | 7.5 | 7.2 | 10 | 13 |
| query:units | 9.8 | 12.8 | 21.2 | 34.1 |
| query:table-units | 8.3 | 12.1 | 24.3 | 17.1 |
| query:table-handbacks | 6.8 | 7.2 | 15 | 13.2 |
| query:table-verifications | 7.4 | 8.9 | 16.2 | 18.9 |
| query:batches | 7.6 | 8.1 | 11.3 | 15.1 |
| query:sessions-dock | 9 | 12.4 | 33.4 | 260.1 |
| query:sessions-parent | 16.6 | 25.4 | 39.1 | 494.5 |
| query:sessions-since | 10.5 | 25.6 | 32.3 | 441.4 |
| query:sessions-host-open | 7.2 | 8.9 | 12.1 | 36 |
| query:step-roots | 10.1 | 12 | 24 | 426.2 |
| query:plans | 81.3 | 247.7 | 706.2 | 1455.9 |
| query:question | 7.1 | 9.8 | 8.5 | 24.7 |
| query:schema without cwd | 6.9 | 8.8 | 7.9 | 25.2 |
| session-report | 202.2 | 610.1 | 1842.5 | - |
| event-record | 11.8 | 16.1 | 10.8 | 29.3 |
| start-record | 215.6 | 619.2 | 2012.3 | - |
| run-receipt | 8.4 | 11.8 | 10.2 | 52 |
| unit-open | 184.6 | 602.6 | 2060.4 | - |
| unit-plan | 6.8 | 12.4 | 41 | 22.8 |
| receipt-record | 6.7 | 8.8 | 21.9 | 19.8 |
| verify-record | 176.8 | 631.4 | 1844.3 | - |
| hand-back-record | 7.9 | 9.5 | 10.4 | 18.7 |
| doc-put | 14.6 | 17 | 21.3 | 41.9 |
| question-ask | 185.5 | 633.9 | 3203.6 | - |
| queue-upsert | 189.5 | 643.3 | 1734 | - |
| commitment-add | 188.1 | 660.9 | 1803.6 | - |

| CLI command | 1x | 3x | 10x | 100x* |
|---|---|---|---|---|
| project-resolve | 16.2 | 15.4 | 19.7 | 25.8 |
| unit-list | 9.2 | 10.8 | 14 | 26.2 |
| unit-state | 9.4 | 8.9 | 11.9 | 10.9 |
| dock | 191.1 | 711 | 2469.9 | - |
| lane-list | 173.4 | 586.6 | 2231.5 | - |
| queue-list | 187.9 | 574 | 1995.1 | - |
| commitment-list | 15 | 15.9 | 20.3 | - |
| question-list | 20.7 | 30.8 | 62.7 | - |
| question-list-open | 15.2 | 16.3 | 19.3 | - |
| decision-list | 8.3 | 10.1 | 10.7 | - |
| doc-list | 15.3 | 19 | 22.7 | 408.2 |
| doc-get | 14.4 | 16.4 | 16.5 | 25.3 |
| events-since-tail | 8.4 | 10.9 | 8.9 | 11.1 |
| events-since-0 | 10.3 | 12 | 15.9 | 1372.1 |
| event-log | 9.7 | 9.1 | 9.5 | 10.8 |
| run-summary | 8.4 | 9.3 | 10.1 | 10.5 |
| leftover | 185.9 | 646.6 | 2402.7 | - |
| edge-list | 8 | 8.9 | 9.1 | - |
| land-queue-list | 14.8 | 16.1 | 19.7 | - |
| host-status | 8.1 | 8.8 | 9.1 | - |
| host-readiness | 7.9 | 8.6 | 8.7 | - |

Child start: 269 ms and 254 MB at 1x, 849 ms and 725 MB at 3x, 4,799 ms and 2,464 MB at 10x.

Not flat: every write that reloads the ledger, `dock`, `lane-list`, `queue-list`, `leftover`, `plans`, the child's start (all linear), `question-list`, and at 100x the session queries, `step-roots`, `doc-list` and `events-since` from 0. Nearly flat: `unit-state`, `event-log`, `run-summary`, `events-since` near the end, `doc-get`, and the writes that reload nothing.

## 5. Size

Installed, by section: `__text` 12,202,436; `__gopclntab` 7,439,898 (Go's line tables, 32% of the file); `__go_type` 1,926,088; `__noptrdata` 481,153; `__rodata` 455,289 and 187,152; `__data` 173,314; `__LINKEDIT` 595,938. A further 33.6 MB is zero-filled memory from Go's FIPS random generator, not bytes in the file.

By package, from an unstripped 654 build with the trace patch (25140660 bytes of symbols in 252 packages; the shipped binaries are stripped). `runtime` includes the line tables.

| package | bytes |
|---|---|
| runtime | 7347613 |
| ergo.local/program/pkg/github_com/cevr/ergo/modules/orchestrate/orchestrate | 4991736 |
| (go: strings, itabs) | 2302456 |
| (other) | 2007772 |
| modernc.org/sqlite/lib | 1786022 |
| ergo.local/program/pkg/github_com/cevr/ergo/modules/orchestrate/orchestrate/orchestrateapi | 669376 |
| ergo.local/program/pkg/github_com/cevr/ergo/modules/orchestrate/orchestrate/orchestratecli | 591248 |
| ergo.local/program/shared | 504680 |
| ergo.local/program/pkg/github_com/cevr/ergo/modules/orchestrate/sqlite | 490112 |
| main | 393720 |
| github.com/cevr/ergo/runtime/v1 | 256008 |
| slices | 226640 |
| crypto/tls | 222851 |
| encoding/json/v2 | 140584 |
| net | 138032 |
| crypto/internal/fips140/nistec | 137648 |
| ergo.local/program/pkg/github_com/cevr/ergo/modules/orchestrate/orchestrate/orchestratemcp | 134976 |
| net/http/internal/http2 | 125963 |
| github.com/cevr/ergo/runtime/rt | 105376 |
| crypto/x509 | 96724 |

An empty program with the same imports weighs exactly what an empty program does (2,511,682 bytes with symbols, both): unused packages are dropped, so the weight is reached code. Empty, shipped form: 1,642,674 on the Go route, 170,258 native, 16,840 in C.

Raw rows of every run: `results/`. Run again with `bench/bench.sh`.

## Not measured

- Native route costs: it does not build.
- True cold cache, syscalls, file reads: need sudo.
- `host-status` and `host-readiness` when they succeed: here they answer `Unavailable`. `edge-list` on the installed binary: the harness has no `-input-json` form.
- Land beyond its ledger calls (its git and checks).
- A full 100x store.
- Digests hold only for this store copy, which is deleted (commands.md says how to compare binaries).
