# Receipt: where the native self-build spends its instructions

2026-12-24. The native `ergo-self` builds `./cmd/ergo` (itself) with `build --fresh` and an empty cache, `ERGO_BUILD=full`. Counts are user instructions (`perf stat -e instructions:u`). Stages and functions come from `perf record -e instructions:u -c 100000000` with frame-pointer call chains: one sample is 1e8 instructions, so a line under about 2e9 is noise.

head: 9dcb02ea46432016c414689fd7f5adb05186ba4b
total: 7783982409278

stage check: 3736300000000
stage lower: 1919400000000
stage rc: 95500000000
stage emit: 1645700000000
stage link: 125800000000
stage write: 192400000000

counter allocs: 792113338
counter retains: 17557164462
counter releases: 18704503515
counter clones: 38470623

avoidable 1: compiler/nb2/emit.thunkFails; 1198100000000; NB2-EMIT-A-THUNK-ASKS-WHO-CALLS-THROUGH-IT-ONCE-A-PROGRAM-WHERE-EACH-READS-EVERY-INSTRUCTION
avoidable 2: compiler/nb2/fromcheck.typedAt (its copies); 783300000000; NB2-FROMCHECK-READS-A-PACKAGES-CHECKED-FACTS-BY-ADDRESS-WHERE-TYPEDAT-COPIES-THEM-AT-EACH-QUESTION
avoidable 3: compiler/nb2/pkgcache.pkgcachePretype and pkgcacheFillAssets (typing again); 760600000000; NB2-PKGCACHE-A-NATIVE-BUILD-TYPES-EACH-PACKAGE-ONCE-WHERE-THE-ASSET-STEP-THE-SUMMARY-STEP-AND-LOWERING-EACH-TYPE-IT (planned, roadmap/OWED-1224)
avoidable 4: compiler/check/load.TypeAt under fromcheck.typedAt; 683100000000; NB2-PKGCACHE-A-NATIVE-BUILD-TYPES-EACH-PACKAGE-ONCE-WHERE-THE-ASSET-STEP-THE-SUMMARY-STEP-AND-LOWERING-EACH-TYPE-IT (planned, roadmap/OWED-1224)
avoidable 5: compiler/check/types.CallsDeriveName; 555700000000; none
avoidable 6: compiler/check/diag.escapingConversionMarks; 273000000000; none
avoidable 7: compiler/nb2/pkgcache.pkgcacheEncodeBuild; 192400000000; none
avoidable 8: compiler/check/diag.authWalkCall (its own scan); 148000000000; none
avoidable 9: compiler/objfmt.linkDigest; 115700000000; none
avoidable 10: compiler/check/expr.WithDeps in the check stage; 111200000000; none

recheck check/expr: 597419012854

## What it says

- The ten costs are disjoint: a sample counts for the first line that claims it. Together they are 4,821,100,000,000 instructions, 61.9% of the build. That is the most their removal could save, not a forecast: the replacement forms cost something too.
- Four lines have an open unit or a planned row (1 to 4: 3,425,100,000,000, 44.0%). Six have none.
- The biggest lines are questions asked again, not work done once: who calls through a thunk, what a package's types are, which type a file derives.
- Retain, release and descriptor copy or drop code (`ergo_rc_release`, `ergo_desc_drop`, `ergo_rc_dup`, `ergo_rc_drop`, `ergo_rc_drop_elems`, `ergo_desc_dup`) is 1,904,500,000,000 instructions of self time, 24.5%. It is spread over all stages and overlaps the ten lines. "Stage rc" is only the compiler pass that inserts the calls.

## The ten costs: the other form

