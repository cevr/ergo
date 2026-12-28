# Receipt: stage growth of native ergo-nb2 to 40,000 functions (rc, link, and residual)

2026-12-28. Call-graph `perf record -e instructions:u` profiles of native `ergo-nb2 build --fresh` (`/workspaces/climb/census/ergo-nb2-cfbe79e3e1`, the pinned binary of `docs/receipts/linearity-floor-sweep.md`, built from `cfbe79e3e17873e7d8e8c5a45f1336002651c3d2`) on the sweep's first generator (chains of 200 one-line functions in one package) at `N` in `{1000, 8000, 16000, 40000}`, with repeated pairs at `1,000` and `8,000`. Every stage count below is `samples * period`.

head: 053179091ba3dd96b1601a45145127bfe7a70920
compiler: cfbe79e3e17873e7d8e8c5a45f1336002651c3d2

stage check 1000: 16300000000
stage check 8000: 47556000000
stage check 16000: 89875000000
stage check 40000: 259820000000

stage lower 1000: 4118000000
stage lower 8000: 58432000000
stage lower 16000: 191785000000
stage lower 40000: 1048180000000

stage rc 1000: 133000000
stage rc 8000: 1060000000
stage rc 16000: 2115000000
stage rc 40000: 5310000000

stage emit 1000: 638000000
stage emit 8000: 9090000000
stage emit 16000: 27420000000
stage emit 40000: 137480000000

stage link 1000: 183000000
stage link 8000: 980000000
stage link 16000: 1870000000
stage link 40000: 4540000000

stage write 1000: 0
stage write 8000: 0
stage write 16000: 0
stage write 40000: 0

loop rc: none
loop link: none

## Finding

Neither `rc` nor `link` has a superlinear loop up to 40,000 functions: `rc` grows **5.01×** from 8,000 to 40,000 (`1.060 G` -> `5.310 G`, marginal `132k–133k` instructions/function flat across every interval) and `link` grows **4.63×** (`0.980 G` -> `4.540 G`, marginal `111k` instructions/function flat from 8,000 to 40,000), both well within the 5.5× linear bar (5.0× is exact linear). `stage write` is `0` at every size because `cacheRoot` is empty under `--fresh`, so `pkgcache` (`pkgcacheEncodeBuild`) is bypassed and the ELF goes out by one `write` system call (`fs.Writes.WriteFileMode` -> `rawWriteFile`) with 0 user-instruction samples.

Removing the three already-cut quadratic functions (`controlCloseRecv`, `DefOf`, and `InitCycles`, which together take **80.10%** of the 40,000-function build: `1,167.11 G` of `1,457.01 G`) leaves a **strictly linear** build across all 40,000 functions at **6.91 M instructions/function** (`6.91 M` over 1k->8k, `6.88 M` over 8k->16k, `6.91 M` over 16k->40k; 40k/8k = `4.21×` with ~13.7 G fixed `std` cost). No fourth quadratic loop exists in any stage of this workload.

## Stage breakdown (1,000 to 40,000)

Each sample is assigned to the stage whose root function (matching `docs/receipts/linearity-floor-sweep.md` and `docs/receipts/native-self-build-cost.md`) is lowest (outermost) in its call stack; checker worker fibers (`compiler/check/task.job`) go to `check`.

| stage | root marker | 1,000 (1e6) | 8,000 (2e6) | 16,000 (5e6) | 40,000 (1e7) | 40k / 8k (lin 5.0) | 40k share |
|---|---|---:|---:|---:|---:|---:|---:|
| `check` | `checkOf`, `compiler/check/*`, `compiler/driver.*` | 16,300,000,000 | 47,556,000,000 | 89,875,000,000 | 259,820,000,000 | 5.46× | 17.83% |
| `lower` | `compiler/nb2/fromcheck.Program` | 4,118,000,000 | 58,432,000,000 | 191,785,000,000 | 1,048,180,000,000 | 17.94× | 71.94% |
| `rc` | `compiler/nb2/rc.*` | 133,000,000 | 1,060,000,000 | 2,115,000,000 | 5,310,000,000 | 5.01× | 0.36% |
| `emit` | `compiler/nb2/emit.objectWithUnique` | 638,000,000 | 9,090,000,000 | 27,420,000,000 | 137,480,000,000 | 15.12× | 9.44% |
| `link` | `compiler/objfmt.LinkExecutable` | 183,000,000 | 980,000,000 | 1,870,000,000 | 4,540,000,000 | 4.63× | 0.31% |
| `write` | `compiler/nb2/pkgcache.pkgcacheEncodeBuild` | 0 | 0 | 0 | 0 | — | 0.00% |
| `none` | samples under no stage root | 261,000,000 | 440,000,000 | 705,000,000 | 1,680,000,000 | 3.82× | 0.12% |
| **total** | | **21,633,000,000** | **117,558,000,000** | **313,770,000,000** | **1,457,010,000,000** | **12.39×** | **100.00%** |

