# Fixpoint stage-1 builders: default, locked native seed, and current-tree native (2026-12-30)

Three cold runs of `compiler/nb2/nb2fixpoint.sh --cold` on one tree (`993cf5d7598005183ccf3deab94033f46b47ef21`, built with `go version go1.27.4 linux/amd64`, measured with `perf version 7.0.14` on `hel`, 2026-12-27 to 2026-12-28 for the three-column `-c 1000000000` run and 2026-12-30 for the `default` `-c 10000000` rerun). All three columns converge on the exact same `s3` bytes (`143,024,216` bytes, sha256 `9480d2d729dbb1d29c9135deb1fbd95a25ac29569522869e88340abb417ee939`). Headline: `native` takes **7.64T** instructions (1,506 s stage sum), `seed` takes **14.60T** (2,275 s), and `default` takes **21.96T** (4,398 s; **22.16T** in the `-c 10000000` rerun), and only `native` has stage 1 already equal to stage 2 and stage 3.

head: 993cf5d7598005183ccf3deab94033f46b47ef21
scope: systemd-run --user --scope -q -p MemoryMax=20G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19

stage default 1: 812 s 6186100000000 instructions
stage default 2: 3174 s 13379240000000 instructions
stage default 3: 412 s 2547380000000 instructions
fixpoint default: ok 4398 s 21963402669880 instructions stage1 differs

stage seed 1: 1112 s 7735000000000 instructions
stage seed 2: 673 s 4289000000000 instructions
stage seed 3: 490 s 2532000000000 instructions
fixpoint seed: ok 2275 s 14603566454349 instructions stage1 differs

stage native 1: 506 s 2531000000000 instructions
stage native 2: 520 s 2535000000000 instructions
stage native 3: 480 s 2532000000000 instructions
fixpoint native: ok 1506 s 7643648428458 instructions stage1 equals