| # | what the profile shows | the form without it | in `./cmd/ergo-nb2` |
|---:|---|---|---:|
| 1 | `thunkOf`, `boxedOf`, `hashFuncKey` and `makeClosure` each reach `calledThrough` and `callsExpect`, which read every instruction of the program (all callers of the two are counted here) | one table, built in one walk of the program | 146100000000 |
| 2 | `typedOf` and `parsedOf` return `load.Typed` by value, so each question retains and drops its fields | read the held typing by address | 445900000000 |
| 3 | the summary and asset steps call `load.TypeAt` themselves (`footprint.Of` and `types.Interface` are not counted) | one holder of a package's typing for the build | 713600000000 |
| 4 | lowering calls `load.TypeAt` once more for each package it reaches | the same holder | 424400000000 |
| 5 | `IsKnownTypeName` scans the top declarations of all the package's files for a `derive Calls` type, per name | compute the name once per package and keep it in the environment | 9600000000 |
| 6 | `EscapingParams` calls it inside its loop over files, and each call walks all files of the package | call it once before the loop | 100000000 |
| 7 | the build record is copied byte by byte (`pkgcachePutStr`) and the whole image is hashed again | append the string whole; key the record by a digest already computed | 118500000000 |
| 8 | each call of a bare name compares its text with every function of the package | a map from name to function, built once per package | 200000000 |
| 9 | SHA-256 over the whole image, in Ergo code, for the build id | digest the per-function cache keys the emitter already holds | 71100000000 |
| 10 | `typeAt` copies its dependency list for each package it types | lend the list | 1700000000 |

In `./cmd/ergo-nb2` line 3 also holds each package's first typing: that binary has no separate check stage. So part of its 713,600,000,000 is needed work.

Lines 3 and 4 are inferred to be repeats, not counted per package: the check stage's own `load.TypeAt` is 598,000,000,000, the summary and asset steps' 760,600,000,000 and lowering's 683,100,000,000, three typings of about one size. The planned row starts by counting them.

"None" means: no unit or planned row under the orchestration folder names the function (searched 2026-12-24).

Not listed, because the profile does not show that it is avoidable: `compiler/check/bind.bodyOf`, 213,400,000,000 (binding the bodies). Close below line 10: `diag.Flow` 108,600,000,000 and `mir.Components` 105,300,000,000.

## Stages

| stage | what is in it | `./cmd/ergo` | % | `./cmd/ergo-nb2` | % |
|---|---|---:|---:|---:|---:|
| check | load, bind, type, diagnose; also the typing of the summary and asset steps | 3736300000000 | 48.0 | 1176400000000 | 40.4 |
| lower | `fromcheck.Program`, with the typing it asks for | 1919400000000 | 24.7 | 1084900000000 | 37.3 |
| rc | `nb2/rc`: borrow inference and insertion | 95500000000 | 1.2 | 57000000000 | 2.0 |
| emit | `emit.objectWithCached` without rc | 1645700000000 | 21.1 | 369100000000 | 12.7 |
| link | `objfmt.LinkExecutable` | 125800000000 | 1.6 | 76200000000 | 2.6 |
| write | `pkgcacheEncodeBuild`: the record the build stores | 192400000000 | 2.5 | 118500000000 | 4.1 |
| none of them | keys and digests outside the above, scheduler | 67100000000 | 0.9 | 26500000000 | 0.9 |
| total, by `perf stat` | | 7783982409278 | | 2910332338832 | |

The stage is the outermost marker in a sample's call chain. The file writes themselves are system calls and take no user instructions of note. Work that runs in its own task loses its caller's chain and is put in its package's stage. Chains cut at 127 frames are 0.02% of either build and go by package too.

**The two totals.** `./cmd/ergo` costs 2.67 times `./cmd/ergo-nb2` (7.784e12 against 2.910e12). A figure for one says nothing about the other. The fixpoint script builds `./cmd/ergo-nb2` by default.

## Counters

Counted exactly, by a scratch runtime with counters in `ergo_rc.c`, `ergo_rc_alloc.c`, `ergo_desc.c` and `ergo_map.c`, with the inlined retain and release paths sent through the runtime. None of it is committed. The counting compiler wrote the same image, byte for byte, as the profiled one.

| counter | count |
|---|---:|
| allocations | 792113338 |
| retains: count not shared between tasks | 8100990278 |
| retains: shared (atomic) | 9322650432 |
| retains: static data, no count changed | 133521792 |
| releases: count not shared | 8891311991 |
| releases: shared (atomic) | 9323638227 |
| releases: static data | 489553324 |
| deep copies: a slice, before an append | 12786180 |
| deep copies: a slice, by `Clone` or a sub-slice | 22744724 |
| deep copies: a map | 5782 |
| deep copies: a shared value, before a write | 2933937 |
| elements copied by the slice copies | 886696006936 |
| values copied field by field through a descriptor (not in "clones") | 1231793344 |

53% of the retains are atomic, though the runtime starts one worker.