Samples under no stage root (`none`: 261 M at 1k, 440 M at 8k, 705 M at 16k, 1,680 M at 40k; 0.12% of the 40k build) are: fixed prebuilt runtime hex decoding (`nativert.PrebuiltLinuxAmd64` / `decodePrebuiltHex` / `decodePrebuiltNibble`, ~190 M at every size), linear whole-program pre-emit helpers in `backend.buildDirect` (`backend.HostedPlanFor` / `syntax.ViewOf` / `FuncDeclOf`, `mir.ProgramLayoutErrs`, `backend.entryFuncName`, `emit.entryLinked` wrapper), fiber scheduler loops (`ergo_ctx_switch`, `deque_steal`, `worker_loop`, `deque_push`), and a small number of prologue/epilogue samples whose frame-pointer chain broke before `fromcheck.Program` (`[unknown] <- controlCloseRecv#place`: 0 at 1k, 2 M at 8k, 5 M at 16k, 120 M at 40k; plus 30 M of `[unknown] <- memset` at 40k). Zero samples reached `fs.WriteFileMode` or `fs.rawWriteFile` at any size, and zero call stacks hit the 127-frame truncation limit.

## `rc` stage: functions at 8,000 vs 40,000 and source check

`rc` stays strictly linear across all four sizes (`133 M` -> `1,060 M` -> `2,115 M` -> `5,310 M`; `8k/1k = 7.97×`, `16k/8k = 2.00×`, `40k/16k = 2.51×`, `40k/8k = 5.01×`; marginal slope `132,429` -> `131,875` -> `133,125` instructions/function).

Top self-time (leaf) functions inside `rc` at 40,000 beside 8,000 (both 8,000 runs shown because all 8,000 generated functions are structurally identical at ~132.5k instructions each, so fixed `PERIOD = 2,000,000 ≈ 15.09 × 132.5k` produces beat-frequency phase locking between `n8000` and `n8000_rep` on individual helpers even though total `rc` is identical at `1,060 M` vs `1,060 M`):

