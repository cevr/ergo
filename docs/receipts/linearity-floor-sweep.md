# Receipt: compile-floor linearity sweep at 1,000 to 40,000 functions (Ergo, Go, TCC)

2026-12-27. Native `ergo-nb2` (`check` and `build --fresh`), `go build`, and `tcc` measured on the same generated program of `N` functions in chains of 200, for `N` in `{1000, 2000, 4000, 8000, 16000, 40000}`, plus a second shape spreading the same functions over 20 packages. Counts are user instructions (`perf stat -x, -e instructions:u`), peak memory (`/usr/bin/time -v` maximum resident set size in KiB), source bytes, and output binary bytes.

head: 22aec91516427812843b909a012aa260aeb011ce
compiler: cfbe79e3e17873e7d8e8c5a45f1336002651c3d2

sweep ergo-check 1000: 16359486132 rss 73152 source 40963 out 0
sweep ergo-check 2000: 20489523384 rss 81360 source 81788 out 0
sweep ergo-check 4000: 29068219185 rss 103456 source 167443 out 0
sweep ergo-check 8000: 47601582969 rss 163392 source 338736 out 0
sweep ergo-check 16000: 90008146115 rss 376168 source 681324 out 0
sweep ergo-check 40000: 260078151231 rss 1764036 source 1749104 out 0
slope ergo-check: 4463157

sweep ergo-build 1000: 21714509266 rss 106352 source 40963 out 400848
sweep ergo-build 2000: 31089021316 rss 115768 source 81788 out 674544
sweep ergo-build 4000: 54135508570 rss 138712 source 167443 out 1231728
sweep ergo-build 8000: 117583267187 rss 203912 source 338736 out 2348872
sweep ergo-build 16000: 313855842038 rss 428448 source 681324 out 4598400
sweep ergo-build 40000: 1457147540237 rss 1763972 source 1749104 out 11440232
slope ergo-build: 13695537

sweep go 1000: 2163549486 rss 60924 source 47874 out 2423132
sweep go 2000: 3641504570 rss 83472 source 95684 out 2500004
sweep go 4000: 6630082097 rss 145284 source 195309 out 2654334
sweep go 8000: 12472433181 rss 259336 source 394542 out 2957386
sweep go 16000: 23403808357 rss 470672 source 793010 out 3566762
sweep go 40000: 58805554080 rss 1178416 source 2028430 out 5440494
slope go: 1472698

sweep tcc 1000: 17102908 rss 3296 source 55902 out 28072
sweep tcc 2000: 24535297 rss 3504 source 111717 out 53144
sweep tcc 4000: 39762759 rss 4248 source 227352 out 103280
sweep tcc 8000: 72993556 rss 5540 source 458605 out 203560
sweep tcc 16000: 144444419 rss 7624 source 921113 out 404120
sweep tcc 40000: 353992493 rss 13764 source 2348653 out 1005792
slope tcc: 7984

ratio check: 2.91
ratio lower: 14.22
ratio rc: 7.57
ratio emit: 14.22
ratio link: 4.90
ratio write: 0

## First non-linear stage and root causes

The **first stage of `ergo-build` that is not linear is `lower`** (`ratio lower: 14.22` at 8,000 over 1,000, where 8.0 is linear; 49.7% of total build instructions at 8,000). Two further quadratic loops sit in `emit` (`ratio emit: 14.22`) and inside `check` (masked in the 1k-to-8k stage ratio of 2.91 by ~12.8 G of fixed `std` checking at 1,000, but dominating peak RAM from 8,000 upward).