## Functions of the `./cmd/ergo` build

By self:

| function | self | with callees | % of the build |
|---|---:|---:|---:|
| `ergo_rc_release` | 513900000000 | 513900000000 | 6.60 |
| `compiler/nb2/emit.calledThrough` | 483500000000 | 484000000000 | 6.21 |
| `ergo_desc_drop` | 454900000000 | 1129400000000 | 5.85 |
| `ergo_rc_dup` | 408000000000 | 408000000000 | 5.24 |
| `compiler/nb2/emit.thunkFails` | 381300000000 | 1104000000000 | 4.90 |
| `ergo_slice_append` | 356200000000 | 370300000000 | 4.58 |
| `compiler/nb2/emit.callsExpect` | 332500000000 | 332700000000 | 4.27 |
| `compiler/syntax.fixed` | 237800000000 | 237900000000 | 3.06 |
| `compiler/nb2/fromcheck.typedAt` | 221300000000 | 1342400000000 | 2.84 |
| `ergo_rc_drop` | 199500000000 | 210000000000 | 2.56 |
| `compiler/syntax.ViewOf` | 177500000000 | 822100000000 | 2.28 |
| `ergo_rc_drop_elems` | 171200000000 | 183500000000 | 2.20 |
| `ergo_desc_dup` | 157000000000 | 157000000000 | 2.02 |
| `sha256.compressWords` | 153200000000 | 153300000000 | 1.97 |
| `compiler/nb2/pkgcache.sha256Sum` | 137500000000 | 137600000000 | 1.77 |
| `compiler/syntax.FuncDeclOf` | 115100000000 | 282300000000 | 1.48 |
| `compiler/check/store.KindOfType` | 83200000000 | 116300000000 | 1.07 |
| `compiler/check/types.declOf` | 83000000000 | 83000000000 | 1.07 |
| `compiler/syntax.onid` | 73500000000 | 80800000000 | 0.94 |
| `compiler/syntax.TokStartingAt` | 71100000000 | 71200000000 | 0.91 |
| `compiler/syntax.KindOf` | 70900000000 | 77600000000 | 0.91 |
| `dense.Index` | 69100000000 | 69100000000 | 0.89 |
| `compiler/syntax.NodeAt` | 48500000000 | 56600000000 | 0.62 |
| `compiler/check/diag.escapingConversionMarks` | 46600000000 | 273000000000 | 0.60 |
| `compiler/syntax.nid` | 44300000000 | 50700000000 | 0.57 |
| `compiler/check/store.Key` | 43900000000 | 50500000000 | 0.56 |
| `compiler/nb2/emit.sha256Raw` | 43900000000 | 44000000000 | 0.56 |
| `compiler/check/diag.authWalkCall` | 40600000000 | 782300000000 | 0.52 |
| `dense.Push` | 39900000000 | 154800000000 | 0.51 |
| `compiler/syntax.TokText` | 37000000000 | 56000000000 | 0.48 |