| function (leaf self) | 1,000 | 8,000 (a) | 8,000 (b) | 8,000 mean | 16,000 | 40,000 | 40k / 8k mean | 40k share of `rc` |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `ergo_slice_append` | 14,000,000 | 168,000,000 | 156,000,000 | 162,000,000 | 370,000,000 | 740,000,000 | 4.57× | 13.94% |
| `compiler/nb2/rc.insertFuncWork#place` | 6,000,000 | 134,000,000 | 96,000,000 | 115,000,000 | 165,000,000 | 430,000,000 | 3.74× | 8.10% |
| `compiler/nb2/rc.borrowInferFunc` | 8,000,000 | 58,000,000 | 60,000,000 | 59,000,000 | 125,000,000 | 270,000,000 | 4.58× | 5.08% |
| `compiler/nb2/rc.isCounted` | 5,000,000 | 22,000,000 | 28,000,000 | 25,000,000 | 50,000,000 | 230,000,000 | 9.20× | 4.33% |
| `compiler/nb2/rc.insUses` | 4,000,000 | 30,000,000 | 26,000,000 | 28,000,000 | 35,000,000 | 200,000,000 | 7.14× | 3.77% |
| `ergo_desc_drop` | 2,000,000 | 26,000,000 | 46,000,000 | 36,000,000 | 45,000,000 | 200,000,000 | 5.56× | 3.77% |
| `ergo_rc_alloc` | 8,000,000 | 18,000,000 | 36,000,000 | 27,000,000 | 35,000,000 | 190,000,000 | 7.04× | 3.58% |
| `memmove` | 6,000,000 | 26,000,000 | 40,000,000 | 33,000,000 | 90,000,000 | 180,000,000 | 5.45× | 3.39% |
| `compiler/nb2/rc.walkBack#place` | 6,000,000 | 36,000,000 | 78,000,000 | 57,000,000 | 80,000,000 | 170,000,000 | 2.98× | 3.20% |
| `compiler/nb2/rc.computeLiveness#place` | 6,000,000 | 2,000,000 | 42,000,000 | 22,000,000 | 55,000,000 | 150,000,000 | 6.82× | 2.82% |
| `memset` | 5,000,000 | 12,000,000 | 22,000,000 | 17,000,000 | 40,000,000 | 140,000,000 | 8.24× | 2.64% |
| `compiler/nb2/rc.buildCFG` | 3,000,000 | 24,000,000 | 32,000,000 | 28,000,000 | 60,000,000 | 140,000,000 | 5.00× | 2.64% |
| `ergo_rc_release` | 3,000,000 | 30,000,000 | 24,000,000 | 27,000,000 | 35,000,000 | 130,000,000 | 4.81× | 2.45% |
| `compiler/nb2/rc.Borrows` | 2,000,000 | 26,000,000 | 24,000,000 | 25,000,000 | 30,000,000 | 110,000,000 | 4.40× | 2.07% |
| `compiler/nb2/rc.countedLocals` | 2,000,000 | 8,000,000 | 34,000,000 | 21,000,000 | 45,000,000 | 110,000,000 | 5.24× | 2.07% |

Inclusive breakdown of the two passes inside `compiler/nb2/rc.Insert` (`compiler/nb2/rc/insert.ergo:289`):

| pass (inclusive) | 1,000 | 8,000 (a) | 8,000 (b) | 16,000 | 40,000 | 40k / 8k mean | 40k share of `rc` |
|---|---:|---:|---:|---:|---:|---:|---:|
| `rc.InsertFuncIn` / `insertFuncWork` | 81,000,000 | 628,000,000 | 656,000,000 | 1,260,000,000 | 3,200,000,000 | 4.98× | 60.26% |
| `rc.Borrows` (total) | 49,000,000 | 390,000,000 | 390,000,000 | 780,000,000 | 1,950,000,000 | 5.00× | 36.72% |
| — `rc.borrowInferProgram` (inside `Borrows`) | 40,000,000 | 314,000,000 | 316,000,000 | 630,000,000 | 1,570,000,000 | 4.98× | 29.57% |
| — `rc.borrowInferFunc` (inside `borrowInferProgram`) | 35,000,000 | 262,000,000 | 256,000,000 | 515,000,000 | 1,280,000,000 | 4.94× | 24.11% |

Source check (identical at `cfbe79e3e1` and at `wf10-check/trial-tip` `2021d003f8254fb2e8ce152a4d0b82e1c33680c1`; zero diff in `compiler/nb2/rc/`):

- `compiler/nb2/rc/liveness.ergo:6-12` (`isCounted`) is two bounds checks and one array index (`O(1)` per call); `compiler/nb2/rc/insert.ergo:44-51` (`insertUnwindCounted`) loops once over `0..f.Locals.Len()` (`O(locals)` per function). Their high 40k/8k self-sample ratios (`9.20×` and `10.33×`, after exact `2.00×` from 8k to 16k: `25M -> 50M` and `30M -> 60M`) are phase-locking artifacts of periodic sampling over 40,000 identical functions, confirmed by `computeLiveness` jumping `32M` vs `214M` inclusive and `markUniqueSetIndex` jumping `120M` vs `4M` inclusive between the two identical `8,000` runs.
- `compiler/nb2/rc/borrow.ergo:20-95` (`Borrows`): single-pass direct-call scan, work list over callers, and `borrowInferProgram`; `Borrows` grows exactly `5.00×` (`390M -> 1,950M`). Note: `borrow.ergo:24` calls `slices.Contains(p.Inits, i)` once per function; on this generator `p.Inits` holds only the small constant set of std package initialisers (no user package-level `let`s), so it is `O(N)` here (a program with `M` package initialisers would take `O(N * M)`).
- In `COMPILE-FLOOR-1227/units.json`: no row targets a quadratic loop in `compiler/nb2/rc/` (`NB2-RC-A-FUNCTION-NAMED-AS-A-VALUE-STILL-LENDS-ITS-PARAMETERS-WHERE-ONE-REFERENCE-ANYWHERE-MAKES-THEM-ALL-OWNED` edits `borrow.ergo` for borrow precision, not asymptotic scaling).

