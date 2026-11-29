# Native budgets receipt: the harness and its first numbers

NB-B0 (spec: [units](../specs/native-backend/units.md#nb-b0-budget-harness-buildcost-native-cachecost),
[budgets](../specs/native-backend/architecture.md#budgets-and-settled-forks-2026-11-27)).
Every number is a count: user-mode instructions or cache misses of the
whole process tree (perf_event_open), or bytes (`du -sb`). Never wall
time. A cell nobody measured reads **unmeasured** with what it waits for;
it is never 0. Each budget is a ratchet number that may only fall.

## How to read and rerun

- `go run ./scripts/buildcost native -subject PKG -cells [-edit body|signature] [-runs N]`
  runs `-runs` (default 3) cold `ergo build`s of the subject, each in an
  empty cache root (`ERGO_CACHE`; Go's own build cache stays warm), and
  with `-edit` one rebuild after an edit of a function the harness added
  to the main package. It prints each scenario's run of the least total.
- **Cells.** The measuring process opens a tree counter
  (`internal/opcount` `Tree`) and hands its descriptors to `ergo`
  (`ERGO_PERF_FDS`). `ergo` reads the same counter where a stage begins
  (`internal/stage` `Cell`) and writes the regions to the file
  `ERGO_STAGE_REGIONS` names (format: `internal/stage` `RegionsVariable`,
  the one place it is defined, for every build route). Today's marks (the
  Go route): front from the start of the build to the end of the check;
  backend from there to the link (lowering to Go, the patched toolchain,
  `go tool compile`); link (the link action); write (placing the output).
- **Conservation.** The records tile the span from ergo's first reading to
  its last: seq counts from 0, each begins where the one before ended, the
  last ends at the final reading. A lost, duplicated or reordered record
  is refused, never folded into a cell. The residual is its own cell: the
  work before the first named cell, and the tree's work outside the span
  (process start before ergo's first reading, exit after the last). The
  cells plus the residual equal the tree's total exactly; the law is
  `TestNativeCellsConserve` (seeded synthetic stage reports, against a
  reference model).
- **Ratchet.** `scripts/buildcost/native_ratchet.txt`, written only by
  `-lower`. `-ceiling` refuses a cell whose least of `-runs` is above its
  ratchet by more than its scenario's band: 5% cold, 20% for an edit
  (measured spread below). Cells under 1% of the total are not ratcheted.
  A cell over the owner's target is printed beside it for the subject
  `compiler/cmd/ergo`; NB-7 makes the targets refusals.
- `go run ./scripts/cachecost` prints the cache root's bytes by class;
  `-scenario SUBJECT` runs the store scenario (cold build, `ergo test ./...`,
  ten workspaces with one body edit each) in a fresh root; `-ceiling`
  refuses over 10 GiB (machine) or 200 MiB (scenario).
- An unknown `buildcost` subcommand exits 2.

## Build: the two-package subject (Go route)

Subject `compiler/cmd/nativeab/testdata/subject`, ergo at the lane's head
on main 65d5d7d16, go1.27.4, linux/amd64, empty Ergo cache root, Go's
build cache warm, host load 12 to 19 on 16 cores. Logs: the unit folder's
`ratchet-lower.log`, `ratchet-ceiling.log`.

| cell (instructions:u) | cold, empty store | rebuild after a body edit | target (subject `compiler/cmd/ergo`) |
|---|---:|---:|---|
| front (load, parse, check) | 39,519,115,185 | 206,709,299 | cold <= 1,950 M |
| backend (Go route: lower to Go, patched toolchain, compile) | 41,197,019,757 | 647,519,312 | cold <= 800 M |
| link | 390,042,094 | 477,777 (reused) | link + write cold <= 250 M |
| write | 102,296 | 221,045 | |
| residual | 2,676,187 | 2,588,111 | |
| **tree** | **81,108,955,519** | **857,515,544** | cold <= 3,000 M; edit <= 3 M (resident) |
| cache misses, tree | 298,480,920 | 2,175,482 | |

What it shows (measured unless marked): an empty store costs the Go route
about 81 G instructions for two small packages, nearly all of it Stage-0
work the native route deletes: the front checks the standard closure
(inferred: the `std` class is rebuilt in the empty root), and the backend
prepares the patched toolchain and compiles the generated Go. The spread
between runs: cold totals 81.5 to 82.5 G (1.2%); the edit rebuild's least
of three runs 857 M and 969 M (13%; source not found, a follow-up).

| cell | native route |
|---|---|
| front of the Ergo-written compiler | unmeasured: waits NB-7 (`ergo-stage2` builds the subject) |
| backend (`compiler/perceus` + `compiler/nativelower` + `compiler/objfmt` encode) | unmeasured: waits NB-4 wiring `ergo build` to the native route and writing regions (the format above) |
| link, in process | unmeasured: waits NB-1 (in-process link) |
| one-function edit in the resident compiler (`-resident`) | unmeasured: waits NB-11 |

## Subjects

| subject | definition | measured |
|---|---|---|
| `compiler/cmd/nativeab/testdata/subject` | two generated packages (nativeab's smoke) | above |
| `compiler/cmd/ergo` | the self-hosted compiler's package closure, the budgets' subject | unmeasured: the campaign is owed (BACKEND CRUNCH) |
| `wide` | MoonBit's build-matrix shape: 64 leaf packages of one function, no imports between them, one main importing all; the parallel-build subject (`-subject wide`, generated by `wideProgram`) | unmeasured: owed; one smoke build ran (cold tree 82,240,872,069, conserved; unit folder `wide-smoke.log`) |

## Store

`cachecost` of the workbox's cache root on 2026-11-28 (measured, the unit
folder's `green-cachecost.log`): 106,195,276,451 bytes in total; `go`
64.9 G, `toolchain` 22.3 G, `std` 15.3 G, `irc` 2.8 G, `gomod-examples`
535 M, `modules` 390 M, the rest under 25 M a class. Over the 10 GiB cap
by ten times; the Go classes go in NB-7.

| budget | number |
|---|---|
| the subject's scenario, cache root <= 200 MiB | unmeasured: owed (`cachecost -scenario compiler/cmd/ergo`); its ceiling waits NB-12 and NB-7 |
| the store's cap law | unmeasured: waits NB-12 |
| 0 bytes of artefacts in a work tree | unmeasured: waits NB-12 |