1. **`lower` (`ratio lower: 14.22`, 205 -> 2,916 samples) — `compiler/nb2/fromcheck.controlCloseRecv` (`compiler/nb2/fromcheck/control.ergo:3084`).** For every lowered function, `paramExits`, `paramClosers`, and `exitClosers`/`closeOwned` call `controlCloseRecv` three times; each call linearly scans the entire package function slice `(try typedOf(pb, fb)).K.Fns` without breaking on match ($3 N^2$ iterations). Inclusive samples grow from 71 at 1,000 to 1,997 at 8,000 (28.1× inclusive, 33.6× self: 57 -> 1,914), accounting for 68.5% of `lower` and 34.0% of the entire build at 8,000.
2. **`emit` (`ratio emit: 14.22`, 32 -> 455 samples) — `compiler/objfmt/debug.DefOf` (`compiler/objfmt/debug/obs.ergo:155`).** `debug.infoTable` calls `DefOf` once per emitted function; `DefOf` linearly scans `o.DefSym` ($N^2 / 2$ string comparisons). Inclusive samples jump from 3 at 1,000 to 227 at 8,000 (75.7×, 49.9% of `emit`), while code emission itself (`emit.funcEmit`) is linear (18 -> 146 samples, 8.1×).
3. **`check` (`ratio check: 2.91`, 814 -> 2,371 samples; superlinear on `main.ergo`) — `compiler/check/diag.InitCycles` (`compiler/check/diag/init_cycles.ergo:56`, lines 193–212).** Even with zero package-level `let` declarations, `InitCycles` allocates a dense $N \times N$ `[][]bool` reachability matrix via `N` calls to `initCyclesReach` (`slices.Repeat([]bool{false}, n)`) and checks every `(i, j)` pair. Samples jump from 7 at 1,000 to 213 at 8,000 (30.4×), and the $40{,}001 \times 40{,}001$ byte matrix (~1.53 GiB) drives both `ergo-check` and `ergo-build` to 1.76 GiB peak RSS at 40,000.

## Per-function cost and scaling

Slope is `round((instructions(8000) - instructions(1000)) / 7000)`. Against the cold-compile floor bar (reach Go first, then approach TCC): over 1,000 to 8,000 functions, `ergo-build` spends **9.30× Go** and **1,715× TCC** per function; `ergo-check` alone spends **3.03× Go's full build**. Because Go and TCC stay linear while `ergo-build` is quadratic, the gap widens sharply with `N`:

| interval | `ergo-check` instr/fn | `ergo-build` instr/fn | `go` instr/fn | `tcc` instr/fn | `ergo-build` B out/fn | `go` B out/fn | `tcc` B out/fn |
|---|---:|---:|---:|---:|---:|---:|---:|
| 1,000 -> 2,000 | 4,130,037 | 9,374,512 | 1,477,955 | 7,432 | 273.7 | 76.9 | 25.1 |
| 2,000 -> 4,000 | 4,289,348 | 11,523,244 | 1,494,289 | 7,614 | 278.6 | 77.2 | 25.1 |
| 4,000 -> 8,000 | 4,633,341 | 15,861,940 | 1,460,588 | 8,308 | 279.3 | 75.8 | 25.1 |
| 8,000 -> 16,000 | 5,300,820 | 24,534,072 | 1,366,422 | 8,931 | 281.2 | 76.2 | 25.1 |
| 16,000 -> 40,000 | 7,086,250 | 47,637,154 | 1,475,073 | 8,731 | 285.1 | 78.1 | 25.1 |

At 40,000 functions, `ergo-build` takes 1.457 T instructions (24.8× Go's 58.8 G, 4,116× TCC's 0.354 G), 1,764 MiB peak RSS (1.50× Go's 1,178 MiB, 128× TCC's 13.8 MiB), and emits an 11.44 MB binary (2.10× Go's 5.44 MB, 11.4× TCC's 1.01 MB; incremental code+metadata is ~280 B/function vs ~77 B for Go — which inlines ~4 chain hops per call — and 25.1 B for TCC). Every run completed within the 8 GiB memory cap and 1,800 s timeout (at 40,000 functions on a loaded 32-core host, wall time was ~190 s for `ergo-build`, ~41 s for `ergo-check`, ~28 s for `go`, and ~0.22 s for `tcc`).

## Stage breakdown of `ergo-build` (1,000 vs 8,000)