## `link` stage: functions at 8,000 vs 40,000 and source check

`link` stays strictly linear (sub-5× from 8,000 to 40,000 because fixed runtime-object decoding and linking adds ~70 M instructions at every size): `183 M` -> `980 M` -> `1,870 M` -> `4,540 M` (`8k/1k = 5.36×`, `16k/8k = 1.91×`, `40k/16k = 2.43×`, `40k/8k = 4.63×`; marginal slope `113,857` -> `111,250` -> `111,250` instructions/function).

Top self-time (leaf) functions inside `link` at 40,000 beside 8,000:

| function (leaf self) | 1,000 | 8,000 (a) | 8,000 (b) | 8,000 mean | 16,000 | 40,000 | 40k / 8k mean | 40k share of `link` |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `sha256.compressWords#place` | 50,000,000 | 404,000,000 | 410,000,000 | 407,000,000 | 800,000,000 | 1,980,000,000 | 4.86× | 43.61% |
| `ergo_slice_append` | 24,000,000 | 102,000,000 | 106,000,000 | 104,000,000 | 265,000,000 | 390,000,000 | 3.75× | 8.59% |
| `sha256.compressText#place` | 6,000,000 | 54,000,000 | 44,000,000 | 49,000,000 | 100,000,000 | 270,000,000 | 5.51× | 5.95% |
| `compiler/objfmt.linkApply#place` | 9,000,000 | 46,000,000 | 40,000,000 | 43,000,000 | 95,000,000 | 200,000,000 | 4.65× | 4.41% |
| `compiler/objfmt.ReadU32At` | 9,000,000 | 28,000,000 | 48,000,000 | 38,000,000 | 85,000,000 | 160,000,000 | 4.21× | 3.52% |
| `ergo_desc_drop` | 14,000,000 | 44,000,000 | 38,000,000 | 41,000,000 | 100,000,000 | 160,000,000 | 3.90× | 3.52% |
| `compiler/objfmt.Put32#place` | 2,000,000 | 24,000,000 | 24,000,000 | 24,000,000 | 40,000,000 | 160,000,000 | 6.67× | 3.52% |
| `compiler/objfmt.decodeElfRelas#place` | 4,000,000 | 20,000,000 | 16,000,000 | 18,000,000 | 30,000,000 | 130,000,000 | 7.22× | 2.86% |
| `ergo_rc_drop` | 13,000,000 | 12,000,000 | 26,000,000 | 19,000,000 | 10,000,000 | 120,000,000 | 6.32× | 2.64% |
| `compiler/objfmt.readU64Dec` | 2,000,000 | 16,000,000 | 22,000,000 | 19,000,000 | 5,000,000 | 100,000,000 | 5.26× | 2.20% |
| `compiler/objfmt.linkAssignGot#place` | 3,000,000 | 18,000,000 | 24,000,000 | 21,000,000 | 40,000,000 | 100,000,000 | 4.76× | 2.20% |
| `compiler/objfmt.growPoolBuckets#place` | 4,000,000 | 26,000,000 | 24,000,000 | 25,000,000 | 30,000,000 | 100,000,000 | 4.00× | 2.20% |

Inclusive breakdown of every major sub-pass inside `compiler/objfmt.linkELF64` (`compiler/objfmt/link.ergo:802-909`):

