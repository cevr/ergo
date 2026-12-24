# Receipt: multi-worker cost, atomic RC counts, and unshared task crossings in native `ergo-self`

2026-12-24, measured at `36b1d2978517aa1a93de45c6afb4fc6d54436897` (no change to `compiler/nativert/ergo_task_fiber.c:450`'s `cfg.workers = 1u` default). Counts are hardware PMU `perf stat` (`instructions:u`, `cycles:u`, `cache-misses:u`, `task-clock:u`, `page-faults:u`) and exact runtime RC counters; wall-clock seconds sit in a second column.

**Verdict in one paragraph.** Changing `cfg.workers = 1u` alone to `2u`, `4u`, or `8u` fails immediately on both `check --fresh ./std/...` (SIGSEGV at ~3.8 s or lost-wakeup deadlock at 127.7 B `instructions:u`) and `build --fresh ./cmd/ergo` (SIGSEGV at ~113–117 s / 1.17 T `instructions:u`). Two independent blockers cause the failures: (1) **unlocked multi-worker bookkeeping** in `compiler/nativert/ergo_task_fiber.c` and `ergo_task.c` (`TransformRun` and `ErgoSet` mutate their member lists, running counts, and waiter pointers without locks, and spawn child fibers before finishing parent-side link initialization), and (2) **four task-crossing paths that pass heap blocks without `ERGO_RC_FLAG_SHARED`** — `tasks.Set.Go` (`ergo_set_spawn`), `tasks.Transform` closure `f` and slice `xs` (`ergo_tasks_transform_spawn`), and dynamically initialized package-level `let` globals (`nb2.*.init`, notably `sha256.roundK`, `compiler/check/types.basicNames`, `compiler/syntax.tokenNames`, `compiler/format.tokens`, and `std/math` tables) — producing **1.71 B** live cross-fiber non-atomic RC operations on `check ./std/...` and **1.51 B** on `build ./cmd/ergo`. In a scratch counterfactual that locks `ErgoSet`/`TransformRun` and shares all four paths, `ERGO_RC_CHECK` drops to **0** live cross-fiber violations, TSan reports **0** warnings over 600 s at 2 and 4 workers, and every run produces bit-for-bit identical output: sharing the remaining unshared crossings adds only **+0.44% `instructions:u`** (**+11.08%** atomic RC ops, because 89.9% were already `SHARED` via `sync.Ref`/`sync.Queue`) on `check ./std/...` while cutting wall time **3.07×** at 4 workers (**223.33 s → 72.86 s**, plateauing at 8 workers at **73.91 s**). On `build ./cmd/ergo`, sharing adds **+0.06% `instructions:u`** and gives **1.00×** wall speedup because `compiler/cmd/ergo/build_cmd.ergo:594` hardcodes `Jobs: 1` and lowering/emission/linking (~90% of instructions) are single-threaded.

## Machine and scratch build method

- **Host**: lane box `bite-cristian-hel` (`Linux 6.18.60-instabox #1 SMP PREEMPT_DYNAMIC x86_64`)
- **CPU / RAM**: 1 × AMD EPYC, 8 cores × 1 thread/core (no SMT), 15 GiB RAM, 4 GiB swap
- **Toolchain**: `cc (Ubuntu 15.2.0-16ubuntu1) 15.2.0`, `perf version 7.0.14`, `go version go1.27.4 linux/amd64`
- **Scratch binaries** (built outside the lane in `/tmp/nw-work`, never committed):
  - `ergo-self-w1`, `ergo-self-w2`, `ergo-self-w4`, `ergo-self-w8`: exact single-constant scratch builds replacing only `cfg.workers = 1u;` with `1u`/`2u`/`4u`/`8u` in `compiler/nativert/ergo_task_fiber.c:450`, linked freestanding with stock `prog_free.o` and stock `FreestandingFlags()`.
  - `ergo-self-rccount` / `ergo-self-rccount-noinline`: `cfg.workers = 0u` (reads `ERGO_WORKERS`) with atomic counters in `ergo_rc.c`, `ergo_rc_alloc.c`, and `ergo_task_fiber.c`; the `noinline` variant disables `rcEmitDupWord`/`rcEmitDropFast` inline unshared RC fast paths in `compiler/nb2/emit/rc.ergo` to count inline vs runtime unshared RC ops.
  - `ergo-self-audit`: `noinline` `prog_free.o` linked with `-DERGO_RC_CHECK` (non-trapping per-block owner tracking with cached `dup_slot`/`drop_slot` fast path and boundary graph walks before `ergo_task_spawn`, `ergo_set_spawn`, `ergo_tasks_transform_spawn`, and `ergo_tasks_set_policy`).
  - `ergo-self-tsan` / `ergo-self-tsan-noinline`: Hosted Linux `prog_hosted.o` linked with `cc -fsanitize=thread -pthread -pie` against `HostedLinux()` compiled with `-fsanitize=thread -DERGO_WANT_TSAN -g -O2`.
  - `ergo-cf-*` (Section 4 diagnostic counterfactual only): adds `ErgoLock` to `ErgoSet` and `TransformRun`, calls `ergo_closure_share` / `ergo_desc_share` at all four task-spawn boundaries, and emits `ergo_desc_share` over every `Desc.Drop` global right after `callInits`.

commands:
```sh
# Workload A (from lane root): pure 1-constant perf stat (W in 1 2 4 8, 2 runs each)
CI=1 ERGO_CACHE=<fresh-tmp> perf stat -e instructions:u,cycles:u,cache-misses:u,task-clock,page-faults -- /tmp/nw-work/ergo-self-w<W> check --fresh ./std/...

# Workload A: exact atomic RC counts (stock and noinline)
CI=1 ERGO_WORKERS=<W> ERGO_CACHE=<fresh-tmp> NW_OUT=<out> /tmp/nw-work/ergo-self-rccount check --fresh ./std/...
CI=1 ERGO_WORKERS=1   ERGO_CACHE=<fresh-tmp> NW_OUT=<out> /tmp/nw-work/ergo-self-rccount-noinline check --fresh ./std/...

# Workload A: unshared-block audit (ERGO_RC_CHECK + boundary walker)
CI=1 ERGO_WORKERS=1 ERGO_CACHE=<fresh-tmp> NW_OUT=<raw> /tmp/nw-work/ergo-self-audit check --fresh ./std/...

# Workload A: ThreadSanitizer (stock W in 1 2 4 8; noinline W=2)
CI=1 ERGO_WORKERS=<W> ERGO_CACHE=<fresh-tmp> TSAN_OPTIONS="halt_on_error=0:second_deadlock_stack=1:history_size=3" /tmp/nw-work/ergo-self-tsan check --fresh ./std/...

# Workload B (from lane/compiler): pure 1-constant perf stat (W in 1 2 4 8)
(cd compiler && ERGO_CACHE=<fresh-tmp> perf stat -e instructions:u,cycles:u,cache-misses:u,task-clock,page-faults -- /tmp/nw-work/ergo-self-w<W> build --fresh -o /tmp/nw-work/stage ./cmd/ergo)

# Workload B: exact atomic RC counts, unshared-block audit, and TSan
(cd compiler && ERGO_WORKERS=<W> ERGO_CACHE=<fresh-tmp> NW_OUT=<out> /tmp/nw-work/ergo-self-rccount build --fresh -o /tmp/nw-work/stage ./cmd/ergo)
(cd compiler && ERGO_WORKERS=1   ERGO_CACHE=<fresh-tmp> NW_OUT=<raw> /tmp/nw-work/ergo-self-audit build --fresh -o /tmp/nw-work/stage ./cmd/ergo)
(cd compiler && ERGO_WORKERS=<W> ERGO_CACHE=<fresh-tmp> TSAN_OPTIONS="halt_on_error=0:second_deadlock_stack=1:history_size=3" /tmp/nw-work/ergo-self-tsan build --fresh -o /tmp/nw-work/stage ./cmd/ergo)
```

*(Note: `instructions:k` reports `<not supported>` inside the instabox guest VM; all five user-mode hardware/software counters ran with 0% multiplexing.)*

---

## 1. Pure 1-constant measurement (`cfg.workers = 1, 2, 4, 8`)

### Workload A: `check --fresh ./std/...`

Output on every passing run: `ergo check: 323 packages, 2866 files read, 0 rewritten, 7844 remaining; 0 from the store, 1111 computed (787 parsed, 323 checked)`.

| `cfg.workers` | Run | Exit / outcome | `instructions:u` | Wall (s) | `cycles:u` | `cache-misses:u` | `task-clock:u` (s) | `page-faults:u` |
| ---: | ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | `0` (pass) | 1,902,073,458,309 | 225.16 | 972,666,843,509 | 7,520,721,916 | 225.08 | 447,541 |
| 1 | 2 | `0` (pass) | 1,902,072,924,178 | 221.51 | 959,122,538,694 | 7,363,773,047 | 221.45 | 447,546 |
| 2 | 1 | `139` (SIGSEGV) | 127,742,412,180 | 3.83 | 16,691,172,667 | 3,003,680 | 3.95 | 2,337 |
| 2 | 2 | `139` (SIGSEGV) | 135,918,817,473 | 4.06 | 17,715,374,639 | 3,209,538 | 4.19 | 4,239 |
| 4 | 1 | `124` (deadlock; 600 s cap) | 127,739,812,195 | 600.04 | 16,460,735,955 | 2,449,917 | 3.91 | 2,448 |
| 4 | 2 | `124` (deadlock; 600 s cap) | 127,739,949,030 | 600.03 | 16,470,165,075 | 2,886,634 | 4.10 | 2,397 |
| 8 | 1 | `124` (deadlock; 600 s cap) | 127,800,780,165 | 600.07 | 16,524,109,183 | 2,699,796 | 4.49 | 2,569 |
| 8 | 2 | `139` (SIGSEGV) | 128,191,375,794 | 3.85 | 16,526,360,294 | 2,543,956 | 4.03 | 3,089 |

Every multi-worker run fails in the very first parallel phase (~127.7 B `instructions:u`, ~3.9 s CPU — immediately after hashing the 205 MB binary and entering the first `tasks.Transform` file-hashing batch): either corrupting the allocator freelist via a premature free of unshared `sha256.roundK` (`SIGSEGV`) or losing a `TransformRun` wakeup (`task-clock:u` frozen at ~3.9–4.5 s until the 600 s timeout).

### Workload B: `build --fresh -o stage ./cmd/ergo`

| `cfg.workers` | Exit / outcome | `instructions:u` | Wall (s) | `cycles:u` | `cache-misses:u` | `task-clock:u` (s) | `page-faults:u` | Output (bytes) |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | `0` (pass) | 12,122,581,548,656 | 1,227.91 | 5,204,714,773,730 | 18,527,932,577 | 1,227.59 | 2,302,263 | 205,924,376 |
| 2 | `139` (SIGSEGV) | 1,169,272,814,573 | 113.25 | 488,299,877,988 | 970,844,351 | 113.52 | 292,283 | 0 |
| 4 | `139` (SIGSEGV) | 1,166,595,846,581 | 116.56 | 498,324,006,175 | 981,684,944 | 116.66 | 299,573 | 0 |
| 8 | `139` (SIGSEGV) | 1,166,662,243,839 | 116.26 | 496,517,949,481 | 951,327,973 | 116.36 | 293,801 | 0 |

All three multi-worker builds crash with `SIGSEGV` at ~1.17 T `instructions:u` (~113–117 s), inside the checking phase (the first ~10% of the build) before lowering or emission begins.

### Exact atomic RC operations (stock baseline at `cfg.workers = 1`)

Even with `cfg.workers = 1u`, `sync.Ref` and `sync.Queue` already call `ergo_desc_share`, so the runtime already executes **16.76 billion** atomic RC operations on `check ./std/...` and **89.02 billion** on `build ./cmd/ergo`. At `w = 2, 4, 8`, `ergo-self-rccount` exited `139` (SIGSEGV) on both workloads before reaching exit dump.

| Counter | Workload A (stock, `w=1`) | Workload A (noinline, `w=1`) | Workload B (stock, `w=1`) |
| --- | ---: | ---: | ---: |
| `dup_shared` (atomic `lock addl`) | 8,381,039,585 | 8,381,031,380 | 44,508,997,122 |
| `rel_shared` (atomic `lock subl`) | 8,381,710,088 | 8,381,701,885 | 44,509,920,966 |
| `rel_shared_last` (shared frees + acq fence) | 589,965 | 589,965 | 863,508 |
| `count_shared` (atomic acquire load) | 8,107 | 8,107 | 7,263 |
| **Total atomic RC ops** | **16,762,757,780** | **16,762,741,372** | **89,018,925,351** |
| `dup_unshared` (runtime calls) | 1,845,492,199 | 2,721,793,813 | 8,961,187,119 |
| `rel_unshared` (runtime calls) | 2,128,296,319 | 2,838,057,790 | 10,278,556,589 |
| `rel_unshared_last` (unshared frees) | 116,349,771 | 116,344,517 | 594,119,503 |
| `dup_static` / `rel_static` | 148,164,733 / 190,367,453 | 148,163,182 / 190,365,902 | 500,798,994 / 821,910,602 |
| `count_unshared` | 608,702,978 | 594,352,020 | 1,663,301,377 |
| `share_marked` / `share_already` | 589,933 / 1,640,318 | 589,933 / 1,638,566 | 863,486 / 3,439,993 |
| `alloc_shared` / `alloc_unshared` | 32 / 116,939,704 | 32 / 116,934,450 | 22 / 594,982,989 |
| Spawns (`task` / `set` / `transform` / `tf_call`) | 0 / 1,637 / 935 / 13,471 | 0 / 1,637 / 935 / 13,471 | 0 / 662 / 72 / 1,122 |

Comparing Workload A stock vs `noinline`: inline RC fast paths absorbed **876,301,614** unshared dups and **709,761,471** unshared drops (~1.59 B ops), while **74.9%** of all non-static RC dups+drops (16.76 B of 22.32 B) already hit the atomic `SHARED` path even on 1 worker.

---

## 2. Blocks reaching a second task without `ERGO_RC_FLAG_SHARED`

unshared: **136,486** unique unshared blocks cross a task boundary in `check --fresh ./std/...` (**87,854** hit **1,711,928,641** live cross-fiber non-atomic RC operations while their owner fiber is still running), and **188,604** unique unshared blocks cross in `build --fresh ./cmd/ergo` (**111,444** hit **1,509,312,998** live cross-fiber non-atomic RC operations). Both audit runs ran to completion at `ERGO_WORKERS=1` with `noinline` RC + `ERGO_RC_CHECK`, **0** hash-table overflows (`btab_overflow=0`, `atab_overflow=0`), and **0** unowned accesses (`check_noowner_dup=0`, `check_noowner_drop=0`).

Every single unshared cross-fiber access comes from **four passing operations** (plus two unexercised spawn paths verified by code inspection):

| Passing operation | Runtime / compiler location | Workload A boundary unique blocks (bytes / crossings) | Workload A live cross-fiber RC events (unique blocks) | Workload B boundary unique blocks (bytes / crossings) | Workload B live cross-fiber RC events (unique blocks) |
| --- | --- | ---: | ---: | ---: | ---: |
| `tasks.Set.Go` (closure `body`) | `ergo_task_fiber.c:579` (`ergo_set_spawn`) | 20,011 (100.4 MB / 8,763,679) | 1,272,705,359 (19,534) | 23,822 (247.4 MB / 4,926,843) | 1,447,895,428 (22,844) |
| `tasks.Transform` closure `f` | `ergo_task_fiber.c:1035` (`ergo_tasks_transform_spawn`) | 114,422 (546.6 MB / 128,996) | 366,997,427 (67,202) | 164,707 (1,223.6 MB / 164,707) | 54,405,524 (88,597) |
| `tasks.Transform` input slice `xs` | `ergo_task_fiber.c:1035` (`ergo_tasks_transform_spawn`) | 2,045 (11.3 MB / 2,045) | 66,416,411 (1,110) | 72 (18.0 KB / 72) | 0 (0) |
| Package `let` globals (`nb2.*.init`) | `compiler/nb2/emit/entry.ergo:917` (`callInits`) + `OGlobal` | 8 accessed live (of 165 `drop=1` globals) | 5,809,444 (8) | 3 accessed live (of 165 `drop=1` globals) | 7,012,046 (3) |
| `task.Go` (closure `body`) | `ergo_task_fiber.c:257` (`ergo_task_spawn`) | 0 spawns | 0 | 0 spawns | 0 |
| `tasks.SetPolicy` (closure `decide`) | `ergo_task.c:236` (`ergo_tasks_set_policy`) | 0 spawns | 0 | 0 spawns | 0 |
| **Total** | | **136,486** (658.3 MB) | **1,711,928,641 (87,854)** | **188,604** (1,471.0 MB) | **1,509,312,998 (111,444)** |

*(Note: `ergo_task_spawn` and `ergo_tasks_set_policy` had 0 calls in these two workloads, but by code inspection neither calls `ergo_closure_share`, so both must share their closure alongside `ergo_set_spawn` and `ergo_tasks_transform_spawn`. By contrast, `sync.Ref`, `sync.Queue`, `with context` [which wraps its chain in `ergo_ref_new`], `actor_clo`, `ergo_set_member_end`, and `ergo_unwind` already call `ergo_desc_share` / `ergo_rc_share`. Clean post-join ownership transfers where the allocating fiber already ended accounted for `check_transfers = 394,522` in Workload A and `3,535` in Workload B.)*

### Top unshared block types by operation and live cross-fiber RC events

**Workload A (`check --fresh ./std/...`, top types accounting for >95% of live cross-fiber RC events):**

| Passing operation | Closure / call site | Block kind & type | Unique blocks (live) | Live cross-fiber RC events (dup + drop) |
| --- | --- | --- | ---: | ---: |
| `tasks.Set.Go` | `compiler/check/task` (`func()unit!{queue.Closed}`) | `[]uint32` (syntax node/token arrays) | 9,088 | 1,041,531,154 |
| `tasks.Set.Go` | `compiler/check/task` | `[]byte` (source/token buffers) | 2,490 | 216,894,140 |
| `tasks.Set.Go` | `compiler/check/task` | `string` (paths, file texts) | 1,151 | 7,909,634 |
| `tasks.Set.Go` | `compiler/check/task` | `Map[string, map[string]bool]` | 1 | 806,586 |
| `tasks.Transform:fn` | `compiler/check/bind` (`func(bind.span)bind.Body`) | `[]uint32` | 3,205 | 131,394,454 |
| `tasks.Transform:fn` | `compiler/check/bind` | `[]store.Decl`, `[]dense.Opt[store.PNode]`, `[]store.Func`, `[]store.TypeName`, `[]dense.Opt[store.Decl]`, `[]store.PkgName`, `[]store.Var`, `[]store.Prints`, `[]store.TKey`, `[]store.Frozen`, `[]store.Context`, `[]bool` | 6,348 | 158,346,964 |
| `tasks.Transform:fn` | `compiler/check/bind` | `[]string` & `string` | 13,751 | 44,012,482 |
| `tasks.Transform:fn` | `compiler/check/bind` | `Map[store.TKey, dense.ID[store.TKey]]` | 641 | 11,301,020 |
| `tasks.Transform:fn` | `compiler/check/rows` (`func(rows.bodySpan)[]rows.bodyResult`) | `[]dense.ID[store.TKey]`, `[]bool`, `[]dense.Opt[store.TKey]`, `[]string`, `[]store.XRef`, `string`, `[]types.IfaceDecl` (339 MB), `[]int` (62 MB), `[]types.Iface` (20.6 MB) | 17,881+ | 9,974,492+ |
| `tasks.Transform:xs` | `compiler/cmd/ergo` (`func(string)string`) | `string` (file contents read by `read_fd_text`) | 787 | 66,415,119 |
| Package globals (`init`) | `nb2.15640.init` (8 globals, full list below) | `[]uint32`, `[]string`, `[]float64` | 8 | 5,809,444 |

**Workload B (`build --fresh ./cmd/ergo`, top types accounting for >98% of live cross-fiber RC events):**

| Passing operation | Closure / call site | Block kind & type | Unique blocks (live) | Live cross-fiber RC events (dup + drop) |
| --- | --- | --- | ---: | ---: |
| `tasks.Set.Go` | `compiler/check/task` (`func()unit!{queue.Closed}`) | `[]uint32` (syntax node/token arrays) | 13,557 | 1,087,138,971 |
| `tasks.Set.Go` | `compiler/check/task` | `[]byte` (source/token buffers) | 3,705 | 292,625,889 |
| `tasks.Set.Go` | `compiler/check/task` | `string` (file texts, paths) | 1,303 | 41,893,229 |
| `tasks.Set.Go` | `compiler/check/task` | `[]compiler/check/task.Package` (canonical pkg paths) | 72 | 11,853,382 |
| `tasks.Set.Go` | `compiler/check/task` | `[]compiler/check/bind.File` | 144 | 10,108,104 |
| `tasks.Set.Go` | `compiler/check/task` | `Map[string, map[string]bool]` | 1 | 2,295,050 |
| `tasks.Set.Go` | `compiler/check/task` | `[]compiler/check/expr.Dep` | 1 | 1,722,724 |
| `tasks.Transform:fn` | `compiler/check/rows` (`func(rows.bodySpan)[]rows.bodyResult`) | `[]uint32`, `[]store.TKey`, `[]int`, `Map[store.TKey, dense.ID[store.TKey]]`, `[]dense.ID[store.TKey]`, `[]dense.Opt[store.TKey]`, `[]bool`, `[]store.XRef`, `[]string`, `string`, `[]expr.Inst`, `[]types.IfaceDecl` (901 MB) | 88,597 | 54,405,524 |
| Package globals (`init`) | `nb2.15640.init` (3 globals, full list below) | `[]string`, `[]uint32` | 3 | 7,012,046 |

### All unshared package-level `let` globals touched cross-fiber (complete list)

The `compiler/cmd/ergo` binary contains **1,470** globals, of which **165** have `Desc.Drop = true` (heap-allocated on the root fiber during `nb2.15640.init` without `ERGO_RC_FLAG_SHARED`). Every single `pass_op == 0` live cross-fiber event in both workloads belonged to these exact globals (0 non-global untagged blocks):

| Global (`init` symbol) | Type | Cross-fiber reader | Workload A live events | Workload B live events |
| --- | --- | --- | ---: | ---: |
| `sha256.roundK` (`std/sha256/native.ergo:9`) | `[]uint32` | `sha256.compressWords` | 2,732,852 | 1,970,556 |
| `compiler/check/types.basicNames` | `[]string` | `types.basicOrdinal` | 1,920,164 | 5,041,434 |
| `compiler/syntax.tokenNames` | `[]string` | `syntax.keyword` | 572,426 | 0 |
| `compiler/format.tokens` | `[]string` | `format.tokenTextAt` | 518,190 | 0 |
| `math.lnTab` | `[]float64` | `math.logBody` | 65,592 | 0 |
| `math.expScale` | `[]float64` | `math.expBody` | 82 | 0 |
| `math.expTail` | `[]float64` | `math.expBody` | 82 | 0 |
| `compiler/check/expr.BuiltinWrappers` | `[]string` | `expr.wrapperBuiltin` | 56 | 56 |
| **Total** | | | **5,809,444** | **7,012,046** |

---

## 3. ThreadSanitizer reports (pure 1-constant)

| Workload | Binary | `ERGO_WORKERS` | Exit | Elapsed (s) | TSan warnings | Distinct races reported |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| A (`check ./std/...`) | stock | 1 | `124` (480 s cap) | 480 | **0** | none |
| A (`check ./std/...`) | stock | 2 | `66` (TSan exit) | 7 | **9** | `ergo_task_fiber.c:903,905,908` (`transform_unlist`), `:967,968,970` (`ergo_transform_fiber_main`), `ergo_rc.c:52` (`ergo_rc_release`) |
| A (`check ./std/...`) | stock | 4 | `66` + SEGV | 7 | **14** | above + `ergo_rc.c:77` (`ergo_rc_release` vs `ergo_alloc.c:427` `free_remote` in `sha256.compressWords`) + **SEGV** at `ergo_alloc.c:395` (`alloc_impl`) |
| A (`check ./std/...`) | stock | 8 | `124` (deadlock) | 480 | **18** | above + `ergo_task_fiber.c:910` (`transform_unlist`), `:1011` (`transform_on_fiber`) |
| A (`check ./std/...`) | noinline | 2 | `124` (deadlock) | 481 | **18** | `transform_unlist`, `ergo_transform_fiber_main`, `ergo_alloc.c:427` (`free_remote` vs `ergo_rc.c:52` in `sha256.compressWords`) |
| B (`build ./cmd/ergo`) | stock | 1 | `124` (240 s cap) | 245 | **0** | none |
| B (`build ./cmd/ergo`) | stock | 2 | `124` (300 s cap) | 305 | **1** | `ergo_task_fiber.c:592` (`ergo_set_spawn`) vs `:560` (`ergo_set_fiber_main`) on `*ergo_set_running_word(h)` |
| B (`build ./cmd/ergo`) | stock | 4 | `124` (300 s cap) | 305 | **1** | `ergo_task_fiber.c:592` (`ergo_set_spawn`) vs `:560` (`ergo_set_fiber_main`) |
| B (`build ./cmd/ergo`) | stock | 8 | `124` (300 s cap) | 306 | **0** | (still in early startup within 300 s TSan cap) |

**Root causes exposed by TSan:**
1. **Unshared global UAF -> freelist corruption (`SIGSEGV`)**: in `tsan_stock_std_w4` and `tsan_noinline_std_w2`, parallel `tasks.Transform` fibers call `sha256.compressWords` (`std/sha256/native.ergo:122`), concurrently executing non-atomic RC dup/drop on unshared `sha256.roundK`. Lost increments drive `hdr->rc` to 1; one thread frees `roundK` (`ergo_rc_free` → `ergo_alloc.c:427` `free_remote` writes the freelist next-pointer over `hdr`) while another thread still reads `hdr->flags` in `ergo_rc.c:52`, corrupting the slab freelist and crashing `ergo_alloc.c:395` (`alloc_impl`).
2. **Unlocked `TransformRun` (`ergo_task_fiber.c:899-1015`)**: `transform_on_fiber` spawns child fibers *before* linking `c` into `r->calls`, setting `c->fiber = f`, and incrementing `r->running`; child fibers unlink `c`, decrement `r->running`, and read/clear `r->waiter` with no mutex. This races on `r->calls` / `r->running` / `r->waiter` and loses wakeups in `transform_wait`, explaining the 600 s deadlocks at `w = 4` and `w = 8`.
3. **Unlocked `ErgoSet` (`ergo_task_fiber.c:515-626`, `ergo_task.c:210-345`)**: `ergo_set_spawn` spawns child fibers *before* linking `r` into `*members` and setting `r->fiber = f`, and mutates `*running`, `*members`, `*waiters`, `s->closed`, `s->failed`, `s->next_id`, and `s->defect` without a lock.

---

## 4. Counterfactual scratch measurement: what 2, 4, and 8 workers cost and give

To verify that no deeper race hides behind the 3.8 s crash and to measure the real multi-worker cost and speedup on full green runs, we built a second scratch binary set (`ergo-cf-*`, never committed) that fixes only the two blockers above: (a) `ErgoLock` around `ErgoSet` and `TransformRun` shared state (linking `c`/`r` and incrementing `running` before `ergo_spawn`), and (b) `ergo_closure_share` / `ergo_desc_share` at `ergo_task_spawn`, `ergo_set_spawn`, `ergo_tasks_set_policy`, `ergo_tasks_transform_spawn` (`f` and `xs`), and all 165 `Desc.Drop` package globals immediately after `callInits`.

**Completeness checks on the counterfactual:**
- **`ergo-cf-audit` (`check --fresh ./std/...`, `w=1`, 251 s, exit 0)**: `check_live_events = 0` (down from 1,711,928,641), `BOUNDARY SUMMARY BY OP: 0 distinct tuples` (down from 147 tuples / 136,486 blocks), `boundary_shared_skips = 3,507` (= 1,637 `Set.Go` + 935 `Transform:fn` + 935 `Transform:xs`), `btab_overflow = 0`, `atab_overflow = 0`.
- **`ergo-cf-tsan` (`check --fresh ./std/...`)**: **0 TSan warnings** across 600 s at `ERGO_WORKERS=2` (68,283 CPU ticks) and **0 TSan warnings** across 600 s at `ERGO_WORKERS=4` (75,787 CPU ticks), vs 9–18 warnings + SEGV in 7 s on stock.
- **Bit-for-bit determinism**: all 8 Workload A runs exited `0` with identical check summaries; all 4 Workload B runs (`w = 1, 2, 4, 8`) exited `0` and produced identical 205,924,376-byte binaries (`sha256: ddc198f34bcbc9d5d81236569f00e2255523d1849d8125037fe993f8d60292b2`).

### Workload A counterfactual (`check --fresh ./std/...`, mean of 2 runs per `w`)

| Config | `w` | `instructions:u` | vs stock `w=1` | Wall (s) (r1 / r2) | Speedup vs stock `w=1` | `cycles:u` | `cache-misses:u` | `task-clock:u` (s) | Util (CPUs) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| stock | 1 | 1,902,073,191,244 | 1.000× | 223.33 (225.16 / 221.51) | 1.00× | 965.89 B | 7.44 B | 223.26 | 1.00 |
| cf | 1 | 1,910,463,079,632 | +0.44% | 233.37 (231.70 / 235.03) | 0.96× | 994.91 B | 7.69 B | 233.30 | 1.00 |
| cf | 2 | 1,910,393,461,034 | +0.44% | **129.58** (131.48 / 127.69) | **1.72×** (1.80× vs cf w1) | 947.44 B | 6.64 B | 221.99 | 1.71 |
| cf | 4 | 1,910,346,782,394 | +0.44% | **72.86** (73.00 / 72.72) | **3.07×** (3.20× vs cf w1) | 955.59 B | 6.46 B | 222.17 | 3.05 |
| cf | 8 | 1,910,369,494,797 | +0.44% | **73.91** (73.36 / 74.46) | **3.02×** (3.16× vs cf w1) | 1,018.16 B | 6.45 B | 246.07 | 3.33 |

**Exact atomic RC delta on Workload A (identical across `w = 1, 2, 4, 8` to the single operation):**

| Counter | Stock `w=1` | Counterfactual `w=1,2,4,8` | Delta |
| --- | ---: | ---: | ---: |
| `dup_shared` (atomic) | 8,381,039,585 | 9,309,960,090 | +928,920,505 (+11.08%) |
| `rel_shared` (atomic) | 8,381,710,088 | 9,310,719,153 | +929,009,065 (+11.08%) |
| `count_shared` (atomic) | 8,107 | 61,546 | +53,439 |
| **Total atomic RC ops** | **16,762,757,780** | **18,620,740,789** | **+1,857,983,009 (+11.08%)** |
| `share_marked` | 589,933 | 676,441 | +86,508 (+14.66%) |
| `dup_unshared` / `rel_unshared` (runtime) | 1,845.5 M / 2,128.3 M | 1,293.9 M / 1,573.4 M | −551.6 M / −554.9 M |

Adding full sharing costs **+8.39 B `instructions:u` (+0.44%)** and **+1.86 B atomic RC ops (+11.08%)**. Moving from 1 to 2 and 4 workers adds **zero** extra user instructions and actually *reduces* total `cycles:u` and `cache-misses:u` (expanded per-core L2/L3 cache outweighs atomic contention up to 4 cores), delivering **3.07×** wall speedup (223.3 s → 72.9 s). Scaling plateaus between 4 and 8 workers (**72.86 s → 73.91 s**, `cycles:u` +6.6%) due to the stdlib package-DAG critical path and atomic RC / `sync.Ref` cache-line contention.

### Workload B counterfactual (`build --fresh -o stage ./cmd/ergo`)

| Config | `w` | `instructions:u` | vs stock `w=1` | Wall (s) | Speedup vs stock `w=1` | `cycles:u` | `cache-misses:u` | `task-clock:u` (s) | Util (CPUs) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| stock | 1 | 12,122,581,548,656 | 1.000× | 1,227.91 | 1.00× | 5,204.71 B | 18.53 B | 1,227.59 | 1.000 |
| cf | 1 | 12,130,053,265,572 | +0.06% | 1,240.91 | 0.99× | 5,261.50 B | 18.68 B | 1,240.55 | 1.000 |
| cf | 2 | 12,129,962,618,029 | +0.06% | 1,255.01 | 0.98× | 5,351.69 B | 18.69 B | 1,257.31 | 1.002 |
| cf | 4 | 12,129,937,837,044 | +0.06% | 1,275.93 | 0.96× | 5,403.50 B | 19.23 B | 1,282.04 | 1.005 |
| cf | 8 | 12,130,023,434,234 | +0.06% | 1,242.65 | 0.99× | 5,291.51 B | 18.79 B | 1,248.95 | 1.005 |

Why `build ./cmd/ergo` stays at **1.000–1.005 CPUs**: (1) `compiler/cmd/ergo/build_cmd.ergo:594` hardcodes `Jobs: 1` in its `executeCheckLoaded` call, so package checking runs serially (only `compiler/check/rows`'s 72 `tasks.Transform` batches overlap briefly, ~6 s of CPU out of 1,240 s), and (2) `fromcheck`, `rc.Insert`, `emit.ObjectRC`, and `objfmt.LinkExecutable` (~90% of the 12.13 T instructions) are single-threaded.

### Not measured

- `ergo-cf-rccount` on Workload B (`build ./cmd/ergo`, Step 9 of the counterfactual run) was cut by the 220-minute box timeout after Step 8 finished; the Audit B count (`1,509,312,998` live cross-fiber unshared RC events on top of `89,018,925,351` baseline atomic RC ops, i.e., ~+1.7%) and the `+0.06%` `instructions:u` delta bound its exact magnitude.
- `ergo-cf-tsan` on Workload A was capped at 600 s per worker count (0 warnings across 68k–76k CPU ticks) rather than full completion under TSan slowdown; Workload B was not run under `ergo-cf-tsan`.
- `linux/arm64` and `darwin/arm64` (where `ldaxr`/`stlxr` or LSE `ldaddal` atomic costs differ from x86-64 `lock addl`/`subl`) were not measured.

---

## 5. What the next row (workers on) needs from this receipt

1. **Lock `ErgoSet` and `TransformRun` in `compiler/nativert/ergo_task.c` and `ergo_task_fiber.c`**: add an `ErgoLock` to each, link the child run record and increment `running` *before* `ergo_spawn`, and hold the lock across `members`/`calls`, `running`, `waiters`/`waiter`, `closed`, `failed`, `next_id`, and `defect`, unlocking around `ergo_park`.
2. **Share every task-spawn boundary in `ergo_task_fiber.c` / `ergo_task.c`**: call `ergo_closure_share` on `body`/`f`/`decide` in `ergo_task_spawn`, `ergo_set_spawn`, `ergo_tasks_set_policy`, and `ergo_tasks_transform_spawn`, and call `ergo_rc_share(xs.ptr)` + per-element `ergo_desc_share` on `xs` in `ergo_tasks_transform_spawn`.
3. **Share (or freeze as `ERGO_RC_FLAG_STATIC`) package-level `let` globals after `callInits`** (`compiler/nb2/emit/entry.ergo` + `rc.ergo`): every `Desc.Drop` global is read-only after `callInits`. Marking them `ERGO_RC_FLAG_SHARED` is immediately TSan-safe (costing ~5.8 M–7.0 M atomic RC ops); better still, marking immutable globals `ERGO_RC_FLAG_STATIC` (or skipping RC on `OGlobal` reads) makes `sha256.roundK` and `types.basicNames` zero-atomic no-ops.
4. **Cap default workers sensibly (or expose `ERGO_WORKERS`) and wire `build_cmd.ergo:594`**: on 8 cores, `check ./std/...` captures all its **3.07×** gain by **4 workers** with zero cycle regression (8 workers adds +6.6% cycles for no wall gain); `ergo build` needs `build_cmd.ergo:594` (`Jobs: 1`) wired to worker count (plus parallel lowering/emission in a later row) before multi-worker execution speeds up full builds.