Profiled with `perf record -e instructions:u -c 20000000 --call-graph fp` (1,081 samples = 21.62 G at 1,000; 5,869 samples = 117.38 G at 8,000, matching `perf stat` to 99.6% and 99.8%). Each sample is assigned to the stage whose root function (as named in `docs/receipts/native-self-build-cost.md`) is lowest (outermost) in its call stack; work spawned on checker worker fibers (`compiler/check/task.job`, `compiler/check/rows`) goes to `check` by package.

| stage | root marker | samples at 1,000 | % | samples at 8,000 | % | ratio (8k / 1k) |
|---|---|---:|---:|---:|---:|---:|
| check | `checkOf`, `compiler/check/*`, `compiler/driver.*` | 814 | 75.3 | 2,371 | 40.4 | 2.91 |
| lower | `compiler/nb2/fromcheck.Program` | 205 | 19.0 | 2,916 | 49.7 | 14.22 |
| rc | `compiler/nb2/rc.*` | 7 | 0.6 | 53 | 0.9 | 7.57 |
| emit | `compiler/nb2/emit.objectWithUnique` | 32 | 3.0 | 455 | 7.8 | 14.22 |
| link | `compiler/objfmt.LinkExecutable` | 10 | 0.9 | 49 | 0.8 | 4.90 |
| write | `compiler/nb2/pkgcache.pkgcacheEncodeBuild` | 0 | 0.0 | 0 | 0.0 | 0 |
| none | `nativert.PrebuiltLinuxAmd64`, `backend.HostedPlanFor`, `fromcheck.Rows`, scheduler | 13 | 1.2 | 25 | 0.4 | 1.92 |
| total | | 1,081 | 100.0 | 5,869 | 100.0 | 5.43 |

Under `ergo-nb2 build --fresh`, `pkgcache.Build` (and therefore `pkgcacheEncodeBuild`) is bypassed; writing the output ELF via `fs.Writes.WriteFileMode` is a kernel syscall with 0 user-instruction samples at 2e7 period, so `ratio write: 0`.

## Second shape: same functions split across 20 packages

To separate per-package quadratic cost from whole-program quadratic cost, the same 200-function chains at `N` in `{4000, 8000, 16000, 40000}` were distributed round-robin across 20 packages (`p00`..`p19`, each exporting `Sum()` over its `N/4000` chains; `main` sums all 20; C uses 20 translation units `p00.c`..`p19.c` plus `main.c`). All three compiled binaries print the exact same sums as the 1-package shape.

| tool | N | 20-pkg instructions | vs 1-pkg | 20-pkg rss KiB | vs 1-pkg | source B | out B |
|---|---:|---:|---:|---:|---:|---:|---:|
| `ergo-check` | 4,000 | 27,977,348,310 | 0.96× | 78,556 | 0.76× | 168,943 | 0 |
| `ergo-check` | 8,000 | 43,503,172,483 | 0.91× | 86,940 | 0.53× | 340,236 | 0 |
| `ergo-check` | 16,000 | 74,820,885,635 | 0.83× | 104,156 | 0.28× | 682,824 | 0 |
| `ergo-check` | 40,000 | 171,067,267,816 | 0.66× | 162,616 | 0.09× | 1,750,604 | 0 |
| `ergo-build` | 4,000 | 33,442,650,465 | 0.62× | 130,864 | 0.94× | 168,943 | 1,405,696 |
| `ergo-build` | 8,000 | 56,092,031,802 | 0.48× | 153,396 | 0.75× | 340,236 | 2,688,672 |
| `ergo-build` | 16,000 | 111,225,226,881 | 0.35× | 200,200 | 0.47× | 682,824 | 5,266,360 |
| `ergo-build` | 40,000 | 354,369,156,138 | 0.24× | 337,452 | 0.19× | 1,750,604 | 13,091,872 |
| `go` | 4,000 | 7,074,588,575 | 1.07× | 68,808 | 0.47× | 197,049 | 2,671,762 |
| `go` | 8,000 | 11,786,737,709 | 0.95× | 76,360 | 0.29× | 396,282 | 2,998,786 |
| `go` | 16,000 | 23,189,147,338 | 0.99× | 88,052 | 0.19× | 794,750 | 3,663,274 |
| `go` | 40,000 | 57,172,278,383 | 0.97× | 135,644 | 0.11× | 2,030,170 | 5,639,494 |
| `tcc` | 4,000 | 54,055,402 | 1.36× | 3,492 | 0.82× | 257,331 | 104,224 |
| `tcc` | 8,000 | 82,711,468 | 1.13× | 4,232 | 0.76× | 516,584 | 204,496 |
| `tcc` | 16,000 | 139,122,595 | 0.96× | 5,792 | 0.76× | 1,035,092 | 405,056 |
| `tcc` | 40,000 | 308,358,699 | 0.87× | 9,408 | 0.68× | 2,630,632 | 1,006,728 |