| sub-pass (inclusive) | 1,000 | 8,000 (a) | 8,000 (b) | 16,000 | 40,000 | 40k / 8k mean | 40k share of `link` |
|---|---:|---:|---:|---:|---:|---:|---:|
| `objfmt.linkDigest` (`sha256.Sum` build ID) | 56,000,000 | 462,000,000 | 460,000,000 | 905,000,000 | 2,260,000,000 | 4.90× | 49.78% |
| `objfmt.linkDecode` (`DecodeELF64`) | 59,000,000 | 214,000,000 | 214,000,000 | 390,000,000 | 920,000,000 | 4.30× | 20.26% |
| `objfmt.linkSymtab#place` (incl. `StrPool.Intern`) | 23,000,000 | 144,000,000 | 144,000,000 | 285,000,000 | 690,000,000 | 4.79× | 15.20% |
| `objfmt.linkApply#place` (relocations) | 16,000,000 | 98,000,000 | 98,000,000 | 190,000,000 | 470,000,000 | 4.80× | 10.35% |
| `objfmt.linkAssignGot#place` | 5,000,000 | 26,000,000 | 26,000,000 | 50,000,000 | 120,000,000 | 4.62× | 2.64% |
| `objfmt.linkDefined#place` | 3,000,000 | 14,000,000 | 14,000,000 | 25,000,000 | 50,000,000 | 3.57× | 1.10% |

Source check (identical at `cfbe79e3e1` and at `wf10-check/trial-tip` `2021d003f8254fb2e8ce152a4d0b82e1c33680c1`; zero diff in `compiler/objfmt/link.ergo`): every pass of `linkELF64` (`linkDecode`, `linkAssignGot`, `linkLay`, `linkDefined`, `linkGlobals`, `linkResolve`, `linkCopyClass`, `linkApply`, `linkSymtab`, `linkDigest`) is a single linear pass over input sections, symbols, relocations, or output bytes, with hash-indexed `StrPool.Intern` (`link.ergo:686,718`). Half of the entire linker (`49.78%`, `2.26 G` at 40,000) is pure SHA-256 build-ID hashing (`linkDigest`, `link.ergo:1096`), scaling `4.90×` in exact proportion to the output ELF size (`2,348,872 B` at 8,000 -> `11,440,232 B` at 40,000 = `4.87×`). In `COMPILE-FLOOR-1227/units.json`: no row targets a quadratic loop in `compiler/objfmt/link.ergo` (`SPEC-OBJFMT-WRITES-ONLY-THE-CHANGED-FUNCTIONS-OF-A-DEV-BINARY-...` is incremental dev-image patching, not full-link scaling).

## `controlCloseRecv`, `DefOf`, and `InitCycles` — and what is left without them

All three known quadratic functions from `docs/receipts/linearity-floor-sweep.md` remain unfixed at `wf10-check/trial-tip` (`2021d003f8254fb2e8ce152a4d0b82e1c33680c1`) and each is held by an in-flight row in `COMPILE-FLOOR-1227/units.json`:

1. **`compiler/nb2/fromcheck.controlCloseRecv`** — `compiler/nb2/fromcheck/control.ergo:3058` (loop at `:3073`) at `cfbe79e3e1`; shifted +26 lines by an unrelated empty-row-fail addition to `compiler/nb2/fromcheck/control.ergo:3084` (loop unchanged at `:3099`) at `wf10-check/trial-tip`. Held by `NB2-FROMCHECK-A-CLOSE-RECEIVER-IS-READ-FROM-A-TABLE-BUILT-ONCE-WHERE-CONTROLCLOSERECV-SCANS-THE-PACKAGES-FUNCTIONS-THREE-TIMES-FOR-EACH-FUNCTION`.
2. **`compiler/objfmt/debug.DefOf`** — `compiler/objfmt/debug/obs.ergo:155` (loop at `:156`), unchanged between `cfbe79e3e1` and `wf10-check/trial-tip`. Held by `OBJFMT-DEBUG-A-DEFINITION-IS-FOUND-BY-AN-INDEX-WHERE-DEFOF-SCANS-THE-DEFINITIONS-FOR-EACH-FUNCTION-EMITTED`.
3. **`compiler/check/diag.InitCycles`** — `compiler/check/diag/init_cycles.ergo:56` (reachability matrix loop at `:194`, `initCyclesReach` at `:476`), unchanged between `cfbe79e3e1` and `wf10-check/trial-tip`. Held by `DIAG-INIT-CYCLES-READS-EACH-DECLARATION-AND-EDGE-ONCE-WHERE-IT-KEEPS-A-REACH-ROW-FOR-EVERY-NODE-AND-TESTS-EVERY-PAIR`.

