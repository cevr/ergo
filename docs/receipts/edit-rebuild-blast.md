# Receipt: what an edit rebuild redoes (packages, functions, builds, instructions)

2026-12-27. Native `ergo-nb2` (`/workspaces/climb/census/ergo-nb2-cfbe79e3e1`, commit `cfbe79e3e17873e7d8e8c5a45f1336002651c3d2`, not the tip) building and checking source at `167c9c41588f6380f120e5e1b36d09d9db19bc70` in a scratch archive. Checked: `git diff cfbe79e3e1..167c9c4158` has zero changes in `compiler/cmd/ergo-nb2`, `compiler/nb2/pkgcache`, and `compiler/nb2/emit/funccache.ergo`. Counts are single-threaded (`GOMAXPROCS=1`) user instructions (`perf stat -x, -e instructions:u`) and cache files added under `nb2/pkgs` (excluding `build-*`), `nb2/funcs`, and `nb2/pkgs/build-*`; no seconds are measured or compared.

head: 167c9c41588f6380f120e5e1b36d09d9db19bc70
compiler: cfbe79e3e17873e7d8e8c5a45f1336002651c3d2

edit small cold: 76974838975 pkgs 22 funcs 204 builds 1
edit small noop: 1436883308 pkgs 0 funcs 0 builds 0
edit small comment: 41721289971 pkgs 1 funcs 0 builds 1
edit small body: 41723441247 pkgs 1 funcs 1 builds 1
edit small export: 41724390698 pkgs 1 funcs 0 builds 1

edit self cold: 2547216723844 pkgs 108 funcs 7040 builds 1
edit self noop: 1801768486472 pkgs 0 funcs 0 builds 0
edit self comment: 1811394425738 pkgs 1 funcs 0 builds 1
edit self body: 1811472621980 pkgs 1 funcs 1 builds 1
edit self export: 2827238191412 pkgs 34 funcs 0 builds 1

check self cold: 555759163286
check self noop: 555759190095
check self comment: 555759240728
check self body: 555759209029
check self export: 555772895429

top body 1: compiler/check/load.TypeAt 62.66%
top body 2: compiler/nb2/pkgcache.pkgcacheFillAssets 59.25%
top body 3: compiler/check/expr.expr#place 45.17%

## What the file counts measure and what they miss

Cache entries are content-keyed on disk:
- package entries under `$ERGO_CACHE/nb2/pkgs/<key>` (excluding `build-*`),
- post-RC emitted function entries under `$ERGO_CACHE/nb2/funcs/<shard>/<key>.nb2f`,
- linked build images under `$ERGO_CACHE/nb2/pkgs/build-<key>`.

Before and after each build, sorted file lists of those three sets are diffed with `comm -13` to count files added by the build. Because entries are content-keyed, an added file is a unit redone and stored. **Work redone without writing a new cache entry — such as re-loading, re-binding, re-typing, re-lowering, re-linking, or overwriting an existing cache key with identical bytes — is NOT seen by the `pkgs`/`funcs`/`builds` counts and is what the `instructions:u` counts show.**

## Small subject (201 functions, one file, `import io`)

One chain of 200 functions (`f0_0`..`f0_199`) with distinct constants `(0*7919 + h*104729) % 1000003` plus `main` printing `f0_199(0)` through `io.Stdout.Println`. Two independent runs (each starting from an empty cache) agree within `0.00006%` (well within the 1% bar); run 1 is reported in the header lines above. No cache entries were evicted in any step. Runtime output verified: `cold` prints `99101145`, `body` prints `99101146`.

| edit | run 1 instructions | run 2 instructions | diff | pkgs | funcs | builds |
|---|---:|---:|---:|---:|---:|---:|
| `cold` | 76974838975 | 76974839418 | 0.000001% | 22 | 204 | 1 |
| `noop` | 1436883308 | 1436883321 | 0.000001% | 0 | 0 | 0 |
| `comment` | 41721289971 | 41721314152 | 0.000058% | 1 | 0 | 1 |
| `body` | 41723441247 | 41723441197 | 0.000000% | 1 | 1 | 1 |
| `export` | 41724390698 | 41724393728 | 0.000007% | 1 | 0 | 1 |
| `--fresh` (ref, no cache) | 15564129824 | — | — | — | — | — |