Splitting 40,000 functions across 20 packages cuts `ergo-build` instructions 4.11× (1.457 T -> 354.4 G) and peak RSS 5.23× (1,764 MiB -> 337 MiB), and cuts `ergo-check` peak RSS 10.85× (1,764 MiB -> 163 MiB) while flattening `ergo-check` to ~3.9–4.0 M instructions/function across 4k..40k. This directly confirms that `controlCloseRecv` and `InitCycles` are per-package $O(N_{\text{pkg}}^2)$, while `ergo-build` still rises from 5.66 M/fn (4k->8k) to 10.13 M/fn (16k->40k) under 20 packages because `objfmt/debug.DefOf` is whole-program $O(N_{\text{total}}^2)$ across all emitted functions.

## Output agreement and repeatability

Every built binary (`ergo-build`, `go`, and `tcc`) executed and printed the exact same sum at every size (both 1-package and 20-package shapes):

- `N = 1000`: `497343683`
- `N = 2000`: `996282252`
- `N = 4000`: `1998944048`
- `N = 8000`: `4001406206`
- `N = 16000`: `8002884810`
- `N = 40000`: `20005755004`

Repeat runs at `N = 1000` and `N = 8000` (same command, fresh cache):

- `ergo-check`: 1,000 = `16359486132` vs `16359483901` (0.00001%); 8,000 = `47601582969` vs `47601583107` (0.0000003%).
- `ergo-build`: 1,000 = `21714509266` vs `21714506386` (0.00001%); 8,000 = `117583267187` vs `117583256339` (0.000009%).
- `tcc`: 1,000 = `17102908` vs `17102623` (0.0017%); 8,000 = `72993556` vs `72993686` (0.0002%).
- `go`: 1,000 = `2163549486` vs `2148068628` (0.72%); 8,000 = `12472433181` vs `12298490320` (1.39%; a third run gave `12020541065`). Go is un-tuned per the brief; its ~1.4% jitter at 8,000 comes from Go runtime GC pacing and randomized map seeds under `go build`.

## Generators and commands as run

Host: AMD Ryzen 9 7950X3D (32 hardware threads), Linux 7.0.0-48-generic, `perf 7.0.14`, `go1.27.4 linux/amd64`, `tcc 0.9.27 (x86_64 Linux)`, `GNU Awk 5.3.2`, native compiler `/workspaces/climb/census/ergo-nb2-cfbe79e3e1` (built from `cfbe79e3e17873e7d8e8c5a45f1336002651c3d2`).

Ergo generator (one awk line; `N` in `{1000, 2000, 4000, 8000, 16000, 40000}`):

```sh
awk -v N=1000 'BEGIN{print "import io\nimport os\n"; C=N/200; for(c=0;c<C;c++) for(h=0;h<200;h++){k=(c*7919+h*104729)%1000003; if(h==0) printf "func f_%d_0() int { %d }\n",c,k; else printf "func f_%d_%d() int { f_%d_%d() + %d }\n",c,h,c,h-1,k} print "func main() needs os.Ambient {\n\tlet mut s = 0"; for(c=0;c<C;c++) printf "\ts = s + f_%d_199()\n",c; print "\twith context { io.Stdout: io.NewHost() } { io.Stdout.Println(\"\\(s)\") }\n}"}' > main.ergo
```

