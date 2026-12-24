# `std ./fs` under `bin/ergo-self test`: law-by-law seconds, counts, profiles, and cause attribution

obligations: 73
longest: hostdurableAgreement.DurableAgreesWithGo under hostdurableOnAgreement, over 600 s (unbounded solo 2666.0 s; 100 cases; 8,669,616 steps; 54,700 host calls; 10,700 fsyncs)
whole: 4452 s (exact 4451.63 s wall, 7013.06 s user, 191.55 s sys, 3010 MB peak RSS, exit 0, PASS (73 tests))

## Headline answer

- **Where the seconds go**: Across all 73 obligations of `std ./fs` (`whole: 4451.63 s` = 74 min 12 s on the lane's box), **>99% of wall time is inside the Go-lowered `nb2/interp` interpreter and Go GC**, NOT in host syscalls or `fsync`. All **150,506 host calls** take **9.94 s total (0.22%)** and all **13,941 `fsync` calls** (0 `fdatasync`) take **4.81 s total (0.11%, 345 µs/call)** on the lane box's ext4 `/tmp`.
- **Concentration**: Three laws account for **~88% of the entire package** (all three exceeded the 600 s solo bound):
  1. `hostdurableAgreement.DurableAgreesWithGo under hostdurableOnAgreement`: **2666.0 s** (44.4 min) — 8,669,616 steps, 54,700 host calls (5.21 s), **10,700 `fsync`s** (3.40 s, 76.8% of the package's `fsync`s).
  2. `entriesBodies.EntriesAgreeWithGo under entriesOnCase`: **1268.1 s** (21.1 min) — 11,553,868 steps, 27,484 host calls (0.34 s), 200 `fsync`s (0.08 s).
  3. `hostwritesBodies.WriteBodiesAgreeWithGo under hostwritesOnCase`: **724.3 s** (12.1 min) — 7,078,704 steps, 20,000 host calls (0.51 s), 600 `fsync`s (0.22 s).
  Next longest are `Files.LstatDirIsStatDir under onTestStd` (86.4 s net; 97.6 s for all 4 providers) and `Files.ReadIsRepeatable under onTestStd` (79.9 s net; 115.4 s for all 4 providers). Every other obligation of the remaining 68 finishes in 0.00–19.1 s net (6–30 s solo including 6.49 s startup).
- **Why the two `hel` stacks differed**: On `hel`, `/tmp` is **btrfs** (`/dev/md2`, 88% full) under multi-worker load, where `13,941` `fsync` calls (most from `DurableAgreesWithGo` and `runtime/v1/host.go:741` `fillSibling` calling `f.Sync()` on every `WriteFile`) stall for milliseconds each (explaining `/tmp/opencode/lod/cnt/base.fs` in `syscall.Fsync`), while `head.fs` (`callFrameOwned` -> `ergo__CloneFunc`) caught the interpreter's Go-lowering clone loop. Even with fast ext4 `fsync` (345 µs/call) on the lane's box, `std ./fs` still takes **4,452 s** because of Go-lowering deep clones in `nb2/interp`.
- **Relation to `roadmap/BOARD-1224` (causes cut tonight)**: All four `BOARD-1224` rows combined explain **~15–40 s (<1%)** of `whole: 4452 s`. None of them brings `std ./fs` inside the 1,500 s bound.
- **Uncut causes proven by `pprof` + direct A/B**: Eliminating the uncut by-value clones in `nb2/interp` (`driveHost` `rootArgs(*m)` -> `ergo__CloneMachine(*m)` compounded by `judgeInterp` reusing `mPre` across 100 cases without resetting `m.slices`/`m.ended`; `fiberTurns`/`runSwapped`/`runFiber`/`resumeQueued` -> `ergo__Clonefiber`/`ergo__Cloneframe` on every host-op park/resume; `callFrameOwned` -> `ergo__CloneProgram_2(m.P)` in `failTagFlat` and `ergo__CloneFunc`) cuts `whole` `std ./fs` from **4451.63 s to 237.74 s (18.7× speedup, −4214 s = 94.7% eliminated)** while producing bit-for-bit identical step counts, host calls, `fsync` counts, and `PASS (73 tests)`.

## Environment and method

- **Base commit**: `b532d28893` (no repository source files modified).
- **Execution host**: lane instabox VM via `vmrun.sh` (`Linux 6.18.60-instabox`, 8 vCPU, 14G scope, `/tmp` on ext4 `/dev/vdb`; `hel` host `/tmp` is btrfs `/dev/md2`).
- **Unmodified binary measurements**:
  - Built `bin/ergo-self` via `(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)`.
  - Unbounded whole-package run: `cd std && ERGO_STD=$PWD ../bin/ergo-self test --fresh -j 1 ./fs` -> **4451.63 s wall**, **7013.06 s user**, **191.55 s sys**, **3010 MB peak RSS**, **exit 0**, **`PASS (73 tests)`** (4 `(evaluated)` lines printed at 7.57 s; all 69 Tier-2 interpreter lines printed at 4451.60 s because `secondTierWrite` flushes after `JudgeOnHost` finishes).
  - Solo `-k` sweep: ran `cd std && ERGO_STD=$PWD ../bin/ergo-self test --fresh -j 1 -k '^<TITLE>$' ./fs` under a 600 s bound for all 57 distinct obligation titles covering all 73 obligations. For the 3 laws that exceeded 600 s, `SIGTERM` hit the `/usr/bin/time` wrapper at 600 s while `bin/ergo-self` continued to completion, giving both the cut-at-600-s status (`over 600 s`) and exact unbounded solo completion times (no deadlock; all 3 exited `ok`).
  - Multi-provider `-k` note: `compiler/testexec/evaluate.ergo:66` (`SelectsLine`) strips `" under <PROVIDER>"` at the first space, and `--law "law X under P"` exits 2 refused, so `-k '^TITLE$'` runs all 2 or 4 providers of a multi-provider law in one invocation (12 titles covering 28 obligations). Each individual provider's net execution time and exact counts were measured directly in the unmodified-semantics counter probe below and cross-checked against its title's unmodified `-k` wall time; its `std/fs:` line reports solo-equivalent seconds (`startup 6.49 s + collectCandidates 2.60 s + provider net`) alongside both the provider net time and the unmodified multi-provider `-k` title time.
- **Profiles, counts, and A/B measurements**:
  - Syscall counts & kernel times: `strace -f -c` on unmodified `bin/ergo-self`.
  - User-space flat cross-check: `perf record -F 99 -e cpu-clock:u` + `go tool addr2line bin/ergo-self` on unmodified `bin/ergo-self` (kernel `perf_event_paranoid = 2` refuses `-g` callchains).
  - Full 100 Hz Go call-graph CPU profiles (`runtime/pprof` via `go tool pprof`), exact per-obligation counts (steps, host calls, `fsync` calls and wall ms via `runtime/v1`, `load.TypeAt` calls, `interpFinishResult` inner/total calls, `callFrame` calls, `ergo__Clone*` counts), and causal A/B builds were collected from `../bin/ergo build -go-text` in a scratch folder outside the repository tree (zero source edits in the lane). For the 3 monster laws, 3-case runs confirmed bit-for-bit identical `pre_steps`, `ssa_steps`, `host_calls`, `fsync_calls`, `callframes`, `finish_inner`, and `ok` across the unmodified and clone-fixed builds before collecting exact 100-case counts.

## Startup breakdown (measured once)

| Stage / command | Wall | User / Sys / RSS | Printed counts |
|---|---:|---:|---|
| `CI=1 ../bin/ergo-self check --fresh ./fs` | 1.15 s | — | 807 files read, 16 parsed, 1 checked |
| `-k '^NO_SUCH_OBLIGATION$' ./fs` (discover + check + select) | 1.37 s | — | exits 1 before `eval.CompileProgram` |
| `--eval-kinds -k '^LinkFailureOfErrno$' ./fs` (`evaluator compiled` timestamp) | 6.55 s | — | `eval.CompileProgram` adds **~5.1 s** (`82` `load.TypeAt` calls, `10,300` `CloneTyper`, `82,103` `CloneStore`, `18` `CloneValArena`) |
| `-k '^LinkFailureOfErrno$' ./fs` (3 runs, 1 proved case, <1 ms law body) | **6.49 s median** (6.55, 6.49, 6.30 s) | 7.94 s / 0.61 s / 234 MB | **Startup baseline = 6.49 s** (`pprof`: `TypeAt` 59.95%, `CloneStore` 21.16%, `CloneTyper` 20.78%, GC 15.24%) |
| Tier-2 `collectCandidates` (once per Tier-2 run) | **2.16–3.36 s** (~2.60 s typical) | — | `24` `load.TypeAt` calls (1.75–2.73 s), `3,738` `CloneTyper`, `44,330` `CloneStore` |

## All 73 obligations of `std ./fs` (law by law)

Each line follows `std/fs: LAW[ under PROVIDER], N s, TIER` (with `over 600 s` where the 600 s solo bound was exceeded) plus exact printed counts (`cases`, `steps` = `pre_steps + ssa_steps` or evaluator `steps`, `host_calls`, `fsync`, and whether time is in the host's calls or the interpreter/evaluator).

std/fs: MapTextIsText, 6 s, evaluator (solo 6.10 s, net 0.00 s; cases=100; steps=29,400; host_calls=0; fsync=0; time in evaluator (0 host calls))
std/fs: MapTextSizesItsText, 6 s, evaluator (solo 6.24 s, net 0.00 s; cases=100; steps=30,500; host_calls=0; fsync=0; time in evaluator (0 host calls))
std/fs: LinkFailureOfErrno, 6 s, evaluator (solo 6.34 s, net 0.00 s; cases=1; steps=642; host_calls=0; fsync=0; time in evaluator (0 host calls))
std/fs: ScanBufferResetClearsState, 6 s, evaluator (solo 6.30 s, net 0.00 s; cases=1; steps=1,495; host_calls=0; fsync=0; time in evaluator (0 host calls))
std/fs: WalkDoesNotFollowALink, 11 s, interpreter (solo 10.52 s, net 0.81 s; cases=1; steps=9,053; host_calls=22; fsync=1; time in interpreter (host 1.7 ms, fsync 0.7 ms))
std/fs: WalkListsALinkOnce, 11 s, interpreter (solo 10.55 s, net 0.11 s; cases=1; steps=10,656; host_calls=26; fsync=1; time in interpreter (host 1.6 ms, fsync 0.7 ms))
std/fs: RemoveAllKeepsWhatALinkLeadsTo, 10 s, interpreter (solo 9.54 s, net 0.13 s; cases=1; steps=11,721; host_calls=36; fsync=1; time in interpreter (host 1.8 ms, fsync 0.9 ms))
std/fs: RemoveOfALinkKeepsItsTarget, 9 s, interpreter (solo 8.92 s, net 0.09 s; cases=1; steps=4,758; host_calls=14; fsync=1; time in interpreter (host 1.8 ms, fsync 1.4 ms))
std/fs: RenameOfALinkMovesTheLink, 9 s, interpreter (solo 8.90 s, net 0.11 s; cases=1; steps=5,331; host_calls=19; fsync=1; time in interpreter (host 2.0 ms, fsync 1.4 ms))
std/fs: LstatOfALinkUpIsTheLink, 9 s, interpreter (solo 9.26 s, net 0.06 s; cases=1; steps=2,044; host_calls=12; fsync=0; time in interpreter (host 0.3 ms, fsync 0.0 ms))
std/fs: LstatOfALinkOutIsTheLink, 9 s, interpreter (solo 9.22 s, net 0.03 s; cases=1; steps=669; host_calls=4; fsync=0; time in interpreter (host 0.1 ms, fsync 0.0 ms))
std/fs: LstatBelowALinkOutIsDenied, 9 s, interpreter (solo 9.09 s, net 0.03 s; cases=1; steps=414; host_calls=3; fsync=0; time in interpreter (host 0.1 ms, fsync 0.0 ms))
std/fs: RemoveBelowALinkOutIsDenied, 9 s, interpreter (solo 8.91 s, net 0.03 s; cases=1; steps=414; host_calls=3; fsync=0; time in interpreter (host 0.1 ms, fsync 0.0 ms))
std/fs: ReadDirThroughALinkOutIsDenied, 9 s, interpreter (solo 9.06 s, net 0.03 s; cases=1; steps=414; host_calls=3; fsync=0; time in interpreter (host 0.1 ms, fsync 0.0 ms))
std/fs: ScanRespectsOptionsHardlinksFiltersAndErrors, 23 s, interpreter (solo 23.49 s, net 19.05 s; cases=100; steps=4,084,973; host_calls=0; fsync=0; time in interpreter (0 host calls))
std/fs: Durable.AppendAndSyncKeepsOrder under onTestDisk, 13 s, interpreter (solo 13.13 s, net 2.95 s; cases=100; steps=196,552; host_calls=1,093; fsync=159; time in interpreter (host 71.9 ms, fsync 51.0 ms))
std/fs: Durable.CreateNewExcludesSecond under onTestDisk, 13 s, interpreter (solo 12.60 s, net 2.89 s; cases=100; steps=177,514; host_calls=889; fsync=50; time in interpreter (host 49.6 ms, fsync 28.7 ms))
std/fs: Durable.OpenExistingRefusesMissing under onTestDisk, 13 s, interpreter (solo 12.97 s, net 3.25 s; cases=100; steps=182,451; host_calls=1,149; fsync=96; time in interpreter (host 46.1 ms, fsync 23.5 ms))
std/fs: Durable.SyncRejectsWrongKind under onTestDisk, 12 s, interpreter (solo 12.38 s, net 2.19 s; cases=100; steps=147,849; host_calls=719; fsync=147; time in interpreter (host 52.6 ms, fsync 36.6 ms))
std/fs: Durable.WriteDurableReplacesWhole under onTestDisk, 12 s, interpreter (solo 11.63 s, net 1.73 s; cases=100; steps=158,530; host_calls=539; fsync=190; time in interpreter (host 66.8 ms, fsync 50.6 ms))
std/fs: Durable.WriteNewFileKeepsExisting under onTestDisk, 11 s, interpreter (solo 11.41 s, net 1.73 s; cases=100; steps=127,054; host_calls=506; fsync=102; time in interpreter (host 37.4 ms, fsync 25.6 ms))
std/fs: Entries.EntryAgreesWithLstat under onTestDisk, 11 s, interpreter (provider solo-equiv 10.72 s, net 1.63 s; title -k (2 providers) 16.45 s; cases=100; steps=82,785; host_calls=394; fsync=0; time in interpreter (host 5.1 ms, fsync 0.0 ms))
std/fs: Entries.EntryAgreesWithLstat under scanModelFresh, 12 s, interpreter (provider solo-equiv 11.93 s, net 2.84 s; title -k (2 providers) 16.45 s; cases=100; steps=487,794; host_calls=0; fsync=0; time in interpreter (0 host calls))
std/fs: Files.LstatDirIsStatDir under onLinkDisk, 10 s, interpreter (provider solo-equiv 10.16 s, net 1.07 s; title -k (4 providers) 97.56 s; cases=100; steps=36,626; host_calls=200; fsync=0; time in interpreter (host 4.4 ms, fsync 0.0 ms))
std/fs: Files.LstatDirIsStatDir under onTestDisk, 10 s, interpreter (provider solo-equiv 10.46 s, net 1.37 s; title -k (4 providers) 97.56 s; cases=100; steps=53,738; host_calls=198; fsync=0; time in interpreter (host 4.9 ms, fsync 0.0 ms))
std/fs: Files.LstatDirIsStatDir under onTestStd, 95 s, interpreter (provider solo-equiv 95.50 s, net 86.41 s; title -k (4 providers) 97.56 s; cases=100; steps=9,193,512; host_calls=4,595; fsync=0; time in interpreter (host 379.6 ms, fsync 0.0 ms))
std/fs: Files.LstatDirIsStatDir under scanModelFresh, 13 s, interpreter (provider solo-equiv 12.63 s, net 3.54 s; title -k (4 providers) 97.56 s; cases=100; steps=480,315; host_calls=0; fsync=0; time in interpreter (0 host calls))
std/fs: Files.ReadIsRepeatable under onLinkDisk, 11 s, interpreter (provider solo-equiv 10.60 s, net 1.51 s; title -k (4 providers) 115.42 s; cases=100; steps=55,244; host_calls=392; fsync=0; time in interpreter (host 8.9 ms, fsync 0.0 ms))
std/fs: Files.ReadIsRepeatable under onTestDisk, 11 s, interpreter (provider solo-equiv 11.10 s, net 2.01 s; title -k (4 providers) 115.42 s; cases=100; steps=72,584; host_calls=388; fsync=0; time in interpreter (host 10.5 ms, fsync 0.0 ms))
std/fs: Files.ReadIsRepeatable under onTestStd, 89 s, interpreter (provider solo-equiv 88.94 s, net 79.85 s; title -k (4 providers) 115.42 s; cases=100; steps=9,213,944; host_calls=4,792; fsync=0; time in interpreter (host 326.9 ms, fsync 0.0 ms))
std/fs: Files.ReadIsRepeatable under scanModelFresh, 12 s, interpreter (provider solo-equiv 12.07 s, net 2.98 s; title -k (4 providers) 115.42 s; cases=100; steps=484,896; host_calls=0; fsync=0; time in interpreter (0 host calls))
std/fs: Owns.OwnershipAgreesWithEntry under onTestDisk, 12 s, interpreter (solo 11.56 s, net 2.06 s; cases=100; steps=112,918; host_calls=596; fsync=0; time in interpreter (host 7.3 ms, fsync 0.0 ms))
std/fs: Pages.PagesCoverTheFolder under onTestDisk, 11 s, interpreter (solo 11.45 s, net 1.66 s; cases=100; steps=109,727; host_calls=386; fsync=0; time in interpreter (host 5.5 ms, fsync 0.0 ms))
std/fs: Root.LeavingEscapes under onTestRoot, 10 s, interpreter (provider solo-equiv 10.27 s, net 1.18 s; title -k (2 providers) 22.56 s; cases=100; steps=66,700; host_calls=600; fsync=0; time in interpreter (host 2.8 ms, fsync 0.0 ms))
std/fs: Root.LeavingEscapes under onTestRootDurable, 14 s, interpreter (provider solo-equiv 14.27 s, net 5.18 s; title -k (2 providers) 22.56 s; cases=100; steps=161,416; host_calls=1,000; fsync=0; time in interpreter (host 5.7 ms, fsync 0.0 ms))
std/fs: RootDurable.LeavingEscapes under onTestRootDurable, 27 s, interpreter (solo 27.25 s, net 14.11 s; cases=100; steps=551,816; host_calls=2,400; fsync=0; time in interpreter (host 15.6 ms, fsync 0.0 ms))
std/fs: RootDurable.RootDurableExcludesAndReplaces under onTestRootDurable, 20 s, interpreter (solo 19.88 s, net 9.31 s; cases=100; steps=348,216; host_calls=1,800; fsync=400; time in interpreter (host 193.8 ms, fsync 135.2 ms))
std/fs: RootWrites.LeavingEscapes under onTestRootDurable, 13 s, interpreter (provider solo-equiv 13.43 s, net 4.34 s; title -k (2 providers) 21.16 s; cases=100; steps=146,716; host_calls=900; fsync=0; time in interpreter (host 2.8 ms, fsync 0.0 ms))
std/fs: RootWrites.LeavingEscapes under onTestRootWrites, 10 s, interpreter (provider solo-equiv 10.02 s, net 0.93 s; title -k (2 providers) 21.16 s; cases=100; steps=56,800; host_calls=500; fsync=0; time in interpreter (host 0.9 ms, fsync 0.0 ms))
std/fs: Scans.ScanAgreesWithReadDir under onTestDisk, 12 s, interpreter (provider solo-equiv 11.99 s, net 2.90 s; title -k (2 providers) 25.97 s; cases=100; steps=147,988; host_calls=798; fsync=0; time in interpreter (host 17.6 ms, fsync 0.0 ms))
std/fs: Scans.ScanAgreesWithReadDir under scanModelFresh, 15 s, interpreter (provider solo-equiv 15.44 s, net 6.35 s; title -k (2 providers) 25.97 s; cases=100; steps=1,891,926; host_calls=0; fsync=0; time in interpreter (0 host calls))
std/fs: Writes.CrossDeviceMovesNothing under onLinkDisk, 10 s, interpreter (provider solo-equiv 10.15 s, net 1.06 s; title -k (2 providers) 17.81 s; cases=100; steps=49,229; host_calls=382; fsync=69; time in interpreter (host 30.7 ms, fsync 23.6 ms))
std/fs: Writes.CrossDeviceMovesNothing under onTestDisk, 10 s, interpreter (provider solo-equiv 10.46 s, net 1.37 s; title -k (2 providers) 17.81 s; cases=100; steps=66,028; host_calls=365; fsync=64; time in interpreter (host 30.5 ms, fsync 22.6 ms))
std/fs: Writes.LostTransportIsFailed under onLinkDisk, 10 s, interpreter (provider solo-equiv 10.22 s, net 1.13 s; title -k (2 providers) 17.93 s; cases=100; steps=54,140; host_calls=438; fsync=132; time in interpreter (host 51.7 ms, fsync 39.0 ms))
std/fs: Writes.LostTransportIsFailed under onTestDisk, 11 s, interpreter (provider solo-equiv 10.55 s, net 1.46 s; title -k (2 providers) 17.93 s; cases=100; steps=68,370; host_calls=385; fsync=110; time in interpreter (host 60.6 ms, fsync 44.4 ms))
std/fs: Writes.MkdirAllIsIdempotent under onLinkDisk, 11 s, interpreter (provider solo-equiv 10.65 s, net 1.56 s; title -k (2 providers) 17.81 s; cases=100; steps=140,822; host_calls=621; fsync=0; time in interpreter (host 11.5 ms, fsync 0.0 ms))
std/fs: Writes.MkdirAllIsIdempotent under onTestDisk, 11 s, interpreter (provider solo-equiv 11.37 s, net 2.28 s; title -k (2 providers) 17.81 s; cases=100; steps=202,484; host_calls=748; fsync=0; time in interpreter (host 19.5 ms, fsync 0.0 ms))
std/fs: Writes.MkdirThenExists under onLinkDisk, 10 s, interpreter (provider solo-equiv 10.11 s, net 1.02 s; title -k (2 providers) 16.65 s; cases=100; steps=71,144; host_calls=340; fsync=0; time in interpreter (host 3.9 ms, fsync 0.0 ms))
std/fs: Writes.MkdirThenExists under onTestDisk, 11 s, interpreter (provider solo-equiv 10.58 s, net 1.49 s; title -k (2 providers) 16.65 s; cases=100; steps=91,748; host_calls=357; fsync=0; time in interpreter (host 8.0 ms, fsync 0.0 ms))
std/fs: Writes.RemoveThenNotFound under onLinkDisk, 10 s, interpreter (provider solo-equiv 9.93 s, net 0.84 s; title -k (2 providers) 14.74 s; cases=100; steps=31,542; host_calls=195; fsync=0; time in interpreter (host 2.1 ms, fsync 0.0 ms))
std/fs: Writes.RemoveThenNotFound under onTestDisk, 10 s, interpreter (provider solo-equiv 10.14 s, net 1.05 s; title -k (2 providers) 14.74 s; cases=100; steps=50,232; host_calls=201; fsync=0; time in interpreter (host 2.3 ms, fsync 0.0 ms))
std/fs: Writes.RenameMoves under onLinkDisk, 10 s, interpreter (provider solo-equiv 10.37 s, net 1.28 s; title -k (2 providers) 14.50 s; cases=100; steps=61,958; host_calls=517; fsync=53; time in interpreter (host 30.5 ms, fsync 20.8 ms))
std/fs: Writes.RenameMoves under onTestDisk, 11 s, interpreter (provider solo-equiv 11.04 s, net 1.95 s; title -k (2 providers) 14.50 s; cases=100; steps=88,086; host_calls=615; fsync=64; time in interpreter (host 48.9 ms, fsync 32.8 ms))
std/fs: durableBodies.RawWriteNewAndSyncContract under durableOnCase, 9 s, interpreter (solo 9.47 s, net 0.45 s; cases=1; steps=308; host_calls=8; fsync=1; time in interpreter (host 2.9 ms, fsync 2.7 ms))
std/fs: entriesBodies.EntriesAgreeWithGo under entriesOnCase, over 600 s, interpreter (unbounded solo 1268.1 s; cases=100; steps=11,553,868; host_calls=27,484; fsync=200; time in interpreter (host 336.6 ms, fsync 83.1 ms))
std/fs: fsBodies.CloneFileMatchesCopyOrUnsupported under fsOnCase, 14 s, interpreter (solo 14.09 s, net 0.38 s; cases=1; steps=3,668; host_calls=30; fsync=5; time in interpreter (host 1.6 ms, fsync 1.2 ms))
std/fs: fsBodies.CloneFileMutationIsIsolated under fsOnCase, 14 s, interpreter (solo 13.67 s, net 0.34 s; cases=1; steps=1,102; host_calls=4; fsync=1; time in interpreter (host 0.7 ms, fsync 0.6 ms))
std/fs: fsBodies.HostBodiesAgreeWithGo under fsOnCase, 30 s, interpreter (solo 29.55 s, net 10.99 s; cases=100; steps=1,247,704; host_calls=1,600; fsync=0; time in interpreter (host 674.2 ms, fsync 0.0 ms))
std/fs: fsBodies.MapBoundedAgreesWithGo under fsOnCase, 18 s, interpreter (solo 17.83 s, net 2.95 s; cases=100; steps=368,854; host_calls=1,264; fsync=0; time in interpreter (host 20.6 ms, fsync 0.0 ms))
std/fs: fsBodies.MapFileAgreesWithGo under fsOnCase, 16 s, interpreter (solo 16.36 s, net 2.14 s; cases=100; steps=186,148; host_calls=650; fsync=0; time in interpreter (host 342.7 ms, fsync 0.0 ms))
std/fs: fsEntryKindCheck.ReadEntryDistinguishesSymlinkFromFile under fsOnEntryKind, 19 s, interpreter (solo 19.43 s, net 4.00 s; cases=100; steps=267,322; host_calls=1,600; fsync=100; time in interpreter (host 89.0 ms, fsync 51.8 ms))
std/fs: hostdurableAgreement.DurableAgreesWithGo under hostdurableOnAgreement, over 600 s, interpreter (unbounded solo 2666.0 s; cases=100; steps=8,669,616; host_calls=54,700; fsync=10,700; time in interpreter (host 5214.7 ms, fsync 3402.4 ms))
std/fs: hostwritesBodies.WriteBodiesAgreeWithGo under hostwritesOnCase, over 600 s, interpreter (unbounded solo 724.3 s; cases=100; steps=7,078,704; host_calls=20,000; fsync=600; time in interpreter (host 513.4 ms, fsync 215.1 ms))
std/fs: linkClauses.LinkMakesOneFile under onLinkClauses, 14 s, interpreter (solo 13.96 s, net 5.60 s; cases=100; steps=292,884; host_calls=2,600; fsync=200; time in interpreter (host 130.9 ms, fsync 81.0 ms))
std/fs: linker.PlantMakesALink under onLinkDisk, 11 s, interpreter (solo 10.54 s, net 1.47 s; cases=100; steps=83,422; host_calls=600; fsync=0; time in interpreter (host 8.5 ms, fsync 0.0 ms))
std/fs: ownershipBodies.OwnershipAgreesWithGo under ownershipOnCase, 22 s, interpreter (solo 21.72 s, net 10.67 s; cases=100; steps=258,644; host_calls=1,400; fsync=200; time in interpreter (host 142.7 ms, fsync 79.6 ms))
std/fs: relativeRootCheck.RelativeRootConfinesAsItsAbsolute under relativeRootCase, 22 s, interpreter (solo 21.52 s, net 10.78 s; cases=100; steps=470,984; host_calls=3,656; fsync=200; time in interpreter (host 471.1 ms, fsync 313.5 ms))
std/fs: rootAgreement.RootAgreesWithGo under onRootAgreement, 17 s, interpreter (solo 17.32 s, net 4.07 s; cases=1; steps=499,440; host_calls=2,680; fsync=11; time in interpreter (host 43.2 ms, fsync 3.9 ms))
std/fs: rootOpeningCheck.OpeningIsConfined under outsideTestRoot, 13 s, interpreter (solo 12.97 s, net 0.52 s; cases=1; steps=1,293; host_calls=11; fsync=0; time in interpreter (host 0.1 ms, fsync 0.0 ms))
std/fs: rootRemoveCases.RootRemoveAllCases under onRootRemoveCases, 12 s, interpreter (solo 11.55 s, net 0.86 s; cases=1; steps=79,471; host_calls=510; fsync=24; time in interpreter (host 16.4 ms, fsync 7.6 ms))
std/fs: testStdCheck.TestStdConfinesToStdAndRefusesEscape under onTestStd, 13 s, interpreter (solo 12.92 s, net 0.81 s; cases=1; steps=91,732; host_calls=44; fsync=0; time in interpreter (host 1.5 ms, fsync 0.0 ms))
std/fs: treeRecordedCheck.TreeAgreesWithRecordedGo under onTreeRecorded, 17 s, interpreter (solo 16.59 s, net 2.75 s; cases=10; steps=1,490,301; host_calls=585; fsync=25; time in interpreter (host 237.5 ms, fsync 8.5 ms))
std/fs: writeRecordedCheck.WriteAgreesWithRecordedGo under writeRecordedOnBodies, 19 s, interpreter (solo 19.26 s, net 5.26 s; cases=1; steps=1,286,418; host_calls=940; fsync=33; time in interpreter (host 61.2 ms, fsync 15.1 ms))

### Aggregate counts across all 73 obligations

- **Obligations judged**: **73** (4 `evaluator`, 69 `interpreter`, 0 `compiled`; `hand_on = 0`).
- **Total steps executed**: **63,845,761** (30,983,878 pre-SSA + evaluator, 32,861,883 SSA replay).
- **Total host calls made**: **150,506** taking **9.94 s** wall (**0.22%** of whole 4451.63 s).
- **Total `fsync` calls**: **13,941** (0 `fdatasync`) taking **4.81 s** wall (**0.11%** of whole 4451.63 s; mean **345 µs/call** on ext4). Cross-checks against `strace -f -c` on unmodified `bin/ergo-self` match to the exact syscall: `WalkDoesNotFollowALink` = 1, `Durable.WriteDurableReplacesWhole` = 190, `Files.ReadIsRepeatable` = 0.
- **Total Tier-2 `lowerLaw` time**: **33.41 s**, of which **24.94 s** is **447** `load.TypeAt` calls inside `lowerMemberProgram`.
- **Total `callFrame` calls**: **3,190,925**; total `interpFinishResult` calls: **2,498,370** (**2,478,168** inner returns at `hostDepth != 0 || fb.st.top != 0`, **99.2%**).

### Multi-provider titles (`-k '^TITLE$'` unmodified wall vs per-provider net splits)

| Title | Providers | Unmodified `-k` wall | Sum of provider net (lower + run) | Per-provider breakdown |
|---|---:|---:|---:|---|
| `Entries.EntryAgreesWithLstat` | 2 | 16.45 s | 4.47 s | onTestDisk: 1.63 s (82,785 steps, 394 host); scanModelFresh: 2.84 s (487,794 steps, 0 host) |
| `Files.LstatDirIsStatDir` | 4 | 97.56 s | 92.38 s | onLinkDisk: 1.07 s (36,626 steps, 200 host); onTestDisk: 1.37 s (53,738 steps, 198 host); onTestStd: 86.41 s (9,193,512 steps, 4,595 host); scanModelFresh: 3.54 s (480,315 steps, 0 host) |
| `Files.ReadIsRepeatable` | 4 | 115.42 s | 86.34 s | onLinkDisk: 1.51 s (55,244 steps, 392 host); onTestDisk: 2.01 s (72,584 steps, 388 host); onTestStd: 79.85 s (9,213,944 steps, 4,792 host); scanModelFresh: 2.98 s (484,896 steps, 0 host) |
| `Root.LeavingEscapes` | 2 | 22.56 s | 6.36 s | onTestRoot: 1.18 s (66,700 steps, 600 host); onTestRootDurable: 5.18 s (161,416 steps, 1,000 host) |
| `RootWrites.LeavingEscapes` | 2 | 21.16 s | 5.27 s | onTestRootDurable: 4.34 s (146,716 steps, 900 host); onTestRootWrites: 0.93 s (56,800 steps, 500 host) |
| `Scans.ScanAgreesWithReadDir` | 2 | 25.97 s | 9.26 s | onTestDisk: 2.90 s (147,988 steps, 798 host); scanModelFresh: 6.35 s (1,891,926 steps, 0 host) |
| `Writes.CrossDeviceMovesNothing` | 2 | 17.81 s | 2.43 s | onLinkDisk: 1.06 s (49,229 steps, 382 host); onTestDisk: 1.37 s (66,028 steps, 365 host) |
| `Writes.LostTransportIsFailed` | 2 | 17.93 s | 2.60 s | onLinkDisk: 1.13 s (54,140 steps, 438 host); onTestDisk: 1.46 s (68,370 steps, 385 host) |
| `Writes.MkdirAllIsIdempotent` | 2 | 17.81 s | 3.84 s | onLinkDisk: 1.56 s (140,822 steps, 621 host); onTestDisk: 2.28 s (202,484 steps, 748 host) |
| `Writes.MkdirThenExists` | 2 | 16.65 s | 2.52 s | onLinkDisk: 1.02 s (71,144 steps, 340 host); onTestDisk: 1.49 s (91,748 steps, 357 host) |
| `Writes.RemoveThenNotFound` | 2 | 14.74 s | 1.90 s | onLinkDisk: 0.84 s (31,542 steps, 195 host); onTestDisk: 1.05 s (50,232 steps, 201 host) |
| `Writes.RenameMoves` | 2 | 14.50 s | 3.23 s | onLinkDisk: 1.28 s (61,958 steps, 517 host); onTestDisk: 1.95 s (88,086 steps, 615 host) |

Notice that `onTestStd` accounts for **93.5%** of `Files.LstatDirIsStatDir` (86.41 s of 92.38 s net) and **92.5%** of `Files.ReadIsRepeatable` (79.85 s of 86.34 s net) because `fs.NewTestStd()` exercises ~4,600–4,800 host calls across 9.2M steps, triggering ~4,600–4,800 `ergo__CloneMachine` calls.

## Profiles of the three longest laws

All three longest laws were profiled with 100 Hz Go `runtime/pprof` (65 s capture on unmodified lowered Go, ~93–97 CPU-seconds of samples across main + GC workers), `strace -f -c` (120 s on unmodified `bin/ergo-self`), and `runtime/v1` exact `fsync`/`host` wall timers across all 100 cases. (`DurableAgreesWithGo` was also cross-checked with unmodified `perf record -F 99 -e cpu-clock:u` + `go tool addr2line`: leaf PCs matched `pprof`: `ergo__CloneV` 15.6%, `runtime.memclrNoHeapPointers` 14.4%, `ergo__CloneSlice_326` 9.7%, GC/sweep/alloc >50%, `ergo__CloneFunc` 1.9%.)

| Law (unbounded solo) | Share in `fsync` (wall / `pprof`) | Share in all host calls (wall / `pprof`) | Share in interpreter frames (`callFrameOwned` / `fiberTurns`+`runSwapped`) | Share in copies (`Clone*` + `maps.Clone`, `pprof` cum%) | Share in Go GC (`gcBgMarkWorker` / `mallocgc`) |
|---|---:|---:|---:|---:|---:|
| 1. `hostdurableAgreement.DurableAgreesWithGo` (2666.0 s; 54,700 host, 10,700 `fsync`, 8.67M steps) | **0.13% wall** (3.40 s / 2666 s; `strace` 0.10%: 1,068 calls in 120 s @ 109 µs) | **0.20% wall** (5.21 s / 2666 s; `pprof` `performHostFullOp` **0.25%**) | `callFrameOwned` **8.45%**; `fiberTurns` **35.45%** / `runSwapped` **23.36%** (dominated by `Clonefiber`/`Cloneframe`) | **`CloneSlice_326` 47.46%**, **`CloneV` 46.75%**, **`Cloneframe` 44.44%**, **`Clonefiber` 42.46%**, `CloneFunc` 7.30% | `mallocgc` **30.78%**; GC workers **~27%** |
| 2. `entriesBodies.EntriesAgreeWithGo` (1268.1 s; 27,484 host, 200 `fsync`, 11.55M steps) | **0.007% wall** (0.083 s / 1268 s; `pprof` `Fsync` **0.01%**) | **0.027% wall** (0.337 s / 1268 s; `strace` ~1.7% incl. strace overhead) | `callFrameOwned` **3.95%**; `driveHost` **55.32%** (94.1% inside `CloneMachine`) | **`CloneMachine` 52.07%**, **`CloneSlice_326` 46.73%**, **`CloneV` 42.53%**, `CloneSlice_46` 41.87%, `maps.Clone` 14.34%, `CloneFunc` 4.05% | `gcBgMarkWorker` **23.70%**; `mallocgc` **20.86%** |
| 3. `hostwritesBodies.WriteBodiesAgreeWithGo` (724.3 s; 20,000 host, 600 `fsync`, 7.08M steps) | **0.030% wall** (0.215 s / 724 s; `strace` 0.07%: 183 calls in 120 s @ 444 µs) | **0.071% wall** (0.513 s / 724 s; `strace` ~0.7% incl. strace overhead) | `callFrameOwned` **5.60%**; `driveHost` **55.37%** (82.5% inside `CloneMachine`) | **`CloneSlice_326` 48.15%**, **`CloneMachine` 45.66%**, **`CloneV` 39.37%**, `maps.Clone` 23.27%, `Cloneframe` 15.51%, `CloneFunc` 5.16% | `gcBgMarkWorker` **20.61%**; `mallocgc` **22.63%** |
| 4 (ref). `Files.ReadIsRepeatable` (115.4 s; 4 providers, 5,572 host, 0 `fsync`) | **0.00%** (0 calls) | **0.30% wall** (0.346 s) | `callFrameOwned` **8.10%**; `driveHost` **54.56%** (95.0% in `CloneMachine`) | **`CloneMachine` 51.86%**, `CloneSlice_326` 51.55%, `CloneV` 44.03%, `maps.Clone` 36.38%, `CloneFunc` 3.84% | `gcBgMarkWorker` **22.51%**; `mallocgc` **16.91%** |
| 5 (ref). `Files.LstatDirIsStatDir` (97.6 s; 4 providers, 4,993 host, 0 `fsync`) | **0.00%** (0 calls) | **0.40% wall** (0.389 s) | `callFrameOwned` **8.28%**; `driveHost` **53.90%** (95.3% in `CloneMachine`) | **`CloneMachine` 51.40%**, `CloneSlice_326` 50.82%, `CloneV` 42.60%, `maps.Clone` 35.67%, `CloneFunc` 4.09% | `gcBgMarkWorker` **22.29%**; `mallocgc` **16.63%** |

*(Note: `pprof` cumulative percentages on multi-goroutine Go runs sum over main goroutine + concurrent `gcBgMarkWorker` CPU; total samples are ~141–149% of wall seconds. Therefore `driveHost` ~54% + `gcBgMarkWorker` ~23% accounts for ~77% of all CPU cycles, i.e. ~85–95% of wall time.)*

### Host-op breakdowns for the three longest laws (100 cases each)

- **`DurableAgreesWithGo`** (54,700 host calls, 10,700 `fsync`s): `ergo_root_write` 10,600; `ergo_fs_file_op` 9,700; `ergo_fs_write_file` 6,900; `ergo_fs_confine` 5,800; `ergo_fs_remove` 5,300; `ergo_fs_lstat` 4,600; `ergo_fs_confine_last` 3,600; `ergo_fs_read_file` 3,300; `ergo_fs_mkdir` 1,300; `ergo_fs_chmod` 1,000; `ergo_fs_symlink` 1,000; `ergo_fs_read_dir` 800; `ergo_root_stat` 400; `ergo_root_open` 200; `ergo_root_open_root` 200.
- **`EntriesAgreeWithGo`** (27,484 host calls, 200 `fsync`s): `ergo_fs_dir_page` 11,584; `ergo_fs_lstat` 3,400; `ergo_fs_lstat_entry` 3,400; `ergo_fs_readlink` 3,400; `ergo_fs_resolve` 3,400; `ergo_fs_symlink` 2,000; `ergo_fs_write_file` 200; `ergo_fs_mkdir` 100.
- **`WriteBodiesAgreeWithGo`** (20,000 host calls, 600 `fsync`s): `ergo_fs_stat` 5,804; `ergo_fs_mkdir` 3,498; `ergo_fs_chmod` 3,290; `ergo_fs_write_file` 1,800; `ergo_fs_read_dir` 1,200; `ergo_fs_read_file` 1,200; `ergo_fs_rename` 1,200; `ergo_fs_lstat` 1,008; `ergo_fs_remove` 1,000.

## Attribution to causes already cut tonight (`roadmap/BOARD-1224`)

| `BOARD-1224` row | Mechanism | Measured count on `std ./fs` | Seconds explained in `whole` (4452 s) | Proof |
|---|---|---|---:|---|
| 1. Arena copies (`EVAL-AND-MACHINELAWS-REWIND-VALARENA-...`) | `RunPropertyTarget` ValArena leak & `machinelawsDecide` BFS arena clones | `0` machine laws; `18` `CloneValArena` in startup, `0` during law execution | **0 s (0.0%)** | All 4 evaluated laws finish in <10 ms total; 0 `CloneValArena` calls in any obligation. |
| 2. `load.TypeAt` (`NB2-LAWS-CACHES-TYPEAT-...`) | Uncached `load.TypeAt` in `collectCandidates` / `buildParamRef` | `24` `TypeAt` calls in `collectCandidates` (1.75–2.73 s once per run) | **~2 s (0.05%)** | `PHASE\|collect_candidates` measured 2.16–3.36 s total (`typeat=24`). Note: `lowerMemberProgram` (`laws.ergo:1879`) separately calls `load.TypeAt` **447 times (24.94 s)** because it does not share `pbCache`; that site is outside `BOARD-1224` row 2's `buildParamRef`/`collectCandidates` scope. |
| 3. `interpFinishResult` (`NB2-INTERP-GUARDS-INTERPFINISHRESULT-...`) | `ORet`/`OFail` calling `interpFinishResult(*m, *fb, ...)` on inner returns | `2,478,168` inner returns of `2,498,370` total (99.2%) | **~0–20 s (<0.5%)** | In `std ./fs`, Go lowering passes `arg_26 := *m; arg_27 := *fb` by shallow copy (NOT `ergo__CloneMachine`/`ergo__Clonefiber`) and inner returns hold small `V`s. `pprof` shows `interpFinishResultOwned` = **0.01%**, `CloneResult_3` <0.6%; direct A/B (`AB_CAUSE3_3` vs `BASE3`) moved 3-case `DurableAgreesWithGo` 19.54 s -> 19.50 s (−0.2%), `EntriesAgreeWithGo` 1.20 s -> 1.32 s, `WriteBodiesAgreeWithGo` 1.38 s -> 1.38 s. |
| 4. Checker helpers (`CHECK-EXPR-PASSES-TYPER-AND-STORE-BY-MUT-REF-...`) | `*t` (`Typer`) & `*s` (`Store`) value copies in 9 hot `check/expr` helpers | Startup: `10,300` `CloneTyper`, `82,103` `CloneStore` across 82 `TypeAt` calls; `collectCandidates`: `3,738` / `44,330`; `lowerMemberProgram`: across 447 `TypeAt` calls | **~13–15 s (0.3%)** in `whole` (~2.5–3 s startup + ~1 s `collect` + ~10 s `lowerLaw`; saves ~150–170 s across 57 solo runs) | `Startup` `pprof`: `CloneStore` 21.16% + `CloneTyper` 20.78% = 41.9% of startup CPU (~2.5–3 s of 6.5 s). |
| **All four `BOARD-1224` rows combined** | — | — | **~15–40 s (<1%)** | **No speed row is duplicated**: `std ./fs` stays at **~4,410+ s** after all four `BOARD-1224` rows land. |

## Uncut causes that explain ~95% of `std ./fs` (speed rows to cut from this receipt)

1. **Uncut Cause A — `driveHost` clones the entire `Machine` on every host op, compounded by unbounded `mPre` accumulation across 100 cases (largest cause in `EntriesAgreeWithGo`, `WriteBodiesAgreeWithGo`, and `Files.* under onTestStd`; major in `DurableAgreesWithGo`)**:
   - **Sites**: `compiler/nb2/interp/host.ergo:521` (`let opArgs = rootArgs(*m, op, raw)` lowers to `ergo__CloneMachine(*m).rootArgs(...)` on every one of the **150,506** host calls; same at `host.ergo:487` in inits) AND `compiler/nb2/laws/laws.ergo:1942` (`judgeInterp` creates `mPre = interp.New(probed, steps)` once outside `for args in plan.Cases` and never resets `mPre.slices`, `mPre.sliceVers`, `mPre.cells`, or `mPre.ended` between cases).
   - **Quadratic blowup**: Every case appends slices to `mPre.slices` and finished fibers to `mPre.ended`. Because `ergo__CloneMachine(*m)` deep-clones `m.slices` (`[][]V` -> `[]V` -> `V` -> `maps.Clone(Box)`) and `m.ended` on every host call, per-case cost grows linearly with case index ($O(C^2 \cdot H)$ overall):
     - `EntriesAgreeWithGo`: 0.32 s/case across cases 1–3 vs **12.68 s/case** across 100 cases (**40× quadratic inflation**);
     - `WriteBodiesAgreeWithGo`: 0.38 s/case across cases 1–3 vs **7.24 s/case** across 100 cases (**19× quadratic inflation**);
     - `DurableAgreesWithGo`: 6.01 s/case across cases 1–3 vs **26.66 s/case** across 100 cases (**4.4× quadratic inflation**);
     - `mPre.slices`/`mPre.ended` accumulation also drives peak RSS to **2,832 MB** on `fsBodies.HostBodiesAgreeWithGo` and **3,010 MB** on `whole`.
   - **Fix shape**: Change `rootArgs(m mut Machine, ...)` (pass `m` by mut ref instead of `*m`, plus `hostsockAsleep`, `interpSlice*`, `interpMaterialize`) AND reset per-case `mPre.slices`/`mPre.sliceVers`/`mPre.cells`/`mPre.ended` (or rewind to post-init mark) between cases in `judgeInterp`.

2. **Uncut Cause B — Host-op park/resume clones the entire `fiber` and its `frame` stack on every host call (largest cause in `DurableAgreesWithGo` 2666 s)**:
   - **Sites**: `compiler/nb2/interp/fiber.ergo:220,226,259,294,725,740,746,761,771,779,909` and `host.ergo:580` (`fiberTurns`, `runSwapped`, `runFiber`, `fiberStopBirth`, `resumeQueued`). Every host call parks the fiber at `kHost`, popping/re-pushing `m.queue[0]`, calling `swapIn(m, *fb)`, `fiberStopBirth(m, *fb)`, and `let c = fb.st.at[n]` — each deep-cloning the entire fiber stack and all live locals (`ergo__Clonefiber` 42.46% and `ergo__Cloneframe` 44.44% of CPU in `DurableAgreesWithGo`).
   - **Fix shape**: Pass `fb mut fiber` to `swapIn` / `fiberStopBirth` / `fiberMasked` / `fiberStopBelow`, index `m.queue[0]` in place on park/resume (avoiding pop+clone+concat when `m.queue.Len() == 1`), and avoid value-cloning popped frames in `runFiber`.

3. **Uncut Cause C — `callFrameOwned` clones `mir.Program` on every failing interface call and `mir.Func` on every call, plus `lowerMemberProgram` re-runs `load.TypeAt` 447 times**:
   - **Sites**: `compiler/nb2/interp/interp.ergo:1303` (`failTagFlat(ergo__CloneProgram_2(m.P), ...)` clones the whole `mir.Program` — `4.05–7.30%` of CPU in profiles because `std/fs` laws test failing capability calls like `NotFound`/`Denied`/`Exists`/`Escapes`), `interp.ergo:1235,1273` (`f := ergo__CloneFunc(m.P.Funcs[fi])` and `writeBack(..., ergo__CloneFunc(m.P.Funcs[ins.A]), ...)`), and `compiler/nb2/laws/laws.ergo:1879` (`lowerMemberProgram` builds a fresh `fromcheck.Pb` per member law -> **447** `load.TypeAt` calls = **24.94 s** of the 33.41 s `lowerLaw` total).

4. **Note on `fsync` (hel btrfs vs lane box ext4)**:
   - On ext4 (lane box), all **13,941 `fsync` calls** cost **4.81 s** total. On `hel`'s btrfs `/tmp`, `fsync` is orders of magnitude slower, making `DurableAgreesWithGo`'s **10,700 `fsync`s** (76.8% of the package) and `runtime/v1/host.go:741` `fillSibling`'s `f.Sync()` on non-durable `WriteFile` visible once Causes A–C are removed.

### Direct A/B verification (scratch Go-text builds; zero repo edits)

All A/B variants were verified bit-for-bit identical on 3 cases (`pre_steps`, `ssa_steps`, `host_calls`, `fsync_calls`, `callframes`, `finish_inner`, `ok`) and `PASS (73 tests)`:

| Benchmark | Unmodified baseline | +`BOARD-1224` Cause 3 (`interpFinishResult`) | +Uncut Causes A & C (`CloneMachine`, `CloneFunc`, `CloneProgram_2`) | +Uncut Cause B (13 `Clonefiber`/`Cloneframe` sites in scheduler/host) |
|---|---:|---:|---:|---:|
| `DurableAgreesWithGo` (3 cases net) | 19.54 s | 19.50 s (1.00×) | 13.84 s (1.41×) | **4.37 s (4.48×)** |
| `EntriesAgreeWithGo` (3 cases net) | 1.20 s | 1.32 s (0.91×) | 0.35 s (3.48×) | **0.30 s (4.05×)** |
| `WriteBodiesAgreeWithGo` (3 cases net) | 1.38 s | 1.38 s (1.00×) | 0.73 s (1.89×) | **0.41 s (3.39×)** |
| `Files.ReadIsRepeatable` (all 4, solo) | 115.42 s | 80.68 s | **16.30 s (7.1×)** | — |
| `Files.LstatDirIsStatDir` (all 4, solo) | 97.56 s | — | **15.96 s (6.1×)** | — |
| `DurableAgreesWithGo` (all 100, solo) | 2666.0 s | — | — | **149.48 s (17.8×)** *(131 s `pre` vs 6.0 s `ssa`: remaining 55k `Clonefiber`/724k `Cloneframe` in `fiberStopBirth`/`pushCall`/`settle`)* |
| `EntriesAgreeWithGo` (all 100, solo) | 1268.1 s | — | — | **17.59 s (72.1×)** *(8.46 s net)* |
| `WriteBodiesAgreeWithGo` (all 100, solo) | 724.3 s | — | — | **19.98 s (36.3×)** *(10.78 s net)* |
| **Whole `std ./fs` (`PASS (73 tests)`)** | **4451.63 s** | — | — | **237.74 s (18.7×; −4214 s = 94.7% cut)** |