shortest: native (1506 s stage sum, 1510 s wall; seed 2275 s / 2279 s; default 4398 s / 4402 s); instructions give the same order: native 7,643,648,428,458 < seed 14,603,566,454,349 < default 21,963,402,669,880 (22,159,533,135,669 in the -c 10000000 rerun).
seed at main: beats the default by 2892 s (1506 s vs 4398 s stage sum; 1510 s vs 4402 s wall, 2.92x faster despite heavier host load 76.74 -> 56.68 vs 35.96 -> 44.10) and by 14,319,754,241,422 instructions (7,643,648,428,458 vs 21,963,402,669,880, 2.87x fewer; 2.90x against the -c 10000000 rerun's 22,159,533,135,669), while converging on the exact same s3 bytes (sha256 9480d2d729dbb1d29c9135deb1fbd95a25ac29569522869e88340abb417ee939) and making stage 1 already equal stage 2 and stage 3.
early stop: 7 of 20 recent first-parent orchestrator landings on main (a1f8ed799c..345192ef3c, 2026-12-27 to 2026-12-29) changed no file under compiler/nb2 (4 of 20 also changed no file under compiler/objfmt or compiler/nativert; 2 of 20 changed no file under compiler/ at all). Limit: stage 1 equals stage 2 only if stage 1's builder emits as this tree does, so this count applies only to a builder taken from the main before the landing, not to a pinned seed (which lags behind every emission change since it was built); and when stage 2 comes from a kept store, the cold stage 3 is what proves the store, so an early stop needs a cold stage of its own.

## Results

Seconds under shared host load are not comparable across runs; `instructions:u` is the load-independent measure. Column `default` keeps run 1's seconds and `perf stat` total (load 35.96 -> 44.10) and takes its stage instruction split from the `-c 10000000` rerun on the same tree; both `default` runs are shown side by side below.

| Metric | `default` (run 1, `-c 1B`) | `default` (rerun, `-c 10M`) | `seed` (`-c 1B`) | `native` (`-c 1B`) |
| --- | ---: | ---: | ---: | ---: |
| Stage-1 builder | `bin/ergo` (Go route) | `bin/ergo` (Go route) | locked `seed-1` (`608ae8e50d`) | `out-default/s3` (`993cf5d759`) |
| Builder size (bytes) | 189,839,126 | 189,839,126 | 207,712,592 | 143,024,216 |
| Builder sha256 (prefix) | `44d74bec0681` | `44d74bec0681` | `31b2f17e8193` | `9480d2d729db` |
| UTC window | 12-27 23:54 -> 12-28 01:07 | 12-30 00:26 -> 01:50 | 12-28 01:07 -> 01:45 | 12-28 01:45 -> 02:10 |
| Host load (1m start -> end) | 35.96 -> 44.10 | 51.93 -> 57.01 | 46.57 -> 76.20 | 76.74 -> 56.68 |
| Stage 1 seconds | 812 s | 701 s | 1,112 s | 506 s |
| Stage 2 seconds | 3,174 s | 3,927 s | 673 s | 520 s |
| Stage 3 seconds | 412 s | 433 s | 490 s | 480 s |
| Stage sum / wall seconds | 4,398 s / 4,402 s | 5,061 s / 5,063 s | 2,275 s / 2,279 s | 1,506 s / 1,510 s |
| `perf stat` `instructions:u` | 21,963,402,669,880 | 22,159,533,135,669 | 14,603,566,454,349 | 7,643,648,428,458 |
| Stage 1 `instructions:u` (`perf record`) | 4,876,000,000,000 (undercounted) | 6,186,100,000,000 | 7,735,000,000,000 | 2,531,000,000,000 |
| Stage 2 `instructions:u` (`comm s1`) | 13,270,000,000,000 | 13,379,240,000,000 | 4,289,000,000,000 | 2,535,000,000,000 |
| Stage 3 `instructions:u` (`comm s2`) | 2,529,000,000,000 | 2,547,380,000,000 | 2,532,000,000,000 | 2,532,000,000,000 |
| Script harness (`sha256sum`/`cmp`/`chmod`) | 0 (unsampled at 1B) | 720,000,000 | 0 (unsampled at 1B) | 0 (unsampled at 1B) |
| 3-stage split sum vs `perf stat` | -5.87% (3,557 forks) | -0.21% (+0.68% vs run 1) | -0.33% | -0.60% |
| `s1` size (bytes) & sha256 (prefix) | 48,042,144 (`d488f062f34a`) | 48,042,144 (`d488f062f34a`) | 148,927,824 (`c078e6ada50e`) | 143,024,216 (`9480d2d729db`) |
| `s1 == s2` | differs (byte 25) | differs (byte 25) | differs (byte 41) | **equals** |
| `s2 == s3` (bytes & sha256 prefix) | equals (143,024,216, `9480d2d729db`) | equals (143,024,216, `9480d2d729db`) | equals (143,024,216, `9480d2d729db`) | equals (143,024,216, `9480d2d729db`) |

## Commands as run

All four fixpoint runs ran serially on the same tree (`993cf5d7598005183ccf3deab94033f46b47ef21`) in the lane `/workspaces/.work/ergo/nb2fixpoint-stage-1-is-built-by-the-native-seed-and-each-stages-seconds-are-a-receipt-where-a-go-lowered-program-runs-stage-2`, using `--cold` so that no column could read a kept store (without `--cold`, `default` can reuse stages 1 and 2 from a kept store while setting `NB2FIXPOINT_ERGO` without `NB2FIXPOINT_STORE` forces every stage cold).

```sh
# Build bin/ergo (and bin/ergo-self) on the measured tree (wall 710 s, load 71.77 -> 35.96):
systemd-run --user --scope -q -p MemoryMax=20G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 \
  env ERGO_GO=system sh scripts/build-ergo.sh

# (a) default (run 1, perf record -c 1000000000):
systemd-run --user --scope -q -p MemoryMax=20G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 \
  perf stat -x, -e instructions:u -o /tmp/opencode/fixpoint-stage-1/stat-default.csv -- \
  perf record -B -T -e instructions:u -c 1000000000 -o /tmp/opencode/fixpoint-stage-1/perf-default.data -- \
  env -u NB2FIXPOINT_ERGO -u NB2FIXPOINT_STORE ERGO_GO=system \
  sh compiler/nb2/nb2fixpoint.sh --cold /tmp/opencode/fixpoint-stage-1/out-default

# (b) seed (locked native seed-1 from toolchain/seed.lock, perf record -c 1000000000):
SEED_BIN=$(sh scripts/build-ergo.sh --seed)
# -> /home/exedev/.cache/ergo/seed/31b2f17e8193eee5767f4924f93602249f4497ef57974f493dc58a04498adebc
systemd-run --user --scope -q -p MemoryMax=20G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 \
  perf stat -x, -e instructions:u -o /tmp/opencode/fixpoint-stage-1/stat-seed.csv -- \
  perf record -B -T -e instructions:u -c 1000000000 -o /tmp/opencode/fixpoint-stage-1/perf-seed.data -- \
  env -u NB2FIXPOINT_STORE ERGO_GO=system NB2FIXPOINT_ERGO="$SEED_BIN" \
  sh compiler/nb2/nb2fixpoint.sh --cold /tmp/opencode/fixpoint-stage-1/out-seed

# (c) native (current tree's ./cmd/ergo-nb2 from out-default/s3, perf record -c 1000000000):
systemd-run --user --scope -q -p MemoryMax=20G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 \
  perf stat -x, -e instructions:u -o /tmp/opencode/fixpoint-stage-1/stat-native.csv -- \
  perf record -B -T -e instructions:u -c 1000000000 -o /tmp/opencode/fixpoint-stage-1/perf-native.data -- \
  env -u NB2FIXPOINT_STORE ERGO_GO=system NB2FIXPOINT_ERGO=/tmp/opencode/fixpoint-stage-1/out-default/s3 \
  sh compiler/nb2/nb2fixpoint.sh --cold /tmp/opencode/fixpoint-stage-1/out-native

# (a') default rerun with 100x finer sampling (-c 10000000) to recover stage 1's Go toolchain forks:
systemd-run --user --scope -q -p MemoryMax=20G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 \
  perf stat -x, -e instructions:u -o /tmp/opencode/fixpoint-stage-1/stat-default-10m.csv -- \
  perf record -B -T -e instructions:u -c 10000000 -o /tmp/opencode/fixpoint-stage-1/perf-default-10m.data -- \
  env -u NB2FIXPOINT_ERGO -u NB2FIXPOINT_STORE ERGO_GO=system \
  sh compiler/nb2/nb2fixpoint.sh --cold /tmp/opencode/fixpoint-stage-1/out-default-10m

# Stage split extraction (repeated for each perf-*.data file):
perf report --stdio -n --show-total-period --sort comm -i /tmp/opencode/fixpoint-stage-1/perf-default-10m.data
```

## Process attribution and the `-c 1000000000` finding

- **How each stage is attributed**: `nb2fixpoint.sh` probes `build --help` once and then runs `build -o OUT/sK ./cmd/ergo-nb2 --fresh`, so each stage binary shows 2 execs in `perf script --show-task-events`. `comm s1` is stage 2, `comm s2` is stage 3, and stage 1 is the stage-1 builder plus (for `default`) every child of the Go toolchain it spawns. Every instruction of the Go toolchain's children counts in stage 1.
- **`default` (`-c 10000000` rerun, 0 lost samples)**:
  - Stage 1 (`6,186,100,000,000` total, 27.98% of three-stage sum): `ergo` `5,239,570,000,000` (2 execs) + Go toolchain children `946,530,000,000` (`compile` `933,900,000,000` across 400 execs, `link` `7,410,000,000` across 3 execs, `go` `3,990,000,000` across 5 execs, `asm` `780,000,000` across 152 execs, and `preprofile` `450,000,000` across 2 execs forked directly by `go` PID 1743983).
  - Stage 2: `s1` `13,379,240,000,000` (60.50%).
  - Stage 3: `s2` `2,547,380,000,000` (11.52%).
  - Post-stage-3 `nb2fixpoint.sh` harness forked by `sh` (not part of stages 1-3): `sha256sum` `660,000,000` (2 execs), `cmp` `40,000,000` (1 exec), `chmod` `20,000,000` (3 execs) = `720,000,000` (0.003%).
  - Check within 1%: the three-stage sum `22,112,720,000,000` is **-0.21%** against the rerun's `perf stat` (`22,159,533,135,669`) and **+0.68%** against run 1's `perf stat` (`21,963,402,669,880`). Including the 720M harness gives `22,113,440,000,000` (-0.21%).
  - Side-by-side `default` `perf stat` totals: run 1 `21,963,402,669,880` vs rerun `22,159,533,135,669`, difference `+196,130,465,789` (**+0.89%**; Go GC/runtime variance under higher load plus 257 vs 1 `perf record` wakeups). Both runs produced byte-identical `s1`, `s2`, and `s3` images.
- **Why `-c 1000000000` lost 5.87% on `default`**: in run 1 at period 1B, `perf record` summed to `20,675,000,000,000` (`ergo` 4.669T, `compile` 0.207T, `s1` 13.270T, `s2` 2.529T) — **-5.87%** below `perf stat` (`21,963,402,669,880`) with 0 lost samples. Stage 1 spawns `3,557` `PERF_RECORD_FORK` events in run 1 (`3,600` in the rerun), including 400 `compile`, 152 `asm`, 5 `go`, 3 `link`, and 2 `preprofile` execs; every short-lived process or thread starts its own counter and exits with up to 1B unsampled remainder, dropping ~727B of `compile` instructions, ~570B of `ergo` thread remainders, and all `link`/`go`/`asm`/`preprofile` samples. By contrast, `seed` (128 forks, 0 Go toolchain execs) and `native` (168 forks, 0 Go toolchain execs) stayed within **-0.33%** and **-0.60%** at `-c 1000000000`.
- **`seed` (`-c 1000000000`, 0 lost samples)**: `31b2f17e8193eee` (truncated 15-byte comm of `seed-1`) `7,735,000,000,000` + `s1` `4,289,000,000,000` + `s2` `2,532,000,000,000` = `14,556,000,000,000` (**-0.33%** vs `perf stat` `14,603,566,454,349`).
- **`native` (`-c 1000000000`, 0 lost samples)**: `s3` (comm of `out-default/s3`) `2,531,000,000,000` + `s1` `2,535,000,000,000` + `s2` `2,532,000,000,000` = `7,598,000,000,000` (**-0.60%** vs `perf stat` `7,643,648,428,458`).

## Why `default` and `seed` cost more than `native`

- **`default` (2.87x `native` instructions)**: stage 1 lowers `./cmd/ergo-nb2` through `bin/ergo` and Go (`6.19T` instructions, 2.44x native's `2.53T`), emitting a `48,042,144`-byte Go-lowered `s1`. Running that Go-lowered `s1` in stage 2 costs `13.38T` instructions (3,174 s in run 1; 3,927 s in the rerun) — **5.28x** native `s1`'s `2.535T` — before stage 3 runs the native `s2` at `2.55T` (412 s).
- **`seed` (1.91x `native` instructions)**: locked `seed-1` (`toolchain/seed.lock`, built from `608ae8e50da8ee7b69451d6a75a14e6f9f8ec3a5`, `207,712,592` bytes) predates compiler speedups now on `main`, so stage 1 costs `7.735T` (3.06x `native`) and its emitted `148,927,824`-byte `s1` still costs `4.289T` in stage 2 (1.69x `native`) before stage 3 settles to the same `2.532T` instructions and `143,024,216`-byte image.
- **`native` (1.00x)**: all three stages run the same `143,024,216`-byte binary at `2.531T` / `2.535T` / `2.532T` instructions (`7.64T` total), and `s1 == s2 == s3`.

## Early-stop probe on `main`

Command run on `main` at `345192ef3c83849460aadece0d3fc728c06b8120` (2026-12-30):

```sh
git log main --first-parent --grep='^merge: .*(orchestrator)' -n 20 --format='%H' | while read c; do
  nb2=$(git diff --name-only "$c^1" "$c" -- compiler/nb2 | wc -l)
  emit=$(git diff --name-only "$c^1" "$c" -- compiler/nb2 compiler/objfmt compiler/nativert | wc -l)
  comp=$(git diff --name-only "$c^1" "$c" -- compiler/ | wc -l)
  printf '%s nb2=%-3d emit=%-3d comp=%-3d
' "$c" "$nb2" "$emit" "$comp"
done
```

- **7 of 20** landings (`345192ef3c`, `af0356e9bf`, `afe91455ba`, `2d821cca3b`, `2e41cca230`, `ab5bf44afb`, `b041caa99a`) changed no file under `compiler/nb2`.
- **4 of 20** (`2d821cca3b`, `2e41cca230`, `ab5bf44afb`, `b041caa99a`) also changed no file under `compiler/objfmt` or `compiler/nativert`, which also decide the emitted bytes (`345192ef3c` touched `compiler/objfmt/debug/*`; `af0356e9bf` touched `compiler/nativert/prebuilt_darwin_arm64.ergo`; `afe91455ba` touched `compiler/nativert/ergo_map.c` and its prebuilt tables).
- **2 of 20** (`2d821cca3b`, `2e41cca230`) changed no file under `compiler/` at all (`ab5bf44afb` and `b041caa99a` touched `compiler/check/*`, `compiler/gofacts/*`, and `compiler/lint/*`).
- **Limits**: (1) `s1 == s2` holds only when stage 1's builder emits identically to the tree being built; a pinned seed lags behind every emission change since it was cut, so an early stop applies only when stage 1's builder comes from the `main` right before the landing; (2) when stage 2 reads a kept store, the cold stage 3 is what proves that store, so an early stop after `s1 == s2` must still run a cold stage of its own.

## What follows (not this row)

This receipt changes no script and nothing of the Go route (column `default` stands only as the baseline). The follow-on units this measurement supports are:

- Switching the lander's fixpoint line to build stage 1 with a native builder.
- Publishing a fresh native seed from a current `main` (updating `toolchain/seed.lock`).
- Adding an early stop when stage 1 equals stage 2 (with a cold verification stage whenever stage 2 can use a kept store).