Inclusive (and self) instructions of those three functions at each size (note: `controlCloseRecv` inclusive totals below include the 0 / 2 M / 5 M / 120 M broken-FP prologue/epilogue samples that fell in `none`):

| function | 1,000 incl (self) | 8,000 incl (self) | 16,000 incl (self) | 40,000 incl (self) | 40k / 8k (quad 25.0) | 40k share of total |
|---|---:|---:|---:|---:|---:|---:|
| `controlCloseRecv` | 821,000,000 (602 M) | 39,772,000,000 (38,006 M) | 155,775,000,000 (152,240 M) | 959,820,000,000 (950,860 M) | 24.13× | 65.88% |
| `DefOf` | 69,000,000 (69 M) | 4,578,000,000 (4,566 M) | 18,355,000,000 (18,320 M) | 114,790,000,000 (114,570 M) | 25.07× | 7.88% |
| `InitCycles` | 146,000,000 (38 M) | 4,274,000,000 (2,108 M) | 15,675,000,000 (8,365 M) | 92,500,000,000 (52,000 M) | 21.64× | 6.35% |
| **3-row sum** | **1,036,000,000** | **48,624,000,000** | **189,805,000,000** | **1,167,110,000,000** | **24.00×** | **80.10%** |

What is left of each stage and of the whole build after subtracting `controlCloseRecv` (within `lower` and `none`), `DefOf` (within `emit`), and `InitCycles` (within `check`):

| residual component | 1,000 | 8,000 | 16,000 | 40,000 | 40k / 8k | slope 1k->8k | slope 8k->16k | slope 16k->40k |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `check - InitCycles` | 16,154,000,000 | 43,282,000,000 | 74,200,000,000 | 167,320,000,000 | 3.87× | 3,875,429/fn | 3,864,750/fn | 3,880,000/fn |
| `lower - controlCloseRecv` | 3,297,000,000 | 18,662,000,000 | 36,015,000,000 | 88,480,000,000 | 4.74× | 2,195,000/fn | 2,169,125/fn | 2,186,042/fn |
| `rc` | 133,000,000 | 1,060,000,000 | 2,115,000,000 | 5,310,000,000 | 5.01× | 132,429/fn | 131,875/fn | 133,125/fn |
| `emit - DefOf` | 569,000,000 | 4,512,000,000 | 9,065,000,000 | 22,690,000,000 | 5.03× | 563,286/fn | 569,125/fn | 567,708/fn |
| `link` | 183,000,000 | 980,000,000 | 1,870,000,000 | 4,540,000,000 | 4.63× | 113,857/fn | 111,250/fn | 111,250/fn |
| `none - controlCloseRecv` | 261,000,000 | 438,000,000 | 700,000,000 | 1,560,000,000 | 3.56× | 25,286/fn | 32,750/fn | 35,833/fn |
| **residual total** | **20,597,000,000** | **68,934,000,000** | **123,965,000,000** | **289,900,000,000** | **4.21×** | **6,905,286/fn** | **6,878,875/fn** | **6,913,958/fn** |