Go generator (one awk line; paired with `go.mod` declaring `module sweep` and `go 1.24`):

```sh
awk -v N=1000 'BEGIN{print "package main\nimport \"fmt\"\n"; C=N/200; for(c=0;c<C;c++) for(h=0;h<200;h++){k=(c*7919+h*104729)%1000003; if(h==0) printf "func f_%d_0() int { return %d }\n",c,k; else printf "func f_%d_%d() int { return f_%d_%d() + %d }\n",c,h,c,h-1,k} print "func main() {\n\ts := 0"; for(c=0;c<C;c++) printf "\ts += f_%d_199()\n",c; print "\tfmt.Println(s)\n}"}' > main.go
```

C generator for TCC (one awk line; uses `long long` so sums up to `20005755004` at `N = 40000` match 64-bit `int` in Ergo and Go without 32-bit overflow):

```sh
awk -v N=1000 'BEGIN{print "#include <stdio.h>\n"; C=N/200; for(c=0;c<C;c++) for(h=0;h<200;h++){k=(c*7919+h*104729)%1000003; if(h==0) printf "long long f_%d_0(void) { return %dLL; }\n",c,k; else printf "long long f_%d_%d(void) { return f_%d_%d() + %dLL; }\n",c,h,c,h-1,k} print "int main(void) {\n\tlong long s = 0;"; for(c=0;c<C;c++) printf "\ts += f_%d_199();\n",c; print "\tprintf(\"%lld\\n\", s);\n\treturn 0;\n}"}' > main.c
```

Measurement commands (each run single-threaded/alone inside an 8 GiB, no-swap cgroup scope with `nice -n 19` and `timeout 1800`):

- `ergo-check`: `systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 timeout 1800 /usr/bin/time -v env CI=1 ERGO_STD=$REPO/std ERGO_CACHE=$C HOME=$C perf stat -x, -e instructions:u /workspaces/climb/census/ergo-nb2-cfbe79e3e1 check ./main.ergo`
- `ergo-build`: `systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 timeout 1800 /usr/bin/time -v env CI=1 ERGO_STD=$REPO/std ERGO_CACHE=$C HOME=$C perf stat -x, -e instructions:u /workspaces/climb/census/ergo-nb2-cfbe79e3e1 build --fresh -o out ./main.ergo`
- `go`: `GOCACHE` was warmed once with `package main; import "fmt"; func main() { fmt.Println(0) }` (so `std` is compiled and not counted) and copied into a fresh `$C` per run so `main` is always compiled cold, then `systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=1 -- nice -n 19 timeout 1800 /usr/bin/time -v env GOCACHE=$C perf stat -x, -e instructions:u go build -o out .`. `perf stat` follows child processes, so the `go` driver command, `compile`, and `link` are all in the instruction count.
- `tcc`: `systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 timeout 1800 /usr/bin/time -v perf stat -x, -e instructions:u tcc -o out main.c`. Because `perf` itself holds ~18.3 MiB RSS — above `tcc`'s peak RSS across all sizes (3.3–13.8 MiB) — `tcc`'s reported `rss` comes from a paired `/usr/bin/time -v tcc -o out_rss main.c` run in the same scope without `perf`, while `instructions` comes from `perf stat`.
- Stage profiles: `systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 timeout 1800 env CI=1 ERGO_STD=$REPO/std ERGO_CACHE=$C HOME=$C perf record -e instructions:u -c 20000000 --call-graph fp -o perf.data -- /workspaces/climb/census/ergo-nb2-cfbe79e3e1 build --fresh -o out ./main.ergo` at `N = 1000` and `N = 8000`, attributed via `perf script`.