Observations on `small`:
- `cold` caches 22 packages (21 transitive `std` packages under `import io` plus the root package), 204 functions (the 201 program functions plus 3 reachable `std/io` helpers), and 1 build image. Its cached cost (`76.97 G`) is 4.95x a `--fresh` build (`15.56 G`) because `pkgcacheBuild` runs `modcheck.Diagnose`, `pkgcacheFillAssets`, `pkgcachePretype`/summary extraction for each package, and `fromcheck`+`emit` separately.
- `noop` hits `nb2/pkgs/build-<key>` directly (`1.44 G`, 0 files added).
- `comment` changes the root package's source digest, missing its package entry and build key (`pkgs 1 funcs 0 builds 1`), yet costs `41.72 G` — **2.68x** an entire `--fresh` build — despite emitting 0 functions.
- `body` (changing `f0_100`'s constant from `472870` to `472871`) adds 1 package entry, 1 function entry, and 1 build entry, costing `41.72 G` (only `2.15 M` instructions above `comment`: re-emitting the single changed function is negligible next to the unstored reload/retype work).
- `export` (adding `func BlastProbe(x int) int { x + 1 }`) adds `pkgs 1 funcs 0 builds 1` at `41.72 G`: `small` is a single root package with no downstream importers, and `BlastProbe` is uncalled from `main` so `fromcheck` prunes it.

## Self subject (`./cmd/ergo-nb2`, one run each)

Source built: `./cmd/ergo-nb2` in `$S/self/tree/compiler` with `ERGO_STD=$S/self/tree/std`. Each `self` line is **one run** (not repeated), run sequentially by the root's hand run (`/tmp/opencode/edit-rebuilds/run-self.sh`, exit 0), each in its own 32 GiB scope (`MemoryMax=32G`, `MemorySwapMax=0`, `timeout 5400`). Peak RSS stayed well inside the bound: `1,087,028 KiB` (`1.04 GiB`) max across builds and `484,280 KiB` (`473 MiB`) max across checks.

Edited file: `compiler/syntax/diag.ergo` (in the `compiler/syntax` package) rather than `compiler/syntax/lexerror.ergo`. In `compiler/syntax/lexerror.ergo`, both unexported functions (`lexStream` and `lexOutcome`) are only called by tests and laws and are absent from `/workspaces/climb/census/cf-funcs.txt` (pruned during lowering of `./cmd/ergo-nb2`), so a body edit there would emit 0 functions. In the same package, `compiler/syntax/diag.ergo` contains unexported `localDeclMessage`, which is emitted in `./cmd/ergo-nb2` (`5612 nb2.5943.compiler/syntax.localDeclMessage` in `cf-funcs.txt`). The three edits applied in scratch only (each from pristine `diag.ergo`):
- `comment`: append `// edit-rebuild-blast comment` at end of file.
- `body`: in unexported `localDeclMessage`, change `" is reassigned"` to `" is reassigned (edit)"`.
- `export`: append exported `func DiagBlastProbe(x int) int { x + 1 }` at end of file.

| edit | build instructions | pkgs added | funcs added | builds added | evicted (p/f/b) | peak RSS KiB | check instructions | check RSS KiB |
|---|---:|---:|---:|---:|---|---:|---:|---:|
| `cold` | 2547216723844 | 108 | 7040 | 1 | 0/0/0 | 1087028 | 555759163286 | 484280 |
| `noop` | 1801768486472 | 0 | 0 | 0 | 0/0/0 | 1058776 | 555759190095 | 482548 |
| `comment` | 1811394425738 | 1 | 0 | 1 | 0/0/0 | 1059644 | 555759240728 | 482804 |
| `body` | 1811472621980 | 1 | 1 | 1 | 0/0/0 | 1059520 | 555759209029 | 483468 |
| `export` | 2827238191412 | 34 | 0 | 1 | 107/0/1 | 1082716 | 555772895429 | 483712 |

Observations on `self`:
- **`noop` never hits the build cache (`1.802 T`, 70.7% of `cold`, `1.06 GiB` RSS, `pkgs 0 funcs 0 builds 0`).** Inspecting the cached `compiler/check/expr` entry and `compiler/nb2/pkgcache/pkgcache.ergo` shows the exact cause: `compiler/check/expr/typer.ergo:1921` declares `embed.File[embed.FS]("*.ergo")` (a glob tree asset matching 51 files). `pkgcacheScanAssets` (`pkgcache.ergo:784`) skips patterns containing `*`, so `"*.ergo"` is omitted from `nd.ScannedAssets`. On the next build, `pkgcacheProbeEntry` calls `pkgcacheVerifyAssets` (`pkgcache.ergo:829-833`), which joins `dir + "/*.ergo"` as a directory path and passes it to `pkgcacheCollectTree` -> `fs.Files.ReadDir` -> `fs.NotFound` -> `false`. Thus `compiler/check/expr` misses on every build (`missCount >= 1`), preventing `pkgcacheBuild` (`pkgcache.ergo:1744`) from ever reaching the `build-*` cache hit path; it instead falls through to `modcheck.Diagnose` + `pkgcacheFillAssets` + `fromcheck.Program` + `emit.NativeCached` (reusing all 7,040 functions) + `objfmt.LinkExecutable` + `pkgcacheEncodeBuild`, overwriting the existing `compiler/check/expr` entry and `build-*` entry under identical keys (`out-cold` and `out-noop` are byte-identical, sha256 `2e23c0db...`).
- **`comment` vs `body` (`1.811 T` each).** A comment adds `pkgs 1 funcs 0 builds 1` (`1,811,394,425,738`, `+9.63 G` over `noop` to re-extract `compiler/syntax`'s summary). A body edit in `localDeclMessage` adds `pkgs 1 funcs 1 builds 1` (`1,811,472,621,980`, only `+78.2 M` or `0.0043%` over `comment`): re-emitting the single changed function is negligible while 99.996% is unstored re-loading, re-typing, re-lowering, re-linking, and encoding the 137 MiB build image.
- **`export` blasts 34 of 108 packages (`31.5%`) and costs `2.827 T` (`1.11x` of `cold`).** Adding `DiagBlastProbe` changes `compiler/syntax`'s `IfaceDigest`, invalidating `compiler/syntax` and 33 downstream compiler packages (`compiler/front`, `compiler/driver`, `compiler/check/{bind,diag,expr,facts,footprint,load,lowerfacts,modcheck,providing,rows,summary,task,types}`, `compiler/eval`, `compiler/contentmap`, `compiler/agreegen`, `compiler/nativeabi`, `compiler/nativert`, `compiler/objfmt`, `compiler/objfmt/{amd64model,debug}`, `compiler/testplan`, `compiler/testexec`, `compiler/nb2`, `compiler/nb2/{backend,emit,fromcheck,laws,pkgcache,rc}`, `compiler/cmd/ergo-nb2`). `funcs 0` because `DiagBlastProbe` is uncalled from `main` and pruned by `fromcheck`. It costs more than `cold` (`2.827 T` vs `2.547 T`) because an edit below the root enters the `upstreamMiss` branch (`pkgcache.ergo:1939`) which runs `modcheck.Diagnose` twice (once to load, once with `needDiag`) before extracting the 34 summaries.
- **Default `512 MiB` cap evicts 107 package entries at the end of `export`.** `nb2/pkgs` holds both tiny package summaries and 137 MiB `build-*` images under one 512 MiB `MaxBytes` cap (`pkgs_kib`: 147,512 after `cold` -> 287,324 after `comment` -> 427,136 after `body` -> >560 MiB on `export`, trimmed to 424,384). Because `pkgcacheTrim` sorts all files in `nb2/pkgs` by mtime, storing the 4th 137 MiB `build-*` image evicted 107 of the 108 older package entries plus 1 build image (`del p=107 f=0 b=1`). `nb2/funcs` stayed at `107,444 KiB` (`105 MiB`) with 0 evictions.
- **`check self` has no cache (`555.76 G` across all 5 edits).** `compiler/cmd/ergo-nb2/main.ergo:runCheck` calls `checkOf` -> `modcheck.CheckLoaded` directly without consulting `pkgcache`, so `cold`, `noop`, `comment`, `body`, and `export` all cost `555.76 G` (`555,759,163,286` to `555,772,895,429`, ~483 MiB RSS).

## Profile of the small body edit

Profiled on a warm cache copied from `run1` after `cold`, applying the `body` edit to `main.ergo`, with `perf record -e instructions:u -c 20000000 --call-graph fp` (2,081 samples, 0 lost, approx. 41.62 G instructions).

Top `compiler/` functions by inclusive share (`perf report --stdio --children --no-call-graph`, excluding entry wrappers `main`/`Run`/`runBuild`/`Build`/`pkgcacheBuild` at 73.04%):

| rank | function | children % | self % | role |
|---:|---|---:|---:|---|
| 1 | `compiler/check/load.TypeAt` (`load.typeAt`) | 62.66% | 0.00% | re-types packages during asset fill and lowering |
| 2 | `compiler/nb2/pkgcache.pkgcacheFillAssets` | 59.25% | 0.00% | calls `load.TypeAt` on already-cached std packages |
| 3 | `compiler/check/expr.expr#place` | 45.17% | 0.43% | expression typing under `expr.Check#place` (40.75%) |
| 4 | `compiler/check/task.CheckOne` | 17.25% | 0.00% | worker-fiber checking under `modcheck.Diagnose` |
| 5 | `compiler/check/bind.Bind` | 11.44% | 0.00% | re-binding package bodies |
| 6 | `compiler/nb2/pkgcache.pkgcacheEmitImage` (`backend.BuildCached`) | 5.24% | 0.00% | lowering (`fromcheck.Program` 4.08%) + cached emit (`emit.NativeCached` 0.67%) |
| 7 | `compiler/check/modcheck.Diagnose` (main fiber) | 4.95% | 0.00% | program load/diagnose orchestration (+ ~26.86% on worker fibers) |

Top `compiler/` functions by self share (`perf report --stdio --no-children --no-call-graph`):

| rank | function | self % |
|---:|---|---:|
| 1 | `compiler/nb2/pkgcache.sha256Sum` | 3.32% |
| 2 | `compiler/check/store.KindOfType` | 2.55% |
| 3 | `compiler/syntax.fixed` | 2.11% |
| 4 | `compiler/check/store.Key` | 1.54% |
| 5 | `compiler/syntax.KindOf` | 1.35% |

Runtime RC and slice helpers (`ergo_rc_release` 10.62%, `ergo_rc_dup` 8.12%, `ergo_desc_drop` 8.02%, `ergo_rc_drop` 4.04%, `ergo_desc_dup` 3.89%, `ergo_slice_append` 2.88%, `ergo_rc_drop_elems` 2.79%) account for 40.36% self across all stages above.

What the profile shows: actual incremental code generation (`emit.NativeCached`, reusing 203 functions from `nb2/funcs` and emitting 1) is **0.67%** of the warm body edit, and `fromcheck.Program` is **4.08%**. Over 90% of the `41.72 G` cost is unstored re-work in `pkgcacheFillAssets` (59.25%, re-typing already-cached std packages via `load.TypeAt`) and `modcheck.Diagnose` (~31.8% across main + worker fibers, reloading and re-checking the whole graph). Those causes already have planned rows (OWED-1224 `NB2-PKGCACHE-A-NATIVE-BUILD-TYPES-EACH-PACKAGE-ONCE-…`, `NB2-PKGCACHE-A-BUILD-AFTER-AN-EDIT-BELOW-THE-ROOT-LOADS-THE-PROGRAM-ONCE-…`; CI-48 `NB2-PKGCACHE-A-LOWERED-FUNCTION-IS-KEPT-UNTIL-ITS-INPUTS-MOVE-…`), so no duplicate row is cut from this receipt. Two additional causes surfaced by the `self` numbers (not covered by those three rows): `pkgcacheVerifyAssets` rejecting glob-tree embeds (`*.ergo` in `compiler/check/expr`), which disables `noop` build hits on the compiler, and `pkgcacheTrim` evicting package summaries to make room for 137 MiB `build-*` images under a shared 512 MiB cap.

## Commands as run

Scratch archive (no edits in the repository lane):

```sh
S=/tmp/opencode/edit-rebuilds
mkdir -p "$S/tree"
git archive 167c9c41588f6380f120e5e1b36d09d9db19bc70 | tar x -C "$S/tree"
```

Small program generator (200-function chain + `main`, one file `main.ergo`, one `import io`):

```sh
awk 'BEGIN {
  print "import io"
  print ""
  for (h = 0; h < 200; h++) {
    k = (0 * 7919 + h * 104729) % 1000003
    if (h == 0) printf "func f0_0(x int) int { x + %d }\n", k
    else printf "func f0_%d(x int) int { f0_%d(x) + %d }\n", h, h - 1, k
  }
  print ""
  print "func main() needs Ambient {"
  print "\twith context { io.Stdout: io.NewHost() } {"
  print "\t\tio.Stdout.Println(\"\\(f0_199(0))\")"
  print "\t}"
  print "}"
}' > "$S/small/main.orig.ergo"
```

Cache entry counter (before and after each build; `comm -13` gives added entries):

```sh
ls "$C/nb2/pkgs" | grep -v '^build-' | grep -v '^\.tmp-' | LC_ALL=C sort > "$pfx.pkgs"
ls "$C/nb2/pkgs" | grep '^build-' | LC_ALL=C sort > "$pfx.builds"
find "$C/nb2/funcs" -type f | LC_ALL=C sort > "$pfx.funcs"
# Added counts:
comm -13 prev.pkgs after.pkgs | wc -l
comm -13 prev.funcs after.funcs | wc -l
comm -13 prev.builds after.builds | wc -l
```

Small builds (two runs, each starting from an empty `$C`, edits applied in order `cold`, `noop`, `comment`, `body`, `export`):

```sh
systemd-run --user --scope -q -p MemoryMax=4G -p MemorySwapMax=0 -- \
  nice -n 19 timeout 600 \
  env CI=1 GOMAXPROCS=1 ERGO_STD="$S/tree/std" ERGO_CACHE="$C" HOME="$C" \
  perf stat -x, -e instructions:u -o "$perf_out" \
  /workspaces/climb/census/ergo-nb2-cfbe79e3e1 build -o "$out" ./main.ergo
```

Small body-edit profile (warm cache copied from `run1` after `cold`, `f0_100` constant changed `472870` -> `472871`):

```sh
systemd-run --user --scope -q -p MemoryMax=4G -p MemorySwapMax=0 -- \
  nice -n 19 timeout 600 \
  env CI=1 GOMAXPROCS=1 ERGO_STD="$S/tree/std" ERGO_CACHE="$C" HOME="$C" \
  perf record -e instructions:u -c 20000000 --call-graph fp -o "$S/small/perf-body/perf.data" -- \
  /workspaces/climb/census/ergo-nb2-cfbe79e3e1 build -o "$S/small/perf-body/out" ./main.ergo
perf report -i "$S/small/perf-body/perf.data" --stdio --children --no-call-graph --percent-limit 0.5
perf report -i "$S/small/perf-body/perf.data" --stdio --no-children --no-call-graph --percent-limit 0.5
```

Self builds and checks (in `$S/self/tree/compiler`, edits applied to `compiler/syntax/diag.ergo` from pristine `diag.orig.ergo`; run sequentially one at a time via `/tmp/opencode/edit-rebuilds/run-self.sh`):

```sh
# Edits applied to $S/self/tree/compiler/syntax/diag.ergo:
#   cold|noop: pristine diag.orig.ergo
#   comment:   printf '\n// edit-rebuild-blast comment\n' >> diag.ergo
#   body:      sed '/let why = if reassigned/s/ is reassigned"/ is reassigned (edit)"/' diag.orig.ergo > diag.ergo
#   export:    printf '\n// DiagBlastProbe is a scratch exported function for the edit-rebuild receipt.\nfunc DiagBlastProbe(x int) int { x + 1 }\n' >> diag.ergo

# Build (repeated for cold, noop, comment, body, export sharing $C):
systemd-run --user --scope -q -p MemoryMax=32G -p MemorySwapMax=0 -- \
  nice -n 19 timeout 5400 \
  env CI=1 GOMAXPROCS=1 ERGO_STD="$S/self/tree/std" ERGO_CACHE="$C" HOME="$C" \
  perf stat -x, -e instructions:u -o "$perf_out" \
  /workspaces/climb/census/ergo-nb2-cfbe79e3e1 build -o "$out" ./cmd/ergo-nb2

# Check (repeated for cold, noop, comment, body, export):
systemd-run --user --scope -q -p MemoryMax=32G -p MemorySwapMax=0 -- \
  nice -n 19 timeout 5400 \
  env CI=1 GOMAXPROCS=1 ERGO_STD="$S/self/tree/std" ERGO_CACHE="$C" HOME="$C" \
  perf stat -x, -e instructions:u -o "$perf_out" \
  /workspaces/climb/census/ergo-nb2-cfbe79e3e1 check ./cmd/ergo-nb2
```