Once the three already-cut quadratic fixes land, the remaining per-function build cost is flat to within 0.5% from 1,000 to 40,000 functions (**6.91 M instructions/function**, of which 56% is `check`, 32% is `lower`, 8.2% is `emit`, 1.9% is `rc`, and 1.6% is `link` — ~4.7× Go's 1.47 M instructions/function linear floor).

## Repeatability, lost-sample check, and sweep agreement

Two independent runs were recorded at `1,000` and `8,000` to quantify sampling noise:

| stage | 1,000 (a) | 1,000 (b) | 1k spread | 8,000 (a) | 8,000 (b) | 8k spread |
|---|---:|---:|---:|---:|---:|---:|
| `check` | 16,300,000,000 | 16,311,000,000 | 0.07% | 47,556,000,000 | 47,554,000,000 | 0.00% |
| `lower` | 4,118,000,000 | 4,121,000,000 | 0.07% | 58,432,000,000 | 58,416,000,000 | 0.03% |
| `rc` | 133,000,000 | 133,000,000 | 0.00% | 1,060,000,000 | 1,060,000,000 | 0.00% |
| `emit` | 638,000,000 | 642,000,000 | 0.63% | 9,090,000,000 | 9,090,000,000 | 0.00% |
| `link` | 183,000,000 | 180,000,000 | 1.65% | 980,000,000 | 978,000,000 | 0.20% |
| `write` | 0 | 0 | 0.00% | 0 | 0 | 0.00% |
| `none` | 261,000,000 | 263,000,000 | 0.76% | 440,000,000 | 458,000,000 | 4.01% |
| **total** | **21,633,000,000** | **21,650,000,000** | **0.08%** | **117,558,000,000** | **117,556,000,000** | **0.002%** |

Total `samples * period` matches `docs/receipts/linearity-floor-sweep.md`'s `perf stat` totals to **99.62%** at 1,000 (88 kernel `THROTTLE` events at the 1e6 period), **99.98%** at 8,000 (0 throttle), **99.97%** at 16,000 (0 throttle), and **99.99%** at 40,000 (0 throttle). Every built executable matched the sweep's exact binary size and printed sum (`400848 B` / `497343683`, `2348872 B` / `4001406206`, `4598400 B` / `8002884810`, `11440232 B` / `20005755004`).

Lost-sample check (`perf report -i <F> --stats 2>/dev/null | grep -i lost`) across all six `perf.data` files:

- `n1000`: 0 lost events (no `LOST` lines; 21,633 `SAMPLE` events)
- `n1000_rep`: 0 lost events (no `LOST` lines; 21,650 `SAMPLE` events)
- `n8000`: 0 lost events (no `LOST` lines; 58,779 `SAMPLE` events)
- `n8000_rep`: 0 lost events (no `LOST` lines; 58,778 `SAMPLE` events)
- `n16000`: 0 lost events (no `LOST` lines; 62,754 `SAMPLE` events)
- `n40000`: 0 lost events (no `LOST` lines; 145,701 `SAMPLE` events)

## Commands as run

Host: `Linux bite-cristian-hel 7.0.0-48-generic x86_64` (32 hardware threads, `ulimit -l` = 8,192 KiB), `perf version 7.0.14`, native compiler `/workspaces/climb/census/ergo-nb2-cfbe79e3e1` (142,979,272 bytes, built from `cfbe79e3e17873e7d8e8c5a45f1336002651c3d2`), `ERGO_STD=$LANE/std` at `053179091ba3dd96b1601a45145127bfe7a70920` (identical `std/` to the sweep's `22aec91516`). Because `ulimit -l` is 8,192 KiB across 32 CPUs, `perf record` was passed `-m 32` (`(32+1) * 32 * 4 KiB = 4,224 KiB <= 8,192 KiB`); zero samples were lost at any size.

Generator (identical to `docs/receipts/linearity-floor-sweep.md`, verified byte-exact at `40963`, `338736`, `681324`, `1749104` bytes):

```sh
awk -v N=$N 'BEGIN{print "import io\nimport os\n"; C=N/200; for(c=0;c<C;c++) for(h=0;h<200;h++){k=(c*7919+h*104729)%1000003; if(h==0) printf "func f_%d_0() int { %d }\n",c,k; else printf "func f_%d_%d() int { f_%d_%d() + %d }\n",c,h,c,h-1,k} print "func main() needs os.Ambient {\n\tlet mut s = 0"; for(c=0;c<C;c++) printf "\ts = s + f_%d_199()\n",c; print "\twith context { io.Stdout: io.NewHost() } { io.Stdout.Println(\"\\(s)\") }\n}"}' > main.ergo
```

Profiling command (run sequentially, one size at a time, inside an 8 GiB no-swap scope with `nice -n 19` and `timeout 3600`; periods `1000000` at 1,000, `2000000` at 8,000, `5000000` at 16,000, `10000000` at 40,000):

```sh
systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 timeout 3600 env CI=1 ERGO_STD="$STD" ERGO_CACHE="$C" HOME="$C" perf record -m 32 -e instructions:u -c "$PERIOD" --call-graph fp -o "$F" -- /workspaces/climb/census/ergo-nb2-cfbe79e3e1 build --fresh -o "$OUT" ./main.ergo
```

All six runs completed well inside the 8 GiB / 3,600 s bounds (wall time: 4 s and 4 s at 1,000; 16 s and 16 s at 8,000; 35 s at 16,000; 161 s at 40,000).