With callees (task wrappers and the command's entry frames left out; a percentage counts a sample once, however deep the recursion):

| function | self | with callees | % of the build |
|---|---:|---:|---:|
| `compiler/nb2/pkgcache.Build` | 0 | 4220100000000 | 54.23 |
| `compiler/nb2/pkgcache.pkgcacheBuild` | 0 | 4220100000000 | 54.23 |
| `compiler/nb2/pkgcache.pkgcacheEmitImage` | 0 | 3787200000000 | 48.66 |
| `compiler/nb2/backend.BuildCached` | 0 | 3786900000000 | 48.66 |
| `compiler/check/modcheck.typePkg` | 0 | 2343600000000 | 30.11 |
| `compiler/check/load.TypeAt` | 0 | 2047600000000 | 26.31 |
| `compiler/check/load.typeAt` | 1100000000 | 2047600000000 | 26.31 |
| `compiler/nb2/fromcheck.Program` | 0 | 1918900000000 | 24.66 |
| `compiler/nb2/emit.NativeCached` | 0 | 1867000000000 | 23.99 |
| `compiler/nb2/emit.linkedRCCached` | 0 | 1867000000000 | 23.99 |
| `compiler/nb2/fromcheck.LowerPending` | 0 | 1859400000000 | 23.89 |
| `compiler/nb2/fromcheck.drain` | 0 | 1859300000000 | 23.89 |
| `compiler/nb2/fromcheck.drainEntry` | 0 | 1859300000000 | 23.89 |
| `compiler/nb2/fromcheck.Func` | 100000000 | 1857100000000 | 23.86 |
| `compiler/nb2/fromcheck.lowerBody` | 0 | 1839300000000 | 23.63 |
| `compiler/check/modcheck.DiagsLocked` | 0 | 1742300000000 | 22.39 |
| `compiler/nb2/emit.funccacheObject` | 0 | 1740800000000 | 22.37 |
| `compiler/nb2/emit.objectWithCached` | 700000000 | 1740800000000 | 22.37 |
| `compiler/check/expr.checkAll` | 1300000000 | 1599800000000 | 20.56 |
| `compiler/check/expr.Check` | 0 | 1599800000000 | 20.56 |
| `compiler/nb2/fromcheck.valueOf` | 300000000 | 1427200000000 | 18.34 |
| `compiler/nb2/fromcheck.stmt` | 0 | 1355100000000 | 17.41 |
| `compiler/nb2/fromcheck.typedAt` | 221300000000 | 1342400000000 | 17.25 |
| `ergo_desc_drop` | 454900000000 | 1129400000000 | 14.51 |
| `compiler/check/expr.expr` | 11700000000 | 1119000000000 | 14.38 |
| `compiler/nb2/emit.thunkFails` | 381300000000 | 1104000000000 | 14.19 |
| `compiler/check/expr.typed` | 7500000000 | 1087200000000 | 13.97 |
| `compiler/check/expr.exprType` | 19200000000 | 1079900000000 | 13.88 |
| `compiler/nb2/fromcheck.lowerExpr` | 0 | 1008700000000 | 12.96 |
| `compiler/nb2/fromcheck.exprAsWritten` | 300000000 | 1008700000000 | 12.96 |
| `compiler/check/expr.body` | 800000000 | 839800000000 | 10.79 |
| `compiler/syntax.ViewOf` | 177500000000 | 822100000000 | 10.56 |
| `compiler/check/diag.ImportedMembers` | 0 | 817300000000 | 10.50 |
| `compiler/check/diag.authorityDiags` | 0 | 817300000000 | 10.50 |
| `compiler/check/diag.authWalkFile` | 0 | 798100000000 | 10.26 |
| `compiler/check/diag.authWalkStmt` | 1000000000 | 797200000000 | 10.24 |
| `compiler/check/diag.authWalkExpr` | 2600000000 | 795200000000 | 10.22 |
| `compiler/check/diag.authWalkCall` | 40600000000 | 782300000000 | 10.05 |
| `compiler/nb2/fromcheck.letStmt` | 200000000 | 760100000000 | 9.77 |
| `compiler/check/expr.stmt` | 1300000000 | 743000000000 | 9.55 |

## Functions of the `./cmd/ergo-nb2` build

By self:

| function | self | with callees | % of the build |
|---|---:|---:|---:|
| `ergo_rc_release` | 267100000000 | 267100000000 | 9.18 |
| `ergo_desc_drop` | 242600000000 | 597800000000 | 8.34 |
| `ergo_rc_dup` | 211800000000 | 211800000000 | 7.28 |
| `ergo_slice_append` | 155500000000 | 163100000000 | 5.35 |
| `compiler/nb2/fromcheck.typedAt` | 129000000000 | 799400000000 | 4.44 |
| `ergo_rc_drop` | 104800000000 | 111300000000 | 3.60 |
| `sha256.compressWords` | 100100000000 | 100200000000 | 3.44 |
| `ergo_rc_drop_elems` | 89200000000 | 96800000000 | 3.07 |
| `compiler/nb2/pkgcache.sha256Sum` | 88400000000 | 88500000000 | 3.04 |
| `ergo_desc_dup` | 87400000000 | 87400000000 | 3.00 |
| `compiler/nb2/emit.thunkFails` | 63500000000 | 140500000000 | 2.18 |
| `compiler/check/types.declOf` | 47700000000 | 47700000000 | 1.64 |

With callees:

| function | self | with callees | % of the build |
|---|---:|---:|---:|
| `compiler/nb2/pkgcache.pkgcacheBuild` | 0 | 2578500000000 | 88.65 |
| `compiler/nb2/pkgcache.Build` | 0 | 2578500000000 | 88.65 |
| `compiler/nb2/backend.BuildCached` | 0 | 1588000000000 | 54.60 |
| `compiler/nb2/pkgcache.pkgcacheEmitImage` | 0 | 1588000000000 | 54.60 |
| `compiler/check/load.TypeAt` | 0 | 1147100000000 | 39.44 |
| `compiler/check/load.typeAt` | 200000000 | 1147100000000 | 39.44 |
| `compiler/nb2/fromcheck.Program` | 0 | 1084800000000 | 37.30 |
| `compiler/nb2/fromcheck.drain` | 0 | 1077800000000 | 37.06 |
| `compiler/nb2/fromcheck.drainEntry` | 0 | 1077800000000 | 37.06 |
| `compiler/nb2/fromcheck.LowerPending` | 100000000 | 1077800000000 | 37.06 |
| `compiler/nb2/fromcheck.Func` | 0 | 1077600000000 | 37.05 |
| `compiler/nb2/fromcheck.lowerBody` | 0 | 1065900000000 | 36.65 |
| `compiler/check/expr.checkAll` | 200000000 | 915000000000 | 31.46 |
| `compiler/check/expr.Check` | 0 | 915000000000 | 31.46 |
| `compiler/nb2/fromcheck.typedAt` | 129000000000 | 799400000000 | 27.48 |
| `compiler/nb2/fromcheck.valueOf` | 0 | 795800000000 | 27.36 |
| `compiler/nb2/fromcheck.stmt` | 100000000 | 752300000000 | 25.86 |
| `compiler/nb2/fromcheck.lowerExpr` | 0 | 634600000000 | 21.82 |
| `compiler/nb2/fromcheck.exprAsWritten` | 0 | 634600000000 | 21.82 |
| `compiler/check/expr.expr` | 6600000000 | 626900000000 | 21.55 |

## Re-checking after an edit in `compiler/check/expr`

`ergo-self check ./...` in `compiler/` with a warm store, after one edit in the body of a function of `check/expr/cinterop.ergo`: 597,419,012,854 instructions. It says "1208 from the store, 3 computed (118 parsed, 1 checked)". Sampled every 1e7 instructions:

| where | instructions | % |
|---|---:|---:|
| diagnostics of the package (`ImportedMembers` 12.0%, `EscapingParams` 5.2%, `Cells` 2.7%, `Flow` 1.3%) | 157980000000 | 26.5 |
| hashing the tool's own executable (`mainHostHashSource`, 221 MB) | 115920000000 | 19.4 |
| typing the package (`load.TypeAt`) | 73300000000 | 12.3 |
| binding bodies | 49890000000 | 8.4 |
| revisions of the source files (`report.Revision`, SHA-256) | 39750000000 | 6.7 |
| lint, without its keys | 38550000000 | 6.5 |
| lint copy-store keys (SHA-256) | 30640000000 | 5.1 |
| collecting and binding declarations (`task.CheckOne`) | 29050000000 | 4.9 |
| loading the program | 23650000000 | 4.0 |
| other work of `modcheck` | 19720000000 | 3.3 |
| the rest | 18830000000 | 3.2 |

`sha256.compressWords` alone is 30.3% of the run. Typing the package and binding its bodies together are 20.6%. The avoidable lines 5, 6 and 8 are here too: 49,090,000,000, 28,890,000,000 and 14,240,000,000.

The run took 287 s of user time and 517 s of system time with 313,121,591 page faults, on a loaded host. The system time is not in the instruction counts and this receipt does not explain it.

## How it was measured

- Host: AMD Ryzen 9 7950X3D, Linux 7.0.0-48, gcc 15.2.0, perf 7.0.14. Other work ran beside it, so times are not evidence; instruction counts are.
- Chain: the Go-built compiler builds `cmd/ergo-nb2`; that image builds itself (profiled, and the result is byte-identical) and builds `cmd/ergo`; that image builds `cmd/ergo` (profiled).
- The `cmd/ergo` image that `ergo-nb2` built and the one it then built of itself differ (221,346,072 and 221,346,008 bytes). The cause was not looked for.
- `perf`'s own overhead is outside the counts. 99.8% (`cmd/ergo`) and 99.7% (`cmd/ergo-nb2`) of the profile's events are samples.
